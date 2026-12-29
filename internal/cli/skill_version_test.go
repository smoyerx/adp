package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"testing"

	adp "github.com/smoyerx/adp"
	"github.com/smoyerx/adp/internal/model"
)

// refusing is a Source and Writer that fails the test on any call, so a
// command that reads or writes anything is caught directly (#103's design,
// Test seams).
type refusing struct{ t *testing.T }

func (r refusing) read(name string) error {
	r.t.Helper()
	r.t.Errorf("read from %s", name)
	return context.Canceled
}

func (r refusing) wrote(name string) error {
	r.t.Helper()
	r.t.Errorf("wrote with %s", name)
	return context.Canceled
}

func (r refusing) RequireClone(context.Context) error { return r.read("RequireClone") }
func (r refusing) Repo(context.Context) (model.Repo, error) {
	return model.Repo{}, r.read("Repo")
}
func (r refusing) RepoNamed(context.Context, string) (model.Repo, error) {
	return model.Repo{}, r.read("RepoNamed")
}
func (r refusing) Issues(context.Context, model.Repo, []int) (map[int]*model.Issue, error) {
	return nil, r.read("Issues")
}
func (r refusing) Overview(context.Context, model.Repo, []int) (map[int]*model.Issue, []int, error) {
	return nil, nil, r.read("Overview")
}
func (r refusing) Tree(context.Context, model.Repo) ([]string, error) { return nil, r.read("Tree") }
func (r refusing) Contents(context.Context, model.Repo, []string) (map[string][]byte, error) {
	return nil, r.read("Contents")
}
func (r refusing) OpenPRs(context.Context, model.Repo) ([]model.PR, error) {
	return nil, r.read("OpenPRs")
}
func (r refusing) PR(context.Context, model.Repo, int) (model.PR, error) {
	return model.PR{}, r.read("PR")
}
func (r refusing) HeadContents(context.Context, model.Repo, int, string, []string) (map[string][]byte, error) {
	return nil, r.read("HeadContents")
}
func (r refusing) HeadTree(context.Context, model.Repo, model.PR) ([]string, error) {
	return nil, r.read("HeadTree")
}
func (r refusing) HeadDirs(context.Context, model.Repo, model.PR, []string) ([]model.TreeEntry, error) {
	return nil, r.read("HeadDirs")
}
func (r refusing) DirEntries(context.Context, model.Repo, []string, []string) (map[string][]model.TreeEntry, error) {
	return nil, r.read("DirEntries")
}
func (r refusing) MergeBase(context.Context, model.Repo, model.PR) (string, error) {
	return "", r.read("MergeBase")
}
func (r refusing) CheckResults(context.Context, model.Repo, []string, string) (map[string]model.CheckResults, error) {
	return nil, r.read("CheckResults")
}
func (r refusing) CurrentBranch(context.Context) (string, string, error) {
	return "", "", r.read("CurrentBranch")
}
func (r refusing) BranchHead(context.Context, model.Repo, string) (string, error) {
	return "", r.read("BranchHead")
}
func (r refusing) Timeline(context.Context, model.Repo, []int) (map[int][]model.PR, error) {
	return nil, r.read("Timeline")
}
func (r refusing) Viewer(context.Context, model.Repo) (string, error) { return "", r.read("Viewer") }
func (r refusing) Render(context.Context, model.Repo, string) ([]string, error) {
	return nil, r.read("Render")
}
func (r refusing) CreateIssue(context.Context, model.Repo, model.NewIssue) (int, error) {
	return 0, r.wrote("CreateIssue")
}
func (r refusing) AddBlockedBy(context.Context, model.Repo, int, int) error {
	return r.wrote("AddBlockedBy")
}
func (r refusing) AddLabel(context.Context, model.Repo, int, string) error {
	return r.wrote("AddLabel")
}
func (r refusing) Assign(context.Context, model.Repo, int) error { return r.wrote("Assign") }
func (r refusing) Close(context.Context, model.Repo, int, model.CloseReason) error {
	return r.wrote("Close")
}
func (r refusing) Comment(context.Context, model.Repo, int, string) error {
	return r.wrote("Comment")
}
func (r refusing) CreatePR(context.Context, model.Repo, model.NewPR) (model.PRRef, error) {
	return model.PRRef{}, r.wrote("CreatePR")
}
func (r refusing) PostStatus(context.Context, model.Repo, string, string, string) error {
	return r.wrote("PostStatus")
}

const otherVersion = "9.9.9"

// mismatchMessage is the refusal's message (#103's design, The flag, in one
// place).
func mismatchMessage() string {
	return "this adp is version " + adp.Version() + ", but --skill-version asks for " + otherVersion + ": run .adp/install.sh at the repository's root, or install adp " + otherVersion + " with the tool that manages it, then start a new session if this adp is still found"
}

