package grammar

import (
	"bytes"
	"regexp"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// sectionNumber is an optional section number before a heading's name,
// such as "4. " in "4. Acceptance criteria".
var sectionNumber = regexp.MustCompile(`^[0-9]+\.? `)

// AcceptanceCriteria is spec.md's Acceptance criteria section, without its
// heading and with blank lines trimmed from both ends (#32's spec §2.4). The
// section begins at the first top-level level-2 heading whose plain text,
// after an optional section number, is "Acceptance criteria", compared
// case-insensitively, and ends at the next level-1 or level-2 heading or
// the end of the file, as #1's spec §2.6.2 finds the Slices section. ok is
// false when there is no such section.
func AcceptanceCriteria(src []byte) (string, bool) {
	p := &designParser{src: src}
	doc := goldmark.New().Parser().Parse(text.NewReader(src))
	lines := strings.SplitAfter(string(src), "\n")

	var section *ast.Heading
	end := len(lines) // the index of the first line after the section
	for n := doc.FirstChild(); n != nil; n = n.NextSibling() {
		h, ok := n.(*ast.Heading)
		if !ok || h.Level > 2 || p.line(h) == 0 {
			continue
		}
		if section != nil {
			end = p.line(h) - 1
			break
		}
		name := sectionNumber.ReplaceAllString(p.plain(h), "")
		if h.Level == 2 && strings.EqualFold(name, "acceptance criteria") {
			section = h
		}
	}
	if section == nil {
		return "", false
	}

	// The section's text starts after the heading's last line, and after
	// a setext heading's underline.
	start := p.line(section) - 1 + section.Lines().Len()
	if !atx(lines[p.line(section)-1]) {
		start++
	}
	if start > end {
		start = end
	}
	return strings.Trim(strings.Join(lines[start:end], ""), "\n"), true
}

// atx reports whether a heading's first line is an ATX heading's, "## …",
// rather than a setext heading's text.
func atx(line string) bool {
	return bytes.HasPrefix(bytes.TrimLeft([]byte(line), " "), []byte("#"))
}
