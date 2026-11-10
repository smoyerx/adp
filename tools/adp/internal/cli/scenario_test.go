package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"adp"
	"adp/internal/gitsnap"
	"adp/internal/model"
	"adp/internal/rules"
)

// fake is a Source over fixed facts, with injectable errors.
type fake struct {
	facts *model.Facts
	prs   map[int]bool
	errs  map[string]error
}

func (f *fake) RequireClone(context.Context) error { return f.errs["RequireClone"] }

func (f *fake) Repo(context.Context) (model.Repo, error) {
	if err := f.errs["Repo"]; err != nil {
		return model.Repo{}, err
	}
	return f.facts.Repo, nil
}

// Issues returns what the real reader would: each issue, its parent, its
// parent's sub-issues and its own sub-issues.
func (f *fake) Issues(_ context.Context, _ model.Repo, numbers []int) (map[int]*model.Issue, error) {
	if err := f.errs["Issues"]; err != nil {
		return nil, err
	}
	out := map[int]*model.Issue{}
	add := func(n int) {
		if i := f.facts.Issues[n]; i != nil {
			c := *i
			out[n] = &c
		}
	}
	for _, n := range numbers {
		if f.prs[n] {
			return nil, &model.NotIssueError{Number: n, IsPR: true}
		}
		i := f.facts.Issues[n]
		if i == nil {
			return nil, &model.NotIssueError{Number: n}
		}
		add(n)
		if p := f.facts.Issues[i.Parent]; p != nil {
			add(p.Number)
			for _, s := range p.SubIssues {
				add(s)
			}
		}
		for _, s := range i.SubIssues {
			add(s)
		}
	}
	return out, nil
}

func (f *fake) Tree(context.Context, model.Repo) ([]string, error) {
	if err := f.errs["Tree"]; err != nil {
		return nil, err
	}
	return f.facts.Paths, nil
}

func (f *fake) Contents(_ context.Context, _ model.Repo, paths []string) (map[string][]byte, error) {
	if err := f.errs["Contents"]; err != nil {
		return nil, err
	}
	out := map[string][]byte{}
	for _, p := range paths {
		if data, ok := f.facts.Files[p]; ok && slices.Contains(f.facts.Paths, p) {
			out[p] = data
		}
	}
	return out, nil
}

// design reads a D row's design.md from testdata/designs.
func design(name string) []byte {
	data, err := os.ReadFile(filepath.Join("testdata", "designs", name+".md"))
	if err != nil {
		panic(err)
	}
	return data
}

const designPath = "docs/changes/10-pay/design.md"

// base builds spec §3's base state.
func base() *fake {
	f := &fake{
		facts: &model.Facts{
			Repo:   model.Repo{Host: "github.com", Owner: "acme", Name: "shop", DefaultBranch: "main", HeadOID: "0123abcd"},
			Issues: map[int]*model.Issue{},
			Paths:  []string{"README.md", "docs/changes/10-pay/spec.md", designPath},
			Files:  map[string][]byte{designPath: design("D1")},
		},
		prs:  map[int]bool{5: true},
		errs: map[string]error{},
	}
	f.issue(10, "", model.LabelChange)
	f.issue(11, "ADP-Slice: S1")
	f.issue(12, "ADP-Slice: S2")
	f.issue(20, "", model.LabelQuickfix)
	f.issue(30, "")
	f.link(10, 11)
	f.link(10, 12)
	return f
}

func (f *fake) issue(n int, body string, labels ...string) {
	f.facts.Issues[n] = &model.Issue{Number: n, State: "OPEN", Body: body, Labels: labels}
}

func (f *fake) link(parent, child int) {
	f.facts.Issues[parent].SubIssues = append(f.facts.Issues[parent].SubIssues, child)
	f.facts.Issues[child].Parent = parent
}

