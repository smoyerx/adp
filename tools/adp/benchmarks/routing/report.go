package main

import (
	"fmt"
	"slices"
	"sort"
	"strings"
)

var groupNames = map[string]string{
	mustFire:      "Must fire",
	nearMiss:      "Near-miss",
	mustStayQuiet: "Must stay quiet",
}

// Markdown is a comparison's output, ready to paste into a PR's body: each
// group's rates, each misrouted run, and what it ran on. It flags nothing.
func Markdown(c *Comparison) string {
	var b strings.Builder
	b.WriteString("### Routing benchmark\n\n| Group | Before | After |\n|---|---|---|\n")
	for _, g := range groups {
		fmt.Fprintf(&b, "| %s | %s | %s |\n", groupNames[g], rate(c, c.Before, g), rate(c, c.After, g))
	}

	b.WriteString("\n#### Misrouted runs\n\n")
	var wrong []Result
	for _, r := range c.Results {
		if !r.Correct {
			wrong = append(wrong, r)
		}
	}
	sort.SliceStable(wrong, func(i, j int) bool {
		a, b := wrong[i].Spec, wrong[j].Spec
		if a.Version != b.Version {
			return a.Version == c.Before
		}
		if ga, gb := slices.Index(groups, a.Prompt.Group), slices.Index(groups, b.Prompt.Group); ga != gb {
			return ga < gb
		}
		if a.Prompt.Query != b.Prompt.Query {
			return a.Prompt.Query < b.Prompt.Query
		}
		return a.Run < b.Run
	})
	if len(wrong) == 0 {
		b.WriteString("None.\n")
	} else {
		b.WriteString("| Version | Group | Prompt | Expected | Chose |\n|---|---|---|---|---|\n")
		for _, r := range wrong {
			expected := r.Spec.Prompt.expected()
			if r.Spec.Prompt.Group == mustStayQuiet {
				expected = "no adp-* skill"
			}
			fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n", cell(capitalize(r.Spec.Version.Label)), cell(groupNames[r.Spec.Prompt.Group]),
				cell(r.Spec.Prompt.Query), cell(expected), cell(r.Choice.String()))
		}
	}

	b.WriteString("\n#### Ran on\n\n")
	fmt.Fprintf(&b, "- **Harness:** Claude Code %s\n", c.Harness)
	fmt.Fprintf(&b, "- **Model:** %s\n", c.Model)
	if c.Options.AfterOnly {
		fmt.Fprintf(&b, "- **Competing set:** %s; %s skills loaded after\n", c.Options.Set.describe(), loaded(c, c.After))
		fmt.Fprintf(&b, "- **Versions:** before %s, not run; after %s\n", c.Before.Desc, c.After.Desc)
	} else {
		fmt.Fprintf(&b, "- **Competing set:** %s; %s skills loaded before, %s after\n",
			c.Options.Set.describe(), loaded(c, c.Before), loaded(c, c.After))
		fmt.Fprintf(&b, "- **Versions:** before %s, after %s\n", c.Before.Desc, c.After.Desc)
	}
	sel := c.Selection
	if sel.All {
		fmt.Fprintf(&b, "- **Prompts:** all: %d of %d\n", len(sel.Prompts), sel.Total)
	} else {
		noun := "skills"
		if len(sel.Affected) == 1 {
			noun = "skill"
		}
		fmt.Fprintf(&b, "- **Prompts:** the affected %s %s, and the whole must-stay-quiet group: %d of %d\n",
			noun, joinAnd(sel.Affected), len(sel.Prompts), sel.Total)
	}
	fmt.Fprintf(&b, "- **Runs per prompt:** %d; turn limit %d\n", c.Options.Runs, c.Options.MaxTurns)
	return b.String()
}

// rate is a group's correct runs out of its total in one version, or a dash
// when the comparison ran none of its prompts.
func rate(c *Comparison, v *Version, group string) string {
	var correct, total int
	for _, r := range c.Results {
		if r.Spec.Version == v && r.Spec.Prompt.Group == group {
			total++
			if r.Correct {
				correct++
			}
		}
	}
	if total == 0 {
		return "—"
	}
	return fmt.Sprintf("%d/%d", correct, total)
}

// loaded is the number of skills a version's runs loaded, or its range when
// they differ.
func loaded(c *Comparison, v *Version) string {
	lo, hi := -1, -1
	for _, r := range c.Results {
		if r.Spec.Version != v {
			continue
		}
		if lo < 0 || r.Info.Skills < lo {
			lo = r.Info.Skills
		}
		hi = max(hi, r.Info.Skills)
	}
	if lo == hi {
		return fmt.Sprint(lo)
	}
	return fmt.Sprintf("%d–%d", lo, hi)
}

// cell escapes a table cell's pipes.
func cell(s string) string { return strings.ReplaceAll(s, "|", `\|`) }

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// joinAnd joins names as "a", "a and b", or "a, b and c".
func joinAnd(names []string) string {
	switch len(names) {
	case 0:
		return "none"
	case 1:
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}
