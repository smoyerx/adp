package cli

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"adp/internal/plan"
	"adp/internal/rules"
)

// The JSON reference document, the directory references/adp-json/: one
// file, common.yaml, for what every command shares, and one file per command
// (#32's spec §2.1, design: The JSON reference document). The loader reads
// them as one document, with every shape reference expanded.
type refDoc struct {
	Envelope map[string]refField
	Commands map[string]refCommand
	Findings []refFinding
	Hints    []refHint
	Warnings []refWarning
	Refusals []refHint
}

// refFile is one file of the directory, decoded strictly.
type refFile struct {
	Envelope map[string]refField   `yaml:"envelope"`
	Shapes   map[string]refShape   `yaml:"shapes"`
	Commands map[string]refCommand `yaml:"commands"`
	Findings []refFinding          `yaml:"findings"`
	Hints    []refHint             `yaml:"hints"`
	Warnings []refWarning          `yaml:"warnings"`
	Refusals []refHint             `yaml:"refusals"`
}

type refHint struct {
	Code string `yaml:"code"`
	Hint string `yaml:"hint"`
}

type refWarning struct {
	Code        string `yaml:"code"`
	Description string `yaml:"description"`
}

type refShape struct {
	Description string              `yaml:"description"`
	Fields      map[string]refField `yaml:"fields"`
}

type refCommand struct {
	Command     string              `yaml:"command"`
	Description string              `yaml:"description"`
	Result      map[string]refField `yaml:"result"`
}

type refField struct {
	Type        string              `yaml:"type"`
	Nullable    string              `yaml:"nullable"`
	Always      string              `yaml:"always"`
	Description string              `yaml:"description"`
	Shape       string              `yaml:"shape"`
	Fields      map[string]refField `yaml:"fields"`
	Items       *refField           `yaml:"items"`

	// Origin is, for a field that a shape gives, the shape and the field's
	// path in it, such as "shape status.open_prs[]"; "" otherwise. A shape's
	// field is documented once, so it counts as seen once any site of the
	// shape produces it.
	Origin string `yaml:"-"`
}

type refFinding struct {
	Code     string   `yaml:"code"`
	Subjects []string `yaml:"subjects"`
	Hint     string   `yaml:"hint"`
}

const referenceDir = "../../references/adp-json"

// readReference reads the directory as one document. It returns every way
// the files break the directory's rules; field checks come after, in
// loadReference.
func readReference(dir string) (*refDoc, []string) {
	var problems []string
	bad := func(format string, a ...any) { problems = append(problems, fmt.Sprintf(format, a...)) }
	paths, err := filepath.Glob(filepath.Join(dir, "*.yaml"))
	if err != nil || len(paths) == 0 {
		return nil, []string{fmt.Sprintf("%s: no .yaml files", dir)}
	}
	doc := &refDoc{Commands: map[string]refCommand{}}
	var shapes map[string]refShape
	formFile := map[string]string{}
	sawCommon := false
	for _, path := range paths {
		name := strings.TrimSuffix(filepath.Base(path), ".yaml")
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, []string{err.Error()}
		}
		dec := yaml.NewDecoder(bytes.NewReader(data))
		dec.KnownFields(true)
		var f refFile
		if err := dec.Decode(&f); err != nil {
			return nil, []string{fmt.Sprintf("%s: %v", path, err)}
		}
		if name == "common" {
			sawCommon = true
			if f.Envelope == nil || f.Shapes == nil || f.Findings == nil || f.Hints == nil || f.Warnings == nil || f.Refusals == nil {
				bad("common.yaml needs envelope, shapes, findings, hints, warnings and refusals")
			}
			if f.Commands != nil {
				bad("common.yaml holds no commands; each command's forms go in its own file")
			}
			doc.Envelope, shapes, doc.Findings, doc.Hints, doc.Warnings, doc.Refusals = f.Envelope, f.Shapes, f.Findings, f.Hints, f.Warnings, f.Refusals
			continue
		}
		if f.Envelope != nil || f.Shapes != nil || f.Findings != nil || f.Hints != nil || f.Warnings != nil || f.Refusals != nil {
			bad("%s.yaml: envelope, shapes, findings, hints, warnings and refusals go only in common.yaml", name)
		}
		if len(f.Commands) == 0 {
			bad("%s.yaml has no commands", name)
		}
		for form, c := range f.Commands {
			if prev, ok := formFile[form]; ok {
				bad("command form %q is in both %s.yaml and %s.yaml", form, prev, name)
				continue
			}
			formFile[form] = name
			if c.Command != name {
				bad("%s.yaml: command form %q is for command %q, which goes in %s.yaml", name, form, c.Command, c.Command)
			}
			doc.Commands[form] = c
		}
	}
	if !sawCommon {
		bad("%s: no common.yaml", dir)
	}

	// Expand every shape reference, recursively.
	used := map[string]bool{}
	var expand func(path string, f refField, depth int, origin string) refField
	expand = func(path string, f refField, depth int, origin string) refField {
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
			fields := map[string]refField{}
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
	for form, c := range doc.Commands {
		result := map[string]refField{}
		for name, f := range c.Result {
			result[name] = expand(form+": result."+name, f, 0, "")
		}
		c.Result = result
		doc.Commands[form] = c
	}
	for name := range shapes {
		if !used[name] {
			bad("shape %q is never used", name)
		}
	}
	sort.Strings(problems)
	return doc, problems
}