// moveFolder replaces docs/changes/10-pay/ with the given folders.
func (f *fake) moveFolder(to ...string) {
	paths := []string{"README.md"}
	for _, d := range to {
		paths = append(paths, d+"spec.md", d+"design.md")
		f.facts.Files[d+"design.md"] = design("D1")
	}
	f.facts.Paths = paths
}

// withDesign makes docs/changes/10-pay/design.md a D row's design.
func withDesign(name string) func(*fake) {
	return func(f *fake) { f.facts.Files[designPath] = design(name) }
}

// The base design's slices, as sliceSummary gives them.
const (
	slice1 = "S1 #11 Walking skeleton — one card payment end to end | none"
	slice2 = "S2 #12 Declined cards show an error | S1"
)

// sliceSummary renders a list <N> result's slices: "S2 #12 Title | S1, S3",
// with "| dropped: why" for a dropped slice and "-" for no ticket.
func sliceSummary(result map[string]any) []string {
	var out []string
	list, _ := result["slices"].([]any)
	for _, s := range list {
		s := s.(map[string]any)
		ticket := "-"
		if n, ok := s["ticket"].(float64); ok {
			ticket = fmt.Sprintf("#%d", int(n))
		}
		var blocked []string
		for _, b := range s["blocked_by"].([]any) {
			blocked = append(blocked, b.(string))
		}
		if len(blocked) == 0 {
			blocked = []string{"none"}
		}
		line := fmt.Sprintf("%s %s %s | %s", s["id"], ticket, s["title"], strings.Join(blocked, ", "))
		if d, ok := s["dropped"].(string); ok {
			line += " | dropped: " + d
		}
		out = append(out, line)
	}
	return out
}

// prob is an expected design-invalid problem: its line (0 for the whole
// file) and a substring of its message.
type prob struct {
	line int
	msg  string
}

type row struct {
	id    string
	given func(*fake)
	args  []string
	form  string // the reference document's command form, for JSON rows

	text   []string // substrings of stdout (or of stderr, when exit is 1)
	result string   // the JSON result, or "" for an error row
	errMsg string   // a substring of the error message, for an error row

	// D rows check the result's slices, or its one design-invalid finding,
	// instead of the whole result.
	slices []string // as sliceSummary gives them
	probs  []prob
}

// sliceRow is a D row whose design fits the slice format.
func sliceRow(id, design string, slices ...string) row {
	return row{id: id, given: withDesign(design), args: []string{"list", "10"}, form: "list <N>", slices: slices}
}

// invalidRow is a D row whose design gives design-invalid.
func invalidRow(id, design string, probs ...prob) row {
	return row{id: id, given: withDesign(design), args: []string{"list", "10"}, form: "list <N>", probs: probs}
}

// k1Result is adp list 10's result in the base state.
const k1Result = `{"number": 10, "kind": "change", "folder": "docs/changes/10-pay/", "findings": [], "slices": [
	{"id": "S1", "title": "Walking skeleton — one card payment end to end", "blocked_by": [], "dropped": null, "ticket": 11},
	{"id": "S2", "title": "Declined cards show an error", "blocked_by": ["S1"], "dropped": null, "ticket": 12}]}`

