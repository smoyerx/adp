package cli

import "fmt"

// abandonRow is a write row in #32's spec §3's base state for abandon:
// devdocs/adr/10-a.md exists.
func abandonRow(id string, given func(*fake), args []string, w writeWant) row {
	return writeRow(id, and(withADR("devdocs/adr/10-a.md", acceptedADR), orNothing(given)), args, w)
}

// stopSummary is a stop as "#N code #PR…".
func stopSummary(v any) string {
	m := v.(map[string]any)
	s := fmt.Sprintf("#%d %s", int(m["issue"].(float64)), m["code"])
	for _, n := range m["prs"].([]any) {
		s += fmt.Sprintf(" #%d", int(n.(float64)))
	}
	return s
}

// mergedSummary is a merged entry as "#N state #PR…".
func mergedSummary(v any) string {
	m := v.(map[string]any)
	s := fmt.Sprintf("#%d %s", int(m["issue"].(float64)), m["state"])
	for _, n := range m["prs"].([]any) {
		s += fmt.Sprintf(" #%d", int(n.(float64)))
	}
	return s
}

func adrName(v any) string { return v.(map[string]any)["name"].(string) }

var (
	// AB1: a merged PR names #11.
	ab1 = func(f *fake) { f.mergedPR(40, 11) }

	abandonChange = []string{"close #11 as not planned", "close #12 as not planned",
		"close change ticket #10 as not planned", "post the closing comment on #10"}
	abandonComment = []string{
		"Closed as *not planned* by `adp abandon`.",
		"| S1: Walking skeleton — one card payment end to end | #11 | not planned |",
		"| S2: Declined cards show an error | #12 | not planned |",
		"ADRs: ADR-10-a",
	}
	sliceWarnings = []string{"unblocks-dependents", "spec-may-overpromise"}
)

