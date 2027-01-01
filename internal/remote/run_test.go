package remote

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// fakeCommands stands in for git, adp install and go test.
type fakeCommands struct {
	pushed  []string          // the first commit's files' paths
	links   map[string]string // the first commit's symbolic links, by path, to their targets
	commits []pushedCommit
	remote  string
	bin     string              // the adp that installed the skills; "" if none did
	env     []string            // the last suite's environment
	envs    map[string][]string // each suite's environment
	suites  []string            // the suites run, in order
	outcome Outcome
	pushErr error
	advance func(suite string) // called as each suite runs, such as to move a clock; nil for none
}

// pushedCommit is one Push, with its files' paths.
type pushedCommit struct {
	Base, Branch string
	Files        []string
}

func (c *fakeCommands) Push(_ context.Context, remote, token string, commit Commit) error {
	c.remote = remote
	pc := pushedCommit{Base: commit.Base, Branch: commit.Branch}
	links := map[string]string{}
	fs.WalkDir(commit.Files, ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			pc.Files = append(pc.Files, p)
		}
		if err == nil && d.Type()&fs.ModeSymlink != 0 {
			links[p], _ = fs.ReadLink(commit.Files, p)
		}
		return nil
	})
	if len(c.commits) == 0 {
		c.pushed, c.links = pc.Files, links
	}
	c.commits = append(c.commits, pc)
	return c.pushErr
}

// Install writes one skill, adp-x, and its link, as adp install --claude
// would.
func (c *fakeCommands) Install(_ context.Context, bin, dir string) error {
	c.bin = bin
	skill := filepath.Join(dir, ".agents", "skills", "adp-x")
	links := filepath.Join(dir, ".claude", "skills")
	if err := os.MkdirAll(skill, 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(links, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(skill, "SKILL.md"), []byte("skill"), 0o644); err != nil {
		return err
	}
	return os.Symlink("../../.agents/skills/adp-x", filepath.Join(links, "adp-x"))
}

func (c *fakeCommands) Suite(_ context.Context, _, suite string, env []string) Outcome {
	c.env = env
	if c.envs == nil {
		c.envs = map[string][]string{}
	}
	c.envs[suite] = env
	c.suites = append(c.suites, suite)
	if c.advance != nil {
		c.advance(suite)
	}
	return c.outcome
}

// throwawayRoutes answers the writes a run makes in the throwaway
// repository adp-run-900-1, and the download of its build.
func throwawayRoutes(f *fakeGitHub) {
	const r = "/repos/test-org/adp-run-900-1"
	buildRoutes(f, false, goodDist(f.t))
	f.on("POST /orgs/test-org/repos", 201, map[string]any{"name": "adp-run-900-1"})
	f.on("GET /rate_limit", 200, rateLimit(5000))
	f.on("GET /orgs/test-org/repos", 200, []any{})
	f.on("PUT "+r+"/topics", 200, map[string]any{"names": []string{Topic}})
	f.on("POST "+r+"/labels", 201, `{}`)
	f.on("POST "+r+"/rulesets", 201, `{}`)
	f.on("DELETE "+r, 204, "")
	f.on("PATCH /repos/home-owner/home/check-runs/77", 200, `{}`)
	f.on("PATCH /repos/home-owner/home/check-runs/88", 200, `{}`)
	// What the run reads to measure itself against its budget.
	started := time.Now().Add(-time.Minute).Format(time.RFC3339)
	f.on("GET /repos/home-owner/home/check-runs/77", 200, map[string]any{"name": "adp-live", "started_at": started})
	f.on("GET /repos/home-owner/home/check-runs/88", 200, map[string]any{"name": "adp-live", "started_at": started})
	f.on("GET /repos/home-owner/home/actions/runs/555", 200, map[string]any{"id": 555, "run_started_at": started})
	f.on("GET /repos/test-org/adp-runner/actions/runs", 200, map[string]any{"workflow_runs": []any{}})
}

// fixtureRoutes answers the writes the live tests' fixtures make.
func fixtureRoutes(f *fakeGitHub, numbers ...int) {
	const r = "/repos/test-org/adp-run-900-1"
	var bodies []any
	for _, n := range numbers {
		bodies = append(bodies, map[string]any{"number": n, "id": 5000 + n})
	}
	f.onSeq("POST "+r+"/issues", 201, bodies...)
	f.on("POST "+r+"/issues/1/sub_issues", 201, `{}`)
	f.on("POST "+r+"/pulls", 201, map[string]any{"number": 4})
}

func body(t *testing.T, r fakeRequest) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(r.Body), &m); err != nil {
		t.Fatalf("%s %s: body %q: %v", r.Method, r.Path, r.Body, err)
	}
	return m
}

