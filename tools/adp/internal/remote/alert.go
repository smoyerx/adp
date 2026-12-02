package remote

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// alertChecks are the checks whose overrun raises the over-budget alert
// (#204's spec §2.3): every check a remote run completes with a measure.
var alertChecks = map[string]bool{"adp-live": true, "adp-contract": true, "adp-release-live": true}

// AlertEvent is the part of a completed check_run event the over-budget
// alert reads.
type AlertEvent struct {
	Check, SHA, URL, Title, Summary string
	DefaultBranch                   string
}

// ParseAlertEvent reads an AlertEvent from a check_run event's payload, as
// GITHUB_EVENT_PATH holds it.
func ParseAlertEvent(data []byte) (AlertEvent, error) {
	var ev struct {
		CheckRun struct {
			Name    string `json:"name"`
			HeadSHA string `json:"head_sha"`
			HTMLURL string `json:"html_url"`
			Output  struct {
				Title   string `json:"title"`
				Summary string `json:"summary"`
			} `json:"output"`
		} `json:"check_run"`
		Repository struct {
			DefaultBranch string `json:"default_branch"`
		} `json:"repository"`
	}
	if err := json.Unmarshal(data, &ev); err != nil {
		return AlertEvent{}, fmt.Errorf("reading the check_run event: %w", err)
	}
	c := ev.CheckRun
	if c.Name == "" || c.HeadSHA == "" || ev.Repository.DefaultBranch == "" {
		return AlertEvent{}, fmt.Errorf("the event isn't a check_run event: no check, commit or default branch")
	}
	return AlertEvent{Check: c.Name, SHA: c.HeadSHA, URL: c.HTMLURL, Title: c.Output.Title,
		Summary: c.Output.Summary, DefaultBranch: ev.Repository.DefaultBranch}, nil
}

// AlertTitle is the title of check's over-budget issue, such as
// "adp-contract over its run budget".
func AlertTitle(check string) string { return check + " over its run budget" }

// Alert raises the over-budget alert for ev in the home repository repo,
// with auth (#204's design, The over-budget alert), and says what it did.
// It acts only on a remote run's check whose title ends in OverBudget, and,
// unless the check is a release run's, only when the check's commit is the
// default branch's head (W4). It opens the issue AlertTitle names, or
// comments on it if one with exactly that title is open (W2, W3).
func Alert(ctx context.Context, api *API, auth, repo string, ev AlertEvent) (string, error) {
	if !alertChecks[ev.Check] || !strings.HasSuffix(ev.Title, OverBudget) {
		return fmt.Sprintf("%s on %s, %q, isn't a remote run over budget: no alert", ev.Check, ev.SHA, ev.Title), nil
	}
	if !strings.HasPrefix(ev.Check, "adp-release-") {
		var head struct {
			SHA string `json:"sha"`
		}
		if err := api.Do(ctx, auth, http.MethodGet, "/repos/"+repo+"/commits/"+ev.DefaultBranch, nil, &head); err != nil {
			return "", fmt.Errorf("reading %s's head: %w", ev.DefaultBranch, err)
		}
		if head.SHA != ev.SHA {
			return fmt.Sprintf("%s went over budget on %s, not %s's head %s: no alert", ev.Check, ev.SHA, ev.DefaultBranch, head.SHA), nil
		}
	}
	title := AlertTitle(ev.Check)
	body := alertBody(ev)
	open, err := openIssue(ctx, api, auth, repo, title)
	if err != nil {
		return "", fmt.Errorf("reading the open issues: %w", err)
	}
	if open != nil {
		path := fmt.Sprintf("/repos/%s/issues/%d/comments", repo, open.Number)
		if err := api.Do(ctx, auth, http.MethodPost, path, map[string]string{"body": body}, nil); err != nil {
			return "", fmt.Errorf("commenting on #%d: %w", open.Number, err)
		}
		return fmt.Sprintf("Commented on #%d, %q", open.Number, title), nil
	}
	var made struct {
		Number int `json:"number"`
	}
	if err := api.Do(ctx, auth, http.MethodPost, "/repos/"+repo+"/issues",
		map[string]string{"title": title, "body": body}, &made); err != nil {
		return "", fmt.Errorf("opening %q: %w", title, err)
	}
	return fmt.Sprintf("Opened #%d, %q", made.Number, title), nil
}

// alertBody gives the run, the suite, and the measures against the budget,
// from the check's summary: its Run budget section, or the whole summary
// if that has none.
func alertBody(ev AlertEvent) string {
	measures := ev.Summary
	if i := strings.Index(measures, "### Run budget"); i >= 0 {
		measures = measures[i:]
	}
	suite := strings.TrimPrefix(strings.TrimPrefix(ev.Check, "adp-release-"), "adp-")
	return fmt.Sprintf("The %s suite's run went over its run budget: `%s` on %s, %s, titled %q.\n\n%s\n\n"+
		"Going over never fails a run. Close this issue once the creep is dealt with, or the budget is changed "+
		"(`cmd/adp-remote/README.md`, Run budgets).", suite, ev.Check, ev.SHA, ev.URL, ev.Title, measures)
}
