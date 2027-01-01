package reference

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// TestLoad checks that the embedded document loads with no problems.
func TestLoad(t *testing.T) {
	d, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []string{"list", "check", "quickfix", "implement", "closeout", "abandon", "pr", "adr", "spec", "design", "tickets"} {
		if _, ok := d.Commands[c]; !ok {
			t.Errorf("no command %q", c)
		}
	}
}

const common = `envelope:
  version:
    type: "string"
    always: "true"
    description: "The version."
  command:
    type: "string"
    always: "true"
    description: "The command."
  result:
    type: "object"
    always: "false"
    description: "The answer."
  error:
    type: "object"
    always: "false"
    description: "The error."
    fields:
      message:
        type: "string"
        always: "true"
        description: "The message."
shapes:
  pair:
    description: "A pair."
    fields:
      a:
        type: "integer"
        always: "true"
        description: "A."
      b:
        type: "integer"
        always: "false"
        description: "B."
`

const list = `command: "list"
description: "List."
result:
  p:
    type: "object"
    nullable: "true"
    always: "true"
    description: "A pair."
    shape: "pair"
  ps:
    type: "array"
    always: "true"
    description: "Pairs."
    items:
      type: "object"
      always: "true"
      description: "One pair."
      shape: "pair"
  ns:
    type: "array"
    always: "true"
    description: "Numbers."
    items:
      type: "integer"
      always: "true"
      description: "A number."
`

func parseFiles(files map[string]string) (*Doc, []string) {
	fsys := fstest.MapFS{}
	for name, text := range files {
		fsys[name+".yaml"] = &fstest.MapFile{Data: []byte(text)}
	}
	return parse(fsys)
}

func testDoc(t *testing.T) *Doc {
	t.Helper()
	d, problems := parseFiles(map[string]string{"common": common, "list": list})
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	return d
}

