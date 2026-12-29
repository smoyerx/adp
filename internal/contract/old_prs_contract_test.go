//go:build contract

package contract

import (
	"context"
	"fmt"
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

	// The base branch has a script, and moves on after the PR's branch
	// leaves it.
	base := newBranch(t, fmt.Sprintf("adp-contract-old-base-%d", stamp), testRepo.branch)
	putFile(t, base, script, "one\n")
	mergeBase := strings.TrimSpace(gh(t, "api", "repos/{owner}/{repo}/git/ref/heads/"+base, "--jq", ".object.sha"))
	head := newBranch(t, fmt.Sprintf("adp-contract-old-head-%d", stamp), base)
	putFile(t, base, script, "two\n")
	putFile(t, head, script, "three\n")
	putFile(t, head, link, "a file, not a link\n")
	putFile(t, head, skill, "x\n")
	out := strings.TrimSpace(gh(t, "pr", "create", "--base", base, "--head", head, "--title", "old PR", "--body", "ADP-Ticket: none"))

	r := github.NewReader(newRecorder(t), owner, name)
	prs, err := r.OpenPRs(ctx)
	if err != nil {
		t.Fatalf("OpenPRs: %v", err)
	}
	i := slices.IndexFunc(prs, func(pr model.PR) bool { return strings.HasSuffix(out, "/"+num(pr.Number)) })
	if i < 0 {
		t.Fatalf("OpenPRs lacks the PR %s", out)
	}
	pr := prs[i]
	headOID := strings.TrimSpace(gh(t, "api", "repos/{owner}/{repo}/git/ref/heads/"+head, "--jq", ".object.sha"))
	if pr.Title != "old PR" || pr.HeadOID != headOID || pr.BaseOID == "" {
		t.Fatalf("OpenPRs gave %+v, want its title, head %s and a base commit", pr, headOID)
	}

	got, err := github.MergeBase(ctx, testRepo.rest, owner, name, pr)
	if err != nil || got != mergeBase {
		t.Fatalf("MergeBase = %s, %v, want %s", got, err, mergeBase)
	}

	entries, err := r.DirEntries(ctx, []string{pr.HeadOID, mergeBase}, rules.SkillDirs)
	if err != nil {
		t.Fatalf("DirEntries: %v", err)
	}
	tree := strings.TrimSpace(gh(t, "api", "repos/{owner}/{repo}/git/trees/"+headOID+"?recursive=1", "--jq", `.tree[] | select(.path == ".agents/skills/adp-x") | .sha`))
	file := func(path, text string) model.TreeEntry {
		return model.TreeEntry{Path: path, Mode: bundle.ModeFile, OID: bundle.BlobHash([]byte(text))}
	}
	wantHead := []model.TreeEntry{{Path: ".agents/skills/adp-x", Mode: "040000", OID: tree}, file(link, "a file, not a link\n"), file(script, "three\n")}
	if !slices.Equal(entries[pr.HeadOID], wantHead) {
		t.Errorf("the head's entries are %v, want %v", entries[pr.HeadOID], wantHead)
	}
	if want := []model.TreeEntry{file(script, "one\n")}; !slices.Equal(entries[mergeBase], want) {
		t.Errorf("the merge base's entries are %v, want %v", entries[mergeBase], want)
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
	statuses, err := r.CommitStatuses(ctx, []string{pr.HeadOID, mergeBase}, "adp-check")
	if err != nil {
		t.Fatalf("CommitStatuses: %v", err)
	}
	if len(statuses) != 1 || statuses[mergeBase] != "SUCCESS" {
		t.Errorf("CommitStatuses = %v, want only %s, SUCCESS", statuses, mergeBase)
	}
	if runs, err := github.CheckRuns(ctx, testRepo.rest, owner, name, mergeBase, "adp-check"); err != nil || len(runs) != 0 {
		t.Errorf("CheckRuns on a commit with only a status = %+v, %v, want none", runs, err)
	}
}
