package adp_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/smoyerx/adp/internal/remote"
)

// alertGh stands in for gh in the dispatch-alert job. It logs each call to
// $FAKE/log, and answers issue list with $OPEN, the open alert issue's
// number, or nothing.
const alertGh = `#!/bin/sh
printf '%s\n' "$*" >>"$FAKE/log"
if [ "$1 $2" = "issue list" ]; then echo "$OPEN"; fi
`

// #176: when the weekly run's dispatch job fails, no check may exist for the
// alert job to see, so a job of its own opens the contract alert issue, or
// comments on it. The daily sweep's failure raises none, since the release
// gate would take it for a contract failure.
func TestFailedWeeklyDispatchRaisesAlert(t *testing.T) {
	data, err := os.ReadFile(".github/workflows/adp-remote.yml")
	if err != nil {
		t.Fatal(err)
	}
	var workflow struct {
		On struct {
			Schedule []struct {
				Cron string `yaml:"cron"`
			} `yaml:"schedule"`
		} `yaml:"on"`
		Jobs map[string]struct {
			Needs string            `yaml:"needs"`
			If    string            `yaml:"if"`
			Env   map[string]string `yaml:"env"`
			Steps []struct {
				Run string `yaml:"run"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(data, &workflow); err != nil {
		t.Fatal(err)
	}
	job, ok := workflow.Jobs["dispatch-alert"]
	if !ok {
		t.Fatal("adp-remote.yml has no dispatch-alert job")
	}
	if job.Needs != "dispatch" {
		t.Errorf("the job needs %q, want dispatch", job.Needs)
	}
	// The weekly run is the first schedule, and the sweep the second.
	if len(workflow.On.Schedule) != 2 {
		t.Fatalf("schedules %v, want the weekly run and the sweep", workflow.On.Schedule)
	}
	sweep := workflow.On.Schedule[1].Cron
	want := "failure() && github.event_name == 'schedule' && github.event.schedule != '" + sweep + "'"
	if got := strings.Join(strings.Fields(job.If), " "); got != want {
		t.Errorf("the job's condition is %q, want %q", got, want)
	}
	if got := job.Env["TITLE"]; got != remote.ContractAlertTitle {
		t.Errorf("the issue's title is %q, want the one the release gate reads, %q", got, remote.ContractAlertTitle)
	}
	if len(job.Steps) != 1 || job.Steps[0].Run == "" {
		t.Fatalf("the job's steps are %+v, want one script", job.Steps)
	}

	for _, tt := range []struct{ name, open, want, not string }{
		{"none open", "", "issue create -R home-owner/home --title " + remote.ContractAlertTitle, "issue comment"},
		{"one open", "300", "issue comment 300 -R home-owner/home", "issue create"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(alertGh), 0o755); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("sh", "-e", "-c", job.Steps[0].Run)
			cmd.Env = append(os.Environ(), "PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"),
				"FAKE="+dir, "OPEN="+tt.open, "TITLE="+job.Env["TITLE"],
				"GITHUB_SERVER_URL=https://github.com", "GITHUB_REPOSITORY=home-owner/home", "GITHUB_RUN_ID=7")
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%v:\n%s", err, out)
			}
			log, err := os.ReadFile(filepath.Join(dir, "log"))
			if err != nil {
				t.Fatal(err)
			}
			got := string(log)
			if !strings.Contains(got, tt.want) || strings.Contains(got, tt.not) {
				t.Errorf("gh calls:\n%swant %q, and no %q", got, tt.want, tt.not)
			}
			if url := "https://github.com/home-owner/home/actions/runs/7"; !strings.Contains(got, url) {
				t.Errorf("gh calls:\n%swant a link to the run, %s", got, url)
			}
		})
	}
}