// R1 with the fixtures: a live run creates the live tests' fixtures, in
// order, between the first commit and the ruleset, and opens the fixture
// PR and the pre-ADP PR after it; the live suite gets the read-only token
// and the one that can also post a status, and never the Setup token.
func TestRunLiveFixtures(t *testing.T) {
	f := newFakeGitHub(t)
	installEverything(f)
	throwawayRoutes(f)
	fixtureRoutes(f, 1, 2, 3)
	// Each token is its own, so the environment shows which one it got.
	const mint = "POST /app/installations/101/access_tokens"
	var toks []any
	for i := range 10 {
		toks = append(toks, map[string]any{"token": fmt.Sprintf("tok-%d.", i)})
	}
	f.onSeq(mint, 201, toks...)
	cmd := &fakeCommands{outcome: Outcome{Kind: Passed}}
	r := newRun(t, f, cmd)
	r.Checks = []Check{{Suite: "live", ID: 77}}
	if got := r.Do(ctx); got.Kind != Passed {
		t.Fatalf("Do = %+v, want Passed", got)
	}

	const repo = "/repos/test-org/adp-run-900-1"
	var writes []string
	for _, p := range paths(f.got) {
		if strings.HasPrefix(p, "POST "+repo) {
			writes = append(writes, strings.TrimPrefix(p, "POST "+repo))
		}
	}
	want := []string{"/labels", "/labels", "/issues", "/issues", "/issues", "/issues/1/sub_issues", "/rulesets", "/pulls", "/pulls"}
	if !slices.Equal(writes, want) {
		t.Errorf("writes %q, want %q", writes, want)
	}

	issues := f.requests("POST " + repo + "/issues")
	if len(issues) >= 3 {
		one, two, three := body(t, issues[0]), body(t, issues[1]), body(t, issues[2])
		if fmt.Sprint(one["labels"]) != "[adp:change]" || two["labels"] != nil || fmt.Sprint(three["labels"]) != "[adp:quickfix]" {
			t.Errorf("labels %v, %v, %v; want adp:change, none, adp:quickfix", one["labels"], two["labels"], three["labels"])
		}
		if two["body"] != "ADP-Slice: S1\n" {
			t.Errorf("#2's body %q", two["body"])
		}
	}
	if sub := f.requests("POST " + repo + "/issues/1/sub_issues"); len(sub) == 1 {
		if id := body(t, sub[0])["sub_issue_id"]; id != float64(5002) {
			t.Errorf("sub_issue_id %v, want #2's id 5002", id)
		}
	}
	if pr := f.requests("POST " + repo + "/pulls"); len(pr) == 2 {
		b, old := body(t, pr[0]), body(t, pr[1])
		if b["body"] != "ADP-Ticket: #3\n" || b["base"] != "main" || b["head"] != FixtureBranch {
			t.Errorf("PR %v", b)
		}
		if strings.Contains(fmt.Sprint(old["body"]), "ADP-Ticket") || old["base"] != OldPRBase || old["head"] != OldPRBranch {
			t.Errorf("pre-ADP PR %v", old)
		}
	}

	// The pushes: the first commit, the fixtures on main, then the PR's
	// branch, and the pre-ADP PR's base and branch. The ruleset comes
	// between the second and the third.
	if len(cmd.commits) != 5 {
		t.Fatalf("pushed %d commits, want 5: %+v", len(cmd.commits), cmd.commits)
	}
	second, third := cmd.commits[1], cmd.commits[2]
	wantMain := []string{"devdocs/adr/1-fixture-decision.md", "devdocs/changes/1-fixture-change/design.md", "devdocs/changes/1-fixture-change/spec.md"}
	if second.Base != "main" || second.Branch != "main" || !slices.Equal(second.Files, wantMain) {
		t.Errorf("second commit %+v, want %q on main", second, wantMain)
	}
	if third.Base != "main" || third.Branch != FixtureBranch || len(third.Files) != 1 {
		t.Errorf("third commit %+v, want one file on %s", third, FixtureBranch)
	}
	// The pre-ADP PR's base starts a history of its own, so neither branch
	// has the skills or the workflow the first commit put on main.
	if c := cmd.commits[3]; c.Base != "" || c.Branch != OldPRBase || !slices.Equal(c.Files, []string{"before-adp.md"}) {
		t.Errorf("fourth commit %+v, want one file on a new %s", c, OldPRBase)
	}
	if c := cmd.commits[4]; c.Base != OldPRBase || c.Branch != OldPRBranch || !slices.Equal(c.Files, []string{"old-pr.md"}) {
		t.Errorf("fifth commit %+v, want one file on %s", c, OldPRBranch)
	}

	// The live suite's tokens: the run's repository only, one read only and
	// one that can also post a status.
	const reads = "contents:read issues:read metadata:read pull_requests:read"
	var readTok, statTok string
	for i, req := range f.requests(mint) {
		b := body(t, req)
		perms, _ := b["permissions"].(map[string]any)
		if fmt.Sprint(b["repositories"]) != "[adp-run-900-1]" {
			continue
		}
		switch fmt.Sprint(perms) {
		case "map[" + reads + "]":
			readTok = fmt.Sprintf("tok-%d.", i)
		case "map[" + reads + " statuses:write]":
			statTok = fmt.Sprintf("tok-%d.", i)
		}
	}
	if readTok == "" || statTok == "" {
		t.Errorf("read-only token %q, status token %q: want both minted for the run's repository", readTok, statTok)
	}
	env := strings.Join(cmd.envs["live"], "\n")
	for _, want := range []string{"ADP_TEST_REPO=test-org/adp-run-900-1", "ADP_READONLY_TOKEN=" + readTok, "ADP_STATUS_TOKEN=" + statTok, "ADP_BIN="} {
		if !strings.Contains(env, want) {
			t.Errorf("live env lacks %s", want)
		}
	}
	if strings.Contains(env, "ADP_TEST_TOKEN") || strings.Contains(env, "APP_KEY") || strings.Count(env, "tok-") != 2 {
		t.Errorf("live env holds more than its two tokens:\n%s", env)
	}
}

