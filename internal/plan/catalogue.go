package plan

// Hint codes a write plan gives in its reports.
const (
	// #355's design, No issue given: a command that starts work from an issue.
	HintNoIssue           = "no-issue"
	HintAlreadyADPTicket  = "already-adp-ticket"
	HintClosedStaysClosed = "closed-stays-closed"
	HintQuickfixNamedByPR = "quickfix-named-by-pr"
	HintChangeTicket      = "change-ticket"
	HintBlocked           = "blocked"
	HintClosedTicket      = "closed-ticket"
	HintSliceTicket       = "slice-ticket"
	HintInProgress        = "in-progress"
	HintReadyToStart      = "ready-to-start"
	HintNeedsTickets      = "needs-tickets"
	HintNotDesigned       = "not-designed"
	HintNothingToClose    = "nothing-to-close"
	HintNothingDelivered  = "nothing-delivered"
	HintOutsideADP        = "outside-adp"
	HintNothingToAbandon  = "nothing-to-abandon"
	HintAbandonOutsideADP = "abandon-outside-adp"
	HintOpenPRNamesTicket = "open-pr-names-ticket"
	// #355's spec §2.3: adp implement takes only slice tickets.
	HintImplementQuickfix   = "implement-quickfix"
	HintImplementOutsideADP = "implement-outside-adp"
	// #54's spec §2.7: adp adr.
	HintADRNoTicket    = "adr-no-ticket"
	HintADRSliceTicket = "adr-slice-ticket"
	// #54's spec §2.4: adp spec.
	HintSpecMerged    = "spec-merged"
	HintSpecADPTicket = "spec-adp-ticket"
	HintSpecClosed    = "spec-closed"
	// #54's spec §2.6: adp design.
	HintDesignNotSpecified = "design-not-specified"
	HintDesignMerged       = "design-merged"
	HintDesignTakesChange  = "design-takes-change"
	// #54's spec §2.8: adp tickets. every-slice-has-ticket is a report
	// with nothing to act on, not a refusal.
	HintTicketsNotDesigned  = "tickets-not-designed"
	HintTicketsClosedChange = "tickets-closed-change"
	HintTicketsTakesChange  = "tickets-takes-change"
	HintEverySliceHasTicket = "every-slice-has-ticket"
)

// Warning codes a write plan gives.
const (
	WarningAssignedToOther = "assigned-to-other"
	WarningOpenPR          = "open-pr"
	// adp abandon on a slice ticket.
	WarningUnblocksDependents = "unblocks-dependents"
	WarningSpecMayOverpromise = "spec-may-overpromise"
	// adp spec: <devdocs> doesn't exist yet.
	WarningDevdocsMissing = "devdocs-missing"
	// adp tickets: the design links have no anchor.
	WarningPlainDesignLinks = "plain-design-links"
	// adp capture: the default branch has an issue template.
	WarningIssueTemplates = "issue-templates"
)

// HintSpec is one hint a write plan gives: a stable code and its text.
type HintSpec struct {
	Code string
	Hint string
}

