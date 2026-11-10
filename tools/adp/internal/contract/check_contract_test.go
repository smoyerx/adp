//go:build contract

package contract

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"adp/internal/github"
	"adp/internal/model"
)

// run is one run of the stub adp-check workflow.
type run struct {
	ID         int64  `json:"databaseId"`
	Event      string `json:"event"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	CreatedAt  string `json:"createdAt"`
}

// checkRuns lists the stub adp-check's runs for a branch, oldest first.
func checkRuns(t *testing.T, branch string) []run {
	t.Helper()
	out := gh(t, "run", "list", "--branch", branch, "--workflow", "adp-check", "--limit", "100",
		"--json", "databaseId,event,status,conclusion,createdAt")
	var runs []run
	if err := json.Unmarshal([]byte(out), &runs); err != nil {
		t.Fatalf("gh run list: %v\n%s", err, out)
	}
	slices.SortFunc(runs, func(a, b run) int { return strings.Compare(a.CreatedAt, b.CreatedAt) })
	return runs
}

// waitRuns waits until a branch has n runs of the stub adp-check, all
// completed, and returns them, oldest first. GitHub starts a run a few
// seconds after the event.
func waitRuns(t *testing.T, branch string, n int) []run {
	t.Helper()
	deadline := time.Now().Add(4 * time.Minute)
	for {
		runs := checkRuns(t, branch)
		done := !slices.ContainsFunc(runs, func(r run) bool { return r.Status != "completed" })
		if len(runs) >= n && done {
			return runs
		}
		if time.Now().After(deadline) {
			t.Fatalf("waited 4 minutes for %d completed adp-check runs on %s; have %+v", n, branch, runs)
		}
		time.Sleep(5 * time.Second)
	}
}

// conclusions gives each run's conclusion, checking each ran on a
// pull_request event.
func conclusions(t *testing.T, runs []run) []string {
	t.Helper()
	var out []string
	for _, r := range runs {
		if r.Event != "pull_request" {
			t.Errorf("run %d was for a %s event, want pull_request", r.ID, r.Event)
		}
		out = append(out, r.Conclusion)
	}
	return out
}

// Spec §2.11: a pull_request workflow re-runs on edited, including a
// title-only edit and an edit to a merged PR, and each run's result follows
// the description at that time.
func TestCheckRerunsOnEdited(t *testing.T) {
	ticket := newIssue(t, "ticket", "Ticket.")
	valid, invalid := "ADP-Ticket: #"+num(ticket), "ADP-Ticket: banana"
	p, branch := newPRWithFiles(t, "reruns", invalid, nil)
	want := []string{"failure"}
	check := func(what string) {
		t.Helper()
		got := conclusions(t, waitRuns(t, branch, len(want)))
		if !slices.Equal(got, want) {
			t.Fatalf("after %s, adp-check runs concluded %v, want %v", what, got, want)
		}
	}
	check("opening with an invalid field")

	editPR(t, p, valid)
	want = append(want, "success")
	check("editing the description to a valid field")

	gh(t, "pr", "edit", num(p), "--title", scratch.tag+": reruns, retitled")
	want = append(want, "success")
	check("a title-only edit")

	editPR(t, p, valid+"\n"+valid)
	want = append(want, "failure")
	check("editing in a second ADP-Ticket: line")

	editPR(t, p, valid)
	want = append(want, "success")
	check("editing back to one line")

	mergePR(t, p)
	editPR(t, p, invalid)
	want = append(want, "failure")
	check("editing the merged PR's description to an invalid field")
}

// mergeRefused reports whether GitHub refuses to merge PR n now, and if it
// doesn't refuse, the PR is merged.
func mergeRefused(t *testing.T, n int) bool {
	t.Helper()
	out, err := ghRun("pr", "merge", num(n), "--squash")
	if err != nil && !strings.Contains(out, "base branch policy") {
		t.Fatalf("gh pr merge %d failed for another reason than the ruleset: %v\n%s", n, err, out)
	}
	return err != nil
}

// Spec §2.11: a ruleset-required check gates on its latest run: earlier
// failed runs don't block once the latest passes, and a later failing run
// blocks a PR that passed before.
func TestRulesetGatesOnLatestRun(t *testing.T) {
	ticket := newIssue(t, "ticket", "Ticket.")
	valid, invalid := "ADP-Ticket: #"+num(ticket), "ADP-Ticket: banana"
	p, branch := newPRWithFiles(t, "gate", invalid, nil)
	waitRuns(t, branch, 1)
	if !mergeRefused(t, p) {
		t.Fatalf("PR #%d merged with its only adp-check run failed: the ruleset doesn't gate", p)
	}

	editPR(t, p, valid)
	waitRuns(t, branch, 2)
	editPR(t, p, invalid)
	runs := waitRuns(t, branch, 3)
	if got := conclusions(t, runs); !slices.Equal(got, []string{"failure", "success", "failure"}) {
		t.Fatalf("adp-check runs concluded %v, want failure, success, failure", got)
	}
	if !mergeRefused(t, p) {
		t.Fatalf("PR #%d merged though its latest adp-check run failed after one passed", p)
	}

	editPR(t, p, valid)
	waitRuns(t, branch, 4)
	// mergeStateStatus can lag the run by a few seconds.
	deadline := time.Now().Add(time.Minute)
	for mergeRefused(t, p) {
		if time.Now().After(deadline) {
			t.Fatalf("PR #%d can't merge though its latest adp-check run passed, after earlier ones failed", p)
		}
		time.Sleep(5 * time.Second)
	}
}

// The reader's PR read, which adp check relies on: a PR's current
// description, head commit and changed files, and their contents at the
// head, for paths that need escaping too.
func TestReaderReadsPRFilesAndHead(t *testing.T) {
	rec := newRecorder(t)
	files := map[string]string{
		"contract/docs/changes/1-x/design.md":    "# Design\n\n## Slices\n",
		`contract/docs/changes/2-a "b"/notes.md`: "notes: ü\n",
	}
	p, branch := newPRWithFiles(t, "files", "ADP-Ticket: none", files)
	r := github.NewReader(rec, scratch.repo.Owner, scratch.repo.Name)
	pr, err := r.PR(context.Background(), p)
	if err != nil {
		t.Fatalf("reader: %v", err)
	}
	head := strings.TrimSpace(gh(t, "api", "repos/{owner}/{repo}/git/ref/heads/"+branch, "--jq", ".object.sha"))
	if pr.Number != p || pr.State != "OPEN" || pr.Base != scratch.branch || pr.Body != "ADP-Ticket: none" || pr.HeadOID != head {
		t.Errorf("PR = %+v, want #%d, OPEN, base %s, its description, head %s", pr, p, scratch.branch, head)
	}
	var paths []string
	for path := range files {
		paths = append(paths, path)
		if !slices.Contains(pr.Files, model.PRFile{Path: path, ChangeType: "ADDED"}) {
			t.Errorf("files %+v lack %s as ADDED", pr.Files, path)
		}
	}
	got, err := r.HeadContents(context.Background(), p, pr.HeadOID, paths)
	if err != nil {
		t.Fatalf("reader: %v", err)
	}
	want := map[string][]byte{}
	for path, text := range files {
		want[path] = []byte(text)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("head contents = %q, want %q", got, want)
	}
}
