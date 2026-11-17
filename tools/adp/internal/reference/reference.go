// Package reference is the JSON reference document for the adp CLI, and the
// reference section every --json document carries (#94's spec §2.1,
// ADR-94-json-output-describes-its-fields).
//
// The document is the YAML files in this directory: common.yaml for what
// every command shares, and one file per command with that command's result
// fields, every form of it in one tree. They are the CLI's JSON contract
// with the skills. Whoever writes or changes a skill reads them here; the
// skills read a field's meaning from the output's reference section, built
// from these files' descriptions.
package reference

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"sort"
	"strings"
	"sync"

	"go.yaml.in/yaml/v3"
)

//go:embed *.yaml
var files embed.FS

// Doc is the document, with every shape reference expanded.
type Doc struct {
	Envelope map[string]Field
	Commands map[string]Command

	// The catalogues, which #94's S2 removes.
	Findings []Finding
	Hints    []Hint
	Warnings []Warning
	Refusals []Hint
}

// Command is one command's file.
type Command struct {
	Command     string           `yaml:"command"`
	Description string           `yaml:"description"`
	Result      map[string]Field `yaml:"result"`
}

// Field documents one field.
type Field struct {
	Type        string           `yaml:"type"`
	Nullable    string           `yaml:"nullable"`
	Always      string           `yaml:"always"`
	Description string           `yaml:"description"`
	Shape       string           `yaml:"shape"`
	Fields      map[string]Field `yaml:"fields"`
	Items       *Field           `yaml:"items"`

	// Origin is, for a field that a shape gives, the shape and the field's
	// path in it, such as "shape status.open_prs[]"; "" otherwise. Tests use
	// it: a shape's field is documented once, so it counts as seen once any
	// site of the shape produces it.
	Origin string `yaml:"-"`
}

// Finding is one entry of the findings catalogue.
type Finding struct {
	Code     string   `yaml:"code"`
	Subjects []string `yaml:"subjects"`
	Hint     string   `yaml:"hint"`
}

// Hint is one entry of the hints or refusals catalogue.
type Hint struct {
	Code string `yaml:"code"`
	Hint string `yaml:"hint"`
}

// Warning is one entry of the warnings catalogue.
type Warning struct {
	Code        string `yaml:"code"`
	Description string `yaml:"description"`
}

type commonFile struct {
	Envelope map[string]Field `yaml:"envelope"`
	Shapes   map[string]shape `yaml:"shapes"`
	Findings []Finding        `yaml:"findings"`
	Hints    []Hint           `yaml:"hints"`
	Warnings []Warning        `yaml:"warnings"`
	Refusals []Hint           `yaml:"refusals"`
}

type shape struct {
	Description string           `yaml:"description"`
	Fields      map[string]Field `yaml:"fields"`
}

var (
	once    sync.Once
	loaded  *Doc
	loadErr error
)

// Load parses the embedded document once, expanding every shape.
func Load() (*Doc, error) {
	once.Do(func() {
		var problems []string
		loaded, problems = parse(files)
		if len(problems) > 0 {
			loaded, loadErr = nil, fmt.Errorf("the JSON reference document: %s", strings.Join(problems, "; "))
		}
	})
	return loaded, loadErr
}