// Hints is every hint the write commands' reports give, adp.md §5's and
// #32's spec §2.4's new ones. The CLI's code is the one copy of this
// catalogue. Each write command's slice adds its own.
var Hints = []HintSpec{
	{HintNoIssue, "Give an issue's number. If the work has no issue yet, write one with `capture` first."},
	{HintAlreadyADPTicket, "Work on a change goes in its slices, and new work gets its own quickfix."},
	{HintClosedStaysClosed, "A closed ticket stays closed. For new work, write a new issue that mentions it with `capture`, then run `quickfix` on it."},
	{HintQuickfixNamedByPR, "If it's this decision's ADR PR, continue on that PR. A further decision gets its own quickfix (`quickfix --adr`); a decision that comes with this ticket's code belongs in the full flow."},
	{HintChangeTicket, "Pick a slice ticket that is Ready to start (`list <change>`)."},
	{HintBlocked, "Finish each blocker: run `closeout` on its change once its work is done. A blocking slice with no ticket needs `tickets` first, or a design amendment marking it dropped."},
	{HintClosedTicket, "If it's a change ticket closed by mistake while its work continues, reopen it. Otherwise file a quickfix, or a new change, that mentions it."},
	{HintSliceTicket, "Re-run on its change ticket."},
	{HintInProgress, "Merge or close its open PR, then re-run."},
	{HintReadyToStart, "Build it (`implement` for a slice ticket, `quickfix` for a quickfix ticket), or drop it (`abandon` on the ticket)."},
	{HintNeedsTickets, "Run `tickets`; or mark the slice dropped in a design amendment PR."},
	{HintNotDesigned, "Merge the spec and design PRs, run `tickets` and implement the slices, then re-run."},
	{HintNothingToClose, "Nothing to close."},
	{HintNothingDelivered, "Run `abandon` on the change ticket."},
	{HintOutsideADP, "`closeout` takes a change ticket or a quickfix ticket. If this issue's work is done, close it by hand. To start its work in ADP, run `quickfix` on it for small work, or `spec` for a change."},
	{HintNothingToAbandon, "Nothing to abandon. To remove code that already shipped, file a quickfix; to withdraw a decision a closed quickfix recorded, supersede its ADR (`quickfix --adr`)."},
	{HintAbandonOutsideADP, "If it's an ADP ticket that lost its label, add the label and re-run. If its work is moving to the full flow, run `spec` and adopt it. Otherwise close it by hand as *not planned*."},
	{HintOpenPRNamesTicket, "Merge it and re-run, or close it, first moving any work worth salvaging to a PR for another ticket."},
	{HintImplementQuickfix, "Run `quickfix` on it."},
	{HintImplementOutsideADP, "Run `quickfix` on it for small work, or `spec` for a change."},
	{HintADRNoTicket, "Give the change ticket the decision belongs to. If it belongs to none, run `quickfix --adr` on an issue for it, writing one with `capture` if there is none."},
	{HintADRSliceTicket, "Give its change ticket: a change's ADRs are named for the change."},
	{HintSpecMerged, "To change it, amend `spec.md` by a normal PR naming the change ticket, opened with `pr`. If the change is Designing, its next step is `design`."},
	{HintSpecADPTicket, "To move a quickfix or slice to the full flow, run `abandon` on it, then write a new issue with `capture` and run `spec` on it."},
	{HintSpecClosed, "A closed ticket stays closed. For new work, write a new issue with `capture`, then run `spec` on it."},
	{HintDesignNotSpecified, "Merge the spec PR, then re-run."},
	{HintDesignMerged, "Amend `design.md` by a normal PR naming the change ticket, opened with `pr`; once it merges, re-run `tickets`."},
	{HintDesignTakesChange, "`design` takes a change ticket. To start a change, run `spec`."},
	{HintTicketsNotDesigned, "Merge the spec and design PRs, then re-run."},
	{HintTicketsClosedChange, "If it was closed by mistake while its work continues, reopen it. Otherwise there is nothing to create, and new work becomes a quickfix or a new change."},
	{HintTicketsTakesChange, "`tickets` takes a change ticket."},
	{HintEverySliceHasTicket, "Nothing to create. After a design amendment adds a slice, re-run `tickets`."},
}

func hint(code string) string { return lookup(Hints, "hint", code) }

// lookup is code's text in specs, which must hold it.
func lookup(specs []HintSpec, what, code string) string {
	for _, h := range specs {
		if h.Code == code {
			return h.Hint
		}
	}
	panic("plan: " + what + " not in the catalogue: " + code)
}

// Warnings is every warning the write commands give, each with its hint:
// what the developer weighs before continuing (#94's spec §2.2). The CLI's
// code is the one copy of this catalogue.
var Warnings = []HintSpec{
	{WarningAssignedToOther, "Check with them before starting: continuing adds you as an assignee and keeps them."},
	{WarningOpenPR, "If it holds earlier work for this ticket, such as an earlier spec or design PR, continue on it instead; otherwise the ticket gets a second open PR."},
	{WarningUnblocksDependents, "Each slice it blocks will look ready to start. If one can't be built without this slice, drop it too, or amend the design."},
	{WarningSpecMayOverpromise, "Amend the spec and the design by a normal PR naming the change ticket, so they promise only what will be delivered."},
	{WarningDevdocsMissing, "The spec PR creates the directory. Check that the change's project is right before continuing."},
	{WarningPlainDesignLinks, "Each ticket still names its slice, and its link opens `design.md` at the top. Continue, or re-run later, once GitHub's render can be read."},
	{WarningIssueTemplates, "Issues created this way don't use the repository's issue templates: not their body, labels, assignees or type. To use a template, file the issue by hand with the text from `capture --text`."},
}
