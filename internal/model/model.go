// Package model holds the facts a command reads and the Source it reads
// them from.
package model

import (
	"context"
	"fmt"
)

// Labels ADP reads (adp.md §5 Issue kinds).
const (
	LabelChange   = "adp:change"
	LabelQuickfix = "adp:quickfix"
)

// Repo is the repository and its default branch's head commit.
type Repo struct {
	Host          string
	Owner         string
	Name          string
	DefaultBranch string
	HeadOID       string
}

// TreeEntry is one entry of a git tree: a file, a symbolic link or a
// submodule, or, only where a read says so, a tree, with its path from the repository's
// root, its mode as git gives it, such as "100644" or "120000", and its
// object's hash. A symbolic link's object is the blob of its target.
type TreeEntry struct {
	Path string
	Mode string
	OID  string
}

// Issue is one issue as read from GitHub. Parent and SubIssues are issue
// numbers; the issues they name are in the same Facts when they were read.
type Issue struct {
	Number      int
	Title       string // the current title: adp spec's evidence and a slug's source
	State       string // "OPEN" or "CLOSED"
	StateReason string // GitHub's stateReason, e.g. "COMPLETED"; empty while open
	Labels      []string
	Body        string
	Parent      int // 0 when it has none
	SubIssues   []int
	Assignees   []string // logins
}

// HasLabel reports whether the issue has the label, matched by exact name.
func (i *Issue) HasLabel(name string) bool {
	for _, l := range i.Labels {
		if l == name {
			return true
		}
	}
	return false
}

// PR is one pull request as read from GitHub, with its current description.
type PR struct {
	Number int
	State  string // "OPEN", "MERGED" or "CLOSED"
	Base   string // the base branch's name
	Body   string

	// Read for adp check, and by OpenPRs.
	Title   string // the current title
	HeadOID string // the head commit

	// Read only by OpenPRs.
	BaseOID string // the base branch's commit

	// Read only for adp check.
	HeadRepo string   // the head repository, "owner/name", which may be a fork; "" when it's gone
	Files    []PRFile // the files it changes
}

// PRFile is one file a PR changes, by its path at the PR's head.
type PRFile struct {
	Path string
	// ChangeType is GitHub's: "ADDED", "MODIFIED", "RENAMED", "COPIED",
	// "CHANGED" or "DELETED".
	ChangeType string
}

// CheckResults are the results with one name on a commit: every check run
// GitHub lists as the latest, and the commit status.
type CheckResults struct {
	Runs   []CheckRun
	Status string // the commit status's state as GraphQL gives it, such as "SUCCESS"; "" for none
}

// CheckRun is one check run, with GitHub's own words for its status, such
// as "completed", and its conclusion, such as "success", "" until it
// completes. App is the id of the app that made it.
type CheckRun struct {
	ID, App            int64
	Status, Conclusion string
}

// Facts is everything a command decides from.
type Facts struct {
	Repo   Repo
	Issues map[int]*Issue
	Paths  []string          // every file path in the default branch's head commit
	Files  map[string][]byte // contents of the files read, such as design.md, by path

	// OpenPRs is every open PR in the repository, whatever its base.
	OpenPRs []PR
	// Referencing holds, for each ticket whose timeline was read, the PRs
	// in this repository that cross-reference it, each once. They are
	// candidates: only a PR's current ADP-Ticket: field decides whether it
	// names the ticket (spec §2.3).
	Referencing map[int][]PR
	// NotIssues is the numbers read that aren't issues in the repository,
	// such as PRs' numbers: change-folder numbers and numbers open PRs
	// name, read by the overview.
	NotIssues []int
	// HeadPaths is every file path in a PR's head commit; read only by adp
	// check, and only when the PR adds or changes an ADR file.
	HeadPaths []string
	// HeadSkills is every entry, as Source.HeadDirs gives it, under the
	// directories adp install writes in, .agents/skills/, .claude/skills/
	// and .adp/, at a PR's head; read only by adp check.
	HeadSkills []TreeEntry
	// Viewer is the current user's login; read only by adp implement.
	Viewer string
	// Render is GitHub's render of a change's design.md; read only by adp
	// tickets, and only when its write plan creates a ticket. Nil when not
	// read.
	Render *Render
}

