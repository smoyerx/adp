package plan

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/smoyerx/adp/internal/grammar"
	"github.com/smoyerx/adp/internal/model"
	"github.com/smoyerx/adp/internal/rules"
)

// SpecEvidence is adp spec's evidence when it takes its input: the issue's
// title and body, and the change folder (#54's spec §2.4).
type SpecEvidence struct {
	Title, Body string // the issue's
	Slug        string // from the issue's title
	Devdocs     string // <devdocs>, with a trailing slash, such as "libs/x/devdocs/"
	Folder      string // <devdocs>changes/<N>-<slug>/
}

// FolderName is a change folder's name, <N>-<slug>, from its ticket's
// number and title (#54's spec §2.5).
func FolderName(n int, title string) string { return fmt.Sprintf("%d-%s", n, grammar.Slug(title)) }

// ProjectPath is a project path as a command is given it, cleaned and checked
// against the default branch's paths: "." for the root project, given as ""
// or "."; otherwise a directory, one some path is inside, relative to the
// repository root, so "/libs/x/" is "libs/x".
func ProjectPath(paths []string, project string) (string, error) {
	clean := strings.Trim(path.Clean("/"+project), "/")
	if clean == "" {
		return grammar.RootProject, nil
	}
	if !slices.ContainsFunc(paths, func(p string) bool { return strings.HasPrefix(p, clean+"/") }) {
		return "", fmt.Errorf("project path %q isn't a directory on the default branch: give a path relative to the repository root, such as products/app1, or . for the root project", project)
	}
	return clean, nil
}

// ProjectDevdocs is <devdocs> for a project path from ProjectPath, with a trailing
// slash.
func ProjectDevdocs(project string) string {
	if project == grammar.RootProject {
		return grammar.Devdocs + "/"
	}
	return project + "/" + grammar.Devdocs + "/"
}

// Spec is adp spec's write plan for issue n, or for no issue when n is 0
// (#54's spec §2.4, #355's spec §2.6): label an issue outside ADP adp:change.
// It never creates an issue. devdocs is <devdocs>, from ProjectDevdocs; it and f.Paths
// aren't read with no issue. hasProject is whether --project-path was given:
// only then is a missing <devdocs> a warning, since with none the project isn't
// settled yet.
// The evidence is nil when the input isn't taken.
func Spec(f *model.Facts, n int, devdocs string, hasProject bool) WritePlan {
	p := WritePlan{Commit: f.Repo.HeadOID, Writes: []Write{}, Reports: []Report{}, Findings: []rules.Finding{}, Warnings: []Warning{}}
	if n == 0 {
		p.Reports = append(p.Reports, noIssue())
		return p
	}
	t, findings := target(f, n)
	p.Target, p.Findings = t, findings
	report := func(code, msg string) {
		p.Reports = append(p.Reports, Report{Issue: n, Status: t.Status, Code: code, Message: msg})
	}
	switch {
	case t.Kind.Name == rules.KindNone:
		return p
	case t.State == "closed":
		report(HintSpecClosed, fmt.Sprintf("#%d is closed", n))
		return p
	case t.Kind.Name == rules.KindChange && hasFolder(f.Paths, n):
		msg := fmt.Sprintf("#%d's spec has merged", n)
		if t.Status != nil && t.Status.Value == rules.StatusDesigning {
			msg += ", and the change is Designing"
		}
		report(HintSpecMerged, msg)
		return p
	case t.Kind.Name == rules.KindSlice || t.Kind.Name == rules.KindQuickfix:
		report(HintSpecADPTicket, fmt.Sprintf("#%d is already an ADP ticket (%s)", n, kindText(t.Kind.Name)))
		return p
	case t.Kind.Name == rules.KindChange && len(findings) > 0:
		return p // a finding in a Specifying change takes its status: no evidence
	case t.Kind.Name == rules.KindOutside:
		p.Writes = append(p.Writes, Write{Op: OpLabel, Issue: n, Label: model.LabelChange})
	}
	issue := f.Issues[n]
	p.Spec = &SpecEvidence{Title: issue.Title, Body: issue.Body, Slug: grammar.Slug(issue.Title),
		Devdocs: devdocs, Folder: devdocs + "changes/" + FolderName(n, issue.Title) + "/"}
	if hasProject && !slices.ContainsFunc(f.Paths, func(x string) bool { return strings.HasPrefix(x, devdocs) }) {
		p.Warnings = append(p.Warnings, Warning{Code: WarningDevdocsMissing,
			Message: fmt.Sprintf("%s doesn't exist on the default branch yet", devdocs), Assignees: []string{}, PRs: []int{}})
	}
	if t.Status != nil && len(t.Status.OpenPRs) > 0 {
		p.Warnings = append(p.Warnings, Warning{Code: WarningOpenPR,
			Message: fmt.Sprintf("#%d is named by open %s", n, prList(t.Status.OpenPRs)), Assignees: []string{}, PRs: t.Status.OpenPRs})
	}
	return p
}

// hasFolder reports whether change n has any change folder on the default
// branch: one makes it past Specifying (#54's spec §2.4), and more than one
// is a finding.
func hasFolder(paths []string, n int) bool {
	return slices.ContainsFunc(grammar.ChangeFolders(paths), func(c grammar.ChangeFolder) bool { return c.Number == n })
}

// CheckSpec checks adp spec's named writes against its new write plan: they
// hold only when they are exactly the write plan's.
func CheckSpec(p WritePlan, named []Write) []Refusal {
	return exact(p, named)
}
