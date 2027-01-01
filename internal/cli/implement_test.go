package cli

import (
	"fmt"
	"strings"
)

// warningSummary is a warning as "code ann bo" or "code #40 #41".
func warningSummary(v any) string {
	m := v.(map[string]any)
	parts := []string{m["code"].(string)}
	for _, a := range m["assignees"].([]any) {
		parts = append(parts, a.(string))
	}
	for _, n := range m["prs"].([]any) {
		parts = append(parts, fmt.Sprintf("#%d", int(n.(float64))))
	}
	return strings.Join(parts, " ")
}

// changeSummary is a write plan's change as "#10 <folder> <spec> <design>
// S1 <title>", or "null".
func changeSummary(v any) string {
	m, ok := v.(map[string]any)
	if !ok {
		return "null"
	}
	slice := m["slice"].(map[string]any)
	return fmt.Sprintf("#%d %s %s %s %s %s", int(m["ticket"].(float64)), m["folder"], m["spec"], m["design"], slice["id"], slice["title"])
}

const changeC = "#10 devdocs/changes/10-pay/ devdocs/changes/10-pay/spec.md devdocs/changes/10-pay/design.md S1 Walking skeleton — one card payment end to end"

// issueText is a write plan's issue text as "title|body", each "null" when
// it's null and "missing" when it's absent.
func issueText(result map[string]any) string {
	var parts []string
	for _, k := range []string{"title", "body"} {
		v, ok := result[k]
		switch {
		case !ok:
			parts = append(parts, "missing")
		case v == nil:
			parts = append(parts, "null")
		default:
			parts = append(parts, fmt.Sprint(v))
		}
	}
	return strings.Join(parts, "|")
}

// withText gives issue n a title and body, for its text.
func withText(n int, title, body string) func(*fake) {
	return func(f *fake) { f.facts.Issues[n].Title, f.facts.Issues[n].Body = title, body }
}

func assignees(n int, logins ...string) func(*fake) {
	return func(f *fake) { f.facts.Issues[n].Assignees = logins }
}

