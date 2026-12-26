package plan

import (
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/smoyerx/adp/internal/grammar"
	"github.com/smoyerx/adp/internal/model"
	"github.com/smoyerx/adp/internal/rules"
)

// ExistingSlice is a slice that already has its slice ticket.
type ExistingSlice struct {
	ID     string
	Ticket int
}

// TicketsEvidence is adp tickets' evidence when it takes its input: the
// slices that already have tickets, and the dropped slices (#54's spec
// §2.8).
type TicketsEvidence struct {
	Existing []ExistingSlice
	Dropped  []string
}

// Tickets is adp tickets' write plan for issue n (#54's spec §2.8, design:
// adp tickets). It takes an open change ticket with a status other than
// Specifying or Designing: for each slice that isn't dropped and has no
// ticket, a create, straight after which come its block writes, one per
// blocker that isn't dropped. Blockers are created first, ties in
// ascending id. Any other input gives a report, except a change that a
// finding takes the status from, which gives only its findings. The
// evidence is nil when the input isn't taken. When the write plan creates
// a ticket, f.Render must be read: its anchors give each design link's
// fragment.
func Tickets(f *model.Facts, n int) WritePlan {
	p := WritePlan{Commit: f.Repo.HeadOID, Writes: []Write{}, Reports: []Report{}, Findings: []rules.Finding{}, Warnings: []Warning{}}
	t, findings := target(f, n)
	p.Target, p.Findings = t, findings
	report := func(code, msg string) {
		p.Reports = append(p.Reports, Report{Issue: n, Status: t.Status, Code: code, Message: msg})
	}
	switch {
	case t.Kind.Name == rules.KindNone:
		return p
	case t.State == "closed" && t.Kind.Name == rules.KindChange:
		report(HintTicketsClosedChange, fmt.Sprintf("#%d is closed", n))
		return p
	case t.State == "closed":
		report(HintClosedTicket, fmt.Sprintf("#%d is closed", n))
		return p
	case t.Kind.Name == rules.KindSlice:
		report(HintSliceTicket, fmt.Sprintf("#%d is a slice ticket of change #%d", n, t.Kind.Change))
		return p
	case t.Kind.Name != rules.KindChange:
		report(HintTicketsTakesChange, fmt.Sprintf("#%d is %s", n, kindText(t.Kind.Name)))
		return p
	case t.Status == nil:
		return p // a finding takes the change's status away: no writes
	case t.Status.Value == rules.StatusSpecifying || t.Status.Value == rules.StatusDesigning:
		report(HintTicketsNotDesigned, fmt.Sprintf("#%d is %s: its design hasn't merged", n, statusName(t.Status.Value)))
		return p
	}

	c := rules.Change(f, n)
	ev := &TicketsEvidence{Existing: []ExistingSlice{}, Dropped: []string{}}
	p.Tickets = ev
	tickets := map[string]int{}
	dropped := map[string]bool{}
	var create []grammar.Slice
	for _, s := range c.Slices {
		switch {
		case s.Dropped != nil:
			dropped[s.ID] = true
			ev.Dropped = append(ev.Dropped, s.ID)
		case s.Ticket != 0:
			tickets[s.ID] = s.Ticket
			ev.Existing = append(ev.Existing, ExistingSlice{ID: s.ID, Ticket: s.Ticket})
		default:
			create = append(create, s.Slice)
		}
	}
	if len(create) == 0 {
		report(HintEverySliceHasTicket, fmt.Sprintf("every slice of #%d that isn't dropped has a ticket", n))
		return p
	}

	design, _ := grammar.ParseDesign(f.Files[rules.DesignPath(f.Paths, n)])
	anchors, why := matchRender(f.Render, design.Headings)
	if why != "" {
		p.Warnings = append(p.Warnings, Warning{Code: WarningPlainDesignLinks,
			Message: "the design links have no anchor: " + why, Assignees: []string{}, PRs: []int{}})
	}
	base := fileURL(f.Repo, c.Folder)
	for _, s := range topoOrder(create) {
		link := base + "design.md"
		if anchors != nil {
			link += "#" + anchors[s.Heading]
		}
		body := fmt.Sprintf("ADP-Slice: %s\n\n[Spec](%sspec.md) · [Design, %s](%s)", s.ID, base, s.ID, link)
		p.Writes = append(p.Writes, Write{Op: OpCreate, Parent: n, Slice: s.ID, Title: s.Title, Body: body})
		for _, b := range s.BlockedBy {
			if !dropped[b] {
				p.Writes = append(p.Writes, Write{Op: OpBlock, Slice: s.ID, Blocker: tickets[b], BlockerSlice: b})
			}
		}
	}
	return p
}