var rows = []row{
	{id: "K1", args: []string{"list", "10"}, form: "list <N>",
		text: []string{"#10: change ticket", "folder: docs/changes/10-pay/",
			"S1 #11: Walking skeleton — one card payment end to end; blocked by: none",
			"S2 #12: Declined cards show an error; blocked by: S1"},
		result: k1Result},
	{id: "K2", args: []string{"list", "11"}, form: "list <N>",
		text:   []string{"#11: slice ticket S1 of change #10"},
		result: `{"number": 11, "kind": "slice", "change": 10, "slice_id": "S1", "findings": []}`},
	{id: "K3", args: []string{"list", "#20"}, form: "list <N>",
		text:   []string{"#20: quickfix ticket"},
		result: `{"number": 20, "kind": "quickfix", "findings": []}`},
	{id: "K4", args: []string{"list", "30"}, form: "list <N>",
		text:   []string{"#30: outside ADP"},
		result: `{"number": 30, "kind": "outside", "findings": []}`},
	{id: "K15", args: []string{"list", "10"}, form: "list <N>",
		given:  func(f *fake) { f.issue(40, ""); f.link(40, 10) },
		text:   []string{"#10: change ticket", "folder: docs/changes/10-pay/"},
		result: k1Result},
	{id: "K16", args: []string{"list", "20"}, form: "list <N>",
		given:  func(f *fake) { f.issue(40, ""); f.link(40, 20) },
		text:   []string{"#20: quickfix ticket"},
		result: `{"number": 20, "kind": "quickfix", "findings": []}`},
	{id: "C1", args: []string{"list", "10"}, form: "list <N>",
		given:  func(f *fake) { f.moveFolder("products/app1/docs/changes/10-pay/") },
		text:   []string{"folder: products/app1/docs/changes/10-pay/"},
		result: strings.Replace(k1Result, `"docs/changes/10-pay/"`, `"products/app1/docs/changes/10-pay/"`, 1)},
	// C6–C8 expect Specifying; until statuses arrive (S4) they check that
	// no folder is found.
	{id: "C6", args: []string{"list", "10"}, form: "list <N>",
		given:  func(f *fake) { f.moveFolder("docs/changes/010-pay/") },
		text:   []string{"folder: none"},
		result: `{"number": 10, "kind": "change", "folder": null, "slices": null, "findings": []}`},
	{id: "C7", args: []string{"list", "10"}, form: "list <N>",
		given:  func(f *fake) { f.moveFolder("docs/changes/10-/", "docs/changes/10/") },
		text:   []string{"folder: none"},
		result: `{"number": 10, "kind": "change", "folder": null, "slices": null, "findings": []}`},
	{id: "C8", args: []string{"list", "10"}, form: "list <N>",
		given:  func(f *fake) { f.moveFolder("Docs/changes/10-pay/") },
		text:   []string{"folder: none"},
		result: `{"number": 10, "kind": "change", "folder": null, "slices": null, "findings": []}`},
	// C3 and C15 expect Designing; until statuses arrive (S4) they check
	// that no design is read.
	{id: "C3", args: []string{"list", "10"}, form: "list <N>",
		given:  func(f *fake) { f.facts.Paths = []string{"docs/changes/10-pay/spec.md"} },
		text:   []string{"slices: none; the folder has no design.md"},
		result: `{"number": 10, "kind": "change", "folder": "docs/changes/10-pay/", "slices": null, "findings": []}`},
	{id: "C15", args: []string{"list", "10"}, form: "list <N>",
		given: func(f *fake) {
			f.facts.Paths = []string{"docs/changes/10-pay/Design.md", "docs/changes/10-pay/spec.md"}
			f.facts.Files["docs/changes/10-pay/Design.md"] = design("D1")
		},
		text:   []string{"slices: none; the folder has no design.md"},
		result: `{"number": 10, "kind": "change", "folder": "docs/changes/10-pay/", "slices": null, "findings": []}`},

	// The slice format, spec §3.6.
	sliceRow("D1", "D1", slice1, slice2),
	sliceRow("D2", "D2", slice1, slice2),
	sliceRow("D3", "D3", slice1, slice2),
	invalidRow("D4", "D4", prob{0, "no Slices section"}),
	invalidRow("D5", "D5", prob{19, "more than one Slices section"}),
	invalidRow("D6", "D6", prob{0, "no Slices section"}),
	invalidRow("D7", "D7", prob{7, "has no slices"}),
	// S2's Blocked by: S1 then names no slice, which is a problem too.
	invalidRow("D8", "D8", prob{9, "no colon"}, prob{17, "S1 isn't a slice in this design"}),
	invalidRow("D9/S01", "D9-1", prob{9, `"S01" isn't a slice id`}),
	invalidRow("D9/S0", "D9-2", prob{9, `"S0" isn't a slice id`}),
	invalidRow("D9/Step-1", "D9-3", prob{9, `"Step 1" isn't a slice id`}),
	invalidRow("D10", "D10", prob{9, "S1 has no title"}),
	sliceRow("D11/bold", "D11-1", slice1, slice2),
	sliceRow("D11/lower-case", "D11-2", slice1, slice2),
	sliceRow("D12", "D12", "S1 #11 Pay: card only | none", slice2),
	invalidRow("D13", "D13", prob{14, "S1 is defined more than once"}),
	sliceRow("D14/code-block", "D14-1", slice1, slice2),
	sliceRow("D14/block-quote", "D14-2", slice1, slice2),
	sliceRow("D15", "D15", slice1, slice2),
	sliceRow("D16", "D16", slice1, slice2),
	sliceRow("D17", "D17", slice1, slice2),
	sliceRow("D18/bullet", "D18-1", slice1, slice2),
	sliceRow("D18/ordered", "D18-2", slice1, slice2),
	sliceRow("D18/case-and-spaces", "D18-3", slice1, slice2),
	invalidRow("D19", "D19", prob{14, "S2 has no Blocked by:"}),
	invalidRow("D20", "D20", prob{14, "S2 has no Blocked by:"}),
	invalidRow("D21", "D21", prob{14, "S2 has no Blocked by:"}),
	invalidRow("D22", "D22", prob{18, "S2 has more than one Blocked by:"}),
	invalidRow("D23/trailing-comma", "D23-1", prob{17, "empty entry"}),
	invalidRow("D23/empty-entry", "D23-2", prob{17, "empty entry"}, prob{17, "S3 isn't a slice in this design"}),
	invalidRow("D23/no-comma", "D23-3", prob{17, `"S1 S3" isn't a slice id`}),
	invalidRow("D23/none-and-id", "D23-4", prob{17, "none can't be combined"}),
	invalidRow("D23/undefined", "D23-5", prob{17, "S9 isn't a slice in this design"}),
	invalidRow("D23/twice", "D23-6", prob{17, "S1 is listed twice"}),
	invalidRow("D23/itself", "D23-7", prob{17, "S2 can't be blocked by itself"}),
	invalidRow("D24", "D24", prob{9, "cycle: S1 → S2 → S1"}),
	sliceRow("D25", "D25", slice1, slice2),
	sliceRow("D26", "D26", slice1, slice2+" | dropped: cut from scope"),
	invalidRow("D27/empty-reason", "D27-1", prob{18, "S2's Dropped: has no reason"}),
	invalidRow("D27/twice", "D27-2", prob{19, "S2 has more than one Dropped:"}),
	// D28's status, S3 not blocked, comes with statuses (S4).
	sliceRow("D28", "D28", slice1, slice2+" | dropped: cut from scope", "S3 - Refunds | S2"),
	sliceRow("D29", "D29", slice1, slice2),
	// A slice ticket's report has its change's design-invalid.
	{id: "D4/slice-ticket", args: []string{"list", "11"}, form: "list <N>", given: withDesign("D4"),
		text:  []string{"#11: slice ticket S1 of change #10", "design-invalid", "no Slices section"},
		probs: []prob{{0, "no Slices section"}}},

	{id: "M10", args: []string{"list", "12"}, form: "list <N>",
		given:  func(f *fake) { f.facts.Issues[12].Body = "ADP-Slice: s2" },
		text:   []string{"#12: slice ticket S2 of change #10"},
		result: `{"number": 12, "kind": "slice", "change": 10, "slice_id": "S2", "findings": []}`},
	{id: "E1", args: []string{"list", "10"},
		given:  func(f *fake) { f.errs["Repo"] = &model.NoLoginError{Host: "github.com"} },
		errMsg: "run `gh auth login`"},
	{id: "E2", args: []string{"list", "10"},
		given:  func(f *fake) { f.errs["RequireClone"] = gitsnap.ErrNotClone },
		errMsg: "not inside a git clone"},
	{id: "E5", args: []string{"list", "10"},
		given:  func(f *fake) { f.errs["Tree"] = errors.New("couldn't fetch main's head commit 0123abcd") },
		errMsg: "couldn't fetch"},
	{id: "E8", args: []string{"list", "ten"}, errMsg: `"ten" isn't an issue number`},
	{id: "E8/no-number", args: []string{"list"}, errMsg: "takes one issue number"},
	{id: "E8/unknown-flag", args: []string{"list", "10", "--bogus"}, errMsg: "unknown flag"},
	{id: "not-an-issue/pr", args: []string{"list", "5"}, errMsg: "#5 is a pull request, not an issue"},
	{id: "not-an-issue/missing", args: []string{"list", "99"}, errMsg: "#99 isn't an issue"},
}