// parse reads every .yaml file in fsys as one document, and returns every
// way the files break the document's rules.
func parse(fsys fs.FS) (*Doc, []string) {
	var problems []string
	bad := func(format string, a ...any) { problems = append(problems, fmt.Sprintf(format, a...)) }
	paths, err := fs.Glob(fsys, "*.yaml")
	if err != nil || len(paths) == 0 {
		return nil, []string{"no .yaml files"}
	}
	decode := func(path string, v any) bool {
		data, err := fs.ReadFile(fsys, path)
		if err == nil {
			dec := yaml.NewDecoder(bytes.NewReader(data))
			dec.KnownFields(true)
			err = dec.Decode(v)
		}
		if err != nil {
			bad("%s: %v", path, err)
			return false
		}
		return true
	}
	doc := &Doc{Commands: map[string]Command{}}
	var shapes map[string]shape
	sawCommon := false
	for _, path := range paths {
		name := strings.TrimSuffix(path, ".yaml")
		if name == "common" {
			var f commonFile
			if !decode(path, &f) {
				continue
			}
			sawCommon = true
			if f.Envelope == nil || f.Shapes == nil || f.Findings == nil || f.Hints == nil || f.Warnings == nil || f.Refusals == nil {
				bad("common.yaml needs envelope, shapes, findings, hints, warnings and refusals")
			}
			doc.Envelope, shapes = f.Envelope, f.Shapes
			doc.Findings, doc.Hints, doc.Warnings, doc.Refusals = f.Findings, f.Hints, f.Warnings, f.Refusals
			continue
		}
		var c Command
		if !decode(path, &c) {
			continue
		}
		if c.Command != name {
			bad("%s is for command %q, which goes in %s.yaml", path, c.Command, c.Command)
			continue
		}
		if strings.TrimSpace(c.Description) == "" || c.Result == nil {
			bad("%s needs command, description and result", path)
		}
		doc.Commands[name] = c
	}
	if !sawCommon {
		bad("no common.yaml")
	}

	// Expand every shape reference, recursively.
	used := map[string]bool{}
	var expand func(path string, f Field, depth int, origin string) Field
	expand = func(path string, f Field, depth int, origin string) Field {
		f.Origin = origin
		if f.Shape != "" {
			origin = "shape " + f.Shape
			s, ok := shapes[f.Shape]
			switch {
			case !ok:
				bad("%s: shape %q isn't in common.yaml's shapes", path, f.Shape)
			case f.Type != "object" || f.Fields != nil:
				bad("%s: a field with a shape has type object and no fields of its own", path)
			case depth > 10:
				bad("%s: shape %q refers to itself", path, f.Shape)
				return f
			default:
				used[f.Shape] = true
				f.Fields = s.Fields
			}
			f.Shape = ""
		}
		if f.Fields != nil {
			fields := map[string]Field{}
			for name, field := range f.Fields {
				sub := ""
				if origin != "" {
					sub = origin + "." + name
				}
				fields[name] = expand(path+"."+name, field, depth+1, sub)
			}
			f.Fields = fields
		}
		if f.Items != nil {
			sub := ""
			switch {
			case origin != "":
				sub = origin + "[]"
			case f.Items.Shape != "":
				// An item of a shape is documented by the shape, so an
				// array that is always empty, such as adp adr's writes,
				// counts as seen once another site produced that item.
				sub = "items of shape " + f.Items.Shape
			}
			items := expand(path+"[]", *f.Items, depth+1, sub)
			f.Items = &items
		}
		return f
	}
	for name, s := range shapes {
		if strings.TrimSpace(s.Description) == "" || len(s.Fields) == 0 {
			bad("shape %q needs a description and fields", name)
		}
	}
	for name, f := range doc.Envelope {
		doc.Envelope[name] = expand(name, f, 0, "")
	}
	for name, c := range doc.Commands {
		result := map[string]Field{}
		for field, f := range c.Result {
			result[field] = expand(name+": result."+field, f, 0, "")
		}
		c.Result = result
		doc.Commands[name] = c
	}
	for name := range shapes {
		if !used[name] {
			bad("shape %q is never used", name)
		}
	}

	// Check every field.
	var check func(path string, f Field)
	check = func(path string, f Field) {
		if !slices.Contains([]string{"string", "integer", "boolean", "object", "array"}, f.Type) {
			bad("%s: type %q", path, f.Type)
		}
		if f.Always != "true" && f.Always != "false" {
			bad("%s: always must be \"true\" or \"false\", is %q", path, f.Always)
		}
		if f.Nullable != "" && f.Nullable != "true" && f.Nullable != "false" {
			bad("%s: nullable must be \"true\" or \"false\", is %q", path, f.Nullable)
		}
		if strings.TrimSpace(f.Description) == "" {
			bad("%s: no description", path)
		}
		if (f.Fields != nil) != (f.Type == "object" && path != "result") {
			bad("%s: fields go with type object", path)
		}
		if (f.Items != nil) != (f.Type == "array") {
			bad("%s: items go with type array", path)
		}
		for name, sub := range f.Fields {
			check(path+"."+name, sub)
		}
		if f.Items != nil {
			check(path+"[]", *f.Items)
		}
	}
	for name, f := range doc.Envelope {
		check(name, f)
	}
	for name, c := range doc.Commands {
		for field, f := range c.Result {
			check(name+": result."+field, f)
		}
	}
	sort.Strings(problems)
	return doc, problems
}

// Field looks up a path's documentation, such as "result.writes[].op", in a
// command's output. A path starting with result. is looked up in the
// command's result fields, any other in the envelope.
func (d *Doc) Field(command, path string) (Field, bool) {
	var fields map[string]Field
	var f Field
	for i, name := range strings.Split(path, ".") {
		name, arrays := strings.CutSuffix(name, "[]")
		switch {
		case i == 0:
			fields = d.Envelope
		case i == 1 && strings.HasPrefix(path, "result."):
			c, ok := d.Commands[command]
			if !ok {
				return Field{}, false
			}
			fields = c.Result
		default:
			fields = f.Fields
		}
		var ok bool
		if f, ok = fields[name]; !ok {
			return Field{}, false
		}
		if arrays {
			if f.Items == nil {
				return Field{}, false
			}
			f = *f.Items
		}
	}
	return f, true
}

// Section returns the reference section for one document: a key for each
// field present, by its path, with its description. command is the
// envelope's command. The document is described as it marshals to JSON; its
// own reference field, if any, isn't described.
//
// A path with no description is an error naming the path: a bug in adp, not
// something to guess.
func (d *Doc) Section(command string, document any) (map[string]string, error) {
	data, err := json.Marshal(document)
	if err != nil {
		return nil, err
	}
	var top map[string]any
	if err := json.Unmarshal(data, &top); err != nil {
		return nil, err
	}
	delete(top, "reference")
	section := map[string]string{}
	var errs []error
	var walk func(path string, v any)
	walk = func(path string, v any) {
		switch v := v.(type) {
		case map[string]any:
			for k, e := range v {
				p := k
				if path != "" {
					p = path + "." + k
				}
				if _, done := section[p]; !done {
					f, ok := d.Field(command, p)
					if !ok {
						errs = append(errs, fmt.Errorf("%s has no description", p))
						continue
					}
					section[p] = f.Description
				}
				walk(p, e)
			}
		case []any:
			for _, e := range v {
				walk(path+"[]", e)
			}
		}
	}
	walk("", top)
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return section, nil
}
