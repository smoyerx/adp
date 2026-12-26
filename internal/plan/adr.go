package plan

import (
	"fmt"

	"github.com/smoyerx/adp/internal/model"
	"github.com/smoyerx/adp/internal/rules"
)

// ADR is adp adr's write plan for issue n, or for no issue when n is 0
// (#54's spec §2.7). It never writes. It decides from the target's kind,
// state and PRs, never its status, so only a finding that leaves the kind
// unsure (both-labels) stops it; any other finding is listed. When it takes
// the input, an open change ticket or an open quickfix ticket no PR names,
// its evidence is the ADRs named for the ticket and the change folder, if
// any; otherwise ADRs is nil.
func ADR(f *model.Facts, n int) WritePlan {
	p := WritePlan{Commit: f.Repo.HeadOID, Writes: []Write{}, Reports: []Report{}, Findings: []rules.Finding{}}
	if n == 0 {
		p.Reports = append(p.Reports, Report{Code: HintADRNoTicket, Message: "no ticket was given"})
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
		report(HintClosedTicket, fmt.Sprintf("#%d is closed", n))
		return p
	case t.Kind.Name == rules.KindOutside:
		report(HintADRNoTicket, fmt.Sprintf("#%d is outside ADP", n))
		return p
	case t.Kind.Name == rules.KindSlice:
		report(HintADRSliceTicket, fmt.Sprintf("#%d is a slice ticket of change #%d", n, t.Kind.Change))
		return p
	case t.Kind.Name == rules.KindQuickfix:
		prs := rules.PRsNaming(f, n)
		if all := append(append([]int{}, prs.Open...), prs.Merged...); len(all) > 0 {
			report(HintQuickfixNamedByPR, fmt.Sprintf("#%d is already named by %s", n, prList(all)))
			return p
		}
	case t.Kind.Name == rules.KindChange:
		if folder, ok := rules.FolderOf(f.Paths, n); ok {
			p.Folder = folder.Path
		}
	}
	p.ADRs = []string{}
	for _, a := range rules.NamedFor(f.Paths, n) {
		p.ADRs = append(p.ADRs, a.Name)
	}
	return p
}