// A run of the contract suite alone makes no fixtures and none of the live
// tests' tokens, and the contract suite gets neither.
func TestRunContractMakesNoFixtures(t *testing.T) {
	f := newFakeGitHub(t)
	installEverything(f)
	throwawayRoutes(f)
	cmd := &fakeCommands{outcome: Outcome{Kind: Passed}}
	if got := newRun(t, f, cmd).Do(ctx); got.Kind != Passed {
		t.Fatalf("Do = %+v", got)
	}
	if rs := f.requests("POST /repos/test-org/adp-run-900-1/issues"); len(rs) > 0 {
		t.Errorf("made %d fixture issues", len(rs))
	}
	if len(cmd.commits) != 1 {
		t.Errorf("pushed %d commits, want 1", len(cmd.commits))
	}
	for _, req := range f.requests("POST /app/installations/101/access_tokens") {
		if strings.Contains(req.Body, `"issues":"read"`) {
			t.Errorf("minted a token of the live tests': %s", req.Body)
		}
	}
	if env := strings.Join(cmd.envs["contract"], "\n"); strings.Contains(env, "ADP_READONLY_TOKEN") || strings.Contains(env, "ADP_STATUS_TOKEN") {
		t.Error("the contract suite got a token of the live tests'")
	}
}

// A fixture issue whose number isn't the one the live tests expect is an
// infrastructure failure, before any suite runs.
func TestRunFixtureNumbers(t *testing.T) {
	f := newFakeGitHub(t)
	installEverything(f)
	throwawayRoutes(f)
	fixtureRoutes(f, 1, 3, 4)
	cmd := &fakeCommands{outcome: Outcome{Kind: Passed}}
	r := newRun(t, f, cmd)
	r.Checks = []Check{{Suite: "live", ID: 77}}
	got := r.Do(ctx)
	if got.Kind != InfraFailure || !strings.Contains(got.What, "#3, not #2") {
		t.Fatalf("Do = %+v, want an infrastructure failure naming the number", got)
	}
	if len(cmd.suites) > 0 {
		t.Errorf("ran %q", cmd.suites)
	}
	if len(f.requests("DELETE /repos/test-org/adp-run-900-1")) != 1 {
		t.Error("the repository wasn't deleted")
	}
}