func loadReference(t *testing.T) *refDoc {
	t.Helper()
	doc, problems := readReference(referenceDir)
	for _, p := range problems {
		t.Error(p)
	}
	if doc == nil || len(problems) > 0 {
		t.FailNow()
	}
	var check func(path string, f refField)
	check = func(path string, f refField) {
		if !slices.Contains([]string{"string", "integer", "boolean", "object", "array"}, f.Type) {
			t.Errorf("%s: type %q", path, f.Type)
		}
		if f.Always != "true" && f.Always != "false" {
			t.Errorf("%s: always must be \"true\" or \"false\", is %q", path, f.Always)
		}
		if f.Nullable != "" && f.Nullable != "true" && f.Nullable != "false" {
			t.Errorf("%s: nullable must be \"true\" or \"false\", is %q", path, f.Nullable)
		}
		if strings.TrimSpace(f.Description) == "" {
			t.Errorf("%s: no description", path)
		}
		if (f.Fields != nil) != (f.Type == "object" && path != "result") {
			t.Errorf("%s: fields go with type object", path)
		}
		if (f.Items != nil) != (f.Type == "array") {
			t.Errorf("%s: items go with type array", path)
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
	for form, c := range doc.Commands {
		if c.Command == "" || c.Description == "" || c.Result == nil {
			t.Errorf("command form %q needs command, description and result", form)
		}
		for name, f := range c.Result {
			check(form+": result."+name, f)
		}
	}
	return doc
}

// lookup finds the documented field for a JSON path in a command form.
func (d *refDoc) lookup(form string, path []string) (refField, bool) {
	var fields map[string]refField
	var f refField
	for i, name := range path {
		switch {
		case i == 0:
			fields = d.Envelope
		case i == 1 && path[0] == "result":
			fields = d.Commands[form].Result
		case name == "[]":
			if f.Items == nil {
				return refField{}, false
			}
			f = *f.Items
			fields = f.Fields
			continue
		default:
			fields = f.Fields
		}
		var ok bool
		if f, ok = fields[name]; !ok {
			return refField{}, false
		}
	}
	return f, true
}

func key(form string, path []string) string {
	if len(path) > 1 && path[0] == "result" {
		return form + ": " + strings.Join(path, ".")
	}
	return strings.Join(path, ".")
}

// check verifies that every field in a JSON document is documented with its
// type, and records the fields seen.
func (d *refDoc) check(t *testing.T, form string, doc map[string]any, seen map[string]bool) {
	t.Helper()
	var walk func(path []string, v any)
	walk = func(path []string, v any) {
		f, ok := d.lookup(form, path)
		if !ok {
			t.Errorf("%s isn't in the reference document", key(form, path))
			return
		}
		seen[key(form, path)] = true
		if f.Origin != "" {
			seen[f.Origin] = true
		}
		var got string
		switch v := v.(type) {
		case nil:
			if f.Nullable != "true" {
				t.Errorf("%s is null, but not nullable", key(form, path))
			}
			return
		case string:
			got = "string"
		case bool:
			got = "boolean"
		case float64:
			got = "integer"
			if v != float64(int64(v)) {
				got = "number"
			}
		case []any:
			got = "array"
			for _, e := range v {
				walk(append(slices.Clone(path), "[]"), e)
			}
		case map[string]any:
			got = "object"
			for k, e := range v {
				walk(append(slices.Clone(path), k), e)
			}
		}
		if got != f.Type {
			t.Errorf("%s is %s, documented as %s", key(form, path), got, f.Type)
		}
	}
	for k, v := range doc {
		walk([]string{k}, v)
	}
}

// checkAllSeen fails for any documented field no row produced.
func (d *refDoc) checkAllSeen(t *testing.T, seen map[string]bool) {
	t.Helper()
	for _, m := range d.unseen(seen) {
		t.Errorf("%s is documented, but no scenario row produced it", m)
	}
}

// unseen lists the documented fields no row produced. A field a shape gives
// is seen once any site of the shape produced it.
func (d *refDoc) unseen(seen map[string]bool) []string {
	var missing []string
	var walk func(form string, path []string, f refField)
	walk = func(form string, path []string, f refField) {
		if !seen[key(form, path)] && (f.Origin == "" || !seen[f.Origin]) {
			missing = append(missing, key(form, path))
		}
		for name, sub := range f.Fields {
			walk(form, append(slices.Clone(path), name), sub)
		}
		if f.Items != nil {
			walk(form, append(slices.Clone(path), "[]"), *f.Items)
		}
	}
	for name, f := range d.Envelope {
		walk("", []string{name}, f)
	}
	for form, c := range d.Commands {
		for name, f := range c.Result {
			walk(form, []string{"result", name}, f)
		}
	}
	sort.Strings(missing)
	return missing
}

// TestCatalogue checks the reference document's findings against the CLI's
// catalogue, code by code and hint by hint (spec §4, criterion 3).
func TestCatalogue(t *testing.T) {
	doc := loadReference(t)
	if len(doc.Findings) != len(rules.Catalogue) {
		t.Errorf("the reference has %d findings, the CLI %d", len(doc.Findings), len(rules.Catalogue))
	}
	for i := 0; i < min(len(doc.Findings), len(rules.Catalogue)); i++ {
		got, want := doc.Findings[i], rules.Catalogue[i]
		if got.Code != want.Code || got.Hint != want.Hint || !slices.Equal(got.Subjects, want.Subjects) {
			t.Errorf("finding %d: reference %+v, CLI %+v", i, got, want)
		}
	}
	// The write commands' hints and warnings (#32's design, Hints and
	// warnings).
	var hints, warnings []string
	for _, h := range doc.Hints {
		hints = append(hints, h.Code+": "+h.Hint)
	}
	for _, w := range doc.Warnings {
		warnings = append(warnings, w.Code+": "+w.Description)
	}
	var wantHints, wantWarnings []string
	for _, h := range plan.Hints {
		wantHints = append(wantHints, h.Code+": "+h.Hint)
	}
	for _, w := range plan.Warnings {
		wantWarnings = append(wantWarnings, w.Code+": "+w.Description)
	}
	if !slices.Equal(hints, wantHints) {
		t.Errorf("hints:\n  reference %q\n  CLI       %q", hints, wantHints)
	}
	if !slices.Equal(warnings, wantWarnings) {
		t.Errorf("warnings:\n  reference %q\n  CLI       %q", warnings, wantWarnings)
	}
	// adp pr's refusals that aren't findings, and adp check's
	// closing-keyword failure (#32's spec §2.5, §2.7).
	var refusals, wantRefusals []string
	for _, r := range doc.Refusals {
		refusals = append(refusals, r.Code+": "+r.Hint)
	}
	for _, r := range rules.Refusals {
		wantRefusals = append(wantRefusals, r.Code+": "+r.Hint)
	}
	if !slices.Equal(refusals, wantRefusals) {
		t.Errorf("refusals:\n  reference %q\n  CLI       %q", refusals, wantRefusals)
	}
}

// TestShapeFieldsSeenOnce checks that a field a shape gives counts as seen
// once any site of the shape produces it, while a command's own fields are
// still checked at each site.
func TestShapeFieldsSeenOnce(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{"common": `envelope:
  result:
    type: "object"
    always: "false"
    description: "The answer."
shapes:
  pair:
    description: "A pair."
    fields:
      a:
        type: "integer"
        always: "true"
        description: "A."
findings: []
hints: []
warnings: []
refusals: []
`, "list": `commands:
  "list":
    command: "list"
    description: "List."
    result:
      p:
        type: "object"
        always: "true"
        description: "A pair."
        shape: "pair"
      q:
        type: "object"
        always: "true"
        description: "Another pair."
        shape: "pair"
      own:
        type: "integer"
        always: "false"
        description: "The command's own field."
`}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name+".yaml"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	doc, problems := readReference(dir)
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	seen := map[string]bool{}
	doc.check(t, "list", map[string]any{"result": map[string]any{"p": map[string]any{"a": 1.0}, "q": map[string]any{}}}, seen)
	got := doc.unseen(seen)
	if !slices.Equal(got, []string{"list: result.own"}) {
		t.Errorf("unseen %q, want only the command's own field", got)
	}
}

// TestReferenceDirectoryRules checks that the loader enforces the directory's
// rules: one home per command form, and shape references that resolve.
func TestReferenceDirectoryRules(t *testing.T) {
	const common = `envelope:
  result:
    type: "object"
    always: "false"
    description: "The answer."
shapes:
  pair:
    description: "A pair."
    fields:
      a:
        type: "integer"
        always: "true"
        description: "A."
findings: []
hints: []
warnings: []
refusals: []
`
	const list = `commands:
  "list":
    command: "list"
    description: "List."
    result:
      p:
        type: "object"
        always: "true"
        description: "A pair."
        shape: "pair"
`
	cases := []struct {
		name  string
		files map[string]string
		want  string // a problem containing this; "" for none
	}{
		{"valid", map[string]string{"common": common, "list": list}, ""},
		{"no common", map[string]string{"list": list}, "no common.yaml"},
		{"unresolved shape", map[string]string{"common": common, "list": strings.Replace(list, `"pair"`, `"nope"`, 1)},
			`shape "nope" isn't in common.yaml's shapes`},
		{"shape with own fields", map[string]string{"common": common, "list": list + "        fields: {}\n"},
			"has type object and no fields of its own"},
		{"unused shape", map[string]string{"common": common, "list": strings.Replace(list, "        shape: \"pair\"\n", "", 1)},
			`shape "pair" is never used`},
		{"form in two files", map[string]string{"common": common, "list": list, "check": strings.Replace(list, `command: "list"`, `command: "check"`, 1)},
			`command form "list" is in both`},
		{"form in the wrong file", map[string]string{"common": common, "list": list, "check": strings.Replace(list, `"list":`, `"list --x":`, 1)},
			`command form "list --x" is for command "list", which goes in list.yaml`},
		{"commands in common", map[string]string{"common": common + list, "list": list}, "common.yaml holds no commands"},
		{"shapes outside common", map[string]string{"common": common, "list": list + "shapes: {}\n"},
			"go only in common.yaml"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, text := range c.files {
				if err := os.WriteFile(filepath.Join(dir, name+".yaml"), []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			_, problems := readReference(dir)
			if c.want == "" {
				if len(problems) > 0 {
					t.Fatalf("problems: %q", problems)
				}
				return
			}
			found := false
			for _, p := range problems {
				found = found || strings.Contains(p, c.want)
			}
			if !found {
				t.Errorf("want a problem containing %q, got %q", c.want, problems)
			}
		})
	}
}