func TestScenarios(t *testing.T) {
	ref := loadReference(t)
	seen := map[string]bool{}
	for _, r := range rows {
		t.Run(r.id, func(t *testing.T) {
			f := base()
			if r.given != nil {
				r.given(f)
			}
			// Text.
			res := Run(context.Background(), r.args, nil, f)
			if r.result != "" || r.slices != nil || r.probs != nil {
				if res.Code != 0 || res.Stderr != "" {
					t.Fatalf("exit %d, stderr %q", res.Code, res.Stderr)
				}
				for _, s := range r.text {
					if !strings.Contains(res.Stdout, s) {
						t.Errorf("stdout lacks %q:\n%s", s, res.Stdout)
					}
				}
				for _, s := range r.slices {
					// sliceSummary's "S2 #12 Title | S1" is "S2 #12: Title; blocked by: S1" in text.
					id, rest, _ := strings.Cut(s, " ")
					ticket, rest, _ := strings.Cut(rest, " ")
					if ticket == "-" {
						ticket = "no ticket"
					}
					title, blocked, _ := strings.Cut(rest, " | ")
					want := fmt.Sprintf("%s %s: %s; blocked by: %s", id, ticket, title, strings.ReplaceAll(blocked, " | dropped: ", "; dropped: "))
					if !strings.Contains(res.Stdout, want) {
						t.Errorf("stdout lacks %q:\n%s", want, res.Stdout)
					}
				}
				for _, p := range r.probs {
					want := p.msg
					if p.line != 0 {
						want = fmt.Sprintf("line %d: ", p.line)
					}
					if !strings.Contains(res.Stdout, "design-invalid") || !strings.Contains(res.Stdout, want) || !strings.Contains(res.Stdout, p.msg) {
						t.Errorf("stdout lacks design-invalid with %q and %q:\n%s", want, p.msg, res.Stdout)
					}
				}
			} else {
				if res.Code != 1 || res.Stdout != "" || !strings.Contains(res.Stderr, r.errMsg) {
					t.Errorf("want exit 1, no stdout and %q on stderr; got exit %d, stdout %q, stderr %q",
						r.errMsg, res.Code, res.Stdout, res.Stderr)
				}
			}

			// JSON (E8 for error rows).
			res = Run(context.Background(), append(clone(r.args), "--json"), nil, f)
			var doc map[string]any
			if err := json.Unmarshal([]byte(res.Stdout), &doc); err != nil {
				t.Fatalf("--json stdout isn't one JSON document: %v\n%s", err, res.Stdout)
			}
			if doc["version"] != adp.Version() {
				t.Errorf("version = %v, want %s", doc["version"], adp.Version())
			}
			if doc["command"] != "list" {
				t.Errorf("command = %v, want list", doc["command"])
			}
			if r.slices != nil || r.probs != nil {
				result, _ := doc["result"].(map[string]any)
				if res.Code != 0 || result == nil {
					t.Fatalf("exit %d, %s", res.Code, res.Stdout)
				}
				checkDesignResult(t, result, r.slices, r.probs)
			} else if r.result != "" {
				var want any
				if err := json.Unmarshal([]byte(r.result), &want); err != nil {
					t.Fatal(err)
				}
				if res.Code != 0 || !reflect.DeepEqual(doc["result"], want) || doc["error"] != nil {
					t.Errorf("exit %d, result %v, want exit 0, result %v", res.Code, doc["result"], want)
				}
			} else {
				e, _ := doc["error"].(map[string]any)
				msg, _ := e["message"].(string)
				if res.Code != 1 || doc["result"] != nil || !strings.Contains(msg, r.errMsg) || res.Stderr != "" {
					t.Errorf("want exit 1 and an error document with %q; got exit %d, %s, stderr %q",
						r.errMsg, res.Code, res.Stdout, res.Stderr)
				}
			}
			ref.check(t, r.form, doc, seen)
		})
	}
	ref.checkAllSeen(t, seen)
}

