package plan

// Hint codes a write plan gives in its reports.
const (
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
	// adp spec: <docs> doesn't exist yet.
	WarningDocsMissing = "docs-missing"
	// adp tickets: the design links have no anchor.
	WarningPlainDesignLinks = "plain-design-links"
)

// HintSpec is one hint a write plan gives: a stable code and its text.
// Section names in hints refer to adp.md.
type HintSpec struct {
	Code string
	Hint string
}

// Hints is every hint the write commands give, adp.md §5's and #32's spec
// §2.4's new ones. The JSON reference document's hints section is checked
// against it by test. Each write command's slice adds its own.
var Hints = []HintSpec{
	{HintAlreadyADPTicket, "Work on a change goes in its slices, and new work gets its own quickfix."},
	{HintClosedStaysClosed, "A closed ticket stays closed; file a new quickfix that mentions it."},
	{HintQuickfixNamedByPR, "If it's this decision's ADR PR, continue on that PR. A further decision gets its own quickfix (`quickfix --adr`); a decision that comes with this ticket's code belongs in the full flow (Switching paths)."},
	{HintChangeTicket, "Pick a slice ticket that is Ready to start (`list <change>`)."},
	{HintBlocked, "Finish each blocker: run `closeout` on its change once its work is done. A blocking slice with no ticket needs `tickets` first, or a design amendment marking it dropped."},
	{HintClosedTicket, "If it's a change ticket closed by mistake while its work continues, reopen it (Status). Otherwise file a quickfix, or a new change, that mentions it."},
	{HintSliceTicket, "Re-run on its change ticket."},
	{HintInProgress, "Merge or close its open PR, then re-run."},
	{HintReadyToStart, "Implement it (`implement`), or drop it (`abandon` on the ticket)."},
	{HintNeedsTickets, "Run `tickets`; or mark the slice dropped in a design amendment PR (§4)."},
	{HintNotDesigned, "Merge the spec and design PRs, run `tickets` and implement the slices, then re-run."},
	{HintNothingToClose, "Nothing to close."},
	{HintNothingDelivered, "Run `abandon` on the change ticket."},
	{HintOutsideADP, "`closeout` takes a change ticket or a quickfix ticket. To track this issue in ADP, run `quickfix` on it."},
	{HintNothingToAbandon, "Nothing to abandon. To remove code that already shipped, file a quickfix; to withdraw a decision a closed quickfix recorded, supersede its ADR (`quickfix --adr`)."},
	{HintAbandonOutsideADP, "If it's an ADP ticket that lost its label, add the label (§8) and re-run. If its work is moving to the full flow, run `spec` and adopt it. Otherwise close it by hand as *not planned*."},
	{HintOpenPRNamesTicket, "Merge it and re-run, or close it, first moving any work worth salvaging to a PR for another ticket."},
	{HintADRNoTicket, "Run `quickfix --adr`, naming the issue if there is one; or give the change ticket the decision belongs to."},
	{HintADRSliceTicket, "Give its change ticket: a change's ADRs are named for the change."},
	{HintSpecMerged, "To change it, amend `spec.md` by a normal PR, opened with `adp pr --ticket <N>`. If the change is Designing, its next step is `design`."},
	{HintSpecADPTicket, "To move a quickfix or slice to the full flow, run `abandon` on it, then run `spec` with no issue."},
	{HintSpecClosed, "A closed ticket stays closed. For new work, run `spec` with no issue."},
	{HintDesignNotSpecified, "Merge the spec PR, then re-run."},
	{HintDesignMerged, "Amend `design.md` by a normal PR, opened with `adp pr --ticket <N>`; once it merges, re-run `tickets`."},
	{HintDesignTakesChange, "`design` takes a change ticket. To start a change, run `spec`."},
	{HintTicketsNotDesigned, "Merge the spec and design PRs, then re-run."},
	{HintTicketsClosedChange, "If it was closed by mistake while its work continues, reopen it (Status). Otherwise there is nothing to create, and new work becomes a quickfix or a new change."},
	{HintTicketsTakesChange, "`tickets` takes a change ticket."},
	{HintEverySliceHasTicket, "Nothing to create. After a design amendment adds a slice, re-run `tickets`."},
}

func hint(code string) string {
	for _, h := range Hints {
		if h.Code == code {
			return h.Hint
		}
	}
	panic("plan: hint not in the catalogue: " + code)
}

// WarningSpec is one warning a write plan gives: a stable code and when.
type WarningSpec struct {
	Code        string
	Description string
}

// Warnings is every warning the write commands give (#32's spec §2.4). The
// JSON reference document's warnings section is checked against it by
// test.
var Warnings = []WarningSpec{
	{WarningAssignedToOther, "adp implement: the ticket is assigned to someone other than the current user; the warning names them."},
	{WarningOpenPR, "adp implement, adp spec on a change ticket that is Specifying, and adp design on a change ticket that is Designing: an open PR names the ticket; the warning lists them."},
	{WarningUnblocksDependents, "adp abandon on a slice ticket: each slice it blocks that isn't finished will look unblocked once it closes."},
	{WarningSpecMayOverpromise, "adp abandon on a slice ticket while its change continues: the spec and design may now promise more than will be delivered."},
	{WarningDocsMissing, "adp spec: <docs>, the directory the change folder goes in, doesn't exist on the default branch yet; the spec PR creates it."},
	{WarningPlainDesignLinks, "adp tickets: GitHub's render of design.md couldn't be read, or its heading anchors don't match the design's headings, so each new ticket's design link goes to design.md with no anchor; it still names the slice. The message says why."},
}
