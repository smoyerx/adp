package remote

import (
	"strings"
	"testing"
	"time"
)

// limitsJSON is GET /rate_limit's answer with coreUsed and graphQLUsed of 5,000
// each, both resetting at reset.
func limitsJSON(coreUsed, graphQLUsed int, reset time.Time) map[string]any {
	res := func(used int) map[string]any {
		return map[string]any{"limit": 5000, "used": used, "remaining": 5000 - used, "reset": reset.Unix()}
	}
	return map[string]any{"resources": map[string]any{"core": res(coreUsed), "graphql": res(graphQLUsed)}}
}

// budgetRun is a clocked live run of check 77, whose home run started at
// start; each suite takes took on the clock. The runner repository lists
// runs, as its Actions does.
func budgetRun(t *testing.T, f *fakeGitHub, start time.Time, took time.Duration, runs ...any) (*Run, *fakeCommands) {
	t.Helper()
	installEverything(f)
	throwawayRoutes(f)
	fixtureRoutes(f, 1, 2, 3)
	c := &fakeClock{t: now}
	cmd := &fakeCommands{outcome: Outcome{Kind: Passed}, advance: func(string) { c.t = c.t.Add(took) }}
	r := newRun(t, f, cmd)
	r.Now, r.Sleep = c.now, c.sleep
	r.Checks = []Check{{Suite: "live", ID: 77}}
	f.on("GET /repos/home-owner/home/actions/runs/555", 200, map[string]any{"id": 555, "run_started_at": start.Format(time.RFC3339)})
	if runs == nil {
		runs = []any{runnerRun(900, now.Add(-time.Minute), "in_progress", now)}
	}
	f.on("GET /repos/test-org/adp-runner/actions/runs", 200, map[string]any{"workflow_runs": runs})
	return r, cmd
}

// runnerRun is a run of adp-runner.yml as the runner repository's Actions
// lists it.
func runnerRun(id int64, started time.Time, status string, updated time.Time) map[string]any {
	return map[string]any{"id": id, "run_started_at": started.Format(time.RFC3339), "status": status,
		"updated_at": updated.Format(time.RFC3339)}
}

func checkOutput(t *testing.T, f *fakeGitHub) (conclusion, title, summary string) {
	t.Helper()
	c := lastCheck(t, f)
	out, _ := c["output"].(map[string]any)
	title, _ = out["title"].(string)
	summary, _ = out["summary"].(string)
	conclusion, _ = c["conclusion"].(string)
	return
}

// P2: a PR run whose live suite passes, but over its time budget, passes;
// its summary notes the overrun, and no issue is opened or commented on.
func TestP2PRRunOverBudgetPasses(t *testing.T) {
	f := newFakeGitHub(t)
	r, _ := budgetRun(t, f, now.Add(-2*time.Minute), 2*time.Minute)
	if got := r.Do(ctx); got.Kind != Passed {
		t.Fatalf("Do = %+v, want Passed", got)
	}
	conclusion, title, summary := checkOutput(t, f)
	if conclusion != "success" || title != "Passed, over budget" {
		t.Errorf("check %q, %q; want success, \"Passed, over budget\"", conclusion, title)
	}
	for _, want := range []string{"| Time | 4m0s | 3m0s |", "Over budget: time."} {
		if !strings.Contains(summary, want) {
			t.Errorf("summary lacks %q:\n%s", want, summary)
		}
	}
	for _, req := range f.got {
		if strings.Contains(req.Path, "/issues") && strings.HasPrefix(req.Path, "/repos/home-owner/home/") {
			t.Errorf("wrote to the home repository's issues: %s %s", req.Method, req.Path)
		}
	}
}

// A run within its budget is titled as its outcome alone, with the measures
// against the budget in its summary.
func TestRunWithinBudget(t *testing.T) {
	f := newFakeGitHub(t)
	r, _ := budgetRun(t, f, now.Add(-30*time.Second), time.Minute)
	reset := now.Add(30 * time.Minute)
	f.onSeq("GET /rate_limit", 200, limitsJSON(100, 1000, reset), limitsJSON(100, 1000, reset), limitsJSON(130, 1180, reset))
	if got := r.Do(ctx); got.Kind != Passed {
		t.Fatalf("Do = %+v", got)
	}
	_, title, summary := checkOutput(t, f)
	if title != "Passed" {
		t.Errorf("title %q, want Passed", title)
	}
	for _, want := range []string{"| Time | 1m30s | 3m0s |", "| REST | 30 of 5000 (0.6%) | 5% |", "| GraphQL | 180 of 5000 (3.6%) | 5% |", "Within budget."} {
		if !strings.Contains(summary, want) {
			t.Errorf("summary lacks %q:\n%s", want, summary)
		}
	}
}

