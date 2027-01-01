package grammar

import (
	"bytes"
	"errors"
	"sort"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// RootProject is the root project's path, the repository root.
const RootProject = "."

// ADR is an ADR file on the default branch (spec §2.6.4).
type ADR struct {
	Path        string // e.g. "libs/x/devdocs/adr/10-use-go.md"
	Dir         string // its devdocs/adr/ directory, with a trailing slash
	ProjectPath string // the path above devdocs/, or RootProject for the root devdocs/adr/
	Name        string // "ADR-<N>-<slug>", or the file name without .md
	Number      int    // <N> for a <N>-<slug>.md file; 0 otherwise
}

// ADRs finds every ADR among a tree's file paths, ordered by path: each
// *.md file other than README.md directly in a devdocs/adr/ directory.
func ADRs(paths []string) []ADR {
	var out []ADR
	for _, p := range paths {
		parts := strings.Split(p, "/")
		n := len(parts)
		if n < 3 || parts[n-3] != Devdocs || parts[n-2] != "adr" {
			continue
		}
		file := parts[n-1]
		base, ok := strings.CutSuffix(file, ".md")
		if !ok || base == "" || file == "README.md" {
			continue
		}
		project := RootProject
		if n > 3 {
			project = strings.Join(parts[:n-3], "/")
		}
		a := ADR{Path: p, Dir: strings.Join(parts[:n-1], "/") + "/", ProjectPath: project, Name: base}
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

// ADRFrontmatter is an ADR's YAML frontmatter: the lines between a first
// line `---` and the next `---`.
type ADRFrontmatter struct {
	Present bool  // the file starts with a `---` line
	Err     error // why it doesn't parse; nil when it does, or isn't there
	// The two keys ADP reads, each nil when absent or when Err isn't nil.
	Status, SupersededBy *ADRField
}

// ADRField is one top-level key's value in ADR frontmatter.
type ADRField struct {
	Line  int    // the key's line in the file
	Value string // the scalar's text; "" for a value that isn't a scalar
	Tag   string // its YAML tag, such as "!!str" or "!!null"
}

// IsString reports whether the value is a string.
func (f *ADRField) IsString() bool { return f != nil && f.Tag == "!!str" }

// ADRFrontmatterOf reads an ADR's frontmatter, for adp check.
func ADRFrontmatterOf(data []byte) ADRFrontmatter {
	data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	rest, ok := bytes.CutPrefix(data, []byte("---\n"))
	if !ok {
		return ADRFrontmatter{}
	}
	fm := ADRFrontmatter{Present: true}
	var front []byte
	switch {
	case bytes.HasPrefix(rest, []byte("---\n")) || bytes.Equal(rest, []byte("---")):
		return fm
	case bytes.Contains(rest, []byte("\n---\n")):
		front = rest[:bytes.Index(rest, []byte("\n---\n"))+1]
	case bytes.HasSuffix(rest, []byte("\n---")):
		front = rest[:len(rest)-3]
	default:
		fm.Err = errors.New("it has no closing `---` line")
		return fm
	}
	// Unmarshaling into a map reports what a Node doesn't, such as a
	// key that appears twice.
	var fields map[string]any
	if err := yaml.Unmarshal(front, &fields); err != nil {
		if strings.Contains(err.Error(), "cannot unmarshal") {
			fm.Err = errors.New("it isn't a mapping of keys to values")
		} else {
			fm.Err = err
		}
		return fm
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(front, &doc); err != nil {
		fm.Err = err
		return fm
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return fm
	}
	m := doc.Content[0].Content
	for i := 0; i+1 < len(m); i += 2 {
		k, v := m[i], m[i+1]
		f := &ADRField{Line: k.Line + 1, Tag: v.ShortTag()}
		if v.Kind == yaml.ScalarNode {
			f.Value = v.Value
		}
		switch k.Value {
		case "status":
			fm.Status = f
		case "superseded_by":
			fm.SupersededBy = f
		}
	}
	return fm
}

// ParseADRFrontmatter reads an ADR's status and superseded_by from its YAML
// frontmatter, for adp list. status is "accepted" or "superseded", or ""
// when there is no frontmatter, it doesn't parse, or it has any other
// status. supersededBy is the value when it is a non-empty string, or "".
func ParseADRFrontmatter(data []byte) (status, supersededBy string) {
	fm := ADRFrontmatterOf(data)
	if fm.Err != nil {
		return "", ""
	}
	if fm.Status.IsString() && (fm.Status.Value == "accepted" || fm.Status.Value == "superseded") {
		status = fm.Status.Value
	}
	if fm.SupersededBy.IsString() {
		supersededBy = fm.SupersededBy.Value
	}
	return status, supersededBy
}
