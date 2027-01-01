package main

import (
	"bytes"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/smoyerx/adp/internal/bundle"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// nonCodes are words the skills and references cite in code spans that look
// like codes but aren't: example slugs and branch kinds. checkCodes fails on
// an entry no span uses, and on one that is a code.
var nonCodes = []string{
	"card-refunds",                 // the glossary's example slug
	"idempotency-via-request-hash", // adr.md's example slug
	"skill-version",                // building.md's example branch kind
}

// codeLike is a code span that cites a code, such as `spec-merged`.
var codeLike = regexp.MustCompile(`^[a-z]+(-[a-z]+)+$`)

// checkCodes checks every Markdown file of the bundle's source, once each:
// every SKILL.md and other file under skills/, the shared references/ and
// devdocs/glossary.md. A code span that looks like a code must be one of codes,
// a skill's name, or in nonCodes; and each entry of nonCodes must be used, and
// not be a code (#123's spec §2.3).
func checkCodes(src fs.FS, codes, nonCodes []string) []error {
	var errs []error
	skills := map[string]bool{}
	entries, err := fs.ReadDir(src, "skills")
	if err != nil {
		return []error{err}
	}
	for _, e := range entries {
		if e.IsDir() {
			skills[e.Name()] = true
		}
	}
	var files []string
	for _, root := range []string{"skills", "references"} {
		err := fs.WalkDir(src, root, func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.HasSuffix(p, ".md") {
				files = append(files, p)
			}
			return err
		})
		if err != nil {
			return []error{err}
		}
	}
	files = append(files, "devdocs/glossary.md")
	used := map[string]bool{}
	for _, p := range files {
		data, err := fs.ReadFile(src, p)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		for _, s := range codeSpans(data, path.Base(p) == "SKILL.md") {
			switch {
			case !codeLike.MatchString(s.text) || skills[s.text]:
			case slices.Contains(nonCodes, s.text):
				used[s.text] = true
			case !slices.Contains(codes, s.text):
				errs = append(errs, fmt.Errorf("%s:%d: `%s` isn't a code the CLI gives. Fix it, or if it isn't a code, add it to adp-bundle's non-code list", p, s.line, s.text))
			}
		}
	}
	for _, w := range nonCodes {
		switch {
		case slices.Contains(codes, w):
			errs = append(errs, fmt.Errorf("adp-bundle's non-code list has `%s`, which is a code the CLI gives. Remove it from the list", w))
		case !used[w]:
			errs = append(errs, fmt.Errorf("adp-bundle's non-code list has `%s`, which no skill or reference uses. Remove it from the list", w))
		}
	}
	return errs
}

type codeSpan struct {
	text string
	line int
}

// codeSpans returns every inline code span in a Markdown file, with its line
// counted from the top of the file. A SKILL.md's frontmatter isn't parsed.
// Spans in fenced code blocks aren't code spans.
func codeSpans(data []byte, skill bool) []codeSpan {
	body := data
	if skill {
		if _, b, err := bundle.Frontmatter(data); err == nil {
			body = []byte(b)
		}
	}
	offset := len(data) - len(body)
	var out []codeSpan
	doc := goldmark.New().Parser().Parse(text.NewReader(body))
	ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		c, ok := n.(*ast.CodeSpan)
		if !entering || !ok {
			return ast.WalkContinue, nil
		}
		var b strings.Builder
		start := -1
		for t := c.FirstChild(); t != nil; t = t.NextSibling() {
			if t, ok := t.(*ast.Text); ok {
				if start < 0 {
					start = t.Segment.Start
				}
				b.Write(t.Segment.Value(body))
			}
		}
		if start >= 0 {
			line := bytes.Count(data[:offset+start], []byte("\n")) + 1
			out = append(out, codeSpan{b.String(), line})
		}
		return ast.WalkSkipChildren, nil
	})
	return out
}
