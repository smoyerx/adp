//go:build contract

package contract

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"adp/internal/bundle"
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

	gh(t, "pr", "edit", num(p), "--title", "reruns, retitled")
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
	r := github.NewReader(rec, testRepo.repo.Owner, testRepo.repo.Name)
	pr, err := r.PR(context.Background(), p)
	if err != nil {
		t.Fatalf("reader: %v", err)
	}
	head := strings.TrimSpace(gh(t, "api", "repos/{owner}/{repo}/git/ref/heads/"+branch, "--jq", ".object.sha"))
	if pr.Number != p || pr.State != "OPEN" || pr.Base != testRepo.branch || pr.Body != "ADP-Ticket: none" || pr.HeadOID != head {
		t.Errorf("PR = %+v, want #%d, OPEN, base %s, its description, head %s", pr, p, testRepo.branch, head)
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

// The head tree adp check reads for ADR files (#123's design): a PR's
// headRepository names the repository to read its head from, and the trees
// API with recursive=1 lists every file at the head, nested docs/adr/
// files included, and says whether it truncated the list.
func TestReaderReadsPRHeadTree(t *testing.T) {
	rec := newRecorder(t)
	ctx := context.Background()
	files := map[string]string{
		"contract/docs/adr/1-x.md":             "---\nstatus: accepted\nsuperseded_by: null\n---\n# X\n",
		"contract/libs/a b/docs/adr/2-y.md":    "# Y\n",
		"contract/libs/a b/docs/adr/README.md": "# ADRs\n",
	}
	p, _ := newPRWithFiles(t, "tree", "ADP-Ticket: none", files)
	pr, err := github.NewReader(rec, testRepo.repo.Owner, testRepo.repo.Name).PR(ctx, p)
	if err != nil {
		t.Fatalf("reader: %v", err)
	}
	if want := testRepo.repo.Owner + "/" + testRepo.repo.Name; pr.HeadRepo != want {
		t.Fatalf("HeadRepo = %q, want %q", pr.HeadRepo, want)
	}
	got, err := github.HeadTree(ctx, testRepo.rest, p, pr.HeadRepo, pr.HeadOID)
	if err != nil {
		t.Fatalf("HeadTree: %v", err)
	}
	for path := range files {
		if !slices.Contains(got, path) {
			t.Errorf("head tree lacks %s", path)
		}
	}
	// Directories aren't listed: only blobs.
	for _, dir := range []string{"contract", "contract/docs/adr", "contract/libs/a b/docs/adr"} {
		if slices.Contains(got, dir) {
			t.Errorf("head tree lists the directory %s", dir)
		}
	}
	// GitHub gives truncated on every response, so HeadTree can tell a
	// partial list from a whole one.
	var raw map[string]any
	if err := testRepo.rest.DoWithContext(ctx, "GET",
		fmt.Sprintf("repos/%s/git/trees/%s?recursive=1", pr.HeadRepo, pr.HeadOID), nil, &raw); err != nil {
		t.Fatalf("trees API: %v", err)
	}
	if truncated, ok := raw["truncated"].(bool); !ok || truncated {
		t.Errorf("trees API truncated = %v, want false, present", raw["truncated"])
	}
}

// The installed skills adp check reads (#3's design, adp check and the
// installed skills): a directory at a PR's head resolves to its tree, and
// the trees API gives a file's blob hash as git computes it, and a symbolic
// link as mode 120000 whose blob is its target. A path with no directory
// resolves to none.
func TestReaderReadsInstalledSkillsAtPRHead(t *testing.T) {
	ctx := context.Background()
	branch := fmt.Sprintf("adp-contract-skills-%d", time.Now().UnixNano())
	dir := "contract/" + branch
	file, fileText := dir+"/skills/adp-x/SKILL.md", "---\nname: adp-x\n---\nü\n"
	link, linkTarget := dir+"/links/adp-x", "../../skills/adp-x"

	// A commit on the default branch's head with the file and the link,
	// made through the git data API, so the link is a link.
	base := strings.TrimSpace(gh(t, "api", "repos/{owner}/{repo}/git/ref/heads/"+testRepo.branch, "--jq", ".object.sha"))
	baseTree := strings.TrimSpace(gh(t, "api", "repos/{owner}/{repo}/git/commits/"+base, "--jq", ".tree.sha"))
	repoPath := "repos/" + testRepo.repo.Owner + "/" + testRepo.repo.Name
	post := func(path string, body any) map[string]any {
		t.Helper()
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		var out map[string]any
		if err := testRepo.rest.DoWithContext(ctx, "POST", repoPath+path, bytes.NewReader(data), &out); err != nil {
			t.Fatalf("POST %s: %v", path, err)
		}
		return out
	}
	tree := post("/git/trees", map[string]any{"base_tree": baseTree, "tree": []map[string]string{
		{"path": file, "mode": "100644", "type": "blob", "content": fileText},
		{"path": link, "mode": "120000", "type": "blob", "content": linkTarget},
	}})
	commit := post("/git/commits", map[string]any{"message": "Add " + branch, "tree": tree["sha"], "parents": []string{base}})
	post("/git/refs", map[string]any{"ref": "refs/heads/" + branch, "sha": commit["sha"]})
	out := strings.TrimSpace(gh(t, "pr", "create", "--base", testRepo.branch, "--head", branch,
		"--title", "skills", "--body", "ADP-Ticket: none"))
	p, err := strconv.Atoi(out[strings.LastIndex(out, "/")+1:])
	if err != nil {
		t.Fatalf("no PR number in gh's output %q", out)
	}

	r := github.NewReader(newRecorder(t), testRepo.repo.Owner, testRepo.repo.Name)
	pr, err := r.PR(ctx, p)
	if err != nil {
		t.Fatalf("reader: %v", err)
	}
	dirs := []string{dir + "/skills", dir + "/links", dir + "/none", file}
	oids, err := r.HeadTreeOIDs(ctx, p, pr.HeadOID, dirs)
	if err != nil {
		t.Fatalf("HeadTreeOIDs: %v", err)
	}
	if len(oids) != 2 || oids[dir+"/skills"] == "" || oids[dir+"/links"] == "" {
		t.Fatalf("HeadTreeOIDs = %v, want the two directories only: no missing path, no file", oids)
	}
	var got []model.TreeEntry
	for _, d := range dirs[:2] {
		entries, err := github.DirTree(ctx, testRepo.rest, p, pr.HeadRepo, d, oids[d])
		if err != nil {
			t.Fatalf("DirTree(%s): %v", d, err)
		}
		got = append(got, entries...)
	}
	want := []model.TreeEntry{
		{Path: file, Mode: bundle.ModeFile, OID: bundle.BlobHash([]byte(fileText))},
		{Path: link, Mode: bundle.ModeLink, OID: bundle.BlobHash([]byte(linkTarget))},
	}
	if !slices.Equal(got, want) {
		t.Errorf("the head's entries are %v, want %v: hashes as git computes them, and the link as mode 120000 with its target's blob", got, want)
	}
}

// The reader tells an issue from a PR, and both from a number that is
// neither, which the fixtures for L9, P2, P7, C10 and X2 assume.
func TestReaderTellsIssuesAndPRsApart(t *testing.T) {
	rec := newRecorder(t)
	ctx := context.Background()
	i := newIssue(t, "issue", "An issue.")
	p := newPR(t, "pr", "ADP-Ticket: none")
	missing := max(i, p) + 100000
	r := github.NewReader(rec, testRepo.repo.Owner, testRepo.repo.Name)

	for _, c := range []struct {
		n    int
		isPR bool
	}{{p, true}, {missing, false}} {
		_, err := r.Issues(ctx, []int{c.n})
		var ni *model.NotIssueError
		if !errors.As(err, &ni) || ni.Number != c.n || ni.IsPR != c.isPR {
			t.Errorf("reader: Issues(#%d) error = %v, want a NotIssueError with IsPR %v", c.n, err, c.isPR)
		}
	}
	issues, notIssues, err := r.Overview(ctx, []int{i, p, missing})
	if err != nil {
		t.Fatalf("reader: %v", err)
	}
	if issues[i] == nil || issues[p] != nil || !slices.Equal(sorted(notIssues...), sorted(p, missing)) {
		t.Errorf("reader: Overview read #%d as %+v and gave %v as not issues; want #%d an issue, and #%d and #%d not", i, issues[i], notIssues, i, p, missing)
	}
	for _, c := range []struct {
		n       int
		isIssue bool
	}{{i, true}, {missing, false}} {
		_, err := r.PR(ctx, c.n)
		var np *model.NotPRError
		if !errors.As(err, &np) || np.Number != c.n || np.IsIssue != c.isIssue {
			t.Errorf("reader: PR(#%d) error = %v, want a NotPRError with IsIssue %v", c.n, err, c.isIssue)
		}
	}
}

// The change types adp check decides from, which X4, X7 and their variants
// assume: a changed file is MODIFIED, a deleted one DELETED, and a renamed
// one RENAMED under its new path. The PR is based on a branch of the
// test's own, holding the files it changes, so the default branch is never
// touched.
func TestReaderReadsPRChangeTypes(t *testing.T) {
	rec := newRecorder(t)
	stamp := time.Now().UnixNano()
	dir := fmt.Sprintf("contract/types-%d", stamp)
	text := strings.Repeat("A line that stays the same, so GitHub sees a rename.\n", 20)
	base := newBranch(t, fmt.Sprintf("adp-contract-types-base-%d", stamp), testRepo.branch)
	putFile(t, base, dir+"/modified.md", "before\n")
	putFile(t, base, dir+"/deleted.md", "deleted\n")
	putFile(t, base, dir+"/old-name.md", text)
	head := newBranch(t, fmt.Sprintf("adp-contract-types-head-%d", stamp), base)
	putFile(t, head, dir+"/modified.md", "after\n")
	deleteFile(t, head, dir+"/deleted.md")
	putFile(t, head, dir+"/new-name.md", text)
	deleteFile(t, head, dir+"/old-name.md")

	out := strings.TrimSpace(gh(t, "pr", "create", "--base", base, "--head", head,
		"--title", "change types", "--body", "ADP-Ticket: none"))
	p, err := strconv.Atoi(out[strings.LastIndex(out, "/")+1:])
	if err != nil {
		t.Fatalf("no PR number in gh's output %q", out)
	}
	pr, err := github.NewReader(rec, testRepo.repo.Owner, testRepo.repo.Name).PR(context.Background(), p)
	if err != nil {
		t.Fatalf("reader: %v", err)
	}
	want := []model.PRFile{
		{Path: dir + "/deleted.md", ChangeType: "DELETED"},
		{Path: dir + "/modified.md", ChangeType: "MODIFIED"},
		{Path: dir + "/new-name.md", ChangeType: "RENAMED"},
	}
	got := slices.Clone(pr.Files)
	slices.SortFunc(got, func(a, b model.PRFile) int { return strings.Compare(a.Path, b.Path) })
	if !slices.Equal(got, want) {
		t.Errorf("files = %+v, want %+v", got, want)
	}
}

// newBranch creates a branch at from's head. It stays when the test ends:
// the run deletes the repository.
func newBranch(t *testing.T, name, from string) string {
	t.Helper()
	sha := strings.TrimSpace(gh(t, "api", "repos/{owner}/{repo}/git/ref/heads/"+from, "--jq", ".object.sha"))
	gh(t, "api", "-X", "POST", "repos/{owner}/{repo}/git/refs", "-f", "ref=refs/heads/"+name, "-f", "sha="+sha)
	return name
}

// putFile creates or replaces a file on a branch, in a commit of its own.
func putFile(t *testing.T, branch, path, text string) {
	t.Helper()
	args := []string{"api", "-X", "PUT", "repos/{owner}/{repo}/contents/" + escapePath(path),
		"-f", "message=Write " + path, "-f", "content=" + base64.StdEncoding.EncodeToString([]byte(text)), "-f", "branch=" + branch}
	if sha, err := ghRun("api", "repos/{owner}/{repo}/contents/"+escapePath(path)+"?ref="+branch, "--jq", ".sha"); err == nil {
		args = append(args, "-f", "sha="+strings.TrimSpace(sha))
	}
	gh(t, args...)
}

// deleteFile deletes a file on a branch, in a commit of its own.
func deleteFile(t *testing.T, branch, path string) {
	t.Helper()
	sha := strings.TrimSpace(gh(t, "api", "repos/{owner}/{repo}/contents/"+escapePath(path)+"?ref="+branch, "--jq", ".sha"))
	gh(t, "api", "-X", "DELETE", "repos/{owner}/{repo}/contents/"+escapePath(path),
		"-f", "message=Delete "+path, "-f", "sha="+sha, "-f", "branch="+branch)
}
