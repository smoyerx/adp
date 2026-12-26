package rules

import (
	"github.com/smoyerx/adp/internal/grammar"
	"github.com/smoyerx/adp/internal/model"
)

// Finding is one shape that needs attention (spec §2.5): its code, the
// subjects it concerns, the changes and quickfixes it belongs to, and its
// detail.
type Finding struct {
	Code    string
	Message string

	// Subjects.
	Issues  []int
	PRs     []int
	Folders []string
	Slices  []string // slice ids, in the change the finding belongs to

	Changes    []int // change tickets
	Quickfixes []int // quickfix tickets

	Problems []grammar.Problem // design-invalid and adr-invalid only
	Path     string            // adr-invalid only: the ADR file's path at the PR's head

	named int // for a PR finding, the issue the PR's field names
}

// Hint is the finding's hint, from the catalogue.
func (f Finding) Hint() string {
	if h, ok := hint(f.Code); ok {
		return h
	}
	panic("rules: finding not in the catalogue: " + f.Code)
}

// SliceRow is one slice of a change's design, with its slice ticket.
type SliceRow struct {
	grammar.Slice
	Ticket int     // 0 when no slice ticket has the slice's id
	Status *Status // the ticket's status; nil with no ticket, or when the change has none
}

// DesignPath is the path of change ticket n's design.md on the default
// branch, or "" when it has no single change folder or the folder has no
// design.md.
func DesignPath(paths []string, n int) string {
	folder, ok := FolderOf(paths, n)
	if !ok || !folder.HasDesign {
		return ""
	}
	return folder.Path + "design.md"
}

// ChangeSlices works out change ticket n's slices from its design.md, each
// with its slice ticket. Issue n and its sub-issues, and the design's
// contents, must be in f. The slices are nil when there is no design to
// read, or when it doesn't fit the slice format, which is a finding
// (Findings).
func ChangeSlices(f *model.Facts, n int) []SliceRow {
	path := DesignPath(f.Paths, n)
	src, ok := f.Files[path]
	if path == "" || !ok {
		return nil
	}
	design, problems := grammar.ParseDesign(src)
	if len(problems) > 0 {
		return nil
	}
	tickets := map[string]int{}
	for _, s := range f.Issues[n].SubIssues {
		if k := KindOf(f, s); k.Name == KindSlice {
			tickets[k.SliceID] = s
		}
	}
	rows := make([]SliceRow, len(design.Slices))
	for i, s := range design.Slices {
		rows[i] = SliceRow{Slice: s, Ticket: tickets[s.ID]}
	}
	return rows
}
