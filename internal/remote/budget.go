package remote

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
)

// Budget is a suite's run budget (#204's spec §2.2): a design target of
// time and of API calls, never a reason for a run to fail. Core and GraphQL
// are shares of the runner App installation's hourly quota of each.
type Budget struct {
	Time          time.Duration
	Core, GraphQL float64
}

// Budgets are each suite's run budget. A run with both suites has both.
// cmd/adp-remote/README.md, Run budgets, states them for maintainers.
var Budgets = map[string]Budget{
	"live":     {Time: 3 * time.Minute, Core: 0.05, GraphQL: 0.05},
	"contract": {Time: 10 * time.Minute, Core: 0.25, GraphQL: 0.25},
}

// OverBudget ends the title of a check whose suite went over its budget,
// such as "Passed, over budget".
const OverBudget = ", over budget"

// Share is the API calls a suite made of one hourly quota.
type Share struct{ Used, Limit int }

func (s Share) fraction() float64 {
	if s.Limit <= 0 {
		return 0
	}
	return float64(s.Used) / float64(s.Limit)
}

// Measure is one suite's time and API calls in a run, against its budget.
type Measure struct {
	Suite string
	// Time is the suite's time, less Waited; TimeFrom says from when. Zero
	// TimeFrom means the time wasn't measured.
	Time     time.Duration
	TimeFrom string
	Waited   time.Duration
	// WaitedFor says what the run waited for before it started, such as
	// "for quota until 12:20:00 UTC"; "" for nothing. The wait never counts
	// against the suite's time.
	WaitedFor string
	// Core and GraphQL are the API calls of the suite's span; APIKnown is
	// false when they couldn't be read, and APIUnknown then says why, when
	// it isn't an error the run logged.
	Core, GraphQL Share
	APIKnown      bool
	APIUnknown    string
	// NotAlone says why the API calls aren't the suite's alone, such as
	// another run that overlapped it; "" when they are. Only an API overrun
	// that is the suite's alone counts.
	NotAlone string
}

// Over reports which of the suite's measures went over its budget. An API
// overrun counts only when the calls are the suite's alone.
func (m Measure) Over() []string {
	over := m.over()
	if m.NotAlone != "" {
		over = slices.DeleteFunc(over, func(s string) bool { return s != "time" })
	}
	return over
}

// over is every measure over its budget, alone or not.
func (m Measure) over() []string {
	b := Budgets[m.Suite]
	var over []string
	if m.TimeFrom != "" && m.Time > b.Time {
		over = append(over, "time")
	}
	if m.APIKnown {
		if m.Core.fraction() > b.Core {
			over = append(over, "REST")
		}
		if m.GraphQL.fraction() > b.GraphQL {
			over = append(over, "GraphQL")
		}
	}
	return over
}

// Table is the measure against the budget, for the check's summary.
func (m Measure) Table() string {
	b := Budgets[m.Suite]
	pct := func(f float64) string { return fmt.Sprintf("%.0f%%", f*100) }
	share := func(s Share) string {
		if !m.APIKnown {
			return "not measured"
		}
		return fmt.Sprintf("%d of %d (%.1f%%)", s.Used, s.Limit, s.fraction()*100)
	}
	t := "not measured"
	if m.TimeFrom != "" {
		t = m.Time.Round(time.Second).String()
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "### Run budget\n\n| | Measured | Budget |\n|---|---|---|\n")
	fmt.Fprintf(&sb, "| Time | %s | %s |\n", t, b.Time)
	fmt.Fprintf(&sb, "| REST | %s | %s |\n", share(m.Core), pct(b.Core))
	fmt.Fprintf(&sb, "| GraphQL | %s | %s |\n\n", share(m.GraphQL), pct(b.GraphQL))
	if over := m.Over(); len(over) > 0 {
		fmt.Fprintf(&sb, "Over budget: %s. Going over never fails a run.", strings.Join(over, ", "))
	} else {
		sb.WriteString("Within budget.")
	}
	if m.TimeFrom != "" {
		fmt.Fprintf(&sb, " Timed %s", m.TimeFrom)
		if m.Waited > 0 {
			fmt.Fprintf(&sb, ", less %s waiting to start", m.Waited.Round(time.Second))
		}
		sb.WriteString(".")
	}
	if m.WaitedFor != "" {
		fmt.Fprintf(&sb, " The run waited to start %s.", m.WaitedFor)
	}
	if m.APIUnknown != "" {
		fmt.Fprintf(&sb, " API calls not measured: %s.", m.APIUnknown)
	}
	if m.APIKnown {
		sb.WriteString(" API calls are of the runner App installation's hourly quotas, from before the run's setup for its first suite.")
		if m.NotAlone != "" {
			fmt.Fprintf(&sb, " They're not the suite's alone: %s.", m.NotAlone)
			if uncounted := slices.DeleteFunc(m.over(), func(s string) bool { return s == "time" }); len(uncounted) > 0 {
				fmt.Fprintf(&sb, " So %s over its budget doesn't count.", strings.Join(uncounted, " and "))
			}
		}
	}
	return sb.String()
}

func (m Measure) String() string {
	t, api := "time not measured", "API calls not measured"
	if m.TimeFrom != "" {
		t = m.Time.Round(time.Second).String()
	}
	if m.APIKnown {
		api = fmt.Sprintf("REST %d, GraphQL %d", m.Core.Used, m.GraphQL.Used)
		if m.NotAlone != "" {
			api += " (not the suite's alone)"
		}
	}
	return fmt.Sprintf("%s: %s, %s", m.Suite, t, api)
}

// limit is one resource of GET /rate_limit.
type limit struct {
	Limit, Used, Remaining int
	Reset                  int64
}

