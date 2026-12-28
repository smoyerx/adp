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

	"github.com/smoyerx/adp/internal/remote"
)

// TestLive runs every adp command against a remote run's throwaway
// repository, ADP_TEST_REPO, in a fresh full clone that lacks the default
// branch's head commit, so adp list must fetch it. The run's setup made its
// fixtures (#51's design, The live tests): #1 a change ticket, #2 its slice
// ticket for S1, unassigned, #3 a quickfix ticket, and an open PR naming
// #3. A missing fixture fails the test: no check is skipped (#51's V1).
//
// E6 and W1: with a token that can only read, ADP_READONLY_TOKEN, every
// command answers, the write commands without --apply included. W2: with
// that token, an apply run is refused by GitHub and writes nothing. E7 and
// W5: no command changes the clone's refs, FETCH_HEAD, index, config or
// working tree, adp pr and the refused apply run included; it may only add
// objects. (#1's spec §3.9; #32's spec §3.7; #54's spec §3.6.)
func TestLive(t *testing.T) {
	repo := need(t, "ADP_TEST_REPO")
	bin := need(t, "ADP_BIN")
	binVersion = strings.TrimSpace(run(t, "", bin, "--version"))
	t.Setenv("GH_TOKEN", need(t, "ADP_READONLY_TOKEN"))
	for _, k := range []string{"GITHUB_TOKEN", "GH_ENTERPRISE_TOKEN", "GH_REPO", "GITHUB_EVENT_NAME", "GITHUB_EVENT_PATH"} {
		os.Unsetenv(k) // so nothing can fall back to a token that writes
	}
	// git reaches GitHub, for the clone and adp's fetch, with the read-only
	// token through gh, so a private throwaway repository works too. It's
	// in the environment, not the clone's config, which E7 checks.
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "credential.helper")
	t.Setenv("GIT_CONFIG_VALUE_0", "!gh auth git-credential")
	server := strings.TrimRight(os.Getenv("GITHUB_SERVER_URL"), "/")
	if server == "" {
		server = "https://github.com"
	}

	branch := run(t, "", "gh", "api", "repos/"+repo, "--jq", ".default_branch")
	head := strings.Fields(run(t, "", "gh", "api", "repos/"+repo+"/commits/"+branch, "--jq", ".sha, .parents[0].sha"))
	if len(head) != 2 {
		t.Fatalf("%s's head has no parent; the run's setup makes one: %q", branch, head)
	}
	headOID, parent := head[0], head[1]

	// A fresh full clone at the head's parent: not shallow, and without the
	// head commit.
	clone := filepath.Join(t.TempDir(), "clone")
	git(t, "", "init", "-q", clone)
	git(t, clone, "remote", "add", "origin", server+"/"+repo+".git")
	git(t, clone, "fetch", "-q", "--no-tags", "origin", parent)
	git(t, clone, "checkout", "-q", "-b", branch, parent)
	if hasCommit(clone, headOID) {
		t.Fatalf("the fresh clone already has %s", headOID)
	}

	// The overview, which must fetch the head commit.
	overview := adpRun(t, bin, clone, "list")
	if !hasCommit(clone, headOID) {
		t.Fatalf("adp list didn't fetch the head commit %s", headOID)
	}

	// The overview has the fixtures: change #1 with S1's ticket #2, and
	// quickfix #3.
	var changes []struct {
		Number int
		Slices []struct {
			ID     string
			Ticket *int
		}
	}
	var quickfixes []struct{ Number int }
	decode(t, overview["changes"], &changes)
	decode(t, overview["quickfixes"], &quickfixes)
	if len(changes) != 1 || changes[0].Number != 1 || len(changes[0].Slices) != 1 || changes[0].Slices[0].Ticket == nil || *changes[0].Slices[0].Ticket != 2 {
		t.Errorf("adp list: changes %+v, want the fixture change #1 with S1's ticket #2", changes)
	}
	if len(quickfixes) != 1 || quickfixes[0].Number != 3 {
		t.Errorf("adp list: quickfixes %+v, want the fixture quickfix #3", quickfixes)
	}
	if fs, _ := overview["findings"].([]any); len(fs) > 0 {
		t.Errorf("adp list: findings %v, want none: the fixtures are ADP's normal case", fs)
	}

	// The read-only commands, eight at a time (#204's design, A PR's live
	// run within its budget): those whose arguments need no answers from
	// GitHub; adp list --changes and on each ticket; and W1 and #54's W7,
	// every skill command without --apply, on each ticket, and adp
	// quickfix, adp capture, adp adr and adp spec with no issue, adp spec
	// also with a title and the root scope, which reads the tree, as adp
	// capture does. The clone has the head commit now, so none of them
	// fetches, and each one's E7 check sees only its own effect.
	cmds := [][]string{{"--version"}, {"--help"}, {"list", "--help"}, {"check", "--help"},
		{"quickfix", "--help"}, {"implement", "--help"}, {"closeout", "--help"}, {"abandon", "--help"}, {"pr", "--help"}, {"adr", "--help"}, {"spec", "--help"}, {"design", "--help"}, {"tickets", "--help"},
		{"list", "--changes"}, {"quickfix"}, {"capture"}, {"adr"}, {"spec"}, {"spec", "--title", "Live test", "--scope", "."}}
	for _, n := range []string{"1", "2", "3"} {
		cmds = append(cmds, []string{"list", n})
		for _, cmd := range []string{"quickfix", "implement", "closeout", "abandon", "adr", "spec", "design", "tickets"} {
			cmds = append(cmds, []string{cmd, n})
		}
	}
	t.Run("read-only", func(t *testing.T) {
		for _, args := range cmds {
			t.Run(strings.Join(args, " "), func(t *testing.T) {
				t.Parallel()
				adpRun(t, bin, clone, args...)
			})
		}
	})

	// adp list --adrs, and with the fixture ADR's scope.
	var adrs []struct{ Scope *string }
	decode(t, adpRun(t, bin, clone, "list", "--adrs")["adrs"], &adrs)
	if len(adrs) == 0 {
		t.Fatal("adp list --adrs: no ADRs, want the fixture ADR")
	}
	scope := "."
	if adrs[0].Scope != nil {
		scope = *adrs[0].Scope
	}
	adpRun(t, bin, clone, "list", "--adrs", scope)

	// adp check on the fixture PR.
	pr := run(t, "", "gh", "pr", "list", "--repo", repo, "--state", "open", "--limit", "1", "--json", "number", "--jq", ".[0].number")
	if pr == "" {
		t.Fatal("the repository has no open PR, want the fixture PR")
	}
	// The run's first commit installed the build's skills, so the
	// installed skills and script are what this adp expects (#3's design, The remote
	// tier installs the build).
	var failures []struct{ Code string }
	decode(t, adpRun(t, bin, clone, "check", pr)["failures"], &failures)
	for _, f := range failures {
		if strings.HasPrefix(f.Code, "skills-") || f.Code == "script-differs" {
			t.Errorf("adp check %s: failure %s, want none for what adp install wrote", pr, f.Code)
		}
	}

	// W2: an apply run naming its write plan's writes, which GitHub refuses
	// to the read-only token, with nothing written.
	refusedWrite(t, bin, clone, repo, 2)

	// W5 for adp pr: from a branch GitHub doesn't have, it reads the branch
	// and its head here and on GitHub, then refuses.
	git(t, clone, "switch", "-q", "-c", "adp-live-never-pushed")
	git(t, clone, "-c", "user.name=adp live", "-c", "user.email=adp-live@example.com", "commit", "-q", "--allow-empty", "-m", "Never pushed")
	doc := adpRunWant(t, bin, clone, "Opened by no one.\n", "pr-refused", "pr", "--ticket", "none", "--title", "Live test", "--body-file", "-")
	if doc != nil && doc.Error != nil && !slices.ContainsFunc(doc.Error.Reasons, func(r struct{ Code string }) bool { return r.Code == "not-pushed" }) {
		t.Errorf("adp pr from an unpushed branch: reasons %+v, want not-pushed", doc.Error.Reasons)
	}
}

