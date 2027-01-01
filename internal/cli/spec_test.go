package cli

import (
	"fmt"
	"slices"
	"strings"

	"github.com/smoyerx/adp/internal/model"
)

// specEvidence is adp spec's evidence as "title|body|slug|devdocs|folder",
// each "null" when it's null.
func specEvidence(result map[string]any) string {
	var parts []string
	for _, k := range []string{"title", "body", "slug", "devdocs", "folder"} {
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

// with40 adds #40, an open change ticket with no change folder: Specifying
// (#54's spec §3, base state). It isn't in base(), where it would be in
// every overview row.
func with40(f *fake) {
	f.issue(40, "Refunds by card.", model.LabelChange)
	f.facts.Issues[40].Title = "Card refunds"
}

// badProjectPath is the error for a project path that isn't a directory, the
// same from adp spec and adp list --adrs.
func badProjectPath(p string) string {
	return fmt.Sprintf("project path %q isn't a directory on the default branch: give a path relative to the repository root, such as products/app1, or . for the root project", p)
}

// noRootDevdocs drops the root devdocs/ from the default branch's tree.
func noRootDevdocs(f *fake) {
	f.facts.Paths = slices.DeleteFunc(f.facts.Paths, func(p string) bool { return strings.HasPrefix(p, "devdocs/") })
}

// withBody30 gives #30 a body, for its evidence.
func withBody30(f *fake) { f.facts.Issues[30].Body = "Customers can't get refunds." }

const (
	refund30 = "Refund flow|Customers can't get refunds.|refund-flow|"
	card40   = "Card refunds|Refunds by card.|card-refunds|devdocs/|devdocs/changes/40-card-refunds/"
)

// #54's spec §3.1, SP3–SP18, less its cases with no issue, which #355's BQ13
// and BQ14 replace, with the extras the plan adds. Each write plan
// is checked whole: no writes, and no reports, findings or warnings unless
// listed.
var specRows = []row{
	writeRow("BQ13", nil, []string{"spec"},
		writeWant{target: "null", reports: []string{"- no-issue"}, evidence: "null|null|null|null|null", text: []string{"write one with `capture` first"}}),
	writeRow("BQ13/project-path", nil, []string{"spec", "--project-path", "libs/x"},
		writeWant{target: "null", reports: []string{"- no-issue"}, evidence: "null|null|null|null|null"}),
	{id: "BQ14/spec-create", args: []string{"spec", "--apply", "--create"}, errMsg: "unknown flag: --create"},
	{id: "SP/scope-gone", args: []string{"spec", "30", "--scope", "libs/x"}, errMsg: "unknown flag: --scope"},
	{id: "BQ14/spec-title", args: []string{"spec", "--title", "T"}, errMsg: "unknown flag: --title"},
	writeRow("SP3", withBody30, []string{"spec", "30"},
		writeWant{target: "#30 outside open none", writes: []string{"add adp:change to #30"}, evidence: refund30 + "devdocs/|devdocs/changes/30-refund-flow/", text: []string{"devdocs/changes/30-refund-flow/", "Refund flow"}}),
	writeRow("SP3/no-root-devdocs", and(withBody30, noRootDevdocs), []string{"spec", "30"},
		writeWant{target: "#30 outside open none", writes: []string{"add adp:change to #30"}, evidence: refund30 + "devdocs/|devdocs/changes/30-refund-flow/"}),
	writeRow("SP3/open-pr", and(withBody30, func(f *fake) { f.openPR(40, "ADP-Ticket: #30") }), []string{"spec", "30"},
		writeWant{target: "#30 outside open none", writes: []string{"add adp:change to #30"}, findings: []string{"pr-names-outside-adp"}, evidence: refund30 + "devdocs/|devdocs/changes/30-refund-flow/"}),
	writeRow("SP4", with40, []string{"spec", "40"},
		writeWant{target: "#40 change open specifying", evidence: card40}),
	writeRow("SP5", and(with40, func(f *fake) { f.openPR(41, "ADP-Ticket: #40") }), []string{"spec", "40"},
		writeWant{target: "#40 change open specifying", warnings: []string{"open-pr #41"}, evidence: card40}),
	writeRow("SP5/off-branch", and(with40, func(f *fake) { f.openPROn(41, "feature", "ADP-Ticket: #40") }), []string{"spec", "40"},
		writeWant{target: "#40 change open none", findings: []string{"pr-off-branch"}, evidence: "null|null|null|null|null"}),
	writeRow("SP6", nil, []string{"spec", "10"},
		writeWant{target: "#10 change open in_progress", reports: []string{"#10 spec-merged"}, evidence: "null|null|null|null|null"}),
	writeRow("SP6/designing", designing10, []string{"spec", "10"},
		writeWant{target: "#10 change open designing", reports: []string{"#10 spec-merged"}, evidence: "null|null|null|null|null", text: []string{"Designing"}}),
	writeRow("SP6/finding", func(f *fake) { f.facts.Issues[12].Body = "ADP-Slice: S1" }, []string{"spec", "10"},
		writeWant{target: "#10 change open none", reports: []string{"#10 spec-merged"}, findings: []string{"duplicate-slice-id"}, evidence: "null|null|null|null|null"}),
	writeRow("SP7/11", nil, []string{"spec", "11"},
		writeWant{target: "#11 slice open ready_to_start", reports: []string{"#11 spec-adp-ticket"}, evidence: "null|null|null|null|null"}),
	writeRow("SP7/20", nil, []string{"spec", "20"},
		writeWant{target: "#20 quickfix open ready_to_start", reports: []string{"#20 spec-adp-ticket"}, evidence: "null|null|null|null|null"}),
	writeRow("SP8", func(f *fake) { f.closeIssue(30, "COMPLETED") }, []string{"spec", "30"},
		writeWant{target: "#30 outside closed none", reports: []string{"#30 spec-closed"}, evidence: "null|null|null|null|null"}),
	writeRow("SP8/change", func(f *fake) { closeAll(f, "NOT_PLANNED") }, []string{"spec", "10"},
		writeWant{target: "#10 change closed closed", reports: []string{"#10 spec-closed"}, evidence: "null|null|null|null|null"}),
	writeRow("SP9", func(f *fake) { f.facts.Issues[30].Labels = []string{model.LabelChange, model.LabelQuickfix} }, []string{"spec", "30"},
		writeWant{target: "#30 none open none", findings: []string{"both-labels"}, evidence: "null|null|null|null|null"}),
	writeRow("SP10", withBody30, []string{"spec", "30", "--project-path", "libs/x"},
		writeWant{target: "#30 outside open none", writes: []string{"add adp:change to #30"}, evidence: refund30 + "libs/x/devdocs/|libs/x/devdocs/changes/30-refund-flow/"}),
	writeRow("SP10/cleaned", withBody30, []string{"spec", "30", "--project-path", "/libs/x/"},
		writeWant{target: "#30 outside open none", writes: []string{"add adp:change to #30"}, evidence: refund30 + "libs/x/devdocs/|libs/x/devdocs/changes/30-refund-flow/"}),
	writeRow("SP11", withBody30, []string{"spec", "30", "--project-path", "libs/y"},
		writeWant{target: "#30 outside open none", writes: []string{"add adp:change to #30"}, warnings: []string{"devdocs-missing"},
			evidence: refund30 + "libs/y/devdocs/|libs/y/devdocs/changes/30-refund-flow/", text: []string{"libs/y/devdocs/"}}),
	writeRow("SP11/report", nil, []string{"spec", "11", "--project-path", "libs/y"},
		writeWant{target: "#11 slice open ready_to_start", reports: []string{"#11 spec-adp-ticket"}, evidence: "null|null|null|null|null"}),
	{id: "SP12/no-such", args: []string{"spec", "30", "--project-path", "no/such"}, errMsg: badProjectPath("no/such")},
	{id: "SP12/file", args: []string{"spec", "30", "--project-path", "devdocs/changes/10-pay/spec.md"}, errMsg: badProjectPath("devdocs/changes/10-pay/spec.md")},
	writeRow("SP13", withBody30, []string{"spec", "30", "--project-path", "."},
		writeWant{target: "#30 outside open none", writes: []string{"add adp:change to #30"}, evidence: refund30 + "devdocs/|devdocs/changes/30-refund-flow/"}),
	writeRow("SP13/no-root-devdocs", and(withBody30, noRootDevdocs), []string{"spec", "30", "--project-path", "."},
		writeWant{target: "#30 outside open none", writes: []string{"add adp:change to #30"}, warnings: []string{"devdocs-missing"}, evidence: refund30 + "devdocs/|devdocs/changes/30-refund-flow/"}),
	writeRow("SP15", func(f *fake) { f.facts.Issues[30].Labels = []string{"bug"}; f.facts.Issues[30].Title = "Refund flow" }, []string{"spec", "30", "--apply", "--adopt"},
		writeWant{plan: []string{"spec", "30"}, made: []string{"add adp:change to #30"}, folderName: "30-refund-flow",
			wrote: []string{"label #30 adp:change"}, labels: map[int][]string{30: {"bug", model.LabelChange}}}),
	writeRow("SP16", nil, []string{"spec", "30", "--apply", "--adopt"},
		writeWant{plan: []string{"spec", "30"}, between: func(f *fake) { f.facts.Issues[30].Labels = []string{model.LabelQuickfix} },
			errCode: "write-plan-changed", errWrites: []string{"add adp:change to #30 | #30 is already an ADP ticket (a quickfix ticket)"}}),
	writeRow("SP17", with40, []string{"spec", "40", "--apply", "--adopt"},
		writeWant{errCode: "write-plan-changed", errWrites: []string{"add adp:change to #40 | #40 is a change ticket with nothing to write"}}),
	{id: "SP18/5", args: []string{"spec", "5"}, errMsg: "#5 is a pull request, not an issue"},
	{id: "SP18/99", args: []string{"spec", "99"}, errMsg: "#99 isn't an issue in this repository"},
	{id: "SP18/99-apply", args: []string{"spec", "99", "--apply", "--adopt"}, errMsg: "#99 isn't an issue in this repository"},
	{id: "SP/not-a-number", args: []string{"spec", "x"}, errMsg: `"x" isn't an issue number`},
	{id: "SP/two-numbers", args: []string{"spec", "30", "40"}, errMsg: "adp spec takes at most one issue number"},
	{id: "SP/adopt-without-apply", args: []string{"spec", "30", "--adopt"}, errMsg: "--adopt goes only with --apply"},
	{id: "SP/project-path-with-apply", args: []string{"spec", "30", "--apply", "--adopt", "--project-path", "libs/x"}, errMsg: "--project-path goes only without --apply"},
	{id: "SP/apply-naming-nothing", args: []string{"spec", "30", "--apply"}, errMsg: "--apply needs the write to make: --adopt"},
	{id: "SP/adopt-without-number", args: []string{"spec", "--apply", "--adopt"}, errMsg: "--adopt needs an issue number"},
}
