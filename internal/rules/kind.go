// Package rules works out kinds, statuses and findings from model.Facts
// alone, as pure functions.
package rules

import (
	"github.com/smoyerx/adp/internal/grammar"
	"github.com/smoyerx/adp/internal/model"
)

// KindName is an issue's kind (adp.md §5 Issue kinds).
type KindName string

const (
	KindChange   KindName = "change"
	KindQuickfix KindName = "quickfix"
	KindSlice    KindName = "slice"
	KindOutside  KindName = "outside"
	// KindNone is a shape that needs attention instead of having a kind.
	KindNone KindName = "none"
)

// Kind is an issue's kind and, for a slice ticket, its change and slice id.
type Kind struct {
	Name    KindName
	Change  int    // slice tickets only
	SliceID string // slice tickets only
}

// KindOf works out issue n's kind. Issue n, its parent and its parent's
// sub-issues must be in f.
func KindOf(f *model.Facts, n int) Kind {
	i := f.Issues[n]
	change, quickfix := i.HasLabel(model.LabelChange), i.HasLabel(model.LabelQuickfix)
	switch {
	case change && quickfix:
		return Kind{Name: KindNone}
	case change:
		return Kind{Name: KindChange}
	case quickfix:
		return Kind{Name: KindQuickfix}
	}

	line := grammar.ParseSliceLine(i.Body)
	if p := f.Issues[i.Parent]; p != nil && isChangeTicket(p) {
		if line.Status != grammar.LineValid {
			return Kind{Name: KindNone}
		}
		for _, s := range p.SubIssues {
			if s == n {
				continue
			}
			if sib := f.Issues[s]; sib != nil {
				if l := grammar.ParseSliceLine(sib.Body); l.Status == grammar.LineValid && l.ID == line.ID {
					return Kind{Name: KindNone}
				}
			}
		}
		return Kind{Name: KindSlice, Change: p.Number, SliceID: line.ID}
	}

	// An unlabeled issue that isn't a slice ticket needs attention if it
	// has an ADP-Slice: line or a change folder names it.
	if line.Status != grammar.LineMissing {
		return Kind{Name: KindNone}
	}
	for _, folder := range grammar.ChangeFolders(f.Paths) {
		if folder.Number == n {
			return Kind{Name: KindNone}
		}
	}
	return Kind{Name: KindOutside}
}

func isChangeTicket(i *model.Issue) bool {
	return i.HasLabel(model.LabelChange) && !i.HasLabel(model.LabelQuickfix)
}

// FolderOf returns change ticket n's folder, when exactly one change folder
// on the default branch has its number.
func FolderOf(paths []string, n int) (grammar.ChangeFolder, bool) {
	var found []grammar.ChangeFolder
	for _, folder := range grammar.ChangeFolders(paths) {
		if folder.Number == n {
			found = append(found, folder)
		}
	}
	if len(found) != 1 {
		return grammar.ChangeFolder{}, false
	}
	return found[0], true
}
