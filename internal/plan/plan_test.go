package plan

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/smoyerx/adp/internal/model"
	"github.com/smoyerx/adp/internal/rules"
)

const design = "# Design\n\n## Slices\n\n### S1: One\n- **Blocked by:** none\n\n### S2: Two\n- **Blocked by:** S1\n"

// facts is a small state: change #10 with slice tickets #11 and #12, quickfix
// #20, and #30 outside ADP.
func facts() *model.Facts {
	f := &model.Facts{
		Repo:   model.Repo{DefaultBranch: "main", HeadOID: "abc"},
		Issues: map[int]*model.Issue{},
		Paths:  []string{"devdocs/changes/10-pay/spec.md", "devdocs/changes/10-pay/design.md"},
		Files:  map[string][]byte{"devdocs/changes/10-pay/design.md": []byte(design)},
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
	assignees := func(n int, logins ...string) func(*model.Facts) {
		return func(f *model.Facts) { f.Issues[n].Assignees = logins }
	}
	openPR := func(n int) func(*model.Facts) {
		return func(f *model.Facts) {
			f.OpenPRs = []model.PR{{Number: 40, State: "OPEN", Base: "main", Body: fmt.Sprintf("ADP-Ticket: #%d", n)}}
		}
	}
	cases := []struct {
		name  string
		given func(*model.Facts)
		n     int
		adr   bool
		want  string
	}{
		{"no issue", nil, 0, false, "#0 no-issue"},
		{"no issue, --adr", nil, 0, true, "#0 no-issue"},
		{"outside", nil, 30, false, "add adp:quickfix to #30; assign the current user to #30"},
		{"outside, viewer assigned", assignees(30, "ME"), 30, false, "add adp:quickfix to #30"},
		{"outside, open PR: a finding, no warning", openPR(30), 30, false,
			"add adp:quickfix to #30; assign the current user to #30; pr-names-outside-adp"},
		{"outside with --adr", nil, 30, true, "add adp:quickfix to #30"},
		{"quickfix", nil, 20, false, "assign the current user to #20"},
		{"quickfix, viewer assigned", assignees(20, "me"), 20, false, ""},
		{"quickfix, ann", assignees(20, "ann"), 20, false, "assign the current user to #20; warn assigned-to-other [ann] []"},
		{"quickfix, ann, --adr", assignees(20, "ann"), 20, true, ""},
		{"quickfix, open PR", openPR(20), 20, false, "assign the current user to #20; warn open-pr [] [40]"},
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
		}, 20, false, "assign the current user to #20"},
		{"quickfix named by an open PR off the default branch, --adr", func(f *model.Facts) {
			f.OpenPRs = []model.PR{{Number: 42, State: "OPEN", Base: "release", Body: "ADP-Ticket: #20"}}
		}, 20, true, "pr-off-branch"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := facts()
			f.Viewer = "me"
			if c.given != nil {
				c.given(f)
			}
			p := Quickfix(f, c.n, c.adr)
			if p.Writes == nil || p.Reports == nil || p.Findings == nil || p.Warnings == nil {
				t.Errorf("a list is nil: %+v", p)
			}
			if got := implSummary(p); got != c.want {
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
	label := Write{Op: OpLabel, Issue: 30, Label: model.LabelQuickfix}
	assign := Write{Op: OpAssign, Issue: 30}
	both := []Write{label, assign}

	// The named writes hold while #30 is still open and outside ADP.
	if r := CheckQuickfix(Quickfix(facts(), 30, false), both); len(r) != 0 {
		t.Errorf("refused: %+v", r)
	}
	if r := CheckQuickfix(Quickfix(facts(), 30, true), []Write{label}); len(r) != 0 {
		t.Errorf("refused with --adr: %+v", r)
	}
	// They are refused once #30 is a change ticket, saying why.
	f := facts()
	f.Issues[30].Labels = []string{model.LabelChange}
	r := CheckQuickfix(Quickfix(f, 30, false), both)
	if len(r) != 2 || !r[0].Write.Same(label) || !strings.Contains(r[0].Reason, "already an ADP ticket") {
		t.Errorf("refusals %+v", r)
	}
	// And when it needs attention.
	f = facts()
	f.Issues[30].Labels = []string{model.LabelChange, model.LabelQuickfix}
	r = CheckQuickfix(Quickfix(f, 30, false), both)
	if len(r) != 2 || !strings.Contains(r[0].Reason, "both-labels") {
		t.Errorf("refusals %+v", r)
	}
	// A named write the command doesn't make is refused, a create included.
	for _, other := range []Write{{Op: OpLabel, Issue: 31, Label: model.LabelQuickfix}, {Op: OpCreate, Title: "T"}} {
		r = CheckQuickfix(Quickfix(facts(), 30, false), []Write{label, assign, other})
		if len(r) != 1 || !r[0].Write.Same(other) {
			t.Errorf("refusals %+v", r)
		}
	}
	// So is leaving out a write the write plan makes.
	r = CheckQuickfix(Quickfix(facts(), 30, false), []Write{label})
	if len(r) != 1 || !r[0].Write.Same(assign) || !strings.Contains(r[0].Reason, "not named") {
		t.Errorf("refusals %+v", r)
	}
}

// A named adopt must be exactly the write plan's, and a create, which adp spec
// no longer makes, is refused.
func TestCheckSpec(t *testing.T) {
	adopt := Write{Op: OpLabel, Issue: 30, Label: model.LabelChange}
	if r := CheckSpec(Spec(facts(), 30, "devdocs/", false), []Write{adopt}); len(r) != 0 {
		t.Errorf("adopt refused: %+v", r)
	}
	if r := CheckSpec(Spec(facts(), 0, "", false), []Write{{Op: OpCreate, Title: "T"}}); len(r) != 1 || !strings.Contains(r[0].Reason, "no issue was given") {
		t.Errorf("refusals %+v, want the create's", r)
	}
	if r := CheckSpec(Spec(facts(), 10, "devdocs/", false), []Write{{Op: OpLabel, Issue: 10, Label: model.LabelChange}}); len(r) != 1 {
		t.Errorf("refusals %+v, want one", r)
	}
}

// recorder is a Writer that records calls and fails the nth (from 1).
type recorder struct {
	calls  []string
	failAt int
	next   int // creates so far: the nth gets #30+n
}

func (r *recorder) call(s string) error {
	r.calls = append(r.calls, s)
	if len(r.calls) == r.failAt {
		return errors.New("boom")
	}
	return nil
}

func (r *recorder) CreateIssue(_ context.Context, _ model.Repo, issue model.NewIssue) (int, error) {
	call := "create " + issue.Title
	if issue.Parent != 0 {
		call += fmt.Sprintf(" parent #%d", issue.Parent)
	}
	if err := r.call(call); err != nil {
		return 0, err
	}
	r.next++
	return 30 + r.next, nil
}

func (r *recorder) AddBlockedBy(_ context.Context, _ model.Repo, issue, blocker int) error {
	return r.call(fmt.Sprintf("block #%d by #%d", issue, blocker))
}

func (r *recorder) AddLabel(_ context.Context, _ model.Repo, n int, label string) error {
	return r.call(fmt.Sprintf("label #%d %s", n, label))
}

func (r *recorder) Assign(_ context.Context, _ model.Repo, n int) error {
	return r.call(fmt.Sprintf("assign #%d", n))
}

func (r *recorder) Close(_ context.Context, _ model.Repo, n int, reason model.CloseReason) error {
	return r.call(fmt.Sprintf("close #%d %s", n, reason))
}

func (r *recorder) Comment(_ context.Context, _ model.Repo, n int, body string) error {
	return r.call(fmt.Sprintf("comment #%d %s", n, body))
}

func (r *recorder) CreatePR(_ context.Context, _ model.Repo, pr model.NewPR) (model.PRRef, error) {
	return model.PRRef{}, r.call("pr " + pr.Head)
}

func (r *recorder) PostStatus(_ context.Context, _ model.Repo, commit, name, _ string) error {
	return r.call("status " + name + " on " + commit)
}

func TestApplyOrderAndResult(t *testing.T) {
	w := &recorder{}
	writes := []Write{{Op: OpLabel, Issue: 30, Label: "x"}, {Op: OpCreate, Title: "T"}}
	made, err := Apply(context.Background(), w, model.Repo{}, Order(writes))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(w.calls, []string{"create T", "label #30 x"}) {
		t.Errorf("calls %q: creates come before labels", w.calls)
	}
	if made[0].Op != OpCreate || made[0].Issue != 31 {
		t.Errorf("made %+v: a create reports its number", made)
	}
}

func TestApplyStopsAtFirstFailure(t *testing.T) {
	w := &recorder{failAt: 1}
	writes := []Write{{Op: OpCreate, Title: "T"}, {Op: OpLabel, Issue: 30, Label: "x"}}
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
		if seen[w.Code] || w.Hint == "" {
			t.Errorf("warning %+v", w)
		}
		seen[w.Code] = true
	}
}

func implSummary(p WritePlan) string {
	s := summary(p)
	for _, w := range p.Warnings {
		s += fmt.Sprintf("; warn %s %v %v", w.Code, w.Assignees, w.PRs)
	}
	return s
}

func TestImplement(t *testing.T) {
	assignees := func(n int, logins ...string) func(*model.Facts) {
		return func(f *model.Facts) { f.Issues[n].Assignees = logins }
	}
	cases := []struct {
		name   string
		given  func(*model.Facts)
		n      int
		want   string
		change bool
	}{
		{"slice ready", nil, 11, "assign the current user to #11", true},
		{"slice, viewer assigned", assignees(11, "ME"), 11, "", true},
		{"slice, viewer and ann", assignees(11, "me", "ann"), 11, "; warn assigned-to-other [ann] []", true},
		{"slice, ann", assignees(11, "ann"), 11, "assign the current user to #11; warn assigned-to-other [ann] []", true},
		{"slice, open PR", func(f *model.Facts) {
			f.OpenPRs = []model.PR{{Number: 40, State: "OPEN", Base: "main", Body: "ADP-Ticket: #11"}}
		}, 11, "assign the current user to #11; warn open-pr [] [40]", true},
		{"slice blocked", nil, 12, "#12 blocked", true},
		{"change", nil, 10, "#10 change-ticket", false},
		{"closed slice", func(f *model.Facts) { f.Issues[11].State = "CLOSED" }, 11, "#11 closed-ticket", true},
		{"closed outside", func(f *model.Facts) { f.Issues[30].State = "CLOSED" }, 30, "#30 closed-ticket", false},
		{"closed change, closed first", func(f *model.Facts) { f.Issues[10].State = "CLOSED" }, 10, "#10 closed-ticket; open-slice-under-closed-change; open-slice-under-closed-change", false},
		{"outside", nil, 30, "#30 implement-outside-adp", false},
		{"outside, ann: no warning", assignees(30, "ann"), 30, "#30 implement-outside-adp", false},
		{"outside, open PR: a finding beside the report", func(f *model.Facts) {
			f.OpenPRs = []model.PR{{Number: 40, State: "OPEN", Base: "main", Body: "ADP-Ticket: #30"}}
		}, 30, "#30 implement-outside-adp; pr-names-outside-adp", false},
		{"quickfix", nil, 20, "#20 implement-quickfix", false},
		{"both labels", func(f *model.Facts) { f.Issues[30].Labels = []string{model.LabelChange, model.LabelQuickfix} }, 30, "both-labels", false},
		{"duplicate slice id, with ann", func(f *model.Facts) {
			f.Issues[12].Body = "ADP-Slice: S1"
			f.Issues[11].Assignees = []string{"ann"}
		}, 11, "duplicate-slice-id", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := facts()
			f.Viewer = "me"
			if c.given != nil {
				c.given(f)
			}
			p := Implement(f, c.n)
			if got := implSummary(p); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
			if p.Writes == nil || p.Reports == nil || p.Findings == nil || p.Warnings == nil {
				t.Errorf("a list is nil: %+v", p)
			}
			if (p.Change != nil) != c.change {
				t.Errorf("change = %+v, want set %v", p.Change, c.change)
			}
		})
	}
}

