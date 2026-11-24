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
	if err := (Exec{}).Push(ctx, bare, "tok", FirstCommit()); err != nil {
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
	files := strings.Split(git("ls-tree", "-r", "--name-only", "main"), "\n")
	want := []string{".github/ISSUE_TEMPLATE/bug.yml", ".github/ISSUE_TEMPLATE/config.yml", ".github/ISSUE_TEMPLATE/feature.md", ".github/workflows/adp-check.yml", "README.md"}
	if !slices.Equal(files, want) {
		t.Errorf("files %q, want %q", files, want)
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
