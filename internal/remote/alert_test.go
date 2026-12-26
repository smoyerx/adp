package remote

import (
	"encoding/json"
	"strings"
	"testing"
)

const alertRepo = "home-owner/home"

// overSummary is a check's summary as completeCheck writes it, over budget.
const overSummary = "All tests passed.\n\n### Run budget\n\n| | Measured | Budget |\n|---|---|---|\n" +
	"| Time | 12m3s | 10m0s |\n| REST | 100 of 5000 (2.0%) | 25% |\n| GraphQL | 150 of 5000 (3.0%) | 25% |\n\n" +
	"Over budget: time. Going over never fails a run."

// alertEvent is a completed check_run event for check on sha, titled title.
func alertEvent(check, sha, title string) AlertEvent {
	ev, err := ParseAlertEvent([]byte(`{
		"check_run": {"name": "` + check + `", "head_sha": "` + sha + `",
			"html_url": "https://github.com/` + alertRepo + `/runs/7",
			"output": {"title": "` + title + `", "summary": ` + mustJSON(overSummary) + `}},
		"repository": {"default_branch": "main"}}`))
	if err != nil {
		panic(err)
	}
	return ev
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// alertBase answers as a home repository whose default branch's head is
// h1, with the open issues given, each a title or "pr:<title>".
func alertBase(f *fakeGitHub, issues ...string) {
	f.on("GET /repos/"+alertRepo+"/commits/main", 200, map[string]any{"sha": "h1"})
	onIssues(f, issues...)
	f.on("POST /repos/"+alertRepo+"/issues", 201, map[string]any{"number": 400})
	f.on("POST /repos/"+alertRepo+"/issues/301/comments", 201, map[string]any{"id": 1})
	f.on("POST /repos/"+alertRepo+"/issues/300/comments", 201, map[string]any{"id": 1})
}

func runAlert(t *testing.T, f *fakeGitHub, ev AlertEvent) string {
	t.Helper()
	did, err := Alert(ctx, f.api(), "token t", alertRepo, ev)
	if err != nil {
		t.Fatalf("Alert: %v", err)
	}
	return did
}

func issueWrites(f *fakeGitHub) []fakeRequest {
	return f.requests("POST /repos/" + alertRepo + "/issues")
}

// W2: a run of the default branch's head over budget opens an issue with
// the run, the suite, the measures and the budget, whatever its conclusion.
func TestW2OverBudgetOpensIssue(t *testing.T) {
	for _, title := range []string{"Passed, over budget", "Failed: test failure, over budget"} {
		f := newFakeGitHub(t)
		alertBase(f, "Something else")
		runAlert(t, f, alertEvent("adp-contract", "h1", title))
		posts := issueWrites(f)
		if len(posts) != 1 || posts[0].Path != "/repos/"+alertRepo+"/issues" {
			t.Fatalf("%s: issue writes %v, want one new issue", title, posts)
		}
		var is map[string]string
		if err := json.Unmarshal([]byte(posts[0].Body), &is); err != nil {
			t.Fatal(err)
		}
		if is["title"] != "adp-contract over its run budget" {
			t.Errorf("title %q", is["title"])
		}
		for _, want := range []string{"runs/7", "h1", "contract", "| Time | 12m3s | 10m0s |", "Over budget: time"} {
			if !strings.Contains(is["body"], want) {
				t.Errorf("%s: body %q lacks %q", title, is["body"], want)
			}
		}
	}
}

// W3: with the over-budget issue open, another overrun comments on it,
// and a PR of that title is no issue.
func TestW3OverBudgetCommentsOnOpenIssue(t *testing.T) {
	f := newFakeGitHub(t)
	alertBase(f, "pr:adp-live over its run budget", "adp-live over its run budget")
	runAlert(t, f, alertEvent("adp-live", "h1", "Passed, over budget"))
	posts := issueWrites(f)
	if len(posts) != 1 || posts[0].Path != "/repos/"+alertRepo+"/issues/301/comments" {
		t.Fatalf("issue writes %v, want one comment on #301", posts)
	}
	if !strings.Contains(posts[0].Body, "runs/7") {
		t.Errorf("comment %q doesn't link the check", posts[0].Body)
	}
}

// W4: a run for a commit that's no longer the head, as a PR's run always
// is, raises nothing; nor does a check within budget. A release run
// raises the alert whatever the head.
func TestW4NoAlertOffHead(t *testing.T) {
	for _, c := range []struct{ check, sha, title string }{
		{"adp-contract", "old", "Passed, over budget"},
		{"adp-live", "pr-head", "Failed: test failure, over budget"},
		{"adp-live", "h1", "Passed"},
		{"adp-release-contract", "h1", "Failed: no contract result, over budget"},
	} {
		f := newFakeGitHub(t)
		alertBase(f)
		runAlert(t, f, alertEvent(c.check, c.sha, c.title))
		if posts := issueWrites(f); len(posts) != 0 {
			t.Errorf("%+v: issue writes %v, want none", c, posts)
		}
	}

	f := newFakeGitHub(t)
	alertBase(f)
	runAlert(t, f, alertEvent("adp-release-live", "tagged", "Passed, over budget"))
	if posts := issueWrites(f); len(posts) != 1 || !strings.Contains(posts[0].Body, "adp-release-live over its run budget") {
		t.Errorf("release run: issue writes %v, want a new adp-release-live issue", posts)
	}
}
