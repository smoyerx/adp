//go:build contract

package contract

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/smoyerx/adp/internal/bundle"
	"github.com/smoyerx/adp/internal/github"
	"github.com/smoyerx/adp/internal/model"
	"github.com/smoyerx/adp/internal/rules"
)

// The reads adp pass-old-prs decides from (#301's design, What it reads):
// an open PR's title, head and base; the commit where its branch left its
// base, though the base has moved on; the installed entries at both
// commits, with none for a directory that isn't there; and the results
// named adp-check on its head, from a check run and from a commit status.
func TestReaderReadsOldPRs(t *testing.T) {
	ctx := context.Background()
	stamp := time.Now().UnixNano()
	owner, name := testRepo.repo.Owner, testRepo.repo.Name
	const script, skill, link = ".adp/install.sh", ".agents/skills/adp-x/SKILL.md", ".claude/skills/adp-x"

	// The base branch moves on after the PR's branch leaves it, in a file
	// the PR doesn't change: GitHub runs no pull_request workflow on a PR
	// that conflicts with its base.
	base := newBranch(t, fmt.Sprintf("adp-contract-old-base-%d", stamp), testRepo.branch)
	putFile(t, base, script, "one\n")
	mergeBase := strings.TrimSpace(gh(t, "api", "repos/{owner}/{repo}/git/ref/heads/"+base, "--jq", ".object.sha"))
	head := newBranch(t, fmt.Sprintf("adp-contract-old-head-%d", stamp), base)
	putFile(t, base, fmt.Sprintf("contract/old-base-%d.txt", stamp), "moved on\n")
	putFile(t, head, script, "two\n")
	putFile(t, head, link, "a file, not a link\n")
	putFile(t, head, skill, "x\n")
	out := strings.TrimSpace(gh(t, "pr", "create", "--base", base, "--head", head, "--title", "old PR", "--body", "ADP-Ticket: none"))

	r := github.NewReader(newRecorder(t), owner, name)
	headOID := strings.TrimSpace(gh(t, "api", "repos/{owner}/{repo}/git/ref/heads/"+head, "--jq", ".object.sha"))
	// The list of open PRs can lag the PR's creation by a few seconds.
	var pr model.PR
	eventually(t, "the list of open PRs to have "+out+" at "+headOID, func() (bool, any) {
		prs, err := r.OpenPRs(ctx)
		if err != nil {
			t.Fatalf("OpenPRs: %v", err)
		}
		i := slices.IndexFunc(prs, func(pr model.PR) bool { return strings.HasSuffix(out, "/"+num(pr.Number)) })
		if i < 0 {
			return false, prs
		}
		pr = prs[i]
		return pr.HeadOID == headOID, pr
	})
	if pr.Title != "old PR" || pr.HeadOID != headOID || pr.BaseOID == "" {
		t.Fatalf("OpenPRs gave %+v, want its title, head %s and a base commit", pr, headOID)
	}

	got, err := github.MergeBase(ctx, testRepo.rest, owner, name, pr)
	if err != nil || got != mergeBase {
		t.Fatalf("MergeBase = %s, %v, want %s", got, err, mergeBase)
	}

	// The run has installed ADP's skills in the repository, so the entries
	// wanted are those the trees API lists directly in each directory.
	none := fmt.Sprintf("contract/none-%d", stamp)
	entries, err := r.DirEntries(ctx, []string{pr.HeadOID, mergeBase}, append(slices.Clone(rules.SkillDirs), none))
	if err != nil {
		t.Fatalf("DirEntries: %v", err)
	}
	for _, commit := range []string{pr.HeadOID, mergeBase} {
		var tree struct {
			Tree []struct{ Path, Mode, SHA string }
		}
		if err := testRepo.rest.DoWithContext(ctx, "GET", fmt.Sprintf("repos/%s/%s/git/trees/%s?recursive=1", owner, name, commit), nil, &tree); err != nil {
			t.Fatalf("trees API: %v", err)
		}
		var want []model.TreeEntry
		for _, e := range tree.Tree {
			if slices.Contains(rules.SkillDirs, path.Dir(e.Path)) {
				want = append(want, model.TreeEntry{Path: e.Path, Mode: e.Mode, OID: e.SHA})
			}
		}
		got := slices.Clone(entries[commit])
		for _, l := range [][]model.TreeEntry{got, want} {
			slices.SortFunc(l, func(a, b model.TreeEntry) int { return strings.Compare(a.Path, b.Path) })
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s's entries are %v, want %v", commit, got, want)
		}
	}
	has := func(commit, path, oid string) bool {
		return slices.ContainsFunc(entries[commit], func(e model.TreeEntry) bool { return e.Path == path && (oid == "" || e.OID == oid) })
	}
	if !has(pr.HeadOID, script, bundle.BlobHash([]byte("two\n"))) || !has(mergeBase, script, bundle.BlobHash([]byte("one\n"))) {
		t.Errorf("%s isn't the PR's at its head and the base's at the merge base", script)
	}
	for _, p := range []string{path.Dir(skill), link} {
		if !has(pr.HeadOID, p, "") || has(mergeBase, p, "") {
			t.Errorf("%s isn't only at the PR's head", p)
		}
	}
	if _, err := r.DirEntries(ctx, []string{strings.Repeat("f", 40)}, rules.SkillDirs); err == nil {
		t.Error("DirEntries of a commit that isn't there gave no error")
	}

	// The stub passes the PR's description, so its check run succeeds.
	waitRuns(t, head, 1)
	runs, err := github.CheckRuns(ctx, testRepo.rest, owner, name, pr.HeadOID, "adp-check")
	if err != nil {
		t.Fatalf("CheckRuns: %v", err)
	}
	if len(runs) != 1 || runs[0].ID == 0 || runs[0].App == 0 || runs[0].Status != "completed" || runs[0].Conclusion != "success" {
		t.Errorf("CheckRuns = %+v, want one that succeeded, with its app", runs)
	}
	postPass(t, mergeBase)
	// GraphQL can lag the REST read that postPass waits for.
	eventually(t, "only "+mergeBase+" to have an adp-check status, SUCCESS", func() (bool, any) {
		statuses, err := r.CommitStatuses(ctx, []string{pr.HeadOID, mergeBase}, "adp-check")
		if err != nil {
			t.Fatalf("CommitStatuses: %v", err)
		}
		return len(statuses) == 1 && statuses[mergeBase] == "SUCCESS", statuses
	})
	if runs, err := github.CheckRuns(ctx, testRepo.rest, owner, name, mergeBase, "adp-check"); err != nil || len(runs) != 0 {
		t.Errorf("CheckRuns on a commit with only a status = %+v, %v, want none", runs, err)
	}
}

// eventually waits up to a minute for read to give what's wanted, and fails
// with the last thing it read if it never does.
func eventually(t *testing.T, want string, read func() (ok bool, got any)) {
	t.Helper()
	deadline := time.Now().Add(time.Minute)
	for {
		ok, got := read()
		if ok {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("waited a minute for %s; have %+v", want, got)
		}
		time.Sleep(3 * time.Second)
	}
}
