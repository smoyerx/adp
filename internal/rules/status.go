package rules

import (
	"slices"
	"sort"
	"strings"

	"github.com/smoyerx/adp/internal/grammar"
	"github.com/smoyerx/adp/internal/model"
)

// StatusValue is an ADP status (adp.md §5 Status).
type StatusValue string

const (
	// Open slice and quickfix tickets.
	StatusBlocked      StatusValue = "blocked"
	StatusInProgress   StatusValue = "in_progress"
	StatusReadyToClose StatusValue = "ready_to_close"
	StatusReadyToStart StatusValue = "ready_to_start"
	// Open change tickets; they also use in_progress and ready_to_close.
	StatusSpecifying   StatusValue = "specifying"
	StatusDesigning    StatusValue = "designing"
	StatusNeedsTickets StatusValue = "needs_tickets"
	// Any closed ticket.
	StatusClosed StatusValue = "closed"
)

// Status is a ticket's or change's status with its evidence.
type Status struct {
	Value       StatusValue
	CloseReason string   // GitHub's close reason in lower case, e.g. "not_planned"; "" while open
	Blockers    []string // the unfinished Blocked by: slices, when Value is blocked
	OpenPRs     []int    // open PRs on the default branch that name the ticket
	MergedPRs   []int    // PRs merged into the default branch that name the ticket
}

// OpenPRsNaming is the open PRs, based on the default branch, whose
// ADP-Ticket: field names issue n.
func OpenPRsNaming(f *model.Facts, n int) []int {
	return naming(f.OpenPRs, f.Repo.DefaultBranch, "OPEN", n)
}

// MergedPRsNaming is the PRs merged into the default branch whose current
// ADP-Ticket: field names issue n, from the PRs that cross-reference it
// (spec §2.3).
func MergedPRsNaming(f *model.Facts, n int) []int {
	return naming(f.Referencing[n], f.Repo.DefaultBranch, "MERGED", n)
}

// TicketPRs is the PRs whose ADP-Ticket: field names a ticket, whatever
// its status: what abandon decides from (adp.md §5 Abandoning).
type TicketPRs struct {
	Open   []int // open PRs on any base
	Merged []int // PRs merged into the default branch
}

// PRsNaming is the PRs that name ticket n: the open ones on any base, and
// those merged into the default branch. The open PRs and the PRs that
// cross-reference n must be in f.
func PRsNaming(f *model.Facts, n int) TicketPRs {
	return TicketPRs{Open: naming(f.OpenPRs, "", "OPEN", n), Merged: MergedPRsNaming(f, n)}
}

// SliceTickets is change ticket n's sub-issues that are slice tickets, in
// number order. A sub-issue that isn't one is a not-a-slice-ticket finding.
func SliceTickets(f *model.Facts, n int) []int {
	out := []int{}
	for _, s := range f.Issues[n].SubIssues {
		if k := KindOf(f, s); k.Name == KindSlice && k.Change == n {
			out = append(out, s)
		}
	}
	sort.Ints(out)
	return out
}

// naming is the PRs in the given state whose field names issue n, on base,
// or on any base when base is "".
func naming(prs []model.PR, base, state string, n int) []int {
	out := []int{}
	for _, pr := range prs {
		if pr.State == state && (base == "" || pr.Base == base) && grammar.ParseTicketLine(pr.Body).Names(n) &&
			!containsInt(out, pr.Number) {
			out = append(out, pr.Number)
		}
	}
	sort.Ints(out)
	return out
}

// evidence is issue n's status with only its PRs filled in, and, for a
// closed issue, its close reason.
func evidence(f *model.Facts, n int) *Status {
	s := &Status{Blockers: []string{}, OpenPRs: OpenPRsNaming(f, n), MergedPRs: MergedPRsNaming(f, n)}
	if i := f.Issues[n]; i.State == "CLOSED" {
		s.Value, s.CloseReason = StatusClosed, strings.ToLower(i.StateReason)
	}
	return s
}

// ticketStatus is an open or closed slice or quickfix ticket's status;
// blockers are its unfinished Blocked by: slices.
func ticketStatus(f *model.Facts, n int, blockers []string) *Status {
	s := evidence(f, n)
	switch {
	case s.Value == StatusClosed:
	case len(blockers) > 0:
		s.Value, s.Blockers = StatusBlocked, blockers
	case len(s.OpenPRs) > 0:
		s.Value = StatusInProgress
	case len(s.MergedPRs) > 0:
		s.Value = StatusReadyToClose
	default:
		s.Value = StatusReadyToStart
	}
	return s
}

// QuickfixStatus is quickfix ticket n's status, and the findings that
// belong to it. Issue n, its parent and the parent's sub-issues, the open
// PRs, and the PRs that cross-reference n must be in f. A quickfix is never
// Blocked. Its status is nil when a finding belongs to it.
func QuickfixStatus(f *model.Facts, n int) (*Status, []Finding) {
	findings := []Finding{}
	for _, fd := range Findings(f) {
		if slices.Contains(fd.Quickfixes, n) {
			findings = append(findings, fd)
		}
	}
	if len(findings) > 0 {
		return nil, findings
	}
	return ticketStatus(f, n, nil), findings
}

