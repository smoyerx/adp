package cli

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"adp"
	"adp/internal/gitsnap"
	"adp/internal/model"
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

// base builds spec §3's base state.
func base() *fake {
	f := &fake{
		facts: &model.Facts{
			Repo:   model.Repo{Host: "github.com", Owner: "acme", Name: "shop", DefaultBranch: "main", HeadOID: "0123abcd"},
			Issues: map[int]*model.Issue{},
			Paths:  []string{"README.md", "docs/changes/10-pay/spec.md", "docs/changes/10-pay/design.md"},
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
	}
	f.facts.Paths = paths
}

type row struct {
	id    string
	given func(*fake)
	args  []string
	form  string // the reference document's command form, for JSON rows

	text   []string // substrings of stdout (or of stderr, when exit is 1)
	result string   // the JSON result, or "" for an error row
	errMsg string   // a substring of the error message, for an error row
}

var rows = []row{
	{id: "K1", args: []string{"list", "10"}, form: "list <N>",
		text:   []string{"#10: change ticket", "folder: docs/changes/10-pay/"},
		result: `{"number": 10, "kind": "change", "folder": "docs/changes/10-pay/"}`},
	{id: "K2", args: []string{"list", "11"}, form: "list <N>",
		text:   []string{"#11: slice ticket S1 of change #10"},
		result: `{"number": 11, "kind": "slice", "change": 10, "slice_id": "S1"}`},
	{id: "K3", args: []string{"list", "#20"}, form: "list <N>",
		text:   []string{"#20: quickfix ticket"},
		result: `{"number": 20, "kind": "quickfix"}`},
	{id: "K4", args: []string{"list", "30"}, form: "list <N>",
		text:   []string{"#30: outside ADP"},
		result: `{"number": 30, "kind": "outside"}`},
	{id: "K15", args: []string{"list", "10"}, form: "list <N>",
		given:  func(f *fake) { f.issue(40, ""); f.link(40, 10) },
		text:   []string{"#10: change ticket", "folder: docs/changes/10-pay/"},
		result: `{"number": 10, "kind": "change", "folder": "docs/changes/10-pay/"}`},
	{id: "K16", args: []string{"list", "20"}, form: "list <N>",
		given:  func(f *fake) { f.issue(40, ""); f.link(40, 20) },
		text:   []string{"#20: quickfix ticket"},
		result: `{"number": 20, "kind": "quickfix"}`},
	{id: "C1", args: []string{"list", "10"}, form: "list <N>",
		given:  func(f *fake) { f.moveFolder("products/app1/docs/changes/10-pay/") },
		text:   []string{"folder: products/app1/docs/changes/10-pay/"},
		result: `{"number": 10, "kind": "change", "folder": "products/app1/docs/changes/10-pay/"}`},
	// C6–C8 expect Specifying; until statuses arrive (S4) they check that
	// no folder is found.
	{id: "C6", args: []string{"list", "10"}, form: "list <N>",
		given:  func(f *fake) { f.moveFolder("docs/changes/010-pay/") },
		text:   []string{"folder: none"},
		result: `{"number": 10, "kind": "change", "folder": null}`},
	{id: "C7", args: []string{"list", "10"}, form: "list <N>",
		given:  func(f *fake) { f.moveFolder("docs/changes/10-/", "docs/changes/10/") },
		text:   []string{"folder: none"},
		result: `{"number": 10, "kind": "change", "folder": null}`},
	{id: "C8", args: []string{"list", "10"}, form: "list <N>",
		given:  func(f *fake) { f.moveFolder("Docs/changes/10-pay/") },
		text:   []string{"folder: none"},
		result: `{"number": 10, "kind": "change", "folder": null}`},
	{id: "M10", args: []string{"list", "12"}, form: "list <N>",
		given:  func(f *fake) { f.facts.Issues[12].Body = "ADP-Slice: s2" },
		text:   []string{"#12: slice ticket S2 of change #10"},
		result: `{"number": 12, "kind": "slice", "change": 10, "slice_id": "S2"}`},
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
			if r.result != "" {
				if res.Code != 0 || res.Stderr != "" {
					t.Fatalf("exit %d, stderr %q", res.Code, res.Stderr)
				}
				for _, s := range r.text {
					if !strings.Contains(res.Stdout, s) {
						t.Errorf("stdout lacks %q:\n%s", s, res.Stdout)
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
			if r.result != "" {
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
