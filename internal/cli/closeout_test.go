package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/smoyerx/adp/internal/model"
)

func (f *fake) Close(_ context.Context, _ model.Repo, n int, reason model.CloseReason) error {
	if err := f.record(fmt.Sprintf("close #%d %s", n, reason)); err != nil {
		return err
	}
	f.closeIssue(n, string(reason))
	return nil
}

func (f *fake) Comment(_ context.Context, _ model.Repo, n int, body string) error {
	if err := f.record(fmt.Sprintf("comment #%d", n)); err != nil {
		return err
	}
	if f.comments == nil {
		f.comments = map[int]string{}
	}
	f.comments[n] = body
	return nil
}

const specPath = "devdocs/changes/10-pay/spec.md"

// criteriaSpec is the base state's spec.md (#32's spec §3, base state), with
// its Acceptance criteria section headed as given.
func criteriaSpec(heading string) string {
	return "# Spec: pay\n\n## 1. Intent\n\nPay.\n\n## " + heading + "\n\n1. A card payment works end to end.\n2. A declined card shows an error.\n"
}

const wantCriteria = "1. A card payment works end to end.\n2. A declined card shows an error."

// closeoutBase is #32's spec §3's base state for closeout: the spec.md with
// its Acceptance criteria section, and devdocs/adr/10-a.md. It isn't in base(),
// so #1's rows read the state they always have.
func closeoutBase(spec string) func(*fake) {
	return func(f *fake) {
		f.facts.Files[specPath] = []byte(spec)
		withADR("devdocs/adr/10-a.md", acceptedADR)(f)
	}
}

func closeoutRow(id string, given func(*fake), args []string, w writeWant) row {
	return writeRow(id, and(closeoutBase(criteriaSpec("Acceptance criteria")), orNothing(given)), args, w)
}

func orNothing(g func(*fake)) func(*fake) {
	if g == nil {
		return func(*fake) {}
	}
	return g
}

var (
	// CL1: a merged PR names #11, an open PR names #12.
	cl1 = func(f *fake) { f.mergedPR(40, 11); f.openPR(41, "ADP-Ticket: #12") }
	// CL3: #11 closed as completed; a merged PR names #12; none open.
	cl3 = func(f *fake) { f.closeIssue(11, "COMPLETED"); f.mergedPR(40, 12) }
	// CL8: S2 has no blocker; merged PRs name #11 and #12; none open.
	cl8 = func(f *fake) {
		f.facts.Files[designPath] = []byte(strings.Replace(string(design("D1")), "**Blocked by:** S1", "**Blocked by:** none", 1))
		f.mergedPR(40, 11)
		f.mergedPR(41, 12)
	}

	closeChange = []string{"close #12 as completed", "close change ticket #10 as completed", "post the closing comment on #10"}
	comment10   = []string{
		"Closed as *completed* by `adp closeout`.",
		"| S1: Walking skeleton — one card payment end to end | #11 | completed |",
		"| S2: Declined cards show an error | #12 | completed |",
		"ADRs: ADR-10-a",
	}
)

