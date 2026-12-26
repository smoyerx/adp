package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
)

//go:embed prompts.json
var promptsJSON []byte

// The prompt groups, in the output's order.
const (
	mustFire      = "must-fire"
	nearMiss      = "near-miss"
	mustStayQuiet = "must-stay-quiet"
)

var groups = []string{mustFire, nearMiss, mustStayQuiet}

// Prompt is one entry of prompts.json: skill-creator's eval-set format,
// {"query", "should_trigger"}, extended with the group, the expected skill,
// and for a near-miss the skills of its overlap.
type Prompt struct {
	Query         string   `json:"query"`
	ShouldTrigger *bool    `json:"should_trigger"`
	Group         string   `json:"group"`
	Expected      *string  `json:"expected"`
	Among         []string `json:"among,omitempty"`
}

// expected is the expected skill, or "" for none.
func (p Prompt) expected() string {
	if p.Expected == nil {
		return ""
	}
	return *p.Expected
}

// LoadPrompts parses a prompt set. A field it doesn't know is an error.
func LoadPrompts(data []byte) ([]Prompt, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var prompts []Prompt
	if err := dec.Decode(&prompts); err != nil {
		return nil, fmt.Errorf("prompts: %w", err)
	}
	return prompts, nil
}

// CheckPrompts checks a prompt set's format against the adp-* skills there
// are, and with coverage, that each of them has must-fire prompts. It checks
// nothing about results.
func CheckPrompts(prompts []Prompt, skills []string, coverage bool) []error {
	var errs []error
	seen := map[string]bool{}
	fired := map[string]bool{}
	for i, p := range prompts {
		bad := func(format string, a ...any) {
			errs = append(errs, fmt.Errorf("prompt %d (%q): %s", i+1, p.Query, fmt.Sprintf(format, a...)))
		}
		if p.Query == "" {
			bad("query is empty")
		}
		if seen[p.Query] {
			bad("query appears more than once")
		}
		seen[p.Query] = true
		if !slices.Contains(groups, p.Group) {
			bad("group %q isn't one of %v", p.Group, groups)
			continue
		}
		quiet := p.Group == mustStayQuiet
		if p.ShouldTrigger == nil || *p.ShouldTrigger == quiet {
			bad("should_trigger must be %t for group %s", !quiet, p.Group)
		}
		switch {
		case quiet && p.Expected != nil:
			bad("expected must be null for group %s", p.Group)
		case !quiet && p.Expected == nil:
			bad("expected must be an adp-* skill for group %s", p.Group)
		case !quiet && !slices.Contains(skills, *p.Expected):
			bad("expected skill %s isn't in skills/", *p.Expected)
		}
		if p.Group == mustFire && p.Expected != nil {
			fired[*p.Expected] = true
		}
		if p.Group != nearMiss {
			if p.Among != nil {
				bad("among is only for group %s", nearMiss)
			}
			continue
		}
		switch {
		case len(p.Among) < 2:
			bad("among must name two or more skills")
		case p.Expected != nil && !slices.Contains(p.Among, *p.Expected):
			bad("among must include the expected skill")
		}
		for j, s := range p.Among {
			if !slices.Contains(skills, s) {
				bad("among names %s, which isn't in skills/", s)
			}
			if slices.Contains(p.Among[:j], s) {
				bad("among names %s twice", s)
			}
		}
	}
	if coverage {
		for _, s := range skills {
			if !fired[s] {
				errs = append(errs, fmt.Errorf("%s has no must-fire prompts", s))
			}
		}
	}
	return errs
}
