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
// spec's rules, and that every relative link in its SKILL.md resolves inside
// the skill. It returns every problem found.
func validate(fsys fs.FS, dir string) []error {
	var errs []error
	bad := func(format string, a ...any) { errs = append(errs, fmt.Errorf(format, a...)) }
	data, err := fs.ReadFile(fsys, path.Join(dir, "SKILL.md"))
	if err != nil {
		return []error{err}
	}
	fm, body, err := frontmatter(data)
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
	for _, link := range links(body) {
		u, err := url.Parse(link)
		if err != nil || u.Scheme != "" || u.Host != "" || u.Path == "" {
			continue // a URL, or an anchor in the same file
		}
		p := path.Clean(u.Path)
		if path.IsAbs(p) || p == ".." || strings.HasPrefix(p, "../") {
			bad("link %q points outside the skill", link)
			continue
		}
		if _, err := fs.Stat(fsys, path.Join(dir, p)); err != nil {
			bad("link %q doesn't resolve inside the skill", link)
		}
	}
	return errs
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