// need is the environment variable name, which a remote run sets; the test
// fails without it.
func need(t *testing.T, name string) string {
	t.Helper()
	v := os.Getenv(name)
	if v == "" {
		t.Fatalf("%s isn't set: the live tests run only in a remote run (internal/live/README.md)", name)
	}
	return v
}

// refusedWrite is W2. With the read-only token, it names exactly the
// writes of issue n's adp implement write plan, the fixture slice ticket's
// assign, in an apply run. GitHub must refuse it: the error is
// write-failed, saying so, with exit 1, and the issue's labels and
// assignees are as they were.
func refusedWrite(t *testing.T, bin, clone, repo string, n int) {
	t.Helper()
	stdout, _, _ := adpExec(t, bin, clone, "", "implement", fmt.Sprint(n), "--json")
	var plan struct {
		Result struct{ Writes []struct{ Op string } }
	}
	if err := json.Unmarshal([]byte(stdout), &plan); err != nil || len(plan.Result.Writes) == 0 {
		t.Fatalf("W2: adp implement %d has no write plan with writes, want the fixture slice ticket's assign: %v\n%s", n, err, stdout)
	}
	var flags []string
	for _, w := range plan.Result.Writes {
		flags = append(flags, "--"+w.Op)
	}
	view := func() string {
		return run(t, "", "gh", "issue", "view", fmt.Sprint(n), "--repo", repo, "--json", "labels,assignees", "--jq", "[[.labels[].name], [.assignees[].login]]")
	}
	before := view()
	args := append([]string{"implement", fmt.Sprint(n), "--apply"}, flags...)
	doc := adpRunWant(t, bin, clone, "", "write-failed", args...)
	if doc != nil && doc.Error != nil && !strings.Contains(doc.Error.Message, "GitHub refused the write") {
		t.Errorf("adp %s: the error %q doesn't say GitHub refused the write", strings.Join(args, " "), doc.Error.Message)
	}
	if after := view(); after != before {
		t.Errorf("adp %s wrote to #%d: labels and assignees were %s, now %s", strings.Join(args, " "), n, before, after)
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

// binVersion is ADP_BIN's own version, from adp --version. Every JSON
// document must carry it. It isn't adp.Version(): this test binary has no
// git information, so its version is 0.0.0-dev (#3's design, Versions).
var binVersion string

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
	case doc.Version != binVersion || doc.Command != args[0] || !answered(code):
		t.Errorf("adp %s --json: exit %d, want version %s and command %s: %s", name, code, binVersion, args[0], stdout)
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

// retry is ghRetry for the live tests' process: every gh invocation backs
// off and retries on GitHub's rate limits (#51's design, Retries). Past the
// budget, it logs remote.RateLimitMarker, which makes the run an
// infrastructure failure, not a test failure.
var retry = &remote.Retrier{Log: os.Stdout}

// run runs a program in dir, with this process's environment, and returns
// its trimmed stdout, failing the test if it fails. A gh invocation is
// retried on rate limits (retry).
func run(t *testing.T, dir, name string, args ...string) string {
	t.Helper()
	var errOut strings.Builder
	once := func() (string, error) {
		cmd := exec.Command(name, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1")
		errOut.Reset()
		cmd.Stderr = &errOut
		out, err := cmd.Output()
		if err != nil {
			return errOut.String(), err
		}
		return string(out), nil
	}
	var out string
	var err error
	if name == "gh" {
		out, err = retry.GH(context.Background(), once)
	} else {
		out, err = once()
	}
	if err != nil {
		t.Fatalf("%s %s: %v\n%s", name, strings.Join(args, " "), err, errOut.String())
	}
	return strings.TrimSpace(out)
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
