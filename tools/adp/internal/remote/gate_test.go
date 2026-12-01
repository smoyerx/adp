package remote

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

const gateRepo = "home-owner/home"

// onCommits answers the listing of the default branch's history from sha
// with list, each given as "sha" or "sha:parent1,parent2".
func onCommits(f *fakeGitHub, from string, list ...string) {
	var out []any
	for _, c := range list {
		sha, ps, _ := strings.Cut(c, ":")
		parents := []any{}
		for _, p := range strings.Split(ps, ",") {
			if p != "" {
				parents = append(parents, map[string]any{"sha": p})
			}
		}
		out = append(out, map[string]any{"sha": sha, "parents": parents})
	}
	f.on("GET /repos/"+gateRepo+"/commits?per_page=100&sha="+from, 200, out)
}

// contractRun is an adp-contract check run as GET .../check-runs lists it.
func contractRun(id int, status, conclusion string) map[string]any {
	return map[string]any{"id": id, "name": "adp-contract", "status": status, "conclusion": conclusion,
		"html_url": fmt.Sprintf("https://github.com/%s/runs/%d", gateRepo, id)}
}

// onChecks answers the completed adp-contract checks of sha with checks.
func onChecks(f *fakeGitHub, sha string, checks ...map[string]any) {
	if checks == nil {
		checks = []map[string]any{}
	}
	f.on("GET /repos/"+gateRepo+"/commits/"+sha+"/check-runs?check_name=adp-contract&filter=all&per_page=100&status=completed",
		200, map[string]any{"total_count": len(checks), "check_runs": checks})
}

// onIssues answers the first page of open issues with issues, each a
// title, or "pr:<title>" for a PR.
func onIssues(f *fakeGitHub, titles ...string) {
	out := []any{}
	for i, t := range titles {
		is := map[string]any{"number": 300 + i, "title": t, "html_url": fmt.Sprintf("https://github.com/%s/issues/%d", gateRepo, 300+i)}
		if pr, ok := strings.CutPrefix(t, "pr:"); ok {
			is["title"] = pr
			is["pull_request"] = map[string]any{"url": "x"}
		}
		out = append(out, is)
	}
	f.on("GET /repos/"+gateRepo+"/issues?page=1&per_page=100&state=open", 200, out)
}

// gateBase is the spec's base state: main's head h3 merges a branch whose
// commit b1 isn't on the first-parent history, and h2 has a passed
// contract run. No issue is open.
func gateBase(f *fakeGitHub) {
	f.on("GET /repos/"+gateRepo, 200, map[string]any{"default_branch": "main"})
	onCommits(f, "main", "h3:h2,b1", "b1:h2", "h2:h1", "h1")
	onChecks(f, "h3")
	onChecks(f, "h2", contractRun(20, "completed", "success"))
	onChecks(f, "h1", contractRun(10, "completed", "failure"))
	onIssues(f)
	f.on("POST /repos/"+gateRepo+"/check-runs", 201, map[string]any{"id": 1})
}

// runGate runs the gate and gives its verdict and the check it posted.
func runGate(t *testing.T, f *fakeGitHub) (Verdict, map[string]any) {
	t.Helper()
	v := Gate(ctx, f.api(), "token t", gateRepo)
	if err := PostGate(ctx, f.api(), "token t", gateRepo, "tagged", v); err != nil {
		t.Fatalf("PostGate: %v", err)
	}
	posts := f.requests("POST /repos/" + gateRepo + "/check-runs")
	if len(posts) != 1 {
		t.Fatalf("%d checks posted, want 1", len(posts))
	}
	var c map[string]any
	if err := json.Unmarshal([]byte(posts[0].Body), &c); err != nil {
		t.Fatal(err)
	}
	if c["name"] != "adp-release-contract" || c["head_sha"] != "tagged" || c["status"] != "completed" {
		t.Errorf("posted %v, want adp-release-contract on tagged, completed", c)
	}
	return v, c
}

func wantConclusion(t *testing.T, c map[string]any, want string) (title, summary string) {
	t.Helper()
	if c["conclusion"] != want {
		t.Errorf("conclusion %v, want %s", c["conclusion"], want)
	}
	out, _ := c["output"].(map[string]any)
	title, _ = out["title"].(string)
	summary, _ = out["summary"].(string)
	return title, summary
}

