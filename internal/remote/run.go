package remote

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing/fstest"
	"time"
)

// assets holds the files of a throwaway repository's first commit: the stub
// adp-check workflow, the issue templates and a README.
//
//go:embed all:assets
var assets embed.FS

// fixtures holds the live tests' fixture files, flat (#51's design, The
// live tests). They're laid out only when pushed: at their paths here, ADP
// would read them as this repository's own change folder and ADR.
//
//go:embed fixtures
var fixtures embed.FS

func sub(fsys fs.FS, dir string) fs.FS {
	s, err := fs.Sub(fsys, dir)
	if err != nil {
		panic(err)
	}
	return s
}

// laidOut is fixture files, by the path each is pushed at.
func laidOut(paths map[string]string) fs.FS {
	out := fstest.MapFS{}
	for to, from := range paths {
		data, err := fixtures.ReadFile("fixtures/" + from)
		if err != nil {
			panic(err)
		}
		out[to] = &fstest.MapFile{Data: data, Mode: 0o644}
	}
	return out
}

// FirstCommit is the files of a throwaway repository's first commit.
func FirstCommit() fs.FS { return sub(assets, "assets") }

// FixtureMain is the files the live tests' fixtures add to main: a change
// folder for #1, with its spec and a design with one slice, S1, and an ADR.
func FixtureMain() fs.FS {
	return laidOut(map[string]string{
		"devdocs/changes/1-fixture-change/spec.md":   "spec.md",
		"devdocs/changes/1-fixture-change/design.md": "design.md",
		"devdocs/adr/1-fixture-decision.md":          "adr.md",
	})
}

// FixturePR is the files of the fixture PR's branch, FixtureBranch.
func FixturePR() fs.FS { return laidOut(map[string]string{"fixture-pr.md": "fixture-pr.md"}) }

// FixtureBranch is the fixture PR's branch.
const FixtureBranch = "adp-live-fixture"

// BeforeADP is the files of OldPRBase, and OldPR those the pre-ADP PR's
// branch, OldPRBranch, adds to them.
func BeforeADP() fs.FS { return laidOut(map[string]string{"before-adp.md": "before-adp.md"}) }
func OldPR() fs.FS     { return laidOut(map[string]string{"old-pr.md": "old-pr.md"}) }

// The pre-ADP PR's base and its branch, which adp pass-old-prs reads. The
// base isn't main: GitHub runs main's stub adp-check on any PR into main,
// and it would fail this one, which names no ticket.
const (
	OldPRBase   = "adp-live-before-adp"
	OldPRBranch = "adp-live-old-pr"
)

// Suites are the suites a run can run: each one's build tag and package.
var Suites = map[string]string{
	"contract": "./internal/contract/...",
	"live":     "./internal/live/...",
}

// suiteOrder is the order a run runs its suites in: live first, so the
// live tests read only their fixtures, not what the contract suite leaves.
var suiteOrder = []string{"live", "contract"}

// Check is one suite of a run, and the id of its check run on the commit
// under test; an id of 0 means no check.
type Check struct {
	Suite string
	ID    int64
}

// ParseChecks parses the dispatch's check_runs input, such as
// "contract=12,live=34".
func ParseChecks(s string) ([]Check, error) {
	var out []Check
	for _, part := range strings.Split(s, ",") {
		suite, id, ok := strings.Cut(strings.TrimSpace(part), "=")
		n, err := strconv.ParseInt(id, 10, 64)
		if !ok || suite == "" || err != nil || n < 0 {
			return nil, fmt.Errorf("check runs %q: want suite=id, comma separated", s)
		}
		for _, c := range out {
			if c.Suite == suite {
				return nil, fmt.Errorf("check runs %q: %s twice", s, suite)
			}
		}
		out = append(out, Check{suite, n})
	}
	return out, nil
}

