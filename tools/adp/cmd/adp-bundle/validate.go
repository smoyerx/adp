package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
	"go.yaml.in/yaml/v3"
)

// The Agent Skills spec's frontmatter fields.
var specFields = map[string]bool{
	"name": true, "description": true, "license": true,
	"compatibility": true, "metadata": true, "allowed-tools": true,
}

var skillName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// validate checks the skill in fsys's directory dir against the Agent Skills
// spec's rules, and checks every Markdown file in it, SKILL.md and its
// references alike, with checkLinks. It returns every problem found.
func validate(fsys fs.FS, dir string) []error {
	var errs []error
	bad := func(format string, a ...any) { errs = append(errs, fmt.Errorf(format, a...)) }
	data, err := fs.ReadFile(fsys, path.Join(dir, "SKILL.md"))
	if err != nil {
		return []error{err}
	}
	fm, _, err := frontmatter(data)
	if err != nil {
		return []error{err}
	}
	var unknown []string
	for k := range fm {
		if !specFields[k] {
			unknown = append(unknown, k)
		}
	}
	sort.Strings(unknown)
	for _, k := range unknown {
		bad("frontmatter field %q isn't in the Agent Skills spec", k)
	}
	name, _ := fm["name"].(string)
	switch {
	case len(name) < 1 || len(name) > 64 || !skillName.MatchString(name):
		bad("name %q must be 1-64 lowercase letters, digits and single hyphens, with no hyphen first or last", name)
	case name != dir:
		bad("name %q isn't its directory's name, %q", name, dir)
	}
	desc, _ := fm["description"].(string)
	if n := utf8.RuneCountInString(strings.TrimSpace(desc)); n < 1 || n > 1024 {
		bad("description must be 1-1024 characters, is %d", n)
	}
	if c, ok := fm["compatibility"]; ok {
		if s, _ := c.(string); s == "" || utf8.RuneCountInString(s) > 500 {
			bad("compatibility must be 1-500 characters")
		}
	}
	if m, ok := fm["metadata"]; ok {
		meta, ok := m.(map[string]any)
		if !ok {
			bad("metadata must map keys to strings")
		}
		for k, v := range meta {
			if _, ok := v.(string); !ok {
				bad("metadata.%s must be a string", k)
			}
		}
	}
	errs = append(errs, checkLinks(fsys, dir)...)
	return errs
}

// proseCitation is a step or section of another file cited by its number,
// such as "`branches.md` section 2" or "[adr.md](adr.md), steps 1 to 7".
// Within one file, numbers are fine; across files, a renumber would silently
// point an agent at the wrong step, so the citation must be a heading link.
var proseCitation = regexp.MustCompile("\\.md`?\\)?,? (its )?(steps?|sections?) [0-9]")

// checkLinks checks every Markdown file in the skill's directory dir: each
// relative link resolves to a file inside the skill, each #fragment names a
// heading of its target (the same file when the link has no path), and no
// step or section of another file is cited by number in prose.
func checkLinks(fsys fs.FS, dir string) []error {
	var errs []error
	anchors := map[string]map[string]bool{}
	headings := func(p string) (map[string]bool, error) {
		if a, ok := anchors[p]; ok {
			return a, nil
		}
		data, err := fs.ReadFile(fsys, p)
		if err != nil {
			return nil, err
		}
		a := headingAnchors(data)
		anchors[p] = a
		return a, nil
	}
	err := fs.WalkDir(fsys, dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".md") {
			return err
		}
		rel := strings.TrimPrefix(p, dir+"/")
		bad := func(format string, a ...any) {
			errs = append(errs, fmt.Errorf("%s: %s", rel, fmt.Sprintf(format, a...)))
		}
		data, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		body := data
		if rel == "SKILL.md" {
			if _, b, err := frontmatter(data); err == nil {
				body = []byte(b)
			}
		}
		for _, m := range proseCitation.FindAll(body, -1) {
			bad("%q cites another file's step or section by number; link to its heading instead", m)
		}
		for _, link := range links(string(body)) {
			u, err := url.Parse(link)
			if err != nil || u.Scheme != "" || u.Host != "" {
				continue // a URL
			}
			target := p
			if u.Path != "" {
				t := path.Join(path.Dir(rel), u.Path)
				if path.IsAbs(u.Path) || t == ".." || strings.HasPrefix(t, "../") {
					bad("link %q points outside the skill", link)
					continue
				}
				target = path.Join(dir, t)
				if _, err := fs.Stat(fsys, target); err != nil {
					bad("link %q doesn't resolve inside the skill", link)
					continue
				}
			}
			if u.Fragment == "" || !strings.HasSuffix(target, ".md") {
				continue
			}
			a, err := headings(target)
			if err != nil {
				return err
			}
			if !a[u.Fragment] {
				bad("link %q names no heading in %s", link, strings.TrimPrefix(target, dir+"/"))
			}
		}
		return nil
	})
	if err != nil {
		errs = append(errs, err)
	}
	return errs
}

