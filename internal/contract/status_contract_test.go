//go:build contract

package contract

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/smoyerx/adp/internal/model"
)

const passDescription = "Not a run of adp check: posted by the contract suite"

// commitOnBranch makes a new branch with one commit that adds a file, and
// returns the branch and the commit. No PR is open for it yet, so nothing
// has run on it.
func commitOnBranch(t *testing.T, name, message string) (branch, commit string) {
	t.Helper()
	branch = newBranch(t, fmt.Sprintf("adp-contract-%s-%d", name, time.Now().UnixNano()), testRepo.branch)
	commit = strings.TrimSpace(gh(t, "api", "-X", "PUT", "repos/{owner}/{repo}/contents/contract/"+branch+".txt",
		"-f", "message="+message, "-f", "content="+base64.StdEncoding.EncodeToString([]byte(branch+"\n")),
		"-f", "branch="+branch, "--jq", ".commit.sha"))
	return branch, commit
}

// openPR opens a PR from branch against the default branch.
func openPR(t *testing.T, branch, title, body string) int {
	t.Helper()
	out := strings.TrimSpace(gh(t, "pr", "create", "--base", testRepo.branch, "--head", branch, "--title", title, "--body", body))
	n, err := strconv.Atoi(out[strings.LastIndex(out, "/")+1:])
	if err != nil {
		t.Fatalf("no PR number in gh's output %q", out)
	}
	return n
}

// postPass posts a successful adp-check on a commit through the CLI's
// writer, and checks that GitHub has it as the commit's only status, once it
// lists one: a read can lag the post by a few seconds.
func postPass(t *testing.T, commit string) {
	t.Helper()
	if err := newWriter(newRecorder(t)).PostStatus(context.Background(), model.Repo{}, commit, "adp-check", passDescription); err != nil {
		t.Fatalf("PostStatus: %v", err)
	}
	type status struct{ Context, State, Description string }
	var got struct{ Statuses []status }
	deadline := time.Now().Add(time.Minute)
	for {
		out := gh(t, "api", "repos/{owner}/{repo}/commits/"+commit+"/status")
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			t.Fatalf("the commit's status: %v\n%s", err, out)
		}
		if len(got.Statuses) > 0 || time.Now().After(deadline) {
			break
		}
		time.Sleep(3 * time.Second)
	}
	if want := []status{{"adp-check", "success", passDescription}}; !slices.Equal(got.Statuses, want) {
		t.Fatalf("the commit's statuses = %+v, want %+v", got.Statuses, want)
	}
}

// waitMergeState waits until GitHub gives PR n's mergeStateStatus as want.
// GitHub works it out in the background, so it can lag what changed it.
func waitMergeState(t *testing.T, n int, want string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Minute)
	for {
		got := strings.TrimSpace(gh(t, "pr", "view", num(n), "--json", "mergeStateStatus", "--jq", ".mergeStateStatus"))
		if got == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("waited 2 minutes for PR #%d to be %s; it's %s", n, want, got)
		}
		time.Sleep(5 * time.Second)
	}
}

// #301's spec, G2: a PR with no adp-check result is blocked by the ruleset
// that requires it, and a successful adp-check commit status on its latest
// commit makes it mergeable. The commit's message skips the stub, and the
// description is one the stub fails, so only the status can unblock it.
func TestG2PostedPassUnblocksPR(t *testing.T) {
	branch, commit := commitOnBranch(t, "pass", "Add a file [skip ci]")
	p := openPR(t, branch, "posted pass", "ADP-Ticket: banana")
	waitMergeState(t, p, "BLOCKED")
	if !mergeRefused(t, p) {
		t.Fatalf("PR #%d merged with no adp-check result: the ruleset doesn't gate", p)
	}

	postPass(t, commit)
	waitMergeState(t, p, "CLEAN")
	if runs := checkRuns(t, branch); len(runs) != 0 {
		t.Fatalf("the stub ran on a commit that skips it: %+v", runs)
	}
	if mergeRefused(t, p) {
		t.Errorf("GitHub refused to merge PR #%d, though its latest commit has a successful adp-check status", p)
	}
}

// #301's spec, G3: a failed adp-check run blocks a PR whose latest commit
// also has a successful adp-check status, since GitHub requires every result
// with that name to pass. The status comes first, so the failed run arrives
// after the pass.
func TestG3FailedRunBlocksDespitePass(t *testing.T) {
	branch, commit := commitOnBranch(t, "pass-then-fail", "Add a file")
	postPass(t, commit)
	p := openPR(t, branch, "posted pass, failed run", "ADP-Ticket: banana")
	if got := conclusions(t, waitRuns(t, branch, 1)); !slices.Equal(got, []string{"failure"}) {
		t.Fatalf("adp-check runs concluded %v, want one failure", got)
	}
	waitMergeState(t, p, "BLOCKED")
	if !mergeRefused(t, p) {
		t.Errorf("PR #%d merged with a failed adp-check run beside its successful status", p)
	}
}
