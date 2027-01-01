package plan

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/smoyerx/adp/internal/model"
)

const spec = "# Spec\n\n## 4. Acceptance criteria\n\n1. It pays.\n"

// closeoutFacts is facts() with the change's spec.md read.
func closeoutFacts() *model.Facts {
	f := facts()
	f.Files["devdocs/changes/10-pay/spec.md"] = []byte(spec)
	return f
}

func merged(f *model.Facts, pr, n int) {
	if f.Referencing == nil {
		f.Referencing = map[int][]model.PR{}
	}
	f.Referencing[n] = append(f.Referencing[n], model.PR{Number: pr, State: "MERGED", Base: "main", Body: fmt.Sprintf("ADP-Ticket: #%d", n)})
}

func open(f *model.Facts, pr, n int) {
	f.OpenPRs = append(f.OpenPRs, model.PR{Number: pr, State: "OPEN", Base: "main", Body: fmt.Sprintf("ADP-Ticket: #%d", n)})
}

func closed(f *model.Facts, n int, reason string) {
	f.Issues[n].State, f.Issues[n].StateReason = "CLOSED", reason
}

func TestCloseout(t *testing.T) {
	cases := []struct {
		name  string
		given func(*model.Facts)
		n     int
		want  string
	}{
		{"nothing ready", nil, 10, "#11 ready-to-start; #12 blocked"},
		{"one ready, one blocked by it", func(f *model.Facts) { merged(f, 40, 11); open(f, 41, 12) }, 10,
			"close #11 as completed; #12 blocked"},
		{"one in progress", func(f *model.Facts) { closed(f, 11, "COMPLETED"); open(f, 41, 12) }, 10, "#12 in-progress"},
		{"the last slice closes the change", func(f *model.Facts) { closed(f, 11, "COMPLETED"); merged(f, 40, 12) }, 10,
			"close #12 as completed; close change ticket #10 as completed; post the closing comment on #10"},
		{"only the change", func(f *model.Facts) { closed(f, 11, "COMPLETED"); closed(f, 12, "COMPLETED") }, 10,
			"close change ticket #10 as completed; post the closing comment on #10"},
		{"an open PR names the change", func(f *model.Facts) {
			closed(f, 11, "COMPLETED")
			closed(f, 12, "COMPLETED")
			open(f, 42, 10)
		}, 10, "#10 in-progress"},
		{"nothing delivered", func(f *model.Facts) { closed(f, 11, "NOT_PLANNED"); closed(f, 12, "NOT_PLANNED") }, 10,
			"#10 nothing-delivered"},
		{"needs tickets", func(f *model.Facts) {
			f.Issues[10].SubIssues = []int{11}
			f.Issues[12].Parent = 0
			f.Issues[12].Body = ""
			merged(f, 40, 11)
		}, 10, "close #11 as completed; #10 needs-tickets"},
		{"designing", func(f *model.Facts) {
			f.Paths = []string{"devdocs/changes/10-pay/spec.md"}
			f.Issues[10].SubIssues = nil
			f.Issues[11].Parent, f.Issues[12].Parent = 0, 0
			f.Issues[11].Body, f.Issues[12].Body = "", ""
		}, 10, "#10 not-designed"},
		{"a finding", func(f *model.Facts) { f.Issues[12].Body = "ADP-Slice: S1"; merged(f, 40, 11) }, 10, "duplicate-slice-id"},
		{"a slice ticket", nil, 11, "#11 slice-ticket"},
		{"closed", func(f *model.Facts) { closed(f, 20, "COMPLETED") }, 20, "#20 nothing-to-close"},
		{"outside", nil, 30, "#30 outside-adp"},
		{"quickfix ready", func(f *model.Facts) { merged(f, 40, 20) }, 20, "close #20 as completed"},
		{"quickfix in progress", func(f *model.Facts) { open(f, 40, 20) }, 20, "#20 in-progress"},
		{"quickfix not started", nil, 20, "#20 ready-to-start"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := closeoutFacts()
			if c.given != nil {
				c.given(f)
			}
			if got := summary(Closeout(f, c.n, nil)); got != c.want {
				t.Errorf("got  %q\nwant %q", got, c.want)
			}
		})
	}
}

func TestCloseoutEvidence(t *testing.T) {
	f := closeoutFacts()
	closed(f, 11, "COMPLETED")
	merged(f, 40, 12)
	merged(f, 39, 12)
	p := Closeout(f, 10, []string{"ADR-10-a"})
	if !slices.Equal(p.Writes[0].MergedPRs, []int{39, 40}) {
		t.Errorf("merged PRs %v", p.Writes[0].MergedPRs)
	}
	want := Criteria{Path: "devdocs/changes/10-pay/spec.md", Found: true, Text: "1. It pays."}
	if p.Criteria == nil || *p.Criteria != want {
		t.Errorf("criteria %+v, want %+v", p.Criteria, want)
	}
	comment := "Closed as *completed* by `adp closeout`.\n\n" +
		"| Slice | Ticket | Finished |\n|---|---|---|\n" +
		"| S1: One | #11 | completed |\n| S2: Two | #12 | completed |\n\n" +
		"ADRs: ADR-10-a\n"
	if p.Writes[2].Body != comment {
		t.Errorf("comment:\n%s\nwant:\n%s", p.Writes[2].Body, comment)
	}

	f.Files["devdocs/changes/10-pay/spec.md"] = []byte("# Spec\n")
	if c := Closeout(f, 10, nil).Criteria; c == nil || c.Found || c.Text != "" {
		t.Errorf("no section: criteria %+v", c)
	}
	if c := Closeout(closeoutFacts(), 10, nil).Criteria; c != nil {
		t.Errorf("criteria %+v when the change isn't closed", c)
	}
}

