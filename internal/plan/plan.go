// Package plan works out write plans and checks apply runs against them, as
// pure functions of model.Facts (#32's spec §2.3, design: Write commands).
// It uses rules for kinds, statuses and findings, and adds nothing to them.
package plan

import (
	"fmt"
	"strings"

	"github.com/smoyerx/adp/internal/model"
	"github.com/smoyerx/adp/internal/rules"
)

// Op is what a write does.
type Op string

const (
	OpCreate  Op = "create"  // create an issue with a label or none, or a slice ticket with its parent
	OpLabel   Op = "label"   // add a label to an issue
	OpAssign  Op = "assign"  // add the current user to an issue's assignees
	OpClose   Op = "close"   // close an issue with a close reason
	OpComment Op = "comment" // post a comment on an issue
	OpBlock   Op = "block"   // write a native blocked-by dependency between two slice tickets
)

// Write is one write a write plan makes, or an apply run names.
type Write struct {
	Op    Op
	Issue int    // the issue written to; 0 for a create until it's made
	Label string // the label a create or label write adds

	// A create's title and body, given only to an apply run, except in adp
	// tickets' write plan; a comment's body, rendered by the write plan.
	Title, Body string

	// adp tickets: a create's parent, the change ticket, and its slice. A
	// block write's Issue is Slice's ticket, blocked by Blocker,
	// BlockerSlice's ticket; either is 0 until its ticket is made.
	Parent       int
	Slice        string
	Blocker      int
	BlockerSlice string

	// A close: its reason, whether it closes a change ticket, which goes
	// after every other close, and its evidence, the merged PRs that name
	// the issue.
	Reason    model.CloseReason
	Change    bool
	MergedPRs []int
}

// Same reports whether two writes do the same thing to the same issue:
// writes are compared by what they do, never by evidence (ADR-32-apply-
// re-plans-named-writes).
func (w Write) Same(o Write) bool {
	return w.Op == o.Op && w.Issue == o.Issue && w.Label == o.Label && w.Reason == o.Reason
}

// String is the write for people.
func (w Write) String() string {
	switch w.Op {
	case OpCreate:
		if w.Slice != "" {
			if w.Issue != 0 {
				return fmt.Sprintf("create #%d, %s's ticket, a sub-issue of #%d", w.Issue, w.Slice, w.Parent)
			}
			return fmt.Sprintf("create %s's ticket, a sub-issue of #%d", w.Slice, w.Parent)
		}
		if w.Label == "" {
			if w.Issue != 0 {
				return fmt.Sprintf("create #%d, with no label", w.Issue)
			}
			return "create an issue with no label"
		}
		if w.Issue != 0 {
			return fmt.Sprintf("create #%d, labeled %s", w.Issue, w.Label)
		}
		return "create an issue labeled " + w.Label
	case OpLabel:
		return fmt.Sprintf("add %s to #%d", w.Label, w.Issue)
	case OpAssign:
		return fmt.Sprintf("assign the current user to #%d", w.Issue)
	case OpClose:
		reason := strings.ReplaceAll(strings.ToLower(string(w.Reason)), "_", " ")
		if w.Change {
			return fmt.Sprintf("close change ticket #%d as %s", w.Issue, reason)
		}
		return fmt.Sprintf("close #%d as %s", w.Issue, reason)
	case OpComment:
		return fmt.Sprintf("post the closing comment on #%d", w.Issue)
	case OpBlock:
		ref := func(n int, slice string) string {
			if n == 0 {
				return slice + "'s new ticket"
			}
			return fmt.Sprintf("#%d (%s)", n, slice)
		}
		return fmt.Sprintf("mark %s as blocked by %s", ref(w.Issue, w.Slice), ref(w.Blocker, w.BlockerSlice))
	}
	return string(w.Op)
}

// Target is the issue a write plan is for.
type Target struct {
	Number int
	Kind   rules.Kind
	State  string        // "open" or "closed"
	Status *rules.Status // nil when it has none
}

// Report is a normal state a write plan doesn't act on, with its hint
// (glossary, Report): an input the command doesn't take, for example.
type Report struct {
	Issue   int
	Status  *rules.Status // nil when the issue has none
	Code    string        // a code in Hints
	Message string
}

