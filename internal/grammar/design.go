package grammar

import (
	"bytes"
	"fmt"
	"sort"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// Slice is one slice in a design's Slices section (spec §2.6.2).
type Slice struct {
	ID        string   // "S<n>"
	Title     string   // the heading's plain text after the first colon
	Line      int      // the heading's line, from 1
	BlockedBy []string // ids, in the order listed; empty for none
	Dropped   *string  // the reason, when the slice is marked Dropped:
	// Heading is the heading's position, from 0, among every heading in
	// the document, for matching it to GitHub's render (#54's design).
	Heading int
}

// Design is what a design.md's Slices section defines.
type Design struct {
	Slices []Slice
	// Headings is how many headings the document has, at any level and in
	// any block, such as a list item or a blockquote.
	Headings int
}

// Problem is one way a design.md departs from the slice format. Line is 0
// for a problem with the whole file, such as having no Slices section.
type Problem struct {
	Line    int
	Message string
}

// ParseDesign reads design.md's slices, as spec §2.6.2 defines them. The
// design fits the slice format only if there are no problems; problems are
// ordered by line.
func ParseDesign(src []byte) (Design, []Problem) {
	p := &designParser{src: src, headings: map[ast.Node]int{}}
	doc := goldmark.New().Parser().Parse(text.NewReader(src))
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if _, ok := n.(*ast.Heading); ok && entering {
			p.headings[n] = len(p.headings)
		}
		return ast.WalkContinue, nil
	})
	p.parse(doc)
	sort.SliceStable(p.problems, func(i, j int) bool { return p.problems[i].Line < p.problems[j].Line })
	return Design{Slices: p.slices, Headings: len(p.headings)}, p.problems
}

type designParser struct {
	src      []byte
	slices   []Slice
	problems []Problem
	headings map[ast.Node]int // each heading's position in the document
}

func (p *designParser) problem(line int, format string, args ...any) {
	p.problems = append(p.problems, Problem{Line: line, Message: fmt.Sprintf(format, args...)})
}

func (p *designParser) parse(doc ast.Node) {
	// The Slices section: the one top-level level-2 heading named Slices.
	var section ast.Node
	for n := doc.FirstChild(); n != nil; n = n.NextSibling() {
		if h, ok := n.(*ast.Heading); ok && h.Level == 2 && strings.EqualFold(p.plain(h), "slices") {
			if section != nil {
				p.problem(p.line(h), "more than one Slices section; the first is at line %d", p.line(section))
				return
			}
			section = h
		}
	}
	if section == nil {
		p.problem(0, "no Slices section: a level-2 heading named Slices")
		return
	}

	// Slices: the level-3 headings in the section, each with its blocks.
	type raw struct {
		heading *ast.Heading
		blocks  []ast.Node
	}
	var raws []*raw
	for n := section.NextSibling(); n != nil; n = n.NextSibling() {
		h, isHeading := n.(*ast.Heading)
		if isHeading && h.Level <= 2 {
			break
		}
		switch {
		case isHeading && h.Level == 3:
			raws = append(raws, &raw{heading: h})
		case len(raws) > 0:
			r := raws[len(raws)-1]
			r.blocks = append(r.blocks, n)
		}
	}
	if len(raws) == 0 {
		p.problem(p.line(section), "the Slices section has no slices: level-3 headings `S<n>: <title>`")
		return
	}

	defined := map[string]int{} // id → heading line
	type pending struct {
		slice   int // index in p.slices
		line    int // the Blocked by: item's line
		entries []string
	}
	var edges []pending
	for _, r := range raws {
		line := p.line(r.heading)
		head := p.plain(r.heading)
		before, title, ok := strings.Cut(head, ":")
		if !ok {
			p.problem(line, "slice heading %q has no colon after its id", head)
			continue
		}
		before, title = strings.TrimSpace(before), strings.TrimSpace(title)
		id, ok := ParseSliceID(before)
		if !ok {
			p.problem(line, "%q isn't a slice id: S followed by a positive integer with no leading zeros", before)
			continue
		}
		if title == "" {
			p.problem(line, "slice %s has no title", id)
		}
		if first, dup := defined[id]; dup {
			p.problem(line, "%s is defined more than once; first at line %d", id, first)
			continue
		}
		defined[id] = line

		s := Slice{ID: id, Title: title, Line: line, BlockedBy: []string{}, Heading: p.headings[r.heading]}
		var blocked []pending
		var dropped int
		for _, b := range r.blocks {
			list, ok := b.(*ast.List)
			if !ok {
				continue
			}
			for item := list.FirstChild(); item != nil; item = item.NextSibling() {
				first := item.FirstChild()
				if first == nil {
					continue
				}
				if _, ok := first.(*ast.Paragraph); !ok {
					if _, ok := first.(*ast.TextBlock); !ok {
						continue
					}
				}
				key, value, ok := strings.Cut(p.plain(first), ":")
				if !ok {
					continue
				}
				itemLine := p.line(first)
				switch strings.ToLower(strings.TrimSpace(key)) {
				case "blocked by":
					blocked = append(blocked, pending{line: itemLine, entries: splitEntries(value)})
					if len(blocked) == 2 {
						p.problem(itemLine, "%s has more than one Blocked by:", id)
					}
				case "dropped":
					dropped++
					reason := strings.TrimSpace(value)
					switch {
					case dropped == 2:
						p.problem(itemLine, "%s has more than one Dropped:", id)
					case dropped == 1 && reason == "":
						p.problem(itemLine, "%s's Dropped: has no reason", id)
					case dropped == 1:
						s.Dropped = &reason
					}
				}
			}
		}
		switch len(blocked) {
		case 0:
			p.problem(line, "%s has no Blocked by: item", id)
		case 1:
			blocked[0].slice = len(p.slices)
			edges = append(edges, blocked[0])
		}
		p.slices = append(p.slices, s)
	}

	// Blocked by: values, now that every id is known.
	for _, e := range edges {
		s := &p.slices[e.slice]
		if len(e.entries) == 1 && strings.EqualFold(e.entries[0], "none") {
			continue
		}
		if len(e.entries) == 1 && e.entries[0] == "" {
			p.problem(e.line, "%s's Blocked by: is empty; write none if nothing blocks it", s.ID)
			continue
		}
		seen := map[string]bool{}
		for _, entry := range e.entries {
			if entry == "" {
				p.problem(e.line, "%s's Blocked by: has an empty entry", s.ID)
				continue
			}
			if strings.EqualFold(entry, "none") {
				p.problem(e.line, "%s's Blocked by: none can't be combined with slice ids", s.ID)
				continue
			}
			id, ok := ParseSliceID(entry)
			switch {
			case !ok:
				p.problem(e.line, "%s's Blocked by: %q isn't a slice id", s.ID, entry)
			case id == s.ID:
				p.problem(e.line, "%s can't be blocked by itself", s.ID)
			case defined[id] == 0:
				p.problem(e.line, "%s's Blocked by: %s isn't a slice in this design", s.ID, id)
			case seen[id]:
				p.problem(e.line, "%s's Blocked by: %s is listed twice", s.ID, id)
			default:
				seen[id] = true
				s.BlockedBy = append(s.BlockedBy, id)
			}
		}
	}
	p.findCycles()
}

