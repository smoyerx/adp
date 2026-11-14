package cli

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// ticketsEvidence is adp tickets' evidence as "<existing>|<dropped>", each
// "null" when it's null, existing as "S1 #11, S2 #12".
func ticketsEvidence(result map[string]any) string {
	var parts []string
	for _, k := range []string{"existing", "dropped"} {
		v, ok := result[k]
		switch {
		case !ok:
			parts = append(parts, "missing")
			continue
		case v == nil:
			parts = append(parts, "null")
			continue
		}
		var items []string
		for _, x := range v.([]any) {
			if m, ok := x.(map[string]any); ok {
				items = append(items, fmt.Sprintf("%s #%d", m["slice"], int(m["ticket"].(float64))))
			} else {
				items = append(items, x.(string))
			}
		}
		parts = append(parts, strings.Join(items, ", "))
	}
	return strings.Join(parts, "|")
}

// createSummary is a create as "<slice>|<title>|<body>"; any other write
// as writeSummary gives it.
func createSummary(v any) string {
	m := v.(map[string]any)
	if m["op"] != "create" {
		return writeSummary(v)
	}
	return fmt.Sprintf("%s|%s|%s", m["slice"], m["title"], m["body"])
}

const (
	specURL   = "https://github.com/acme/shop/blob/main/docs/changes/10-pay/spec.md"
	designURL = "https://github.com/acme/shop/blob/main/docs/changes/10-pay/design.md"
)

// sliceBody is adp.md §5's slice ticket body for slice id, with the design
// link's anchor, or none when anchor is "".
func sliceBody(id, anchor string) string {
	link := designURL
	if anchor != "" {
		link += "#" + anchor
	}
	return fmt.Sprintf("ADP-Slice: %s\n\n[Spec](%s) · [Design, %s](%s)", id, specURL, id, link)
}

const (
	s1Title = "Walking skeleton — one card payment end to end"
	s2Title = "Declined cards show an error"
)

// t3 is T3's state: #10's design is D1 and it has no sub-issues.
func t3(f *fake) { noSubIssues(f) }