// ChangeReport is a change: its folder, its slices with their tickets and
// statuses, its status, and the findings that belong to it.
type ChangeReport struct {
	Folder   string     // "" when no single change folder has its number
	Slices   []SliceRow // nil when there is no design to read, or it doesn't fit the slice format
	Status   *Status    // nil when a finding takes it away
	Findings []Finding
}

// Change works out change ticket n's report. Issue n, its parent and the
// parent's sub-issues, its own sub-issues, the design's contents, the open
// PRs, and the PRs that cross-reference n and each of its sub-issues must
// be in f.
//
// A finding about anything in the change takes away the status of the
// change and of every one of its slice tickets (adp.md §5 Status).
func Change(f *model.Facts, n int) ChangeReport {
	var r ChangeReport
	folder, hasFolder := FolderOf(f.Paths, n)
	if hasFolder {
		r.Folder = folder.Path
	}
	r.Slices = ChangeSlices(f, n)
	r.Findings = []Finding{}
	for _, fd := range Findings(f) {
		if slices.Contains(fd.Changes, n) {
			r.Findings = append(r.Findings, fd)
		}
	}
	if len(r.Findings) > 0 {
		return r
	}

	finished := map[string]bool{}
	for _, s := range r.Slices {
		finished[s.ID] = s.Dropped != nil || (s.Ticket != 0 && f.Issues[s.Ticket].State == "CLOSED")
	}
	for i, s := range r.Slices {
		if s.Ticket == 0 {
			continue
		}
		blockers := []string{}
		for _, b := range s.BlockedBy {
			if !finished[b] {
				blockers = append(blockers, b)
			}
		}
		r.Slices[i].Status = ticketStatus(f, s.Ticket, blockers)
	}

	r.Status = evidence(f, n)
	if r.Status.Value == StatusClosed {
		return r
	}
	switch {
	case !hasFolder:
		r.Status.Value = StatusSpecifying
	case !folder.HasDesign:
		r.Status.Value = StatusDesigning
	case r.Slices == nil:
		// A design that doesn't parse is a finding, above, so its contents
		// weren't in f. That is a caller's bug; give no status, not a guess.
		r.Status = nil
		return r
	case anySlice(r.Slices, func(s SliceRow) bool { return s.Dropped == nil && s.Ticket == 0 }):
		r.Status.Value = StatusNeedsTickets
	case anySlice(r.Slices, func(s SliceRow) bool { return !finished[s.ID] }) || len(r.Status.OpenPRs) > 0:
		r.Status.Value = StatusInProgress
	default:
		r.Status.Value = StatusReadyToClose
	}
	return r
}

// SliceStatus is slice ticket n's status within its change's report, or
// nil when the change has no status or its design doesn't define n's slice.
func (r ChangeReport) SliceStatus(n int) *Status {
	for _, s := range r.Slices {
		if s.Ticket == n {
			return s.Status
		}
	}
	return nil
}

func anySlice(rows []SliceRow, pred func(SliceRow) bool) bool {
	for _, s := range rows {
		if pred(s) {
			return true
		}
	}
	return false
}

func containsInt(s []int, v int) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

// OverviewReport is the open work: each open change ticket with its
// change's report, each open quickfix ticket with its status, and every
// finding among the facts.
type OverviewReport struct {
	Changes    []OverviewChange
	Quickfixes []OverviewQuickfix
	Findings   []Finding
}

// OverviewChange is one open change ticket and its change's report.
type OverviewChange struct {
	Number int
	Title  string // the change ticket's current title
	ChangeReport
}

// OverviewQuickfix is one open quickfix ticket and its status, nil when a
// finding belongs to it.
type OverviewQuickfix struct {
	Number int
	Title  string // the quickfix ticket's current title
	Status *Status
}

// Overview works out the open work (spec §2.4). f must hold what spec §2.4
// lists: every open issue with an ADP label and its sub-issues, every
// change folder's issue with its sub-issues and design, the issues open PRs
// name, and the PRs that cross-reference each open ticket and sub-issue of
// an open change ticket.
func Overview(f *model.Facts) OverviewReport {
	r := OverviewReport{Changes: []OverviewChange{}, Quickfixes: []OverviewQuickfix{}, Findings: Findings(f)}
	numbers := make([]int, 0, len(f.Issues))
	for n := range f.Issues {
		numbers = append(numbers, n)
	}
	sort.Ints(numbers)
	for _, n := range numbers {
		i := f.Issues[n]
		if i.State != "OPEN" {
			continue
		}
		switch KindOf(f, n).Name {
		case KindChange:
			r.Changes = append(r.Changes, OverviewChange{Number: n, Title: i.Title, ChangeReport: Change(f, n)})
		case KindQuickfix:
			status, _ := QuickfixStatus(f, n)
			r.Quickfixes = append(r.Quickfixes, OverviewQuickfix{Number: n, Title: i.Title, Status: status})
		}
	}
	return r
}

// OpenTickets is the tickets whose PRs the overview needs: every open
// change ticket and its sub-issues, and every open quickfix ticket.
func OpenTickets(f *model.Facts) []int {
	seen := map[int]bool{}
	for n, i := range f.Issues {
		if i.State != "OPEN" {
			continue
		}
		switch KindOf(f, n).Name {
		case KindChange:
			seen[n] = true
			for _, s := range i.SubIssues {
				seen[s] = true
			}
		case KindQuickfix:
			seen[n] = true
		}
	}
	return keys(seen)
}