// Render is the heading anchors of GitHub's render of a design.md, in
// document order, or why they couldn't be read (#54's design, GitHub's
// render of design.md).
type Render struct {
	Anchors []string
	Err     string // why there are no anchors; "" when they were read
}

// Source reads facts. The real one reads GitHub and the local clone; tests
// use a fake.
type Source interface {
	// RequireClone fails unless the working directory is in a full clone.
	RequireClone(ctx context.Context) error
	// Repo resolves the repository and reads its default branch's head.
	Repo(ctx context.Context) (Repo, error)
	// RepoNamed is Repo for the repository host/owner/name, such as the
	// one a GitHub Actions run names, rather than as gh resolves it.
	RepoNamed(ctx context.Context, name string) (Repo, error)
	// Issues reads the given issues, each with its parent and its parent's
	// sub-issues, and its own sub-issues. A number that isn't an issue is a
	// *NotIssueError.
	Issues(ctx context.Context, repo Repo, numbers []int) (map[int]*Issue, error)
	// Overview reads every open issue with an ADP label, each with its
	// sub-issues, and each of numbers as Issues reads it. The numbers that
	// aren't issues, PRs' included, are returned rather than an error.
	Overview(ctx context.Context, repo Repo, numbers []int) (map[int]*Issue, []int, error)
	// Tree lists every file path in repo.HeadOID.
	Tree(ctx context.Context, repo Repo) ([]string, error)
	// Contents reads files in repo.HeadOID, after Tree. A path that isn't
	// a file there is left out.
	Contents(ctx context.Context, repo Repo, paths []string) (map[string][]byte, error)
	// OpenPRs reads every open PR, whatever its base, with its title and its
	// head and base commits.
	OpenPRs(ctx context.Context, repo Repo) ([]PR, error)
	// PR reads PR n with its current description, head commit and changed
	// files. A number that isn't a PR is a *NotPRError.
	PR(ctx context.Context, repo Repo, n int) (PR, error)
	// HeadContents reads files at a PR's head commit, oid, from the PR's
	// head repository, which may be a fork. Every path must be a text file
	// there.
	HeadContents(ctx context.Context, repo Repo, pr int, oid string, paths []string) (map[string][]byte, error)
	// HeadTree lists every file path in pr's head commit, pr.HeadOID, from
	// its head repository, pr.HeadRepo, which may be a fork.
	HeadTree(ctx context.Context, repo Repo, pr PR) ([]string, error)
	// HeadDirs lists every entry that isn't a tree under each of dirs,
	// recursively, in pr's head commit, pr.HeadOID, from its head
	// repository, which may be a fork, ordered by path. A dir that isn't a
	// directory there gives no entries.
	HeadDirs(ctx context.Context, repo Repo, pr PR, dirs []string) ([]TreeEntry, error)
	// DirEntries lists the entries directly in each of dirs at each of
	// commits, by commit, a directory's entry having the mode "040000" and
	// its tree's hash. It asks repo itself, which has every PR's head
	// commit, a fork's PR's included. A dir that isn't a directory there
	// gives no entries; a commit that isn't there is an error.
	DirEntries(ctx context.Context, repo Repo, commits, dirs []string) (map[string][]TreeEntry, error)
	// MergeBase finds the commit where pr's head, pr.HeadOID, left its
	// base, pr.BaseOID.
	MergeBase(ctx context.Context, repo Repo, pr PR) (string, error)
	// CheckResults reads the results called name on each of commits, by
	// commit.
	CheckResults(ctx context.Context, repo Repo, commits []string, name string) (map[string]CheckResults, error)
	// CurrentBranch gives the clone's current branch and its head commit;
	// the branch is "" on a detached head. It reads only the local clone.
	CurrentBranch(ctx context.Context) (branch, oid string, err error)
	// BranchHead reads branch's head commit on GitHub, or "" when GitHub
	// has no such branch.
	BranchHead(ctx context.Context, repo Repo, branch string) (string, error)
	// Timeline reads, for each ticket, the PRs in this repository that
	// cross-reference it on its timeline, each PR once, in any state.
	Timeline(ctx context.Context, repo Repo, tickets []int) (map[int][]PR, error)
	// Viewer reads the current user's login.
	Viewer(ctx context.Context, repo Repo) (string, error)
	// Render reads GitHub's render of the file at path in repo.HeadOID and
	// returns its heading anchors, in document order.
	Render(ctx context.Context, repo Repo, path string) ([]string, error)
}