// The base state passes, reading the first-parent history past a head with
// no result, and never a merged branch's commit.
func TestGatePassesOnLatestResult(t *testing.T) {
	f := newFakeGitHub(t)
	gateBase(f)
	onChecks(f, "b1", contractRun(30, "completed", "failure"))
	v, c := runGate(t, f)
	if !v.Passed {
		t.Errorf("verdict %+v, want passed", v)
	}
	_, summary := wantConclusion(t, c, "success")
	if !strings.Contains(summary, "runs/20") {
		t.Errorf("summary %q doesn't link the check it read, 20", summary)
	}
	if len(f.requests("GET /repos/"+gateRepo+"/commits/b1/")) != 0 {
		t.Error("the gate read a merged branch's commit, b1")
	}
}

// G2: the latest contract run on the default branch failed, so the gate
// fails, saying so.
func TestG2LatestContractFailed(t *testing.T) {
	f := newFakeGitHub(t)
	gateBase(f)
	onChecks(f, "h3", contractRun(40, "completed", "failure"))
	v, c := runGate(t, f)
	if v.Passed {
		t.Error("the gate passed on a failed contract result")
	}
	title, summary := wantConclusion(t, c, "failure")
	if !strings.Contains(title, "contract suite's latest result failed") || !strings.Contains(summary, "runs/40") {
		t.Errorf("title %q, summary %q: want the failed result, check 40", title, summary)
	}
}

// G3: an open "Scheduled contract run failed" issue fails the gate, which
// names it.
func TestG3AlertIssueOpen(t *testing.T) {
	f := newFakeGitHub(t)
	gateBase(f)
	onIssues(f, "Something else", ContractAlertTitle)
	v, c := runGate(t, f)
	if v.Passed {
		t.Error("the gate passed with the alert issue open")
	}
	title, summary := wantConclusion(t, c, "failure")
	if !strings.Contains(title, ContractAlertTitle) || !strings.Contains(summary, "#301") {
		t.Errorf("title %q, summary %q: want the open issue, #301", title, summary)
	}
}

// G4: the latest scheduled run failed, a later on-demand run on the then
// head passed, and the alert issue is closed: the condition holds. A
// passed run again on one commit is that commit's latest result too.
func TestG4OnDemandAfterFailedScheduled(t *testing.T) {
	f := newFakeGitHub(t)
	gateBase(f)
	onChecks(f, "h3", contractRun(50, "completed", "success"))
	onChecks(f, "h2", contractRun(20, "completed", "failure"))
	if v, _ := runGate(t, f); !v.Passed {
		t.Errorf("verdict %+v, want passed", v)
	}

	f = newFakeGitHub(t)
	gateBase(f)
	onChecks(f, "h3", contractRun(41, "completed", "failure"), contractRun(52, "completed", "success"))
	if v, _ := runGate(t, f); !v.Passed {
		t.Errorf("rerun on one commit: verdict %+v, want passed", v)
	}
}

// G5: an open over-budget issue plays no part.
func TestG5OverBudgetIssueIgnored(t *testing.T) {
	f := newFakeGitHub(t)
	gateBase(f)
	onIssues(f, "adp-contract over its run budget", "pr:"+ContractAlertTitle)
	v, c := runGate(t, f)
	if !v.Passed {
		t.Errorf("verdict %+v, want passed", v)
	}
	wantConclusion(t, c, "success")
}

// No result in 100 first-parent commits fails, saying to run the suite on
// demand. The history spans two listings.
func TestGateNoResult(t *testing.T) {
	f := newFakeGitHub(t)
	gateBase(f)
	var first, second []string
	for i := range 120 {
		c := fmt.Sprintf("c%d:c%d", i, i+1)
		if i < 60 {
			first = append(first, c)
		} else {
			second = append(second, c)
		}
		onChecks(f, fmt.Sprintf("c%d", i))
	}
	onCommits(f, "main", first...)
	onCommits(f, "c60", second...)
	v, c := runGate(t, f)
	if v.Passed {
		t.Error("the gate passed with no contract result")
	}
	_, summary := wantConclusion(t, c, "failure")
	if !strings.Contains(summary, "on demand") {
		t.Errorf("summary %q doesn't say to run the suite on demand", summary)
	}
	if n := len(f.requests("GET /repos/" + gateRepo + "/commits/c")); n != 100 {
		t.Errorf("read the checks of %d commits, want 100", n)
	}
}

// A read GitHub refuses fails the gate, naming what couldn't be read.
func TestGateReadFails(t *testing.T) {
	f := newFakeGitHub(t)
	gateBase(f)
	f.on("GET /repos/"+gateRepo+"/issues?page=1&per_page=100&state=open", 500, `{"message":"boom"}`)
	v, c := runGate(t, f)
	if v.Passed {
		t.Error("the gate passed when reading the issues failed")
	}
	if _, summary := wantConclusion(t, c, "failure"); !strings.Contains(summary, "open issues") {
		t.Errorf("summary %q doesn't name the read that failed", summary)
	}
}
