package cli

import (
	"fmt"
	"strings"

	"github.com/smoyerx/adp/internal/model"
)

// adrEvidence is adp adr's evidence as "<folder>|<ADR>,<ADR>", with "-" for
// a null folder, or "null" when the input isn't taken and adrs is null.
func adrEvidence(result map[string]any) string {
	if result["adrs"] == nil {
		if result["folder"] != nil {
			return fmt.Sprintf("null adrs with folder %v", result["folder"])
		}
		return "null"
	}
	folder := "-"
	if s, ok := result["folder"].(string); ok {
		folder = s
	}
	return folder + "|" + strings.Join(listOf(result["adrs"], adrName), ",")
}

// specifying10 is #10 with no change folder and no sub-issues:
// Specifying (#54's spec §3, base state).
func specifying10(f *fake) {
	noSubIssues(f)
	f.facts.Paths = []string{"README.md"}
}

// designing10 is "#10 Designing": its folder has no design.md, and it has
// no sub-issues.
func designing10(f *fake) {
	noSubIssues(f)
	f.facts.Paths = []string{"README.md", specPath}
}

const adr10a = "devdocs/adr/10-a.md"

// #54's spec §3.4, AD1–AD11, with the extras the plan adds. Each write plan
// is checked whole: no writes, and no reports or findings unless listed.
var adrRows = []row{
	writeRow("AD1", withADR(adr10a, acceptedADR), []string{"adr", "10"},
		writeWant{target: "#10 change open in_progress", evidence: "devdocs/changes/10-pay/|ADR-10-a", adrs: []string{"ADR-10-a"}}),
	writeRow("AD2/designing", designing10, []string{"adr", "10"},
		writeWant{target: "#10 change open designing", evidence: "devdocs/changes/10-pay/|"}),
	writeRow("AD2/specifying", specifying10, []string{"adr", "10"},
		writeWant{target: "#10 change open specifying", evidence: "-|"}),
	writeRow("AD3", nil, []string{"adr", "20"},
		writeWant{target: "#20 quickfix open ready_to_start", evidence: "-|"}),
	writeRow("AD4/open", func(f *fake) { f.openPR(40, "ADP-Ticket: #20") }, []string{"adr", "20"},
		writeWant{target: "#20 quickfix open in_progress", reports: []string{"#20 quickfix-named-by-pr"}, evidence: "null"}),
	writeRow("AD4/open-other-base", func(f *fake) { f.openPROn(40, "feature", "ADP-Ticket: #20") }, []string{"adr", "20"},
		writeWant{target: "#20 quickfix open none", reports: []string{"#20 quickfix-named-by-pr"}, findings: []string{"pr-off-branch"}, evidence: "null"}),
	writeRow("AD4/merged", func(f *fake) { f.mergedPR(41, 20) }, []string{"adr", "20"},
		writeWant{target: "#20 quickfix open ready_to_close", reports: []string{"#20 quickfix-named-by-pr"}, evidence: "null"}),
	writeRow("AD5/none", nil, []string{"adr"},
		writeWant{target: "null", reports: []string{"- adr-no-ticket"}, evidence: "null"}),
	writeRow("AD5/30", nil, []string{"adr", "30"},
		writeWant{target: "#30 outside open none", reports: []string{"#30 adr-no-ticket"}, evidence: "null"}),
	writeRow("AD6", nil, []string{"adr", "11"},
		writeWant{target: "#11 slice open ready_to_start", reports: []string{"#11 adr-slice-ticket"}, evidence: "null"}),
	writeRow("AD7/10", func(f *fake) { closeAll(f, "COMPLETED") }, []string{"adr", "10"},
		writeWant{target: "#10 change closed closed", reports: []string{"#10 closed-ticket"}, evidence: "null"}),
	writeRow("AD7/20", func(f *fake) { f.closeIssue(20, "NOT_PLANNED") }, []string{"adr", "20"},
		writeWant{target: "#20 quickfix closed closed", reports: []string{"#20 closed-ticket"}, evidence: "null"}),
	writeRow("AD7/slice", func(f *fake) { f.closeIssue(11, "COMPLETED") }, []string{"adr", "11"},
		writeWant{target: "#11 slice closed closed", reports: []string{"#11 closed-ticket"}, evidence: "null"}),
	writeRow("AD8/K10", func(f *fake) { f.facts.Issues[12].Body = "ADP-Slice: S1" }, []string{"adr", "10"},
		writeWant{target: "#10 change open none", findings: []string{"duplicate-slice-id"}, evidence: "devdocs/changes/10-pay/|"}),
	writeRow("AD8/S19", withDesign("D26"), []string{"adr", "10"},
		writeWant{target: "#10 change open none", findings: []string{"open-dropped-slice"}, evidence: "devdocs/changes/10-pay/|"}),
	writeRow("AD9", func(f *fake) { f.facts.Issues[30].Labels = []string{model.LabelChange, model.LabelQuickfix} }, []string{"adr", "30"},
		writeWant{target: "#30 none open none", findings: []string{"both-labels"}, evidence: "null"}),
	writeRow("AD10", and(withADR(adr10a, acceptedADR), withADR("libs/x/devdocs/adr/10-b.md", supersededADR), withADR("devdocs/adr/100-c.md", acceptedADR)),
		[]string{"adr", "10"},
		writeWant{target: "#10 change open in_progress", evidence: "devdocs/changes/10-pay/|ADR-10-a,ADR-10-b", adrs: []string{"ADR-10-a", "ADR-10-b"}}),
	{id: "AD11", args: []string{"adr", "10", "--apply"}, errMsg: "unknown flag: --apply"},
	{id: "AD/5", args: []string{"adr", "5"}, errMsg: "#5 is a pull request, not an issue"},
	{id: "AD/99", args: []string{"adr", "99"}, errMsg: "#99 isn't an issue in this repository"},
	{id: "AD/usage-two", args: []string{"adr", "10", "11"}, errMsg: "adp adr takes at most one issue number"},
	{id: "AD/usage-not-a-number", args: []string{"adr", "x"}, errMsg: `"x" isn't an issue number`},
}