// Hint is the report's hint, from Hints.
func (r Report) Hint() string { return hint(r.Code) }

// Warning is something a developer should weigh before a write plan's
// writes are made, such as the ticket being someone else's (#32's spec
// §2.4). Assignees and PRs are the warning's evidence.
type Warning struct {
	Code      string // a code in Warnings
	Message   string
	Assignees []string // assigned-to-other: the other assignees' logins
	PRs       []int    // open-pr: the open PRs that name the ticket
}

// Hint is the warning's hint, from Warnings.
func (w Warning) Hint() string { return lookup(Warnings, "warning", w.Code) }

// ChangeEvidence is a slice ticket's change: what the developer reads to
// build the slice, at the write plan's commit.
type ChangeEvidence struct {
	Ticket               int // the change ticket
	Folder, Spec, Design string
	SliceID, SliceTitle  string
}

// IssueText is the issue's current title and body, which a skill reads in
// place of reading the issue itself.
type IssueText struct{ Title, Body string }

// WritePlan is what a write command would write, and why. It is never
// stored: an apply run works it out again (ADR-32-apply-re-plans-named-
// writes).
type WritePlan struct {
	Target   *Target // nil when the command was given no issue
	Commit   string  // the default branch's head commit read
	Writes   []Write
	Reports  []Report
	Findings []rules.Finding
	// Only adp quickfix's, adp implement's, adp abandon's, adp spec's, adp
	// design's, adp tickets' and adp capture's write plans give warnings.
	Warnings []Warning
	// Only adp implement's: a slice ticket's change.
	Change *ChangeEvidence // a slice ticket with a status; nil otherwise
	// Only adp implement's and adp quickfix's: the issue's text, when the
	// input is taken; nil otherwise (#123's spec §2.2).
	Text *IssueText
	// Only adp closeout's: the acceptance criteria, when it closes the
	// change; nil otherwise.
	Criteria *Criteria
	adrs     []string // the change's ADRs, for its closing comment
	// Only adp abandon's: the open PRs that stop it, each ticket's merged
	// PRs, and the ADRs named for a change or quickfix ticket.
	Stops  []Stop
	Merged []Merged
	ADRs   []string
	// Only adp adr's: the change folder of a change ticket it takes; "" when
	// there is none. Its ADRs are nil when it doesn't take the input.
	Folder string
	// Only adp spec's: its evidence; nil when it doesn't take the input.
	Spec *SpecEvidence
	// Only adp design's: its evidence; nil when it doesn't take the input.
	Design *DesignEvidence
	// Only adp tickets': its evidence; nil when it doesn't take the input.
	Tickets *TicketsEvidence
}

// target works out issue n's kind, state, status and findings, as adp list
// <N> does. Issue n, its parent and the parent's sub-issues, the paths, and,
// for an ADP ticket, what rules.Change or rules.QuickfixStatus needs, must
// be in f.
func target(f *model.Facts, n int) (*Target, []rules.Finding) {
	t := &Target{Number: n, Kind: rules.KindOf(f, n), State: strings.ToLower(f.Issues[n].State)}
	switch t.Kind.Name {
	case rules.KindQuickfix:
		var findings []rules.Finding
		t.Status, findings = rules.QuickfixStatus(f, n)
		return t, findings
	case rules.KindChange, rules.KindSlice:
		change := n
		if t.Kind.Name == rules.KindSlice {
			change = t.Kind.Change
		}
		c := rules.Change(f, change)
		if change == n {
			t.Status = c.Status
		} else {
			t.Status = c.SliceStatus(n)
		}
		return t, c.Findings
	}
	findings := []rules.Finding{}
	for _, fd := range rules.Findings(f) {
		for _, i := range fd.Issues {
			if i == n {
				findings = append(findings, fd)
				break
			}
		}
	}
	return t, findings
}

// kindText is a kind for people, with its article.
func kindText(k rules.KindName) string {
	switch k {
	case rules.KindChange:
		return "a change ticket"
	case rules.KindSlice:
		return "a slice ticket"
	case rules.KindQuickfix:
		return "a quickfix ticket"
	}
	return "outside ADP"
}