// #54's spec §3.5, T1–T18, with the extras the plan adds. Each write plan
// is checked whole: no writes, and no reports, findings or warnings unless
// listed.
var ticketsRows = []row{
	writeRow("T1", withDesign("S7"), []string{"tickets", "10"},
		writeWant{target: "#10 change open needs_tickets", writes: []string{"create S3's ticket, a sub-issue of #10"},
			creates: []string{"S3|Refunds|" + sliceBody("S3", "s3-anchor")}, evidence: "S1 #11, S2 #12|",
			text: []string{"S3's ticket:", "title: Refunds", "ADP-Slice: S3", "[Design, S3](" + designURL + "#s3-anchor)", "slices with tickets: S1 #11, S2 #12", "dropped slices: none"}}),
	writeRow("T2", withDesign("T2"), []string{"tickets", "10"},
		writeWant{target: "#10 change open needs_tickets", writes: []string{"create S3's ticket, a sub-issue of #10", "mark S3's new ticket as blocked by #11 (S1)"},
			evidence: "S1 #11, S2 #12|"}),
	writeRow("T3", t3, []string{"tickets", "10"},
		writeWant{target: "#10 change open needs_tickets", writes: []string{"create S1's ticket, a sub-issue of #10", "create S2's ticket, a sub-issue of #10",
			"mark S2's new ticket as blocked by S1's new ticket"},
			creates: []string{"S1|" + s1Title + "|" + sliceBody("S1", "s1-anchor"), "S2|" + s2Title + "|" + sliceBody("S2", "s2-anchor"),
				"mark S2's new ticket as blocked by S1's new ticket"}, evidence: "|"}),
	writeRow("T4", and(t3, withDesign("T4")), []string{"tickets", "10"},
		writeWant{target: "#10 change open needs_tickets", writes: []string{"create S2's ticket, a sub-issue of #10", "create S1's ticket, a sub-issue of #10",
			"mark S1's new ticket as blocked by S2's new ticket"}, evidence: "|"}),
	writeRow("T5", and(t3, withDesign("T5")), []string{"tickets", "10"},
		writeWant{target: "#10 change open needs_tickets", writes: []string{"create S2's ticket, a sub-issue of #10"}, evidence: "|S1"}),
	writeRow("T6", nil, []string{"tickets", "10"},
		writeWant{target: "#10 change open in_progress", reports: []string{"#10 every-slice-has-ticket"}, evidence: "S1 #11, S2 #12|"}),
	writeRow("T6/S8", withDesign("S8"), []string{"tickets", "10"},
		writeWant{target: "#10 change open in_progress", reports: []string{"#10 every-slice-has-ticket"}, evidence: "S1 #11, S2 #12|S3"}),
	writeRow("T7", designing10, []string{"tickets", "10"},
		writeWant{target: "#10 change open designing", reports: []string{"#10 tickets-not-designed"}, evidence: "null|null"}),
	writeRow("T7/specifying", specifying10, []string{"tickets", "10"},
		writeWant{target: "#10 change open specifying", reports: []string{"#10 tickets-not-designed"}, evidence: "null|null"}),
	writeRow("T8", func(f *fake) { closeAll(f, "COMPLETED") }, []string{"tickets", "10"},
		writeWant{target: "#10 change closed closed", reports: []string{"#10 tickets-closed-change"}, evidence: "null|null"}),
	writeRow("T8/closed-slice", func(f *fake) { f.closeIssue(11, "COMPLETED") }, []string{"tickets", "11"},
		writeWant{target: "#11 slice closed closed", reports: []string{"#11 closed-ticket"}, evidence: "null|null"}),
	writeRow("T9/K10", func(f *fake) { f.facts.Issues[12].Body = "ADP-Slice: S1" }, []string{"tickets", "10"},
		writeWant{target: "#10 change open none", findings: []string{"duplicate-slice-id"}, evidence: "null|null"}),
	writeRow("T9/S19", withDesign("D26"), []string{"tickets", "10"},
		writeWant{target: "#10 change open none", findings: []string{"open-dropped-slice"}, evidence: "null|null"}),
	writeRow("T9/S20", func(f *fake) { f.facts.Issues[12].Body = "ADP-Slice: S9" }, []string{"tickets", "10"},
		writeWant{target: "#10 change open none", findings: []string{"unknown-slice"}, evidence: "null|null"}),
	writeRow("T10/11", nil, []string{"tickets", "11"},
		writeWant{target: "#11 slice open ready_to_start", reports: []string{"#11 slice-ticket"}, evidence: "null|null"}),
	writeRow("T10/20", nil, []string{"tickets", "20"},
		writeWant{target: "#20 quickfix open ready_to_start", reports: []string{"#20 tickets-takes-change"}, evidence: "null|null"}),
	writeRow("T10/30", nil, []string{"tickets", "30"},
		writeWant{target: "#30 outside open none", reports: []string{"#30 tickets-takes-change"}, evidence: "null|null"}),
	// GitHub's render gives this heading s3-adp-list-and---changes
	// (internal/github/testdata), and the link uses the render's anchor.
	writeRow("T11", and(withDesign("T11"), func(f *fake) {
		f.anchors = []string{"design-checkout-flow", "design", "slices", "s1-walking-skeleton--one-card-payment-end-to-end",
			"s2-declined-cards-show-an-error", "s3-adp-list-and---changes"}
	}), []string{"tickets", "10"},
		writeWant{target: "#10 change open needs_tickets", writes: []string{"create S3's ticket, a sub-issue of #10"},
			creates: []string{"S3|adp list and --changes|" + sliceBody("S3", "s3-adp-list-and---changes")}, evidence: "S1 #11, S2 #12|"}),
	writeRow("T12", withDesign("S7"), []string{"tickets", "10", "--apply", "--create", "S3"},
		writeWant{plan: []string{"tickets", "10"}, made: []string{"create #31, S3's ticket, a sub-issue of #10"},
			wrote: []string{"create Refunds|" + sliceBody("S3", "s3-anchor") + "||parent #10"},
			rerun: []string{"tickets", "10"}, rerunWrites: []string{}}),
	writeRow("T13", t3, []string{"tickets", "10", "--apply", "--create", "S1,S2"},
		writeWant{plan: []string{"tickets", "10"},
			made: []string{"create #31, S1's ticket, a sub-issue of #10", "create #32, S2's ticket, a sub-issue of #10", "mark #32 (S2) as blocked by #31 (S1)"},
			wrote: []string{"create " + s1Title + "|" + sliceBody("S1", "s1-anchor") + "||parent #10",
				"create " + s2Title + "|" + sliceBody("S2", "s2-anchor") + "||parent #10", "block #32 by #31"},
			rerun: []string{"tickets", "10"}, rerunWrites: []string{}}),
	writeRow("T14", and(t3, func(f *fake) { f.failAt = 2 }), []string{"tickets", "10", "--apply", "--create", "S1,S2"},
		writeWant{plan: []string{"tickets", "10"}, errCode: "write-failed",
			errWrites: []string{"create #31, S1's ticket, a sub-issue of #10 | made", "create S2's ticket, a sub-issue of #10 | not made",
				"mark S2's new ticket as blocked by #31 (S1) | not made"},
			wrote: []string{"create " + s1Title + "|" + sliceBody("S1", "s1-anchor") + "||parent #10",
				"create " + s2Title + "|" + sliceBody("S2", "s2-anchor") + "||parent #10"},
			rerun: []string{"tickets", "10"}, rerunWrites: []string{"create S2's ticket, a sub-issue of #10", "mark S2's new ticket as blocked by #31 (S1)"}}),
	writeRow("T15", and(t3, func(f *fake) { f.failAt = 3 }), []string{"tickets", "10", "--apply", "--create", "S1,S2"},
		writeWant{plan: []string{"tickets", "10"}, errCode: "write-failed",
			errWrites: []string{"create #31, S1's ticket, a sub-issue of #10 | made", "create #32, S2's ticket, a sub-issue of #10 | made",
				"mark #32 (S2) as blocked by #31 (S1) | not made | by hand"},
			wrote: []string{"create " + s1Title + "|" + sliceBody("S1", "s1-anchor") + "||parent #10",
				"create " + s2Title + "|" + sliceBody("S2", "s2-anchor") + "||parent #10", "block #32 by #31"},
			rerun: []string{"tickets", "10"}, rerunWrites: []string{}}),
	writeRow("T16", withDesign("S7"), []string{"tickets", "10", "--apply", "--create", "S3"},
		writeWant{plan: []string{"tickets", "10"}, between: withDesign("T16"), errCode: "write-plan-changed",
			errWrites: []string{"create S4's ticket, a sub-issue of #10 | the write plan makes this write, but it was not named"}}),
	writeRow("T17", withDesign("S7"), []string{"tickets", "10", "--apply", "--create", "S3,S9"},
		writeWant{plan: []string{"tickets", "10"}, errCode: "write-plan-changed",
			errWrites: []string{"create S9's ticket, a sub-issue of #10 | S9 isn't a slice the write plan creates a ticket for"}}),
	writeRow("T17/nothing-to-create", nil, []string{"tickets", "10", "--apply", "--create", "S3"},
		writeWant{errCode: "write-plan-changed",
			errWrites: []string{"create S3's ticket, a sub-issue of #10 | S3 isn't a slice the write plan creates a ticket for: every slice of #10 that isn't dropped has a ticket"}}),
	writeRow("T18", and(withDesign("S7"), func(f *fake) { f.errs["Render"] = errors.New("HTTP 404") }), []string{"tickets", "10"},
		writeWant{target: "#10 change open needs_tickets", writes: []string{"create S3's ticket, a sub-issue of #10"},
			creates: []string{"S3|Refunds|" + sliceBody("S3", "")}, evidence: "S1 #11, S2 #12|", warnings: []string{"plain-design-links"}}),
	writeRow("T18/short", and(withDesign("S7"), func(f *fake) { f.anchors = []string{"design-checkout-flow", "s3-refunds"} }), []string{"tickets", "10"},
		writeWant{target: "#10 change open needs_tickets", writes: []string{"create S3's ticket, a sub-issue of #10"},
			creates: []string{"S3|Refunds|" + sliceBody("S3", "")}, evidence: "S1 #11, S2 #12|", warnings: []string{"plain-design-links"}}),
	{id: "T/5", args: []string{"tickets", "5"}, errMsg: "#5 is a pull request, not an issue"},
	{id: "T/99", args: []string{"tickets", "99"}, errMsg: "#99 isn't an issue in this repository"},
	{id: "T/usage-none", args: []string{"tickets"}, errMsg: "adp tickets takes one issue number"},
	{id: "T/create-without-apply", args: []string{"tickets", "10", "--create", "S3"}, errMsg: "--create goes only with --apply"},
	{id: "T/apply-naming-nothing", args: []string{"tickets", "10", "--apply"}, errMsg: "--apply needs the slices to create tickets for"},
	{id: "T/bad-slice-id", args: []string{"tickets", "10", "--apply", "--create", "S3,x"}, errMsg: `--create: "x" isn't a slice id`},
}

