package cli

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"testing"

	"github.com/smoyerx/adp/internal/model"
)

// noLogin leaves go-gh with no login, no token and a gh that fails, inside
// a clone whose remote is on github.com.
func noLogin(t *testing.T) {
	t.Helper()
	ghFails, err := exec.LookPath("false")
	if err != nil {
		t.Skip("no false binary")
	}
	t.Setenv("GH_CONFIG_DIR", t.TempDir())
	t.Setenv("GH_PATH", ghFails)
	for _, v := range []string{"GH_TOKEN", "GITHUB_TOKEN", "GH_ENTERPRISE_TOKEN", "GITHUB_ENTERPRISE_TOKEN", "GH_HOST", "GH_REPO"} {
		t.Setenv(v, "")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	dir := t.TempDir()
	for _, args := range [][]string{{"init", "-q"}, {"remote", "add", "origin", "https://github.com/acme/shop.git"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	t.Chdir(dir)
}

// E1 against go-gh itself, not the fake: no login and no token.
func TestE1NoLogin(t *testing.T) {
	t.Run("remotes", func(t *testing.T) {
		noLogin(t)
		_, err := NewSource(".").Repo(context.Background())
		var nl *model.NoLoginError
		if !errors.As(err, &nl) {
			t.Errorf("err = %v, want a NoLoginError", err)
		}
	})
	t.Run("GH_REPO", func(t *testing.T) {
		noLogin(t)
		t.Setenv("GH_REPO", "acme/shop")
		_, err := NewSource(".").Repo(context.Background())
		var nl *model.NoLoginError
		if !errors.As(err, &nl) || nl.Host != "github.com" {
			t.Errorf("err = %v, want a NoLoginError for github.com", err)
		}
	})
	t.Run("through Run", func(t *testing.T) {
		noLogin(t)
		res := Run(context.Background(), []string{"list", "10"}, nil, nil, NewSource("."), nil)
		if res.Code != 1 || res.Stdout != "" || res.Stderr != "adp: not logged in to GitHub: run `gh auth login`\n" {
			t.Errorf("got exit %d, stdout %q, stderr %q", res.Code, res.Stdout, res.Stderr)
		}
	})
}
