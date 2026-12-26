package plan

import (
	"fmt"
	"slices"
	"strings"

	"github.com/smoyerx/adp/internal/model"
	"github.com/smoyerx/adp/internal/rules"
)

// Stop is an open PR, on any base, that names a ticket adp abandon would
// close: the write plan then has no writes (#32's spec §2.4).
type Stop struct {
	Issue   int
	PRs     []int
	Code    string // a code in Hints
	Message string
}

// Hint is the stop's hint, from Hints.
func (s Stop) Hint() string { return hint(s.Code) }

// Merged is a ticket's merged PRs: adp abandon's evidence of what stays.
type Merged struct {
	Issue int
	State string // "open" or "closed"
	PRs   []int
}

// Abandon is adp abandon's write plan for issue n (#32's spec §2.4). It
// closes an open change ticket's open slice tickets and then the change
// ticket, with its closing comment, or an open slice or quickfix ticket,
// all as not planned. It decides from kinds and PRs, not status: only a
// finding that leaves a kind unsure gives no writes, and an open PR naming
// a ticket it would close stops it. adrs are the names of the ADRs named
// for a change or quickfix ticket. f must hold what adp list <N> reads.
func Abandon(f *model.Facts, n int, adrs []string) WritePlan {
	p := WritePlan{Commit: f.Repo.HeadOID, Writes: []Write{}, Reports: []Report{}, Findings: []rules.Finding{},
		Warnings: []Warning{}, Stops: []Stop{}, Merged: []Merged{}, ADRs: []string{}}
	t, findings := target(f, n)
	p.Target, p.Findings = t, findings
	report := func(code, msg string) {
		p.Reports = append(p.Reports, Report{Issue: n, Status: t.Status, Code: code, Message: msg})
	}
	switch {
	case t.Kind.Name == rules.KindNone:
		return p
	case t.State == "closed":
		report(HintNothingToAbandon, fmt.Sprintf("#%d is closed", n))
		return p
	case t.Kind.Name == rules.KindOutside:
		report(HintAbandonOutsideADP, fmt.Sprintf("#%d is outside ADP", n))
		return p
	case t.Kind.Name == rules.KindChange && kindUnsure(findings):
		return p
	}

	tickets := []int{n}
	if t.Kind.Name == rules.KindChange {
		tickets = append(tickets, rules.SliceTickets(f, n)...)
		p.ADRs = adrs
	} else if t.Kind.Name == rules.KindQuickfix {
		p.ADRs = adrs
	}
	for _, i := range tickets {
		prs := rules.PRsNaming(f, i)
		p.Merged = append(p.Merged, Merged{Issue: i, State: strings.ToLower(f.Issues[i].State), PRs: prs.Merged})
		if len(prs.Open) > 0 {
			p.Stops = append(p.Stops, Stop{Issue: i, PRs: prs.Open, Code: HintOpenPRNamesTicket,
				Message: fmt.Sprintf("#%d is named by open %s", i, prList(prs.Open))})
		}
	}
	if len(p.Stops) > 0 {
		return p
	}
	if t.Kind.Name == rules.KindSlice {
		p.Warnings = sliceWarnings(f, n, t.Kind)
	}

	var closing []int
	for _, i := range tickets[1:] {
		if f.Issues[i].State != "CLOSED" {
			closing = append(closing, i)
			p.Writes = append(p.Writes, abandonClose(f, i, false))
		}
	}
	p.Writes = append(p.Writes, abandonClose(f, n, t.Kind.Name == rules.KindChange))
	if t.Kind.Name == rules.KindChange {
		after := withClosed(f, append(closing, n), model.CloseNotPlanned)
		p.Writes = append(p.Writes, Write{Op: OpComment, Issue: n, Body: closingComment(after, n, "adp abandon", model.CloseNotPlanned, adrs)})
	}
	return p
}

func abandonClose(f *model.Facts, n int, change bool) Write {
	return Write{Op: OpClose, Issue: n, Reason: model.CloseNotPlanned, Change: change, MergedPRs: rules.MergedPRsNaming(f, n)}
}

// kindUnsure reports whether a change's findings leave the kind of one of
// its sub-issues unsure, so abandon can't tell which tickets to close.
func kindUnsure(fs []rules.Finding) bool {
	for _, f := range fs {
		if f.Code == "not-a-slice-ticket" || f.Code == "duplicate-slice-id" {
			return true
		}
	}
	return false
}

// sliceWarnings are the consequences of abandoning slice ticket n while its
// change continues (adp.md §5 Abandoning): each unfinished slice it blocks
// will look unblocked, and the spec and design may promise more than will
// be delivered, unless the design already marks the slice dropped.
func sliceWarnings(f *model.Facts, n int, k rules.Kind) []Warning {
	out := []Warning{}
	rows := rules.ChangeSlices(f, k.Change)
	dropped := false
	for _, s := range rows {
		if s.ID == k.SliceID {
			dropped = s.Dropped != nil
			continue
		}
		finished := s.Dropped != nil || (s.Ticket != 0 && f.Issues[s.Ticket].State == "CLOSED")
		if finished || !slices.Contains(s.BlockedBy, k.SliceID) {
			continue
		}
		which := s.ID + " (no ticket yet)"
		if s.Ticket != 0 {
			which = fmt.Sprintf("%s (#%d)", s.ID, s.Ticket)
		}
		out = append(out, Warning{Code: WarningUnblocksDependents, Assignees: []string{}, PRs: []int{},
			Message: fmt.Sprintf("%s is Blocked by %s, and will look unblocked once #%d closes, though %s never landed", which, k.SliceID, n, k.SliceID)})
	}
	if !dropped && f.Issues[k.Change].State != "CLOSED" {
		out = append(out, Warning{Code: WarningSpecMayOverpromise, Assignees: []string{}, PRs: []int{},
			Message: fmt.Sprintf("change #%d continues without %s: its spec and design may now promise more than will be delivered; a normal PR can amend them", k.Change, k.SliceID)})
	}
	return out
}

// CheckAbandon checks adp abandon's named closes against its new write
// plan p: they hold only when they name exactly p's closes, the change
// ticket's included. It returns p's writes to make, with the change's
// closing comment, or the refusals.
func CheckAbandon(p WritePlan, named []Write) ([]Write, []Refusal) {
	closes := p
	closes.Writes = nil
	for _, w := range p.Writes {
		if w.Op == OpClose {
			closes.Writes = append(closes.Writes, w)
		}
	}
	if refusals := exact(closes, named); len(refusals) > 0 {
		return nil, refusals
	}
	return p.Writes, nil
}
