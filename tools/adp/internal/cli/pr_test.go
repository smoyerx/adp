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

	"adp/internal/model"
	"adp/internal/rules"
)

// The fake's adp pr side (#32's design, Scenario seam): the clone's
// current branch and head, each branch's head on GitHub, and PRs opened.

func (f *fake) CurrentBranch(context.Context) (string, string, error) {
	if err := f.errs["CurrentBranch"]; err != nil {
		return "", "", err
	}
	return f.branch, f.localHead, nil
}

func (f *fake) BranchHead(_ context.Context, _ model.Repo, branch string) (string, error) {
	if err := f.errs["BranchHead"]; err != nil {
		return "", err
	}
	return f.remoteHeads[branch], nil
}

func (f *fake) BranchCommits(_ context.Context, _ model.Repo, _, branch string) ([]model.Commit, error) {
	if err := f.errs["BranchCommits"]; err != nil {
		return nil, err
	}
	return f.branchCommits[branch], nil
}

func (f *fake) CreatePR(_ context.Context, repo model.Repo, pr model.NewPR) (model.PRRef, error) {
	if err := f.record(fmt.Sprintf("pr %s<-%s|%s|%s|draft=%v", pr.Base, pr.Head, pr.Title, pr.Body, pr.Draft)); err != nil {
		return model.PRRef{}, err
	}
	n := 0
	for i := range f.facts.Issues {
		n = max(n, i)
	}
	for i := range f.prs {
		n = max(n, i)
	}
	f.prs[n+1] = true
	return model.PRRef{Number: n + 1, URL: fmt.Sprintf("https://%s/%s/%s/pull/%d", repo.Host, repo.Owner, repo.Name, n+1)}, nil
}

// onBranch puts the clone on branch at its local head; pushed puts branch
// on GitHub at head.
func onBranch(branch, head string) func(*fake) {
	return func(f *fake) { f.branch, f.localHead = branch, head }
}

func pushed(branch, head string) func(*fake) {
	return func(f *fake) { f.remoteHeads[branch] = head }
}

// prWant is what an adp pr row expects.
type prWant struct {
	stdin    string // standard input
	bodyFile string // the text of the file F in args

	opened string // "#N URL" for a PR opened

	reasons []string // pr-refused's reasons' codes, in order
	msgs    []string // substrings, each of some reason's message

	wrote []string // the Writer's calls; none when nil
}

func openRow(id string, given func(*fake), args []string, w prWant) row {
	return row{id: id, given: given, args: append([]string{"pr"}, args...), pr: &w}
}

// prArgs is spec §3.5's run, with the --ticket shown.
func prArgs(ticket string, more ...string) []string {
	return append([]string{"--ticket", ticket, "--title", "T", "--body-file", "F"}, more...)
}

const opened31 = "#31 https://github.com/acme/shop/pull/31"

// prBody is the description adp pr writes for ticket and the file's text.
func prBody(ticket, text string) string {
	return "## Metadata\nADP-Ticket: " + ticket + "\n\n## Description\n\n" + text
}

