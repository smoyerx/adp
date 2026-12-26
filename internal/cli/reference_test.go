package cli

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/smoyerx/adp"
	"github.com/smoyerx/adp/internal/reference"
)

// refDoc is the JSON reference document (internal/reference), with the
// checks the scenario rows make against it.
type refDoc struct{ *reference.Doc }

func readReference(t *testing.T) refDoc {
	t.Helper()
	doc, err := reference.Load()
	if err != nil {
		t.Fatal(err)
	}
	return refDoc{doc}
}

// lookup finds the documented field for a JSON path in a command's output.
func (d refDoc) lookup(command string, path []string) (reference.Field, bool) {
	return d.Field(command, joinPath(path))
}

// joinPath joins a path's names with ".", writing each array as "[]" after
// its field's name, such as "result.writes[].op".
func joinPath(path []string) string {
	var b strings.Builder
	for i, name := range path {
		if i > 0 && name != "[]" {
			b.WriteByte('.')
		}
		b.WriteString(name)
	}
	return b.String()
}

func key(command string, path []string) string {
	if len(path) > 1 && path[0] == "result" {
		return command + ": " + joinPath(path)
	}
	return joinPath(path)
}

// check verifies that every field in a JSON document is documented with its
// type, and records the fields seen. command is the document's command.
// It also checks J1: the reference section's keys are exactly the paths of
// the fields present, each with a non-empty description, worked out here by
// a walk of its own.
func (d refDoc) check(t testing.TB, doc map[string]any, seen map[string]bool) {
	t.Helper()
	// V6: the one field fixed across versions (ADR-103-version-field-fixed-across-versions).
	if v, ok := doc["version"].(string); !ok || v != adp.Version() {
		t.Errorf("version = %#v, want the string %q", doc["version"], adp.Version())
	}
	command, _ := doc["command"].(string)
	paths := map[string]bool{}
	var walk func(path []string, v any)
	walk = func(path []string, v any) {
		if path[len(path)-1] != "[]" {
			paths[joinPath(path)] = true
		}
		f, ok := d.lookup(command, path)
		if !ok {
			t.Errorf("%s isn't in the reference document", key(command, path))
			return
		}
		seen[key(command, path)] = true
		if f.Origin != "" {
			seen[f.Origin] = true
		}
		var got string
		switch v := v.(type) {
		case nil:
			if f.Nullable != "true" {
				t.Errorf("%s is null, but not nullable", key(command, path))
			}
			return
		case string:
			got = "string"
			if path[len(path)-1] == "code" && !slices.Contains(Codes(), v) {
				t.Errorf("%s is %q, which isn't in Codes()", key(command, path), v)
			}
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
			t.Errorf("%s is %s, documented as %s", key(command, path), got, f.Type)
		}
	}
	for k, v := range doc {
		if k != "reference" {
			walk([]string{k}, v)
		}
	}

	// J1.
	ref, ok := doc["reference"].(map[string]any)
	if !ok {
		t.Errorf("no reference section: %v", doc["reference"])
		return
	}
	if got, want := slices.Sorted(maps.Keys(ref)), slices.Sorted(maps.Keys(paths)); !slices.Equal(got, want) {
		t.Errorf("reference keys:\n  %q\nwant the paths present:\n  %q", got, want)
	}
	for k, v := range ref {
		if s, _ := v.(string); s == "" {
			t.Errorf("reference %s: %v, want a non-empty description", k, v)
		}
	}
}

// checkAllSeen fails for any documented field no row produced.
func (d refDoc) checkAllSeen(t *testing.T, seen map[string]bool) {
	t.Helper()
	for _, m := range d.unseen(seen) {
		t.Errorf("%s is documented, but no scenario row produced it", m)
	}
}

