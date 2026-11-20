// Package contract is the GitHub contract suite (spec §2.11): tests, run by
// hand with the `contract` build tag, that GitHub and gh still behave the way
// ADP assumes. This file holds the check of the scratch repository's setup,
// which has no build tag so its own tests run offline. See README.md.
package contract

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// MinGhVersion is the oldest gh ADP supports (spec §2.11).
const MinGhVersion = "2.103.3"

// Labels the scratch repository must have.
var requiredLabels = []string{"adp:change", "adp:quickfix"}

// Setup is what the suite needs to know about the scratch repository before
// it runs, as read from GitHub with the suite's token.
type Setup struct {
	DefaultBranch string
	Visibility    string    // GraphQL's PUBLIC, PRIVATE or INTERNAL
	Rulesets      []Ruleset // each ruleset's REST detail
	Workflow      []byte    // .github/workflows/adp-check.yml on the default branch; nil if missing
	Labels        []string
	GhVersion     string   // the output of `gh --version`
	Viewer        string   // the token's login
	Assignees     []string // the logins that can be assigned to the repository's issues
	// IssueTemplates is the file names in .github/ISSUE_TEMPLATE/ on the
	// default branch; nil if the directory is missing.
	IssueTemplates []string
}

// OtherAssignee is the first assignable login that isn't the token's, or
// "" when there's none.
func (s Setup) OtherAssignee() string {
	for _, a := range s.Assignees {
		if !strings.EqualFold(a, s.Viewer) {
			return a
		}
	}
	return ""
}

// Ruleset is the part of a REST repository ruleset the check reads.
type Ruleset struct {
	Name        string `json:"name"`
	Target      string `json:"target"`
	Enforcement string `json:"enforcement"`
	Conditions  struct {
		RefName struct {
			Include []string `json:"include"`
			Exclude []string `json:"exclude"`
		} `json:"ref_name"`
	} `json:"conditions"`
	// BypassActors is nil when GitHub didn't return the field, which it
	// does when the token can't administer the repository.
	BypassActors *[]json.RawMessage `json:"bypass_actors"`
	Rules        []struct {
		Type       string `json:"type"`
		Parameters struct {
			RequiredStatusChecks []struct {
				Context string `json:"context"`
			} `json:"required_status_checks"`
		} `json:"parameters"`
	} `json:"rules"`
}

// Problems lists everything wrong with the setup, one sentence each, each
// pointing to the README step that fixes it. No problems means the suite
// can run.
func (s Setup) Problems() []string {
	var p []string
	if s.Visibility != "PUBLIC" {
		p = append(p, fmt.Sprintf("the scratch repository isn't public (it's %s), so rulesets may not apply on GitHub Free: see README, step 1", s.Visibility))
	}
	if msg := s.rulesetProblem(); msg != "" {
		p = append(p, msg)
	}
	if msg := s.workflowProblem(); msg != "" {
		p = append(p, msg)
	}
	for _, l := range requiredLabels {
		if !slices.Contains(s.Labels, l) {
			p = append(p, fmt.Sprintf("the scratch repository has no %q label: see README, step 2", l))
		}
	}
	if s.OtherAssignee() == "" {
		p = append(p, "the scratch repository has no assignable user other than the token's: see README, step 6")
	}
	if msg := s.issueTemplatesProblem(); msg != "" {
		p = append(p, msg)
	}
	if !atLeast(s.GhVersion, MinGhVersion) {
		p = append(p, fmt.Sprintf("gh %s or later is needed, and `gh --version` says %q: see README, Running", MinGhVersion, firstLine(s.GhVersion)))
	}
	return p
}