// #32's spec §3.3, CL1–CL17, and W3 and W4 of §3.7, with extras.
var closeoutRows = []row{
	closeoutRow("CL1", cl1, []string{"closeout", "10"},
		writeWant{target: "#10 change open in_progress", writes: []string{"close #11 as completed"}, reports: []string{"#12 blocked"},
			mergedPRs: map[int][]int{11: {40}}, criteria: "null"}),
	closeoutRow("CL1/in-progress", func(f *fake) { f.closeIssue(11, "COMPLETED"); f.openPR(41, "ADP-Ticket: #12") }, []string{"closeout", "10"},
		writeWant{target: "#10 change open in_progress", reports: []string{"#12 in-progress"}, criteria: "null"}),
	closeoutRow("CL2", nil, []string{"closeout", "11"},
		writeWant{target: "#11 slice open ready_to_start", reports: []string{"#11 slice-ticket"}, criteria: "null"}),
	closeoutRow("CL3", cl3, []string{"closeout", "10"},
		writeWant{target: "#10 change open in_progress", writes: closeChange, mergedPRs: map[int][]int{12: {40}},
			criteria: "found " + wantCriteria, comment: comment10}),
	closeoutRow("CL4", func(f *fake) { f.closeIssue(11, "COMPLETED"); f.closeIssue(12, "COMPLETED") }, []string{"closeout", "10"},
		writeWant{target: "#10 change open ready_to_close", writes: closeChange[1:], criteria: "found " + wantCriteria}),
	closeoutRow("CL5", cl3, []string{"closeout", "10", "--apply", "--close", "12", "--close-change"},
		writeWant{plan: []string{"closeout", "10"}, made: closeChange,
			wrote: []string{"close #12 COMPLETED", "close #10 COMPLETED", "comment #10"}, comment: comment10,
			states: map[int]string{10: "CLOSED COMPLETED", 12: "CLOSED COMPLETED"}}),
	closeoutRow("CL6", cl3, []string{"closeout", "10", "--apply", "--close-change"},
		writeWant{plan: []string{"closeout", "10"}, errCode: "write-plan-changed", errWrites: []string{
			"close change ticket #10 as completed | #10 wouldn't be Ready to close: S2 (#12) isn't finished",
			"post the closing comment on #10 | #10 wouldn't be Ready to close: S2 (#12) isn't finished"}}),
	closeoutRow("CL7", cl1, []string{"closeout", "10", "--apply", "--close", "11"},
		writeWant{plan: []string{"closeout", "10"}, between: func(f *fake) { f.openPR(42, "ADP-Ticket: #11") },
			errCode: "write-plan-changed", errWrites: []string{"close #11 as completed | #11 is In progress: open PR #42"}}),
	closeoutRow("CL8", cl8, []string{"closeout", "10", "--apply", "--close", "11"},
		writeWant{plan: []string{"closeout", "10"}, made: []string{"close #11 as completed"}, wrote: []string{"close #11 COMPLETED"},
			states: map[int]string{11: "CLOSED COMPLETED", 12: "OPEN", 10: "OPEN"}}),
	closeoutRow("CL9", func(f *fake) { f.mergedPR(41, 20) }, []string{"closeout", "20"},
		writeWant{target: "#20 quickfix open ready_to_close", writes: []string{"close #20 as completed"}, mergedPRs: map[int][]int{20: {41}}, criteria: "null"}),
	closeoutRow("CL9/apply", func(f *fake) { f.mergedPR(41, 20) }, []string{"closeout", "20", "--apply", "--close", "20"},
		writeWant{plan: []string{"closeout", "20"}, made: []string{"close #20 as completed"}, wrote: []string{"close #20 COMPLETED"},
			states: map[int]string{20: "CLOSED COMPLETED"}}),
	closeoutRow("CL10", and(func(f *fake) { f.facts.Issues[12].Body = "ADP-Slice: S1" }, cl8), []string{"closeout", "10"},
		writeWant{target: "#10 change open none", findings: []string{"duplicate-slice-id"}, criteria: "null"}),
	closeoutRow("CL11", and(withDesign("S7"), func(f *fake) { f.mergedPR(40, 11) }), []string{"closeout", "10"},
		writeWant{target: "#10 change open needs_tickets", writes: []string{"close #11 as completed"},
			reports: []string{"#12 blocked", "#10 needs-tickets"}, criteria: "null"}),
	closeoutRow("CL12", nil, []string{"closeout", "10"},
		writeWant{target: "#10 change open in_progress", reports: []string{"#11 ready-to-start", "#12 blocked"}, criteria: "null"}),
	closeoutRow("CL13", func(f *fake) { closeAll(f, "COMPLETED") }, []string{"closeout", "10"},
		writeWant{target: "#10 change closed closed", reports: []string{"#10 nothing-to-close"}, criteria: "null"}),
	closeoutRow("CL14", and(withDesign("S6"), func(f *fake) { f.closeIssue(11, "NOT_PLANNED"); f.closeIssue(12, "NOT_PLANNED") }),
		[]string{"closeout", "10"},
		writeWant{target: "#10 change open ready_to_close", reports: []string{"#10 nothing-delivered"}, criteria: "null"}),
	closeoutRow("CL15", and(cl3, func(f *fake) { f.facts.Files[specPath] = []byte("# Spec: pay\n\n## Intent\n\nPay.\n") }), []string{"closeout", "10"},
		writeWant{target: "#10 change open in_progress", writes: closeChange, criteria: "none"}),
	closeoutRow("CL16", cl1, []string{"closeout", "10", "--apply", "--close", "11,30"},
		writeWant{plan: []string{"closeout", "10"}, errCode: "write-plan-changed",
			errWrites: []string{"close #30 as completed | #30 isn't in the write plan"}}),
	closeoutRow("CL17", and(cl3, func(f *fake) { f.facts.Files[specPath] = []byte(criteriaSpec("4. Acceptance criteria")) }),
		[]string{"closeout", "10"},
		writeWant{target: "#10 change open in_progress", writes: closeChange, criteria: "found " + wantCriteria}),

	closeoutRow("W3", and(cl8, func(f *fake) { f.failAt = 2 }), []string{"closeout", "10", "--apply", "--close", "11,12"},
		writeWant{plan: []string{"closeout", "10"}, errCode: "write-failed",
			errWrites: []string{"close #11 as completed | made", "close #12 as completed | not made"},
			wrote:     []string{"close #11 COMPLETED", "close #12 COMPLETED"},
			rerun:     []string{"closeout", "10"}, rerunWrites: closeChange}),
	closeoutRow("CL/comment-fails", and(cl3, func(f *fake) { f.failAt = 3 }), []string{"closeout", "10", "--apply", "--close", "12", "--close-change"},
		writeWant{plan: []string{"closeout", "10"}, errCode: "write-failed",
			errWrites: []string{"close #12 as completed | made", "close change ticket #10 as completed | made", "post the closing comment on #10 | not made"},
			wrote:     []string{"close #12 COMPLETED", "close #10 COMPLETED", "comment #10"}, errBody: comment10}),
	closeoutRow("CL/quickfix-in-progress", func(f *fake) { f.openPR(41, "ADP-Ticket: #20") }, []string{"closeout", "20"},
		writeWant{target: "#20 quickfix open in_progress", reports: []string{"#20 in-progress"}, criteria: "null"}),
	closeoutRow("CL/quickfix-not-started", nil, []string{"closeout", "20"},
		writeWant{target: "#20 quickfix open ready_to_start", reports: []string{"#20 ready-to-start"}, criteria: "null",
			text: []string{"Build it (`implement` for a slice ticket, `quickfix` for a quickfix ticket), or drop it (`abandon` on the ticket)."}}),
	closeoutRow("CL/outside", nil, []string{"closeout", "30"},
		writeWant{target: "#30 outside open none", reports: []string{"#30 outside-adp"}, criteria: "null",
			text: []string{"If this issue's work is done, close it by hand. To start its work in ADP, run `quickfix` on it for small work, or `spec` for a change."}}),
	closeoutRow("CL/open-pr-names-the-change", and(func(f *fake) { f.closeIssue(11, "COMPLETED"); f.closeIssue(12, "COMPLETED") },
		func(f *fake) { f.openPR(42, "ADP-Ticket: #10") }), []string{"closeout", "10"},
		writeWant{target: "#10 change open in_progress", reports: []string{"#10 in-progress"}, criteria: "null"}),
	closeoutRow("CL/designing", and(noSubIssues, func(f *fake) { f.facts.Paths = []string{"README.md", specPath} }), []string{"closeout", "10"},
		writeWant{target: "#10 change open designing", reports: []string{"#10 not-designed"}, criteria: "null"}),
	closeoutRow("CL/close-change-on-a-quickfix", func(f *fake) { f.mergedPR(41, 20) }, []string{"closeout", "20", "--apply", "--close", "20", "--close-change"},
		writeWant{plan: []string{"closeout", "20"}, errCode: "write-plan-changed",
			errWrites: []string{"close change ticket #20 as completed | #20 isn't a change ticket",
				"post the closing comment on #20 | #20 isn't a change ticket"}}),

	{id: "W4/close-without-apply", args: []string{"closeout", "10", "--close", "11"}, errMsg: "--close and --close-change go only with --apply"},
	{id: "W4/close-change-without-apply", args: []string{"closeout", "10", "--close-change"}, errMsg: "--close and --close-change go only with --apply"},
	{id: "W4/apply-naming-nothing", args: []string{"closeout", "10", "--apply"},
		errMsg: "--apply needs the writes to make: --close with the tickets, or --close-change"},
	{id: "CL/5", args: []string{"closeout", "5"}, errMsg: "#5 is a pull request, not an issue"},
	{id: "CL/99", args: []string{"closeout", "99"}, errMsg: "#99 isn't an issue in this repository"},
	{id: "CL/usage-none", args: []string{"closeout"}, errMsg: "adp closeout takes one issue number"},
	{id: "CL/usage-not-a-number", args: []string{"closeout", "x"}, errMsg: `"x" isn't an issue number`},
}

// criteriaSummary is a write plan's acceptance_criteria as "null", "none"
// or "found <text>".
func criteriaSummary(v any) string {
	m, ok := v.(map[string]any)
	switch {
	case !ok:
		return "null"
	case m["found"] == true:
		return fmt.Sprintf("found %s", m["text"])
	}
	return "none"
}

func containsAll(s string, subs []string) []string {
	var missing []string
	for _, sub := range subs {
		if !strings.Contains(s, sub) {
			missing = append(missing, sub)
		}
	}
	return missing
}