// unseen lists the documented fields no row produced. A field a shape gives
// is seen once any site of the shape produced it.
func (d refDoc) unseen(seen map[string]bool) []string {
	var missing []string
	var walk func(command string, path []string, f reference.Field)
	walk = func(command string, path []string, f reference.Field) {
		if !seen[key(command, path)] && (f.Origin == "" || !seen[f.Origin]) {
			missing = append(missing, key(command, path))
		}
		for name, sub := range f.Fields {
			walk(command, append(slices.Clone(path), name), sub)
		}
		if f.Items != nil {
			walk(command, append(slices.Clone(path), "[]"), *f.Items)
		}
	}
	for name, f := range d.Envelope {
		walk("", []string{name}, f)
	}
	for command, c := range d.Commands {
		for name, f := range c.Result {
			walk(command, []string{"result", name}, f)
		}
	}
	sort.Strings(missing)
	return missing
}

// TestShapeFieldsSeenOnce checks that a field a shape gives counts as seen
// once any site of the shape produces it, while a command's own fields are
// still checked at each site.
func TestShapeFieldsSeenOnce(t *testing.T) {
	a := reference.Field{Type: "integer", Always: "true", Description: "A.", Origin: "shape pair.a"}
	pair := func(origin string) reference.Field {
		return reference.Field{Type: "object", Always: "true", Description: "A pair.", Origin: origin, Fields: map[string]reference.Field{"a": a}}
	}
	d := refDoc{&reference.Doc{
		Envelope: map[string]reference.Field{
			"version": {Type: "string", Always: "true", Description: "The version."},
			"command": {Type: "string", Always: "true", Description: "The command."},
			"result":  {Type: "object", Always: "false", Description: "The answer."},
		},
		Commands: map[string]reference.Command{"list": {Command: "list", Description: "List.", Result: map[string]reference.Field{
			"p":   pair(""),
			"q":   pair(""),
			"own": {Type: "integer", Always: "false", Description: "The command's own field."},
		}}},
	}}
	seen := map[string]bool{}
	d.check(t, map[string]any{"version": adp.Version(), "command": "list", "result": map[string]any{"p": map[string]any{"a": 1.0}, "q": map[string]any{}},
		"reference": map[string]any{"version": "v", "command": "c", "result": "r", "result.p": "p", "result.p.a": "a", "result.q": "q"}}, seen)
	got := d.unseen(seen)
	if !slices.Equal(got, []string{"list: result.own"}) {
		t.Errorf("unseen %q, want only the command's own field", got)
	}
}

// errorRecorder records the errors a check reports instead of failing.
type errorRecorder struct {
	testing.TB
	errs []string
}

func (r *errorRecorder) Errorf(format string, args ...any) {
	r.errs = append(r.errs, fmt.Sprintf(format, args...))
}

// check fails a code the CLI doesn't give in Codes(), so Codes() stays
// complete (#123's design, adp-bundle and cited codes).
func TestCheckFailsUnknownCode(t *testing.T) {
	d := refDoc{&reference.Doc{
		Envelope: map[string]reference.Field{
			"version": {Type: "string", Always: "true", Description: "The version."},
			"command": {Type: "string", Always: "true", Description: "The command."},
			"error": {Type: "object", Always: "false", Description: "The error.", Fields: map[string]reference.Field{
				"code": {Type: "string", Always: "false", Description: "The code."},
			}},
		},
	}}
	doc := func(code string) map[string]any {
		return map[string]any{"version": adp.Version(), "command": "list", "error": map[string]any{"code": code},
			"reference": map[string]any{"version": "v", "command": "c", "error": "e", "error.code": "c"}}
	}
	r := &errorRecorder{TB: t}
	d.check(r, doc(CodeWriteFailed), map[string]bool{})
	if len(r.errs) > 0 {
		t.Errorf("a known code fails: %q", r.errs)
	}
	d.check(r, doc("write-faild"), map[string]bool{})
	if len(r.errs) != 1 || !strings.Contains(r.errs[0], `"write-faild"`) || !strings.Contains(r.errs[0], "error.code") {
		t.Errorf("errors %q, want one naming error.code and \"write-faild\"", r.errs)
	}
}