// headingAnchors returns the anchor of every heading in a Markdown file, as
// GitHub makes them: the heading's text lowercased, with everything but
// letters, digits, spaces, hyphens and underscores dropped, spaces turned into
// hyphens, and -1, -2 and so on added to repeats. Headings in code blocks
// don't count.
func headingAnchors(data []byte) map[string]bool {
	out := map[string]bool{}
	seen := map[string]int{}
	doc := goldmark.New().Parser().Parse(text.NewReader(data))
	ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		h, ok := n.(*ast.Heading)
		if !entering || !ok {
			return ast.WalkContinue, nil
		}
		var b strings.Builder
		for _, r := range strings.ToLower(inlineText(h, data)) {
			switch {
			case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_':
				b.WriteRune(r)
			case r == ' ':
				b.WriteRune('-')
			}
		}
		id := b.String()
		if k := seen[id]; k > 0 {
			out[fmt.Sprintf("%s-%d", id, k)] = true
		} else {
			out[id] = true
		}
		seen[id]++
		return ast.WalkSkipChildren, nil
	})
	return out
}

// inlineText returns the text of n's inline content, code spans included.
func inlineText(n ast.Node, src []byte) string {
	var b strings.Builder
	ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if t, ok := c.(*ast.Text); entering && ok {
			b.Write(t.Segment.Value(src))
			if t.SoftLineBreak() {
				b.WriteByte(' ')
			}
		}
		return ast.WalkContinue, nil
	})
	return b.String()
}

// frontmatter splits a SKILL.md into its YAML frontmatter and its body.
func frontmatter(data []byte) (map[string]any, string, error) {
	rest, ok := bytes.CutPrefix(data, []byte("---\n"))
	if !ok {
		return nil, "", errors.New("SKILL.md must start with YAML frontmatter between --- lines")
	}
	head, body, ok := bytes.Cut(rest, []byte("\n---\n"))
	if !ok {
		return nil, "", errors.New("SKILL.md's frontmatter has no closing --- line")
	}
	var fm map[string]any
	if err := yaml.Unmarshal(head, &fm); err != nil {
		return nil, "", fmt.Errorf("SKILL.md's frontmatter: %w", err)
	}
	if fm == nil {
		fm = map[string]any{}
	}
	return fm, string(body), nil
}

// links returns the destination of every link and image in a Markdown body.
func links(body string) []string {
	src := []byte(body)
	var out []string
	ast.Walk(goldmark.New().Parser().Parse(text.NewReader(src)), func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			switch n := n.(type) {
			case *ast.Link:
				out = append(out, string(n.Destination))
			case *ast.Image:
				out = append(out, string(n.Destination))
			}
		}
		return ast.WalkContinue, nil
	})
	return out
}

func joinErrs(errs []error) error {
	msgs := make([]string, len(errs))
	for i, e := range errs {
		msgs[i] = e.Error()
	}
	return errors.New(strings.Join(msgs, "; "))
}