// Commit is one commit a run pushes.
type Commit struct {
	// Base is the branch it's made on; "" for the first commit of an empty
	// repository.
	Base string
	// Branch is the branch it's pushed to, which may be Base.
	Branch  string
	Message string
	// Files are added to Base's files.
	Files fs.FS
}

// Commands are the programs a run starts.
type Commands interface {
	// Push pushes commit to the repository at remote, an HTTPS URL,
	// authenticated with token.
	Push(ctx context.Context, remote, token string, commit Commit) error
	// Install runs the adp at bin to install its skills, with their
	// .claude/skills/ links, into dir.
	Install(ctx context.Context, bin, dir string) error
	// Suite runs one suite in dir, with env added to the
	// environment, and gives its outcome.
	Suite(ctx context.Context, dir, suite string, env []string) Outcome
}

// Run is one remote run (#51's design, adp-remote): of the suites in Checks,
// for Commit, in a throwaway repository of its own.
type Run struct {
	API    *API
	Config Config
	Cmd    Commands
	Commit string
	// BuildRun is the home repository's run whose artifact BuildArtifact
	// holds the build of adp the run installs and tests.
	BuildRun string
	Checks   []Check
	Dir      string // the root of the checkout of the commit under test
	Log      io.Writer
	// Completed is the file that records each check the run completed, by
	// its id, one per line, so Finish skips it rather than trust a read
	// that may be stale (#185); "" records nothing.
	Completed string
	// Now and Sleep are the clock and the wait for the run's queue; nil
	// means the real ones.
	Now   func() time.Time
	Sleep func(ctx context.Context, d time.Duration) error

	repo     string // the throwaway repository's name, once created
	first    fs.FS  // the first commit's files: FirstCommit's, and the build's skills and links
	setupTok string
	readTok  string // the Read-only token, minted only when live runs
	statTok  string // the Status token, minted only when live runs
	orgTok   string // the Organization token, once minted to wait to start
	waited   time.Duration
	// waitedFor says what the run waited for before it started, such as
	// "for quota until 12:20:00 UTC"; "" for nothing. waitedForQuota is the
	// last reset it waited for.
	waitedFor      string
	waitedForQuota time.Time
	done           map[string]bool // the suites whose checks the run completed with their measures
}

// runs reports whether the run runs suite.
func (r *Run) runs(suite string) bool {
	return slices.ContainsFunc(r.Checks, func(c Check) bool { return c.Suite == suite })
}

func (r *Run) logf(format string, args ...any) { fmt.Fprintf(r.Log, format+"\n", args...) }

// Do runs the run's steps in order, completes each check, with its suite's
// measures against its budget once the suite ends, and deletes the
// repository, pass or fail. It gives the run's outcome: the worst of the
// suites'.
func (r *Run) Do(ctx context.Context) Outcome {
	outcomes := r.do(ctx)
	worst := Outcome{Kind: Passed}
	for _, c := range r.Checks {
		o := outcomes[c.Suite]
		if !r.done[c.Suite] {
			r.logf("%s: %s", c.Suite, title(o))
			r.complete(ctx, c, o, nil)
		}
		if o.Kind > worst.Kind {
			worst = o
		}
	}
	if r.repo != "" {
		if err := r.API.Do(ctx, "token "+r.setupTok, http.MethodDelete, r.repoPath(), nil, nil); err != nil {
			r.logf("couldn't delete %s/%s, which adp-remote finish deletes: %v", r.Config.Org, r.repo, err)
		} else {
			r.logf("deleted %s/%s", r.Config.Org, r.repo)
		}
	}
	r.logf("the run sent %d requests to GitHub", r.API.Requests())
	return worst
}

func title(o Outcome) string { _, t, _ := CheckResult(o, ""); return t }

