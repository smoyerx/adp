package remote

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"
)

// RequestBudget is how many requests must be left on the runner App's
// installation for a run to start (#51's spec §2.9).
const RequestBudget = 1500

// QueuePoll and MaxQueueWait are how often a run that can't start yet checks
// again, and for how long, before it fails as an infrastructure failure.
const (
	QueuePoll    = 30 * time.Second
	MaxQueueWait = 30 * time.Minute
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

// remaining is how many requests are left on the runner App's installation
// this hour. GET /rate_limit doesn't count against it.
func (r *Run) remaining(ctx context.Context, orgTok string) (int, error) {
	var got struct {
		Resources struct {
			Core struct{ Remaining int }
		}
	}
	if err := r.API.Do(ctx, "token "+orgTok, http.MethodGet, "/rate_limit", nil, &got); err != nil {
		return 0, fmt.Errorf("reading the runner App's rate limit: %w", err)
	}
	return got.Resources.Core.Remaining, nil
}

// waitToStart waits, polling every QueuePoll for up to MaxQueueWait, until
// at least RequestBudget requests are left on the runner App's installation
// and the cap on concurrent runs has room (R7). The cap is soft: two runs
// starting together may both see room.
func (r *Run) waitToStart(ctx context.Context) error {
	orgTok, err := r.orgToken(ctx)
	if err != nil {
		return err
	}
	start := r.now()
	for {
		left, err := r.remaining(ctx, orgTok)
		if err != nil {
			return err
		}
		var why string
		if left < RequestBudget {
			why = fmt.Sprintf("the rate-limit budget: %d requests left on the runner App's installation, and a run needs %d", left, RequestBudget)
		} else {
			repos, err := r.repos(ctx, orgTok)
			if err != nil {
				return err
			}
			if !CapReached(repos, r.now()) {
				return nil
			}
			why = fmt.Sprintf("the cap on concurrent runs: %d runs are in progress in %s", MaxRuns, r.Config.Org)
		}
		if r.now().Sub(start) >= MaxQueueWait {
			return fmt.Errorf("waited %v for %s", MaxQueueWait, why)
		}
		r.logf("waiting for %s", why)
		if err := r.sleep(ctx, QueuePoll); err != nil {
			return err
		}
	}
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
