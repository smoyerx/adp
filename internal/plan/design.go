package plan

import (
	"fmt"

	"github.com/smoyerx/adp/internal/model"
	"github.com/smoyerx/adp/internal/rules"
)

// DesignEvidence is adp design's evidence when it takes its input: the
// change folder and its spec.md, read at the write plan's commit (#54's
// spec §2.6).
type DesignEvidence struct {
	Folder, Spec string
}

// Design is adp design's write plan for issue n (#54's spec §2.6). It never
// writes. It uses the target as adp implement does: it takes an open change
// ticket that is Designing, warning when an open PR names it. Any other
// input gives a report, except a change that a finding takes the status
// from, which gives only its findings. The evidence is nil when the input
// isn't taken.
func Design(f *model.Facts, n int) WritePlan {
	p := WritePlan{Commit: f.Repo.HeadOID, Writes: []Write{}, Reports: []Report{}, Findings: []rules.Finding{}, Warnings: []Warning{}}
	t, findings := target(f, n)
	p.Target, p.Findings = t, findings
	report := func(code, msg string) {
		p.Reports = append(p.Reports, Report{Issue: n, Status: t.Status, Code: code, Message: msg})
	}
	switch {
	case t.Kind.Name == rules.KindNone:
		return p
	case t.State == "closed":
		report(HintClosedTicket, fmt.Sprintf("#%d is closed", n))
		return p
	case t.Kind.Name == rules.KindSlice:
		report(HintSliceTicket, fmt.Sprintf("#%d is a slice ticket of change #%d", n, t.Kind.Change))
		return p
	case t.Kind.Name != rules.KindChange:
		report(HintDesignTakesChange, fmt.Sprintf("#%d is %s", n, kindText(t.Kind.Name)))
		return p
	case t.Status == nil:
		return p // a finding takes the change's status away: no evidence
	case t.Status.Value == rules.StatusSpecifying:
		report(HintDesignNotSpecified, fmt.Sprintf("#%d is Specifying: its spec hasn't merged", n))
		return p
	case t.Status.Value != rules.StatusDesigning:
		report(HintDesignMerged, fmt.Sprintf("#%d's design has merged", n))
		return p
	}
	folder, ok := rules.FolderOf(f.Paths, n)
	if !ok {
		return p // unreachable: a Designing change has one folder
	}
	p.Design = &DesignEvidence{Folder: folder.Path, Spec: folder.Path + "spec.md"}
	if len(t.Status.OpenPRs) > 0 {
		p.Warnings = append(p.Warnings, Warning{Code: WarningOpenPR,
			Message: fmt.Sprintf("#%d is named by open %s", n, prList(t.Status.OpenPRs)), Assignees: []string{}, PRs: t.Status.OpenPRs})
	}
	return p
}
