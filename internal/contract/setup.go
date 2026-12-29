// Package contract is the GitHub contract suite (spec §2.11): tests, with
// the `contract` build tag, that GitHub and gh still behave the way ADP
// assumes. They run in the remote tier, in a throwaway repository a remote
// run creates and sets up (cmd/adp-remote). This file holds the check of that
// setup, which has no build tag so its own tests run offline. See README.md.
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

// Labels the throwaway repository must have.
var requiredLabels = []string{"adp:change", "adp:quickfix"}

// Setup is what the suite needs to know about the throwaway repository
// before it runs, as read from GitHub with the suite's token, beside what the
// run configured.
type Setup struct {
	DefaultBranch string
	Visibility    string    // GraphQL's PUBLIC, PRIVATE or INTERNAL
	Rulesets      []Ruleset // each ruleset's REST detail
	Workflow      []byte    // .github/workflows/adp-check.yml on the default branch; nil if missing
	Labels        []string
	GhVersion     string // the output of `gh --version`
	// Assignees is the configured logins that have access to the
	// repository, which lets a member of its organization be assigned.
	Assignees []string
	// WantAssignees is ADP_ASSIGNEES: the machine user's and the human
	// member's logins, which the assign tests assign.
	WantAssignees []string
	// WantVisibility is the configured visibility, PUBLIC or PRIVATE; ""
	// means PUBLIC.
	WantVisibility string
	// IssueTemplates is the file names in .github/ISSUE_TEMPLATE/ on the
	// default branch; nil if the directory is missing.
	IssueTemplates []string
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

// The places a problem points to, in adp-remote's README.
const (
	runSetup     = "see cmd/adp-remote/README.md, What a run sets up"
	oneTimeSetup = "see cmd/adp-remote/README.md, One-time setup"
)

// Problems lists everything wrong with the setup, one sentence each, each
// pointing to the part of adp-remote's README that says what's missing. No
// problems means the suite can run.
func (s Setup) Problems() []string {
	var p []string
	want := s.WantVisibility
	if want == "" {
		want = "PUBLIC"
	}
	if s.Visibility != want {
		p = append(p, fmt.Sprintf("the throwaway repository isn't %s (it's %s), as ADP_THROWAWAY_VISIBILITY configures: %s", strings.ToLower(want), s.Visibility, runSetup))
	}
	if msg := s.rulesetProblem(); msg != "" {
		p = append(p, msg)
	}
	if msg := s.workflowProblem(); msg != "" {
		p = append(p, msg)
	}
	for _, l := range requiredLabels {
		if !slices.Contains(s.Labels, l) {
			p = append(p, fmt.Sprintf("the throwaway repository has no %q label: %s", l, runSetup))
		}
	}
	p = append(p, s.assigneeProblems()...)
	if msg := s.issueTemplatesProblem(); msg != "" {
		p = append(p, msg)
	}
	if !atLeast(s.GhVersion, MinGhVersion) {
		p = append(p, fmt.Sprintf("gh %s or later is needed, and `gh --version` says %q: %s", MinGhVersion, firstLine(s.GhVersion), runSetup))
	}
	return p
}

// assigneeProblems checks that ADP_ASSIGNEES names two different logins, and
// that both have access to the repository, so both can be assigned.
func (s Setup) assigneeProblems() []string {
	w := s.WantAssignees
	if len(w) != 2 || strings.EqualFold(w[0], w[1]) {
		return []string{fmt.Sprintf("ADP_ASSIGNEES must name two different logins, the machine user's and the human member's, and names %q: %s", w, oneTimeSetup)}
	}
	var p []string
	for _, login := range w {
		if !slices.ContainsFunc(s.Assignees, func(a string) bool { return strings.EqualFold(a, login) }) {
			p = append(p, fmt.Sprintf("%q has no access to the throwaway repository, so it can't be assigned; it must be a member of the test organization, whose base permission is Read: %s", login, oneTimeSetup))
		}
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
		return fmt.Sprintf("ruleset %q has bypass actors; the suite needs one with none: %s", bypassed, runSetup)
	case hidden != "":
		return fmt.Sprintf("can't see ruleset %q's bypass actors: the token needs Administration read access, %s", hidden, runSetup)
	}
	return "no active ruleset on the default branch requires the adp-check status check: " + runSetup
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
// run on pull_request opened, edited, synchronize and reopened, and skipped
// on merge_group.
func (s Setup) workflowProblem() string {
	const fix = runSetup
	if s.Workflow == nil {
		return "the default branch has no .github/workflows/adp-check.yml: " + fix
	}
	var wf struct {
		On   map[string]struct{ Types []string } `yaml:"on"`
		Jobs map[string]struct{ If string }      `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(s.Workflow, &wf); err != nil {
		return fmt.Sprintf(".github/workflows/adp-check.yml doesn't parse (%v): %s", err, fix)
	}
	job, ok := wf.Jobs["adp-check"]
	if !ok {
		return ".github/workflows/adp-check.yml has no job named adp-check: " + fix
	}
	for _, typ := range []string{"opened", "edited", "synchronize", "reopened"} {
		if !slices.Contains(wf.On["pull_request"].Types, typ) {
			return fmt.Sprintf(".github/workflows/adp-check.yml doesn't run on pull_request %q: %s", typ, fix)
		}
	}
	if _, ok := wf.On["merge_group"]; !ok {
		return ".github/workflows/adp-check.yml doesn't run on merge_group: " + fix
	}
	if job.If != "github.event_name == 'pull_request'" {
		return ".github/workflows/adp-check.yml's job isn't skipped on merge_group: " + fix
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
	return fmt.Sprintf("the default branch's .github/ISSUE_TEMPLATE/ is missing %s: %s", strings.Join(missing, ", "), runSetup)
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