// do runs the steps, and gives each suite's outcome.
func (r *Run) do(ctx context.Context) map[string]Outcome {
	all := func(o Outcome) map[string]Outcome {
		m := map[string]Outcome{}
		for _, c := range r.Checks {
			m[c.Suite] = o
		}
		return m
	}
	// 1. The configuration, before anything is created (R5).
	if p := CheckConfig(ctx, r.API, r.Config); len(p) > 0 {
		return all(Infra("%s", strings.Join(p, "\n")))
	}
	for _, c := range r.Checks {
		if _, ok := Suites[c.Suite]; !ok {
			return all(Infra("no suite %q: a run runs %s", c.Suite, strings.Join(suiteNames(), ", ")))
		}
	}
	for _, c := range r.Checks {
		r.updateCheck(ctx, c, map[string]any{"status": "in_progress"})
	}
	// 2. Quota for the run's budget, and the cap on concurrent runs. Time spent
	// waiting doesn't count against the run's budget.
	waitStart := r.now()
	if err := r.waitToStart(ctx); err != nil {
		return all(Infra("%v", err))
	}
	r.waited = r.now().Sub(waitStart)
	// The first suite's API calls are measured from here, so the run's
	// setup counts against it.
	before := r.snapshot(ctx)

	// 3. The build under test, and its skills, before anything is created
	// (#3's design, The remote tier installs the build).
	tmp, err := os.MkdirTemp("", "adp-remote-build-")
	if err != nil {
		return all(Infra("fetching the build: %v", err))
	}
	defer os.RemoveAll(tmp)
	bin, err := r.fetchBuild(ctx, tmp)
	if err != nil {
		return all(Infra("fetching the build from run %s: %v", r.BuildRun, err))
	}
	installed := filepath.Join(tmp, "repo")
	if err := os.Mkdir(installed, 0o755); err != nil {
		return all(Infra("installing the build's skills: %v", err))
	}
	if err := r.Cmd.Install(ctx, bin, installed); err != nil {
		return all(Infra("installing the build's skills: %v", err))
	}
	if r.first, err = firstCommit(os.DirFS(installed)); err != nil {
		return all(Infra("reading the build's installed skills: %v", err))
	}

	// 4. The repository, marked.
	if err := r.create(ctx); err != nil {
		return all(Infra("creating the throwaway repository: %v", err))
	}
	// 5. Its setup, in this order, since the ruleset stops pushes to main.
	if err := r.setUp(ctx); err != nil {
		return all(Infra("setting up %s/%s: %v", r.Config.Org, r.repo, err))
	}
	// 6. The suites, each measured against its budget, and its check
	// completed as soon as it ends.
	out := map[string]Outcome{}
	for _, suite := range suiteOrder {
		c, ok := r.check(suite)
		if !ok {
			continue
		}
		m := Measure{Suite: suite, WaitedFor: r.waitedFor}
		var start time.Time
		if suite == "live" {
			if start, m.TimeFrom, ok = r.liveStart(ctx, c); ok {
				m.Waited = r.waited
			}
		}
		r.logf("running the %s suite", suite)
		t0 := r.now()
		out[suite] = r.Cmd.Suite(ctx, r.Dir, suite, r.suiteEnv(suite, bin))
		end := r.now()
		if suite != "live" {
			start, m.TimeFrom = t0, "on the runner, by its go test"
		}
		if m.TimeFrom != "" {
			m.Time = end.Sub(start) - m.Waited
		}
		after := r.snapshot(ctx)
		r.apiMeasure(ctx, &m, before, after)
		before = after
		r.logf("%s: %s; %s", suite, title(out[suite]), m)
		r.complete(ctx, c, out[suite], &m)
		if r.done == nil {
			r.done = map[string]bool{}
		}
		r.done[suite] = true
	}
	return out
}

// check is the run's check of suite, if it runs it.
func (r *Run) check(suite string) (Check, bool) {
	for _, c := range r.Checks {
		if c.Suite == suite {
			return c, true
		}
	}
	return Check{}, false
}

func suiteNames() []string {
	var out []string
	for s := range Suites {
		out = append(out, s)
	}
	return out
}

