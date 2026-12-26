package cli

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/smoyerx/adp"
	"github.com/smoyerx/adp/internal/model"
	"github.com/smoyerx/adp/internal/plan"
	"github.com/smoyerx/adp/internal/reference"
)

// runJSON runs adp with args and --json on the base state after given, and
// returns its document and its reference section.
func runJSON(t *testing.T, given func(*fake), args ...string) (Result, map[string]any, map[string]any) {
	t.Helper()
	f := base()
	if given != nil {
		given(f)
	}
	res := Run(context.Background(), append(slices.Clone(args), "--json"), nil, nil, f, f)
	// V1: on a fresh state, --skill-version at the CLI's own version gives
	// the same document and exit status.
	g := base()
	if given != nil {
		given(g)
	}
	if v1 := Run(context.Background(), append(slices.Clone(args), "--json", "--skill-version", adp.Version()), nil, nil, g, g); v1 != res || !slices.Equal(g.calls, f.calls) {
		t.Errorf("V1: with --skill-version %s:\n%+v\nwithout it:\n%+v", adp.Version(), v1, res)
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(res.Stdout), &doc); err != nil {
		t.Fatalf("--json stdout isn't one JSON document: %v\n%s", err, res.Stdout)
	}
	ref, ok := doc["reference"].(map[string]any)
	if !ok {
		t.Fatalf("no reference section:\n%s", res.Stdout)
	}
	readReference(t).check(t, doc, map[string]bool{})
	return res, doc, ref
}

// hasKeys fails for each of want that ref lacks, and each of not it has.
func hasKeys(t *testing.T, ref map[string]any, want, not []string) {
	t.Helper()
	for _, k := range want {
		if _, ok := ref[k]; !ok {
			t.Errorf("reference lacks %s", k)
		}
	}
	for _, k := range not {
		if _, ok := ref[k]; ok {
			t.Errorf("reference has %s", k)
		}
	}
}

// TestReferenceSection runs #94's spec §3.1 rows J2–J10. J1 is checked in
// every JSON row (refDoc.check).
func TestReferenceSection(t *testing.T) {
	t.Run("J2", func(t *testing.T) {
		_, doc, ref := runJSON(t, nil, "list", "10")
		if slices, _ := doc["result"].(map[string]any)["slices"].([]any); len(slices) < 2 {
			t.Fatalf("want several slices, got %v", slices)
		}
		n := 0
		for k := range ref {
			if strings.HasPrefix(k, "result.slices[].id") {
				n++
			}
		}
		if n != 1 {
			t.Errorf("%d keys for result.slices[].id, want 1", n)
		}
	})
	t.Run("J3", func(t *testing.T) {
		_, doc, ref := runJSON(t, nil, "spec")
		if doc["result"].(map[string]any)["target"] != nil {
			t.Fatalf("result.target = %v, want null", doc["result"].(map[string]any)["target"])
		}
		hasKeys(t, ref, []string{"result.target"}, []string{"result.target.number"})
	})
	t.Run("J4", func(t *testing.T) {
		_, doc, ref := runJSON(t, nil, "list")
		if fs, _ := doc["result"].(map[string]any)["findings"].([]any); len(fs) != 0 {
			t.Fatalf("want no findings, got %v", fs)
		}
		hasKeys(t, ref, []string{"result.findings"}, []string{"result.findings[].code"})
	})
	t.Run("J5", func(t *testing.T) {
		problems := []string{"result.findings[].problems", "result.findings[].problems[].line", "result.findings[].problems[].message"}
		_, _, invalid := runJSON(t, withDesign("D4"), "list", "10")
		hasKeys(t, invalid, problems, nil)
		_, _, valid := runJSON(t, nil, "list", "10")
		hasKeys(t, valid, nil, problems)
	})
	t.Run("J6", func(t *testing.T) {
		res, _, ref := runJSON(t, nil, "spec", "5")
		if res.Code != 1 {
			t.Errorf("exit %d, want 1", res.Code)
		}
		got := slices.Sorted(func(yield func(string) bool) {
			for k := range ref {
				if !yield(k) {
					return
				}
			}
		})
		if want := []string{"command", "error", "error.message", "version"}; !slices.Equal(got, want) {
			t.Errorf("keys %q, want %q", got, want)
		}
	})
	t.Run("J7", func(t *testing.T) {
		quickfix30 := and(withBody30, func(f *fake) { f.facts.Issues[30].Labels = []string{model.LabelQuickfix} })
		_, doc, ref := runJSON(t, quickfix30, "spec", "30", "--apply", "--adopt")
		if code := doc["error"].(map[string]any)["code"]; code != "write-plan-changed" {
			t.Fatalf("error.code = %v, want write-plan-changed", code)
		}
		hasKeys(t, ref, []string{"error.code", "error.writes", "error.writes[].write.op", "error.writes[].reason"}, []string{"error.writes[].made", "result"})
	})
	t.Run("J8", func(t *testing.T) {
		for _, args := range [][]string{{"list", "10"}, {"list"}, {"spec", "30"}, {"implement", "11"}} {
			a, _, _ := runJSON(t, nil, args...)
			b, _, _ := runJSON(t, nil, args...)
			if a.Stdout != b.Stdout {
				t.Errorf("%q: two runs differ:\n%s\n%s", args, a.Stdout, b.Stdout)
			}
		}
	})
	t.Run("J9", func(t *testing.T) {
		for _, args := range [][]string{{"list", "10"}, {"list"}, {"spec", "30"}, {"implement", "11"}} {
			res := Run(context.Background(), args, nil, nil, base(), base())
			if strings.Contains(res.Stdout, "reference") || strings.HasPrefix(strings.TrimSpace(res.Stdout), "{") {
				t.Errorf("%q: text output has JSON or a reference section:\n%s", args, res.Stdout)
			}
		}
	})
	t.Run("J10", func(t *testing.T) {
		_, _, one := runJSON(t, nil, "list", "10")
		_, _, overview := runJSON(t, nil, "list")
		a, b := one["result.findings"], overview["result.findings"]
		if a == nil || a != b {
			t.Errorf("result.findings:\n  list 10: %v\n  list:    %v", a, b)
		}
	})
}

