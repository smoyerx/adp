//go:build contract

package contract

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"adp/internal/github"
	"adp/internal/model"
)

// newPR opens a PR against the default branch, from a new branch with one
// new file, made through the API so no clone is needed. Its number is read
// from gh's output. When the test ends, the PR is closed if still open, and
// its branch is deleted.
func newPR(t *testing.T, name, body string) int {
	t.Helper()
	n, _ := newPRWithFiles(t, name, body, nil)
	return n
}

// newPRWithFiles is newPR, with more files added on the PR's branch, each
// by its path and content. It returns the PR's number and its branch.
func newPRWithFiles(t *testing.T, name, body string, files map[string]string) (int, string) {
	t.Helper()
	branch := fmt.Sprintf("adp-contract-%s-%d", name, time.Now().UnixNano())
	sha := strings.TrimSpace(gh(t, "api", "repos/{owner}/{repo}/git/ref/heads/"+scratch.branch, "--jq", ".object.sha"))
	gh(t, "api", "-X", "POST", "repos/{owner}/{repo}/git/refs", "-f", "ref=refs/heads/"+branch, "-f", "sha="+sha)
	t.Cleanup(func() {
		if out, err := ghRun("api", "-X", "DELETE", "repos/{owner}/{repo}/git/refs/heads/"+branch); err != nil {
			t.Logf("couldn't delete branch %s: %v\n%s", branch, err, out)
		}
	})
	content := base64.StdEncoding.EncodeToString([]byte(scratch.tag + "\n"))
	gh(t, "api", "-X", "PUT", "repos/{owner}/{repo}/contents/contract/"+branch+".txt",
		"-f", "message=Add "+branch, "-f", "content="+content, "-f", "branch="+branch)
	for path, text := range files {
		gh(t, "api", "-X", "PUT", "repos/{owner}/{repo}/contents/"+escapePath(path),
			"-f", "message=Add "+path, "-f", "content="+base64.StdEncoding.EncodeToString([]byte(text)), "-f", "branch="+branch)
	}

	out := strings.TrimSpace(gh(t, "pr", "create", "--base", scratch.branch, "--head", branch,
		"--title", scratch.tag+": "+name, "--body", body))
	n, err := strconv.Atoi(out[strings.LastIndex(out, "/")+1:])
	if err != nil {
		t.Fatalf("no PR number in gh's output %q", out)
	}
	t.Cleanup(func() {
		if state, _ := ghRun("pr", "view", num(n), "--json", "state", "--jq", ".state"); strings.TrimSpace(state) == "OPEN" {
			if out, err := ghRun("pr", "close", num(n)); err != nil {
				t.Logf("couldn't close PR #%d: %v\n%s", n, err, out)
			}
		}
	})
	return n, branch
}

// escapePath escapes each of a path's components for a URL.
func escapePath(path string) string {
	parts := strings.Split(path, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return strings.Join(parts, "/")
}

// editPR replaces PR n's description.
func editPR(t *testing.T, n int, body string) {
	t.Helper()
	gh(t, "pr", "edit", num(n), "--body", body)
}

// mergePR squash-merges PR n, retrying while the ruleset waits for the
// stub adp-check to pass.
func mergePR(t *testing.T, n int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Minute)
	for {
		out, err := ghRun("pr", "merge", num(n), "--squash")
		if err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("couldn't merge PR #%d within 3 minutes: %v\n%s", n, err, out)
		}
		time.Sleep(10 * time.Second)
	}
}

// timeline reads tickets' cross-referencing PRs through the CLI's reader,
// retrying until ok accepts them, since GitHub records cross-references a
// few seconds after the edit. It returns the last read.
func timeline(t *testing.T, rec *recorder, ok func(map[int][]model.PR) bool, tickets ...int) map[int][]model.PR {
	t.Helper()
	r := github.NewReader(rec, scratch.repo.Owner, scratch.repo.Name)
	deadline := time.Now().Add(90 * time.Second)
	for {
		got, err := r.Timeline(context.Background(), tickets)
		if err != nil {
			t.Fatalf("reader: %v", err)
		}
		if ok(got) || time.Now().After(deadline) {
			return got
		}
		time.Sleep(5 * time.Second)
	}
}

// find returns PR n among prs.
func find(prs []model.PR, n int) (model.PR, bool) {
	for _, p := range prs {
		if p.Number == n {
			return p, true
		}
	}
	return model.PR{}, false
}

// has reports whether prs has PR n in the given state with the given body.
func has(prs []model.PR, n int, state, body string) bool {
	p, ok := find(prs, n)
	return ok && p.State == state && p.Body == body && p.Base == scratch.branch
}