func (r *Run) repoPath() string { return "/repos/" + r.Config.Org + "/" + r.repo }

// create creates the throwaway repository with the Organization token, and
// marks it.
func (r *Run) create(ctx context.Context) error {
	c := r.Config
	orgTok, err := r.orgToken(ctx)
	if err != nil {
		return err
	}
	name := c.RepoName()
	in := map[string]any{"name": name, "visibility": c.Visibility, "auto_init": false, "has_issues": true,
		"has_wiki": false, "has_projects": false, "description": "A remote run of ADP's tests; deleted when the run ends"}
	if err := r.API.Do(ctx, "token "+orgTok, http.MethodPost, "/orgs/"+c.Org+"/repos", in, nil); err != nil {
		return err
	}
	r.repo = name
	if r.setupTok, err = r.API.Token(ctx, c.RunnerApp, c.orgInstallation(), []string{name}, RunnerPermissions); err != nil {
		return fmt.Errorf("minting the Setup token: %w", err)
	}
	if r.runs("live") {
		if r.readTok, err = r.API.Token(ctx, c.RunnerApp, c.orgInstallation(), []string{name}, readOnlyPermissions); err != nil {
			return fmt.Errorf("minting the Read-only token: %w", err)
		}
		if r.statTok, err = r.API.Token(ctx, c.RunnerApp, c.orgInstallation(), []string{name}, statusPermissions); err != nil {
			return fmt.Errorf("minting the Status token: %w", err)
		}
	}
	r.logf("created %s/%s", c.Org, name)
	return r.API.Do(ctx, "token "+r.setupTok, http.MethodPut, r.repoPath()+"/topics", map[string]any{"names": []string{Topic}}, nil)
}

// firstCommit is FirstCommit's files with installed's: the skills and
// links the build installed.
func firstCommit(installed fs.FS) (fs.FS, error) {
	out := fstest.MapFS{}
	for _, fsys := range []fs.FS{FirstCommit(), installed} {
		files, err := readFS(fsys)
		if err != nil {
			return nil, err
		}
		maps.Copy(out, files)
	}
	return out, nil
}

// readFS reads fsys's files and symbolic links into a MapFS, keeping each
// link as a link.
func readFS(fsys fs.FS) (fstest.MapFS, error) {
	out := fstest.MapFS{}
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir():
			return nil
		case d.Type()&fs.ModeSymlink != 0:
			target, err := fs.ReadLink(fsys, p)
			if err != nil {
				return err
			}
			out[p] = &fstest.MapFile{Data: []byte(target), Mode: fs.ModeSymlink}
		default:
			data, err := fs.ReadFile(fsys, p)
			if err != nil {
				return err
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			out[p] = &fstest.MapFile{Data: data, Mode: info.Mode().Perm()}
		}
		return nil
	})
	return out, err
}

// setUp makes the repository what the suites need (#51's spec §2.3).
func (r *Run) setUp(ctx context.Context) error {
	auth := "token " + r.setupTok
	labels := []map[string]string{
		{"name": "adp:change", "color": "5319e7", "description": "ADP change ticket (full lifecycle)"},
		{"name": "adp:quickfix", "color": "0e8a16", "description": "ADP quickfix ticket (fast path)"},
	}
	for _, l := range labels {
		if err := r.API.Do(ctx, auth, http.MethodPost, r.repoPath()+"/labels", l, nil); err != nil {
			return fmt.Errorf("creating label %s: %w", l["name"], err)
		}
	}
	remote := strings.TrimRight(r.Config.ServerURL, "/") + "/" + r.Config.Org + "/" + r.repo + ".git"
	if err := r.Cmd.Push(ctx, remote, r.setupTok, Commit{Branch: "main", Message: "Set up the throwaway repository", Files: r.first}); err != nil {
		return fmt.Errorf("pushing the first commit: %w", err)
	}
	if r.runs("live") {
		if err := r.fixtures(ctx, remote); err != nil {
			return err
		}
	}
	ruleset := map[string]any{
		"name":          "require adp-check",
		"target":        "branch",
		"enforcement":   "active",
		"conditions":    map[string]any{"ref_name": map[string]any{"include": []string{"~DEFAULT_BRANCH"}, "exclude": []string{}}},
		"bypass_actors": []any{},
		"rules": []any{map[string]any{"type": "required_status_checks", "parameters": map[string]any{
			"strict_required_status_checks_policy": false,
			"required_status_checks":               []any{map[string]any{"context": "adp-check"}},
		}}},
	}
	if err := r.API.Do(ctx, auth, http.MethodPost, r.repoPath()+"/rulesets", ruleset, nil); err != nil {
		return fmt.Errorf("creating the ruleset: %w", err)
	}
	if r.runs("live") {
		if err := r.fixturePR(ctx, remote); err != nil {
			return err
		}
		if err := r.oldPR(ctx, remote); err != nil {
			return err
		}
	}
	return nil
}

