package remote

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// ContractAlertTitle is the title of the issue adp-remote.yml's alert job
// opens when a contract run of the default branch's head fails.
const ContractAlertTitle = "Scheduled contract run failed"

// GateCheck is the release gate's verdict check (ADR
// 204-release-gate-reads-contract-result).
const GateCheck = "adp-release-contract"

// GateDepth is how many commits of the default branch's first-parent
// history the gate reads for a contract result.
const GateDepth = 100

// Verdict is the release gate's verdict on the contract suite: its check's
// conclusion, title and summary.
type Verdict struct {
	Passed         bool
	Title, Summary string
}

// clearHint says how a maintainer clears a failed verdict.
const clearHint = "To clear it, fix the cause, run the contract suite on demand on the default branch's head " +
	"(`gh workflow run adp-remote.yml -f commit=<full sha> -f suites=contract`), close any open " +
	"\"" + ContractAlertTitle + "\" issue, then tag the release again (`tools/adp/CLAUDE.md`, Cutting a release)."

// Gate decides the release gate's contract condition, from the home
// repository repo, read with auth (#204's spec §2.5, conditions 3 and 4):
// the contract suite's latest result on the default branch passed, and no
// ContractAlertTitle issue is open. The latest result is the latest
// completed adp-contract check on the newest commit of the default branch's
// first-parent history, within GateDepth commits, that has one. A read
// that fails is a failed verdict, naming it.
func Gate(ctx context.Context, api *API, auth, repo string) Verdict {
	fail := func(title, format string, a ...any) Verdict {
		return Verdict{Title: "Failed: " + title, Summary: fmt.Sprintf(format, a...) + "\n\n" + clearHint}
	}
	branch, check, err := latestContract(ctx, api, auth, repo)
	if err != nil {
		return fail("couldn't read the contract suite's latest result", "%v", err)
	}
	alert, err := openIssue(ctx, api, auth, repo, ContractAlertTitle)
	if err != nil {
		return fail("couldn't read the open issues", "Reading the open issues: %v", err)
	}
	var failed, why []string
	if check == nil {
		failed = append(failed, "no contract result")
		why = append(why, fmt.Sprintf("No `adp-contract` check completed on the last %d commits of `%s`'s first-parent history. Run the contract suite on demand on the head.", GateDepth, branch))
	} else if check.Conclusion != "success" {
		failed = append(failed, "the contract suite's latest result failed")
		why = append(why, fmt.Sprintf("The contract suite's latest result on `%s`, %s on %s, concluded %q.", branch, check.HTMLURL, check.sha, check.Conclusion))
	}
	if alert != nil {
		failed = append(failed, fmt.Sprintf("%q is open", ContractAlertTitle))
		why = append(why, fmt.Sprintf("The issue #%d, %q, is open: %s", alert.Number, alert.Title, alert.HTMLURL))
	}
	if len(failed) > 0 {
		return fail(strings.Join(failed, "; "), "%s", strings.Join(why, "\n\n"))
	}
	return Verdict{Passed: true, Title: "Passed", Summary: fmt.Sprintf(
		"The contract suite's latest result on `%s`, %s on %s, passed, and no %q issue is open.",
		branch, check.HTMLURL, check.sha, ContractAlertTitle)}
}

// PostGate posts v as the completed GateCheck on commit.
func PostGate(ctx context.Context, api *API, auth, repo, commit string, v Verdict) error {
	conclusion := "failure"
	if v.Passed {
		conclusion = "success"
	}
	in := map[string]any{"name": GateCheck, "head_sha": commit, "status": "completed", "conclusion": conclusion,
		"output": map[string]string{"title": v.Title, "summary": v.Summary}}
	if err := api.Do(ctx, auth, http.MethodPost, "/repos/"+repo+"/check-runs", in, nil); err != nil {
		return fmt.Errorf("posting %s on %s: %w", GateCheck, commit, err)
	}
	return nil
}