// Spec §2.11: editing a PR's description to add ADP-Ticket: #N, or to
// correct it from another issue, records a cross-reference on #N's timeline
// at the edit; the old one stays on the issue the field used to name; and
// both report the PR's current state and description.
func TestEditingFieldRecordsCrossReference(t *testing.T) {
	rec := newRecorder(t)
	target := newIssue(t, "target", "Target ticket.")
	wrong := newIssue(t, "wrong", "Wrong ticket.")
	added := newPR(t, "added", "No ticket field yet.")
	corrected := newPR(t, "corrected", "ADP-Ticket: #"+num(wrong))
	timeline(t, rec, func(m map[int][]model.PR) bool { _, ok := find(m[wrong], corrected); return ok }, wrong)

	body := "ADP-Ticket: #" + num(target)
	editPR(t, added, body)
	editPR(t, corrected, body)
	got := timeline(t, rec, func(m map[int][]model.PR) bool {
		return has(m[target], added, "OPEN", body) && has(m[target], corrected, "OPEN", body) && has(m[wrong], corrected, "OPEN", body)
	}, target, wrong)

	if !has(got[target], added, "OPEN", body) {
		t.Errorf("#%d's timeline lacks PR #%d (field added by edit), open with its current description: %+v", target, added, got[target])
	}
	if !has(got[target], corrected, "OPEN", body) {
		t.Errorf("#%d's timeline lacks PR #%d (field corrected by edit), open with its current description: %+v", target, corrected, got[target])
	}
	if !has(got[wrong], corrected, "OPEN", body) {
		t.Errorf("#%d's timeline lost its stale reference from PR #%d, or it doesn't show the current description: %+v", wrong, corrected, got[wrong])
	}

	// The reader's list of open PRs gives the same current state, base and
	// description.
	open, err := github.NewReader(rec, scratch.repo.Owner, scratch.repo.Name).OpenPRs(context.Background())
	if err != nil {
		t.Fatalf("reader: %v", err)
	}
	for _, p := range []int{added, corrected} {
		if !has(open, p, "OPEN", body) {
			t.Errorf("reader: the open PRs lack #%d, open on %s with its current description: %+v", p, scratch.branch, open)
		}
	}
}

// Spec §2.11: merged PRs report MERGED, and a plain ADP-Ticket: line closes
// nothing. A closing keyword does close its issue, as completed, which P17's
// fixture assumes.
func TestMergedPRReportsMergedAndClosesNothing(t *testing.T) {
	rec := newRecorder(t)
	ticket := newIssue(t, "ticket", "Ticket.")
	fixed := newIssue(t, "fixed", "Closed by a closing keyword.")
	body := "ADP-Ticket: #" + num(ticket) + "\n\nFixes #" + num(fixed)
	p := newPR(t, "merged", body)
	mergePR(t, p)

	got := timeline(t, rec, func(m map[int][]model.PR) bool { return has(m[ticket], p, "MERGED", body) }, ticket)
	if !has(got[ticket], p, "MERGED", body) {
		t.Errorf("#%d's timeline lacks PR #%d as MERGED into %s: %+v", ticket, p, scratch.branch, got[ticket])
	}
	if i := readIssues(t, rec, ticket)[ticket]; i.State != "OPEN" {
		t.Errorf("merging PR #%d left #%d %s, want OPEN: a plain ADP-Ticket: line closed it", p, ticket, i.State)
	}
	deadline := time.Now().Add(90 * time.Second)
	for {
		i := readIssues(t, rec, fixed)[fixed]
		if i.State == "CLOSED" && i.StateReason == "COMPLETED" {
			break
		}
		if time.Now().After(deadline) {
			t.Errorf("merging PR #%d with Fixes #%d left it %s, %s; want CLOSED, COMPLETED", p, fixed, i.State, i.StateReason)
			break
		}
		time.Sleep(5 * time.Second)
	}
}

// Spec §2.11: editing a merged PR's description records a cross-reference
// on the newly named issue, and the PR reports MERGED with its edited
// description.
func TestEditingMergedPRRecordsCrossReference(t *testing.T) {
	rec := newRecorder(t)
	first := newIssue(t, "first", "Named at merge.")
	later := newIssue(t, "later", "Named after merge.")
	p := newPR(t, "edited-after-merge", "ADP-Ticket: #"+num(first))
	mergePR(t, p)

	body := "ADP-Ticket: #" + num(later)
	editPR(t, p, body)
	got := timeline(t, rec, func(m map[int][]model.PR) bool { return has(m[later], p, "MERGED", body) }, later)
	if !has(got[later], p, "MERGED", body) {
		t.Errorf("#%d's timeline lacks PR #%d, MERGED with its edited description: %+v", later, p, got[later])
	}
}
