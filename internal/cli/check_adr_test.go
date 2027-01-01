package cli

import (
	"context"
	"fmt"
	"slices"

	"github.com/smoyerx/adp/internal/model"
	"github.com/smoyerx/adp/internal/rules"
)

// The fake's head tree for adp check's ADR rows (#123's spec §3.1): the
// default branch's paths, with the spec's base ADRs, changed by the PR's
// files.

// checkBaseADRs are #123's spec §3's ADRs on main.
var checkBaseADRs = []string{"devdocs/adr/0001-old.md", "devdocs/adr/10-use-go.md", "libs/x/devdocs/adr/10-cache.md"}

func (f *fake) HeadTree(_ context.Context, _ model.Repo, pr model.PR) ([]string, error) {
	if err := f.errs["HeadTree"]; err != nil {
		return nil, err
	}
	// adp check reads the head's tree only for a PR with an ADR file to
	// check (#123's design).
	if len(rules.CheckedADRs(pr)) == 0 {
		return nil, fmt.Errorf("fake: HeadTree read for PR #%d, which has no ADR file to check", pr.Number)
	}
	if want := f.checkPRs[pr.Number]; want == nil || want.HeadOID != pr.HeadOID || pr.HeadRepo != "acme/shop" {
		return nil, fmt.Errorf("fake: no PR #%d at %s in %q", pr.Number, pr.HeadOID, pr.HeadRepo)
	}
	paths := append(slices.Clone(f.facts.Paths), checkBaseADRs...)
	gone := slices.Clone(f.headGone)
	for _, file := range pr.Files {
		if file.ChangeType == "DELETED" {
			gone = append(gone, file.Path)
		} else if !slices.Contains(paths, file.Path) {
			paths = append(paths, file.Path)
		}
	}
	paths = slices.DeleteFunc(paths, func(p string) bool { return slices.Contains(gone, p) })
	slices.Sort(paths)
	return paths, nil
}

// ADR texts at #40's head.
const (
	validADR = "---\nstatus: accepted\nsuperseded_by: null\n---\n# Pay flow\n"
	payFlow  = "devdocs/adr/10-pay-flow.md"
	useGo    = "devdocs/adr/10-use-go.md"
	oldADR   = "devdocs/adr/0001-old.md"
)

// headADR gives path the text at #40's head.
func headADR(path, text string) func(*fake) {
	return func(f *fake) { f.headFile(path, []byte(text)) }
}

func supersededBy(name string) string {
	return "---\nstatus: superseded\nsuperseded_by: " + name + "\n---\n# Use Go\n"
}

