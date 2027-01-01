package rules

import (
	"testing"

	"github.com/smoyerx/adp/internal/model"
)

// facts builds issues from a compact description; parent links are filled
// in both directions.
func facts(paths []string, issues ...*model.Issue) *model.Facts {
	f := &model.Facts{Issues: map[int]*model.Issue{}, Paths: paths}
	for _, i := range issues {
		f.Issues[i.Number] = i
	}
	for _, i := range issues {
		if p := f.Issues[i.Parent]; p != nil {
			p.SubIssues = append(p.SubIssues, i.Number)
		}
	}
	return f
}

func iss(n int, parent int, body string, labels ...string) *model.Issue {
	return &model.Issue{Number: n, State: "OPEN", Parent: parent, Body: body, Labels: labels}
}

func TestKind(t *testing.T) {
	const ch, qf = model.LabelChange, model.LabelQuickfix
	tests := []struct {
		name  string
		facts *model.Facts
		n     int
		want  Kind
	}{
		{"change", facts(nil, iss(10, 0, "", ch)), 10, Kind{Name: KindChange}},
		{"quickfix", facts(nil, iss(20, 0, "", qf)), 20, Kind{Name: KindQuickfix}},
		{"both labels", facts(nil, iss(30, 0, "", qf, ch)), 30, Kind{Name: KindNone}},
		{"outside", facts(nil, iss(30, 0, "")), 30, Kind{Name: KindOutside}},
		{"slice", facts(nil, iss(10, 0, "", ch), iss(11, 10, "ADP-Slice: S1")), 11,
			Kind{Name: KindSlice, Change: 10, SliceID: "S1"}},
		{"labeled sub-issue keeps its label's kind", facts(nil, iss(10, 0, "", ch), iss(20, 10, "", qf)), 20,
			Kind{Name: KindQuickfix}},
		{"sub-issue with no line", facts(nil, iss(10, 0, "", ch), iss(12, 10, "")), 12, Kind{Name: KindNone}},
		{"sub-issue with invalid line", facts(nil, iss(10, 0, "", ch), iss(12, 10, "ADP-Slice: S02")), 12,
			Kind{Name: KindNone}},
		{"duplicate slice id", facts(nil, iss(10, 0, "", ch), iss(11, 10, "ADP-Slice: S1"), iss(12, 10, "ADP-Slice: s1")), 12,
			Kind{Name: KindNone}},
		{"duplicate id on a labeled sibling", facts(nil, iss(10, 0, "", ch), iss(11, 10, "ADP-Slice: S1", qf), iss(12, 10, "ADP-Slice: S1")), 12,
			Kind{Name: KindNone}},
		{"sibling with an invalid line doesn't clash", facts(nil, iss(10, 0, "", ch), iss(11, 10, "ADP-Slice: S1 S2"), iss(12, 10, "ADP-Slice: S1")), 12,
			Kind{Name: KindSlice, Change: 10, SliceID: "S1"}},
		{"sub-issue of an unlabeled issue", facts(nil, iss(40, 0, ""), iss(30, 40, "")), 30, Kind{Name: KindOutside}},
		{"stray slice line", facts(nil, iss(30, 0, "ADP-Slice: S3")), 30, Kind{Name: KindNone}},
		{"stray slice line under a parent with both labels", facts(nil, iss(10, 0, "", ch, qf), iss(11, 10, "ADP-Slice: S1")), 11,
			Kind{Name: KindNone}},
		{"unlabeled issue a change folder names", facts([]string{"devdocs/changes/30-x/spec.md"}, iss(30, 0, "")), 30,
			Kind{Name: KindNone}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := KindOf(tt.facts, tt.n); got != tt.want {
				t.Errorf("KindOf(%d) = %+v, want %+v", tt.n, got, tt.want)
			}
		})
	}
}

func TestFolderOf(t *testing.T) {
	paths := []string{"devdocs/changes/10-pay/spec.md", "a/devdocs/changes/11-x/spec.md", "b/devdocs/changes/11-y/spec.md"}
	if got, ok := FolderOf(paths, 10); !ok || got.Path != "devdocs/changes/10-pay/" {
		t.Errorf("FolderOf(10) = %+v, %v", got, ok)
	}
	if _, ok := FolderOf(paths, 11); ok {
		t.Error("FolderOf(11) reported one of two folders")
	}
	if _, ok := FolderOf(paths, 12); ok {
		t.Error("FolderOf(12) reported a folder")
	}
}