// Quickfix is adp quickfix's write plan for issue n, or for no issue when n
// is 0 (#355's spec §2.2): label an issue outside ADP adp:quickfix, and assign
// the current user, f.Viewer, to it or to an open quickfix ticket. With adr,
// it takes only a quickfix ticket that no PR names yet, and never assigns.
func Quickfix(f *model.Facts, n int, adr bool) WritePlan {
	p := WritePlan{Commit: f.Repo.HeadOID, Writes: []Write{}, Reports: []Report{}, Findings: []rules.Finding{}, Warnings: []Warning{}}
	if n == 0 {
		p.Reports = append(p.Reports, noIssue())
		return p
	}
	t, findings := target(f, n)
	p.Target, p.Findings = t, findings
	if t.Kind.Name == rules.KindNone {
		return p
	}
	report := func(code, msg string) {
		p.Reports = append(p.Reports, Report{Issue: n, Status: t.Status, Code: code, Message: msg})
	}
	switch {
	case t.State == "closed":
		report(HintClosedStaysClosed, fmt.Sprintf("#%d is closed", n))
	case t.Kind.Name == rules.KindChange || t.Kind.Name == rules.KindSlice:
		report(HintAlreadyADPTicket, fmt.Sprintf("#%d is already an ADP ticket (%s)", n, kindText(t.Kind.Name)))
	case t.Kind.Name == rules.KindOutside:
		p.Writes = append(p.Writes, Write{Op: OpLabel, Issue: n, Label: model.LabelQuickfix})
	case len(findings) > 0:
		// A finding in the quickfix gives no writes, and no report.
		return p
	case adr:
		prs := rules.PRsNaming(f, n)
		if all := append(append([]int{}, prs.Open...), prs.Merged...); len(all) > 0 {
			report(HintQuickfixNamedByPR, fmt.Sprintf("#%d is already named by %s", n, prList(all)))
		}
	}
	if len(p.Reports) > 0 {
		return p
	}
	p.Text = &IssueText{Title: f.Issues[n].Title, Body: f.Issues[n].Body}
	if !adr {
		p.assign(f)
	}
	return p
}

// noIssue is the report of a command that starts work from an issue and was
// given none (#355's design, No issue given).
func noIssue() Report { return Report{Code: HintNoIssue, Message: "no issue was given"} }

// Implement is adp implement's write plan for issue n (#355's spec §2.3):
// assign the current user, f.Viewer, to a slice ticket that can be started.
// It takes nothing else.
func Implement(f *model.Facts, n int) WritePlan {
	p := WritePlan{Commit: f.Repo.HeadOID, Writes: []Write{}, Reports: []Report{}, Findings: []rules.Finding{}, Warnings: []Warning{}}
	t, findings := target(f, n)
	p.Target, p.Findings = t, findings
	if t.Kind.Name == rules.KindSlice && t.Status != nil {
		p.Change = changeEvidence(f, t.Kind.Change, n)
	}
	report := func(code, msg string) {
		p.Reports = append(p.Reports, Report{Issue: n, Status: t.Status, Code: code, Message: msg})
	}
	switch {
	case t.Kind.Name == rules.KindNone:
		return p
	case t.State == "closed":
		report(HintClosedTicket, fmt.Sprintf("#%d is closed", n))
		return p
	case t.Kind.Name == rules.KindChange:
		report(HintChangeTicket, fmt.Sprintf("#%d is a change ticket", n))
		return p
	case t.Kind.Name == rules.KindQuickfix:
		report(HintImplementQuickfix, fmt.Sprintf("#%d is a quickfix ticket", n))
		return p
	case t.Kind.Name == rules.KindOutside:
		report(HintImplementOutsideADP, fmt.Sprintf("#%d is outside ADP", n))
		return p
	case t.Status == nil:
		return p // a finding takes the status away: no writes
	case t.Status.Value == rules.StatusBlocked:
		report(HintBlocked, fmt.Sprintf("#%d is Blocked by %s", n, strings.Join(t.Status.Blockers, ", ")))
		return p
	}
	p.Text = &IssueText{Title: f.Issues[n].Title, Body: f.Issues[n].Body}
	p.assign(f)
	return p
}