// matchRender is the render's anchors when they match the design's
// headings one for one, by position; otherwise nil, and why.
func matchRender(r *model.Render, headings int) ([]string, string) {
	switch {
	case r == nil:
		return nil, "GitHub's render of design.md wasn't read"
	case r.Err != "":
		return nil, "couldn't read GitHub's render of design.md: " + r.Err
	case len(r.Anchors) != headings:
		return nil, fmt.Sprintf("GitHub's render of design.md has %d heading anchors, but the design has %d headings", len(r.Anchors), headings)
	}
	return r.Anchors, ""
}

// fileURL is the URL of folder on the default branch, on the repository's
// host, with a trailing slash.
func fileURL(repo model.Repo, folder string) string {
	segments := strings.Split(strings.TrimSuffix(folder, "/"), "/")
	for i, s := range segments {
		segments[i] = url.PathEscape(s)
	}
	return fmt.Sprintf("https://%s/%s/%s/blob/%s/%s/", repo.Host, repo.Owner, repo.Name,
		url.PathEscape(repo.DefaultBranch), strings.Join(segments, "/"))
}

// topoOrder orders slices so each comes after the slices among them that
// block it, ties in ascending numeric id. The design has no cycles: a
// cycle is a finding.
func topoOrder(slices_ []grammar.Slice) []grammar.Slice {
	num := func(id string) int { v, _ := strconv.Atoi(id[1:]); return v }
	pending := map[string]bool{}
	for _, s := range slices_ {
		pending[s.ID] = true
	}
	rest := slices.Clone(slices_)
	slices.SortFunc(rest, func(a, b grammar.Slice) int { return num(a.ID) - num(b.ID) })
	var out []grammar.Slice
	for len(rest) > 0 {
		i := slices.IndexFunc(rest, func(s grammar.Slice) bool {
			return !slices.ContainsFunc(s.BlockedBy, func(b string) bool { return pending[b] })
		})
		if i < 0 {
			i = 0 // unreachable: a cycle is a finding
		}
		out = append(out, rest[i])
		delete(pending, rest[i].ID)
		rest = slices.Delete(rest, i, i+1)
	}
	return out
}

// statusName is a status for people, such as "Designing".
func statusName(v rules.StatusValue) string {
	s := strings.ReplaceAll(string(v), "_", " ")
	return strings.ToUpper(s[:1]) + s[1:]
}

// CheckTickets checks the slices an adp tickets apply run names against its
// new write plan: they hold only when they are exactly the slices whose
// tickets it creates (#54's spec §2.8).
func CheckTickets(p WritePlan, named []string) []Refusal {
	var out []Refusal
	creates := map[string]bool{}
	for _, w := range p.Writes {
		if w.Op == OpCreate {
			creates[w.Slice] = true
		}
	}
	parent := 0
	if p.Target != nil {
		parent = p.Target.Number
	}
	for _, id := range named {
		if !creates[id] {
			reason := fmt.Sprintf("%s isn't a slice the write plan creates a ticket for", id)
			if len(p.Writes) == 0 {
				reason += ": " + why(p)
			}
			out = append(out, Refusal{Write: Write{Op: OpCreate, Parent: parent, Slice: id}, Reason: reason})
		}
	}
	for _, w := range p.Writes {
		if w.Op == OpCreate && !slices.Contains(named, w.Slice) {
			out = append(out, Refusal{Write: w, Reason: "the write plan makes this write, but it was not named"})
		}
	}
	return out
}
