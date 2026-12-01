package remote

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"
)

// QueuePoll and MaxQueueWait are how often a run that can't start yet checks
// again, and for how long in all, for quota and for the cap, before it
// fails as an infrastructure failure (#204's design, Waiting for quota).
const (
	QueuePoll    = 30 * time.Second
	MaxQueueWait = 70 * time.Minute
)

func (r *Run) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

func (r *Run) sleep(ctx context.Context, d time.Duration) error {
	if r.Sleep != nil {
		return r.Sleep(ctx, d)
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// orgToken mints the Organization token.
func (r *Run) orgToken(ctx context.Context) (string, error) {
	tok, err := r.API.Token(ctx, r.Config.RunnerApp, r.Config.orgInstallation(), nil, map[string]string{"administration": "write", "metadata": "read"})
	if err != nil {
		return "", fmt.Errorf("minting the Organization token: %w", err)
	}
	return tok, nil
}

// repos lists every repository of the test organization, page by page.
func (r *Run) repos(ctx context.Context, orgTok string) ([]Repo, error) {
	const perPage = 100
	var out []Repo
	for page := 1; ; page++ {
		var got []struct {
			Name      string
			Topics    []string
			CreatedAt time.Time `json:"created_at"`
		}
		path := fmt.Sprintf("/orgs/%s/repos?type=all&per_page=%d&page=%d", r.Config.Org, perPage, page)
		if err := r.API.Do(ctx, "token "+orgTok, http.MethodGet, path, nil, &got); err != nil {
			return nil, fmt.Errorf("listing %s's repositories: %w", r.Config.Org, err)
		}
		for _, g := range got {
			out = append(out, Repo{Name: g.Name, Topics: g.Topics, CreatedAt: g.CreatedAt})
		}
		if len(got) < perPage {
			return out, nil
		}
	}
}

// need is the quota a run of the run's suites needs to start, of l: the
// sum of their budgets' shares, from share, of l's limit.
func (r *Run) need(l limit, share func(Budget) float64) int {
	var f float64
	for _, c := range r.Checks {
		f += share(Budgets[c.Suite])
	}
	return int(math.Round(f * float64(l.Limit)))
}

// waitToStart waits until what's left of the runner App installation's
// quota, REST and GraphQL, covers the run's budget, and the cap on
// concurrent runs has room (R7, Q1). Short of quota, it says in each check
// that it's waiting, and until when, and waits until the reset; for the
// cap, it polls every QueuePoll. It waits at most MaxQueueWait in all. The
// cap is soft: two runs starting together may both see room.
func (r *Run) waitToStart(ctx context.Context) error {
	orgTok, err := r.orgToken(ctx)
	if err != nil {
		return err
	}
	r.orgTok = orgTok
	start := r.now()
	var said string
	var forCap bool
	for {
		l, err := r.rateLimits(ctx, orgTok)
		if err != nil {
			return err
		}
		var short []string
		var until time.Time
		for _, q := range []struct {
			name  string
			l     limit
			share func(Budget) float64
		}{
			{"REST", l.Core, func(b Budget) float64 { return b.Core }},
			{"GraphQL", l.GraphQL, func(b Budget) float64 { return b.GraphQL }},
		} {
			if need := r.need(q.l, q.share); q.l.Remaining < need {
				short = append(short, fmt.Sprintf("%d %s left, and the run needs %d", q.l.Remaining, q.name, need))
				if reset := time.Unix(q.l.Reset, 0); reset.After(until) {
					until = reset
				}
			}
		}
		var why string
		wait := QueuePoll
		if len(short) > 0 {
			why = "quota: " + strings.Join(short, "; ") + ", on the runner App's installation"
			msg := "Waiting for quota until " + until.UTC().Format("15:04:05 UTC")
			if msg != said {
				for _, c := range r.Checks {
					r.updateCheck(ctx, c, map[string]any{"status": "in_progress",
						"output": map[string]string{"title": msg, "summary": msg + ": " + why + "."}})
				}
				said = msg
			}
			r.waitedForQuota = until
			if w := until.Sub(r.now()) + time.Second; w > wait {
				wait = w
			}
		} else {
			repos, err := r.repos(ctx, orgTok)
			if err != nil {
				return err
			}
			if !CapReached(repos, r.now()) {
				r.waitedFor = waitedFor(r.waitedForQuota, forCap)
				return nil
			}
			forCap = true
			why = fmt.Sprintf("the cap on concurrent runs: %d runs are in progress in %s", MaxRuns, r.Config.Org)
		}
		left := MaxQueueWait - r.now().Sub(start)
		if left <= 0 {
			return fmt.Errorf("waited %v for %s", MaxQueueWait, why)
		}
		r.logf("waiting for %s", why)
		if err := r.sleep(ctx, min(wait, left)); err != nil {
			return err
		}
	}
}

// waitedFor says what a run waited for before it started; "" for nothing.
func waitedFor(quotaUntil time.Time, forCap bool) string {
	var out []string
	if !quotaUntil.IsZero() {
		out = append(out, "for quota until "+quotaUntil.UTC().Format("15:04:05 UTC"))
	}
	if forCap {
		out = append(out, "for the cap on concurrent runs")
	}
	return strings.Join(out, " and ")
}

// Sweep deletes every repository of the test organization that a failed or
// interrupted run left behind: each one SweepSelect selects, marked and past
// AgeLimit (R3, R4). It never deletes one without the mark.
func (r *Run) Sweep(ctx context.Context) error {
	orgTok, err := r.orgToken(ctx)
	if err != nil {
		return err
	}
	repos, err := r.repos(ctx, orgTok)
	if err != nil {
		return err
	}
	var errs []error
	n := 0
	for _, repo := range repos {
		switch {
		case SweepSelect(repo, r.now()):
			if err := r.API.Do(ctx, "token "+orgTok, http.MethodDelete, "/repos/"+r.Config.Org+"/"+repo.Name, nil, nil); err != nil {
				errs = append(errs, err)
				continue
			}
			n++
			r.logf("deleted %s/%s, created %s", r.Config.Org, repo.Name, repo.CreatedAt.Format(time.RFC3339))
		case Marked(repo):
			r.logf("left %s/%s, created %s: younger than %v, so its run may be in progress", r.Config.Org, repo.Name, repo.CreatedAt.Format(time.RFC3339), AgeLimit)
		}
	}
	r.logf("the sweep deleted %d of %s's %d repositories", n, r.Config.Org, len(repos))
	return errors.Join(errs...)
}