// #32's spec §3.7, with the extras the design and plan add, and #355's spec
// §3.1, whose BQ rows replace I8, I13 and I14's quickfix and outside cases.
var implementRows = []row{
	writeRow("BQ8", withText(20, "Fix the typo", "In the README."), []string{"implement", "20"},
		writeWant{target: "#20 quickfix open ready_to_start", reports: []string{"#20 implement-quickfix"}, change: "null",
			issueText: "null|null", text: []string{"Run `quickfix` on it."}}),
	writeRow("BQ8/assigned", assignees(20, "ann"), []string{"implement", "20"},
		writeWant{target: "#20 quickfix open ready_to_start", reports: []string{"#20 implement-quickfix"}, change: "null"}),
	writeRow("BQ8/finding", func(f *fake) { f.openPROn(40, "feature", "ADP-Ticket: #20") }, []string{"implement", "20"},
		writeWant{target: "#20 quickfix open none", reports: []string{"#20 implement-quickfix"}, findings: []string{"pr-off-branch"}, change: "null"}),
	writeRow("BQ8/apply", nil, []string{"implement", "20", "--apply", "--assign"},
		writeWant{errCode: "write-plan-changed", errWrites: []string{"assign the current user to #20 | #20 is a quickfix ticket"}}),
	writeRow("BQ9", withText(30, "Refund flow", "Soon."), []string{"implement", "30"},
		writeWant{target: "#30 outside open none", reports: []string{"#30 implement-outside-adp"}, change: "null",
			issueText: "null|null", text: []string{"Run `quickfix` on it for small work, or `spec` for a change."}}),
	writeRow("BQ9/named-by-pr", func(f *fake) { f.openPR(40, "ADP-Ticket: #30") }, []string{"implement", "30"},
		writeWant{target: "#30 outside open none", reports: []string{"#30 implement-outside-adp"}, findings: []string{"pr-names-outside-adp"}, change: "null"}),
	writeRow("BQ9/apply", nil, []string{"implement", "30", "--apply", "--assign"},
		writeWant{errCode: "write-plan-changed", errWrites: []string{"assign the current user to #30 | #30 is outside ADP"}}),
	writeRow("BQ10", nil, []string{"implement", "11"},
		writeWant{target: "#11 slice open ready_to_start", writes: []string{"assign the current user to #11"}, change: changeC}),
	{id: "BQ11", args: []string{"implement", "11", "--apply", "--assign", "--label"}, errMsg: "unknown flag: --label"},
	writeRow("I1", nil, []string{"implement", "11"},
		writeWant{target: "#11 slice open ready_to_start", writes: []string{"assign the current user to #11"}, change: changeC}),
	writeRow("I2", assignees(11, "me"), []string{"implement", "11"},
		writeWant{target: "#11 slice open ready_to_start", change: changeC}),
	writeRow("I2/also-ann", assignees(11, "me", "ann"), []string{"implement", "11"},
		writeWant{target: "#11 slice open ready_to_start", warnings: []string{"assigned-to-other ann"}, change: changeC}),
	writeRow("I3", assignees(11, "ann"), []string{"implement", "11"},
		writeWant{target: "#11 slice open ready_to_start", writes: []string{"assign the current user to #11"},
			warnings: []string{"assigned-to-other ann"}, change: changeC}),
	writeRow("I4", func(f *fake) { f.openPR(40, "ADP-Ticket: #11") }, []string{"implement", "11"},
		writeWant{target: "#11 slice open in_progress", writes: []string{"assign the current user to #11"},
			warnings: []string{"open-pr #40"}, change: changeC}),
	writeRow("I5", nil, []string{"implement", "12"},
		writeWant{target: "#12 slice open blocked", reports: []string{"#12 blocked"},
			change: "#10 devdocs/changes/10-pay/ devdocs/changes/10-pay/spec.md devdocs/changes/10-pay/design.md S2 Declined cards show an error"}),
	writeRow("I6", nil, []string{"implement", "10"},
		writeWant{target: "#10 change open in_progress", reports: []string{"#10 change-ticket"}, change: "null"}),
	writeRow("I7", func(f *fake) { f.closeIssue(11, "COMPLETED") }, []string{"implement", "11"},
		writeWant{target: "#11 slice closed closed", reports: []string{"#11 closed-ticket"}, change: changeC}),
	writeRow("I7/outside", func(f *fake) { f.closeIssue(30, "COMPLETED") }, []string{"implement", "30"},
		writeWant{target: "#30 outside closed none", reports: []string{"#30 closed-ticket"}, change: "null"}),
	writeRow("I9", func(f *fake) { f.facts.Issues[12].Body = "ADP-Slice: S1" }, []string{"implement", "11"},
		writeWant{target: "#11 none open none", findings: []string{"duplicate-slice-id"}, change: "null"}),
	writeRow("I14", func(f *fake) { f.facts.Issues[11].Title = "Walking skeleton" }, []string{"implement", "11"},
		writeWant{target: "#11 slice open ready_to_start", writes: []string{"assign the current user to #11"}, change: changeC,
			issueText: "Walking skeleton|ADP-Slice: S1"}),
	writeRow("I14/assigned", assignees(11, "me"), []string{"implement", "11"},
		writeWant{target: "#11 slice open ready_to_start", change: changeC, issueText: "Walking skeleton|ADP-Slice: S1"}),
	writeRow("I15", func(f *fake) { withText(20, "Fix the typo", "In the README.")(f); f.closeIssue(20, "COMPLETED") }, []string{"implement", "20"},
		writeWant{target: "#20 quickfix closed closed", reports: []string{"#20 closed-ticket"}, change: "null", issueText: "null|null"}),
	writeRow("I15/blocked", nil, []string{"implement", "12"},
		writeWant{target: "#12 slice open blocked", reports: []string{"#12 blocked"},
			change: "#10 devdocs/changes/10-pay/ devdocs/changes/10-pay/spec.md devdocs/changes/10-pay/design.md S2 Declined cards show an error", issueText: "null|null"}),
	writeRow("I15/change", nil, []string{"implement", "10"},
		writeWant{target: "#10 change open in_progress", reports: []string{"#10 change-ticket"}, change: "null", issueText: "null|null"}),
	writeRow("I15/finding", func(f *fake) { f.facts.Issues[12].Body = "ADP-Slice: S1" }, []string{"implement", "11"},
		writeWant{target: "#11 none open none", findings: []string{"duplicate-slice-id"}, change: "null", issueText: "null|null"}),
	writeRow("I15/apply", nil, []string{"implement", "11", "--apply", "--assign"},
		writeWant{plan: []string{"implement", "11"}, made: []string{"assign the current user to #11"}, wrote: []string{"assign #11"}, issueText: "missing|missing"}),
	writeRow("I10", nil, []string{"implement", "11", "--apply", "--assign"},
		writeWant{plan: []string{"implement", "11"}, made: []string{"assign the current user to #11"}, wrote: []string{"assign #11"},
			assignees: map[int][]string{11: {"me"}}}),
	writeRow("I11", assignees(11, "ann"), []string{"implement", "11", "--apply", "--assign"},
		writeWant{plan: []string{"implement", "11"}, made: []string{"assign the current user to #11"}, wrote: []string{"assign #11"},
			assignees: map[int][]string{11: {"ann", "me"}}}),
	writeRow("I12", nil, []string{"implement", "11", "--apply", "--assign"},
		writeWant{plan: []string{"implement", "11"}, between: func(f *fake) { f.closeIssue(11, "COMPLETED") },
			errCode: "write-plan-changed", errWrites: []string{"assign the current user to #11 | #11 is closed"}}),
	writeRow("I/refused", func(f *fake) { f.failAt = 1 }, []string{"implement", "11", "--apply", "--assign"},
		writeWant{errCode: "write-failed", errWrites: []string{"assign the current user to #11 | not made"}, wrote: []string{"assign #11"}}),
	{id: "I/5", args: []string{"implement", "5"}, errMsg: "#5 is a pull request, not an issue"},
	{id: "I/99", args: []string{"implement", "99"}, errMsg: "#99 isn't an issue in this repository"},
	{id: "I/usage-none", args: []string{"implement"}, errMsg: "adp implement takes one issue number"},
	{id: "I/usage-not-a-number", args: []string{"implement", "x"}, errMsg: `"x" isn't an issue number`},
	{id: "I/usage-two", args: []string{"implement", "11", "12"}, errMsg: "adp implement takes one issue number"},
	{id: "I/usage-assign-without-apply", args: []string{"implement", "11", "--assign"}, errMsg: "--assign goes only with --apply"},
	{id: "I/usage-apply-naming-nothing", args: []string{"implement", "11", "--apply"},
		errMsg: "--apply needs the write to make: --assign"},
}
