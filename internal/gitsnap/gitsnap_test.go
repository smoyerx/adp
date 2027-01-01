package gitsnap

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/smoyerx/adp/internal/model"
)

const remoteURL = "https://github.com/acme/shop.git"

var repo = model.Repo{Host: "github.com", Owner: "acme", Name: "shop", DefaultBranch: "main"}

func isolateGit(t *testing.T) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_AUTHOR_NAME", "t")
	t.Setenv("GIT_AUTHOR_EMAIL", "t@example.com")
	t.Setenv("GIT_COMMITTER_NAME", "t")
	t.Setenv("GIT_COMMITTER_EMAIL", "t@example.com")
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
	}
	return strings.TrimSpace(string(out))
}

func commitFile(t *testing.T, dir, path string) {
	t.Helper()
	full := filepath.Join(dir, path)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(path+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", path)
	git(t, dir, "commit", "-q", "-m", "add "+path)
}

// world is a bare remote, a work tree that pushes to it, and a clone of it
// whose origin URL names github.com/acme/shop.
type world struct {
	bare, work, clone string
}

func newWorld(t *testing.T) *world {
	t.Helper()
	isolateGit(t)
	root := t.TempDir()
	w := &world{bare: filepath.Join(root, "remote.git"), work: filepath.Join(root, "work"), clone: filepath.Join(root, "clone")}
	git(t, root, "init", "-q", "--bare", "-b", "main", w.bare)
	git(t, root, "clone", "-q", w.bare, w.work)
	commitFile(t, w.work, "README.md")
	commitFile(t, w.work, "devdocs/changes/10-pay/spec.md")
	git(t, w.work, "push", "-q", "origin", "main")
	git(t, root, "clone", "-q", w.bare, w.clone)
	git(t, w.clone, "remote", "set-url", "origin", remoteURL)
	git(t, w.clone, "config", "url."+w.bare+".insteadOf", remoteURL)
	return w
}

// push adds a commit on the remote's main after the clone, and returns the
// new head.
func (w *world) push(t *testing.T, path string) string {
	commitFile(t, w.work, path)
	git(t, w.work, "push", "-q", "origin", "main")
	return git(t, w.work, "rev-parse", "HEAD")
}

// state is everything adp must leave unchanged in a clone (spec §2.9, E7).
func state(t *testing.T, dir string) string {
	t.Helper()
	gitDir := git(t, dir, "rev-parse", "--absolute-git-dir")
	var b strings.Builder
	fmt.Fprintf(&b, "refs:\n%s\n", git(t, dir, "for-each-ref", "--format=%(refname) %(objectname) %(symref)"))
	// symbolic-ref exits 1 on a detached head, which is a state too.
	symref, _ := exec.Command("git", "-C", dir, "symbolic-ref", "-q", "HEAD").Output()
	fmt.Fprintf(&b, "HEAD: %s\n", strings.TrimSpace(string(symref)))
	fmt.Fprintf(&b, "HEAD oid: %s\n", git(t, dir, "rev-parse", "HEAD"))
	for _, f := range []string{"FETCH_HEAD", "index", "shallow"} {
		data, err := os.ReadFile(filepath.Join(gitDir, f))
		if errors.Is(err, os.ErrNotExist) {
			fmt.Fprintf(&b, "%s: absent\n", f)
			continue
		} else if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&b, "%s: %x\n", f, sha256.Sum256(data))
	}
	fmt.Fprintf(&b, "config:\n%s\n", git(t, dir, "config", "--list", "--local"))
	fmt.Fprintf(&b, "status:\n%s\n", git(t, dir, "status", "--porcelain", "--untracked-files=all"))
	return b.String()
}

