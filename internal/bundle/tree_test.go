package bundle

import (
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/smoyerx/adp/internal/model"
)

// BlobHash is git's blob hash, as git hash-object gives it.
func TestBlobHash(t *testing.T) {
	for data, want := range map[string]string{
		"":              "e69de29bb2d1d6434b8b29ae775ad8c2e48c5391",
		"hello world\n": "3b18e512dba79e4c8300dd08aeb37f8e728b8dad",
	} {
		if got := BlobHash([]byte(data)); got != want {
			t.Errorf("BlobHash(%q) = %s, want %s", data, got, want)
		}
	}
}

// Tree is what git records when a repository commits what Install writes:
// each file and link's path, mode and blob hash.
func TestTreeIsWhatInstallCommits(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	b := mustBuild(t, "0.1.0", "adp-a", "adp-b")
	for _, links := range []bool{false, true} {
		dir := t.TempDir()
		mustInstall(t, dir, b, links)
		git := func(args ...string) string {
			t.Helper()
			cmd := exec.Command("git", args...)
			cmd.Dir = dir
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("git %v: %v\n%s", args, err, out)
			}
			return string(out)
		}
		git("init", "-q")
		git("add", "-A")
		var want []string
		for _, line := range strings.Split(strings.TrimSpace(git("ls-files", "-s")), "\n") {
			// "<mode> <oid> <stage>\t<path>"
			meta, path, _ := strings.Cut(line, "\t")
			f := strings.Fields(meta)
			want = append(want, path+" "+f[0]+" "+f[1])
		}
		var got []string
		for _, e := range Tree(b, links) {
			got = append(got, e.Path+" "+e.Mode+" "+e.OID)
		}
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("links %v: Tree =\n  %s\nwant, from git:\n  %s", links, strings.Join(got, "\n  "), strings.Join(want, "\n  "))
		}
	}
}

// Tree's entries are in path order.
func TestTreeOrder(t *testing.T) {
	got := Tree(mustBuild(t, "0.1.0", "adp-b", "adp-a"), true)
	if !slices.IsSortedFunc(got, func(a, b model.TreeEntry) int { return strings.Compare(a.Path, b.Path) }) {
		t.Errorf("Tree isn't in path order: %v", got)
	}
}