// prRows are #32's spec §3.5's rows, PR1–PR7, on branch work, pushed at its
// local head (the base state's).
var prRows = []row{
	openRow("PR1", nil, prArgs("11"), prWant{bodyFile: "What it does.\n", opened: opened31,
		wrote: []string{"pr main<-work|T|" + prBody("#11", "What it does.\n") + "|draft=false"}}),
	openRow("PR1/hash", nil, prArgs("#11"), prWant{bodyFile: "Text.", opened: opened31,
		wrote: []string{"pr main<-work|T|" + prBody("#11", "Text.") + "|draft=false"}}),
	openRow("PR1/draft", nil, prArgs("11", "--draft"), prWant{bodyFile: "Text.", opened: opened31,
		wrote: []string{"pr main<-work|T|" + prBody("#11", "Text.") + "|draft=true"}}),
	openRow("PR1/stdin", nil, []string{"--ticket", "11", "--title", "T", "--body-file", "-"}, prWant{stdin: "From stdin.", opened: opened31,
		wrote: []string{"pr main<-work|T|" + prBody("#11", "From stdin.") + "|draft=false"}}),
	openRow("PR1/slash-branch", and(onBranch("37-adp/pr", "w0rk"), pushed("37-adp/pr", "w0rk")), prArgs("11"),
		prWant{bodyFile: "Text.", opened: opened31, wrote: []string{"pr main<-37-adp/pr|T|" + prBody("#11", "Text.") + "|draft=false"}}),
	openRow("PR2", nil, prArgs("none"), prWant{bodyFile: "A chore.\n", opened: opened31,
		wrote: []string{"pr main<-work|T|" + prBody("none", "A chore.\n") + "|draft=false"}}),
	openRow("PR3/body", nil, prArgs("11"), prWant{bodyFile: "Done.\n\nOnce merged, `closeout` can close #12.\n",
		reasons: []string{"closing-keyword"}, msgs: []string{"line 3 of the body file", "`close #12`"}}),
	openRow("PR3/title", nil, []string{"--ticket", "11", "--title", "Fix #12", "--body-file", "F"},
		prWant{bodyFile: "Text.", reasons: []string{"closing-keyword"}, msgs: []string{"the title", "`Fix #12`"}}),
	openRow("PR4/99", nil, prArgs("99"), prWant{bodyFile: "Text.", reasons: []string{"pr-names-non-issue"}, msgs: []string{"#99"}}),
	openRow("PR4/5", nil, prArgs("5"), prWant{bodyFile: "Text.", reasons: []string{"pr-names-non-issue"}, msgs: []string{"#5"}}),
	openRow("PR4/30", nil, prArgs("30"), prWant{bodyFile: "Text.", reasons: []string{"pr-names-outside-adp"}, msgs: []string{"#30"}}),
	openRow("PR4/20-closed", func(f *fake) { f.closeIssue(20, "COMPLETED") }, prArgs("20"),
		prWant{bodyFile: "Text.", reasons: []string{"pr-names-closed"}, msgs: []string{"#20"}}),
	openRow("PR5", nil, prArgs("11"), prWant{bodyFile: "## Metadata\nADP-Ticket: #11\n", reasons: []string{"adp-ticket-line"}}),
	openRow("PR6/not-on-remote", func(f *fake) { delete(f.remoteHeads, "work") }, prArgs("11"),
		prWant{bodyFile: "Text.", reasons: []string{"not-pushed"}, msgs: []string{"work"}}),
	openRow("PR6/ahead", onBranch("work", "w0rk2"), prArgs("11"),
		prWant{bodyFile: "Text.", reasons: []string{"not-pushed"}, msgs: []string{"work"}}),
	openRow("PR7", and(onBranch("main", "0123abcd"), pushed("main", "0123abcd")), prArgs("11"),
		prWant{bodyFile: "Text.", reasons: []string{"default-branch"}}),
	openRow("PR/detached", onBranch("", "w0rk"), prArgs("11"), prWant{bodyFile: "Text.", reasons: []string{"detached-head"}}),
	openRow("PR/every-reason", onBranch("main", "w0rk2"), []string{"--ticket", "99", "--title", "Fix #12", "--body-file", "F"},
		prWant{bodyFile: "ADP-Ticket: #11\nresolves #13\n",
			reasons: []string{"closing-keyword", "closing-keyword", "adp-ticket-line", "pr-names-non-issue", "default-branch", "not-pushed"},
			msgs:    []string{"the title", "line 2 of the body file"}}),
	// #172: the commits the PR would merge, read once the branch is on
	// GitHub at its local head.
	openRow("PR/commit-phrase", func(f *fake) {
		f.branchCommits = map[string][]model.Commit{"work": {{OID: "aaaa1111", Message: "Add the tokens"}, {OID: "d6d9d3d0", Message: "Fix #12's design"}}}
	}, prArgs("11"), prWant{bodyFile: "Text.", reasons: []string{"closing-keyword"}, msgs: []string{"line 1 of commit d6d9d3d's message", "`Fix #12`"}}),
	openRow("PR/commits-clean", func(f *fake) {
		f.branchCommits = map[string][]model.Commit{"work": {{OID: "aaaa1111", Message: "Address the bug reported in #12"}}}
	}, prArgs("11"), prWant{bodyFile: "Text.", opened: opened31, wrote: []string{"pr main<-work|T|" + prBody("#11", "Text.") + "|draft=false"}}),
	// The commits aren't read when GitHub doesn't have the branch as it is
	// here, or it's the default branch: the read would fail these rows.
	openRow("PR/commits-not-pushed", and(onBranch("work", "w0rk2"), func(f *fake) { f.errs["BranchCommits"] = fmt.Errorf("read") }), prArgs("11"),
		prWant{bodyFile: "Text.", reasons: []string{"not-pushed"}}),
	openRow("PR/commits-default-branch", and(onBranch("main", "0123abcd"), pushed("main", "0123abcd"), func(f *fake) { f.errs["BranchCommits"] = fmt.Errorf("read") }),
		prArgs("11"), prWant{bodyFile: "Text.", reasons: []string{"default-branch"}}),
	openRow("PR/write-failed", func(f *fake) { f.failAt = 1 }, prArgs("11"), prWant{bodyFile: "Text.",
		wrote: []string{"pr main<-work|T|" + prBody("#11", "Text.") + "|draft=false"}}),

	{id: "PR/no-ticket", args: []string{"pr", "--title", "T", "--body-file", "-"}, errMsg: "adp pr needs --ticket, --title and --body-file"},
	{id: "PR/no-title", args: []string{"pr", "--ticket", "11", "--body-file", "-"}, errMsg: "adp pr needs --ticket, --title and --body-file"},
	{id: "PR/empty-title", args: []string{"pr", "--ticket", "11", "--title", " ", "--body-file", "-"}, errMsg: "adp pr needs --ticket, --title and --body-file"},
	{id: "PR/no-body-file", args: []string{"pr", "--ticket", "11", "--title", "T"}, errMsg: "adp pr needs --ticket, --title and --body-file"},
	{id: "PR/bad-ticket", args: []string{"pr", "--ticket", "x", "--title", "T", "--body-file", "-"}, errMsg: `--ticket "x" isn't an issue number or none`},
	{id: "PR/an-argument", args: []string{"pr", "11", "--ticket", "11", "--title", "T", "--body-file", "-"}, errMsg: "adp pr takes no arguments"},
	{id: "PR/missing-body-file", args: []string{"pr", "--ticket", "11", "--title", "T", "--body-file", "/no/such/file"}, errMsg: "reading the body"},
	{id: "PR/not-a-clone", given: func(f *fake) { f.errs["CurrentBranch"] = fmt.Errorf("not inside a git clone") },
		args: []string{"pr", "--ticket", "11", "--title", "T", "--body-file", "-"}, errMsg: "not inside a git clone"},
}