// TestWarningHint is #94's spec J11: a warning carries its code's hint, and
// the reference section describes it.
func TestWarningHint(t *testing.T) {
	_, doc, ref := runJSON(t, assignees(11, "ann"), "implement", "11")
	ws, _ := doc["result"].(map[string]any)["warnings"].([]any)
	if len(ws) != 1 {
		t.Fatalf("warnings %v, want one", ws)
	}
	w := ws[0].(map[string]any)
	want := plan.Warning{Code: plan.WarningAssignedToOther}.Hint()
	if w["code"] != plan.WarningAssignedToOther || w["hint"] != want || want == "" {
		t.Errorf("warning %v, want code %s with hint %q", w, plan.WarningAssignedToOther, want)
	}
	hasKeys(t, ref, []string{"result.warnings[].hint"}, nil)
}

// TestReferenceBug checks that a field with no description gives an error
// document, exit status 1, naming the path, rather than a reference section
// that guesses (#94's design, The reference section).
func TestReferenceBug(t *testing.T) {
	doc, err := reference.Load()
	if err != nil {
		t.Fatal(err)
	}
	broken := *doc
	broken.Commands = map[string]reference.Command{}
	for name, c := range doc.Commands {
		broken.Commands[name] = c
	}
	list := broken.Commands["list"]
	list.Result = map[string]reference.Field{}
	for name, f := range doc.Commands["list"].Result {
		if name != "kind" {
			list.Result[name] = f
		}
	}
	broken.Commands["list"] = list
	loadReference = func() (*reference.Doc, error) { return &broken, nil }
	t.Cleanup(func() { loadReference = reference.Load })

	f := base()
	res := Run(context.Background(), []string{"list", "10", "--json"}, nil, nil, f, f)
	var out map[string]any
	if err := json.Unmarshal([]byte(res.Stdout), &out); err != nil {
		t.Fatalf("not one JSON document: %v\n%s", err, res.Stdout)
	}
	msg, _ := out["error"].(map[string]any)["message"].(string)
	if res.Code != 1 || out["result"] != nil || !strings.Contains(msg, "result.kind") || !strings.Contains(msg, "bug in adp") {
		t.Errorf("exit %d:\n%s", res.Code, res.Stdout)
	}
	if ref, _ := out["reference"].(map[string]any); ref["error.message"] == nil {
		t.Errorf("the error document has no reference section:\n%s", res.Stdout)
	}
}