func TestImplementChangeEvidence(t *testing.T) {
	f := facts()
	f.Viewer = "me"
	p := Implement(f, 11)
	want := ChangeEvidence{Ticket: 10, Folder: "devdocs/changes/10-pay/", Spec: "devdocs/changes/10-pay/spec.md",
		Design: "devdocs/changes/10-pay/design.md", SliceID: "S1", SliceTitle: "One"}
	if p.Change == nil || *p.Change != want {
		t.Errorf("change = %+v, want %+v", p.Change, want)
	}
	if w := Implement(f, 12).Reports[0]; w.Message != "#12 is Blocked by S1" || w.Hint() == "" {
		t.Errorf("blocked report %+v", w)
	}
	f.Issues[11].Assignees = []string{"ann", "bo"}
	if w := Implement(f, 11).Warnings[0]; w.Message != "#11 is assigned to @ann, @bo" {
		t.Errorf("warning %+v", w)
	}
	f.OpenPRs = []model.PR{{Number: 40, State: "OPEN", Base: "main", Body: "ADP-Ticket: #11"}}
	if w := Implement(f, 11).Warnings[1]; w.Message != "#11 is named by open PR #40" {
		t.Errorf("warning %+v", w)
	}
}

func TestCheckImplement(t *testing.T) {
	f := facts()
	f.Viewer = "me"
	assign := Write{Op: OpAssign, Issue: 11}
	if r := CheckImplement(Implement(f, 11), []Write{assign}); len(r) != 0 {
		t.Errorf("refused: %+v", r)
	}
	f.Issues[11].State = "CLOSED"
	r := CheckImplement(Implement(f, 11), []Write{assign})
	if len(r) != 1 || r[0].Reason != "#11 is closed" {
		t.Errorf("refusals %+v", r)
	}
	r = CheckImplement(Implement(facts(), 30), []Write{{Op: OpAssign, Issue: 30}})
	if len(r) != 1 || r[0].Reason != "#30 is outside ADP" {
		t.Errorf("refusals %+v", r)
	}
}