// An API overrun while another adp-runner run overlapped isn't the suite's
// alone: it's reported, but doesn't put the check over budget.
func TestRunAPIOverrunNotAlone(t *testing.T) {
	f := newFakeGitHub(t)
	r, _ := budgetRun(t, f, now, time.Minute,
		runnerRun(900, now, "in_progress", now),
		runnerRun(901, now.Add(-time.Minute), "completed", now.Add(30*time.Second)))
	reset := now.Add(30 * time.Minute)
	f.onSeq("GET /rate_limit", 200, limitsJSON(0, 0, reset), limitsJSON(0, 0, reset), limitsJSON(10, 600, reset))
	r.Do(ctx)
	_, title, summary := checkOutput(t, f)
	if title != "Passed" {
		t.Errorf("title %q, want Passed", title)
	}
	if !strings.Contains(summary, "not the suite's alone") || !strings.Contains(summary, "901") || !strings.Contains(summary, "So GraphQL over its budget doesn't count.") {
		t.Errorf("summary doesn't say the calls aren't the suite's alone:\n%s", summary)
	}
}

// The same overrun with the suite alone puts the check over budget.
func TestRunAPIOverrunAlone(t *testing.T) {
	f := newFakeGitHub(t)
	r, _ := budgetRun(t, f, now, time.Minute,
		runnerRun(900, now, "in_progress", now),
		runnerRun(899, now.Add(-time.Hour), "completed", now.Add(-50*time.Minute)))
	reset := now.Add(30 * time.Minute)
	f.onSeq("GET /rate_limit", 200, limitsJSON(0, 0, reset), limitsJSON(0, 0, reset), limitsJSON(10, 600, reset))
	r.Do(ctx)
	_, title, summary := checkOutput(t, f)
	if title != "Passed, over budget" || !strings.Contains(summary, "Over budget: GraphQL.") {
		t.Errorf("title %q, summary:\n%s", title, summary)
	}
}

// A window that resets during the suite leaves its API calls unknown: they
// aren't given, and an overrun can't count.
func TestRunAPIWindowReset(t *testing.T) {
	f := newFakeGitHub(t)
	r, _ := budgetRun(t, f, now, time.Minute)
	f.onSeq("GET /rate_limit", 200, limitsJSON(0, 4000, now.Add(30*time.Second)), limitsJSON(0, 4000, now.Add(30*time.Second)),
		limitsJSON(10, 600, now.Add(time.Hour)))
	r.Do(ctx)
	_, title, summary := checkOutput(t, f)
	for _, want := range []string{"| GraphQL | not measured | 5% |", "the hourly window reset during the suite"} {
		if title != "Passed" || !strings.Contains(summary, want) {
			t.Errorf("title %q, summary lacks %q:\n%s", title, want, summary)
		}
	}
}

// A reset time that moves while the window doesn't reset, as GitHub gives
// for a window with nothing used yet, doesn't make the calls unknown.
func TestRunAPIResetMovesWithoutResetting(t *testing.T) {
	f := newFakeGitHub(t)
	r, _ := budgetRun(t, f, now, time.Minute)
	f.onSeq("GET /rate_limit", 200, limitsJSON(0, 0, now.Add(time.Hour)), limitsJSON(0, 0, now.Add(time.Hour)),
		limitsJSON(10, 600, now.Add(time.Hour+time.Minute)))
	r.Do(ctx)
	_, title, summary := checkOutput(t, f)
	if title != "Passed, over budget" || !strings.Contains(summary, "| GraphQL | 600 of 5000 (12.0%) | 5% |") {
		t.Errorf("title %q, summary:\n%s", title, summary)
	}
}