// With both suites, live runs first, so it reads only the fixtures and not
// what the contract suite leaves; each check gets its own suite's outcome.
func TestRunSuiteOrder(t *testing.T) {
	f := newFakeGitHub(t)
	installEverything(f)
	throwawayRoutes(f)
	fixtureRoutes(f, 1, 2, 3)
	cmd := &fakeCommands{outcome: Outcome{Kind: Passed}}
	r := newRun(t, f, cmd)
	r.Checks = []Check{{Suite: "contract", ID: 77}, {Suite: "live", ID: 88}}
	if got := r.Do(ctx); got.Kind != Passed {
		t.Fatalf("Do = %+v", got)
	}
	if !slices.Equal(cmd.suites, []string{"live", "contract"}) {
		t.Errorf("ran %q, want live, then contract", cmd.suites)
	}
	if len(f.requests("PATCH /repos/home-owner/home/check-runs/88")) == 0 {
		t.Error("the live check was never updated")
	}
}

func newRun(t *testing.T, f *fakeGitHub, cmd Commands) *Run {
	return &Run{API: f.api(), Config: testConfig(t, f), Cmd: cmd, Commit: "abc123", BuildRun: "555",
		Checks: []Check{{Suite: "contract", ID: 77}}, Dir: t.TempDir(), Log: io.Discard}
}