func TestApplyLabelsBeforeAssigns(t *testing.T) {
	w := &recorder{}
	writes := []Write{{Op: OpAssign, Issue: 30}, {Op: OpLabel, Issue: 30, Label: "x"}}
	if _, err := Apply(context.Background(), w, model.Repo{}, Order(writes)); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(w.calls, []string{"label #30 x", "assign #30"}) {
		t.Errorf("calls %q: labels come before assignments", w.calls)
	}
}

// #54's design, adp tickets: Apply makes writes in the order it's given,
// and fills in each block write's numbers from the tickets it creates.
func TestApplyKeepsOrderAndFillsNumbers(t *testing.T) {
	w := &recorder{}
	writes := []Write{
		{Op: OpCreate, Parent: 10, Slice: "S2", Title: "Two"},
		{Op: OpCreate, Parent: 10, Slice: "S1", Title: "One"},
		{Op: OpBlock, Slice: "S1", BlockerSlice: "S2"},
		{Op: OpBlock, Slice: "S1", Blocker: 11, BlockerSlice: "S9"},
	}
	made, err := Apply(context.Background(), w, model.Repo{}, writes)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"create Two parent #10", "create One parent #10", "block #32 by #31", "block #32 by #11"}
	if !slices.Equal(w.calls, want) {
		t.Errorf("calls %q, want %q", w.calls, want)
	}
	if made[2].Issue != 32 || made[2].Blocker != 31 || made[3].Issue != 32 || made[3].Blocker != 11 {
		t.Errorf("made %+v", made)
	}
	if writes[2].Issue != 0 {
		t.Errorf("Apply changed its input: %+v", writes[2])
	}
}

