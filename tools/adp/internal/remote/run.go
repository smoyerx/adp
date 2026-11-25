package remote

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// assets holds the files of a throwaway repository's first commit: the stub
// adp-check workflow, the issue templates and a README.
//
//go:embed all:assets
var assets embed.FS

// FirstCommit is the files of a throwaway repository's first commit.
func FirstCommit() fs.FS {
	sub, err := fs.Sub(assets, "assets")
	if err != nil {
		panic(err)
	}
	return sub
}

// Suites are the suites a run can run: each one's build tag and package.
// #51's S3 adds live.
var Suites = map[string]string{
	"contract": "./internal/contract/...",
}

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

// Commands are the programs a run starts.
type Commands interface {
	// Push pushes files as one commit on main to the empty repository at
	// remote, an HTTPS URL, authenticated with token.
	Push(ctx context.Context, remote, token string, files fs.FS) error
	// Build builds adp from the subtree dir into out.
	Build(ctx context.Context, dir, out string) error
	// Suite runs one suite in the subtree dir, with env added to the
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
	Checks []Check
	Dir    string // ADP's subtree in the checkout of the commit under test
	Log    io.Writer

	repo     string // the throwaway repository's name, once created
	setupTok string
}

func (r *Run) logf(format string, args ...any) { fmt.Fprintf(r.Log, format+"\n", args...) }

// Do runs the run's steps in order, completes each check and deletes the
// repository, pass or fail. It gives the run's outcome: the worst of the
// suites'.
func (r *Run) Do(ctx context.Context) Outcome {
	outcomes := r.do(ctx)
	worst := Outcome{Kind: Passed}
	for _, c := range r.Checks {
		o := outcomes[c.Suite]
		r.logf("%s: %s", c.Suite, title(o))
		r.complete(ctx, c, o)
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
	// 2. #51's S4 checks the rate-limit budget and the cap on runs here.

	// 3. The repository, marked.
	if err := r.create(ctx); err != nil {
		return all(Infra("creating the throwaway repository: %v", err))
	}
	// 4. Its setup, in this order, since the ruleset stops pushes to main.
	if err := r.setUp(ctx); err != nil {
		return all(Infra("setting up %s/%s: %v", r.Config.Org, r.repo, err))
	}
	// 5. adp, from the commit under test. #3 builds the release artifacts
	// here instead, and runs adp install from them.
	binDir, err := os.MkdirTemp("", "adp-remote-bin-")
	if err != nil {
		return all(Infra("building adp: %v", err))
	}
	defer os.RemoveAll(binDir)
	bin := filepath.Join(binDir, "adp")
	if err := r.Cmd.Build(ctx, r.Dir, bin); err != nil {
		return all(Infra("building adp from %s: %v", r.Commit, err))
	}
	// 6. The suites.
	env := r.suiteEnv(bin)
	out := map[string]Outcome{}
	for _, c := range r.Checks {
		r.logf("running the %s suite", c.Suite)
		out[c.Suite] = r.Cmd.Suite(ctx, r.Dir, c.Suite, env)
	}
	return out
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
	orgTok, err := r.API.Token(ctx, c.RunnerApp, c.orgInstallation(), nil, map[string]string{"administration": "write", "metadata": "read"})
	if err != nil {
		return fmt.Errorf("minting the Organization token: %w", err)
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
	r.logf("created %s/%s", c.Org, name)
	return r.API.Do(ctx, "token "+r.setupTok, http.MethodPut, r.repoPath()+"/topics", map[string]any{"names": []string{Topic}}, nil)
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
	if err := r.Cmd.Push(ctx, remote, r.setupTok, FirstCommit()); err != nil {
		return fmt.Errorf("pushing the first commit: %w", err)
	}
	// #51's S3 creates the live tests' fixtures here, before the ruleset.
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
	// #51's S3 opens the live tests' fixture PR here, after the ruleset.
	return nil
}

// suiteEnv is what the suites add to the environment. No App key reaches
// them: they get only the run's Setup token.
func (r *Run) suiteEnv(bin string) []string {
	return []string{
		"ADP_TEST_REPO=" + r.Config.Org + "/" + r.repo,
		"ADP_TEST_TOKEN=" + r.setupTok,
		"ADP_ASSIGNEES=" + strings.Join(r.Config.Assignees, ","),
		"ADP_THROWAWAY_VISIBILITY=" + r.Config.Visibility,
		"ADP_BIN=" + bin,
	}
}

// checksToken mints the Checks token: the dispatch App's, for the home
// repository, since only the App that created a check can complete it.
func (r *Run) checksToken(ctx context.Context) (string, error) {
	_, name, _ := strings.Cut(r.Config.HomeRepo, "/")
	return r.API.Token(ctx, r.Config.DispatchApp, r.Config.homeInstallation(), []string{name}, map[string]string{"checks": "write"})
}

func (r *Run) updateCheck(ctx context.Context, c Check, in map[string]any) {
	if c.ID == 0 {
		return
	}
	tok, err := r.checksToken(ctx)
	if err == nil {
		err = r.API.Do(ctx, "token "+tok, http.MethodPatch, fmt.Sprintf("/repos/%s/check-runs/%d", r.Config.HomeRepo, c.ID), in, nil)
	}
	if err != nil {
		r.logf("couldn't update the %s check (%d): %v", c.Suite, c.ID, err)
	}
}

// Rerun is the command that runs a suite again on demand, from the home
// repository.
func Rerun(commit, suite string) string {
	return fmt.Sprintf("gh workflow run adp-remote.yml -f commit=%s -f suites=%s", commit, suite)
}

func (r *Run) complete(ctx context.Context, c Check, o Outcome) {
	conclusion, title, summary := CheckResult(o, Rerun(r.Commit, c.Suite))
	if len(title) > 255 {
		title = title[:255]
	}
	r.updateCheck(ctx, c, map[string]any{"status": "completed", "conclusion": conclusion,
		"output": map[string]string{"title": title, "summary": summary}})
}

// CompleteAll completes every check of the run with o, as far as the
// configuration allows, logging what it can't complete.
func (r *Run) CompleteAll(ctx context.Context, o Outcome) {
	for _, c := range r.Checks {
		r.complete(ctx, c, o)
	}
}

// Finish runs as the runner job's last step, whatever happened before it: it
// deletes the run's repository if it remains and carries the mark, and
// completes any of the run's checks not yet completed, as an infrastructure
// failure. That covers a timeout and a cancelled job.
func (r *Run) Finish(ctx context.Context) error {
	c := r.Config
	var errs []error
	orgTok, err := r.API.Token(ctx, c.RunnerApp, c.orgInstallation(), nil, map[string]string{"administration": "write", "metadata": "read"})
	if err != nil {
		errs = append(errs, fmt.Errorf("minting the Organization token: %w", err))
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
	for _, chk := range r.Checks {
		if chk.ID == 0 {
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
			r.complete(ctx, chk, Infra("the run ended before it completed this check, such as by its job's timeout or a cancel"))
		}
	}
	return errors.Join(errs...)
}
