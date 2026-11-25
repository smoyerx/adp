package remote

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
)

// Config is a run's configuration: the runner repository's Actions
// variables and secrets (cmd/adp-remote/README.md, Configuration), and what
// Actions gives every job.
type Config struct {
	HomeRepo    string // ADP_HOME_REPO, owner/name
	HomePath    string // ADP_HOME_PATH, ADP's subtree in it
	RunnerApp   App    // ADP_RUNNER_APP_ID, ADP_RUNNER_APP_KEY
	DispatchApp App    // ADP_DISPATCH_APP_ID, ADP_DISPATCH_APP_KEY
	Assignees   []string
	Visibility  string // public or private

	RunnerRepo string // GITHUB_REPOSITORY, owner/name
	Org        string // the test organization, the runner repository's owner
	RunID      string // GITHUB_RUN_ID
	RunAttempt string // GITHUB_RUN_ATTEMPT
	APIURL     string // GITHUB_API_URL
	ServerURL  string // GITHUB_SERVER_URL
}

// RepoName is the run's throwaway repository's name.
func (c Config) RepoName() string { return RepoName(c.RunID, c.RunAttempt) }

// LoadConfig reads the configuration from getenv, and lists every problem
// with it, each naming the variable or secret.
func LoadConfig(getenv func(string) string) (Config, []string) {
	var p []string
	get := func(name string) string {
		v := strings.TrimSpace(getenv(name))
		if v == "" {
			p = append(p, name+" isn't set")
		}
		return v
	}
	repo := func(name string) string {
		v := get(name)
		if owner, n, ok := strings.Cut(v, "/"); v != "" && (!ok || owner == "" || n == "" || strings.Contains(n, "/")) {
			p = append(p, fmt.Sprintf("%s is %q, not owner/name", name, v))
		}
		return v
	}
	app := func(prefix string) App {
		a := App{ID: get(prefix + "_ID")}
		if k := get(prefix + "_KEY"); k != "" {
			key, err := ParseKey([]byte(k))
			if err != nil {
				p = append(p, fmt.Sprintf("%s_KEY isn't the App's private key: %v", prefix, err))
			}
			a.Key = key
		}
		return a
	}
	c := Config{
		HomeRepo:    repo("ADP_HOME_REPO"),
		HomePath:    get("ADP_HOME_PATH"),
		RunnerApp:   app("ADP_RUNNER_APP"),
		DispatchApp: app("ADP_DISPATCH_APP"),
		RunnerRepo:  repo("GITHUB_REPOSITORY"),
		RunID:       get("GITHUB_RUN_ID"),
		RunAttempt:  get("GITHUB_RUN_ATTEMPT"),
		APIURL:      strings.TrimSpace(getenv("GITHUB_API_URL")),
		ServerURL:   strings.TrimSpace(getenv("GITHUB_SERVER_URL")),
	}
	c.Org, _, _ = strings.Cut(c.RunnerRepo, "/")
	if c.APIURL == "" {
		c.APIURL = "https://api.github.com"
	}
	if c.ServerURL == "" {
		c.ServerURL = "https://github.com"
	}
	c.Assignees = strings.Fields(strings.ReplaceAll(getenv("ADP_ASSIGNEES"), ",", " "))
	if len(c.Assignees) != 2 || strings.EqualFold(c.Assignees[0], c.Assignees[1]) {
		p = append(p, fmt.Sprintf("ADP_ASSIGNEES must name two different logins, the machine user's and the human member's, and names %q", c.Assignees))
	}
	switch v := strings.ToLower(strings.TrimSpace(getenv("ADP_THROWAWAY_VISIBILITY"))); v {
	case "", "public":
		c.Visibility = "public"
	case "private":
		c.Visibility = "private"
	default:
		p = append(p, fmt.Sprintf("ADP_THROWAWAY_VISIBILITY is %q, not public or private", v))
	}
	return c, p
}

// RunnerPermissions are the runner App's permissions, which the Setup
// token is narrowed to (cmd/adp-remote/README.md): its repository
// permissions, and the organization permission members, without which
// GitHub counts no member with a private membership as assignable.
var RunnerPermissions = map[string]string{
	"members":        "read",
	"administration": "write",
	"contents":       "write",
	"issues":         "write",
	"pull_requests":  "write",
	"workflows":      "write",
	"actions":        "read",
	"metadata":       "read",
}

// The dispatch App's permissions this run needs: on the home repository, to
// check out the commit and complete its checks, and on the runner
// repository, where the home repository dispatches the runner.
var (
	dispatchHomePermissions   = map[string]string{"checks": "write", "contents": "read"}
	dispatchRunnerPermissions = map[string]string{"actions": "write"}
)

func (c Config) orgInstallation() string { return "/orgs/" + c.Org + "/installation" }
func (c Config) homeInstallation() string {
	return "/repos/" + c.HomeRepo + "/installation"
}

// CheckConfig checks, by reading GitHub only, that each App is installed
// where it must be, with the permissions it needs (R5). Each problem names
// what's missing. Run it on a configuration LoadConfig found no problem
// with.
func CheckConfig(ctx context.Context, api *API, c Config) []string {
	var p []string
	for _, a := range []struct {
		name, vars string
		app        App
	}{{"runner", "ADP_RUNNER_APP_ID and ADP_RUNNER_APP_KEY", c.RunnerApp}, {"dispatch", "ADP_DISPATCH_APP_ID and ADP_DISPATCH_APP_KEY", c.DispatchApp}} {
		if err := api.AsApp(ctx, a.app, http.MethodGet, "/app", nil, nil); err != nil {
			p = append(p, fmt.Sprintf("%s aren't a GitHub App's id and private key (%v)", a.vars, err))
		}
	}
	if len(p) > 0 {
		return p
	}
	check := func(app App, name, account, path string, want map[string]string, all bool) {
		inst, err := api.Installation(ctx, app, path)
		switch {
		case IsStatus(err, http.StatusNotFound):
			p = append(p, fmt.Sprintf("the %s App isn't installed on %s", name, account))
			return
		case err != nil:
			p = append(p, fmt.Sprintf("reading the %s App's installation on %s: %v", name, account, err))
			return
		}
		if all && inst.RepositorySelection != "all" {
			p = append(p, fmt.Sprintf("the %s App is installed on some of %s's repositories, and must be on all repositories", name, account))
		}
		if missing := missingPermissions(inst.Permissions, want); len(missing) > 0 {
			p = append(p, fmt.Sprintf("the %s App's installation on %s lacks %s", name, account, strings.Join(missing, ", ")))
		}
	}
	check(c.RunnerApp, "runner", c.Org, c.orgInstallation(), RunnerPermissions, true)
	check(c.DispatchApp, "dispatch", c.HomeRepo, c.homeInstallation(), dispatchHomePermissions, false)
	check(c.DispatchApp, "dispatch", c.RunnerRepo, "/repos/"+c.RunnerRepo+"/installation", dispatchRunnerPermissions, false)
	return p
}

// missingPermissions lists, as "name: level", each permission in want that
// have doesn't grant. Write grants read.
func missingPermissions(have, want map[string]string) []string {
	var out []string
	for name, level := range want {
		h := have[name]
		if h != level && !(level == "read" && h == "write") {
			out = append(out, name+": "+level)
		}
	}
	slices.Sort(out)
	return out
}
