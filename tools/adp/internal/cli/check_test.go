package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"adp/internal/grammar"
	"adp/internal/model"
	"adp/internal/rules"
)

// The fake's adp check side: PRs read by number, with their changed files,
// and the files at their heads.

func (f *fake) RepoNamed(_ context.Context, name string) (model.Repo, error) {
	if err := f.errs["Repo"]; err != nil {
		return model.Repo{}, err
	}
	r := f.facts.Repo
	if want := r.Host + "/" + r.Owner + "/" + r.Name; name != want {
		return model.Repo{}, fmt.Errorf("fake: repository %q, want %q", name, want)
	}
	return r, nil
}

func (f *fake) PR(_ context.Context, _ model.Repo, n int) (model.PR, error) {
	if err := f.errs["PR"]; err != nil {
		return model.PR{}, err
	}
	pr, ok := f.checkPRs[n]
	if !ok {
		return model.PR{}, &model.NotPRError{Number: n, IsIssue: f.facts.Issues[n] != nil}
	}
	return *pr, nil
}

func (f *fake) HeadContents(_ context.Context, _ model.Repo, n int, oid string, paths []string) (map[string][]byte, error) {
	if err := f.errs["HeadContents"]; err != nil {
		return nil, err
	}
	if pr := f.checkPRs[n]; pr == nil || pr.HeadOID != oid {
		return nil, fmt.Errorf("fake: no PR #%d at %s", n, oid)
	}
	out := map[string][]byte{}
	for _, p := range paths {
		data, ok := f.headFiles[p]
		if !ok {
			return nil, fmt.Errorf("fake: %s isn't a file at the PR's head", p)
		}
		out[p] = data
	}
	return out, nil
}

// checkPR makes #40 a PR with the given description, and with each file a
// "TYPE path" pair, such as "MODIFIED docs/changes/10-pay/design.md".
func (f *fake) checkPR(body string, files ...string) {
	pr := &model.PR{Number: 40, State: "OPEN", Base: "main", Title: "Add card payments", Body: body, HeadOID: "4040beef", HeadRepo: "acme/shop"}
	for _, file := range files {
		typ, path, _ := strings.Cut(file, " ")
		pr.Files = append(pr.Files, model.PRFile{Path: path, ChangeType: typ})
	}
	f.prs[40] = true
	f.checkPRs[40] = pr
}

// titled gives #40 a title, after checkPR.
func titled(title string) func(*fake) { return func(f *fake) { f.checkPRs[40].Title = title } }

// committed gives #40 commits, each an "oid message" pair, after checkPR.
func committed(commits ...string) func(*fake) {
	return func(f *fake) {
		for _, c := range commits {
			oid, msg, _ := strings.Cut(c, " ")
			f.checkPRs[40].Commits = append(f.checkPRs[40].Commits, model.Commit{OID: oid, Message: msg})
		}
	}
}

// headFile gives a file's content at #40's head.
func (f *fake) headFile(path string, data []byte) { f.headFiles[path] = data }

// checkWant is what an adp check row expects: whether it passes, and each
// failure as "code" or "code path", in order, with, for design-invalid,
// each problem as "line: substring".
type checkWant struct {
	passed   bool
	failures []string
	msgs     []string // substrings, each of some failure's message or one of its problems''' messages
	probs    []prob   // the design-invalid or adr-invalid failure's problems, when there is one
}

// checkRow runs adp check 40 on #40 with body and files.
func checkRow(id, body string, files []string, given func(*fake), want checkWant) row {
	return row{id: id, args: []string{"check", "40"}, check: &want, given: func(f *fake) {
		f.checkPR(body, files...)
		if given != nil {
			given(f)
		}
	}}
}

func pass() checkWant { return checkWant{passed: true} }

func fail(failures []string, msgs ...string) checkWant {
	return checkWant{failures: failures, msgs: msgs}
}

const (
	design10 = "docs/changes/10-pay/design.md"
	design40 = "docs/changes/40-new/design.md"
)

// headDesign gives path the named D row's design at #40's head.
func headDesign(path, name string) func(*fake) {
	return func(f *fake) { f.headFile(path, design(name)) }
}

