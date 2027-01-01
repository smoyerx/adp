package remote

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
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
	for _, p := range append(first, "devdocs/changes/1-fixture-change/design.md", "devdocs/adr/1-fixture-decision.md") {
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

// A symbolic link in a commit's files, such as an installed skill's link
// in .claude/skills/, is pushed as a link: mode 120000, its blob the target.
func TestExecPushLink(t *testing.T) {
	bare := filepath.Join(t.TempDir(), "r.git")
	if out, err := exec.Command("git", "init", "--bare", "-q", bare).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	files := fstest.MapFS{
		".agents/skills/adp-x/SKILL.md": {Data: []byte("skill"), Mode: 0o644},
		".claude/skills/adp-x":          {Data: []byte("../../.agents/skills/adp-x"), Mode: fs.ModeSymlink},
	}
	if err := (Exec{}).Push(ctx, bare, "tok", Commit{Branch: "main", Message: "First", Files: files}); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("git", "-C", bare, "ls-tree", "main", ".claude/skills/adp-x").CombinedOutput()
	if err != nil || !strings.HasPrefix(string(out), "120000 blob ") {
		t.Fatalf("ls-tree: %q, %v; want a link, mode 120000", out, err)
	}
	target, err := exec.Command("git", "-C", bare, "show", "main:.claude/skills/adp-x").CombinedOutput()
	if err != nil || string(target) != "../../.agents/skills/adp-x" {
		t.Errorf("the link's target is %q, %v", target, err)
	}
}

// Install runs the build's adp install --claude into the directory.
func TestExecInstall(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(t.TempDir(), "adp")
	args := filepath.Join(t.TempDir(), "args")
	script := "#!/bin/sh\necho \"$@\" >> " + args + "\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := (Exec{}).Install(ctx, bin, dir); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(args)
	if want := "--version\ninstall --claude " + dir + "\n"; string(got) != want {
		t.Errorf("adp ran with %q, want %q", got, want)
	}
}

// A suite's parallel tests run eight at a time, whatever the runner's CPU
// count: TestLive's read-only commands (#204's design, A PR's live run
// within its budget).
func TestSuiteArgsRunEightAtATime(t *testing.T) {
	args := suiteArgs("live", "./internal/live")
	i := slices.Index(args, "-parallel")
	if i < 0 || i+1 >= len(args) || args[i+1] != "8" {
		t.Errorf("go %v: want -parallel 8", args)
	}
	if args[len(args)-1] != "./internal/live" || !slices.Contains(args, "live") {
		t.Errorf("go %v: want the live suite's package and tag", args)
	}
}
