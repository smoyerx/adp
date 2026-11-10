//go:build live

package live

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"adp"
	"adp/internal/cli"
	"adp/internal/gitsnap"
)

// TestLive runs every adp command against the repository this clone
// belongs to, in a fresh full clone that lacks the default branch's head
// commit, so adp list must fetch it.
//
// E6: with a token that can only read, in ADP_READONLY_TOKEN, every command
// answers. E7: no command changes the clone's refs, FETCH_HEAD, index,
// config or working tree; it may only add objects.
func TestLive(t *testing.T) {
	ctx := context.Background()
	if token := os.Getenv("ADP_READONLY_TOKEN"); token != "" {
		t.Setenv("GH_TOKEN", token)
		os.Unsetenv("GITHUB_TOKEN") // so nothing can fall back to a token that writes
		t.Log("E6 and E7: every command runs with ADP_READONLY_TOKEN")
	} else {
		t.Log("E7 only: ADP_READONLY_TOKEN isn't set, so commands use your gh login, which can write and so can't show E6")
	}
	for _, k := range []string{"GH_REPO", "GITHUB_EVENT_NAME", "GITHUB_EVENT_PATH"} {
		os.Unsetenv(k)
	}

	here, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	// The repository as adp resolves it here, with its default branch's head.
	repo, err := cli.NewSource(here).Repo(ctx)
	if err != nil {
		t.Fatalf("can't resolve this clone's repository: %v", err)
	}
	remote, err := gitsnap.FindRemote(ctx, here, repo)
	if err != nil {
		t.Fatal(err)
	}
	url := git(t, here, "remote", "get-url", remote)
	parent := run(t, here, "gh", "api", fmt.Sprintf("repos/%s/%s/commits/%s", repo.Owner, repo.Name, repo.HeadOID), "--jq", ".parents[0].sha")
	if parent == "" {
		t.Fatalf("%s's head %s has no parent; this test needs one", repo.DefaultBranch, repo.HeadOID)
	}

	// A fresh full clone at the head's parent: not shallow, and without the
	// head commit.
	clone := filepath.Join(t.TempDir(), "clone")
	git(t, "", "init", "-q", clone)
	git(t, clone, "remote", "add", "origin", url)
	git(t, clone, "fetch", "-q", "--no-tags", "origin", parent)
	git(t, clone, "checkout", "-q", "-b", repo.DefaultBranch, parent)
	if hasCommit(clone, repo.HeadOID) {
		t.Fatalf("the fresh clone already has %s", repo.HeadOID)
	}

	bin := filepath.Join(t.TempDir(), "adp")
	run(t, here, "go", "build", "-o", bin, "adp/cmd/adp")

	// The commands whose arguments need no answers from GitHub, then the
	// overview, which must fetch the head commit.
	for _, args := range [][]string{{"--version"}, {"--help"}, {"list", "--help"}, {"check", "--help"}} {
		adpRun(t, bin, clone, args...)
	}
	overview := adpRun(t, bin, clone, "list")
	if !hasCommit(clone, repo.HeadOID) {
		t.Errorf("adp list didn't fetch the head commit %s", repo.HeadOID)
	}
	adpRun(t, bin, clone, "list", "--changes")

	// adp list <N> for one ticket of each kind the overview has.
	var tickets []string
	var changes []struct {
		Number int
		Slices []struct{ Ticket *int }
	}
	var quickfixes []struct{ Number int }
	decode(t, overview["changes"], &changes)
	decode(t, overview["quickfixes"], &quickfixes)
	if len(changes) > 0 {
		tickets = append(tickets, fmt.Sprint(changes[0].Number))
		for _, s := range changes[0].Slices {
			if s.Ticket != nil {
				tickets = append(tickets, fmt.Sprint(*s.Ticket))
				break
			}
		}
	}
	if len(quickfixes) > 0 {
		tickets = append(tickets, fmt.Sprint(quickfixes[0].Number))
	}
	if len(tickets) == 0 {
		t.Log("no open ADP tickets, so adp list <N> isn't run")
	}
	for _, n := range tickets {
		adpRun(t, bin, clone, "list", n)
	}

	// adp list --adrs, and with the first ADR's scope.
	var adrs []struct{ Scope *string }
	decode(t, adpRun(t, bin, clone, "list", "--adrs")["adrs"], &adrs)
	if len(adrs) > 0 {
		scope := "."
		if adrs[0].Scope != nil {
			scope = *adrs[0].Scope
		}
		adpRun(t, bin, clone, "list", "--adrs", scope)
	}

	// adp check on the most recent PR.
	pr := run(t, here, "gh", "pr", "list", "--repo", repo.Owner+"/"+repo.Name, "--state", "all", "--limit", "1", "--json", "number", "--jq", ".[0].number")
	if pr == "" {
		t.Fatal("the repository has no PRs, so adp check can't be run")
	}
	adpRun(t, bin, clone, "check", pr)
}

