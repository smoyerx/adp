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

// R7: a cap that stays reached is an infrastructure failure after 70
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

// quotaJSON is GET /rate_limit's answer with coreUsed and graphQLUsed of
// 5,000 each, resetting at coreReset and graphQLReset.
func quotaJSON(coreUsed int, coreReset time.Time, graphQLUsed int, graphQLReset time.Time) map[string]any {
	res := func(used int, reset time.Time) map[string]any {
		return map[string]any{"limit": 5000, "used": used, "remaining": 5000 - used, "reset": reset.Unix()}
	}
	return map[string]any{"resources": map[string]any{"core": res(coreUsed, coreReset), "graphql": res(graphQLUsed, graphQLReset)}}
}

// quotaRun is a clocked run of suites, whose GET /rate_limit answers each
// of limits in turn.
func quotaRun(t *testing.T, f *fakeGitHub, suites []string, limits ...any) (*Run, *fakeClock) {
	t.Helper()
	installEverything(f)
	throwawayRoutes(f)
	fixtureRoutes(f, 1, 2, 3)
	f.onSeq("GET /rate_limit", 200, limits...)
	r, c := clockedRun(t, f)
	ids := map[string]int64{"live": 88, "contract": 77}
	r.Checks = nil
	for _, s := range suites {
		r.Checks = append(r.Checks, Check{Suite: s, ID: ids[s]})
	}
	return r, c
}

// Q1: with less GraphQL quota left than a live run's budget, the run waits
// until the quota resets, then runs its suite. Its check says it's waiting,
// and until when; its summary says it waited, and the wait doesn't count
// against its time.
func TestQ1RunWaitsForQuota(t *testing.T) {
	f := newFakeGitHub(t)
	reset := now.Add(20 * time.Minute)
	r, _ := budgetRun(t, f, now, time.Minute)
	f.onSeq("GET /rate_limit", 200, quotaJSON(0, reset, 4751, reset), quotaJSON(0, now.Add(2*time.Hour), 0, now.Add(2*time.Hour)))
	if got := r.Do(ctx); got.Kind != Passed {
		t.Fatalf("Do = %+v, want Passed", got)
	}
	waiting := false
	for _, p := range f.requests("PATCH /repos/home-owner/home/check-runs/77") {
		out, _ := body(t, p)["output"].(map[string]any)
		if s, _ := out["summary"].(string); strings.Contains(s, "Waiting for quota until 12:20:00 UTC") {
			waiting = true
		}
	}
	if !waiting {
		t.Error("the check never said it was waiting for quota, and until when")
	}
	_, title, summary := checkOutput(t, f)
	if title != "Passed" || !strings.Contains(summary, "| Time | 1m0s | 3m0s |") ||
		!strings.Contains(summary, "The run waited to start for quota until 12:20:00 UTC.") {
		t.Errorf("title %q, summary:\n%s", title, summary)
	}
}

// Q1: a run's need is the sum of its suites' budgets, of each quota: 5% for
// a live run, 30% with the contract suite too. Either quota short makes it
// wait, until that quota's reset.
func TestQ1BudgetIsTheRunsSuites(t *testing.T) {
	later := now.Add(2 * time.Hour)
	reset := now.Add(10 * time.Minute)
	for _, tc := range []struct {
		name   string
		suites []string
		limit  map[string]any
		waits  bool
	}{
		{"live, enough", []string{"live"}, quotaJSON(4750, later, 4750, later), false},
		{"live, REST short", []string{"live"}, quotaJSON(4751, reset, 0, later), true},
		{"live, GraphQL short", []string{"live"}, quotaJSON(0, later, 4751, reset), true},
		{"both, enough", []string{"live", "contract"}, quotaJSON(3500, later, 3500, later), false},
		{"both, REST short", []string{"live", "contract"}, quotaJSON(3501, reset, 0, later), true},
		{"both, GraphQL short", []string{"live", "contract"}, quotaJSON(0, later, 3501, reset), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeGitHub(t)
			r, c := quotaRun(t, f, tc.suites, tc.limit, quotaJSON(0, later, 0, later))
			if got := r.Do(ctx); got.Kind != Passed {
				t.Fatalf("Do = %+v, want Passed", got)
			}
			if waited := c.t.Sub(now); tc.waits != (waited > 0) || tc.waits && waited < reset.Sub(now) {
				t.Errorf("waited %v; want a wait until the reset: %v", waited, tc.waits)
			}
		})
	}
}

// Q1: quota that doesn't come back within 70 minutes, with the cap, is an
// infrastructure failure naming quota, and the run creates nothing.
func TestQ1QuotaNeverReturns(t *testing.T) {
	f := newFakeGitHub(t)
	r, c := quotaRun(t, f, []string{"contract"}, quotaJSON(0, now.Add(time.Hour), 4900, now.Add(20*time.Minute)))
	got := r.Do(ctx)
	if got.Kind != InfraFailure || !strings.Contains(got.What, "quota") {
		t.Fatalf("Do = %+v, want an infrastructure failure naming quota", got)
	}
	if waited := c.t.Sub(now); waited != 70*time.Minute {
		t.Errorf("waited %v, want 70m", waited)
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