// readOnlyPermissions are the Read-only token's, for the live tests.
var readOnlyPermissions = map[string]string{"contents": "read", "issues": "read", "pull_requests": "read", "metadata": "read"}

// statusPermissions are the Status token's, for the live tests' one write:
// the status adp pass-old-prs --apply posts.
var statusPermissions = map[string]string{"contents": "read", "issues": "read", "pull_requests": "read", "metadata": "read", "statuses": "write"}

// fixtureIssues are the live tests' issues, created in this order so they
// are #1, #2 and #3 (#51's design, The live tests).
var fixtureIssues = []struct {
	Title, Body string
	Labels      []string
}{
	{"Fixture change", "The live tests' change ticket.\n", []string{"adp:change"}},
	{"Fixture slice", "ADP-Slice: S1\n", nil},
	{"Fixture quickfix", "The live tests' quickfix ticket.\n", []string{"adp:quickfix"}},
}

// fixtures creates the live tests' fixtures that come before the ruleset:
// the change ticket #1, its slice ticket #2 as its sub-issue, the quickfix
// ticket #3, and a second commit on main with #1's change folder and an
// ADR.
func (r *Run) fixtures(ctx context.Context, remote string) error {
	auth := "token " + r.setupTok
	var ids []int64
	for i, fi := range fixtureIssues {
		in := map[string]any{"title": fi.Title, "body": fi.Body}
		if fi.Labels != nil {
			in["labels"] = fi.Labels
		}
		var got struct {
			Number int
			ID     int64
		}
		if err := r.API.Do(ctx, auth, http.MethodPost, r.repoPath()+"/issues", in, &got); err != nil {
			return fmt.Errorf("creating the fixture issue %q: %w", fi.Title, err)
		}
		if got.Number != i+1 {
			return fmt.Errorf("the fixture issue %q is #%d, not #%d", fi.Title, got.Number, i+1)
		}
		ids = append(ids, got.ID)
	}
	if err := r.API.Do(ctx, auth, http.MethodPost, r.repoPath()+"/issues/1/sub_issues", map[string]any{"sub_issue_id": ids[1]}, nil); err != nil {
		return fmt.Errorf("making #2 a sub-issue of #1: %w", err)
	}
	if err := r.Cmd.Push(ctx, remote, r.setupTok, Commit{Base: "main", Branch: "main", Message: "Add the live tests' fixtures", Files: FixtureMain()}); err != nil {
		return fmt.Errorf("pushing the fixtures: %w", err)
	}
	return nil
}