// adrCheckRows are #123's spec §3.1's rows, X15–X29.
func adrCheckRows() []row {
	t10, t20 := "ADP-Ticket: #10", "ADP-Ticket: #20"
	add := func(paths ...string) []string {
		var out []string
		for _, p := range paths {
			out = append(out, "ADDED "+p)
		}
		return out
	}
	adrFail := func(path string, probs ...prob) checkWant {
		return checkWant{failures: []string{"adr-invalid " + path}, probs: probs}
	}
	return []row{
		checkRow("X15", t10, add(payFlow), headADR(payFlow, validADR), pass()),
		checkRow("X15/project", t10, add("libs/y/devdocs/adr/10-pay-flow.md"), headADR("libs/y/devdocs/adr/10-pay-flow.md", validADR), pass()),
		checkRow("X15/template-comments", t10, add(payFlow),
			headADR(payFlow, "---\nstatus: accepted            # accepted | superseded\nsuperseded_by: null         # e.g. ADR-1-x\n---\n"), pass()),

		checkRow("X16", t10, add("devdocs/adr/11-pay-flow.md"), headADR("devdocs/adr/11-pay-flow.md", validADR),
			adrFail("devdocs/adr/11-pay-flow.md", prob{1, "its name isn't `<N>-<slug>.md`, with <N> the ticket the PR names, #10"})),
		checkRow("X16/no-number", t10, add("devdocs/adr/pay-flow.md"), headADR("devdocs/adr/pay-flow.md", validADR),
			adrFail("devdocs/adr/pay-flow.md", prob{1, "the ticket the PR names, #10"})),
		checkRow("X16/leading-zero", t10, add("devdocs/adr/010-pay-flow.md"), headADR("devdocs/adr/010-pay-flow.md", validADR),
			adrFail("devdocs/adr/010-pay-flow.md", prob{1, "#10"})),

		checkRow("X17", t10, add("libs/y/devdocs/adr/10-cache.md"), headADR("libs/y/devdocs/adr/10-cache.md", validADR),
			adrFail("libs/y/devdocs/adr/10-cache.md", prob{1, "its slug `cache` is also that of libs/x/devdocs/adr/10-cache.md, named for #10"})),

		checkRow("X18", t10, add(payFlow, "libs/y/devdocs/adr/10-pay-flow.md"),
			and(headADR(payFlow, validADR), headADR("libs/y/devdocs/adr/10-pay-flow.md", validADR)),
			fail([]string{"adr-invalid " + payFlow, "adr-invalid libs/y/devdocs/adr/10-pay-flow.md"},
				"is also that of libs/y/devdocs/adr/10-pay-flow.md", "is also that of devdocs/adr/10-pay-flow.md")),

		checkRow("X19/no-frontmatter", t10, add(payFlow), headADR(payFlow, "# Pay flow\n"),
			adrFail(payFlow, prob{1, "it has no frontmatter: an added ADR starts with `status: accepted` and `superseded_by: null`"})),
		checkRow("X19/unparseable", t10, add(payFlow), headADR(payFlow, "---\nstatus: [accepted\n---\n"),
			adrFail(payFlow, prob{1, "its frontmatter doesn't parse: "})),
		checkRow("X19/unterminated", t10, add(payFlow), headADR(payFlow, "---\nstatus: accepted\n# Pay flow\n"),
			adrFail(payFlow, prob{1, "its frontmatter doesn't parse: it has no closing `---` line"})),
		checkRow("X19/superseded", t10, add(payFlow), headADR(payFlow, supersededBy("ADR-10-use-go")),
			adrFail(payFlow, prob{2, "its `status` is `superseded`, not `accepted`"})),
		checkRow("X19/proposed", t10, add(payFlow), headADR(payFlow, "---\nstatus: proposed\nsuperseded_by: null\n---\n"),
			adrFail(payFlow, prob{2, "its `status` is `proposed`, not `accepted`"})),
		checkRow("X19/no-status", t10, add(payFlow), headADR(payFlow, "---\nsuperseded_by: null\n---\n"),
			adrFail(payFlow, prob{1, "it has no `status`"})),
		checkRow("X19/copied", t10, []string{"COPIED " + payFlow}, headADR(payFlow, "# Pay flow\n"),
			adrFail(payFlow, prob{1, "it has no frontmatter"})),

		checkRow("X20", "ADP-Ticket: none", add(payFlow), headADR(payFlow, validADR),
			adrFail(payFlow, prob{1, "the PR adds an ADR, but its `ADP-Ticket:` is `none`: an ADR is named for its ticket"})),
		checkRow("X20/and-frontmatter", "ADP-Ticket: none", add("devdocs/adr/pay-flow.md"), headADR("devdocs/adr/pay-flow.md", "# Pay flow\n"),
			adrFail("devdocs/adr/pay-flow.md", prob{1, "`none`"}, prob{1, "it has no frontmatter"})),

		checkRow("X21", "Bumps a dependency.", add("devdocs/adr/11-anything.md"), headADR("devdocs/adr/11-anything.md", "# Anything\n"), pass()),
		checkRow("X21/invalid-field", "ADP-Ticket: #<num>", add("devdocs/adr/11-anything.md"), headADR("devdocs/adr/11-anything.md", "# Anything\n"),
			fail([]string{"pr-field-invalid"})),

		checkRow("X22", t10, []string{"ADDED " + payFlow, "MODIFIED " + useGo},
			and(headADR(payFlow, validADR), headADR(useGo, supersededBy("ADR-10-pay-flow"))), pass()),
		checkRow("X23", t10, []string{"ADDED " + payFlow, "MODIFIED " + useGo},
			and(headADR(payFlow, validADR), headADR(useGo, supersededBy("ADR-10-pay-flw"))),
			adrFail(useGo, prob{3, "its `superseded_by`, `ADR-10-pay-flw`, names no ADR at the PR's head"})),
		checkRow("X23/not-a-name", t10, []string{"MODIFIED " + useGo},
			headADR(useGo, "---\nstatus: superseded\nsuperseded_by: [ADR-10-cache]\n---\n"),
			adrFail(useGo, prob{3, "its `superseded_by` isn't an ADR's name"})),
		checkRow("X23/added", t10, add(payFlow), headADR(payFlow, "---\nstatus: accepted\nsuperseded_by: ADR-9-x\n---\n"),
			adrFail(payFlow, prob{3, "`ADR-9-x`, names no ADR"})),
		checkRow("X23/empty", t10, add(payFlow), headADR(payFlow, "---\nstatus: accepted\nsuperseded_by: \"\"\n---\n"), pass()),
		checkRow("X23/absent", t10, add(payFlow), headADR(payFlow, "---\nstatus: accepted\n---\n"), pass()),

		checkRow("X24", t20, []string{"MODIFIED " + oldADR}, headADR(oldADR, "# Old\n\nMore text.\n"), pass()),
		checkRow("X25", t20, []string{"MODIFIED " + oldADR}, headADR(oldADR, supersededBy("ADR-10-use-go")), pass()),
		checkRow("X25/names-pre-adp", t20, []string{"MODIFIED " + useGo}, headADR(useGo, supersededBy("0001-old")), pass()),
		checkRow("X26", t20, []string{"MODIFIED " + useGo}, headADR(useGo, "---\nstatus: accepted\n  superseded_by: [\n---\n"),
			adrFail(useGo, prob{1, "its frontmatter doesn't parse: "})),
		checkRow("X26/proposed", t20, []string{"MODIFIED " + useGo}, headADR(useGo, "---\nstatus: proposed\n---\n"),
			adrFail(useGo, prob{2, "its `status` is `proposed`, not `accepted` or `superseded`"})),

		checkRow("X27", t10, []string{"RENAMED libs/x/devdocs/adr/10-use-go.md"},
			and(headADR("libs/x/devdocs/adr/10-use-go.md", "---\nstatus: accepted\nsuperseded_by: null\n---\n# Use Go\n"),
				func(f *fake) { f.headGone = append(f.headGone, useGo) }), pass()),

		checkRow("X28", t10, []string{"DELETED " + useGo, "ADDED devdocs/adr/README.md", "ADDED devdocs/notes/10-x.md"}, nil, pass()),

		checkRow("X29", t10, []string{"MODIFIED " + design10, "ADDED devdocs/adr/11-pay-flow.md"},
			and(headDesign(design10, "D8"), headADR("devdocs/adr/11-pay-flow.md", validADR)),
			fail([]string{"design-invalid " + design10, "adr-invalid devdocs/adr/11-pay-flow.md"})),

		{id: "E3/check-tree", args: []string{"check", "40"}, given: func(f *fake) {
			f.checkPR(t10, "ADDED "+payFlow)
			f.headFile(payFlow, []byte(validADR))
			f.errs["HeadTree"] = fmt.Errorf("can't list pull request #40's files at its head: GitHub truncated the tree")
		}, errMsg: "GitHub truncated the tree"},
	}
}

func init() { rows = append(rows, adrCheckRows()...) }
