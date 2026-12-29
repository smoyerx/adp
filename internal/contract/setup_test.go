package contract

import (
	"encoding/json"
	"strings"
	"testing"
)

const goodWorkflow = `name: adp-check
on:
  pull_request:
    types: [opened, edited, synchronize, reopened]
  merge_group:
jobs:
  adp-check:
    if: github.event_name == 'pull_request'
    runs-on: ubuntu-latest
    steps:
      - run: echo ok
`

const goodRuleset = `{
  "name": "require adp-check", "target": "branch", "enforcement": "active",
  "conditions": {"ref_name": {"include": ["~DEFAULT_BRANCH"], "exclude": []}},
  "bypass_actors": [],
  "rules": [{"type": "required_status_checks",
    "parameters": {"required_status_checks": [{"context": "adp-check"}]}}]
}`

func ruleset(t *testing.T, edit func(m map[string]any)) Ruleset {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(goodRuleset), &m); err != nil {
		t.Fatal(err)
	}
	if edit != nil {
		edit(m)
	}
	b, _ := json.Marshal(m)
	var r Ruleset
	if err := json.Unmarshal(b, &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func goodSetup(t *testing.T) Setup {
	return Setup{
		DefaultBranch:  "main",
		Visibility:     "PUBLIC",
		Rulesets:       []Ruleset{ruleset(t, nil)},
		Workflow:       []byte(goodWorkflow),
		Labels:         []string{"bug", "adp:change", "adp:quickfix"},
		GhVersion:      "gh version 2.103.3 (2026-10-26)\nhttps://github.com/cli/cli/releases/tag/v2.103.3\n",
		Assignees:      []string{"org-owner", "machine-user", "someone"},
		WantAssignees:  []string{"machine-user", "org-owner"},
		IssueTemplates: []string{"bug.yml", "config.yml", "feature.md"},
	}
}

func TestProblems(t *testing.T) {
	tests := []struct {
		name string
		edit func(s *Setup)
		want string // a substring of the one problem expected; "" for none
	}{
		{"good setup", func(s *Setup) {}, ""},
		{"ruleset on refs/heads/main", func(s *Setup) {
			s.Rulesets = []Ruleset{ruleset(t, func(m map[string]any) {
				m["conditions"] = map[string]any{"ref_name": map[string]any{"include": []string{"refs/heads/main"}}}
			})}
		}, ""},
		{"ruleset on ~ALL", func(s *Setup) {
			s.Rulesets = []Ruleset{ruleset(t, func(m map[string]any) {
				m["conditions"] = map[string]any{"ref_name": map[string]any{"include": []string{"~ALL"}}}
			})}
		}, ""},
		{"newer gh", func(s *Setup) { s.GhVersion = "gh version 2.110.0 (2027-01-01)" }, ""},
		{"private", func(s *Setup) { s.Visibility = "PRIVATE" }, "isn't public"},
		{"private, as configured", func(s *Setup) { s.Visibility, s.WantVisibility = "PRIVATE", "PRIVATE" }, ""},
		{"public, configured private", func(s *Setup) { s.WantVisibility = "PRIVATE" }, "isn't private"},
		{"no ruleset", func(s *Setup) { s.Rulesets = nil }, "no active ruleset"},
		{"ruleset disabled", func(s *Setup) {
			s.Rulesets = []Ruleset{ruleset(t, func(m map[string]any) { m["enforcement"] = "disabled" })}
		}, "no active ruleset"},
		{"ruleset in evaluate mode", func(s *Setup) {
			s.Rulesets = []Ruleset{ruleset(t, func(m map[string]any) { m["enforcement"] = "evaluate" })}
		}, "no active ruleset"},
		{"ruleset on another branch", func(s *Setup) {
			s.Rulesets = []Ruleset{ruleset(t, func(m map[string]any) {
				m["conditions"] = map[string]any{"ref_name": map[string]any{"include": []string{"refs/heads/dev"}}}
			})}
		}, "no active ruleset"},
		{"default branch excluded", func(s *Setup) {
			s.Rulesets = []Ruleset{ruleset(t, func(m map[string]any) {
				m["conditions"] = map[string]any{"ref_name": map[string]any{"include": []string{"~ALL"}, "exclude": []string{"~DEFAULT_BRANCH"}}}
			})}
		}, "no active ruleset"},
		{"tag ruleset", func(s *Setup) {
			s.Rulesets = []Ruleset{ruleset(t, func(m map[string]any) { m["target"] = "tag" })}
		}, "no active ruleset"},
		{"another check required", func(s *Setup) {
			s.Rulesets = []Ruleset{ruleset(t, func(m map[string]any) {
				m["rules"] = []any{map[string]any{"type": "required_status_checks",
					"parameters": map[string]any{"required_status_checks": []any{map[string]any{"context": "build"}}}}}
			})}
		}, "no active ruleset"},
		{"bypass actor", func(s *Setup) {
			s.Rulesets = []Ruleset{ruleset(t, func(m map[string]any) {
				m["bypass_actors"] = []any{map[string]any{"actor_type": "RepositoryRole", "actor_id": 5}}
			})}
		}, "has bypass actors"},
		{"bypass actors hidden", func(s *Setup) {
			s.Rulesets = []Ruleset{ruleset(t, func(m map[string]any) { delete(m, "bypass_actors") })}
		}, "Administration"},
		{"workflow missing", func(s *Setup) { s.Workflow = nil }, "adp-check.yml"},
		{"workflow not YAML", func(s *Setup) { s.Workflow = []byte("jobs: [") }, "adp-check.yml"},
		{"workflow without the job", func(s *Setup) {
			s.Workflow = []byte(strings.Replace(goodWorkflow, "  adp-check:", "  check:", 1))
		}, "adp-check.yml"},
		{"workflow without edited", func(s *Setup) {
			s.Workflow = []byte(strings.Replace(goodWorkflow, "edited, ", "", 1))
		}, "adp-check.yml"},
		{"workflow without merge_group", func(s *Setup) {
			s.Workflow = []byte(strings.Replace(goodWorkflow, "  merge_group:\n", "", 1))
		}, "doesn't run on merge_group"},
		{"workflow that runs its job on merge_group", func(s *Setup) {
			s.Workflow = []byte(strings.Replace(goodWorkflow, "    if: github.event_name == 'pull_request'\n", "", 1))
		}, "isn't skipped on merge_group"},
		{"label missing", func(s *Setup) { s.Labels = []string{"adp:change"} }, "adp:quickfix"},
		{"old gh", func(s *Setup) { s.GhVersion = "gh version 2.99.0 (2026-06-01)" }, "2.103.3"},
		{"unreadable gh version", func(s *Setup) { s.GhVersion = "" }, "2.103.3"},
		{"assignee differs only in case", func(s *Setup) { s.Assignees = []string{"Org-Owner", "Machine-User"} }, ""},
		{"machine user not assignable", func(s *Setup) { s.Assignees = []string{"org-owner"} }, `"machine-user"`},
		{"two assignees not configured", func(s *Setup) { s.WantAssignees = []string{"machine-user"} }, "ADP_ASSIGNEES"},
		{"same assignee twice", func(s *Setup) { s.WantAssignees = []string{"machine-user", "Machine-User"} }, "ADP_ASSIGNEES"},
		{"issue form as .yaml", func(s *Setup) { s.IssueTemplates = []string{"bug.yaml", "config.yml", "feature.md"} }, ""},
		{"no issue templates", func(s *Setup) { s.IssueTemplates = nil }, "ISSUE_TEMPLATE"},
		{"no issue form", func(s *Setup) { s.IssueTemplates = []string{"config.yml", "feature.md"} }, "ISSUE_TEMPLATE"},
		{"no Markdown template", func(s *Setup) { s.IssueTemplates = []string{"bug.yml", "config.yml"} }, "ISSUE_TEMPLATE"},
		{"no config.yml", func(s *Setup) { s.IssueTemplates = []string{"bug.yml", "feature.md"} }, "ISSUE_TEMPLATE"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := goodSetup(t)
			tt.edit(&s)
			got := s.Problems()
			if tt.want == "" {
				if len(got) != 0 {
					t.Fatalf("want no problems, got %q", got)
				}
				return
			}
			if len(got) != 1 || !strings.Contains(got[0], tt.want) {
				t.Fatalf("want one problem containing %q, got %q", tt.want, got)
			}
			if !strings.Contains(got[0], "cmd/adp-remote/README.md") {
				t.Errorf("problem %q doesn't point to adp-remote's README", got[0])
			}
		})
	}
}

func TestProblemsListsEveryProblem(t *testing.T) {
	s := goodSetup(t)
	s.Visibility, s.Rulesets, s.Workflow = "PRIVATE", nil, nil
	if got := s.Problems(); len(got) != 3 {
		t.Fatalf("want 3 problems, got %q", got)
	}
}