// NoLoginError says there's no GitHub login or token to use.
type NoLoginError struct {
	Host string // empty when no host could be worked out
}

func (e *NoLoginError) Error() string {
	host := e.Host
	if host == "" {
		host = "GitHub"
	}
	return fmt.Sprintf("not logged in to %s: run `gh auth login`", host)
}

// NotIssueError says a number isn't an issue in the repository.
type NotIssueError struct {
	Number int
	IsPR   bool
}

func (e *NotIssueError) Error() string {
	if e.IsPR {
		return fmt.Sprintf("#%d is a pull request, not an issue", e.Number)
	}
	return fmt.Sprintf("#%d isn't an issue in this repository", e.Number)
}

// NotPRError says a number isn't a pull request in the repository.
type NotPRError struct {
	Number  int
	IsIssue bool
}

func (e *NotPRError) Error() string {
	if e.IsIssue {
		return fmt.Sprintf("#%d is an issue, not a pull request", e.Number)
	}
	return fmt.Sprintf("#%d isn't a pull request in this repository", e.Number)
}

// Writer makes ADP's writes to the tracker, one method per write, in ADP's
// terms: issue numbers, label and branch names, never the tracker's own
// ids. Only an apply run, or adp pr, calls it (#32's spec §2.3, §2.5).
type Writer interface {
	// CreateIssue creates an issue with its title and body, and its label
	// or parent, in one request, and returns its number.
	CreateIssue(ctx context.Context, repo Repo, issue NewIssue) (int, error)
	// AddBlockedBy writes a native blocked-by dependency: issue is blocked
	// by blocker (#54's spec §2.8).
	AddBlockedBy(ctx context.Context, repo Repo, issue, blocker int) error
	// AddLabel adds the label to an issue, keeping its other labels.
	AddLabel(ctx context.Context, repo Repo, issue int, label string) error
	// Assign adds the viewer to an issue's assignees, keeping the others.
	Assign(ctx context.Context, repo Repo, issue int) error
	// Close closes an issue with a close reason.
	Close(ctx context.Context, repo Repo, issue int, reason CloseReason) error
	// Comment posts a comment on an issue.
	Comment(ctx context.Context, repo Repo, issue int, body string) error
	// CreatePR opens a pull request, for adp pr.
	CreatePR(ctx context.Context, repo Repo, pr NewPR) (PRRef, error)
	// PostStatus posts a successful commit status with a name and a
	// description on a commit.
	PostStatus(ctx context.Context, repo Repo, commit, name, description string) error
}

// NewIssue is an issue for CreateIssue to create.
type NewIssue struct {
	Title, Body string
	Label       string // "" for none
	Parent      int    // the issue it's a sub-issue of; 0 for none
}

// CloseReason is why an issue is closed, as GitHub's stateReason.
type CloseReason string

const (
	CloseCompleted  CloseReason = "COMPLETED"
	CloseNotPlanned CloseReason = "NOT_PLANNED"
)

// NewPR is a pull request for CreatePR to open: from branch Head to branch
// Base, both in the repository.
type NewPR struct {
	Base, Head  string
	Title, Body string
	Draft       bool
}

// PRRef is a pull request CreatePR opened.
type PRRef struct {
	Number int
	URL    string
}
