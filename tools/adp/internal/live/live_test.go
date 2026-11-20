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
	"strconv"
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
// E6 and W1: with a token that can only read, in ADP_READONLY_TOKEN, every
// command answers, the write commands without --apply included. W2: with
// that token, an apply run is refused by GitHub and writes nothing. E7 and
// W5: no command changes the clone's refs, FETCH_HEAD, index, config or
// working tree, adp pr and the refused apply run included; it may only add
// objects. (#1's spec §3.9; #32's spec §3.7.)
func TestLive(t *testing.T) {
	ctx := context.Background()
	if token := os.Getenv("ADP_READONLY_TOKEN"); token != "" {
		t.Setenv("GH_TOKEN", token)
		os.Unsetenv("GITHUB_TOKEN") // so nothing can fall back to a token that writes
		t.Log("E6, E7, W1, W2 and W5: every command runs with ADP_READONLY_TOKEN")
	} else {
		t.Log("E7 and W5 only: ADP_READONLY_TOKEN isn't set, so commands use your gh login, which can write and so can't show E6, W1 or W2")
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
	for _, args := range [][]string{{"--version"}, {"--help"}, {"list", "--help"}, {"check", "--help"},
		{"quickfix", "--help"}, {"implement", "--help"}, {"closeout", "--help"}, {"abandon", "--help"}, {"pr", "--help"}, {"adr", "--help"}, {"spec", "--help"}, {"design", "--help"}, {"tickets", "--help"}} {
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

	// W1 and #54's W7: every skill command without --apply, on each ticket
	// above, and adp quickfix, adp capture, adp adr and adp spec with no
	// issue; adp spec also with a title and the root scope, which reads the
	// tree, as adp capture does.
	adpRun(t, bin, clone, "quickfix")
	adpRun(t, bin, clone, "capture")
	adpRun(t, bin, clone, "adr")
	adpRun(t, bin, clone, "spec")
	adpRun(t, bin, clone, "spec", "--title", "Live test", "--scope", ".")
	for _, n := range tickets {
		for _, cmd := range []string{"quickfix", "implement", "closeout", "abandon", "adr", "spec", "design", "tickets"} {
			adpRun(t, bin, clone, cmd, n)
		}
	}

	// W2: an apply run naming its write plan's writes, which GitHub refuses
	// to the read-only token, with nothing written.
	refusedWrite(t, bin, here, clone, repo.Owner+"/"+repo.Name)

	// W5 for adp pr: from a branch GitHub doesn't have, it reads the branch
	// and its head here and on GitHub, then refuses.
	git(t, clone, "switch", "-q", "-c", "adp-live-never-pushed")
	git(t, clone, "-c", "user.name=adp live", "-c", "user.email=adp-live@example.com", "commit", "-q", "--allow-empty", "-m", "Never pushed")
	doc := adpRunWant(t, bin, clone, "Opened by no one.\n", "pr-refused", "pr", "--ticket", "none", "--title", "Live test", "--body-file", "-")
	if doc != nil && doc.Error != nil && !slices.ContainsFunc(doc.Error.Reasons, func(r struct{ Code string }) bool { return r.Code == "not-pushed" }) {
		t.Errorf("adp pr from an unpushed branch: reasons %+v, want not-pushed", doc.Error.Reasons)
	}
}

// refusedWrite is W2. It finds an open issue whose adp implement write
// plan has writes, the newest first, and, with the read-only token only,
// names exactly those writes in an apply run. GitHub must refuse it: the
// error is write-failed, saying so, with exit 1, and the issue's labels and
// assignees are as they were.
func refusedWrite(t *testing.T, bin, here, clone, repo string) {
	t.Helper()
	var target int
	var flags []string
	for _, n := range strings.Fields(run(t, here, "gh", "issue", "list", "--repo", repo, "--state", "open", "--limit", "100", "--json", "number", "--jq", ".[].number")) {
		stdout, _, _ := adpExec(t, bin, clone, "", "implement", n, "--json")
		var doc struct {
			Result struct{ Writes []struct{ Op string } }
		}
		if json.Unmarshal([]byte(stdout), &doc) != nil || len(doc.Result.Writes) == 0 {
			continue
		}
		target, _ = strconv.Atoi(n)
		for _, w := range doc.Result.Writes {
			flags = append(flags, "--"+w.Op) // assign, and label for an issue outside ADP
		}
		break
	}
	if target == 0 {
		t.Log("W2 isn't run: no open issue has an adp implement write plan with writes")
		return
	}
	if os.Getenv("ADP_READONLY_TOKEN") == "" {
		t.Logf("W2 isn't run: without ADP_READONLY_TOKEN, adp implement %d --apply would really write with your gh login", target)
		return
	}
	view := func() string {
		return run(t, here, "gh", "issue", "view", fmt.Sprint(target), "--repo", repo, "--json", "labels,assignees", "--jq", "[[.labels[].name], [.assignees[].login]]")
	}
	before := view()
	args := append([]string{"implement", fmt.Sprint(target), "--apply"}, flags...)
	doc := adpRunWant(t, bin, clone, "", "write-failed", args...)
	if doc != nil && doc.Error != nil && !strings.Contains(doc.Error.Message, "GitHub refused the write") {
		t.Errorf("adp %s: the error %q doesn't say GitHub refused the write", strings.Join(args, " "), doc.Error.Message)
	}
	if after := view(); after != before {
		t.Errorf("adp %s wrote to #%d: labels and assignees were %s, now %s", strings.Join(args, " "), target, before, after)
	}
}

// adpRun runs adp with args in dir, as text and with --json, and checks
// that it answered and left dir's git state as it was (E7, W5). It returns
// the JSON result, or nil for --version and --help.
func adpRun(t *testing.T, bin, dir string, args ...string) map[string]any {
	t.Helper()
	doc := adpRunWant(t, bin, dir, "", "", args...)
	if doc == nil {
		return nil
	}
	return doc.Result
}

// adpDoc is one adp --json document.
type adpDoc struct {
	Version string
	Command string
	Result  map[string]any
	Error   *struct {
		Message string
		Code    string
		Reasons []struct{ Code string }
	}
}

// adpRunWant is adpRun with stdin, for --body-file -, and, when errCode
// isn't empty, a run that must fail with that error code and exit 1, such
// as a write GitHub refuses (W2). Either way dir's git state must be left
// as it was (E7, W5). It returns the JSON document, or nil for --version
// and --help.
func adpRunWant(t *testing.T, bin, dir, stdin, errCode string, args ...string) *adpDoc {
	t.Helper()
	name := strings.Join(args, " ")
	help := slices.Contains(args, "--help") || slices.Contains(args, "--version")
	// adp check exits 1 when the check fails; that is still an answer.
	answered := func(code int) bool { return code == 0 || (args[0] == "check" && code == 1) }
	if errCode != "" {
		answered = func(code int) bool { return code == 1 }
	}

	before := state(t, dir)
	stdout, stderr, code := adpExec(t, bin, dir, stdin, args...)
	if !answered(code) || (stdout == "" && (errCode == "" || stderr == "")) {
		t.Errorf("adp %s: exit %d, stdout %q, stderr %q", name, code, stdout, stderr)
	}
	if help {
		checkState(t, dir, name, before)
		return nil
	}

	stdout, stderr, code = adpExec(t, bin, dir, stdin, append(slices.Clone(args), "--json")...)
	var doc adpDoc
	switch err := json.Unmarshal([]byte(stdout), &doc); {
	case err != nil:
		t.Errorf("adp %s --json: not one JSON document: %v\n%s\n%s", name, err, stdout, stderr)
	case doc.Version != adp.Version() || doc.Command != args[0] || !answered(code):
		t.Errorf("adp %s --json: exit %d, want version %s and command %s: %s", name, code, adp.Version(), args[0], stdout)
	case errCode == "" && (doc.Error != nil || doc.Result == nil):
		t.Errorf("adp %s --json: exit %d, want an answer: %s", name, code, stdout)
	case errCode != "" && (doc.Error == nil || doc.Error.Code != errCode || doc.Result != nil):
		t.Errorf("adp %s --json: exit %d, want the error %s: %s", name, code, errCode, stdout)
	default:
		t.Logf("adp %s: exit %d, as expected", name, code)
	}
	checkState(t, dir, name, before)
	return &doc
}

func adpExec(t *testing.T, bin, dir, stdin string, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(stdin)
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
