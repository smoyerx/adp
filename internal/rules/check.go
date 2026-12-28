package rules

import (
	"fmt"
	"slices"
	"strings"

	"github.com/smoyerx/adp/internal/bundle"
	"github.com/smoyerx/adp/internal/grammar"
	"github.com/smoyerx/adp/internal/model"
)

// CheckedDesigns gives the paths, at the PR's head, of the change folders'
// design.md files that a PR adds or changes, which adp check reads (spec
// §2.8). A deleted design.md isn't read.
func CheckedDesigns(pr model.PR) []string {
	var out []string
	for _, file := range pr.Files {
		if file.ChangeType == "DELETED" {
			continue
		}
		for _, folder := range grammar.ChangeFolders([]string{file.Path}) {
			if folder.HasDesign && folder.Path+"design.md" == file.Path {
				out = append(out, file.Path)
			}
		}
	}
	slices.Sort(out)
	return out
}

// Check works out why PR pr fails adp check (spec §2.8): its ADP-Ticket:
// field, any closing-keyword phrase in its title or description (#32's
// spec §2.7), and each design.md CheckedDesigns gives, read at the PR's head
// into f.Files. f.NotIssues holds the number the field names, when that
// isn't an issue. Then the installed skills and install script, whatever the PR changes:
// f.HeadSkills and the SKILL.md files SkillsToRead gives, against b, the
// running adp's bundle (#3's design). Each failure is a Finding with the
// code adp list reports for the same shape, or a check failure's; none
// means it passes.
func Check(f *model.Facts, pr model.PR, b bundle.Bundle) []Finding {
	out := []Finding{}
	line := grammar.ParseTicketLine(pr.Body)
	switch {
	case line.Status == grammar.LineInvalid:
		out = append(out, Finding{Code: "pr-field-invalid", PRs: []int{pr.Number},
			Message: "the `ADP-Ticket:` line isn't valid: it must be `#` and an issue number, or `none`"})
	case line.Status == grammar.LineMultiple:
		out = append(out, Finding{Code: "pr-field-invalid", PRs: []int{pr.Number},
			Message: "the description has more than one `ADP-Ticket:` line"})
	case line.Status == grammar.LineValid && !line.None:
		for _, n := range f.NotIssues {
			if n == line.Number {
				out = append(out, Finding{Code: "pr-names-non-issue", PRs: []int{pr.Number},
					Message: fmt.Sprintf("`ADP-Ticket:` names #%d, which isn't an issue in this repository", n)})
			}
		}
	}
	// A PR with any ADP-Ticket: line, valid or not, fails for each
	// closing-keyword phrase (#32's spec §2.7).
	if line.Status != grammar.LineMissing {
		out = append(out, closingPhraseFailures(pr.Title, pr.Body, "the description", []int{pr.Number})...)
	}
	for _, path := range CheckedDesigns(pr) {
		if _, problems := grammar.ParseDesign(f.Files[path]); len(problems) > 0 {
			out = append(out, Finding{Code: "design-invalid", Folders: []string{path[:len(path)-len("design.md")]},
				Problems: problems, Message: fmt.Sprintf("%s doesn't fit the slice format", path)})
		}
	}
	for _, a := range CheckedADRs(pr) {
		if problems := adrProblems(f, line, a); len(problems) > 0 {
			out = append(out, Finding{Code: CheckADRInvalid, Path: a.Path,
				Problems: problems, Message: fmt.Sprintf("%s isn't a valid ADR", a.Path)})
		}
	}
	return append(out, checkSkills(f, b)...)
}

// CheckedADR is an ADR file a PR adds, changes or renames, at its head.
type CheckedADR struct {
	grammar.ADR
	Added bool // ADDED or COPIED; any other change, a rename included, is a change
}

// CheckedADRs gives the ADR files a PR adds, changes or renames, ordered by
// path, which adp check reads (#123's spec §2.1). It's empty unless the PR
// has exactly one valid ADP-Ticket: line. A deleted ADR isn't read.
func CheckedADRs(pr model.PR) []CheckedADR {
	if grammar.ParseTicketLine(pr.Body).Status != grammar.LineValid {
		return nil
	}
	added := map[string]bool{}
	var paths []string
	for _, file := range pr.Files {
		if file.ChangeType == "DELETED" {
			continue
		}
		paths = append(paths, file.Path)
		added[file.Path] = file.ChangeType == "ADDED" || file.ChangeType == "COPIED"
	}
	var out []CheckedADR
	for _, a := range grammar.ADRs(paths) {
		out = append(out, CheckedADR{ADR: a, Added: added[a.Path]})
	}
	return out
}

// adrProblems gives every way ADR file a breaks #123's spec §2.1's rules,
// in the design's order, with f.HeadPaths the PR's head's files and
// f.Files[a.Path] its text there.
func adrProblems(f *model.Facts, line grammar.TicketLine, a CheckedADR) []grammar.Problem {
	var out []grammar.Problem
	add := func(n int, format string, args ...any) {
		out = append(out, grammar.Problem{Line: n, Message: fmt.Sprintf(format, args...)})
	}
	if a.Added && line.None {
		add(1, "the PR adds an ADR, but its `ADP-Ticket:` is `none`: an ADR is named for its ticket")
	}
	if a.Added && !line.None {
		n := line.Number
		if a.Number != n {
			add(1, "its name isn't `<N>-<slug>.md`, with <N> the ticket the PR names, #%d", n)
		} else {
			slug := strings.TrimPrefix(a.Name, fmt.Sprintf("ADR-%d-", n))
			for _, other := range NamedFor(f.HeadPaths, n) {
				if other.Path != a.Path && strings.TrimPrefix(other.Name, fmt.Sprintf("ADR-%d-", n)) == slug {
					add(1, "its slug `%s` is also that of %s, named for #%d", slug, other.Path, n)
				}
			}
		}
	}
	fm := grammar.ADRFrontmatterOf(f.Files[a.Path])
	switch {
	case !fm.Present && a.Added:
		add(1, "it has no frontmatter: an added ADR starts with `status: accepted` and `superseded_by: null`")
		return out
	case !fm.Present:
		return out
	case fm.Err != nil:
		add(1, "its frontmatter doesn't parse: %v", fm.Err)
		return out
	}
	want, allowed := "`accepted`", []string{"accepted"}
	if !a.Added {
		want, allowed = "`accepted` or `superseded`", []string{"accepted", "superseded"}
	}
	switch s := fm.Status; {
	case s == nil:
		add(1, "it has no `status`")
	case !s.IsString() || !slices.Contains(allowed, s.Value):
		add(s.Line, "its `status` is `%s`, not %s", s.Value, want)
	}
	if s := fm.SupersededBy; s != nil && s.Tag != "!!null" && !(s.IsString() && s.Value == "") {
		names := map[string]bool{}
		for _, other := range grammar.ADRs(f.HeadPaths) {
			names[other.Name] = true
		}
		switch {
		case !s.IsString():
			add(s.Line, "its `superseded_by` isn't an ADR's name")
		case !names[s.Value]:
			add(s.Line, "its `superseded_by`, `%s`, names no ADR at the PR's head", s.Value)
		}
	}
	return out
}
