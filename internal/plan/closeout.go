package plan

import (
	"fmt"
	"strings"

	"github.com/smoyerx/adp/internal/grammar"
	"github.com/smoyerx/adp/internal/model"
	"github.com/smoyerx/adp/internal/rules"
)

// Criteria is a change's acceptance criteria, from its spec.md at the write
// plan's commit (#32's spec §2.4): the Acceptance criteria section's text,
// or, when spec.md has none, Found false and no text.
type Criteria struct {
	Path  string // the spec.md's path
	Found bool
	Text  string
}

// Closeout is adp closeout's write plan for issue n (#32's spec §2.4). For a
// change ticket it closes each Ready to close slice ticket as completed and,
// when the change would then be Ready to close with something delivered,
// the change ticket with its closing comment; it reports every other open
// slice ticket. For a quickfix ticket it closes it when it is Ready to
// close. adrs are the names of the change's ADRs, for its closing comment.
// f must hold what adp list <N> reads, and the change's spec.md.
func Closeout(f *model.Facts, n int, adrs []string) WritePlan {
	p := WritePlan{Commit: f.Repo.HeadOID, Writes: []Write{}, Reports: []Report{}, Findings: []rules.Finding{}, adrs: adrs}
	t, findings := target(f, n)
	p.Target, p.Findings = t, findings
	report := func(code, msg string) {
		p.Reports = append(p.Reports, Report{Issue: n, Status: t.Status, Code: code, Message: msg})
	}
	switch {
	case t.Kind.Name == rules.KindNone:
	case t.State == "closed":
		report(HintNothingToClose, fmt.Sprintf("#%d is closed", n))
	case t.Kind.Name == rules.KindSlice:
		report(HintSliceTicket, fmt.Sprintf("#%d is a slice ticket of change #%d", n, t.Kind.Change))
	case t.Kind.Name == rules.KindOutside:
		report(HintOutsideADP, fmt.Sprintf("#%d is outside ADP", n))
	case t.Status == nil:
		// A finding takes the status away: no writes.
	case t.Kind.Name == rules.KindQuickfix:
		if t.Status.Value == rules.StatusReadyToClose {
			p.Writes = append(p.Writes, closeWrite(n, t.Status.MergedPRs))
		} else {
			p.Reports = append(p.Reports, statusReport(n, t.Status))
		}
	case t.Kind.Name == rules.KindChange:
		closeoutChange(f, n, &p)
	}
	return p
}

func closeWrite(n int, merged []int) Write {
	return Write{Op: OpClose, Issue: n, Reason: model.CloseCompleted, MergedPRs: merged}
}

// closeoutChange adds change ticket n's closes and reports to p.
func closeoutChange(f *model.Facts, n int, p *WritePlan) {
	r := rules.Change(f, n)
	switch r.Status.Value {
	case rules.StatusSpecifying:
		p.Reports = append(p.Reports, Report{Issue: n, Status: r.Status, Code: HintNotDesigned,
			Message: fmt.Sprintf("#%d is Specifying: it has no change folder", n)})
		return
	case rules.StatusDesigning:
		p.Reports = append(p.Reports, Report{Issue: n, Status: r.Status, Code: HintNotDesigned,
			Message: fmt.Sprintf("#%d is Designing: its change folder has no design.md", n)})
		return
	}

	var closing []int
	var missing []string
	for _, s := range r.Slices {
		switch {
		case s.Dropped != nil:
		case s.Ticket == 0:
			missing = append(missing, s.ID)
		case f.Issues[s.Ticket].State == "CLOSED":
		case s.Status.Value == rules.StatusReadyToClose:
			p.Writes = append(p.Writes, closeWrite(s.Ticket, s.Status.MergedPRs))
			closing = append(closing, s.Ticket)
		default:
			p.Reports = append(p.Reports, statusReport(s.Ticket, s.Status))
		}
	}
	if len(missing) > 0 {
		p.Reports = append(p.Reports, Report{Issue: n, Status: r.Status, Code: HintNeedsTickets,
			Message: fmt.Sprintf("#%d Needs tickets: %s %s no ticket", n, strings.Join(missing, ", "), plural(len(missing), "has", "have"))})
	}
	if open := r.Status.OpenPRs; len(open) > 0 {
		p.Reports = append(p.Reports, Report{Issue: n, Status: r.Status, Code: HintInProgress,
			Message: fmt.Sprintf("#%d is named by open %s", n, prList(open))})
	}

	after := withClosed(f, closing, model.CloseCompleted)
	ready, delivered := changeVerdict(after, n)
	switch {
	case ready && delivered:
		p.Writes = append(p.Writes, changeWrites(after, n, p.adrs)...)
		folder, _ := rules.FolderOf(f.Paths, n)
		c := &Criteria{Path: folder.Path + "spec.md"}
		c.Text, c.Found = grammar.AcceptanceCriteria(f.Files[c.Path])
		p.Criteria = c
	case ready:
		p.Reports = append(p.Reports, Report{Issue: n, Status: r.Status, Code: HintNothingDelivered,
			Message: fmt.Sprintf("nothing of #%d was delivered: every slice is dropped or closed as not planned", n)})
	}
}

