package rules

// Subject kinds a finding can concern (spec §2.5).
const (
	SubjectIssue  = "issue"
	SubjectPR     = "pr"
	SubjectFolder = "folder"
	SubjectSlice  = "slice"
)

// FindingSpec is one entry in the finding catalogue: a code, the kinds of
// subject it concerns, and its hint. Section names in hints refer to adp.md.
type FindingSpec struct {
	Code     string
	Subjects []string
	Hint     string
}

// Catalogue is every finding the CLI reports, from spec §2.5. The JSON
// reference document's findings section is checked against it by test.
var Catalogue = []FindingSpec{
	{"both-labels", []string{SubjectIssue},
		"Remove the label that's wrong."},
	{"not-a-slice-ticket", []string{SubjectIssue},
		"Remove the sub-issue's wrong label, add or correct its `ADP-Slice:` line by hand, or remove its sub-issue link."},
	{"duplicate-slice-id", []string{SubjectIssue, SubjectSlice},
		"Remove the extra ticket's sub-issue link and its `ADP-Slice:` line, and close it."},
	{"stray-slice-line", []string{SubjectIssue},
		"If its change ticket lost `adp:change`, re-add it (§8). If it was detached to wait for its slice, re-link it once a merged design defines the slice. Otherwise remove the line."},
	{"open-slice-under-closed-change", []string{SubjectIssue},
		"If the change ticket was closed by mistake, reopen it (Status). Otherwise run `abandon` on the slice ticket."},
	{"open-dropped-slice", []string{SubjectIssue, SubjectSlice},
		"Run `abandon` on the ticket."},
	{"unknown-slice", []string{SubjectIssue, SubjectSlice},
		"Fix the ticket's `ADP-Slice:` line, or remove its sub-issue link (it can be re-linked once a merged design defines its slice, before running `tickets`, and until then a skill given it reports it); if its work won't be done and the ticket is open, run `abandon` on it."},
	{"folder-without-spec", []string{SubjectFolder},
		"Add the missing `spec.md` by a normal PR."},
	{"folder-number-reused", []string{SubjectFolder},
		"Rename the folder that doesn't belong to the ticket, or give its number a leading zero (§8)."},
	{"folder-number-not-issue", []string{SubjectFolder},
		"Rename the folder, or give its number a leading zero (§8)."},
	{"folder-issue-not-change", []string{SubjectFolder, SubjectIssue},
		"Add `adp:change` if the folder belongs to that ticket. Otherwise, rename the folder that doesn't belong, or give its number a leading zero (§8)."},
	{"design-invalid", []string{SubjectFolder},
		"Fix `design.md` by a design amendment PR naming the change ticket; `adp check` on that PR shows whether the fix parses."},
	{"pr-field-invalid", []string{SubjectPR},
		"Correct the line to the key's form (Metadata lines), and keep exactly one `ADP-Ticket:` line; set `ADP-Ticket:` to the right issue, or `none` if the work is outside ADP."},
	{"pr-names-non-issue", []string{SubjectPR},
		"Set `ADP-Ticket:` to the right issue, or `none` if the work is outside ADP."},
	{"pr-off-branch", []string{SubjectPR},
		"Retarget it to the default branch, or set its `ADP-Ticket:` to `none` if it's outside ADP."},
	{"pr-names-closed", []string{SubjectPR, SubjectIssue},
		"If it's a change ticket closed by mistake while its work continues, reopen it (Status). Otherwise set its `ADP-Ticket:` to the right open ticket; a closed ticket stays closed, so new work gets a quickfix."},
	{"pr-names-outside-adp", []string{SubjectPR, SubjectIssue},
		"Add the label for the issue's kind; otherwise, set the PR's `ADP-Ticket:` to the right ticket, or `none`."},
}