// A release run is timed from its check's creation, not its home run's
// start, which includes the release's local tier and draft.
func TestRunReleaseTimedFromItsCheck(t *testing.T) {
	f := newFakeGitHub(t)
	r, _ := budgetRun(t, f, now.Add(-20*time.Minute), time.Minute)
	f.on("GET /repos/home-owner/home/check-runs/77", 200, map[string]any{"name": "adp-release-live",
		"started_at": now.Add(-30 * time.Second).Format(time.RFC3339)})
	r.Do(ctx)
	_, title, summary := checkOutput(t, f)
	if title != "Passed" || !strings.Contains(summary, "| Time | 1m30s | 3m0s |") || !strings.Contains(summary, "check's creation") {
		t.Errorf("title %q, summary:\n%s", title, summary)
	}
}

// Time spent waiting to start doesn't count against the budget.
func TestRunWaitNotCounted(t *testing.T) {
	f := newFakeGitHub(t)
	r, _ := budgetRun(t, f, now, time.Minute)
	f.onSeq("GET /orgs/test-org/repos", 200, inProgress(3), inProgress(3), inProgress(3), inProgress(3), inProgress(2))
	r.Do(ctx)
	_, title, summary := checkOutput(t, f)
	if title != "Passed" || !strings.Contains(summary, "| Time | 1m0s | 3m0s |") || !strings.Contains(summary, "2m0s waiting to start") {
		t.Errorf("title %q, summary:\n%s", title, summary)
	}
}

// With both suites, the live check completes before the contract suite
// runs, and each check gets its own suite's measure; the contract suite is
// timed on the runner.
func TestRunEachSuiteMeasured(t *testing.T) {
	f := newFakeGitHub(t)
	r, cmd := budgetRun(t, f, now, 4*time.Minute)
	r.Checks = []Check{{Suite: "live", ID: 88}, {Suite: "contract", ID: 77}}
	f.on("GET /repos/home-owner/home/check-runs/88", 200, map[string]any{"name": "adp-live"})
	reset := now.Add(30 * time.Minute)
	f.onSeq("GET /rate_limit", 200, limitsJSON(0, 0, reset), limitsJSON(0, 0, reset), limitsJSON(10, 100, reset), limitsJSON(500, 1000, reset))
	var completedBeforeContract bool
	took := cmd.advance
	cmd.advance = func(suite string) {
		if suite == "contract" {
			completedBeforeContract = len(f.requests("PATCH /repos/home-owner/home/check-runs/88")) == 2
		}
		took(suite)
	}
	r.Do(ctx)
	if !completedBeforeContract {
		t.Error("the live check wasn't completed before the contract suite ran")
	}
	patches := f.requests("PATCH /repos/home-owner/home/check-runs/88")
	if live := body(t, patches[len(patches)-1]); live["output"].(map[string]any)["title"] != "Passed, over budget" {
		t.Errorf("live check %v, want over its 3-minute budget", live["output"])
	}
	_, title, summary := checkOutput(t, f)
	if title != "Passed" {
		t.Errorf("contract title %q, want Passed", title)
	}
	for _, want := range []string{"| Time | 4m0s | 10m0s |", "| REST | 490 of 5000 (9.8%) | 25% |", "| GraphQL | 900 of 5000 (18.0%) | 25% |", "on the runner"} {
		if !strings.Contains(summary, want) {
			t.Errorf("contract summary lacks %q:\n%s", want, summary)
		}
	}
}

// A measure that can't be read never fails the run: the summary says so.
func TestRunMeasureUnknown(t *testing.T) {
	f := newFakeGitHub(t)
	r, _ := budgetRun(t, f, now, time.Minute)
	f.onSeq("GET /rate_limit", 200, limitsJSON(0, 0, now.Add(time.Hour)))
	f.seqs["GET /rate_limit"] = append(f.seqs["GET /rate_limit"], fakeAnswer{500, `{}`})
	delete(f.routes, "GET /repos/home-owner/home/actions/runs/555")
	if got := r.Do(ctx); got.Kind != Passed {
		t.Fatalf("Do = %+v", got)
	}
	conclusion, title, summary := checkOutput(t, f)
	if conclusion != "success" || title != "Passed" || !strings.Contains(summary, "not measured") {
		t.Errorf("check %q, %q, summary:\n%s", conclusion, title, summary)
	}
}