// A block write not made on a ticket that was made is for a person to add:
// a re-run never edits an existing ticket (#54's spec §2.8).
func TestApplyByHand(t *testing.T) {
	writes := func() []Write {
		return []Write{
			{Op: OpCreate, Parent: 10, Slice: "S1", Title: "One"},
			{Op: OpCreate, Parent: 10, Slice: "S2", Title: "Two"},
			{Op: OpBlock, Slice: "S2", BlockerSlice: "S1"},
			{Op: OpBlock, Slice: "S2", Blocker: 11, BlockerSlice: "S3"},
		}
	}
	for _, c := range []struct {
		failAt int
		byHand []bool
	}{
		{2, []bool{false, false, false, false}}, // S2's ticket fails: a re-run creates it, with its edges
		{3, []bool{false, false, true, true}},   // the first edge fails: both edges are for a person
	} {
		_, err := Apply(context.Background(), &recorder{failAt: c.failAt}, model.Repo{}, writes())
		var wf *WriteFailedError
		if !errors.As(err, &wf) {
			t.Fatalf("failAt %d: err = %v", c.failAt, err)
		}
		for i := range wf.Writes {
			if got := wf.ByHand(i); got != c.byHand[i] {
				t.Errorf("failAt %d: ByHand(%d) = %v, want %v", c.failAt, i, got, c.byHand[i])
			}
		}
		if c.failAt == 3 && (!strings.Contains(wf.Error(), "#32 is blocked by #31") || !strings.Contains(wf.Error(), "#32 is blocked by #11")) {
			t.Errorf("message doesn't name the edges for a person:\n%s", wf.Error())
		}
	}
}