func TestSnapshot(t *testing.T) {
	ctx := context.Background()

	// C14: the checked-out branch has a folder main lacks, local main is
	// stale, and main's head on the remote has a folder the clone has
	// never seen. Only the remote head counts. E7: only new objects.
	t.Run("C14", func(t *testing.T) {
		w := newWorld(t)
		git(t, w.clone, "checkout", "-q", "-b", "feature")
		commitFile(t, w.clone, "devdocs/changes/30-feature/design.md")
		head := w.push(t, "devdocs/changes/20-new/spec.md")

		before := state(t, w.clone)
		if err := RequireClone(ctx, w.clone); err != nil {
			t.Fatal(err)
		}
		r := repo
		r.HeadOID = head
		paths, err := Paths(ctx, w.clone, r)
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"README.md", "devdocs/changes/10-pay/spec.md", "devdocs/changes/20-new/spec.md"}
		if !slices.Equal(paths, want) {
			t.Errorf("paths = %q, want %q", paths, want)
		}
		if after := state(t, w.clone); after != before {
			t.Errorf("E7: the clone changed\nbefore:\n%s\nafter:\n%s", before, after)
		}
		git(t, w.clone, "cat-file", "-e", head+"^{commit}")

		// Contents reads files at the head commit only: the feature
		// branch's design.md isn't there.
		files, err := Contents(ctx, w.clone, r, []string{"devdocs/changes/20-new/spec.md", "devdocs/changes/30-feature/design.md", "README.md"})
		if err != nil {
			t.Fatal(err)
		}
		wantFiles := map[string]string{"devdocs/changes/20-new/spec.md": "devdocs/changes/20-new/spec.md\n", "README.md": "README.md\n"}
		if len(files) != len(wantFiles) {
			t.Errorf("files = %q, want %q", files, wantFiles)
		}
		for p, want := range wantFiles {
			if string(files[p]) != want {
				t.Errorf("files[%q] = %q, want %q", p, files[p], want)
			}
		}
		if after := state(t, w.clone); after != before {
			t.Errorf("E7: reading contents changed the clone")
		}

		// A second run needs no fetch, and still changes nothing.
		if _, err := Paths(ctx, w.clone, r); err != nil {
			t.Fatal(err)
		}
		if after := state(t, w.clone); after != before {
			t.Errorf("E7: the second run changed the clone")
		}
	})

	t.Run("from a subdirectory", func(t *testing.T) {
		w := newWorld(t)
		r := repo
		r.HeadOID = git(t, w.clone, "rev-parse", "HEAD")
		paths, err := Paths(ctx, filepath.Join(w.clone, "devdocs"), r)
		if err != nil || len(paths) != 2 {
			t.Errorf("paths = %q, %v", paths, err)
		}
	})

	t.Run("E2 not a clone", func(t *testing.T) {
		isolateGit(t)
		err := RequireClone(ctx, t.TempDir())
		if !errors.Is(err, ErrNotClone) {
			t.Errorf("err = %v, want ErrNotClone", err)
		}
	})

	t.Run("shallow clone", func(t *testing.T) {
		w := newWorld(t)
		shallow := filepath.Join(t.TempDir(), "shallow")
		git(t, w.work, "clone", "-q", "--depth", "1", "file://"+w.bare, shallow)
		err := RequireClone(ctx, shallow)
		if err == nil || !strings.Contains(err.Error(), "full clone") {
			t.Errorf("err = %v, want a full-clone error", err)
		}
	})

	t.Run("no matching remote", func(t *testing.T) {
		w := newWorld(t)
		r := repo
		r.Owner = "someone-else"
		r.HeadOID = git(t, w.clone, "rev-parse", "HEAD")
		_, err := Paths(ctx, w.clone, r)
		if err == nil || !strings.Contains(err.Error(), "someone-else/shop") {
			t.Errorf("err = %v, want no remote for someone-else/shop", err)
		}
	})

	t.Run("E5 fetch fails", func(t *testing.T) {
		w := newWorld(t)
		head := w.push(t, "devdocs/changes/20-new/spec.md")
		if err := os.RemoveAll(w.bare); err != nil {
			t.Fatal(err)
		}
		before := state(t, w.clone)
		r := repo
		r.HeadOID = head
		_, err := Paths(ctx, w.clone, r)
		if err == nil || !strings.Contains(err.Error(), "fetch") {
			t.Errorf("err = %v, want a fetch error", err)
		}
		if after := state(t, w.clone); after != before {
			t.Errorf("E7: a failed fetch changed the clone")
		}
	})
}