// rulesetProblem checks for an active branch ruleset on the default branch
// that requires adp-check and has no bypass actors.
func (s Setup) rulesetProblem() string {
	var hidden, bypassed string
	for _, r := range s.Rulesets {
		if r.Enforcement != "active" || r.Target != "branch" || !s.appliesToDefault(r) || !requiresCheck(r) {
			continue
		}
		switch {
		case r.BypassActors == nil:
			hidden = r.Name
		case len(*r.BypassActors) > 0:
			bypassed = r.Name
		default:
			return ""
		}
	}
	switch {
	case bypassed != "":
		return fmt.Sprintf("ruleset %q has bypass actors; the suite needs one with none: see README, step 4", bypassed)
	case hidden != "":
		return fmt.Sprintf("can't see ruleset %q's bypass actors: give the token Administration read access, see README, step 5", hidden)
	}
	return "no active ruleset on the default branch requires the adp-check status check: see README, step 4"
}

func (s Setup) appliesToDefault(r Ruleset) bool {
	matches := func(pats []string) bool {
		for _, pat := range pats {
			if pat == "~ALL" || pat == "~DEFAULT_BRANCH" || pat == "refs/heads/"+s.DefaultBranch {
				return true
			}
		}
		return false
	}
	return matches(r.Conditions.RefName.Include) && !matches(r.Conditions.RefName.Exclude)
}

func requiresCheck(r Ruleset) bool {
	for _, rule := range r.Rules {
		if rule.Type != "required_status_checks" {
			continue
		}
		for _, c := range rule.Parameters.RequiredStatusChecks {
			if c.Context == "adp-check" {
				return true
			}
		}
	}
	return false
}

// workflowProblem checks the stub adp-check workflow: a job named adp-check
// run on pull_request opened, edited, synchronize and reopened.
func (s Setup) workflowProblem() string {
	const fix = "see README, step 3"
	if s.Workflow == nil {
		return "the default branch has no .github/workflows/adp-check.yml: " + fix
	}
	var wf struct {
		On struct {
			PullRequest struct {
				Types []string `yaml:"types"`
			} `yaml:"pull_request"`
		} `yaml:"on"`
		Jobs map[string]any `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(s.Workflow, &wf); err != nil {
		return fmt.Sprintf(".github/workflows/adp-check.yml doesn't parse (%v): %s", err, fix)
	}
	if _, ok := wf.Jobs["adp-check"]; !ok {
		return ".github/workflows/adp-check.yml has no job named adp-check: " + fix
	}
	for _, typ := range []string{"opened", "edited", "synchronize", "reopened"} {
		if !slices.Contains(wf.On.PullRequest.Types, typ) {
			return fmt.Sprintf(".github/workflows/adp-check.yml doesn't run on pull_request %q: %s", typ, fix)
		}
	}
	return ""
}

// issueTemplatesProblem checks .github/ISSUE_TEMPLATE/ for what adp
// capture's contract test needs (#86's design, Test seams): an issue form, a
// Markdown template and config.yml.
func (s Setup) issueTemplatesProblem() string {
	var form, markdown, config bool
	for _, name := range s.IssueTemplates {
		switch n := strings.ToLower(name); {
		case n == "config.yml":
			config = true
		case strings.HasSuffix(n, ".yml") || strings.HasSuffix(n, ".yaml"):
			form = true
		case strings.HasSuffix(n, ".md"):
			markdown = true
		}
	}
	var missing []string
	if !form {
		missing = append(missing, "an issue form")
	}
	if !markdown {
		missing = append(missing, "a Markdown template")
	}
	if !config {
		missing = append(missing, "config.yml")
	}
	if len(missing) == 0 {
		return ""
	}
	return fmt.Sprintf("the default branch's .github/ISSUE_TEMPLATE/ has no %s: see README, step 7", strings.Join(missing, ", "))
}

var versionRE = regexp.MustCompile(`(\d+)\.(\d+)\.(\d+)`)

// atLeast reports whether the first version in out is min or later.
func atLeast(out, min string) bool {
	have, want := versionRE.FindStringSubmatch(out), versionRE.FindStringSubmatch(min)
	if have == nil {
		return false
	}
	for i := 1; i <= 3; i++ {
		h, _ := strconv.Atoi(have[i])
		w, _ := strconv.Atoi(want[i])
		if h != w {
			return h > w
		}
	}
	return true
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}
