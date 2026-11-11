package plan

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"adp/internal/model"
	"adp/internal/rules"
)

const design = "# Design\n\n## Slices\n\n### S1: One\n- **Blocked by:** none\n\n### S2: Two\n- **Blocked by:** S1\n"

// facts is a small state: change #10 with slice tickets #11 and #12, quickfix
// #20, and #30 outside ADP.
func facts() *model.Facts {
	f := &model.Facts{
		Repo:   model.Repo{DefaultBranch: "main", HeadOID: "abc"},
		Issues: map[int]*model.Issue{},
		Paths:  []string{"docs/changes/10-pay/spec.md", "docs/changes/10-pay/design.md"},
		Files:  map[string][]byte{"docs/changes/10-pay/design.md": []byte(design)},
	}
	add := func(n int, body string, labels ...string) {
		f.Issues[n] = &model.Issue{Number: n, State: "OPEN", Body: body, Labels: labels}
	}
	add(10, "", model.LabelChange)
	add(11, "ADP-Slice: S1")
	add(12, "ADP-Slice: S2")
	add(20, "", model.LabelQuickfix)
	add(30, "")
	f.Issues[10].SubIssues = []int{11, 12}
	f.Issues[11].Parent, f.Issues[12].Parent = 10, 10
	return f
}

func summary(p WritePlan) string {
	var parts []string
	for _, w := range p.Writes {
		parts = append(parts, w.String())
	}
	for _, r := range p.Reports {
		parts = append(parts, fmt.Sprintf("#%d %s", r.Issue, r.Code))
	}
	for _, f := range p.Findings {
		parts = append(parts, f.Code)
	}
	return strings.Join(parts, "; ")
}

func TestQuickfix(t *testing.T) {
	cases := []struct {
		name  string
		given func(*model.Facts)
		n     int
		adr   bool
		want  string
	}{
		{"no issue", nil, 0, false, "create an issue labeled adp:quickfix"},
		{"outside", nil, 30, false, "add adp:quickfix to #30"},
		{"outside with --adr", nil, 30, true, "add adp:quickfix to #30"},
		{"quickfix", nil, 20, false, ""},
		{"quickfix with --adr", nil, 20, true, ""},
		{"change", nil, 10, false, "#10 already-adp-ticket"},
		{"slice", nil, 11, false, "#11 already-adp-ticket"},
		{"closed outside", func(f *model.Facts) { f.Issues[30].State = "CLOSED" }, 30, false, "#30 closed-stays-closed"},
		{"closed quickfix", func(f *model.Facts) { f.Issues[20].State = "CLOSED" }, 20, false, "#20 closed-stays-closed"},
		{"both labels", func(f *model.Facts) { f.Issues[30].Labels = []string{model.LabelChange, model.LabelQuickfix} }, 30, false, "both-labels"},
		{"quickfix named by a merged PR, --adr", func(f *model.Facts) {
			f.Referencing = map[int][]model.PR{20: {{Number: 41, State: "MERGED", Base: "main", Body: "ADP-Ticket: #20"}}}
		}, 20, true, "#20 quickfix-named-by-pr"},
		{"quickfix named by a merged PR, no --adr", func(f *model.Facts) {
			f.Referencing = map[int][]model.PR{20: {{Number: 41, State: "MERGED", Base: "main", Body: "ADP-Ticket: #20"}}}
		}, 20, false, ""},
		{"quickfix named by an open PR off the default branch, --adr", func(f *model.Facts) {
			f.OpenPRs = []model.PR{{Number: 42, State: "OPEN", Base: "release", Body: "ADP-Ticket: #20"}}
		}, 20, true, "pr-off-branch"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := facts()
			if c.given != nil {
				c.given(f)
			}
			p := Quickfix(f, c.n, c.adr)
			if got := summary(p); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
			if p.Commit != "abc" {
				t.Errorf("commit = %q", p.Commit)
			}
			if (p.Target == nil) != (c.n == 0) {
				t.Errorf("target = %+v", p.Target)
			}
		})
	}
}

func TestReportMessagesAndHints(t *testing.T) {
	p := Quickfix(facts(), 10, false)
	r := p.Reports[0]
	if r.Message != "#10 is already an ADP ticket (a change ticket)" {
		t.Errorf("message %q", r.Message)
	}
	if r.Hint() == "" || r.Status == nil || r.Status.Value != rules.StatusInProgress {
		t.Errorf("report %+v, hint %q", r, r.Hint())
	}
}