// TestDocumentRules checks that the loader enforces the document's rules:
// one file per command, named for it, and shape references that resolve.
func TestDocumentRules(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  string // a problem containing this; "" for none
	}{
		{"valid", map[string]string{"common": common, "list": list}, ""},
		{"no common", map[string]string{"list": list}, "no common.yaml"},
		{"unresolved shape", map[string]string{"common": common, "list": strings.Replace(list, `shape: "pair"`, `shape: "nope"`, 1)},
			`shape "nope" isn't in common.yaml's shapes`},
		{"shape with own fields", map[string]string{"common": common, "list": strings.Replace(list, "    shape: \"pair\"\n", "    shape: \"pair\"\n    fields: {}\n", 1)},
			"has type object and no fields of its own"},
		{"unused shape", map[string]string{"common": common, "list": strings.ReplaceAll(list, "shape: \"pair\"", "fields: {x: {type: \"string\", always: \"true\", description: \"X.\"}}")},
			`shape "pair" is never used`},
		{"command in the wrong file", map[string]string{"common": common, "list": list, "check": list},
			`check.yaml is for command "list", which goes in list.yaml`},
		{"command in common", map[string]string{"common": common + "command: \"x\"\n", "list": list}, "field command not found"},
		{"shapes outside common", map[string]string{"common": common, "list": list + "shapes: {}\n"}, "field shapes not found"},
		{"no description", map[string]string{"common": common, "list": strings.Replace(list, `description: "Numbers."`, `description: ""`, 1)},
			"list: result.ns: no description"},
		{"bad type", map[string]string{"common": common, "list": strings.Replace(list, `type: "integer"`, `type: "number"`, 1)},
			`list: result.ns[]: type "number"`},
		// #94's spec J13: the catalogues are the CLI's code, not the document's.
		{"findings catalogue", map[string]string{"common": common + "findings: []\n", "list": list}, "field findings not found"},
		{"hints catalogue", map[string]string{"common": common + "hints: []\n", "list": list}, "field hints not found"},
		{"warnings catalogue", map[string]string{"common": common + "warnings: []\n", "list": list}, "field warnings not found"},
		{"refusals catalogue", map[string]string{"common": common + "refusals: []\n", "list": list}, "field refusals not found"},
		{"bad always", map[string]string{"common": common, "list": strings.Replace(list, `always: "true"`, `always: "yes"`, 1)},
			`always must be "true" or "false"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, problems := parseFiles(c.files)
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

// TestSection checks the reference section's paths (spec §2.1).
func TestSection(t *testing.T) {
	d := testDoc(t)
	cases := []struct {
		name    string
		command string
		doc     string
		want    []string
	}{
		{"null object", "list", `{"version": "1", "command": "list", "result": {"p": null, "ps": [], "ns": []}}`,
			[]string{"command", "result", "result.ns", "result.p", "result.ps", "version"}},
		{"elements share keys", "list", `{"version": "1", "command": "list", "result": {"p": {"a": 1}, "ps": [{"a": 1}, {"a": 2, "b": 3}], "ns": [1, 2]}}`,
			[]string{"command", "result", "result.ns", "result.p", "result.p.a", "result.ps", "result.ps[].a", "result.ps[].b", "version"}},
		{"error, parse failure", "adp", `{"version": "1", "command": "adp", "error": {"message": "unknown flag"}}`,
			[]string{"command", "error", "error.message", "version"}},
		{"reference isn't described", "list", `{"version": "1", "command": "list", "result": {"p": null, "ps": [], "ns": []}, "reference": {"x": "y"}}`,
			[]string{"command", "result", "result.ns", "result.p", "result.ps", "version"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := d.Section(c.command, json.RawMessage(c.doc))
			if err != nil {
				t.Fatal(err)
			}
			if keys := slices.Sorted(maps.Keys(got)); !slices.Equal(keys, c.want) {
				t.Errorf("keys %q, want %q", keys, c.want)
			}
			for k, v := range got {
				if v == "" {
					t.Errorf("%s has no description", k)
				}
			}
		})
	}
	sec, _ := d.Section("list", json.RawMessage(`{"version": "1", "command": "list", "result": {"ps": [{"a": 1}]}}`))
	if sec["result.ps[].a"] != "A." || sec["result.ps"] != "Pairs." {
		t.Errorf("descriptions: %q", sec)
	}
}

// TestSectionUndocumented checks that a path with no description is an
// error naming the path, not a guess.
func TestSectionUndocumented(t *testing.T) {
	d := testDoc(t)
	for command, doc := range map[string]string{
		"list":  `{"version": "1", "command": "list", "result": {"q": 1}}`,
		"list ": `{"version": "1", "command": "list", "result": {"ps": [{"c": 1}]}}`,
		"nope":  `{"version": "1", "command": "nope", "result": {"p": null}}`,
	} {
		_, err := d.Section(strings.TrimSpace(command), json.RawMessage(doc))
		if err == nil || !strings.Contains(err.Error(), "result.") {
			t.Errorf("%s: err %v, want one naming the path", doc, err)
		}
	}
}

func TestField(t *testing.T) {
	d := testDoc(t)
	for path, want := range map[string]string{"version": "The version.", "error.message": "The message.", "result.ps[].b": "B.", "result.ns": "Numbers."} {
		f, ok := d.Field("list", path)
		if !ok || f.Description != want {
			t.Errorf("%s: %v %q, want %q", path, ok, f.Description, want)
		}
	}
	if _, ok := d.Field("list", "result.ps[].c"); ok {
		t.Error("result.ps[].c found")
	}
}

// pointsAway says how a field's description points to something the output
// doesn't carry, or "" when it doesn't: a section mark, the word below or
// above, or a quoted command form such as "list <N>" (#94's design, Each
// description stands alone). It's a lint: a review still judges whether a
// description stands alone.
func pointsAway(description string, commands []string) string {
	if strings.Contains(description, "§") {
		return "a section mark"
	}
	for _, w := range strings.FieldsFunc(strings.ToLower(description), func(r rune) bool {
		return !('a' <= r && r <= 'z')
	}) {
		if w == "below" || w == "above" {
			return "the word " + w
		}
	}
	for _, c := range commands {
		if strings.Contains(description, `"`+c+" ") {
			return "the command form " + `"` + c + ` …"`
		}
	}
	return ""
}

func TestPointsAway(t *testing.T) {
	commands := []string{"list", "tickets"}
	for _, c := range []struct {
		description string
		points      bool
	}{
		{"The issue's number.", false},
		{`The command run, such as "list".`, false},
		{"Its status, as adp list gives it.", false},
		{"The kind (adp.md §5 Issue kinds).", true},
		{"One of those in hints below.", true},
		{"See the description Above.", true},
		{`The issue, as "list <N>" gives it.`, true},
		{`For "tickets <N>", the slice.`, true},
		{"The path that holds devdocs/, such as libs/x.", false},
	} {
		if got := pointsAway(c.description, commands) != ""; got != c.points {
			t.Errorf("%q: points away %v, want %v", c.description, got, c.points)
		}
	}
}

// TestDescriptionsStandAlone fails each field description in the document
// that points to something the output doesn't carry: a catalogue, another
// command's output, a form's prose, or a spec section. Shapes are checked
// where they're used, since expansion copies their fields there.
func TestDescriptionsStandAlone(t *testing.T) {
	d, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	commands := slices.Sorted(maps.Keys(d.Commands))
	var walk func(where string, f Field)
	walk = func(where string, f Field) {
		if why := pointsAway(f.Description, commands); why != "" {
			if f.Origin != "" {
				where = f.Origin
			}
			t.Errorf("%s: description has %s: %q", where, why, f.Description)
		}
		for name, sub := range f.Fields {
			walk(where+"."+name, sub)
		}
		if f.Items != nil {
			walk(where+"[]", *f.Items)
		}
	}
	for name, f := range d.Envelope {
		walk(name, f)
	}
	for _, c := range commands {
		for name, f := range d.Commands[c].Result {
			walk(c+": result."+name, f)
		}
	}
}
