package cli

import (
	"maps"
	"slices"
	"sort"
	"strings"
	"testing"

	"adp/internal/plan"
	"adp/internal/reference"
	"adp/internal/rules"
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
func (d refDoc) check(t *testing.T, doc map[string]any, seen map[string]bool) {
	t.Helper()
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

// TestCatalogue checks the reference document's findings against the CLI's
// catalogue, code by code and hint by hint (spec §4, criterion 3).
func TestCatalogue(t *testing.T) {
	doc := readReference(t)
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
	a := reference.Field{Type: "integer", Always: "true", Description: "A.", Origin: "shape pair.a"}
	pair := func(origin string) reference.Field {
		return reference.Field{Type: "object", Always: "true", Description: "A pair.", Origin: origin, Fields: map[string]reference.Field{"a": a}}
	}
	d := refDoc{&reference.Doc{
		Envelope: map[string]reference.Field{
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
	d.check(t, map[string]any{"command": "list", "result": map[string]any{"p": map[string]any{"a": 1.0}, "q": map[string]any{}},
		"reference": map[string]any{"command": "c", "result": "r", "result.p": "p", "result.p.a": "a", "result.q": "q"}}, seen)
	got := d.unseen(seen)
	if !slices.Equal(got, []string{"list: result.own"}) {
		t.Errorf("unseen %q, want only the command's own field", got)
	}
}
