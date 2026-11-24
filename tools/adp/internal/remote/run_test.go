package remote

import (
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"slices"
	"strings"
	"testing"
)

// fakeCommands stands in for git, go build and go test.
type fakeCommands struct {
	pushed  []string // each pushed file's path
	remote  string
	built   bool
	env     []string
	outcome Outcome
	pushErr error
}

func (c *fakeCommands) Push(_ context.Context, remote, token string, files fs.FS) error {
	c.remote = remote
	fs.WalkDir(files, ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			c.pushed = append(c.pushed, p)
		}
		return nil
	})
	return c.pushErr
}

func (c *fakeCommands) Build(context.Context, string, string) error { c.built = true; return nil }

func (c *fakeCommands) Suite(_ context.Context, _, _ string, env []string) Outcome {
	c.env = env
	return c.outcome
}

// throwawayRoutes answers the writes a run makes in the throwaway
// repository adp-run-900-1.
func throwawayRoutes(f *fakeGitHub) {
	const r = "/repos/test-org/adp-run-900-1"
	f.on("POST /orgs/test-org/repos", 201, map[string]any{"name": "adp-run-900-1"})
	f.on("PUT "+r+"/topics", 200, map[string]any{"names": []string{Topic}})
	f.on("POST "+r+"/labels", 201, `{}`)
	f.on("POST "+r+"/rulesets", 201, `{}`)
	f.on("DELETE "+r, 204, "")
	f.on("PATCH /repos/home-owner/home/check-runs/77", 200, `{}`)
}

func newRun(t *testing.T, f *fakeGitHub, cmd Commands) *Run {
	return &Run{API: f.api(), Config: testConfig(t, f), Cmd: cmd, Commit: "abc123",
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
	if !cmd.built {
		t.Error("adp wasn't built")
	}
	if cmd.remote != "https://github.com/test-org/adp-run-900-1.git" {
		t.Errorf("pushed to %q", cmd.remote)
	}
	for _, p := range []string{".github/workflows/adp-check.yml", ".github/ISSUE_TEMPLATE/bug.yml", ".github/ISSUE_TEMPLATE/feature.md", ".github/ISSUE_TEMPLATE/config.yml", "README.md"} {
		if !slices.Contains(cmd.pushed, p) {
			t.Errorf("the first commit lacks %s; it has %q", p, cmd.pushed)
		}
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
	for _, want := range []string{"ADP_TEST_REPO=test-org/adp-run-900-1", "ADP_TEST_TOKEN=tok-101", "ADP_ASSIGNEES=machine-user,org-owner"} {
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
	if cmd.built {
		t.Error("adp was built after the setup failed")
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