// The branch reads adp pr makes (#32's design, Git seam): the current
// branch and its head commit, read-only, on a branch and on a detached head.
func TestCurrentBranch(t *testing.T) {
	ctx := context.Background()
	check := func(t *testing.T, dir, wantBranch, wantOID string) {
		t.Helper()
		before := state(t, dir)
		branch, oid, err := CurrentBranch(ctx, dir)
		if err != nil || branch != wantBranch || oid != wantOID {
			t.Errorf("CurrentBranch = %q, %q, %v; want %q, %q", branch, oid, err, wantBranch, wantOID)
		}
		if after := state(t, dir); after != before {
			t.Errorf("W5: reading the branch changed the clone\nbefore:\n%s\nafter:\n%s", before, after)
		}
	}

	t.Run("default branch", func(t *testing.T) {
		w := newWorld(t)
		check(t, w.clone, "main", git(t, w.clone, "rev-parse", "HEAD"))
	})

	t.Run("work branch ahead of its remote", func(t *testing.T) {
		w := newWorld(t)
		git(t, w.clone, "checkout", "-q", "-b", "work/s3")
		commitFile(t, w.clone, "work.txt")
		check(t, w.clone, "work/s3", git(t, w.clone, "rev-parse", "HEAD"))
	})

	t.Run("from a subdirectory", func(t *testing.T) {
		w := newWorld(t)
		check(t, filepath.Join(w.clone, "devdocs"), "main", git(t, w.clone, "rev-parse", "HEAD"))
	})

	t.Run("detached head", func(t *testing.T) {
		w := newWorld(t)
		git(t, w.clone, "checkout", "-q", "--detach")
		check(t, w.clone, "", git(t, w.clone, "rev-parse", "HEAD"))
	})

	t.Run("no commit yet", func(t *testing.T) {
		isolateGit(t)
		dir := t.TempDir()
		git(t, dir, "init", "-q", "-b", "main")
		before := state0(t, dir)
		if _, _, err := CurrentBranch(ctx, dir); err == nil {
			t.Errorf("CurrentBranch on an unborn branch: no error")
		}
		if after := state0(t, dir); after != before {
			t.Errorf("W5: the failed read changed the repository")
		}
	})

	t.Run("not a clone", func(t *testing.T) {
		isolateGit(t)
		if _, _, err := CurrentBranch(ctx, t.TempDir()); !errors.Is(err, ErrNotClone) {
			t.Errorf("err = %v, want ErrNotClone", err)
		}
	})
}

// state0 is state for a repository with no commit, which has no HEAD to
// resolve: its refs, config and status.
func state0(t *testing.T, dir string) string {
	t.Helper()
	refs, _ := exec.Command("git", "-C", dir, "for-each-ref").Output()
	return string(refs) + git(t, dir, "config", "--list", "--local") + git(t, dir, "status", "--porcelain", "--untracked-files=all")
}

func TestParseRemoteURL(t *testing.T) {
	tests := map[string][3]string{
		"https://github.com/acme/shop.git":       {"github.com", "acme", "shop"},
		"https://github.com/acme/shop":           {"github.com", "acme", "shop"},
		"https://user@GitHub.com/Acme/Shop.git/": {"github.com", "acme", "shop"},
		"git@github.com:acme/shop.git":           {"github.com", "acme", "shop"},
		"ssh://git@ghe.example.com:22/acme/shop": {"ghe.example.com", "acme", "shop"},
		"github.com:acme/shop":                   {"github.com", "acme", "shop"},
	}
	for in, want := range tests {
		host, owner, name, ok := parseRemoteURL(in)
		if !ok || [3]string{host, owner, name} != want {
			t.Errorf("parseRemoteURL(%q) = %q %q %q %v", in, host, owner, name, ok)
		}
	}
	for _, in := range []string{"/srv/git/shop.git", "../shop", "https://github.com/acme", "https://github.com/a/b/c"} {
		if _, _, _, ok := parseRemoteURL(in); ok {
			t.Errorf("parseRemoteURL(%q) matched", in)
		}
	}
}