// adpRun runs adp with args in dir, as text and with --json, and checks
// that it answered and left dir's git state as it was (E7). It returns the
// JSON result, or nil for --version and --help.
func adpRun(t *testing.T, bin, dir string, args ...string) map[string]any {
	t.Helper()
	name := strings.Join(args, " ")
	help := slices.Contains(args, "--help") || slices.Contains(args, "--version")
	// adp check exits 1 when the check fails; that is still an answer.
	answered := func(code int) bool { return code == 0 || (args[0] == "check" && code == 1) }

	before := state(t, dir)
	stdout, stderr, code := adpExec(t, bin, dir, args...)
	if !answered(code) || stdout == "" {
		t.Errorf("adp %s: exit %d, stdout %q, stderr %q", name, code, stdout, stderr)
	}
	if help {
		checkState(t, dir, name, before)
		return nil
	}

	stdout, stderr, code = adpExec(t, bin, dir, append(slices.Clone(args), "--json")...)
	var doc struct {
		Version string
		Command string
		Result  map[string]any
		Error   *struct{ Message string }
	}
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Errorf("adp %s --json: not one JSON document: %v\n%s\n%s", name, err, stdout, stderr)
	} else if !answered(code) || doc.Error != nil || doc.Result == nil || doc.Version != adp.Version() || doc.Command != args[0] {
		t.Errorf("adp %s --json: exit %d, want an answer from version %s: %s", name, code, adp.Version(), stdout)
	} else {
		t.Logf("adp %s: answered, exit %d", name, code)
	}
	checkState(t, dir, name, before)
	return doc.Result
}

func adpExec(t *testing.T, bin, dir string, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	var out, errOut strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return out.String(), errOut.String(), exit.ExitCode()
	} else if err != nil {
		t.Fatalf("adp %v: %v", args, err)
	}
	return out.String(), errOut.String(), 0
}

func checkState(t *testing.T, dir, name, before string) {
	t.Helper()
	if after := state(t, dir); after != before {
		t.Errorf("adp %s changed the clone (E7):\nbefore:\n%s\nafter:\n%s", name, before, after)
	}
}

// state is everything adp must leave unchanged in a clone (spec §2.9, E7),
// as the git seam's tests record it.
func state(t *testing.T, dir string) string {
	t.Helper()
	gitDir := git(t, dir, "rev-parse", "--absolute-git-dir")
	var b strings.Builder
	fmt.Fprintf(&b, "refs:\n%s\n", git(t, dir, "for-each-ref", "--format=%(refname) %(objectname) %(symref)"))
	fmt.Fprintf(&b, "HEAD: %s\n", git(t, dir, "symbolic-ref", "-q", "HEAD"))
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

func hasCommit(dir, oid string) bool {
	return exec.Command("git", "-C", dir, "cat-file", "-e", oid+"^{commit}").Run() == nil
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	if dir != "" {
		args = append([]string{"-C", dir}, args...)
	}
	return run(t, "", "git", args...)
}

// run runs a program in dir, with this process's environment, and returns
// its trimmed stdout, failing the test if it fails.
func run(t *testing.T, dir, name string, args ...string) string {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1")
	var errOut strings.Builder
	cmd.Stderr = &errOut
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%s %s: %v\n%s", name, strings.Join(args, " "), err, errOut.String())
	}
	return strings.TrimSpace(string(out))
}

func decode(t *testing.T, v any, into any) {
	t.Helper()
	data, err := json.Marshal(v)
	if err == nil {
		err = json.Unmarshal(data, into)
	}
	if err != nil {
		t.Fatalf("decoding %v: %v", v, err)
	}
}