// checkDesignResult checks a list <N> result's slices, or its one
// design-invalid finding and its problems.
func checkDesignResult(t *testing.T, result map[string]any, slices []string, probs []prob) {
	t.Helper()
	findings, _ := result["findings"].([]any)
	if probs == nil {
		if len(findings) != 0 {
			t.Errorf("findings: %v", findings)
		}
		if got := sliceSummary(result); strings.Join(got, "\n") != strings.Join(slices, "\n") {
			t.Errorf("slices:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(slices, "\n"))
		}
		return
	}
	if result["kind"] == "change" && result["slices"] != nil {
		t.Errorf("slices = %v, want null for an invalid design", result["slices"])
	}
	if len(findings) != 1 {
		t.Fatalf("findings = %v, want one design-invalid", findings)
	}
	f := findings[0].(map[string]any)
	want := map[string]any{"code": "design-invalid", "message": designPath + " doesn't fit the slice format",
		"folders": []any{"docs/changes/10-pay/"}, "changes": []any{float64(10)}}
	for k, v := range want {
		if !reflect.DeepEqual(f[k], v) {
			t.Errorf("finding %s = %v, want %v", k, f[k], v)
		}
	}
	if f["hint"] != (rules.Finding{Code: "design-invalid"}).Hint() {
		t.Errorf("finding hint = %v", f["hint"])
	}
	got, _ := f["problems"].([]any)
	if len(got) != len(probs) {
		t.Fatalf("problems = %v, want %d", got, len(probs))
	}
	for i, p := range got {
		p := p.(map[string]any)
		var wantLine any
		if probs[i].line != 0 {
			wantLine = float64(probs[i].line)
		}
		msg, _ := p["message"].(string)
		if p["line"] != wantLine || !strings.Contains(msg, probs[i].msg) {
			t.Errorf("problem %d = line %v %q, want line %v with %q", i, p["line"], msg, wantLine, probs[i].msg)
		}
	}
}

func clone(s []string) []string { return append([]string(nil), s...) }

func TestVersionAndHelp(t *testing.T) {
	t.Run("E9", func(t *testing.T) {
		res := Run(context.Background(), []string{"--version"}, nil, nil)
		if res.Code != 0 || res.Stdout != adp.Version()+"\n" {
			t.Errorf("adp --version: exit %d, stdout %q", res.Code, res.Stdout)
		}
	})
	// E10's `adp check --help` comes with `adp check` (S8).
	for _, args := range [][]string{{"--help"}, {"list", "--help"}, {"help", "list"}, {}} {
		t.Run("E10/"+strings.Join(args, "_"), func(t *testing.T) {
			res := Run(context.Background(), args, nil, nil)
			if res.Code != 0 || !strings.Contains(res.Stdout, "Usage:") {
				t.Errorf("adp %v: exit %d, stdout %q, stderr %q", args, res.Code, res.Stdout, res.Stderr)
			}
		})
	}
}
