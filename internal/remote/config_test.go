package remote

import (
	"strings"
	"testing"
)

// R5: a missing or malformed configuration is a problem naming what's
// missing.
func TestLoadConfigProblems(t *testing.T) {
	tests := []struct {
		name string
		edit func(env map[string]string)
		want string // a substring of the one problem expected; "" for none
	}{
		{"well formed", func(map[string]string) {}, ""},
		{"private", func(e map[string]string) { e["ADP_THROWAWAY_VISIBILITY"] = "private" }, ""},
		{"assignees with spaces", func(e map[string]string) { e["ADP_ASSIGNEES"] = "machine-user org-owner" }, ""},
		{"no home repository", func(e map[string]string) { delete(e, "ADP_HOME_REPO") }, "ADP_HOME_REPO"},
		{"home repository not owner/name", func(e map[string]string) { e["ADP_HOME_REPO"] = "home" }, "ADP_HOME_REPO"},
		{"no runner App client ID", func(e map[string]string) { delete(e, "ADP_RUNNER_APP_CLIENT_ID") }, "ADP_RUNNER_APP_CLIENT_ID"},
		{"no runner App key", func(e map[string]string) { delete(e, "ADP_RUNNER_APP_KEY") }, "ADP_RUNNER_APP_KEY"},
		{"runner App key not a key", func(e map[string]string) { e["ADP_RUNNER_APP_KEY"] = "secret" }, "ADP_RUNNER_APP_KEY"},
		{"no dispatch App client ID", func(e map[string]string) { delete(e, "ADP_DISPATCH_APP_CLIENT_ID") }, "ADP_DISPATCH_APP_CLIENT_ID"},
		{"no dispatch App key", func(e map[string]string) { delete(e, "ADP_DISPATCH_APP_KEY") }, "ADP_DISPATCH_APP_KEY"},
		{"one assignee", func(e map[string]string) { e["ADP_ASSIGNEES"] = "machine-user" }, "ADP_ASSIGNEES"},
		{"no assignees", func(e map[string]string) { delete(e, "ADP_ASSIGNEES") }, "ADP_ASSIGNEES"},
		{"bad visibility", func(e map[string]string) { e["ADP_THROWAWAY_VISIBILITY"] = "internal" }, "ADP_THROWAWAY_VISIBILITY"},
		{"not in Actions", func(e map[string]string) { delete(e, "GITHUB_RUN_ID") }, "GITHUB_RUN_ID"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := testEnv(t)
			tt.edit(env)
			cfg, got := LoadConfig(func(k string) string { return env[k] })
			if tt.want == "" {
				if len(got) != 0 {
					t.Fatalf("want no problems, got %q", got)
				}
				return
			}
			if len(got) != 1 || !strings.Contains(got[0], tt.want) {
				t.Fatalf("want one problem naming %q, got %q", tt.want, got)
			}
			_ = cfg
		})
	}
}

func TestLoadConfigReadsEverything(t *testing.T) {
	env := testEnv(t)
	cfg, _ := LoadConfig(func(k string) string { return env[k] })
	if cfg.Org != "test-org" || cfg.RunnerRepo != "test-org/adp-runner" || cfg.HomeRepo != "home-owner/home" ||
		cfg.Visibility != "public" || cfg.RepoName() != "adp-run-900-1" ||
		strings.Join(cfg.Assignees, " ") != "machine-user org-owner" ||
		cfg.APIURL != "https://api.github.com" || cfg.ServerURL != "https://github.com" {
		t.Errorf("config %+v", cfg)
	}
}

// R5: each App must be installed where it must be, with the permissions
// adp-remote's README gives it.
func TestCheckConfig(t *testing.T) {
	tests := []struct {
		name string
		edit func(f *fakeGitHub)
		want string // a substring of the one problem expected; "" for none
	}{
		{"installed as the README says", func(*fakeGitHub) {}, ""},
		{"an App's client ID or key is wrong", func(f *fakeGitHub) {
			f.on("GET /app", 401, `{"message":"A JSON web token could not be decoded"}`)
		}, "ADP_RUNNER_APP_CLIENT_ID"},
		{"runner App not installed", func(f *fakeGitHub) {
			delete(f.routes, "GET /orgs/test-org/installation")
		}, "runner App isn't installed on test-org"},
		{"runner App on selected repositories", func(f *fakeGitHub) {
			f.on("GET /orgs/test-org/installation", 200, map[string]any{"id": 101, "repository_selection": "selected", "permissions": RunnerPermissions})
		}, "all repositories"},
		{"runner App without Workflows", func(f *fakeGitHub) {
			p := map[string]string{}
			for k, v := range RunnerPermissions {
				p[k] = v
			}
			delete(p, "workflows")
			f.on("GET /orgs/test-org/installation", 200, map[string]any{"id": 101, "repository_selection": "all", "permissions": p})
		}, "workflows: write"},
		{"runner App without Commit statuses", func(f *fakeGitHub) {
			p := map[string]string{}
			for k, v := range RunnerPermissions {
				p[k] = v
			}
			delete(p, "statuses")
			f.on("GET /orgs/test-org/installation", 200, map[string]any{"id": 101, "repository_selection": "all", "permissions": p})
		}, "statuses: write"},
		{"runner App with Issues read only", func(f *fakeGitHub) {
			p := map[string]string{}
			for k, v := range RunnerPermissions {
				p[k] = v
			}
			p["issues"] = "read"
			f.on("GET /orgs/test-org/installation", 200, map[string]any{"id": 101, "repository_selection": "all", "permissions": p})
		}, "issues: write"},
		{"dispatch App not on the home repository", func(f *fakeGitHub) {
			delete(f.routes, "GET /repos/home-owner/home/installation")
		}, "dispatch App isn't installed on home-owner/home"},
		{"dispatch App without Contents", func(f *fakeGitHub) {
			f.on("GET /repos/home-owner/home/installation", 200, map[string]any{"id": 202, "permissions": map[string]string{"checks": "write"}})
		}, "contents: read"},
		{"dispatch App without Actions on the home repository", func(f *fakeGitHub) {
			f.on("GET /repos/home-owner/home/installation", 200, map[string]any{"id": 202,
				"permissions": map[string]string{"checks": "write", "contents": "read"}})
		}, "actions: read"},
		{"dispatch App not on the runner repository", func(f *fakeGitHub) {
			delete(f.routes, "GET /repos/test-org/adp-runner/installation")
		}, "dispatch App isn't installed on test-org/adp-runner"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeGitHub(t)
			installEverything(f)
			tt.edit(f)
			got := CheckConfig(ctx, f.api(), testConfig(t, f))
			if tt.want == "" {
				if len(got) != 0 {
					t.Fatalf("want no problems, got %q", got)
				}
				return
			}
			if len(got) == 0 || !strings.Contains(strings.Join(got, "\n"), tt.want) {
				t.Fatalf("want a problem naming %q, got %q", tt.want, got)
			}
			for _, r := range f.got {
				if r.Method != "GET" {
					t.Errorf("CheckConfig sent %s %s; it only reads", r.Method, r.Path)
				}
			}
		})
	}
}