type contractCheck struct {
	ID         int64  `json:"id"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	HTMLURL    string `json:"html_url"`
	sha        string
}

// latestContract gives the default branch's name and its latest contract
// result, nil if none is within GateDepth commits.
func latestContract(ctx context.Context, api *API, auth, repo string) (string, *contractCheck, error) {
	var r struct {
		DefaultBranch string `json:"default_branch"`
	}
	if err := api.Do(ctx, auth, http.MethodGet, "/repos/"+repo, nil, &r); err != nil {
		return "", nil, fmt.Errorf("reading %s's default branch: %w", repo, err)
	}
	branch := r.DefaultBranch
	parent := map[string]string{} // each listed commit's first parent, "" for none
	head, err := listCommits(ctx, api, auth, repo, branch, parent)
	if err != nil {
		return branch, nil, err
	}
	next := head
	for n := 0; n < GateDepth && next != ""; n++ {
		if _, ok := parent[next]; !ok {
			// The first parent is past the listing: list again from it.
			if _, err := listCommits(ctx, api, auth, repo, next, parent); err != nil {
				return branch, nil, err
			}
			if _, ok := parent[next]; !ok {
				return branch, nil, fmt.Errorf("reading %s's history: commit %s wasn't listed", branch, next)
			}
		}
		c, err := completedContract(ctx, api, auth, repo, next)
		if err != nil {
			return branch, nil, err
		}
		if c != nil {
			return branch, c, nil
		}
		next = parent[next]
	}
	return branch, nil, nil
}

// listCommits lists one page of history from ref, newest first, adding
// each commit's first parent to parent, and gives the first commit's sha.
func listCommits(ctx context.Context, api *API, auth, repo, ref string, parent map[string]string) (string, error) {
	var got []struct {
		SHA     string `json:"sha"`
		Parents []struct {
			SHA string `json:"sha"`
		} `json:"parents"`
	}
	q := url.Values{"sha": {ref}, "per_page": {"100"}}
	if err := api.Do(ctx, auth, http.MethodGet, "/repos/"+repo+"/commits?"+q.Encode(), nil, &got); err != nil {
		return "", fmt.Errorf("listing %s's history from %s: %w", repo, ref, err)
	}
	if len(got) == 0 {
		return "", fmt.Errorf("listing %s's history from %s: no commits", repo, ref)
	}
	for _, c := range got {
		p := ""
		if len(c.Parents) > 0 {
			p = c.Parents[0].SHA
		}
		parent[c.SHA] = p
	}
	return got[0].SHA, nil
}

// completedContract gives the latest completed adp-contract check on sha,
// the one with the highest id, or nil if it has none.
func completedContract(ctx context.Context, api *API, auth, repo, sha string) (*contractCheck, error) {
	var got struct {
		CheckRuns []contractCheck `json:"check_runs"`
	}
	q := url.Values{"check_name": {"adp-contract"}, "status": {"completed"}, "filter": {"all"}, "per_page": {"100"}}
	if err := api.Do(ctx, auth, http.MethodGet, "/repos/"+repo+"/commits/"+sha+"/check-runs?"+q.Encode(), nil, &got); err != nil {
		return nil, fmt.Errorf("reading the adp-contract checks of %s: %w", sha, err)
	}
	var latest *contractCheck
	for i, c := range got.CheckRuns {
		if c.Status == "completed" && (latest == nil || c.ID > latest.ID) {
			latest = &got.CheckRuns[i]
		}
	}
	if latest != nil {
		latest.sha = sha
	}
	return latest, nil
}

type openIssueJSON struct {
	Number      int    `json:"number"`
	Title       string `json:"title"`
	HTMLURL     string `json:"html_url"`
	PullRequest any    `json:"pull_request"`
}

// openIssue gives the open issue, not a PR, titled exactly title, or nil.
func openIssue(ctx context.Context, api *API, auth, repo, title string) (*openIssueJSON, error) {
	const perPage = 100
	for page := 1; ; page++ {
		var got []openIssueJSON
		q := url.Values{"state": {"open"}, "per_page": {fmt.Sprint(perPage)}, "page": {fmt.Sprint(page)}}
		if err := api.Do(ctx, auth, http.MethodGet, "/repos/"+repo+"/issues?"+q.Encode(), nil, &got); err != nil {
			return nil, err
		}
		for i, is := range got {
			if is.PullRequest == nil && is.Title == title {
				return &got[i], nil
			}
		}
		if len(got) < perPage {
			return nil, nil
		}
	}
}