// lastCheck is the body of the last PATCH to check run 77.
func lastCheck(t *testing.T, f *fakeGitHub) map[string]any {
	t.Helper()
	patches := f.requests("PATCH /repos/home-owner/home/check-runs/77")
	if len(patches) == 0 {
		t.Fatal("the check was never updated")
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(patches[len(patches)-1].Body), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func paths(rs []fakeRequest) []string {
	var out []string
	for _, r := range rs {
		out = append(out, r.Method+" "+r.Path)
	}
	return out
}

// R1, without the fixtures: a run creates the marked repository, sets it up
// in order, builds adp, runs the suite, completes its check and deletes the
// repository.
func TestRunPasses(t *testing.T) {
	f := newFakeGitHub(t)
	installEverything(f)
	throwawayRoutes(f)
	cmd := &fakeCommands{outcome: Outcome{Kind: Passed}}
	got := newRun(t, f, cmd).Do(ctx)
	if got.Kind != Passed {
		t.Fatalf("Do = %+v, want Passed", got)
	}

	var writes []string
	for _, p := range paths(f.got) {
		if !strings.HasPrefix(p, "GET ") && !strings.Contains(p, "/access_tokens") {
			writes = append(writes, p)
		}
	}
	want := []string{
		"PATCH /repos/home-owner/home/check-runs/77",
		"POST /orgs/test-org/repos",
		"PUT /repos/test-org/adp-run-900-1/topics",
		"POST /repos/test-org/adp-run-900-1/labels",
		"POST /repos/test-org/adp-run-900-1/labels",
		"POST /repos/test-org/adp-run-900-1/rulesets",
		"PATCH /repos/home-owner/home/check-runs/77",
		"DELETE /repos/test-org/adp-run-900-1",
	}
	if !slices.Equal(writes, want) {
		t.Errorf("writes:\n  %s\nwant:\n  %s", strings.Join(writes, "\n  "), strings.Join(want, "\n  "))
	}
	if !strings.HasSuffix(cmd.bin, string(filepath.Separator)+"adp") {
		t.Errorf("the skills were installed by %q, want the build's adp", cmd.bin)
	}
	if cmd.remote != "https://github.com/test-org/adp-run-900-1.git" {
		t.Errorf("pushed to %q", cmd.remote)
	}
	for _, p := range []string{".github/workflows/adp-check.yml", ".github/ISSUE_TEMPLATE/bug.yml", ".github/ISSUE_TEMPLATE/feature.md", ".github/ISSUE_TEMPLATE/config.yml", "README.md"} {
		if !slices.Contains(cmd.pushed, p) {
			t.Errorf("the first commit lacks %s; it has %q", p, cmd.pushed)
		}
	}
	// The installed skills and their links, in the first commit.
	if !slices.Contains(cmd.pushed, ".agents/skills/adp-x/SKILL.md") {
		t.Errorf("the first commit lacks the installed skill; it has %q", cmd.pushed)
	}
	if got := cmd.links[".claude/skills/adp-x"]; got != "../../.agents/skills/adp-x" {
		t.Errorf("the first commit's link .claude/skills/adp-x is %q, want ../../.agents/skills/adp-x; links %v", got, cmd.links)
	}
	if c := lastCheck(t, f); c["status"] != "completed" || c["conclusion"] != "success" {
		t.Errorf("check completed as %v", c)
	}

	var repo map[string]any
	json.Unmarshal([]byte(f.requests("POST /orgs/test-org/repos")[0].Body), &repo)
	if repo["name"] != "adp-run-900-1" || repo["visibility"] != "public" || repo["auto_init"] != false {
		t.Errorf("created %v", repo)
	}
	var ruleset map[string]any
	json.Unmarshal([]byte(f.requests("POST /repos/test-org/adp-run-900-1/rulesets")[0].Body), &ruleset)
	if b, _ := json.Marshal(ruleset); !strings.Contains(string(b), `"bypass_actors":[]`) || !strings.Contains(string(b), `"context":"adp-check"`) || !strings.Contains(string(b), "~DEFAULT_BRANCH") {
		t.Errorf("ruleset %s", b)
	}

	// The suite gets the run's repository and token, and never an App's key.
	env := strings.Join(cmd.env, "\n")
	for _, want := range []string{"ADP_TEST_REPO=test-org/adp-run-900-1", "ADP_TEST_TOKEN=tok-101", "ADP_ASSIGNEES=machine-user,org-owner", "ADP_BIN=" + cmd.bin} {
		if !strings.Contains(env, want) {
			t.Errorf("suite env lacks %s", want)
		}
	}
	if strings.Contains(env, "APP_KEY") {
		t.Error("suite env holds an App's key")
	}
}

// R2: a suite that fails is posted as a test failure, and the repository is
// still deleted.
func TestRunTestFailure(t *testing.T) {
	f := newFakeGitHub(t)
	installEverything(f)
	throwawayRoutes(f)
	cmd := &fakeCommands{outcome: Outcome{Kind: TestFailure, What: "TestA"}}
	if got := newRun(t, f, cmd).Do(ctx); got.Kind != TestFailure {
		t.Fatalf("Do = %+v, want a test failure", got)
	}
	if c := lastCheck(t, f); c["conclusion"] != "failure" || c["output"].(map[string]any)["title"] != "Test failure" {
		t.Errorf("check completed as %v", c)
	}
	if len(f.requests("DELETE /repos/test-org/adp-run-900-1")) != 1 {
		t.Error("the repository wasn't deleted")
	}
}

// A step of the setup that fails is an infrastructure failure, and the
// repository is still deleted.
func TestRunSetupFails(t *testing.T) {
	f := newFakeGitHub(t)
	installEverything(f)
	throwawayRoutes(f)
	cmd := &fakeCommands{pushErr: io.ErrUnexpectedEOF}
	got := newRun(t, f, cmd).Do(ctx)
	if got.Kind != InfraFailure || !strings.Contains(got.What, "pushing the first commit") {
		t.Fatalf("Do = %+v, want an infrastructure failure naming the push", got)
	}
	if title := lastCheck(t, f)["output"].(map[string]any)["title"].(string); !strings.HasPrefix(title, "Infrastructure failure: ") {
		t.Errorf("check title %q", title)
	}
	if len(f.requests("DELETE /repos/test-org/adp-run-900-1")) != 1 {
		t.Error("the repository wasn't deleted")
	}
}

// A build that can't be fetched is an infrastructure failure naming it, and
// nothing is created or installed.
func TestRunBuildMissing(t *testing.T) {
	f := newFakeGitHub(t)
	installEverything(f)
	throwawayRoutes(f)
	buildRoutes(f, true, goodDist(t))
	cmd := &fakeCommands{outcome: Outcome{Kind: Passed}}
	got := newRun(t, f, cmd).Do(ctx)
	if got.Kind != InfraFailure || !strings.Contains(got.What, "fetching the build from run 555") || !strings.Contains(got.What, "expired") {
		t.Fatalf("Do = %+v, want an infrastructure failure naming the expired build", got)
	}
	if rs := f.requests("POST /orgs/test-org/repos"); len(rs) > 0 {
		t.Error("created a repository without a build")
	}
	if cmd.bin != "" || len(cmd.commits) > 0 || len(cmd.suites) > 0 {
		t.Errorf("installed %q, pushed %d commits, ran %q", cmd.bin, len(cmd.commits), cmd.suites)
	}
}

// R5: with an App missing a permission, nothing is created, and the result
// is an infrastructure failure naming what's missing.
func TestRunBadConfigCreatesNothing(t *testing.T) {
	f := newFakeGitHub(t)
	installEverything(f)
	throwawayRoutes(f)
	p := map[string]string{}
	for k, v := range RunnerPermissions {
		p[k] = v
	}
	delete(p, "administration")
	f.on("GET /orgs/test-org/installation", 200, map[string]any{"id": 101, "repository_selection": "all", "permissions": p})
	got := newRun(t, f, &fakeCommands{}).Do(ctx)
	if got.Kind != InfraFailure || !strings.Contains(got.What, "administration: write") {
		t.Fatalf("Do = %+v, want an infrastructure failure naming the permission", got)
	}
	if rs := f.requests("POST /orgs/"); len(rs) > 0 {
		t.Errorf("created %q", paths(rs))
	}
	if title := lastCheck(t, f)["output"].(map[string]any)["title"].(string); !strings.Contains(title, "administration: write") {
		t.Errorf("check title %q", title)
	}
}

// Only the suites this slice delivers run; any other is an infrastructure
// failure, before anything is created.
func TestRunUnknownSuite(t *testing.T) {
	f := newFakeGitHub(t)
	installEverything(f)
	throwawayRoutes(f)
	r := newRun(t, f, &fakeCommands{})
	r.Checks = []Check{{Suite: "nonesuch", ID: 77}}
	if got := r.Do(ctx); got.Kind != InfraFailure || !strings.Contains(got.What, "nonesuch") {
		t.Fatalf("Do = %+v", got)
	}
	if rs := f.requests("POST /orgs/"); len(rs) > 0 {
		t.Errorf("created %q", paths(rs))
	}
}

func TestParseChecks(t *testing.T) {
	got, err := ParseChecks("contract=12, live=34")
	if err != nil || !slices.Equal(got, []Check{{"contract", 12}, {"live", 34}}) {
		t.Errorf("ParseChecks = %v, %v", got, err)
	}
	for _, bad := range []string{"", "contract", "contract=x", "=1", "contract=1,contract=2"} {
		if _, err := ParseChecks(bad); err == nil {
			t.Errorf("ParseChecks(%q) succeeded", bad)
		}
	}
}

// finish deletes the run's repository only when it carries the mark, and
// completes any check the run didn't.
func TestFinish(t *testing.T) {
	tests := []struct {
		name    string
		repo    any // GET /repos/test-org/adp-run-900-1's answer; nil for 404
		status  string
		deleted bool
		patched bool
	}{
		{"marked, check queued", map[string]any{"name": "adp-run-900-1", "topics": []string{Topic}}, "queued", true, true},
		{"marked, check completed", map[string]any{"name": "adp-run-900-1", "topics": []string{Topic}}, "completed", true, false},
		{"not marked", map[string]any{"name": "adp-run-900-1", "topics": []string{}}, "in_progress", false, true},
		{"already deleted", nil, "completed", false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeGitHub(t)
			installEverything(f)
			throwawayRoutes(f)
			if tt.repo != nil {
				f.on("GET /repos/test-org/adp-run-900-1", 200, tt.repo)
			}
			f.on("GET /repos/home-owner/home/check-runs/77", 200, map[string]any{"status": tt.status})
			r := newRun(t, f, &fakeCommands{})
			if err := r.Finish(ctx); err != nil {
				t.Fatal(err)
			}
			if got := len(f.requests("DELETE ")) > 0; got != tt.deleted {
				t.Errorf("deleted = %v, want %v", got, tt.deleted)
			}
			if got := len(f.requests("PATCH ")) > 0; got != tt.patched {
				t.Errorf("completed the check = %v, want %v", got, tt.patched)
			}
			if tt.patched {
				if c := lastCheck(t, f); c["conclusion"] != "failure" || !strings.HasPrefix(c["output"].(map[string]any)["title"].(string), "Infrastructure failure") {
					t.Errorf("check completed as %v", c)
				}
			}
		})
	}
}

// #185: finish skips a check the run completed, even when GitHub's read of
// it is stale and says it isn't completed.
func TestFinishSkipsChecksTheRunCompleted(t *testing.T) {
	f := newFakeGitHub(t)
	installEverything(f)
	throwawayRoutes(f)
	f.on("GET /repos/home-owner/home/check-runs/77", 200, map[string]any{"status": "in_progress"})
	completed := filepath.Join(t.TempDir(), "completed")
	r := newRun(t, f, &fakeCommands{outcome: Outcome{Kind: Passed}})
	r.Completed = completed
	if got := r.Do(ctx); got.Kind != Passed {
		t.Fatalf("Do = %+v, want Passed", got)
	}
	patches := len(f.requests("PATCH /repos/home-owner/home/check-runs/77"))

	fin := newRun(t, f, &fakeCommands{})
	fin.Completed = completed
	if err := fin.Finish(ctx); err != nil {
		t.Fatal(err)
	}
	if got := len(f.requests("PATCH /repos/home-owner/home/check-runs/77")); got != patches {
		t.Errorf("finish updated the check the run completed: %d PATCHes, want %d", got, patches)
	}
	if c := lastCheck(t, f); c["conclusion"] != "success" {
		t.Errorf("check completed as %v, want success", c)
	}
}

// #185: a check whose completion GitHub refused isn't recorded, so finish
// still completes it.
func TestFinishCompletesACheckTheRunCouldNotComplete(t *testing.T) {
	f := newFakeGitHub(t)
	installEverything(f)
	throwawayRoutes(f)
	f.on("PATCH /repos/home-owner/home/check-runs/77", 422, `{"message":"Validation Failed"}`)
	completed := filepath.Join(t.TempDir(), "completed")
	r := newRun(t, f, &fakeCommands{outcome: Outcome{Kind: Passed}})
	r.Completed = completed
	r.Do(ctx)
	if _, err := os.Stat(completed); err == nil {
		t.Fatal("the run recorded a check it couldn't complete")
	}

	f.on("PATCH /repos/home-owner/home/check-runs/77", 200, `{}`)
	f.on("GET /repos/home-owner/home/check-runs/77", 200, map[string]any{"status": "in_progress"})
	fin := newRun(t, f, &fakeCommands{})
	fin.Completed = completed
	if err := fin.Finish(ctx); err != nil {
		t.Fatal(err)
	}
	if c := lastCheck(t, f); c["conclusion"] != "failure" {
		t.Errorf("check completed as %v, want failure", c)
	}
}
