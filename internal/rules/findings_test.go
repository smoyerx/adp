package rules

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/smoyerx/adp/internal/model"
)

// summary renders findings as "code c:10 q:20", sorted.
func summary(fs []Finding) []string {
	out := []string{}
	for _, f := range fs {
		s := f.Code
		for _, c := range f.Changes {
			s += fmt.Sprintf(" c:%d", c)
		}
		for _, q := range f.Quickfixes {
			s += fmt.Sprintf(" q:%d", q)
		}
		out = append(out, s)
	}
	slices.Sort(out)
	return out
}

func TestFindings(t *testing.T) {
	const ch, qf = model.LabelChange, model.LabelQuickfix
	main := model.Repo{DefaultBranch: "main"}
	withPRs := func(f *model.Facts, prs ...model.PR) *model.Facts { f.Repo, f.OpenPRs = main, prs; return f }
	pr := func(n int, base, body string) model.PR {
		return model.PR{Number: n, State: "OPEN", Base: base, Body: body}
	}
	notIssues := func(f *model.Facts, ns ...int) *model.Facts { f.NotIssues = ns; return f }
	tests := []struct {
		name  string
		facts *model.Facts
		want  []string
	}{
		// Facts not read decide nothing.
		{"folder whose issue wasn't read", facts([]string{"devdocs/changes/99-x/design.md"}), nil},
		{"PR naming an issue that wasn't read", withPRs(facts(nil), pr(40, "release-1", "ADP-Ticket: #77")), nil},
		{"design that wasn't read", facts([]string{"devdocs/changes/10-pay/spec.md", "devdocs/changes/10-pay/design.md"},
			iss(10, 0, "", ch), iss(11, 10, "ADP-Slice: S9")), nil},
		{"sub-issue that wasn't read", func() *model.Facts {
			f := facts([]string{"devdocs/changes/10-pay/spec.md"}, iss(10, 0, "", ch))
			f.Issues[10].SubIssues = []int{11}
			return f
		}(), nil},
		// Where a finding belongs.
		{"PR naming a change ticket, off the default branch", withPRs(facts([]string{"devdocs/changes/10-pay/spec.md"},
			iss(10, 0, "", ch)), pr(40, "release-1", "ADP-Ticket: #10")), []string{"pr-off-branch c:10"}},
		{"labeled sub-issue", facts([]string{"devdocs/changes/10-pay/spec.md"}, iss(10, 0, "", ch), iss(20, 10, "", qf)),
			[]string{"not-a-slice-ticket c:10 q:20"}},
		{"folder of a change ticket", facts([]string{"devdocs/changes/10-pay/design.md"}, iss(10, 0, "", ch)),
			[]string{"folder-without-spec c:10"}},
		{"both labels, alone", facts(nil, iss(30, 0, "", ch, qf)), []string{"both-labels"}},
		{"stray line blocks nothing", facts(nil, iss(30, 0, "ADP-Slice: S1")), []string{"stray-slice-line"}},
		// The overview's findings belong to nothing, even beside a change.
		{"invalid field", withPRs(facts([]string{"devdocs/changes/10-pay/spec.md"}, iss(10, 0, "", ch)),
			pr(40, "main", "ADP-Ticket: #10."), pr(41, "main", "ADP-Ticket: #10\nADP-Ticket: #10")),
			[]string{"pr-field-invalid", "pr-field-invalid"}},
		{"names a non-issue", notIssues(withPRs(facts(nil), pr(40, "release-1", "ADP-Ticket: #5")), 5),
			[]string{"pr-names-non-issue"}},
		{"folder of a non-issue", notIssues(facts([]string{"devdocs/changes/5-x/spec.md"}), 5),
			[]string{"folder-number-not-issue"}},
		{"folders of a non-issue, reused", notIssues(facts([]string{"devdocs/changes/5-x/spec.md", "libs/devdocs/changes/5-y/spec.md"}), 5),
			[]string{"folder-number-not-issue", "folder-number-not-issue", "folder-number-reused"}},
		// A non-issue number decides nothing until it is read as one.
		{"non-issue not read", withPRs(facts([]string{"devdocs/changes/5-x/spec.md"}), pr(40, "main", "ADP-Ticket: #5")), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := summary(Findings(tt.facts))
			want := tt.want
			if want == nil {
				want = []string{}
			}
			if !slices.Equal(got, want) {
				t.Errorf("findings %s, want %s", strings.Join(got, "; "), strings.Join(want, "; "))
			}
		})
	}
}
