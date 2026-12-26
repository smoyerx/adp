package plan

import (
	"path"
	"sort"
	"strings"

	"github.com/smoyerx/adp/internal/model"
	"github.com/smoyerx/adp/internal/rules"
)

// Capture is adp capture's write plan (#86's spec §2.3): create an issue
// with no label, with the issue-templates warning when the default branch's
// head commit has an issue template. It reads no issue, and gives no
// reports or findings.
func Capture(f *model.Facts) WritePlan {
	p := WritePlan{Commit: f.Repo.HeadOID, Writes: []Write{{Op: OpCreate}}, Reports: []Report{}, Findings: []rules.Finding{}, Warnings: []Warning{}}
	if ts := IssueTemplates(f.Paths); len(ts) > 0 {
		p.Warnings = append(p.Warnings, Warning{Code: WarningIssueTemplates,
			Message: "the default branch has issue templates: " + strings.Join(ts, ", "), Assignees: []string{}, PRs: []int{}})
	}
	return p
}

// CheckCapture checks adp capture's named writes against its new write
// plan: a create always holds, so the apply run never refuses (#86's spec
// §2.3); anything else isn't a write it makes.
func CheckCapture(p WritePlan, named []Write) []Refusal {
	if len(named) == 1 && named[0].Op == OpCreate && named[0].Label == "" && named[0].Parent == 0 {
		return nil
	}
	return exact(p, named)
}

// IssueTemplates gives each path GitHub offers an issue template from, in
// path order, compared without case (#86's design, Where GitHub offers a
// template): a .md, .yml or .yaml file directly in .github/ISSUE_TEMPLATE/,
// except config.yml and config.yaml; or issue_template.md at the root, in
// docs/ or in .github/.
func IssueTemplates(paths []string) []string {
	var out []string
	for _, p := range paths {
		lower := strings.ToLower(p)
		dir, file := path.Split(lower)
		switch {
		case dir == ".github/issue_template/":
			ext := path.Ext(file)
			if (ext == ".md" || ext == ".yml" || ext == ".yaml") && file != "config.yml" && file != "config.yaml" {
				out = append(out, p)
			}
		case file == "issue_template.md" && (dir == "" || dir == "docs/" || dir == ".github/"):
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}
