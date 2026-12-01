package remote

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

// rateLimit is GET /rate_limit's answer with remaining core requests left
// of 5,000, and no GraphQL points used.
func rateLimit(remaining int) map[string]any {
	return limitsJSON(5000-remaining, 0, now.Add(time.Hour))
}

// repoJSON is a repository as GET /orgs/{org}/repos lists it.
func repoJSON(name string, age time.Duration, topics ...string) map[string]any {
	if topics == nil {
		topics = []string{}
	}
	return map[string]any{"name": name, "topics": topics, "created_at": now.Add(-age).Format(time.RFC3339)}
}

// fakeClock is a clock that a sleep moves forward.
type fakeClock struct {
	t      time.Time
	sleeps int
}

func (c *fakeClock) now() time.Time { return c.t }
func (c *fakeClock) sleep(_ context.Context, d time.Duration) error {
	c.sleeps++
	c.t = c.t.Add(d)
	return nil
}

func clockedRun(t *testing.T, f *fakeGitHub) (*Run, *fakeClock) {
	r := newRun(t, f, &fakeCommands{outcome: Outcome{Kind: Passed}})
	c := &fakeClock{t: now}
	r.Now, r.Sleep = c.now, c.sleep
	return r, c
}

func inProgress(n int) []any {
	var out []any
	for i := range n {
		out = append(out, repoJSON(fmt.Sprintf("adp-run-%d-1", i+1), 10*time.Minute, Topic))
	}
	return out
}

// R7: while the cap is reached, a run waits, polling, and starts once a run
// ends.
func TestRunWaitsForTheCap(t *testing.T) {
	f := newFakeGitHub(t)
	installEverything(f)
	throwawayRoutes(f)
	f.onSeq("GET /orgs/test-org/repos", 200, inProgress(3), inProgress(3), inProgress(2))
	r, c := clockedRun(t, f)
	if got := r.Do(ctx); got.Kind != Passed {
		t.Fatalf("Do = %+v, want Passed", got)
	}
	if c.sleeps != 2 {
		t.Errorf("%d polls waited, want 2", c.sleeps)
	}
	if len(f.requests("POST /orgs/test-org/repos")) != 1 {
		t.Error("the run didn't create its repository once the cap had room")
	}
}

// R7: a cap that stays reached is an infrastructure failure after 30
// minutes, and the run creates nothing.
func TestRunCapNeverFrees(t *testing.T) {
	f := newFakeGitHub(t)
	installEverything(f)
	throwawayRoutes(f)
	f.on("GET /orgs/test-org/repos", 200, inProgress(3))
	r, c := clockedRun(t, f)
	got := r.Do(ctx)
	if got.Kind != InfraFailure || !strings.Contains(got.What, "cap") {
		t.Fatalf("Do = %+v, want an infrastructure failure naming the cap", got)
	}
	if waited := c.t.Sub(now); waited < MaxQueueWait || waited > MaxQueueWait+QueuePoll {
		t.Errorf("waited %v, want about %v", waited, MaxQueueWait)
	}
	if n := len(f.requests("POST /orgs/test-org/repos")); n != 0 {
		t.Errorf("%d repositories created, want none", n)
	}
	if c := lastCheck(t, f); c["conclusion"] != "failure" {
		t.Errorf("the check's conclusion is %v, want failure", c["conclusion"])
	}
}

// The budget: a run waits while fewer than RequestBudget requests are left
// on the runner App's installation, and starts once they're back.
func TestRunWaitsForTheBudget(t *testing.T) {
	f := newFakeGitHub(t)
	installEverything(f)
	throwawayRoutes(f)
	f.onSeq("GET /rate_limit", 200, rateLimit(RequestBudget-1), rateLimit(RequestBudget))
	r, c := clockedRun(t, f)
	if got := r.Do(ctx); got.Kind != Passed {
		t.Fatalf("Do = %+v, want Passed", got)
	}
	if c.sleeps != 1 {
		t.Errorf("%d polls waited, want 1", c.sleeps)
	}
}

func TestRunBudgetNeverReturns(t *testing.T) {
	f := newFakeGitHub(t)
	installEverything(f)
	throwawayRoutes(f)
	f.on("GET /rate_limit", 200, rateLimit(10))
	r, _ := clockedRun(t, f)
	got := r.Do(ctx)
	if got.Kind != InfraFailure || !strings.Contains(got.What, "rate-limit budget") {
		t.Fatalf("Do = %+v, want an infrastructure failure naming the budget", got)
	}
	if n := len(f.requests("POST /orgs/test-org/repos")); n != 0 {
		t.Errorf("%d repositories created, want none", n)
	}
}

// R3 and R4: the sweep reads every page of the organization's repositories,
// and deletes only marked ones past the age limit.
func TestSweep(t *testing.T) {
	f := newFakeGitHub(t)
	installEverything(f)
	var page1 []any
	for i := range 99 {
		page1 = append(page1, repoJSON(fmt.Sprintf("project-%d", i), 1000*time.Hour))
	}
	page1 = append(page1, repoJSON("adp-run-1-1", 7*time.Hour, Topic)) // R3
	page2 := []any{
		repoJSON("adp-run-2-1", time.Hour, Topic),         // R4: a run in progress
		repoJSON("adp-runner", 1000*time.Hour, Topic),     // R4: not marked
		repoJSON("adp-run-3-1", 1000*time.Hour),           // R4: no topic
		repoJSON("adp-run-4-2", 30*time.Hour, "x", Topic), // R3
	}
	f.onSeq("GET /orgs/test-org/repos", 200, page1, page2)
	f.on("DELETE /repos/test-org/adp-run-1-1", 204, "")
	f.on("DELETE /repos/test-org/adp-run-4-2", 204, "")
	r, _ := clockedRun(t, f)
	if err := r.Sweep(ctx); err != nil {
		t.Fatalf("Sweep: %v", err)
	}
	var deleted []string
	for _, q := range f.requests("DELETE ") {
		deleted = append(deleted, q.Path)
	}
	want := "/repos/test-org/adp-run-1-1 /repos/test-org/adp-run-4-2"
	if strings.Join(deleted, " ") != want {
		t.Errorf("deleted %q, want %q", deleted, want)
	}
	if n := len(f.requests("GET /orgs/test-org/repos")); n != 2 {
		t.Errorf("%d pages read, want 2", n)
	}
}
