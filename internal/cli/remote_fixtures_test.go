package cli

import (
	"context"
	"encoding/json"
	"io/fs"
	"testing"

	"github.com/smoyerx/adp"
	"github.com/smoyerx/adp/internal/model"
	"github.com/smoyerx/adp/internal/remote"
	"github.com/smoyerx/adp/internal/rules"
)

// fixtureRepo is a remote run's throwaway repository once its setup has
// made the live tests' fixtures (#51's design, The live tests): the first
// commit and the fixtures' files on main, #1 a change ticket, #2 its slice
// ticket for S1, #3 a quickfix ticket, #4 an open PR naming #3, and #5 an
// open pre-ADP PR.
func fixtureRepo(t *testing.T) *fake {
	t.Helper()
	f := &fake{
		facts: &model.Facts{
			Repo:   model.Repo{Host: "github.com", Owner: "test-org", Name: "adp-run-1-1", DefaultBranch: "main", HeadOID: "f1x7"},
			Issues: map[int]*model.Issue{},
			Files:  map[string][]byte{},
		},
		prs:       map[int]bool{4: true},
		errs:      map[string]error{},
		checkPRs:  map[int]*model.PR{},
		headFiles: map[string][]byte{},

		entries:    map[string][]model.TreeEntry{},
		mergeBases: map[string]string{},
		viewer:     "machine-user",
	}
	for _, tree := range []fs.FS{remote.FirstCommit(), remote.FixtureMain()} {
		err := fs.WalkDir(tree, ".", func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			data, err := fs.ReadFile(tree, p)
			f.facts.Paths = append(f.facts.Paths, p)
			f.facts.Files[p] = data
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	f.issue(1, "The live tests' change ticket.\n", model.LabelChange)
	f.issue(2, "ADP-Slice: S1\n")
	f.issue(3, "The live tests' quickfix ticket.\n", model.LabelQuickfix)
	f.link(1, 2)
	body := "ADP-Ticket: #3\n"
	f.facts.OpenPRs = []model.PR{{Number: 4, State: "OPEN", Base: "main", HeadOID: "4040", Body: body}}
	adopted(f) // the run's first commit has the build's skills
	at("4040", installedAt(adp.Version(), true))(f)
	f.oldPR(5, "Opened before ADP.\n")
	f.refPR(4, "OPEN", "main", body, 3)
	f.checkPRs[4] = &model.PR{Number: 4, State: "OPEN", Base: "main", Title: "Fixture PR", Body: body,
		HeadOID: "4040", HeadRepo: "test-org/adp-run-1-1", Files: []model.PRFile{{Path: "fixture-pr.md", ChangeType: "ADDED"}}}
	return f
}

// findings gives every findings list in a JSON document, wherever it is.
func findingsIn(v any) []any {
	var out []any
	switch v := v.(type) {
	case map[string]any:
		for k, e := range v {
			if fs, ok := e.([]any); ok && k == "findings" {
				out = append(out, fs...)
			} else {
				out = append(out, findingsIn(e)...)
			}
		}
	case []any:
		for _, e := range v {
			out = append(out, findingsIn(e)...)
		}
	}
	return out
}

// The live tests' fixtures are ADP's normal case: nothing needs attention,
// the slice ticket's write plan assigns, which W2 needs, the fixture PR
// passes adp check, and adp pass-old-prs passes only the pre-ADP PR. So a remote run's fixtures can't drift from ADP's
// grammar unseen until a live run.
func TestRemoteFixtures(t *testing.T) {
	doc := func(args ...string) map[string]any {
		t.Helper()
		f := fixtureRepo(t)
		res := Run(context.Background(), append(args, "--json"), nil, nil, f, f)
		var d map[string]any
		if err := json.Unmarshal([]byte(res.Stdout), &d); err != nil || res.Code != 0 {
			t.Fatalf("adp %v: exit %d, %v\n%s\n%s", args, res.Code, err, res.Stdout, res.Stderr)
		}
		if fs := findingsIn(d["result"]); len(fs) > 0 {
			t.Errorf("adp %v has findings: %v", args, fs)
		}
		return d["result"].(map[string]any)
	}

	overview := doc("list")
	changes, _ := overview["changes"].([]any)
	quickfixes, _ := overview["quickfixes"].([]any)
	if len(changes) != 1 || changes[0].(map[string]any)["number"] != float64(1) {
		t.Errorf("changes %v, want #1", changes)
	}
	if len(quickfixes) != 1 || quickfixes[0].(map[string]any)["number"] != float64(3) {
		t.Errorf("quickfixes %v, want #3", quickfixes)
	}
	for _, n := range []string{"1", "2", "3"} {
		doc("list", n)
	}
	if adrs, _ := doc("list", "--adrs")["adrs"].([]any); len(adrs) != 1 {
		t.Errorf("adrs %v, want one", adrs)
	}

	writes, _ := doc("implement", "2")["writes"].([]any)
	if len(writes) != 1 || writes[0].(map[string]any)["op"] != "assign" {
		t.Errorf("adp implement 2: writes %v, want one assign", writes)
	}

	if check := doc("check", "4"); check["passed"] != true {
		t.Errorf("adp check 4: %v, want passed", check)
	}

	old := doc("pass-old-prs")
	passes, _ := old["passes"].([]any)
	skipped, _ := old["skipped"].([]any)
	if len(passes) != 1 || passes[0].(map[string]any)["number"] != float64(5) {
		t.Errorf("adp pass-old-prs: passes %v, want #5", passes)
	}
	if len(skipped) != 1 || skipped[0].(map[string]any)["number"] != float64(4) || skipped[0].(map[string]any)["code"] != rules.SkipHasSkills {
		t.Errorf("adp pass-old-prs: skipped %v, want #4 as %s", skipped, rules.SkipHasSkills)
	}
}