// fixturePR opens the live tests' PR, naming #3, from FixtureBranch.
func (r *Run) fixturePR(ctx context.Context, remote string) error {
	if err := r.Cmd.Push(ctx, remote, r.setupTok, Commit{Base: "main", Branch: FixtureBranch, Message: "Add the fixture PR's file", Files: FixturePR()}); err != nil {
		return fmt.Errorf("pushing the fixture PR's branch: %w", err)
	}
	in := map[string]any{"title": "Fixture PR", "head": FixtureBranch, "base": "main", "body": "ADP-Ticket: #3\n"}
	if err := r.API.Do(ctx, "token "+r.setupTok, http.MethodPost, r.repoPath()+"/pulls", in, nil); err != nil {
		return fmt.Errorf("opening the fixture PR: %w", err)
	}
	return nil
}

// oldPR opens the live tests' pre-ADP PR, from OldPRBranch into OldPRBase,
// whose history is its own and has nothing of ADP's.
func (r *Run) oldPR(ctx context.Context, remote string) error {
	for _, c := range []Commit{
		{Branch: OldPRBase, Message: "Start before ADP", Files: BeforeADP()},
		{Base: OldPRBase, Branch: OldPRBranch, Message: "Add the pre-ADP PR's file", Files: OldPR()},
	} {
		if err := r.Cmd.Push(ctx, remote, r.setupTok, c); err != nil {
			return fmt.Errorf("pushing the pre-ADP PR's branch %s: %w", c.Branch, err)
		}
	}
	in := map[string]any{"title": "Pre-ADP PR", "head": OldPRBranch, "base": OldPRBase, "body": "Opened before ADP.\n"}
	if err := r.API.Do(ctx, "token "+r.setupTok, http.MethodPost, r.repoPath()+"/pulls", in, nil); err != nil {
		return fmt.Errorf("opening the pre-ADP PR: %w", err)
	}
	return nil
}

// suiteEnv is what suite adds to the environment. No App key reaches a
// suite. The contract suite gets the run's Setup token; the live tests get
// only the Read-only token, the Status token and the build's adp.
func (r *Run) suiteEnv(suite, bin string) []string {
	env := []string{"ADP_TEST_REPO=" + r.Config.Org + "/" + r.repo}
	if suite == "live" {
		return append(env, "ADP_READONLY_TOKEN="+r.readTok, "ADP_STATUS_TOKEN="+r.statTok, "ADP_BIN="+bin)
	}
	return append(env,
		"ADP_TEST_TOKEN="+r.setupTok,
		"ADP_ASSIGNEES="+strings.Join(r.Config.Assignees, ","),
		"ADP_THROWAWAY_VISIBILITY="+r.Config.Visibility,
		"ADP_BIN="+bin,
	)
}

// checksToken mints the Checks token: the dispatch App's, for the home
// repository, since only the App that created a check can complete it.
func (r *Run) checksToken(ctx context.Context) (string, error) {
	_, name, _ := strings.Cut(r.Config.HomeRepo, "/")
	return r.API.Token(ctx, r.Config.DispatchApp, r.Config.homeInstallation(), []string{name}, map[string]string{"checks": "write"})
}

func (r *Run) updateCheck(ctx context.Context, c Check, in map[string]any) error {
	if c.ID == 0 {
		return nil
	}
	tok, err := r.checksToken(ctx)
	if err == nil {
		err = r.API.Do(ctx, "token "+tok, http.MethodPatch, fmt.Sprintf("/repos/%s/check-runs/%d", r.Config.HomeRepo, c.ID), in, nil)
	}
	if err != nil {
		r.logf("couldn't update the %s check (%d): %v", c.Suite, c.ID, err)
	}
	return err
}

// Rerun is the command that runs a suite again on demand, from the home
// repository.
func Rerun(commit, suite string) string {
	return fmt.Sprintf("gh workflow run adp-remote.yml -f commit=%s -f suites=%s", commit, suite)
}