func TestClosingCommentRows(t *testing.T) {
	f := closeoutFacts()
	f.Files["devdocs/changes/10-pay/design.md"] = []byte(design + "\n### S3: Three\n- **Blocked by:** none\n- **Dropped:** cut\n")
	closed(f, 11, "COMPLETED")
	closed(f, 12, "NOT_PLANNED")
	p := Closeout(f, 10, nil)
	body := p.Writes[len(p.Writes)-1].Body
	for _, row := range []string{"| S1: One | #11 | completed |", "| S2: Two | #12 | not planned |", "| S3: Three | — | dropped |"} {
		if !strings.Contains(body, row) {
			t.Errorf("comment has no row %q:\n%s", row, body)
		}
	}
	if strings.Contains(body, "ADRs:") {
		t.Errorf("comment has an ADRs line with no ADRs:\n%s", body)
	}
}

func TestCheckCloseout(t *testing.T) {
	closeAll := []Write{{Op: OpClose, Issue: 12, Reason: model.CloseCompleted},
		{Op: OpClose, Issue: 10, Reason: model.CloseCompleted, Change: true}, {Op: OpComment, Issue: 10}}
	cases := []struct {
		name  string
		given func(*model.Facts)
		named []Write
		want  string // the refusals, or the writes to make
	}{
		{"all", func(f *model.Facts) { closed(f, 11, "COMPLETED"); merged(f, 40, 12) }, closeAll,
			"make: close #12 as completed; close change ticket #10 as completed; post the closing comment on #10"},
		{"deselect the slice", func(f *model.Facts) { merged(f, 40, 11); merged(f, 41, 12) },
			[]Write{{Op: OpClose, Issue: 11, Reason: model.CloseCompleted}}, "make: close #11 as completed"},
		{"the change without its last slice", func(f *model.Facts) { closed(f, 11, "COMPLETED"); merged(f, 40, 12) }, closeAll[1:],
			"refuse: close change ticket #10 as completed: #10 wouldn't be Ready to close: S2 (#12) isn't finished; " +
				"post the closing comment on #10: #10 wouldn't be Ready to close: S2 (#12) isn't finished"},
		{"a ticket not in the write plan", func(f *model.Facts) { merged(f, 40, 11) },
			[]Write{{Op: OpClose, Issue: 11, Reason: model.CloseCompleted}, {Op: OpClose, Issue: 30, Reason: model.CloseCompleted}},
			"refuse: close #30 as completed: #30 isn't in the write plan"},
		{"a ticket now in progress", func(f *model.Facts) { merged(f, 40, 11); open(f, 41, 11) },
			[]Write{{Op: OpClose, Issue: 11, Reason: model.CloseCompleted}},
			"refuse: close #11 as completed: #11 is In progress: open PR #41"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := closeoutFacts()
			c.given(f)
			p := Closeout(f, 10, nil)
			make, refusals := CheckCloseout(f, p, c.named)
			var parts []string
			for _, r := range refusals {
				parts = append(parts, r.Write.String()+": "+r.Reason)
			}
			got := "refuse: " + strings.Join(parts, "; ")
			if len(refusals) == 0 {
				parts = nil
				for _, w := range make {
					parts = append(parts, w.String())
				}
				got = "make: " + strings.Join(parts, "; ")
			}
			if got != c.want {
				t.Errorf("got  %q\nwant %q", got, c.want)
			}
		})
	}
}

func TestApplyClosesSlicesThenChangeThenComments(t *testing.T) {
	w := &recorder{}
	writes := []Write{{Op: OpComment, Issue: 10, Body: "c"}, {Op: OpClose, Issue: 10, Reason: model.CloseCompleted, Change: true},
		{Op: OpClose, Issue: 12, Reason: model.CloseCompleted}, {Op: OpClose, Issue: 11, Reason: model.CloseCompleted}}
	if _, err := Apply(context.Background(), w, model.Repo{}, Order(writes)); err != nil {
		t.Fatal(err)
	}
	want := []string{"close #11 COMPLETED", "close #12 COMPLETED", "close #10 COMPLETED", "comment #10 c"}
	if !slices.Equal(w.calls, want) {
		t.Errorf("calls %q, want %q", w.calls, want)
	}
}