// assign plans the assignment of the current user, f.Viewer, to the write
// plan's target, unless they are already an assignee, and warns when it is
// assigned to someone else or an open PR names it. adp implement and adp
// quickfix share it, so the two can't differ.
func (p *WritePlan) assign(f *model.Facts) {
	t := p.Target
	n := t.Number
	var others []string
	assigned := false
	for _, a := range f.Issues[n].Assignees {
		if strings.EqualFold(a, f.Viewer) {
			assigned = true
		} else {
			others = append(others, a)
		}
	}
	if !assigned {
		p.Writes = append(p.Writes, Write{Op: OpAssign, Issue: n})
	}
	if len(others) > 0 {
		var at []string
		for _, a := range others {
			at = append(at, "@"+a)
		}
		p.Warnings = append(p.Warnings, Warning{Code: WarningAssignedToOther,
			Message: fmt.Sprintf("#%d is assigned to %s", n, strings.Join(at, ", ")), Assignees: others, PRs: []int{}})
	}
	if t.Status != nil && len(t.Status.OpenPRs) > 0 {
		p.Warnings = append(p.Warnings, Warning{Code: WarningOpenPR,
			Message: fmt.Sprintf("#%d is named by open %s", n, prList(t.Status.OpenPRs)), Assignees: []string{}, PRs: t.Status.OpenPRs})
	}
}

// changeEvidence is slice ticket n's change: its folder, spec and design,
// and the slice's id and title. Nil when the change has no single folder.
func changeEvidence(f *model.Facts, change, n int) *ChangeEvidence {
	folder, ok := rules.FolderOf(f.Paths, change)
	if !ok {
		return nil
	}
	c := &ChangeEvidence{Ticket: change, Folder: folder.Path, Spec: folder.Path + "spec.md", Design: folder.Path + "design.md"}
	for _, row := range rules.ChangeSlices(f, change) {
		if row.Ticket == n {
			c.SliceID, c.SliceTitle = row.ID, row.Title
		}
	}
	return c
}

func prList(ns []int) string {
	var refs []string
	for _, n := range ns {
		refs = append(refs, fmt.Sprintf("#%d", n))
	}
	if len(refs) == 1 {
		return "PR " + refs[0]
	}
	return "PRs " + strings.Join(refs, ", ")
}

// Refusal is a named write that doesn't hold in the new write plan, or that
// the command doesn't make, and why.
type Refusal struct {
	Write  Write
	Reason string
}

// CheckQuickfix checks adp quickfix's named writes against its new write
// plan: they hold only when they are exactly the write plan's.
func CheckQuickfix(p WritePlan, named []Write) []Refusal { return exact(p, named) }

// CheckImplement checks adp implement's named writes against its new write
// plan: they hold only when they are exactly the write plan's.
func CheckImplement(p WritePlan, named []Write) []Refusal { return exact(p, named) }

// exact refuses unless the named writes are exactly the write plan's.
func exact(p WritePlan, named []Write) []Refusal {
	var out []Refusal
	has := func(ws []Write, w Write) bool {
		for _, x := range ws {
			if x.Same(w) {
				return true
			}
		}
		return false
	}
	for _, w := range named {
		if !has(p.Writes, w) {
			out = append(out, Refusal{Write: w, Reason: why(p)})
		}
	}
	for _, w := range p.Writes {
		if !has(named, w) {
			out = append(out, Refusal{Write: w, Reason: "the write plan makes this write, but it was not named"})
		}
	}
	return out
}

// why is the reason the new write plan doesn't make a named write.
func why(p WritePlan) string {
	switch {
	case len(p.Stops) > 0:
		return p.Stops[0].Message
	case len(p.Reports) > 0:
		return p.Reports[0].Message
	case len(p.Findings) > 0:
		var codes []string
		for _, f := range p.Findings {
			codes = append(codes, f.Code)
		}
		return "it needs attention: " + strings.Join(codes, ", ")
	case p.Target != nil && len(p.Writes) == 0:
		return fmt.Sprintf("#%d is %s with nothing to write", p.Target.Number, kindText(p.Target.Kind.Name))
	}
	return "the write plan doesn't make this write"
}
