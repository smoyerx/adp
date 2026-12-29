//go:build contract

package contract

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// #321: a required adp-check works with a merge queue. The queue takes no PR
// whose adp-check failed, whichever way it groups PRs, and takes it once the
// check passes. On the queue's merge_group event the job is skipped, which
// satisfies the required check, so the PR merges. The first part is what
// makes the skip safe: the check has passed by the time it's skipped.
//
// Each case has a base branch of its own, since a queue on the default branch
// would stop the other tests' direct merges. Those tests cover a repository
// with no queue, with the same workflow.
func TestMergeQueueWithRequiredCheck(t *testing.T) {
	t.Parallel() // with TestCheckRerunsAndRulesetGates, which uses the default branch
	if testRepo.setup.Visibility != "PUBLIC" {
		t.Skip("needs a public throwaway repository: GitHub has merge queues in an organization's private repositories only on Enterprise Cloud")
	}
	for _, grouping := range []string{"ALLGREEN", "HEADGREEN"} {
		t.Run(grouping, func(t *testing.T) {
			t.Parallel() // each spends most of its time waiting for GitHub
			stamp := time.Now().UnixNano()
			base := newBranch(t, fmt.Sprintf("adp-contract-queue-%s-%d", strings.ToLower(grouping), stamp), testRepo.branch)
			head := newBranch(t, base+"-head", base)
			putFile(t, head, "contract/"+head+".txt", head+"\n")
			requireQueue(t, base, grouping)

			out := strings.TrimSpace(gh(t, "pr", "create", "--base", base, "--head", head,
				"--title", "merge queue, "+grouping, "--body", "ADP-Ticket: banana"))
			p, err := strconv.Atoi(out[strings.LastIndex(out, "/")+1:])
			if err != nil {
				t.Fatalf("no PR number in gh's output %q", out)
			}
			if got := conclusions(t, waitRuns(t, head, 1)); !slices.Equal(got, []string{"failure"}) {
				t.Fatalf("adp-check runs concluded %v, want one failure", got)
			}
			waitMergeState(t, p, "BLOCKED")
			out, err = enqueue(t, p)
			if err == nil {
				t.Fatalf("PR #%d entered the merge queue with its adp-check failed", p)
			}
			t.Logf("GitHub refused to queue PR #%d while its adp-check failed: %s", p, out)

			editPR(t, p, "ADP-Ticket: none")
			if got := conclusions(t, waitRuns(t, head, 2)); !slices.Equal(got, []string{"failure", "success"}) {
				t.Fatalf("adp-check runs concluded %v, want a failure, then a success", got)
			}
			// GitHub can take a few seconds to see that the check passed. That
			// it takes the PR now shows that the refusal above was the check's.
			eventually(t, fmt.Sprintf("the merge queue to take PR #%d", p), func() (bool, any) {
				out, err := enqueue(t, p)
				return err == nil, out
			})

			waitQueueMerged(t, p)
			runs := queueRuns(t, base, p)
			if len(runs) == 0 || slices.ContainsFunc(runs, func(r run) bool { return r.Conclusion != "skipped" }) {
				t.Errorf("adp-check's merge_group runs for PR #%d = %+v, want at least one, each skipped", p, runs)
			}
		})
	}
}

// requireQueue adds a ruleset to a branch that requires adp-check and a merge
// queue, which merges each PR as soon as its group passes.
func requireQueue(t *testing.T, branch, grouping string) {
	t.Helper()
	body, err := json.Marshal(map[string]any{
		"name":          "merge queue on " + branch,
		"target":        "branch",
		"enforcement":   "active",
		"conditions":    map[string]any{"ref_name": map[string]any{"include": []string{"refs/heads/" + branch}, "exclude": []string{}}},
		"bypass_actors": []any{},
		"rules": []any{
			map[string]any{"type": "required_status_checks", "parameters": map[string]any{
				"strict_required_status_checks_policy": false,
				"required_status_checks":               []any{map[string]any{"context": "adp-check"}},
			}},
			map[string]any{"type": "merge_queue", "parameters": map[string]any{
				"check_response_timeout_minutes":    5,
				"grouping_strategy":                 grouping,
				"max_entries_to_build":              5,
				"max_entries_to_merge":              5,
				"merge_method":                      "SQUASH",
				"min_entries_to_merge":              1,
				"min_entries_to_merge_wait_minutes": 0,
			}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("repos/%s/%s/rulesets", testRepo.repo.Owner, testRepo.repo.Name)
	if err := testRepo.rest.DoWithContext(context.Background(), "POST", path, bytes.NewReader(body), nil); err != nil {
		t.Fatalf("creating a ruleset with a merge queue: %v", err)
	}
}

// enqueue adds PR n to its base branch's merge queue, and gives gh's output,
// which says why when GitHub refuses. It doesn't use gh pr merge, which can
// turn on auto-merge instead.
func enqueue(t *testing.T, n int) (string, error) {
	t.Helper()
	id := strings.TrimSpace(gh(t, "pr", "view", num(n), "--json", "id", "--jq", ".id"))
	out, err := ghRun("api", "graphql", "-f", "id="+id, "-f",
		"query=mutation($id: ID!) { enqueuePullRequest(input: {pullRequestId: $id}) { mergeQueueEntry { id state } } }")
	return strings.TrimSpace(out), err
}

// waitQueueMerged waits for the merge queue to merge PR n.
func waitQueueMerged(t *testing.T, n int) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Minute)
	for {
		got := strings.TrimSpace(gh(t, "pr", "view", num(n), "--json", "state", "--jq", ".state"))
		if got == "MERGED" {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("waited 4 minutes for the merge queue to merge PR #%d; it's %s", n, got)
		}
		time.Sleep(5 * time.Second)
	}
}

// queueRuns lists the stub adp-check's merge_group runs for PR n, whose
// branches GitHub names gh-readonly-queue/<base>/pr-<n>-<commit>.
func queueRuns(t *testing.T, base string, n int) []run {
	t.Helper()
	out := gh(t, "run", "list", "--event", "merge_group", "--workflow", "adp-check", "--limit", "100",
		"--json", "databaseId,event,status,conclusion,createdAt,headBranch")
	var all []struct {
		run
		HeadBranch string `json:"headBranch"`
	}
	if err := json.Unmarshal([]byte(out), &all); err != nil {
		t.Fatalf("gh run list: %v\n%s", err, out)
	}
	var runs []run
	for _, r := range all {
		if strings.HasPrefix(r.HeadBranch, fmt.Sprintf("gh-readonly-queue/%s/pr-%d-", base, n)) {
			runs = append(runs, r.run)
		}
	}
	return runs
}
