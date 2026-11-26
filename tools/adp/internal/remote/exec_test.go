package remote

import (
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Push makes one commit on main of the first commit's files, in a repository
// that has nothing yet.
func TestExecPush(t *testing.T) {
	bare := filepath.Join(t.TempDir(), "r.git")
	if out, err := exec.Command("git", "init", "--bare", "-q", bare).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	if err := (Exec{}).Push(ctx, bare, "tok", Commit{Branch: "main", Message: "First", Files: FirstCommit()}); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) string {
		out, err := exec.Command("git", append([]string{"-C", bare}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	if n := git("rev-list", "--count", "main"); n != "1" {
		t.Errorf("main has %s commits, want 1", n)
	}
	first := []string{".github/ISSUE_TEMPLATE/bug.yml", ".github/ISSUE_TEMPLATE/config.yml", ".github/ISSUE_TEMPLATE/feature.md", ".github/workflows/adp-check.yml", "README.md"}
	if files := strings.Split(git("ls-tree", "-r", "--name-only", "main"), "\n"); !slices.Equal(files, first) {
		t.Errorf("files %q, want %q", files, first)
	}

	// A commit on main's head, as the live tests' fixtures are pushed: main
	// gains a second commit, with the first commit's files and its own.
	if err := (Exec{}).Push(ctx, bare, "tok", Commit{Base: "main", Branch: "main", Message: "Fixtures", Files: FixtureMain()}); err != nil {
		t.Fatal(err)
	}
	if n := git("rev-list", "--count", "main"); n != "2" {
		t.Errorf("main has %s commits, want 2", n)
	}
	withFixtures := strings.Split(git("ls-tree", "-r", "--name-only", "main"), "\n")
	for _, p := range append(first, "docs/changes/1-fixture-change/design.md", "docs/adr/1-fixture-decision.md") {
		if !slices.Contains(withFixtures, p) {
			t.Errorf("main lacks %s: %q", p, withFixtures)
		}
	}

	// A new branch from main, as the fixture PR's: main doesn't move.
	mainHead := git("rev-parse", "main")
	if err := (Exec{}).Push(ctx, bare, "tok", Commit{Base: "main", Branch: FixtureBranch, Message: "PR", Files: FixturePR()}); err != nil {
		t.Fatal(err)
	}
	if got := git("rev-parse", FixtureBranch+"^"); got != mainHead {
		t.Errorf("%s's parent is %s, want main's head %s", FixtureBranch, got, mainHead)
	}
	if got := git("rev-parse", "main"); got != mainHead {
		t.Errorf("main moved to %s", got)
	}
	if got := git("diff", "--name-only", "main", FixtureBranch); got != "fixture-pr.md" {
		t.Errorf("the branch changes %q, want fixture-pr.md", got)
	}
}

// The token reaches git only through its environment, never its arguments,
// where another process could read it.
func TestPushAuthEnv(t *testing.T) {
	env := pushAuthEnv("s3cret")
	joined := strings.Join(env, "\n")
	if !strings.Contains(joined, "GIT_CONFIG_KEY_0=http.extraHeader") || !strings.Contains(joined, "GIT_CONFIG_VALUE_0=Authorization: basic ") {
		t.Errorf("env %q", env)
	}
	if strings.Contains(joined, "s3cret") {
		t.Error("the token is in the clear; want it encoded in the header")
	}
}