// complete completes c with o, and with m, its suite's measure against its
// budget, unless nil. Going over budget adds OverBudget to the title, and
// never changes the conclusion.
func (r *Run) complete(ctx context.Context, c Check, o Outcome, m *Measure) {
	conclusion, title, summary := CheckResult(o, Rerun(r.Commit, c.Suite))
	suffix := ""
	if m != nil {
		summary += "\n\n" + m.Table()
		if len(m.Over()) > 0 {
			suffix = OverBudget
		}
	}
	if len(title)+len(suffix) > 255 {
		title = title[:255-len(suffix)]
	}
	title += suffix
	if err := r.updateCheck(ctx, c, map[string]any{"status": "completed", "conclusion": conclusion,
		"output": map[string]string{"title": title, "summary": summary}}); err != nil || c.ID == 0 {
		return
	}
	r.record(c)
}

// record adds c to the Completed file. A failure is only logged: Finish
// then reads the check from GitHub instead.
func (r *Run) record(c Check) {
	if r.Completed == "" {
		return
	}
	f, err := os.OpenFile(r.Completed, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err == nil {
		_, err = fmt.Fprintln(f, c.ID)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
	}
	if err != nil {
		r.logf("couldn't record that the %s check (%d) is completed: %v", c.Suite, c.ID, err)
	}
}

// recorded is the ids in the Completed file; none when it's missing or
// unreadable.
func (r *Run) recorded() map[int64]bool {
	out := map[int64]bool{}
	if r.Completed == "" {
		return out
	}
	data, err := os.ReadFile(r.Completed)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			r.logf("couldn't read which checks the run completed: %v", err)
		}
		return out
	}
	for _, line := range strings.Fields(string(data)) {
		if id, err := strconv.ParseInt(line, 10, 64); err == nil {
			out[id] = true
		}
	}
	return out
}

// CompleteAll completes every check of the run with o, as far as the
// configuration allows, logging what it can't complete.
func (r *Run) CompleteAll(ctx context.Context, o Outcome) {
	for _, c := range r.Checks {
		r.complete(ctx, c, o, nil)
	}
}

// Finish runs as the runner job's last step, whatever happened before it: it
// deletes the run's repository if it remains and carries the mark, and
// completes any of the run's checks not yet completed, as an infrastructure
// failure. That covers a timeout and a cancelled job. It skips each check
// the run recorded in Completed: GitHub's read of a check just completed
// can still say it isn't (#185).
func (r *Run) Finish(ctx context.Context) error {
	c := r.Config
	var errs []error
	orgTok, err := r.orgToken(ctx)
	if err != nil {
		errs = append(errs, err)
	} else {
		r.repo = c.RepoName()
		var got struct {
			Name   string
			Topics []string
		}
		switch err := r.API.Do(ctx, "token "+orgTok, http.MethodGet, r.repoPath(), nil, &got); {
		case IsStatus(err, http.StatusNotFound):
		case err != nil:
			errs = append(errs, err)
		case !Marked(Repo{Name: got.Name, Topics: got.Topics}):
			r.logf("%s/%s doesn't carry the mark, so it isn't deleted", c.Org, got.Name)
		default:
			if err := r.API.Do(ctx, "token "+orgTok, http.MethodDelete, r.repoPath(), nil, nil); err != nil {
				errs = append(errs, err)
			} else {
				r.logf("deleted %s/%s", c.Org, got.Name)
			}
		}
	}
	done := r.recorded()
	for _, chk := range r.Checks {
		if chk.ID == 0 || done[chk.ID] {
			continue
		}
		tok, err := r.checksToken(ctx)
		if err != nil {
			errs = append(errs, fmt.Errorf("minting the Checks token: %w", err))
			break
		}
		var got struct{ Status string }
		if err := r.API.Do(ctx, "token "+tok, http.MethodGet, fmt.Sprintf("/repos/%s/check-runs/%d", c.HomeRepo, chk.ID), nil, &got); err != nil {
			errs = append(errs, err)
			continue
		}
		if got.Status != "completed" {
			r.complete(ctx, chk, Infra("the run ended before it completed this check, such as by its job's timeout or a cancel"), nil)
		}
	}
	return errors.Join(errs...)
}
