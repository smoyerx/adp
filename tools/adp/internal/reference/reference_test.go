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
findings: []
hints: []
warnings: []
refusals: []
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
