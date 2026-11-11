package rules

import (
	"fmt"
	"slices"

	"adp/internal/grammar"
	"adp/internal/model"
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
// isn't an issue. Each failure is a Finding with the code adp list reports
// for the same shape; none means it passes.
func Check(f *model.Facts, pr model.PR) []Finding {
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
	return out
}