// checkRefusal checks a --json run refused with the mismatch: exit 1, an
// error document with no code, the CLI's version, and a reference section.
func checkRefusal(t *testing.T, res Result, command string) {
	t.Helper()
	if res.Code != 1 || res.Stderr != "" {
		t.Fatalf("exit %d, stderr %q, want exit 1 and no stderr", res.Code, res.Stderr)
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(res.Stdout), &doc); err != nil {
		t.Fatalf("--json stdout isn't one JSON document: %v\n%s", err, res.Stdout)
	}
	if doc["command"] != command || doc["result"] != nil {
		t.Errorf("command = %v, result = %v, want %s and no result", doc["command"], doc["result"], command)
	}
	e, _ := doc["error"].(map[string]any)
	if e == nil {
		t.Fatalf("no error:\n%s", res.Stdout)
	}
	if e["message"] != mismatchMessage() {
		t.Errorf("error.message = %q, want %q", e["message"], mismatchMessage())
	}
	if _, has := e["code"]; has {
		t.Errorf("error.code = %v, want none", e["code"])
	}
	readReference(t).check(t, doc, map[string]bool{}) // V6, and the reference section
}

// TestSkillVersion runs #103's spec §3.1 rows V2–V4. V1 is run on every
// row in TestScenarios, V5 is TestVersionAndHelp's E9, and V6 is checked in
// every JSON row (refDoc.check).
func TestSkillVersion(t *testing.T) {
	for _, args := range [][]string{
		{"list"},
		{"list", "10"},
		{"spec"},
		{"design", "10"},
		{"adr", "10"},
		{"tickets", "10"},
		{"quickfix"},
		{"implement", "11"},
		{"closeout", "10"},
		{"abandon", "10"},
		{"pr", "--ticket", "11", "--title", "T", "--body-file", "-"},
		{"check", "40"},
		{"pass-old-prs", "--apply"},
	} {
		t.Run("V2/"+strings.Join(args, "_"), func(t *testing.T) {
			r := refusing{t}
			res := Run(context.Background(), append(clone(args), "--skill-version", otherVersion, "--json"), nil, strings.NewReader("The body.\n"), r, r)
			checkRefusal(t, res, args[0])
		})
	}
	t.Run("V3", func(t *testing.T) {
		r := refusing{t}
		res := Run(context.Background(), []string{"spec", "30", "--apply", "--adopt", "--skill-version", otherVersion, "--json"}, nil, nil, r, r)
		checkRefusal(t, res, "spec")
	})
	t.Run("V4", func(t *testing.T) {
		r := refusing{t}
		res := Run(context.Background(), []string{"list", "--skill-version", otherVersion}, nil, nil, r, r)
		if want := "adp: " + mismatchMessage() + "\n"; res.Code != 1 || res.Stdout != "" || res.Stderr != want {
			t.Errorf("exit %d, stdout %q, stderr %q; want exit 1, no stdout and %q", res.Code, res.Stdout, res.Stderr, want)
		}
	})
}

// recorder records each adp run a row makes, so V1 can compare a row's
// plain run with its run given --skill-version; nil outside TestScenarios.
type recorder struct {
	flag bool // add --skill-version at the CLI's own version
	runs []string
}

var rec *recorder

// recordRow runs row with a fresh recorder and returns what it recorded:
// each run's exit status, stdout, stderr and writes.
func recordRow(t *testing.T, flag bool, row func(*testing.T)) []string {
	t.Helper()
	rec = &recorder{flag: flag}
	defer func() { rec = nil }()
	row(t)
	return rec.runs
}

// run is how the row runners run adp on f, as Source and Writer.
func run(args, env []string, stdin io.Reader, f *fake) Result {
	if rec != nil && rec.flag {
		args = append(clone(args), "--skill-version", adp.Version())
	}
	n := len(f.calls)
	res := Run(context.Background(), args, env, stdin, f, f)
	if rec != nil {
		rec.runs = append(rec.runs, fmt.Sprintf("exit %d\nstdout:\n%s\nstderr:\n%s\nwrote: %q", res.Code, res.Stdout, res.Stderr, f.calls[n:]))
	}
	return res
}

// A call that names no command gives adp as the envelope's command.
func TestNoCommandName(t *testing.T) {
	res := Run(context.Background(), []string{"--json", "--no-such-flag"}, nil, nil, refusing{t}, refusing{t})
	var doc struct{ Command string }
	if err := json.Unmarshal([]byte(res.Stdout), &doc); err != nil {
		t.Fatalf("%v\n%s", err, res.Stdout)
	}
	if doc.Command != "adp" || res.Code != 1 {
		t.Errorf("command %q, exit status %d; want adp and 1", doc.Command, res.Code)
	}
}
