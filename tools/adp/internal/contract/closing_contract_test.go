//go:build contract

package contract

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// #32's spec §2.11, the last two behaviors: when a PR is squash-merged, a
// closing-keyword phrase closes its issue from a keyword line in the
// description (#22), from the PR's title, and from the description's prose,
// which is why adp check reads the title and matches anywhere. One PR
// carries all three, each naming its own issue; the issue its ADP-Ticket:
// line names stays open.
//
// The PR has two commits, so GitHub's default squash commit title is the
// PR's title, not its one commit's message.
func TestClosingPhrasesCloseIssues(t *testing.T) {
	rec := newRecorder(t)
	ticket := newIssue(t, "ticket", "Named by ADP-Ticket: only.")
	byLine := newIssue(t, "closed by a keyword line", "Closes #N on its own line.")
	byTitle := newIssue(t, "closed by the title", "Fix #N in the squash-merged PR's title.")
	byProse := newIssue(t, "closed by prose", "`closeout` can close #N, in a sentence.")

	body := "ADP-Ticket: #" + num(ticket) + "\n\nCloses #" + num(byLine) +
		"\n\nOnce this merges, `closeout` can close #" + num(byProse) + " too.\n"
	p, branch := newPRWithFiles(t, "closing", body, map[string]string{fmt.Sprintf("contract/closing-%d.txt", time.Now().UnixNano()): "A second commit.\n"})
	gh(t, "pr", "edit", num(p), "--title", scratch.tag+": Fix #"+num(byTitle))
	mergePR(t, p)

	oid := strings.TrimSpace(gh(t, "pr", "view", num(p), "--json", "mergeCommit", "--jq", ".mergeCommit.oid"))
	t.Logf("PR #%d from %s, squash-merged as %s:\n%s", p, branch, oid,
		gh(t, "api", "repos/{owner}/{repo}/commits/"+oid, "--jq", ".commit.message"))

	// GitHub closes the issues a few seconds after the merge.
	want := map[int]string{byLine: "a keyword line in the description", byTitle: "the squash-merged PR's title", byProse: "the description's prose"}
	deadline := time.Now().Add(90 * time.Second)
	for {
		open := 0
		for n := range want {
			if i := readIssues(t, rec, n)[n]; i.State != "CLOSED" {
				open++
			}
		}
		if open == 0 || time.Now().After(deadline) {
			break
		}
		time.Sleep(5 * time.Second)
	}
	for n, by := range want {
		if i := readIssues(t, rec, n)[n]; i.State != "CLOSED" || i.StateReason != "COMPLETED" {
			t.Errorf("#%d, named by %s, is %s %s after the merge; want CLOSED, COMPLETED", n, by, i.State, i.StateReason)
		}
	}
	if i := readIssues(t, rec, ticket)[ticket]; i.State != "OPEN" {
		t.Errorf("#%d, named only by ADP-Ticket:, is %s after the merge; want OPEN", ticket, i.State)
	}
}
