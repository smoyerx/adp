// Package grammar parses ADP's formats exactly as spec §2.6 defines them:
// metadata lines, change-folder paths and issue numbers.
package grammar

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// LineStatus says what a body holds for one metadata key.
type LineStatus int

const (
	LineMissing  LineStatus = iota // no line starts with the key
	LineValid                      // exactly one line, with a valid value
	LineInvalid                    // exactly one line, with an invalid value
	LineMultiple                   // more than one line, valid or not
)

func (s LineStatus) String() string {
	return [...]string{"missing", "valid", "invalid", "multiple"}[s]
}

// SliceLine is what an issue body's ADP-Slice: lines give.
type SliceLine struct {
	Status LineStatus
	ID     string // "S<n>", set only when Status is LineValid
}

var (
	positiveInt = `[1-9][0-9]*`
	sliceIDRe   = regexp.MustCompile(`^[Ss](` + positiveInt + `)$`)
	numberRe    = regexp.MustCompile(`^#?(` + positiveInt + `)$`)
	folderRe    = regexp.MustCompile(`^(` + positiveInt + `)-.+$`)
)

// keyValues returns the value of every line in body that starts with key
// (spec §2.6.1, rules 1–3).
func keyValues(body, key string) []string {
	var values []string
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSuffix(line, "\r")
		line = strings.Trim(line, " \t")
		if len(line) >= len(key) && strings.EqualFold(line[:len(key)], key) {
			values = append(values, strings.Trim(line[len(key):], " \t"))
		}
	}
	return values
}

// ParseSliceLine reads an issue body's ADP-Slice: line.
func ParseSliceLine(body string) SliceLine {
	values := keyValues(body, "ADP-Slice:")
	switch len(values) {
	case 0:
		return SliceLine{Status: LineMissing}
	case 1:
		if id, ok := ParseSliceID(values[0]); ok {
			return SliceLine{Status: LineValid, ID: id}
		}
		return SliceLine{Status: LineInvalid}
	default:
		return SliceLine{Status: LineMultiple}
	}
}

// ParseSliceID reads a slice id, `S` or `s` and a positive integer with no
// leading zeros, and returns it as `S<n>`.
func ParseSliceID(s string) (string, bool) {
	m := sliceIDRe.FindStringSubmatch(s)
	if m == nil {
		return "", false
	}
	return "S" + m[1], true
}

// ParseIssueNumber reads an issue number, with or without a leading `#`.
func ParseIssueNumber(s string) (int, bool) {
	m := numberRe.FindStringSubmatch(s)
	if m == nil {
		return 0, false
	}
	n, err := strconv.Atoi(m[1])
	return n, err == nil
}

// ChangeFolder is a change folder on the default branch (spec §2.6.3).
type ChangeFolder struct {
	Path      string // with a trailing slash, e.g. "docs/changes/10-pay/"
	Number    int
	HasSpec   bool
	HasDesign bool
}

// ChangeFolders finds every change folder among a tree's file paths, ordered
// by path. A folder exists when some file lies under it.
func ChangeFolders(paths []string) []ChangeFolder {
	folders := map[string]*ChangeFolder{}
	for _, p := range paths {
		parts := strings.Split(p, "/")
		// parts[i], parts[i+1], parts[i+2] = docs, changes, <N>-<slug>, and
		// at least one more component below the folder.
		for i := 0; i+3 < len(parts); i++ {
			if parts[i] != "docs" || parts[i+1] != "changes" {
				continue
			}
			m := folderRe.FindStringSubmatch(parts[i+2])
			if m == nil {
				continue
			}
			n, err := strconv.Atoi(m[1])
			if err != nil {
				continue
			}
			path := strings.Join(parts[:i+3], "/") + "/"
			f := folders[path]
			if f == nil {
				f = &ChangeFolder{Path: path, Number: n}
				folders[path] = f
			}
			if i+4 == len(parts) {
				switch parts[i+3] {
				case "spec.md":
					f.HasSpec = true
				case "design.md":
					f.HasDesign = true
				}
			}
		}
	}
	out := make([]ChangeFolder, 0, len(folders))
	for _, f := range folders {
		out = append(out, *f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}
