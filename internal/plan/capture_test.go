package plan

import (
	"slices"
	"testing"

	"github.com/smoyerx/adp/internal/model"
)

// #86's design, Test seams: the places GitHub offers an issue template from,
// beyond CP2–CP4.
func TestIssueTemplates(t *testing.T) {
	for _, tc := range []struct {
		name  string
		paths []string
		want  []string
	}{
		{"form", []string{".github/ISSUE_TEMPLATE/bug.yml"}, []string{".github/ISSUE_TEMPLATE/bug.yml"}},
		{"markdown", []string{".github/ISSUE_TEMPLATE/feature.md"}, []string{".github/ISSUE_TEMPLATE/feature.md"}},
		{"yaml", []string{".github/ISSUE_TEMPLATE/bug.yaml"}, []string{".github/ISSUE_TEMPLATE/bug.yaml"}},
		{"config.yml", []string{".github/ISSUE_TEMPLATE/config.yml"}, nil},
		{"config.yaml", []string{".github/ISSUE_TEMPLATE/config.yaml"}, nil},
		{"subdirectory", []string{".github/ISSUE_TEMPLATE/old/bug.yml"}, nil},
		{"other extension", []string{".github/ISSUE_TEMPLATE/notes.txt"}, nil},
		{"root issue_template.md", []string{"issue_template.md"}, []string{"issue_template.md"}},
		{"docs issue_template.md", []string{"docs/issue_template.md"}, []string{"docs/issue_template.md"}},
		{".github issue_template.md", []string{".github/issue_template.md"}, []string{".github/issue_template.md"}},
		{"nested issue_template.md", []string{"libs/x/issue_template.md"}, nil},
		{"case", []string{".GitHub/Issue_Template/Bug.YML", ".github/ISSUE_TEMPLATE.md"}, []string{".GitHub/Issue_Template/Bug.YML", ".github/ISSUE_TEMPLATE.md"}},
		{"case config", []string{".github/ISSUE_TEMPLATE/Config.YML"}, nil},
		{"unrelated", []string{"README.md", ".github/workflows/ci.yml", ".github/pull_request_template.md"}, nil},
		{"path order", []string{".github/ISSUE_TEMPLATE/z.md", "README.md", ".github/ISSUE_TEMPLATE/a.yml"},
			[]string{".github/ISSUE_TEMPLATE/a.yml", ".github/ISSUE_TEMPLATE/z.md"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := IssueTemplates(tc.paths); !slices.Equal(got, tc.want) {
				t.Errorf("IssueTemplates(%q) = %q, want %q", tc.paths, got, tc.want)
			}
		})
	}
}

func TestCapture(t *testing.T) {
	f := &model.Facts{Repo: model.Repo{HeadOID: "abc"}, Paths: []string{"README.md"}}
	p := Capture(f)
	if p.Commit != "abc" || p.Target != nil || len(p.Reports) != 0 || len(p.Findings) != 0 || len(p.Warnings) != 0 {
		t.Errorf("plan %+v", p)
	}
	if p.Reports == nil || p.Findings == nil || p.Warnings == nil {
		t.Error("reports, findings and warnings are empty, not nil")
	}
	if len(p.Writes) != 1 || p.Writes[0].Op != OpCreate || p.Writes[0].Label != "" || p.Writes[0].Parent != 0 {
		t.Fatalf("writes %+v, want one create with no label", p.Writes)
	}
	if got := p.Writes[0].String(); got != "create an issue with no label" {
		t.Errorf("String() = %q", got)
	}
	made := Write{Op: OpCreate, Issue: 31}
	if got := made.String(); got != "create #31, with no label" {
		t.Errorf("made String() = %q", got)
	}

	f.Paths = append(f.Paths, ".github/ISSUE_TEMPLATE/feature.md", ".github/ISSUE_TEMPLATE/bug.yml")
	p = Capture(f)
	if len(p.Warnings) != 1 {
		t.Fatalf("warnings %+v, want issue-templates", p.Warnings)
	}
	w := p.Warnings[0]
	if w.Code != WarningIssueTemplates || w.Message != "the default branch has issue templates: .github/ISSUE_TEMPLATE/bug.yml, .github/ISSUE_TEMPLATE/feature.md" {
		t.Errorf("warning %+v", w)
	}
	if w.Assignees == nil || len(w.Assignees) != 0 || w.PRs == nil || len(w.PRs) != 0 {
		t.Errorf("assignees %v, prs %v; want both empty", w.Assignees, w.PRs)
	}
	if w.Hint() == "" {
		t.Error("no hint")
	}
	if len(p.Writes) != 1 {
		t.Errorf("a warning isn't a write: writes %+v", p.Writes)
	}

	if r := CheckCapture(p, []Write{{Op: OpCreate, Title: "T", Body: "B"}}); r != nil {
		t.Errorf("a create always holds: %+v", r)
	}
	if r := CheckCapture(p, []Write{{Op: OpLabel, Issue: 30, Label: model.LabelQuickfix}}); len(r) == 0 {
		t.Error("a label isn't capture's write")
	}
}