func TestBlockWriteString(t *testing.T) {
	for _, c := range []struct {
		w    Write
		want string
	}{
		{Write{Op: OpCreate, Parent: 10, Slice: "S3"}, "create S3's ticket, a sub-issue of #10"},
		{Write{Op: OpCreate, Issue: 13, Parent: 10, Slice: "S3"}, "create #13, S3's ticket, a sub-issue of #10"},
		{Write{Op: OpBlock, Slice: "S2", BlockerSlice: "S1"}, "mark S2's new ticket as blocked by S1's new ticket"},
		{Write{Op: OpBlock, Slice: "S3", Blocker: 11, BlockerSlice: "S1"}, "mark S3's new ticket as blocked by #11 (S1)"},
		{Write{Op: OpBlock, Issue: 13, Slice: "S3", Blocker: 11, BlockerSlice: "S1"}, "mark #13 (S3) as blocked by #11 (S1)"},
	} {
		if got := c.w.String(); got != c.want {
			t.Errorf("%+v: %q, want %q", c.w, got, c.want)
		}
	}
}

// TestWarningHints is #94's spec J12: every warning code the CLI gives has a
// non-empty hint, fixed for its code.
func TestWarningHints(t *testing.T) {
	codes := []string{WarningAssignedToOther, WarningOpenPR, WarningUnblocksDependents,
		WarningSpecMayOverpromise, WarningDevdocsMissing, WarningPlainDesignLinks, WarningIssueTemplates}
	if len(Warnings) != len(codes) {
		t.Errorf("%d warnings in the catalogue, want %d", len(Warnings), len(codes))
	}
	for _, c := range codes {
		n := 0
		for _, w := range Warnings {
			if w.Code == c {
				n++
				if strings.TrimSpace(w.Hint) == "" {
					t.Errorf("%s: empty hint", c)
				}
				if got := (Warning{Code: c, Message: "m"}).Hint(); got != w.Hint {
					t.Errorf("%s: Hint() = %q, want %q", c, got, w.Hint)
				}
			}
		}
		if n != 1 {
			t.Errorf("%s is in the catalogue %d times", c, n)
		}
	}
}
