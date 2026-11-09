package cli

import (
	"bytes"
	"os"
	"slices"
	"sort"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"adp/internal/rules"
)

// The JSON reference document, references/adp-json.yaml.
type refDoc struct {
	Envelope map[string]refField   `yaml:"envelope"`
	Commands map[string]refCommand `yaml:"commands"`
	Findings []refFinding          `yaml:"findings"`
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
	Fields      map[string]refField `yaml:"fields"`
	Items       *refField           `yaml:"items"`
}

type refFinding struct {
	Code     string   `yaml:"code"`
	Subjects []string `yaml:"subjects"`
	Hint     string   `yaml:"hint"`
}

const referencePath = "../../references/adp-json.yaml"

func loadReference(t *testing.T) *refDoc {
	t.Helper()
	data, err := os.ReadFile(referencePath)
	if err != nil {
		t.Fatal(err)
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var doc refDoc
	if err := dec.Decode(&doc); err != nil {
		t.Fatalf("%s: %v", referencePath, err)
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
	return &doc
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
	var missing []string
	var walk func(form string, path []string, f refField)
	walk = func(form string, path []string, f refField) {
		if !seen[key(form, path)] {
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
	for _, m := range missing {
		t.Errorf("%s is documented, but no scenario row produced it", m)
	}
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
}