// statusReport is an open slice or quickfix ticket that isn't Ready to
// close, with its status's hint.
func statusReport(n int, s *rules.Status) Report {
	r := Report{Issue: n, Status: s}
	switch s.Value {
	case rules.StatusInProgress:
		r.Code, r.Message = HintInProgress, fmt.Sprintf("#%d is In progress: open %s", n, prList(s.OpenPRs))
	case rules.StatusBlocked:
		r.Code, r.Message = HintBlocked, fmt.Sprintf("#%d is Blocked by %s", n, strings.Join(s.Blockers, ", "))
	default:
		r.Code, r.Message = HintReadyToStart, fmt.Sprintf("#%d is Ready to start", n)
	}
	return r
}

// withClosed is a copy of f in which the given issues are closed with
// reason: the state the change will be in once they close (#32's design,
// Write commands). f itself is unchanged.
func withClosed(f *model.Facts, closing []int, reason model.CloseReason) *model.Facts {
	c := *f
	c.Issues = make(map[int]*model.Issue, len(f.Issues))
	for n, i := range f.Issues {
		c.Issues[n] = i
	}
	for _, n := range closing {
		i := *f.Issues[n]
		i.State, i.StateReason = "CLOSED", string(reason)
		c.Issues[n] = &i
	}
	return &c
}

// changeVerdict reports whether change n is Ready to close in f, and
// whether any of its slice tickets is closed as completed: the one
// definition of closing a change, for the write plan and the apply check.
func changeVerdict(f *model.Facts, n int) (ready, delivered bool) {
	r := rules.Change(f, n)
	if r.Status == nil || r.Status.Value != rules.StatusReadyToClose {
		return false, false
	}
	for _, s := range r.Slices {
		if s.Ticket != 0 && f.Issues[s.Ticket].StateReason == string(model.CloseCompleted) {
			delivered = true
		}
	}
	return true, delivered
}