// checkRows are spec §3.8's adp check rows, X1–X9.
func checkRows() []row {
	ok := "ADP-Ticket: #11"
	rows := []row{
		checkRow("X1/names-issue", ok, nil, nil, pass()),
		checkRow("X1/none", "ADP-Ticket: none", nil, nil, pass()),
		checkRow("X1/no-line", "Bumps a dependency.", nil, nil, pass()),
		checkRow("X1/template-comment", "## Metadata\n<!-- ADP-Ticket: #<num> or none -->\n", nil, nil, pass()),
		checkRow("X2/unfilled-template", "## Metadata\nADP-Ticket: #<num>\n", nil, nil,
			fail([]string{"pr-field-invalid"}, "isn't valid")),
		checkRow("X2/two-lines", "ADP-Ticket: #11\nADP-Ticket: #11", nil, nil,
			fail([]string{"pr-field-invalid"}, "more than one")),
		checkRow("X2/names-pr", "ADP-Ticket: #5", nil, nil, fail([]string{"pr-names-non-issue"}, "#5")),
		checkRow("X2/names-nothing", "ADP-Ticket: #99", nil, nil, fail([]string{"pr-names-non-issue"}, "#99")),
		checkRow("X3/closed", "ADP-Ticket: #20", nil, func(f *fake) { f.closeIssue(20, "COMPLETED") }, pass()),
		checkRow("X3/outside", "ADP-Ticket: #30", nil, nil, pass()),
		checkRow("X4", ok, []string{"MODIFIED " + design10}, headDesign(design10, "D1"), pass()),
		checkRow("X4/renamed-in", ok, []string{"RENAMED " + design10}, headDesign(design10, "D2"), pass()),
		checkRow("X5", ok, []string{"MODIFIED " + design10}, headDesign(design10, "D8"), checkWant{
			failures: []string{"design-invalid " + design10},
			probs:    []prob{{9, "no colon"}, {17, "S1 isn't a slice in this design"}},
		}),
		checkRow("X5/and-field", "ADP-Ticket: #<num>", []string{"MODIFIED " + design10}, headDesign(design10, "D4"),
			fail([]string{"pr-field-invalid", "design-invalid " + design10})),
		checkRow("X6/outside-folder", ok, []string{"MODIFIED docs/design.md", "MODIFIED docs/changes/notes/design.md",
			"MODIFIED docs/changes/10-pay/notes/design.md", "MODIFIED docs/changes/10-pay/Design.md"}, nil, pass()),
		checkRow("X7", ok, []string{"DELETED " + design10}, nil, pass()),
		checkRow("X8", ok, []string{"ADDED docs/changes/40-new/spec.md", "ADDED " + design40}, headDesign(design40, "D7"),
			fail([]string{"design-invalid " + design40}, design40)),
		checkRow("X8/scoped", ok, []string{"ADDED pay/docs/changes/40-new/design.md"},
			headDesign("pay/docs/changes/40-new/design.md", "D24"), fail([]string{"design-invalid pay/docs/changes/40-new/design.md"})),
		checkRow("X8/two-designs", ok, []string{"ADDED " + design40, "MODIFIED " + design10},
			and(headDesign(design40, "D4"), headDesign(design10, "D13")),
			fail([]string{"design-invalid " + design10, "design-invalid " + design40})),

		// #32's spec §3.6: closing-keyword phrases, X10–X14.
		checkRow("X10", "ADP-Ticket: #11\n\nSome text.\n\nCloses #12", nil, nil,
			fail([]string{"closing-keyword"}, "`Closes #12`", "line 5 of the description")),
		checkRow("X11", ok, nil, titled("Fix #12"), fail([]string{"closing-keyword"}, "`Fix #12`", "the title")),
		checkRow("X12", "ADP-Ticket: none\nfixes #12", nil, nil, fail([]string{"closing-keyword"}, "`fixes #12`", "line 2")),
		checkRow("X13", "Bumps a dependency.\n\nFixes https://github.com/up/stream/issues/1", nil, nil, pass()),
		checkRow("X13/title", "Bumps a dependency.", nil, titled("Fix #12"), pass()),
		checkRow("X14", "## Metadata\nADP-Ticket: #<num>\n\nCloses #12", nil, nil,
			fail([]string{"pr-field-invalid", "closing-keyword"}, "isn't valid", "`Closes #12`")),
		checkRow("X14/title-and-lines", "ADP-Ticket: #11\nfix #12, resolves #13", []string{"MODIFIED " + design10},
			and(titled("Closes #12"), headDesign(design10, "D4")),
			fail([]string{"closing-keyword", "closing-keyword", "closing-keyword", "design-invalid " + design10},
				"the title", "`fix #12`", "`resolves #13`")),

		// #172: a commit's message brings its closing-keyword phrase to the
		// default branch, as d6d9d3d's closed #51 through #164's merge.
		checkRow("X172", ok, nil, committed("aaaa1111aaaa Add the tokens", "d6d9d3d0beef Fix #51's design for S1's tokens and first run"),
			fail([]string{"closing-keyword"}, "line 1 of commit d6d9d3d's message", "`Fix #51`")),
		checkRow("X172/body-line", ok, nil, committed("bbbb2222bbbb Reword the design\n\nThis resolves: #12."),
			fail([]string{"closing-keyword"}, "line 3 of commit bbbb222's message", "`resolves: #12`")),
		checkRow("X172/after-description", "ADP-Ticket: #11\ncloses #13", nil, and(titled("Fix #12"), committed("cccc3333 fixes #14", "dddd4444 Clean up")),
			fail([]string{"closing-keyword", "closing-keyword", "closing-keyword"}, "the title", "line 2 of the description", "commit cccc333")),
		checkRow("X172/no-line", "Bumps a dependency.", nil, committed("eeee5555 Fix #12"), pass()),
		checkRow("X172/clean", ok, nil, committed("ffff6666 Address the bug reported in #12"), pass()),

		// The PR from the Actions event.
		{id: "X1/from-event", args: []string{"check"}, check: &checkWant{passed: true},
			env:   actionsEnv("pull_request", "testdata/event-40.json"),
			given: func(f *fake) { f.checkPR(ok) }},
		{id: "X9", args: []string{"check"}, errMsg: "no PR number, and not in a GitHub Actions pull_request event"},
		{id: "X9/push-event", args: []string{"check"}, env: actionsEnv("push", "testdata/event-40.json"),
			errMsg: "no PR number, and not in a GitHub Actions pull_request event"},
		{id: "X9/bad-payload", args: []string{"check"}, env: actionsEnv("pull_request", "testdata/designs/D1.md"),
			errMsg: "can't read the pull_request event"},

		// Arguments.
		{id: "E8/check-issue", args: []string{"check", "11"}, errMsg: "#11 is an issue, not a pull request"},
		{id: "E8/check-nothing", args: []string{"check", "99"}, errMsg: "#99 isn't a pull request"},
		{id: "E8/check-not-number", args: []string{"check", "x"}, errMsg: `"x" isn't a PR number`},
		{id: "E8/check-two", args: []string{"check", "40", "41"}, errMsg: "adp check takes at most one PR number"},
		{id: "E3/check", args: []string{"check", "40"}, given: func(f *fake) {
			f.checkPR(ok, "MODIFIED "+design10)
			f.errs["HeadContents"] = fmt.Errorf("reading files from GitHub: rate limited")
		}, errMsg: "rate limited"},
	}
	// X5 for every D row that fails: the check lists the same problems,
	// with their lines, as the parser.
	names, _ := filepath.Glob(filepath.Join("testdata", "designs", "D*.md"))
	for _, path := range names {
		name := strings.TrimSuffix(filepath.Base(path), ".md")
		_, problems := grammar.ParseDesign(design(name))
		if len(problems) == 0 {
			continue
		}
		var probs []prob
		for _, p := range problems {
			probs = append(probs, prob{p.Line, p.Message})
		}
		rows = append(rows, checkRow("X5/"+name, ok, []string{"MODIFIED " + design10}, headDesign(design10, name),
			checkWant{failures: []string{"design-invalid " + design10}, probs: probs}))
	}
	return rows
}

