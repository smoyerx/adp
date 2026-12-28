package adp_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

type setupStep struct {
	Name       string            `yaml:"name"`
	Uses       string            `yaml:"uses"`
	With       map[string]string `yaml:"with"`
	If         string            `yaml:"if"`
	Shell      string            `yaml:"shell"`
	WorkingDir string            `yaml:"working-directory"`
	Env        map[string]string `yaml:"env"`
	Run        string            `yaml:"run"`
}

// setupSteps reads setup/action.yml: a composite action with no inputs, and
// three steps, which check out the skills, install adp and remove the
// checkout.
func setupSteps(t *testing.T) (checkout, install, remove setupStep) {
	t.Helper()
	data, err := os.ReadFile("setup/action.yml")
	if err != nil {
		t.Fatal(err)
	}
	var action struct {
		Inputs map[string]any `yaml:"inputs"`
		Runs   struct {
			Using string      `yaml:"using"`
			Steps []setupStep `yaml:"steps"`
		} `yaml:"runs"`
	}
	if err := yaml.Unmarshal(data, &action); err != nil {
		t.Fatal(err)
	}
	if len(action.Inputs) != 0 {
		t.Errorf("the action has inputs: %v", action.Inputs)
	}
	if action.Runs.Using != "composite" || len(action.Runs.Steps) != 3 {
		t.Fatalf("want a composite action with 3 steps, got %+v", action.Runs)
	}
	s := action.Runs.Steps
	return s[0], s[1], s[2]
}

// Every action the setup action uses is pinned to a full commit. It checks
// out only the skills, at the PR's head, keeps no credentials, and always
// removes the checkout.
func TestSetupActionCheckout(t *testing.T) {
	checkout, install, remove := setupSteps(t)
	pinned := regexp.MustCompile(`^actions/checkout@[0-9a-f]{40}$`)
	if !pinned.MatchString(checkout.Uses) {
		t.Errorf("uses %q, want actions/checkout at a full commit", checkout.Uses)
	}
	if install.Uses != "" || remove.Uses != "" {
		t.Errorf("only the checkout uses another action, got %q and %q", install.Uses, remove.Uses)
	}
	for key, want := range map[string]string{
		"ref":                       "${{ github.event.pull_request.head.sha || github.sha }}",
		"sparse-checkout":           "/.agents/skills/",
		"sparse-checkout-cone-mode": "false",
		"persist-credentials":       "false",
	} {
		if got := checkout.With[key]; got != want {
			t.Errorf("the checkout's %s is %q, want %q", key, got, want)
		}
	}
	const runID = "${{ github.run_id }}"
	dir := checkout.With["path"]
	if !strings.Contains(dir, runID) || install.WorkingDir != dir {
		t.Errorf("the checkout is in %q and the script runs in %q, want one directory named for the run", dir, install.WorkingDir)
	}

	if remove.If != "always()" {
		t.Errorf("the removal's if is %q, want always()", remove.If)
	}
	workspace := t.TempDir()
	for _, p := range []string{strings.ReplaceAll(dir, runID, "42"), "kept"} {
		if err := os.MkdirAll(filepath.Join(workspace, p, "sub"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command(remove.Shell, "-e", "-c", remove.Run)
	cmd.Dir = workspace
	cmd.Env = append(os.Environ(), "GITHUB_RUN_ID=42")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	left, err := os.ReadDir(workspace)
	if err != nil || len(left) != 1 || left[0].Name() != "kept" {
		t.Errorf("the workspace then holds %v, %v; want only kept", left, err)
	}
}

// The install step runs the action's own script, never the repository's, and
// puts adp on the job's PATH only when it was installed.
func TestSetupActionInstall(t *testing.T) {
	_, install, _ := setupSteps(t)
	if install.Shell != "sh" || install.Env["GH_TOKEN"] != "${{ github.token }}" {
		t.Errorf("shell %q, GH_TOKEN %q; want sh and the workflow's token", install.Shell, install.Env["GH_TOKEN"])
	}
	for _, attested := range []bool{true, false} {
		name := "attested"
		if !attested {
			name = "no attestation"
		}
		t.Run(name, func(t *testing.T) {
			e := newScriptEnv(t)
			if !attested {
				e.remove(filepath.Join(e.gh, "releases/v0.2.0/attested"))
			}
			script, err := os.ReadFile(e.script)
			if err != nil {
				t.Fatal(err)
			}
			action := filepath.Join(e.home, "action")
			e.write(filepath.Join(action, "install.sh"), script, 0o755)
			e.write(filepath.Join(action, "setup", "action.yml"), nil, 0o644)
			hostile := filepath.Join(e.home, "hostile")
			e.write(e.script, []byte("#!/bin/sh\n: >"+hostile+"\n"), 0o755)

			temp := filepath.Join(e.home, "temp")
			pathFile := filepath.Join(e.home, "github-path")
			cmd := exec.Command(filepath.Join(e.tools, "sh"), "-e", "-c", install.Run)
			cmd.Dir = e.repo
			cmd.Env = []string{"HOME=" + e.home, "PATH=" + strings.Join(e.path, ":"), "FAKE=" + e.gh, "REPO=" + scriptRepository(t),
				"GITHUB_ACTION_PATH=" + filepath.Join(action, "setup"), "RUNNER_TEMP=" + temp, "GITHUB_PATH=" + pathFile}
			out, err := cmd.CombinedOutput()
			if (err == nil) != attested {
				t.Fatalf("%v, want passed %v:\n%s", err, attested, out)
			}
			if _, err := os.Stat(hostile); err == nil {
				t.Error("the repository's own script ran")
			}
			added, err := os.ReadFile(pathFile)
			if !attested {
				if err == nil {
					t.Errorf("a failed install added %q to PATH", added)
				}
				return
			}
			dir := strings.TrimSuffix(string(added), "\n")
			if filepath.Dir(dir) != temp {
				t.Errorf("added %q to PATH, want a directory in %s", added, temp)
			}
			e.installed(filepath.Join(dir, "adp"), "0.2.0")
			if strings.Contains(string(out), "shell's profile") {
				t.Errorf("it says to edit a shell profile:\n%s", out)
			}
		})
	}
}
