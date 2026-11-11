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
)

// Warning codes a write plan gives.
const (
	WarningAssignedToOther = "assigned-to-other"
	WarningOpenPR          = "open-pr"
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
	{WarningOpenPR, "adp implement: an open PR names the ticket; the warning lists them."},
	{"unblocks-dependents", "adp abandon on a slice ticket: each slice it blocks that isn't finished will look unblocked once it closes."},
	{"spec-may-overpromise", "adp abandon on a slice ticket while its change continues: the spec and design may now promise more than will be delivered."},
}
