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

// SpecPointer is the sentence adp spec --apply --create appends to every
// change ticket's body (#54's spec §2.4). It names neither the number, which
// doesn't exist until the issue does, nor the scope, which may change.
const SpecPointer = "The spec is in this issue's change folder once its PR merges; `adp list` with this issue's number shows where."

// SpecBody is a change ticket's body: the skill's text, with trailing
// whitespace trimmed, then a blank line and the pointer; the pointer alone
// when the text is empty.
func SpecBody(text string) string {
	if text = strings.TrimRight(text, " \t\r\n"); text == "" {
		return SpecPointer
	}
	return text + "\n\n" + SpecPointer
}

// SpecEvidence is adp spec's evidence when it takes its input: the issue's
// title and body, and the change folder (#54's spec §2.4). Each string is ""
// when it isn't known.
type SpecEvidence struct {
	Issue       bool   // whether an issue was given, so Title and Body are its own
	Title, Body string // the issue's
	Slug        string // from the issue's title, or from --title when creating
	Docs        string // <docs>, with a trailing slash, such as "libs/x/docs/"
	Folder      string // <docs>changes/<N>-<slug>/, given only with an issue
}

// FolderName is a change folder's name, <N>-<slug>, from its ticket's
// number and title (#54's spec §2.5).
func FolderName(n int, title string) string { return fmt.Sprintf("%d-%s", n, grammar.Slug(title)) }

// SpecDocs is <docs> for a --scope, checked against the default branch's
// paths: the root docs/ for no scope, "" or "."; otherwise <scope>/docs/,
// where scope must be a directory, one some path is inside (#54's design,
// adp spec). The scope is cleaned first, so "/libs/x/" is "libs/x".
func SpecDocs(paths []string, scope string) (string, error) {
	clean := strings.Trim(path.Clean("/"+scope), "/")
	if clean == "" || clean == "." {
		return "docs/", nil
	}
	if !slices.ContainsFunc(paths, func(p string) bool { return strings.HasPrefix(p, clean+"/") }) {
		return "", fmt.Errorf("--scope %q isn't a directory on the default branch", scope)
	}
	return clean + "/docs/", nil
}

// Spec is adp spec's write plan for issue n, or for no issue when n is 0
// (#54's spec §2.4). title is --title, given only with no issue; docs is
// <docs>, from SpecDocs, or "" when it isn't known: with no issue and no
// --scope. scoped is whether --scope was given: only then is a missing
// <docs> a warning, since with none the scope isn't settled yet. f.Paths
// must be read whenever docs isn't "". The evidence is nil when the input
// isn't taken.
func Spec(f *model.Facts, n int, title, docs string, scoped bool) WritePlan {
	p := WritePlan{Commit: f.Repo.HeadOID, Writes: []Write{}, Reports: []Report{}, Findings: []rules.Finding{}, Warnings: []Warning{}}
	take := func(ev *SpecEvidence) {
		p.Spec = ev
		if scoped && docs != "" && !slices.ContainsFunc(f.Paths, func(x string) bool { return strings.HasPrefix(x, docs) }) {
			p.Warnings = append(p.Warnings, Warning{Code: WarningDocsMissing,
				Message: fmt.Sprintf("%s doesn't exist on the default branch yet", docs), Assignees: []string{}, PRs: []int{}})
		}
	}
	if n == 0 {
		p.Writes = append(p.Writes, Write{Op: OpCreate, Label: model.LabelChange})
		ev := &SpecEvidence{Docs: docs}
		if strings.TrimSpace(title) != "" {
			ev.Slug = grammar.Slug(title)
		}
		take(ev)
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
	take(&SpecEvidence{Issue: true, Title: issue.Title, Body: issue.Body, Slug: grammar.Slug(issue.Title),
		Docs: docs, Folder: docs + "changes/" + FolderName(n, issue.Title) + "/"})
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

// CheckSpec checks adp spec's named writes against its new write plan: a
// create always holds; an adopt holds only when the named writes are exactly
// the write plan's.
func CheckSpec(p WritePlan, named []Write) []Refusal {
	if len(named) == 1 && named[0].Op == OpCreate {
		return nil
	}
	return exact(p, named)
}