// notReady is why change n isn't Ready to close in f.
func notReady(f *model.Facts, n int) string {
	r := rules.Change(f, n)
	if r.Status == nil {
		return fmt.Sprintf("#%d needs attention", n)
	}
	var unfinished []string
	for _, s := range r.Slices {
		switch {
		case s.Dropped != nil:
		case s.Ticket == 0:
			unfinished = append(unfinished, s.ID+" (no ticket)")
		case f.Issues[s.Ticket].State != "CLOSED":
			unfinished = append(unfinished, fmt.Sprintf("%s (#%d)", s.ID, s.Ticket))
		}
	}
	if len(unfinished) > 0 {
		return fmt.Sprintf("#%d wouldn't be Ready to close: %s %s finished", n, strings.Join(unfinished, ", "),
			plural(len(unfinished), "isn't", "aren't"))
	}
	if len(r.Status.OpenPRs) > 0 {
		return fmt.Sprintf("#%d is named by open %s", n, prList(r.Status.OpenPRs))
	}
	return fmt.Sprintf("#%d isn't Ready to close", n)
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// changeWrites closes change n as completed, then posts its closing
// comment, rendered from f, the state once the named tickets close.
func changeWrites(f *model.Facts, n int, adrs []string) []Write {
	return []Write{
		{Op: OpClose, Issue: n, Reason: model.CloseCompleted, Change: true, MergedPRs: rules.MergedPRsNaming(f, n)},
		{Op: OpComment, Issue: n, Body: closingComment(f, n, "adp closeout", model.CloseCompleted, adrs)},
	}
}

// closingComment is change n's closing comment, for people (#32's design,
// Closing comments): which command closed it and how, each slice with its
// ticket and how it finished, any slice ticket whose slice the design
// doesn't define, and the change's ADRs. f is the state once the change's
// tickets close.
func closingComment(f *model.Facts, n int, command string, reason model.CloseReason, adrs []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Closed as *%s* by `%s`.\n\n", reasonText(string(reason)), command)
	listed := map[int]bool{}
	var rows []string
	for _, s := range rules.ChangeSlices(f, n) {
		ticket, finished := "—", "no ticket"
		switch {
		case s.Dropped != nil:
			finished = "dropped"
		case s.Ticket != 0:
			finished = reasonText(f.Issues[s.Ticket].StateReason)
		}
		if s.Ticket != 0 {
			ticket = fmt.Sprintf("#%d", s.Ticket)
			listed[s.Ticket] = true
		}
		rows = append(rows, fmt.Sprintf("| %s: %s | %s | %s |\n", s.ID, s.Title, ticket, finished))
	}
	for _, t := range rules.SliceTickets(f, n) {
		if !listed[t] {
			rows = append(rows, fmt.Sprintf("| %s | #%d | %s |\n", rules.KindOf(f, t).SliceID, t, reasonText(f.Issues[t].StateReason)))
		}
	}
	if len(rows) == 0 {
		b.WriteString("No slices.\n")
	} else {
		b.WriteString("| Slice | Ticket | Finished |\n|---|---|---|\n")
		b.WriteString(strings.Join(rows, ""))
	}
	if len(adrs) > 0 {
		fmt.Fprintf(&b, "\nADRs: %s\n", strings.Join(adrs, ", "))
	}
	return b.String()
}

// reasonText is a close reason for people, such as "not planned"; "open"
// for an issue still open.
func reasonText(r string) string {
	if r == "" {
		return "open"
	}
	return strings.ReplaceAll(strings.ToLower(r), "_", " ")
}

// CheckCloseout checks adp closeout's named writes against its new write
// plan p, worked out from f (#32's design, Write commands). Each named close
// of a slice or quickfix ticket must be one of p's; the named tickets may be
// fewer than p's, which is how deselection reaches the CLI. The change's
// close and comment hold when the change would be Ready to close, with
// something delivered, once the named tickets close. It returns the writes
// to make, with their evidence and the comment rendered for that state, or
// the refusals.
func CheckCloseout(f *model.Facts, p WritePlan, named []Write) ([]Write, []Refusal) {
	var made, change []Write
	var refusals []Refusal
	var closing []int
	for _, w := range named {
		switch {
		case w.Op == OpClose && !w.Change:
			if pw, ok := planned(p, w); ok {
				made = append(made, pw)
				closing = append(closing, w.Issue)
			} else {
				refusals = append(refusals, Refusal{Write: w, Reason: closeoutWhy(p, w.Issue)})
			}
		case w.Op == OpClose || w.Op == OpComment:
			change = append(change, w)
		default:
			refusals = append(refusals, Refusal{Write: w, Reason: "adp closeout doesn't make this write"})
		}
	}
	if len(change) > 0 {
		n := change[0].Issue
		reason := ""
		switch {
		case p.Target == nil || p.Target.Kind.Name != rules.KindChange:
			reason = fmt.Sprintf("#%d isn't a change ticket", n)
		case p.Target.State != "open" || p.Target.Status == nil:
			reason = why(p)
		default:
			after := withClosed(f, closing, model.CloseCompleted)
			switch ready, delivered := changeVerdict(after, n); {
			case !ready:
				reason = notReady(after, n)
			case !delivered:
				reason = fmt.Sprintf("nothing of #%d was delivered: every slice is dropped or closed as not planned", n)
			default:
				for _, w := range changeWrites(after, n, p.adrs) {
					for _, c := range change {
						if c.Same(w) {
							made = append(made, w)
						}
					}
				}
			}
		}
		if reason != "" {
			for _, w := range change {
				refusals = append(refusals, Refusal{Write: w, Reason: reason})
			}
		}
	}
	if len(refusals) > 0 {
		return nil, refusals
	}
	return made, nil
}

// planned is the write plan's close of a slice or quickfix ticket that w
// names, with its evidence.
func planned(p WritePlan, w Write) (Write, bool) {
	for _, pw := range p.Writes {
		if pw.Same(w) && !pw.Change {
			return pw, true
		}
	}
	return Write{}, false
}

// closeoutWhy is why the new write plan doesn't close issue n.
func closeoutWhy(p WritePlan, n int) string {
	for _, r := range p.Reports {
		if r.Issue == n {
			return r.Message
		}
	}
	if len(p.Findings) > 0 || (p.Target != nil && p.Target.Number == n) {
		return why(p)
	}
	return fmt.Sprintf("#%d isn't in the write plan", n)
}