func init() { rows = append(rows, prRows...) }

// runPRRow runs an adp pr row as text and as JSON, each on a fresh state,
// and checks the output, the JSON against the reference, and what was
// written.
func runPRRow(t *testing.T, ref refDoc, r row, seen map[string]bool) {
	t.Helper()
	w := r.pr
	for _, asJSON := range []bool{false, true} {
		f := base()
		if r.given != nil {
			r.given(f)
		}
		args := clone(r.args)
		if i := slices.Index(args, "F"); i > 0 && args[i-1] == "--body-file" {
			path := filepath.Join(t.TempDir(), "body.md")
			if err := os.WriteFile(path, []byte(w.bodyFile), 0o644); err != nil {
				t.Fatal(err)
			}
			args[i] = path
		}
		if asJSON {
			args = append(args, "--json")
		}
		res := run(args, nil, strings.NewReader(w.stdin), f)
		if !slices.Equal(f.calls, w.wrote) && (len(f.calls) > 0 || len(w.wrote) > 0) {
			t.Errorf("json=%v: wrote %q, want %q", asJSON, f.calls, w.wrote)
		}
		wantCode := 0
		if w.opened == "" {
			wantCode = 1
		}

		if !asJSON {
			if res.Code != wantCode {
				t.Fatalf("exit %d, want %d; stdout %q, stderr %q", res.Code, wantCode, res.Stdout, res.Stderr)
			}
			if w.opened != "" {
				num, url, _ := strings.Cut(w.opened, " ")
				if want := "opened PR " + num + ": " + url; !strings.Contains(res.Stdout, want) || res.Stderr != "" {
					t.Errorf("stdout %q, stderr %q; want %q", res.Stdout, res.Stderr, want)
				}
				continue
			}
			if res.Stdout != "" {
				t.Errorf("stdout %q, want none", res.Stdout)
			}
			for _, c := range w.reasons {
				if !strings.Contains(res.Stderr, c+": ") || !strings.Contains(res.Stderr, "hint: "+(rules.Finding{Code: c}).Hint()) {
					t.Errorf("stderr lacks %s with its hint:\n%s", c, res.Stderr)
				}
			}
			for _, m := range w.msgs {
				if !strings.Contains(res.Stderr, m) {
					t.Errorf("stderr lacks %q:\n%s", m, res.Stderr)
				}
			}
			continue
		}

		var doc map[string]any
		if err := json.Unmarshal([]byte(res.Stdout), &doc); err != nil {
			t.Fatalf("--json stdout isn't one JSON document: %v\n%s", err, res.Stdout)
		}
		if doc["command"] != "pr" || res.Code != wantCode || res.Stderr != "" {
			t.Fatalf("command %v, exit %d, stderr %q; want pr, exit %d", doc["command"], res.Code, res.Stderr, wantCode)
		}
		ref.check(t, doc, seen)
		if w.opened != "" {
			result, _ := doc["result"].(map[string]any)
			if got := fmt.Sprintf("#%v %v", result["number"], result["url"]); got != w.opened || doc["error"] != nil {
				t.Errorf("opened %q, want %q", got, w.opened)
			}
			continue
		}
		e, _ := doc["error"].(map[string]any)
		if e == nil || doc["result"] != nil {
			t.Fatalf("want an error document: %s", res.Stdout)
		}
		if w.reasons == nil {
			if _, has := e["code"]; has {
				t.Errorf("error code %v, want none", e["code"])
			}
			continue
		}
		if e["code"] != "pr-refused" {
			t.Fatalf("error code %v, want pr-refused", e["code"])
		}
		var codes, messages []string
		for _, x := range e["reasons"].([]any) {
			x := x.(map[string]any)
			codes = append(codes, x["code"].(string))
			messages = append(messages, x["message"].(string))
			if x["hint"] != (rules.Finding{Code: x["code"].(string)}).Hint() {
				t.Errorf("%s: hint %v isn't its code's", x["code"], x["hint"])
			}
		}
		if !slices.Equal(codes, w.reasons) {
			t.Errorf("reasons %q, want %q", codes, w.reasons)
		}
		for _, m := range w.msgs {
			if !slices.ContainsFunc(messages, func(s string) bool { return strings.Contains(s, m) }) {
				t.Errorf("no reason's message has %q: %q", m, messages)
			}
		}
	}
}