// splitEntries splits a Blocked by: value on commas, trimming each entry.
func splitEntries(value string) []string {
	parts := strings.Split(value, ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

// findCycles reports each cycle among the valid Blocked by: edges once, at
// the line of its first slice in document order.
func (p *designParser) findCycles() {
	index := map[string]int{}
	for i, s := range p.slices {
		index[s.ID] = i
	}
	const (
		unvisited = iota
		active
		done
	)
	state := make([]int, len(p.slices))
	var stack []int
	var visit func(i int)
	visit = func(i int) {
		state[i] = active
		stack = append(stack, i)
		for _, id := range p.slices[i].BlockedBy {
			j := index[id]
			switch state[j] {
			case unvisited:
				visit(j)
			case active:
				start := 0
				for k, v := range stack {
					if v == j {
						start = k
					}
				}
				var ids []string
				for _, v := range stack[start:] {
					ids = append(ids, p.slices[v].ID)
				}
				ids = append(ids, p.slices[j].ID)
				p.problem(p.slices[j].Line, "Blocked by: forms a cycle: %s", strings.Join(ids, " → "))
			}
		}
		stack = stack[:len(stack)-1]
		state[i] = done
	}
	for i := range p.slices {
		if state[i] == unvisited {
			visit(i)
		}
	}
}

// line is the 1-based line of a block's first line of text.
func (p *designParser) line(n ast.Node) int {
	lines := n.Lines()
	if lines.Len() == 0 {
		return 0
	}
	return bytes.Count(p.src[:lines.At(0).Start], []byte("\n")) + 1
}

// plain is a block's inline content with markup removed and runs of
// whitespace collapsed to one space (spec §2.6.2, rule 2).
func (p *designParser) plain(n ast.Node) string {
	var b strings.Builder
	var walk func(n ast.Node)
	walk = func(n ast.Node) {
		for c := n.FirstChild(); c != nil; c = c.NextSibling() {
			switch c := c.(type) {
			case *ast.Text:
				b.Write(c.Segment.Value(p.src))
				if c.SoftLineBreak() || c.HardLineBreak() {
					b.WriteByte(' ')
				}
			case *ast.String:
				b.Write(c.Value)
			case *ast.AutoLink:
				b.Write(c.Label(p.src))
			case *ast.RawHTML:
			default:
				walk(c)
			}
		}
	}
	walk(n)
	return strings.Join(strings.Fields(b.String()), " ")
}