func init() { rows = append(rows, checkRows()...) }

func actionsEnv(event, payload string) []string {
	return []string{"GITHUB_EVENT_NAME=" + event, "GITHUB_EVENT_PATH=" + payload,
		"GITHUB_REPOSITORY=acme/shop", "GITHUB_SERVER_URL=https://github.com"}
}

// runCheckRow runs an adp check row, as text and as JSON.
func runCheckRow(t *testing.T, ref refDoc, r row, f *fake, seen map[string]bool) {
	t.Helper()
	want := r.check
	code := 0
	if !want.passed {
		code = 1
	}
	// Text.
	res := run(r.args, r.env, nil, f)
	if res.Code != code || res.Stderr != "" {
		t.Fatalf("exit %d, stderr %q, want exit %d\n%s", res.Code, res.Stderr, code, res.Stdout)
	}
	if want.passed && !strings.Contains(res.Stdout, "PR #40 passes adp check") ||
		!want.passed && !strings.Contains(res.Stdout, "PR #40 fails adp check") {
		t.Errorf("stdout doesn't say whether it passes:\n%s", res.Stdout)
	}
	for _, s := range want.failures {
		c, _, _ := strings.Cut(s, " ")
		if !strings.Contains(res.Stdout, "  "+c+": ") || !strings.Contains(res.Stdout, "hint: "+(rules.Finding{Code: c}).Hint()) {
			t.Errorf("stdout lacks %s with its hint:\n%s", c, res.Stdout)
		}
	}
	for _, p := range want.probs {
		if p.line != 0 && !strings.Contains(res.Stdout, fmt.Sprintf("line %d: ", p.line)) || !strings.Contains(res.Stdout, p.msg) {
			t.Errorf("stdout lacks line %d's %q:\n%s", p.line, p.msg, res.Stdout)
		}
	}

	// JSON.
	res = run(append(clone(r.args), "--json"), r.env, nil, f)
	var doc map[string]any
	if err := json.Unmarshal([]byte(res.Stdout), &doc); err != nil {
		t.Fatalf("--json stdout isn't one JSON document: %v\n%s", err, res.Stdout)
	}
	result, _ := doc["result"].(map[string]any)
	if res.Code != code || res.Stderr != "" || result == nil || doc["command"] != "check" || doc["error"] != nil {
		t.Fatalf("exit %d, stderr %q, want exit %d and a check result\n%s", res.Code, res.Stderr, code, res.Stdout)
	}
	if result["pr"] != float64(40) || result["passed"] != want.passed {
		t.Errorf("pr = %v, passed = %v, want 40, %v", result["pr"], result["passed"], want.passed)
	}
	var got, messages []string
	failures, _ := result["failures"].([]any)
	for _, x := range failures {
		x := x.(map[string]any)
		s := x["code"].(string)
		if p, ok := x["path"].(string); ok {
			s += " " + p
		}
		got = append(got, s)
		messages = append(messages, x["message"].(string))
		if x["hint"] != (rules.Finding{Code: x["code"].(string)}).Hint() {
			t.Errorf("%s: hint %v", x["code"], x["hint"])
		}
		ps, _ := x["problems"].([]any)
		for _, p := range ps {
			messages = append(messages, p.(map[string]any)["message"].(string))
		}
		if (x["code"] == "design-invalid" || x["code"] == "adr-invalid") && want.probs != nil {
			if len(ps) != len(want.probs) {
				t.Fatalf("problems = %v, want %d", ps, len(want.probs))
			}
			for i, p := range ps {
				p := p.(map[string]any)
				var line any
				if want.probs[i].line != 0 {
					line = float64(want.probs[i].line)
				}
				if msg, _ := p["message"].(string); p["line"] != line || !strings.Contains(msg, want.probs[i].msg) {
					t.Errorf("problem %d = line %v %q, want line %v with %q", i, p["line"], msg, line, want.probs[i].msg)
				}
			}
		}
	}
	if !slices.Equal(got, want.failures) {
		t.Errorf("failures:\n  %s\nwant:\n  %s", strings.Join(got, "\n  "), strings.Join(want.failures, "\n  "))
	}
	for _, m := range want.msgs {
		if !slices.ContainsFunc(messages, func(s string) bool { return strings.Contains(s, m) }) {
			t.Errorf("no failure's message has %q: %q", m, messages)
		}
	}
	ref.check(t, doc, seen)
}

func TestCheckReadsNoClone(t *testing.T) {
	f := base()
	f.checkPR("ADP-Ticket: #11")
	f.errs["RequireClone"] = fmt.Errorf("not inside a clone")
	if res := Run(context.Background(), []string{"check", "40"}, nil, nil, f, f); res.Code != 0 {
		t.Errorf("adp check outside a clone: exit %d, %s%s", res.Code, res.Stdout, res.Stderr)
	}
}

func TestEventPayloadFixture(t *testing.T) {
	data, err := os.ReadFile("testdata/event-40.json")
	if err != nil {
		t.Fatal(err)
	}
	var ev struct {
		PullRequest struct{ Number int } `json:"pull_request"`
	}
	if err := json.Unmarshal(data, &ev); err != nil || ev.PullRequest.Number != 40 {
		t.Fatalf("testdata/event-40.json: %v, number %d", err, ev.PullRequest.Number)
	}
}
