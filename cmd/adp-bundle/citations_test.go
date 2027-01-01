package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/smoyerx/adp"
	"github.com/smoyerx/adp/internal/bundle"
)

// root is the repository's root, from this package's directory.
const root = "../.."

// citationPattern matches a citation of one of ADP's own artifacts, which
// someone with only a release doesn't have: its documents, a section sign, a
// spec or design by its issue, or one of names, the repository's ADRs and
// change folders. A generic example, such as #10, doesn't match.
func citationPattern(names []string) *regexp.Regexp {
	// A comment can wrap between "#3's" and "spec".
	alts := []string{`\badp\.md\b`, `\bdocs/install\.md\b`, `§`, `#\d+['’]s[\s#]+(?:spec|design)\b`}
	for _, n := range names {
		alts = append(alts, `\b`+regexp.QuoteMeta(n)+`\b`)
	}
	return regexp.MustCompile(strings.Join(alts, "|"))
}

// artifactNames lists this repository's ADRs, without .md, and its change
// folders.
func artifactNames(t *testing.T) []string {
	t.Helper()
	var names []string
	for _, dir := range []string{"devdocs/adr", "devdocs/changes"} {
		entries, err := os.ReadDir(filepath.Join(root, dir))
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) == 0 {
			t.Fatalf("%s is empty", dir)
		}
		for _, e := range entries {
			names = append(names, strings.TrimSuffix(e.Name(), ".md"))
		}
	}
	return names
}

// shown is a piece of text a release shows, and where its source is.
type shown struct {
	file string
	line int // the line the text starts on
	text string
}

// citations gives each citation in s, as "<file>:<line>: cites ...". For a
// string with escapes, the line is where the string starts, or later.
func citations(re *regexp.Regexp, s shown) []string {
	var out []string
	for _, m := range re.FindAllStringIndex(s.text, -1) {
		line := s.line + strings.Count(s.text[:m[0]], "\n")
		out = append(out, fmt.Sprintf("%s:%d: cites %q", s.file, line, s.text[m[0]:m[1]]))
	}
	return out
}

// skillTexts is every file of the built skills.
func skillTexts(t *testing.T) []shown {
	t.Helper()
	b, err := bundle.Build(adp.Source, adp.Version())
	if err != nil {
		t.Fatal(err)
	}
	var out []shown
	for _, s := range b.Skills {
		for _, p := range s.Paths() {
			out = append(out, shown{"built " + s.Name + "/" + p, 1, string(s.Files[p])})
		}
	}
	return out
}

// goTexts is every string literal, import paths aside, in this module's Go
// files that are compiled into adp.
func goTexts(t *testing.T) []shown {
	t.Helper()
	cmd := exec.Command("go", "list", "-deps", "-f",
		`{{if .Module}}{{if .Module.Main}}{{$d := .Dir}}{{range .GoFiles}}{{$d}}{{"\t"}}{{.}}{{"\n"}}{{end}}{{end}}{{end}}`, "./cmd/adp")
	cmd.Dir = root
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	list, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, stderr.Bytes())
	}
	var out []shown
	fset := token.NewFileSet()
	for _, line := range strings.Split(string(list), "\n") {
		dir, name, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		file := filepath.Join(dir, name)
		f, err := parser.ParseFile(fset, file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if _, ok := n.(*ast.ImportSpec); ok {
				return false
			}
			if l, ok := n.(*ast.BasicLit); ok && l.Kind == token.STRING {
				s, err := strconv.Unquote(l.Value)
				if err != nil {
					t.Fatal(err)
				}
				out = append(out, shown{file, fset.Position(l.Pos()).Line, s})
			}
			return true
		})
	}
	return out
}

// yamlTexts is every description in the JSON reference's YAML.
func yamlTexts(t *testing.T) []shown {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(root, "internal/reference/*.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var out []shown
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var doc yaml.Node
		if err := yaml.Unmarshal(data, &doc); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		var walk func(n *yaml.Node)
		walk = func(n *yaml.Node) {
			if n.Kind == yaml.MappingNode {
				for i := 0; i+1 < len(n.Content); i += 2 {
					if k, v := n.Content[i], n.Content[i+1]; k.Value == "description" && v.Kind == yaml.ScalarNode {
						out = append(out, shown{strings.TrimPrefix(file, root+"/"), v.Line, v.Value})
					}
				}
			}
			for _, c := range n.Content {
				walk(c)
			}
		}
		walk(&doc)
	}
	return out
}

// fileTexts is each file whole, comments included.
func fileTexts(t *testing.T, paths ...string) []shown {
	t.Helper()
	var out []shown
	for _, p := range paths {
		data, err := os.ReadFile(filepath.Join(root, p))
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, shown{p, 1, string(data)})
	}
	return out
}

// M2: nothing a release shows a user or their agent cites an artifact of
// ADP's own (#288's spec §2.7, §3.3). Comments in Go and YAML source aren't
// shown, so they aren't read.
func TestM2NoCitations(t *testing.T) {
	re := citationPattern(artifactNames(t))
	for name, texts := range map[string][]shown{
		"skills":         skillTexts(t),
		"Go strings":     goTexts(t),
		"JSON reference": yamlTexts(t),
		"script, action": fileTexts(t, "install.sh", "setup/action.yml"),
	} {
		t.Run(name, func(t *testing.T) {
			if len(texts) == 0 {
				t.Fatal("found nothing to read")
			}
			for _, s := range texts {
				for _, c := range citations(re, s) {
					t.Errorf("%s, which a user of a release doesn't have: say what to do itself", c)
				}
			}
		})
	}
}

// What M2 takes as a citation, and what it leaves alone.
func TestCitationPattern(t *testing.T) {
	re := citationPattern([]string{"1-exact-normal-case", "3-adp-release-and-installation"})
	for text, want := range map[string][]string{
		"as adp.md says":                                  {"adp.md"},
		"see docs/install.md":                             {"docs/install.md"},
		"add the label (§8)":                              {"§"},
		"#32's spec":                                      {"#32's spec"},
		"# as #3's\n# design says":                        {"#3's\n# design"},
		"ADR-1-exact-normal-case":                         {"1-exact-normal-case"},
		"devdocs/adr/1-exact-normal-case.md":              {"1-exact-normal-case"},
		"devdocs/changes/3-adp-release-and-installation/": {"3-adp-release-and-installation"},

		"ADR-212-idempotency-via-request-hash":     nil,
		"closes #10, by #10's PR":                  nil,
		"#%d's spec has merged":                    nil,
		"21-exact-normal-case":                     nil,
		".adp/install.sh and devdocs/glossary.md":  nil,
		"[Check](pull-requests.md#5-check-the-pr)": nil,
	} {
		if got := re.FindAllString(text, -1); !slices.Equal(got, want) {
			t.Errorf("%q: found %q, want %q", text, got, want)
		}
	}
	got := citations(re, shown{"f", 3, "one\ntwo §4"})
	if want := []string{`f:4: cites "§"`}; !slices.Equal(got, want) {
		t.Errorf("citations = %q, want %q", got, want)
	}
}
