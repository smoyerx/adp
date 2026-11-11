package plan

// Hint codes a write plan gives in its reports.
const (
	HintAlreadyADPTicket  = "already-adp-ticket"
	HintClosedStaysClosed = "closed-stays-closed"
	HintQuickfixNamedByPR = "quickfix-named-by-pr"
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
	{"assigned-to-other", "adp implement: the ticket is assigned to someone other than the current user; the warning names them."},
	{"open-pr", "adp implement: an open PR names the ticket; the warning lists them."},
	{"unblocks-dependents", "adp abandon on a slice ticket: each slice it blocks that isn't finished will look unblocked once it closes."},
	{"spec-may-overpromise", "adp abandon on a slice ticket while its change continues: the spec and design may now promise more than will be delivered."},
}