// The render is read only when the write plan creates a ticket, at the
// write plan's design.md (#54's design, New facts); T18's warning gives
// why there are no anchors.
func TestTicketsRendersOnlyToCreate(t *testing.T) {
	for _, c := range []struct {
		given    func(*fake)
		rendered []string
	}{
		{nil, nil},
		{withDesign("S7"), []string{designPath}},
		{designing10, nil},
	} {
		f := base()
		if c.given != nil {
			c.given(f)
		}
		if res := Run(context.Background(), []string{"tickets", "10", "--json"}, nil, nil, f, f); res.Code != 0 {
			t.Fatalf("exit %d: %s", res.Code, res.Stdout)
		}
		if !slices.Equal(f.rendered, c.rendered) {
			t.Errorf("rendered %q, want %q", f.rendered, c.rendered)
		}
	}
	f := base()
	withDesign("S7")(f)
	f.errs["Render"] = errors.New("HTTP 404")
	res := Run(context.Background(), []string{"tickets", "10"}, nil, nil, f, f)
	if !strings.Contains(res.Stdout, "plain-design-links: the design links have no anchor: couldn't read GitHub's render of design.md: HTTP 404") {
		t.Errorf("stdout lacks the warning with its reason:\n%s", res.Stdout)
	}
	f = base()
	and(t3, func(f *fake) { f.failAt = 3 })(f)
	res = Run(context.Background(), []string{"tickets", "10", "--apply", "--create", "S1,S2"}, nil, nil, f, f)
	if !strings.Contains(res.Stderr, "add these blocked-by dependencies by hand: #32 is blocked by #31") {
		t.Errorf("stderr doesn't name the edge for a person:\n%s", res.Stderr)
	}
}