func TestCheckQuickfix(t *testing.T) {
	create := Write{Op: OpCreate, Label: model.LabelQuickfix}
	label := Write{Op: OpLabel, Issue: 30, Label: model.LabelQuickfix}

	// --create never refuses, whatever the write plan.
	if r := CheckQuickfix(Quickfix(facts(), 0, false), []Write{create}); len(r) != 0 {
		t.Errorf("create refused: %+v", r)
	}
	// --adopt holds while #30 is still open and outside ADP.
	if r := CheckQuickfix(Quickfix(facts(), 30, false), []Write{label}); len(r) != 0 {
		t.Errorf("adopt refused: %+v", r)
	}
	// It refuses once #30 is a change ticket, saying why.
	f := facts()
	f.Issues[30].Labels = []string{model.LabelChange}
	r := CheckQuickfix(Quickfix(f, 30, false), []Write{label})
	if len(r) != 1 || !r[0].Write.Same(label) || !strings.Contains(r[0].Reason, "already an ADP ticket") {
		t.Errorf("refusals %+v", r)
	}
	// And when it needs attention.
	f = facts()
	f.Issues[30].Labels = []string{model.LabelChange, model.LabelQuickfix}
	r = CheckQuickfix(Quickfix(f, 30, false), []Write{label})
	if len(r) != 1 || !strings.Contains(r[0].Reason, "both-labels") {
		t.Errorf("refusals %+v", r)
	}
	// A named write the command doesn't make is refused.
	other := Write{Op: OpLabel, Issue: 31, Label: model.LabelQuickfix}
	r = CheckQuickfix(Quickfix(facts(), 30, false), []Write{label, other})
	if len(r) != 1 || !r[0].Write.Same(other) {
		t.Errorf("refusals %+v", r)
	}
	// So is leaving out a write the write plan makes.
	r = CheckQuickfix(Quickfix(facts(), 30, false), nil)
	if len(r) != 1 || !r[0].Write.Same(label) || !strings.Contains(r[0].Reason, "not named") {
		t.Errorf("refusals %+v", r)
	}
}

// recorder is a Writer that records calls and fails the nth (from 1).
type recorder struct {
	calls  []string
	failAt int
}

func (r *recorder) call(s string) error {
	r.calls = append(r.calls, s)
	if len(r.calls) == r.failAt {
		return errors.New("boom")
	}
	return nil
}

func (r *recorder) CreateIssue(_ context.Context, _ model.Repo, title, body, label string) (int, error) {
	if err := r.call("create " + title + " " + label); err != nil {
		return 0, err
	}
	return 31, nil
}

func (r *recorder) AddLabel(_ context.Context, _ model.Repo, n int, label string) error {
	return r.call(fmt.Sprintf("label #%d %s", n, label))
}

func (r *recorder) CreatePR(_ context.Context, _ model.Repo, pr model.NewPR) (model.PRRef, error) {
	return model.PRRef{}, r.call("pr " + pr.Head)
}

func TestApplyOrderAndResult(t *testing.T) {
	w := &recorder{}
	writes := []Write{{Op: OpLabel, Issue: 30, Label: "x"}, {Op: OpCreate, Label: "y", Title: "T"}}
	made, err := Apply(context.Background(), w, model.Repo{}, writes)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(w.calls, []string{"create T y", "label #30 x"}) {
		t.Errorf("calls %q: creates come before labels", w.calls)
	}
	if made[0].Op != OpCreate || made[0].Issue != 31 {
		t.Errorf("made %+v: a create reports its number", made)
	}
}

func TestApplyStopsAtFirstFailure(t *testing.T) {
	w := &recorder{failAt: 1}
	writes := []Write{{Op: OpCreate, Label: "y"}, {Op: OpLabel, Issue: 30, Label: "x"}}
	_, err := Apply(context.Background(), w, model.Repo{}, writes)
	var wf *WriteFailedError
	if !errors.As(err, &wf) {
		t.Fatalf("err = %v, want WriteFailedError", err)
	}
	if len(w.calls) != 1 || len(wf.Writes) != 2 || wf.Made[0] || wf.Made[1] {
		t.Errorf("calls %q, failure %+v", w.calls, wf)
	}
	if !strings.Contains(wf.Error(), "boom") || !strings.Contains(wf.Error(), "not made") {
		t.Errorf("message %q", wf.Error())
	}
}

func TestCataloguesHaveUniqueCodes(t *testing.T) {
	seen := map[string]bool{}
	for _, h := range Hints {
		if seen[h.Code] || h.Hint == "" {
			t.Errorf("hint %+v", h)
		}
		seen[h.Code] = true
	}
	for _, w := range Warnings {
		if seen[w.Code] || w.Description == "" {
			t.Errorf("warning %+v", w)
		}
		seen[w.Code] = true
	}
}
