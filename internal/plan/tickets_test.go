package plan

import (
	"slices"
	"strings"
	"testing"

	"github.com/smoyerx/adp/internal/model"
)

// ticketsFacts is facts() with the design given and no slice tickets, and a
// render whose anchors match every heading.
func ticketsFacts(design string, anchors ...string) *model.Facts {
	f := facts()
	f.Repo.Host, f.Repo.Owner, f.Repo.Name = "github.com", "acme", "shop"
	f.Files["devdocs/changes/10-pay/design.md"] = []byte(design)
	f.Issues[10].SubIssues = nil
	delete(f.Issues, 11)
	delete(f.Issues, 12)
	f.Render = &model.Render{Anchors: anchors}
	return f
}

func writeStrings(ws []Write) []string {
	var out []string
	for _, w := range ws {
		out = append(out, w.String())
	}
	return out
}

// Creates are ordered so blockers come first, ties in ascending numeric id
// (S2 before S10), each create followed by its edges.
func TestTicketsOrder(t *testing.T) {
	d := "# D\n\n## Slices\n\n" +
		"### S10: Ten\n- **Blocked by:** none\n\n" +
		"### S2: Two\n- **Blocked by:** S3\n\n" +
		"### S3: Three\n- **Blocked by:** none\n\n" +
		"### S1: One\n- **Blocked by:** S2, S10\n"
	p := Tickets(ticketsFacts(d, "d", "slices", "s10-ten", "s2-two", "s3-three", "s1-one"), 10)
	want := []string{
		"create S3's ticket, a sub-issue of #10",
		"create S2's ticket, a sub-issue of #10",
		"mark S2's new ticket as blocked by S3's new ticket",
		"create S10's ticket, a sub-issue of #10",
		"create S1's ticket, a sub-issue of #10",
		"mark S1's new ticket as blocked by S2's new ticket",
		"mark S1's new ticket as blocked by S10's new ticket",
	}
	if got := writeStrings(p.Writes); !slices.Equal(got, want) {
		t.Errorf("writes\n%q\nwant\n%q", got, want)
	}
	if len(p.Warnings) != 0 {
		t.Errorf("warnings %+v", p.Warnings)
	}
}

func TestTicketsBody(t *testing.T) {
	d := "# D\n\n## Slices\n\n### S1: One `x`\n- **Blocked by:** none\n"
	p := Tickets(ticketsFacts(d, "d", "slices", "s1-one-x"), 10)
	w := p.Writes[0]
	want := "ADP-Slice: S1\n\n[Spec](https://github.com/acme/shop/blob/main/devdocs/changes/10-pay/spec.md) · " +
		"[Design, S1](https://github.com/acme/shop/blob/main/devdocs/changes/10-pay/design.md#s1-one-x)"
	if w.Title != "One x" || w.Body != want || w.Parent != 10 || w.Slice != "S1" || w.Label != "" {
		t.Errorf("create %+v\nwant body %q", w, want)
	}
}

// A plain link is never wrong; a guessed anchor could be (#54's spec §2.8).
func TestTicketsPlainLinks(t *testing.T) {
	d := "# D\n\n## Slices\n\n### S1: One\n- **Blocked by:** none\n"
	for name, c := range map[string]struct {
		render *model.Render
		reason string
	}{
		"fetch failed": {&model.Render{Err: "HTTP 404"}, "HTTP 404"},
		"too few":      {&model.Render{Anchors: []string{"d", "slices"}}, "2 heading anchors, but the design has 3 headings"},
		"too many":     {&model.Render{Anchors: []string{"a", "b", "c", "d"}}, "4 heading anchors, but the design has 3 headings"},
	} {
		f := ticketsFacts(d)
		f.Render = c.render
		p := Tickets(f, 10)
		if !strings.HasSuffix(p.Writes[0].Body, "design.md)") {
			t.Errorf("%s: body %q, want a plain design link", name, p.Writes[0].Body)
		}
		if !strings.Contains(p.Writes[0].Body, "[Design, S1]") {
			t.Errorf("%s: the plain link doesn't name the slice: %q", name, p.Writes[0].Body)
		}
		if len(p.Warnings) != 1 || p.Warnings[0].Code != WarningPlainDesignLinks || !strings.Contains(p.Warnings[0].Message, c.reason) {
			t.Errorf("%s: warnings %+v, want plain-design-links naming %q", name, p.Warnings, c.reason)
		}
	}
}

func TestTicketsChecks(t *testing.T) {
	cases := []struct {
		name  string
		given func(*model.Facts)
		n     int
		want  string
	}{
		{"every slice has a ticket", nil, 10, "#10 every-slice-has-ticket"},
		{"slice", nil, 11, "#11 slice-ticket"},
		{"quickfix", nil, 20, "#20 tickets-takes-change"},
		{"outside", nil, 30, "#30 tickets-takes-change"},
		{"closed change", func(f *model.Facts) {
			for _, n := range []int{10, 11, 12} {
				f.Issues[n].State = "CLOSED"
			}
		}, 10, "#10 tickets-closed-change"},
		{"closed slice, closed first", func(f *model.Facts) { f.Issues[11].State = "CLOSED" }, 11, "#11 closed-ticket"},
		{"designing", func(f *model.Facts) { f.Paths, f.Issues[10].SubIssues = f.Paths[:1], nil }, 10, "#10 tickets-not-designed"},
		{"specifying", func(f *model.Facts) { f.Paths, f.Issues[10].SubIssues = nil, nil }, 10, "#10 tickets-not-designed"},
		{"finding", func(f *model.Facts) { f.Issues[12].Body = "ADP-Slice: S1" }, 10, "duplicate-slice-id"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := facts()
			if c.given != nil {
				c.given(f)
			}
			p := Tickets(f, c.n)
			if got := summary(p); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
			if p.Tickets != nil && c.name != "every slice has a ticket" {
				t.Errorf("evidence %+v, want none for an input not taken", p.Tickets)
			}
		})
	}
	p := Tickets(facts(), 10)
	if p.Tickets == nil || len(p.Tickets.Existing) != 2 || p.Tickets.Existing[1] != (ExistingSlice{ID: "S2", Ticket: 12}) {
		t.Errorf("evidence %+v", p.Tickets)
	}
}

func TestCheckTickets(t *testing.T) {
	d := "# D\n\n## Slices\n\n### S1: One\n- **Blocked by:** none\n\n### S2: Two\n- **Blocked by:** S1\n"
	p := Tickets(ticketsFacts(d, "d", "slices", "s1-one", "s2-two"), 10)
	if r := CheckTickets(p, []string{"S2", "S1"}); len(r) != 0 {
		t.Errorf("refused %+v", r)
	}
	r := CheckTickets(p, []string{"S1", "S9"})
	if len(r) != 2 || r[0].Write.Slice != "S9" || !strings.Contains(r[0].Reason, "isn't a slice the write plan creates") ||
		r[1].Write.Slice != "S2" || !strings.Contains(r[1].Reason, "not named") {
		t.Errorf("refusals %+v", r)
	}
}
