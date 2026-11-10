package grammar

import (
	"bytes"
	"sort"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// ADR is an ADR file on the default branch (spec §2.6.4).
type ADR struct {
	Path   string // e.g. "libs/x/docs/adr/10-use-go.md"
	Dir    string // its docs/adr/ directory, with a trailing slash
	Scope  string // the path above docs/, or "" for the root docs/adr/
	Name   string // "ADR-<N>-<slug>", or the file name without .md
	Number int    // <N> for a <N>-<slug>.md file; 0 otherwise
}

// ADRs finds every ADR among a tree's file paths, ordered by path: each
// *.md file other than README.md directly in a docs/adr/ directory.
func ADRs(paths []string) []ADR {
	var out []ADR
	for _, p := range paths {
		parts := strings.Split(p, "/")
		n := len(parts)
		if n < 3 || parts[n-3] != "docs" || parts[n-2] != "adr" {
			continue
		}
		file := parts[n-1]
		base, ok := strings.CutSuffix(file, ".md")
		if !ok || base == "" || file == "README.md" {
			continue
		}
		a := ADR{Path: p, Dir: strings.Join(parts[:n-1], "/") + "/", Scope: strings.Join(parts[:n-3], "/"), Name: base}
		if m := folderRe.FindStringSubmatch(base); m != nil {
			if num, err := strconv.Atoi(m[1]); err == nil {
				a.Number, a.Name = num, "ADR-"+base
			}
		}
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// ParseADRFrontmatter reads an ADR's status and superseded_by from its YAML
// frontmatter: the lines between a first line `---` and the next `---`.
// status is "accepted" or "superseded", or "" when there is no frontmatter,
// it doesn't parse, or it has any other status. supersededBy is the value
// when it is a non-empty string, or "".
func ParseADRFrontmatter(data []byte) (status, supersededBy string) {
	data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	rest, ok := bytes.CutPrefix(data, []byte("---\n"))
	if !ok {
		return "", ""
	}
	var front []byte
	if bytes.HasPrefix(rest, []byte("---\n")) || bytes.Equal(rest, []byte("---")) {
		front = nil
	} else if i := bytes.Index(rest, []byte("\n---\n")); i >= 0 {
		front = rest[:i+1]
	} else if bytes.HasSuffix(rest, []byte("\n---")) {
		front = rest[:len(rest)-3]
	} else {
		return "", ""
	}
	var fields map[string]any
	if err := yaml.Unmarshal(front, &fields); err != nil {
		return "", ""
	}
	if s, ok := fields["status"].(string); ok && (s == "accepted" || s == "superseded") {
		status = s
	}
	if s, ok := fields["superseded_by"].(string); ok {
		supersededBy = s
	}
	return status, supersededBy
}
