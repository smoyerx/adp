package cli

import (
	"fmt"
	"slices"
	"strings"

	"github.com/smoyerx/adp/internal/model"
	"github.com/smoyerx/adp/internal/plan"
)

// specEvidence is adp spec's evidence as "title|body|slug|docs|folder",
// each "null" when it's null.
func specEvidence(result map[string]any) string {
	var parts []string
	for _, k := range []string{"title", "body", "slug", "docs", "folder"} {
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

// noRootDocs drops the root docs/ from the default branch's tree.
func noRootDocs(f *fake) {
	f.facts.Paths = slices.DeleteFunc(f.facts.Paths, func(p string) bool { return strings.HasPrefix(p, "docs/") })
}

// withBody30 gives #30 a body, for its evidence.
func withBody30(f *fake) { f.facts.Issues[30].Body = "Customers can't get refunds." }

const (
	refund30 = "Refund flow|Customers can't get refunds.|refund-flow|"
	card40   = "Card refunds|Refunds by card.|card-refunds|docs/|docs/changes/40-card-refunds/"
)

// #54's spec §3.1, SP1–SP18, with the extras the plan adds. Each write plan
// is checked whole: no writes, and no reports, findings or warnings unless
// listed.
var specRows = []row{
	writeRow("SP1", nil, []string{"spec", "--title", "Card refunds"},
		writeWant{target: "null", writes: []string{"create an issue labeled adp:change"}, evidence: "null|null|card-refunds|null|null", text: []string{"card-refunds"}}),
	writeRow("SP1/scope", nil, []string{"spec", "--title", "Card refunds", "--scope", "libs/x"},
		writeWant{target: "null", writes: []string{"create an issue labeled adp:change"}, evidence: "null|null|card-refunds|libs/x/docs/|null", text: []string{"libs/x/docs/changes/<new>-card-refunds/"}}),
	writeRow("SP1/scope-no-docs", nil, []string{"spec", "--title", "Card refunds", "--scope", "libs/y"},
		writeWant{target: "null", writes: []string{"create an issue labeled adp:change"}, evidence: "null|null|card-refunds|libs/y/docs/|null", warnings: []string{"docs-missing"}}),
	writeRow("SP2", nil, []string{"spec"},
		writeWant{target: "null", writes: []string{"create an issue labeled adp:change"}, evidence: "null|null|null|null|null"}),
	writeRow("SP3", withBody30, []string{"spec", "30"},
		writeWant{target: "#30 outside open none", writes: []string{"add adp:change to #30"}, evidence: refund30 + "docs/|docs/changes/30-refund-flow/", text: []string{"docs/changes/30-refund-flow/", "Refund flow"}}),
	writeRow("SP3/no-root-docs", and(withBody30, noRootDocs), []string{"spec", "30"},
		writeWant{target: "#30 outside open none", writes: []string{"add adp:change to #30"}, evidence: refund30 + "docs/|docs/changes/30-refund-flow/"}),
	writeRow("SP3/open-pr", and(withBody30, func(f *fake) { f.openPR(40, "ADP-Ticket: #30") }), []string{"spec", "30"},
		writeWant{target: "#30 outside open none", writes: []string{"add adp:change to #30"}, findings: []string{"pr-names-outside-adp"}, evidence: refund30 + "docs/|docs/changes/30-refund-flow/"}),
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
	writeRow("SP10", withBody30, []string{"spec", "30", "--scope", "libs/x"},
		writeWant{target: "#30 outside open none", writes: []string{"add adp:change to #30"}, evidence: refund30 + "libs/x/docs/|libs/x/docs/changes/30-refund-flow/"}),
	writeRow("SP10/cleaned", withBody30, []string{"spec", "30", "--scope", "/libs/x/"},
		writeWant{target: "#30 outside open none", writes: []string{"add adp:change to #30"}, evidence: refund30 + "libs/x/docs/|libs/x/docs/changes/30-refund-flow/"}),
	writeRow("SP11", withBody30, []string{"spec", "30", "--scope", "libs/y"},
		writeWant{target: "#30 outside open none", writes: []string{"add adp:change to #30"}, warnings: []string{"docs-missing"},
			evidence: refund30 + "libs/y/docs/|libs/y/docs/changes/30-refund-flow/", text: []string{"libs/y/docs/"}}),
	writeRow("SP11/report", nil, []string{"spec", "11", "--scope", "libs/y"},
		writeWant{target: "#11 slice open ready_to_start", reports: []string{"#11 spec-adp-ticket"}, evidence: "null|null|null|null|null"}),
	{id: "SP12/no-such", args: []string{"spec", "30", "--scope", "no/such"}, errMsg: `--scope "no/such" isn't a directory on the default branch`},
	{id: "SP12/file", args: []string{"spec", "30", "--scope", "docs/changes/10-pay/spec.md"}, errMsg: `--scope "docs/changes/10-pay/spec.md" isn't a directory on the default branch`},
	{id: "SP12/no-issue", args: []string{"spec", "--scope", "no/such"}, errMsg: `--scope "no/such" isn't a directory on the default branch`},
	writeRow("SP13", withBody30, []string{"spec", "30", "--scope", "."},
		writeWant{target: "#30 outside open none", writes: []string{"add adp:change to #30"}, evidence: refund30 + "docs/|docs/changes/30-refund-flow/"}),
	writeRow("SP13/no-root-docs", and(withBody30, noRootDocs), []string{"spec", "30", "--scope", "."},
		writeWant{target: "#30 outside open none", writes: []string{"add adp:change to #30"}, warnings: []string{"docs-missing"}, evidence: refund30 + "docs/|docs/changes/30-refund-flow/"}),
	writeRow("SP13/no-issue", nil, []string{"spec", "--title", "Card refunds", "--scope", "."},
		writeWant{target: "null", writes: []string{"create an issue labeled adp:change"}, evidence: "null|null|card-refunds|docs/|null"}),
	writeRow("SP14", nil, []string{"spec", "--apply", "--create", "--title", "Card refunds", "--body-file", "F"},
		writeWant{bodyFile: "Refunds by card.  \n\n", made: []string{"create #31, labeled adp:change"}, folderName: "31-card-refunds",
			wrote: []string{"create Card refunds|Refunds by card.\n\n" + plan.SpecPointer + "|adp:change"}, text: []string{"31-card-refunds"}}),
	writeRow("SP14/empty-body", nil, []string{"spec", "--apply", "--create", "--title", "Card refunds", "--body-file", "-"},
		writeWant{stdin: " \n", made: []string{"create #31, labeled adp:change"}, folderName: "31-card-refunds",
			wrote: []string{"create Card refunds|" + plan.SpecPointer + "|adp:change"}}),
	writeRow("SP14/write-failed", func(f *fake) { f.failAt = 1 }, []string{"spec", "--apply", "--create", "--title", "Card refunds", "--body-file", "-"},
		writeWant{stdin: "B", errCode: "write-failed", errWrites: []string{"create an issue labeled adp:change | not made"},
			wrote: []string{"create Card refunds|B\n\n" + plan.SpecPointer + "|adp:change"}}),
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
	{id: "SP/title-with-number", args: []string{"spec", "30", "--title", "T"}, errMsg: "--title goes only with no issue number"},
	{id: "SP/body-without-apply", args: []string{"spec", "--body-file", "-"}, errMsg: "--create, --adopt and --body-file go only with --apply"},
	{id: "SP/adopt-without-apply", args: []string{"spec", "30", "--adopt"}, errMsg: "--create, --adopt and --body-file go only with --apply"},
	{id: "SP/scope-with-apply", args: []string{"spec", "30", "--apply", "--adopt", "--scope", "libs/x"}, errMsg: "--scope goes only without --apply"},
	{id: "SP/apply-naming-nothing", args: []string{"spec", "30", "--apply"}, errMsg: "--apply needs the write to make: --create or --adopt"},
	{id: "SP/create-and-adopt", args: []string{"spec", "30", "--apply", "--create", "--adopt"}, errMsg: "--create and --adopt can't be used together"},
	{id: "SP/create-with-number", args: []string{"spec", "30", "--apply", "--create", "--title", "T", "--body-file", "-"}, errMsg: "--create takes no issue number"},
	{id: "SP/adopt-without-number", args: []string{"spec", "--apply", "--adopt"}, errMsg: "--adopt needs an issue number"},
	{id: "SP/create-without-title", args: []string{"spec", "--apply", "--create", "--body-file", "-"}, errMsg: "--create needs --title and --body-file"},
	{id: "SP/create-without-body", args: []string{"spec", "--apply", "--create", "--title", "T"}, errMsg: "--create needs --title and --body-file"},
	{id: "SP/adopt-with-title", args: []string{"spec", "30", "--apply", "--adopt", "--title", "T"}, errMsg: "--title and --body-file go only with --create"},
}