// #32's spec §3.4, AB1–AB11, with extras.
var abandonRows = []row{
	abandonRow("AB1", ab1, []string{"abandon", "10"},
		writeWant{target: "#10 change open in_progress", writes: abandonChange, mergedPRs: map[int][]int{11: {40}},
			merged: []string{"#10 open", "#11 open #40", "#12 open"}, adrs: []string{"ADR-10-a"}, comment: abandonComment}),
	abandonRow("AB2", func(f *fake) { f.openPROn(41, "release-1", "ADP-Ticket: #12") }, []string{"abandon", "10"},
		writeWant{target: "#10 change open none", stops: []string{"#12 open-pr-names-ticket #41"},
			findings: []string{"pr-off-branch"}, merged: []string{"#10 open", "#11 open", "#12 open"}, adrs: []string{"ADR-10-a"}}),
	abandonRow("AB3", nil, []string{"abandon", "11"},
		writeWant{target: "#11 slice open ready_to_start", writes: []string{"close #11 as not planned"},
			warnings: sliceWarnings, merged: []string{"#11 open"}}),
	abandonRow("AB4/S19", withDesign("D26"), []string{"abandon", "12"},
		writeWant{target: "#12 slice open none", writes: []string{"close #12 as not planned"},
			findings: []string{"open-dropped-slice"}, merged: []string{"#12 open"}}),
	abandonRow("AB4/S20", func(f *fake) { f.facts.Issues[12].Body = "ADP-Slice: S9" }, []string{"abandon", "12"},
		writeWant{target: "#12 slice open none", writes: []string{"close #12 as not planned"},
			findings: []string{"unknown-slice"}, warnings: []string{"spec-may-overpromise"}, merged: []string{"#12 open"}}),
	abandonRow("AB5", func(f *fake) { f.facts.Issues[12].Body = "" }, []string{"abandon", "10"},
		writeWant{target: "#10 change open none", findings: []string{"not-a-slice-ticket"}}),
	abandonRow("AB5/duplicate", func(f *fake) { f.facts.Issues[12].Body = "ADP-Slice: S1" }, []string{"abandon", "10"},
		writeWant{target: "#10 change open none", findings: []string{"duplicate-slice-id"}}),
	abandonRow("AB5/both-labels", func(f *fake) { f.facts.Issues[20].Labels = append(f.facts.Issues[20].Labels, "adp:change") },
		[]string{"abandon", "20"}, writeWant{target: "#20 none open none", findings: []string{"both-labels"}}),
	abandonRow("AB6/30", nil, []string{"abandon", "30"},
		writeWant{target: "#30 outside open none", reports: []string{"#30 abandon-outside-adp"}}),
	abandonRow("AB6/20", func(f *fake) { f.closeIssue(20, "COMPLETED") }, []string{"abandon", "20"},
		writeWant{target: "#20 quickfix closed closed", reports: []string{"#20 nothing-to-abandon"}}),
	abandonRow("AB6/10", func(f *fake) { closeAll(f, "COMPLETED") }, []string{"abandon", "10"},
		writeWant{target: "#10 change closed closed", reports: []string{"#10 nothing-to-abandon"}}),
	abandonRow("AB7", and(withADR("devdocs/adr/20-x.md", acceptedADR), func(f *fake) { f.mergedPR(41, 20) }), []string{"abandon", "20"},
		writeWant{target: "#20 quickfix open ready_to_close", writes: []string{"close #20 as not planned"}, mergedPRs: map[int][]int{20: {41}},
			merged: []string{"#20 open #41"}, adrs: []string{"ADR-20-x"}}),
	abandonRow("AB8", ab1, []string{"abandon", "10", "--apply", "--close", "11,12,10"},
		writeWant{plan: []string{"abandon", "10"}, made: abandonChange,
			wrote:   []string{"close #11 NOT_PLANNED", "close #12 NOT_PLANNED", "close #10 NOT_PLANNED", "comment #10"},
			comment: abandonComment,
			states:  map[int]string{10: "CLOSED NOT_PLANNED", 11: "CLOSED NOT_PLANNED", 12: "CLOSED NOT_PLANNED"}}),
	abandonRow("AB8/any-order", ab1, []string{"abandon", "10", "--apply", "--close", "10", "--close", "12,11"},
		writeWant{plan: []string{"abandon", "10"}, made: abandonChange,
			wrote: []string{"close #11 NOT_PLANNED", "close #12 NOT_PLANNED", "close #10 NOT_PLANNED", "comment #10"}}),
	abandonRow("AB9", ab1, []string{"abandon", "10", "--apply", "--close", "12,10"},
		writeWant{plan: []string{"abandon", "10"}, errCode: "write-plan-changed",
			errWrites: []string{"close #11 as not planned | the write plan makes this write, but it was not named"}}),
	abandonRow("AB9/extra", ab1, []string{"abandon", "10", "--apply", "--close", "11,12,10,30"},
		writeWant{plan: []string{"abandon", "10"}, errCode: "write-plan-changed",
			errWrites: []string{"close #30 as not planned | the write plan doesn't make this write"}}),
	abandonRow("AB10", func(f *fake) { f.mergedPR(40, 11); f.closeIssue(11, "COMPLETED") }, []string{"abandon", "10"},
		writeWant{target: "#10 change open in_progress", writes: abandonChange[1:],
			merged: []string{"#10 open", "#11 closed #40", "#12 open"}, adrs: []string{"ADR-10-a"},
			comment: []string{"| S1: Walking skeleton — one card payment end to end | #11 | completed |",
				"| S2: Declined cards show an error | #12 | not planned |"}}),
	abandonRow("AB11", ab1, []string{"abandon", "10", "--apply", "--close", "11,12,10"},
		writeWant{plan: []string{"abandon", "10"}, between: func(f *fake) { f.openPR(42, "ADP-Ticket: #11") },
			errCode: "write-plan-changed", errWrites: []string{
				"close #11 as not planned | #11 is named by open PR #42",
				"close #12 as not planned | #11 is named by open PR #42",
				"close #10 as not planned | #11 is named by open PR #42"}}),

	abandonRow("AB/open-pr-names-the-change", func(f *fake) { f.openPR(42, "ADP-Ticket: #10") }, []string{"abandon", "10"},
		writeWant{target: "#10 change open in_progress", stops: []string{"#10 open-pr-names-ticket #42"},
			merged: []string{"#10 open", "#11 open", "#12 open"}, adrs: []string{"ADR-10-a"}}),
	abandonRow("AB/slice-stop", func(f *fake) { f.openPR(42, "ADP-Ticket: #11") }, []string{"abandon", "11"},
		writeWant{target: "#11 slice open in_progress", stops: []string{"#11 open-pr-names-ticket #42"}, merged: []string{"#11 open"}}),
	abandonRow("AB/last-slice", nil, []string{"abandon", "12"},
		writeWant{target: "#12 slice open blocked", writes: []string{"close #12 as not planned"},
			warnings: []string{"spec-may-overpromise"}, merged: []string{"#12 open"}}),
	abandonRow("AB/dependent-finished", func(f *fake) { f.closeIssue(12, "NOT_PLANNED") }, []string{"abandon", "11"},
		writeWant{target: "#11 slice open ready_to_start", writes: []string{"close #11 as not planned"},
			warnings: []string{"spec-may-overpromise"}, merged: []string{"#11 open"}}),
	abandonRow("AB/under-closed-change", func(f *fake) { f.closeIssue(10, "COMPLETED") }, []string{"abandon", "11"},
		writeWant{target: "#11 slice open none", writes: []string{"close #11 as not planned"},
			warnings: []string{"unblocks-dependents"}, findings: []string{"open-slice-under-closed-change", "open-slice-under-closed-change"},
			merged: []string{"#11 open"}}),
	abandonRow("AB/specifying", and(noSubIssues, func(f *fake) { f.facts.Paths = []string{"README.md", "devdocs/adr/10-a.md"} }), []string{"abandon", "10"},
		writeWant{target: "#10 change open specifying", writes: []string{"close change ticket #10 as not planned", "post the closing comment on #10"},
			merged: []string{"#10 open"}, adrs: []string{"ADR-10-a"}, comment: []string{"No slices.", "ADRs: ADR-10-a"}}),
	abandonRow("AB/unknown-slice-in-comment", func(f *fake) { f.facts.Issues[12].Body = "ADP-Slice: S9" }, []string{"abandon", "10"},
		writeWant{target: "#10 change open none", writes: abandonChange, findings: []string{"unknown-slice"},
			merged: []string{"#10 open", "#11 open", "#12 open"}, adrs: []string{"ADR-10-a"},
			comment: []string{"| S2: Declined cards show an error | — | no ticket |", "| S9 | #12 | not planned |"}}),
	abandonRow("AB/quickfix-apply", nil, []string{"abandon", "20", "--apply", "--close", "20"},
		writeWant{plan: []string{"abandon", "20"}, made: []string{"close #20 as not planned"}, wrote: []string{"close #20 NOT_PLANNED"},
			states: map[int]string{20: "CLOSED NOT_PLANNED"}}),
	abandonRow("AB/slice-apply", nil, []string{"abandon", "11", "--apply", "--close", "11"},
		writeWant{plan: []string{"abandon", "11"}, made: []string{"close #11 as not planned"}, wrote: []string{"close #11 NOT_PLANNED"},
			states: map[int]string{11: "CLOSED NOT_PLANNED", 10: "OPEN"}}),
	abandonRow("AB/comment-fails", and(ab1, func(f *fake) { f.failAt = 4 }), []string{"abandon", "10", "--apply", "--close", "11,12,10"},
		writeWant{plan: []string{"abandon", "10"}, errCode: "write-failed",
			errWrites: []string{"close #11 as not planned | made", "close #12 as not planned | made",
				"close change ticket #10 as not planned | made", "post the closing comment on #10 | not made"},
			wrote: []string{"close #11 NOT_PLANNED", "close #12 NOT_PLANNED", "close #10 NOT_PLANNED", "comment #10"}, errBody: abandonComment}),

	{id: "AB/close-without-apply", args: []string{"abandon", "10", "--close", "11"}, errMsg: "--close goes only with --apply"},
	{id: "AB/apply-naming-nothing", args: []string{"abandon", "10", "--apply"}, errMsg: "--apply needs the writes to make: --close with every issue the write plan closes"},
	{id: "AB/5", args: []string{"abandon", "5"}, errMsg: "#5 is a pull request, not an issue"},
	{id: "AB/99", args: []string{"abandon", "99"}, errMsg: "#99 isn't an issue in this repository"},
	{id: "AB/usage-none", args: []string{"abandon"}, errMsg: "adp abandon takes one issue number"},
	{id: "AB/usage-not-a-number", args: []string{"abandon", "x"}, errMsg: `"x" isn't an issue number`},
}