// limits is the runner App installation's rate limits, as read at At.
type limits struct {
	Core, GraphQL limit
	At            time.Time
}

// rateLimits reads the runner App installation's rate limits. GET
// /rate_limit doesn't count against them.
func (r *Run) rateLimits(ctx context.Context, orgTok string) (limits, error) {
	var got struct {
		Resources struct{ Core, GraphQL limit }
	}
	if err := r.API.Do(ctx, "token "+orgTok, http.MethodGet, "/rate_limit", nil, &got); err != nil {
		return limits{}, fmt.Errorf("reading the runner App's rate limit: %w", err)
	}
	return limits{Core: got.Resources.Core, GraphQL: got.Resources.GraphQL, At: r.now()}, nil
}

// snapshot reads the rate limits for a suite's span; nil, logged, when they
// can't be read.
func (r *Run) snapshot(ctx context.Context) *limits {
	if r.orgTok == "" {
		return nil
	}
	l, err := r.rateLimits(ctx, r.orgTok)
	if err != nil {
		r.logf("couldn't measure the API calls: %v", err)
		return nil
	}
	return &l
}

// apiMeasure fills m's API calls from the span between before and after.
func (r *Run) apiMeasure(ctx context.Context, m *Measure, before, after *limits) {
	if before == nil || after == nil {
		return
	}
	// A window resets at its reset time. Before it does, GitHub may move a
	// window's reset time, such as when nothing has been used in it, so
	// that alone isn't a reset.
	reset := func(b, a limit) bool { return a.Used < b.Used || !after.At.Before(time.Unix(b.Reset, 0)) }
	if reset(before.Core, after.Core) || reset(before.GraphQL, after.GraphQL) {
		m.APIUnknown = "the hourly window reset during the suite"
		return
	}
	m.APIKnown = true
	m.Core = Share{after.Core.Used - before.Core.Used, after.Core.Limit}
	m.GraphQL = Share{after.GraphQL.Used - before.GraphQL.Used, after.GraphQL.Limit}
	m.NotAlone = r.overlapping(ctx, before.At, after.At)
}

// overlapping says which other runs of the runner repository's Actions
// overlapped the span from start to end, which share the quota; "" when
// none did. A list that can't be read is said too, since then no one can
// tell.
func (r *Run) overlapping(ctx context.Context, start, end time.Time) string {
	_, name, _ := strings.Cut(r.Config.RunnerRepo, "/")
	tok, err := r.API.Token(ctx, r.Config.DispatchApp, "/repos/"+r.Config.RunnerRepo+"/installation", []string{name}, map[string]string{"actions": "read"})
	var got struct {
		WorkflowRuns []struct {
			ID           int64     `json:"id"`
			Status       string    `json:"status"`
			RunStartedAt time.Time `json:"run_started_at"`
			UpdatedAt    time.Time `json:"updated_at"`
		} `json:"workflow_runs"`
	}
	if err == nil {
		// A run lasts at most its job's timeout, so one created more than
		// a few hours before the span can't overlap it.
		path := fmt.Sprintf("/repos/%s/actions/runs?per_page=100&created=%%3E%%3D%s", r.Config.RunnerRepo, start.Add(-3*time.Hour).UTC().Format(time.RFC3339))
		err = r.API.Do(ctx, "token "+tok, http.MethodGet, path, nil, &got)
	}
	if err != nil {
		r.logf("couldn't list the runner repository's runs: %v", err)
		return "the runner repository's runs couldn't be read, to tell"
	}
	var others []string
	for _, w := range got.WorkflowRuns {
		if fmt.Sprint(w.ID) == r.Config.RunID {
			continue
		}
		if w.RunStartedAt.Before(end) && (w.Status != "completed" || w.UpdatedAt.After(start)) {
			others = append(others, fmt.Sprint(w.ID))
		}
	}
	if len(others) == 0 {
		return ""
	}
	return "the runner repository's run " + strings.Join(others, ", ") + " overlapped it"
}

// liveStart is when a live suite's time starts, and from what: a release
// check's creation, or else the home repository's run that built the build
// (#204's design, Measuring a run against its budget). ok is false, logged,
// when neither can be read.
func (r *Run) liveStart(ctx context.Context, c Check) (start time.Time, from string, ok bool) {
	if c.ID != 0 {
		tok, err := r.checksToken(ctx)
		var chk struct {
			Name      string    `json:"name"`
			StartedAt time.Time `json:"started_at"`
		}
		if err == nil {
			err = r.API.Do(ctx, "token "+tok, http.MethodGet, fmt.Sprintf("/repos/%s/check-runs/%d", r.Config.HomeRepo, c.ID), nil, &chk)
		}
		switch {
		case err != nil:
			r.logf("couldn't read the %s check (%d): %v", c.Suite, c.ID, err)
		case strings.HasPrefix(chk.Name, "adp-release-") && !chk.StartedAt.IsZero():
			return chk.StartedAt, "from the release check's creation", true
		}
	}
	_, name, _ := strings.Cut(r.Config.HomeRepo, "/")
	tok, err := r.API.Token(ctx, r.Config.DispatchApp, r.Config.homeInstallation(), []string{name}, map[string]string{"actions": "read"})
	var run struct {
		RunStartedAt time.Time `json:"run_started_at"`
	}
	if err == nil {
		err = r.API.Do(ctx, "token "+tok, http.MethodGet, fmt.Sprintf("/repos/%s/actions/runs/%s", r.Config.HomeRepo, r.BuildRun), nil, &run)
	}
	if err != nil || run.RunStartedAt.IsZero() {
		r.logf("couldn't read when the home repository's run %s started: %v", r.BuildRun, err)
		return time.Time{}, "", false
	}
	return run.RunStartedAt, "from the home repository's run's start to the check's completion", true
}
