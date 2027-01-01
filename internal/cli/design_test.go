package cli

import (
	"fmt"

	"github.com/smoyerx/adp/internal/model"
)

// designEvidence is adp design's evidence as "<folder>|<spec>", each "null"
// when it's null.
func designEvidence(result map[string]any) string {
	field := func(k string) string {
		v, ok := result[k]
		switch {
		case !ok:
			return "missing"
		case v == nil:
			return "null"
		}
		return fmt.Sprint(v)
	}
	return field("folder") + "|" + field("spec")
}

const designing10Evidence = "devdocs/changes/10-pay/|devdocs/changes/10-pay/spec.md"

// #54's spec §3.3, DS1–DS9, with the extras the plan adds. Each write plan
// is checked whole: no writes, and no reports, findings or warnings unless
// listed.
var designRows = []row{
	writeRow("DS1", designing10, []string{"design", "10"},
		writeWant{target: "#10 change open designing", evidence: designing10Evidence, text: []string{"devdocs/changes/10-pay/", "devdocs/changes/10-pay/spec.md"}}),
	writeRow("DS2", and(designing10, func(f *fake) { f.openPR(40, "ADP-Ticket: #10") }), []string{"design", "10"},
		writeWant{target: "#10 change open designing", warnings: []string{"open-pr #40"}, evidence: designing10Evidence}),
	writeRow("DS3", specifying10, []string{"design", "10"},
		writeWant{target: "#10 change open specifying", reports: []string{"#10 design-not-specified"}, evidence: "null|null"}),
	writeRow("DS4", nil, []string{"design", "10"},
		writeWant{target: "#10 change open in_progress", reports: []string{"#10 design-merged"}, evidence: "null|null"}),
	writeRow("DS4/needs-tickets", noSubIssues, []string{"design", "10"},
		writeWant{target: "#10 change open needs_tickets", reports: []string{"#10 design-merged"}, evidence: "null|null"}),
	writeRow("DS5", func(f *fake) { closeAll(f, "COMPLETED") }, []string{"design", "10"},
		writeWant{target: "#10 change closed closed", reports: []string{"#10 closed-ticket"}, evidence: "null|null"}),
	writeRow("DS5/slice", func(f *fake) { f.closeIssue(11, "COMPLETED") }, []string{"design", "11"},
		writeWant{target: "#11 slice closed closed", reports: []string{"#11 closed-ticket"}, evidence: "null|null"}),
	writeRow("DS6", nil, []string{"design", "11"},
		writeWant{target: "#11 slice open ready_to_start", reports: []string{"#11 slice-ticket"}, evidence: "null|null"}),
	writeRow("DS7/20", nil, []string{"design", "20"},
		writeWant{target: "#20 quickfix open ready_to_start", reports: []string{"#20 design-takes-change"}, evidence: "null|null"}),
	writeRow("DS7/30", nil, []string{"design", "30"},
		writeWant{target: "#30 outside open none", reports: []string{"#30 design-takes-change"}, evidence: "null|null"}),
	writeRow("DS8", func(f *fake) { f.facts.Issues[12].Body = "ADP-Slice: S1" }, []string{"design", "10"},
		writeWant{target: "#10 change open none", findings: []string{"duplicate-slice-id"}, evidence: "null|null"}),
	writeRow("DS8/off-branch", and(designing10, func(f *fake) { f.openPROn(40, "feature", "ADP-Ticket: #10") }), []string{"design", "10"},
		writeWant{target: "#10 change open none", findings: []string{"pr-off-branch"}, evidence: "null|null"}),
	writeRow("DS8/both-labels", func(f *fake) { f.facts.Issues[30].Labels = []string{model.LabelChange, model.LabelQuickfix} }, []string{"design", "30"},
		writeWant{target: "#30 none open none", findings: []string{"both-labels"}, evidence: "null|null"}),
	{id: "DS9", args: []string{"design", "10", "--apply"}, errMsg: "unknown flag: --apply"},
	{id: "DS/5", args: []string{"design", "5"}, errMsg: "#5 is a pull request, not an issue"},
	{id: "DS/99", args: []string{"design", "99"}, errMsg: "#99 isn't an issue in this repository"},
	{id: "DS/usage-none", args: []string{"design"}, errMsg: "adp design takes one issue number"},
	{id: "DS/usage-two", args: []string{"design", "10", "11"}, errMsg: "adp design takes one issue number"},
	{id: "DS/usage-not-a-number", args: []string{"design", "x"}, errMsg: `"x" isn't an issue number`},
}
