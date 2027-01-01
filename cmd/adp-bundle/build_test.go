package main

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/smoyerx/adp"
	"github.com/smoyerx/adp/internal/bundle"
	"github.com/smoyerx/adp/internal/cli"
)

// buildReal builds the embedded source into a new temporary directory.
func buildReal(t *testing.T) string {
	t.Helper()
	out := t.TempDir()
	if _, err := build(adp.Source, adp.Version(), out); err != nil {
		t.Fatal(err)
	}
	return out
}

// sharedFiles lists every file in the source's shared references/, with its
// path inside a built skill.
func sharedFiles(t *testing.T) map[string][]byte {
	t.Helper()
	files := map[string][]byte{}
	err := fs.WalkDir(adp.Source, "references", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(adp.Source, p)
		files[p] = data
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	glossary, err := fs.ReadFile(adp.Source, "devdocs/glossary.md")
	if err != nil {
		t.Fatal(err)
	}
	vocabulary, err := bundle.Vocabulary(glossary)
	if err != nil {
		t.Fatal(err)
	}
	files["references/glossary.md"] = vocabulary
	return files
}

// glossarySections splits the source glossary at its two section headings,
// returning the entries of each, one paragraph each, in order.
func glossarySections(t *testing.T) (vocabulary, developing []string) {
	t.Helper()
	data, err := fs.ReadFile(adp.Source, "devdocs/glossary.md")
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	i := strings.Index(s, "\n## ADP's vocabulary\n")
	j := strings.Index(s, "\n## For developing ADP\n")
	if i < 0 || j < i {
		t.Fatal("devdocs/glossary.md doesn't have its two sections in order")
	}
	entries := func(section string) []string {
		var out []string
		for _, p := range strings.Split(section, "\n\n") {
			if p = strings.TrimSpace(p); strings.HasPrefix(p, "**") {
				out = append(out, p)
			}
		}
		return out
	}
	vocabulary, developing = entries(s[i:j]), entries(s[j:])
	if len(vocabulary) == 0 || len(developing) == 0 {
		t.Fatalf("devdocs/glossary.md has %d vocabulary entries and %d for developing ADP; want some of each", len(vocabulary), len(developing))
	}
	return vocabulary, developing
}

// B11: every built references/glossary.md holds every vocabulary entry, byte
// for byte once stamped, and no entry for developing ADP only (#209's spec
// §3.1).
func TestB11VocabularyOnly(t *testing.T) {
	vocabulary, developing := glossarySections(t)
	out := buildReal(t)
	entries, err := os.ReadDir(out)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(out, e.Name(), "references", "glossary.md"))
		if err != nil {
			t.Errorf("%s: %v", e.Name(), err)
			continue
		}
		got := string(data)
		for _, v := range vocabulary {
			v = strings.ReplaceAll(v, "{{adp-version}}", adp.Version())
			if !strings.Contains(got, v+"\n") {
				t.Errorf("%s/references/glossary.md lacks the entry %.60q", e.Name(), v)
			}
		}
		for _, d := range developing {
			term := d[:strings.Index(d[2:], "**")+4]
			if strings.Contains(got, "\n"+term) {
				t.Errorf("%s/references/glossary.md has %s, which is for developing ADP only", e.Name(), term)
			}
		}
	}
}

// B13: a glossary entry the build can't place, one before the first section,
// fails the build, naming the term, and writes nothing (#209's spec §3.1).
func TestB13UnplacedEntry(t *testing.T) {
	src := fixture(goodSkill)
	src["devdocs/glossary.md"] = &fstest.MapFile{Data: []byte("# Glossary\n\n**Stray term** — Placed nowhere.\n\n" + string(fixtureGlossary()[len("# Glossary\n\n"):]))}
	out := t.TempDir()
	_, err := build(src, "9.9.9", out)
	if err == nil || !strings.Contains(err.Error(), "Stray term") {
		t.Fatalf("error %v, want one naming Stray term", err)
	}
	if entries, _ := os.ReadDir(out); len(entries) != 0 {
		t.Errorf("wrote %d entries", len(entries))
	}
}

// B14: each built references/glossary.md opens as ADP's vocabulary, naming no
// tools/adp path and no ADP issue before its first entry (#209's spec §3.1).
func TestB14VocabularyOpening(t *testing.T) {
	out := buildReal(t)
	issue := regexp.MustCompile(`#\d`)
	entries, err := os.ReadDir(out)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(out, e.Name(), "references", "glossary.md"))
		if err != nil {
			t.Errorf("%s: %v", e.Name(), err)
			continue
		}
		s := string(data)
		if !strings.HasPrefix(s, "# ADP's vocabulary\n") {
			t.Errorf("%s/references/glossary.md starts %.40q, want # ADP's vocabulary", e.Name(), s)
		}
		opening := s
		if i := strings.Index(s, "\n**"); i >= 0 {
			opening = s[:i]
		}
		if strings.Contains(opening, "tools/adp") || issue.MatchString(opening) {
			t.Errorf("%s/references/glossary.md's opening names a tools/adp path or an ADP issue:\n%s", e.Name(), opening)
		}
	}
}

// B1: one directory per skill, each with SKILL.md and a references/ holding
// every shared file and glossary.md, byte for byte once stamped. The bundle has
// all eleven skills (#54's spec §3.6, B6, #85's adp-pr and #86's adp-capture).
func TestB1SkillDirectories(t *testing.T) {
	out := buildReal(t)
	shared := sharedFiles(t)
	for _, name := range []string{"adp-abandon", "adp-adr", "adp-capture", "adp-closeout", "adp-design", "adp-implement", "adp-list", "adp-pr", "adp-quickfix", "adp-spec", "adp-tickets"} {
		dir := filepath.Join(out, name)
		if _, err := os.Stat(filepath.Join(dir, "SKILL.md")); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		for p, want := range shared {
			got, err := os.ReadFile(filepath.Join(dir, p))
			if err != nil {
				t.Errorf("%s: %v", name, err)
				continue
			}
			want = bytes.ReplaceAll(want, []byte("{{adp-version}}"), []byte(adp.Version()))
			if !bytes.Equal(got, want) {
				t.Errorf("%s/%s differs from the stamped source", name, p)
			}
		}
	}
	entries, err := os.ReadDir(out)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if strings.Join(names, ",") != "adp-abandon,adp-adr,adp-capture,adp-closeout,adp-design,adp-implement,adp-list,adp-pr,adp-quickfix,adp-spec,adp-tickets" {
		t.Errorf("built %v, want [adp-abandon adp-adr adp-capture adp-closeout adp-design adp-implement adp-list adp-pr adp-quickfix adp-spec adp-tickets]", names)
	}
}

// B7: as B6 (TestB1SkillDirectories, which also checks that each built skill
// holds every other shared reference and the glossary), with no adp-json/
// in any built skill, and no skill or shared reference naming it (#94's
// spec §3.3).
func TestB7NoJSONReference(t *testing.T) {
	out := buildReal(t)
	err := filepath.WalkDir(out, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == "adp-json" {
			t.Errorf("%s is in the bundle", p)
		}
		if !d.IsDir() && strings.HasSuffix(p, ".md") {
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			if bytes.Contains(data, []byte("adp-json")) {
				t.Errorf("%s names adp-json", p)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// B2: every source and built skill passes the Agent Skills validator.
func TestB2Valid(t *testing.T) {
	skills, err := fs.ReadDir(adp.Source, "skills")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range skills {
		files, err := bundle.Assemble(adp.Source, s.Name())
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range bundle.Validate(files, s.Name()) {
			t.Errorf("source %s: %v", s.Name(), e)
		}
	}
	out := buildReal(t)
	for _, s := range skills {
		for _, e := range bundle.Validate(os.DirFS(out), s.Name()) {
			t.Errorf("built %s: %v", s.Name(), e)
		}
	}
}

// Every built skill names ADP's license and the CLI it needs (#297).
func TestLicenseAndCompatibility(t *testing.T) {
	b, err := bundle.Build(adp.Source, adp.Version())
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range b.Skills {
		fm, _, err := bundle.Frontmatter(s.Files["SKILL.md"])
		if err != nil {
			t.Fatal(err)
		}
		for k, want := range map[string]string{"license": "MIT", "compatibility": "Requires adp CLI."} {
			if fm[k] != want {
				t.Errorf("%s: %s is %v, want %q", s.Name, k, fm[k], want)
			}
		}
	}
}

// harnesses are names no source or built file may contain (spec §2.1, B3).
var harnesses = []string{"Claude Code", "Codex", "Cursor", "Pi", "Copilot", "Gemini", "Windsurf", "Cline", "Aider", "OpenCode"}

func harnessNames(t *testing.T, fsys fs.FS) {
	t.Helper()
	re := regexp.MustCompile(`\b(` + strings.Join(harnesses, "|") + `)\b`)
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(fsys, p)
		if m := re.Find(data); m != nil {
			t.Errorf("%s names %q", p, m)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// B3: no harness names in the source tree or the build output.
func TestB3NoHarnessNames(t *testing.T) {
	harnessNames(t, adp.Source)
	harnessNames(t, os.DirFS(buildReal(t)))
}

// The version: each built SKILL.md has adp.Version() in its body and
// metadata.adp-version, and no file in any built skill has a placeholder left.
func TestVersion(t *testing.T) {
	out := buildReal(t)
	err := filepath.WalkDir(out, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(p)
		if bytes.Contains(data, []byte("{{")) {
			t.Errorf("%s has a placeholder left", p)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(out, "adp-list", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	fm, body, err := bundle.Frontmatter(data)
	if err != nil {
		t.Fatal(err)
	}
	meta, _ := fm["metadata"].(map[string]any)
	if meta["adp-version"] != adp.Version() {
		t.Errorf("metadata.adp-version is %v, want %s", meta["adp-version"], adp.Version())
	}
	if !strings.Contains(body, adp.Version()) {
		t.Errorf("the body doesn't carry %s", adp.Version())
	}
}

// adpCall is a code span or a code block line that runs an adp command with
// --json.
var adpCall = regexp.MustCompile(`^adp [a-z]+\b.*--json`)

// codeTexts returns each code span and each code block line in a Markdown
// file, as the text an agent would run.
func codeTexts(data []byte) []string {
	var out []string
	fenced := false
	span := regexp.MustCompile("`([^`]+)`")
	for _, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			fenced = !fenced
			continue
		}
		if fenced {
			out = append(out, trimmed)
			continue
		}
		for _, m := range span.FindAllStringSubmatch(line, -1) {
			out = append(out, m[1])
		}
	}
	return out
}

// SK55, SK56 at the build: no built skill runs adp --version or has a version
// check step, and every adp call with --json passes --skill-version with the
// bundle's version (#103's spec §3.2).
func TestSkillVersionOnEveryCall(t *testing.T) {
	out := buildReal(t)
	step := regexp.MustCompile(`(?m)^#+ .*[Cc]heck the version`)
	want := "--skill-version " + adp.Version()
	calls := 0
	err := filepath.WalkDir(out, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".md") {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if bytes.Contains(data, []byte("adp --version")) {
			t.Errorf("%s runs adp --version", p)
		}
		if step.Match(data) {
			t.Errorf("%s has a version check step", p)
		}
		for _, c := range codeTexts(data) {
			if !adpCall.MatchString(c) {
				continue
			}
			calls++
			if !strings.Contains(c, want) {
				t.Errorf("%s: %q doesn't pass %s", p, c, want)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if calls == 0 {
		t.Error("found no adp calls")
	}
}

const goodSkill = `---
name: adp-x
description: Use it for x.
metadata:
  adp-version: "{{adp-version}}"
---
Requires adp {{adp-version}}. See [the CLI](references/cli.md).
`

func fixture(skill string) fstest.MapFS {
	return fstest.MapFS{
		"skills/adp-x/SKILL.md": {Data: []byte(skill)},
		"references/cli.md":     {Data: []byte("Run `adp list --json --skill-version {{adp-version}}`.\n")},
		"devdocs/glossary.md":   {Data: fixtureGlossary()},
	}
}

// fixtureGlossary cites each word in nonCodes, which a build fails on if no
// file uses it.
func fixtureGlossary() []byte {
	var b strings.Builder
	b.WriteString("# Glossary\n\n## ADP's vocabulary\n\n")
	for _, w := range nonCodes {
		b.WriteString("`" + w + "`\n")
	}
	b.WriteString("\n## For developing ADP\n")
	return []byte(b.String())
}

func TestBuildFixture(t *testing.T) {
	out := t.TempDir()
	names, err := build(fixture(goodSkill), "9.9.9", out)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(names, ",") != "adp-x" {
		t.Errorf("built %v", names)
	}
	got, _ := os.ReadFile(filepath.Join(out, "adp-x", "SKILL.md"))
	if !strings.Contains(string(got), `adp-version: "9.9.9"`) || !strings.Contains(string(got), "Requires adp 9.9.9.") {
		t.Errorf("SKILL.md:\n%s", got)
	}
	ref, _ := os.ReadFile(filepath.Join(out, "adp-x", "references", "cli.md"))
	if string(ref) != "Run `adp list --json --skill-version 9.9.9`.\n" {
		t.Errorf("references/cli.md isn't stamped:\n%s", ref)
	}
}

// Build errors write nothing.
func TestBuildErrors(t *testing.T) {
	cases := []struct {
		name string
		src  fstest.MapFS
		want string
	}{
		{"unknown placeholder", fixture(goodSkill + "{{other}}\n"), "{{other}}"},
		{"unknown placeholder in a reference", func() fstest.MapFS {
			f := fixture(goodSkill)
			f["references/cli.md"] = &fstest.MapFile{Data: []byte("{{other}}\n")}
			return f
		}(), "references/cli.md: unknown placeholder {{other}}"},
		{"no version in metadata", fixture(strings.Replace(goodSkill, `"{{adp-version}}"`, `"1.0.0"`, 1)), "metadata.adp-version"},
		{"invalid source", fixture(strings.Replace(goodSkill, "name: adp-x", "name: adp-y", 1)), "name"},
		{"shared path collision", func() fstest.MapFS {
			f := fixture(goodSkill)
			f["skills/adp-x/references/cli.md"] = &fstest.MapFile{Data: []byte("own\n")}
			return f
		}(), "references/cli.md"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out := t.TempDir()
			_, err := build(c.src, "9.9.9", out)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("error %v, want one naming %q", err, c.want)
			}
			if entries, _ := os.ReadDir(out); len(entries) != 0 {
				t.Errorf("wrote %d entries", len(entries))
			}
		})
	}
}

// Only its own skills: other entries in --out are untouched, and a rebuild
// replaces the skill's directory.
func TestOnlyItsOwnSkills(t *testing.T) {
	out := t.TempDir()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.WriteFile(filepath.Join(out, "notes.txt"), []byte("keep\n"), 0o644))
	must(os.MkdirAll(filepath.Join(out, "other-skill"), 0o755))
	must(os.WriteFile(filepath.Join(out, "other-skill", "SKILL.md"), []byte("keep\n"), 0o644))
	must(os.MkdirAll(filepath.Join(out, "adp-x"), 0o755))
	must(os.WriteFile(filepath.Join(out, "adp-x", "stale.md"), []byte("old\n"), 0o644))

	_, err := build(fixture(goodSkill), "9.9.9", out)
	must(err)

	for _, p := range []string{"notes.txt", "other-skill/SKILL.md"} {
		if got, err := os.ReadFile(filepath.Join(out, p)); err != nil || string(got) != "keep\n" {
			t.Errorf("%s changed: %q, %v", p, got, err)
		}
	}
	if _, err := os.Stat(filepath.Join(out, "adp-x", "stale.md")); !os.IsNotExist(err) {
		t.Error("the old adp-x wasn't replaced")
	}
	entries, _ := os.ReadDir(out)
	if len(entries) != 3 {
		t.Errorf("--out holds %d entries, want 3: no temporary directories left", len(entries))
	}
}

// sourceCopy copies the embedded source into a MapFS, replacing old with
// new once in the file at p.
func sourceCopy(t *testing.T, p, old, new string) fstest.MapFS {
	t.Helper()
	files := fstest.MapFS{}
	err := fs.WalkDir(adp.Source, ".", func(q string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(adp.Source, q)
		files[q] = &fstest.MapFile{Data: data, Mode: 0o644}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	f, ok := files[p]
	if !ok || !bytes.Contains(f.Data, []byte(old)) {
		t.Fatalf("%s doesn't hold %q", p, old)
	}
	f.Data = bytes.Replace(f.Data, []byte(old), []byte(new), 1)
	return files
}

// lineOf is the 1-based line of the first occurrence of s in the file at p.
func lineOf(t *testing.T, src fs.FS, p, s string) int {
	t.Helper()
	data, err := fs.ReadFile(src, p)
	if err != nil {
		t.Fatal(err)
	}
	i := bytes.Index(data, []byte(s))
	if i < 0 {
		t.Fatalf("%s doesn't hold %q", p, s)
	}
	return bytes.Count(data[:i], []byte("\n")) + 1
}

// B8: every code the source tree cites is one the CLI gives (#123's spec
// §3.3).
func TestB8CitedCodes(t *testing.T) {
	if errs := checkCodes(adp.Source, cli.Codes(), nonCodes); len(errs) > 0 {
		t.Fatalf("errors: %v", errs)
	}
	buildReal(t)
}

// B8 (#86's spec §3.2): as #94's B7 (TestB7NoJSONReference), with
// adp-capture among the built skills, and the shared body-shape reference,
// issue-bodies.md, in each skill's references/, byte for byte once stamped.
func TestB8CaptureBuilt(t *testing.T) {
	out := buildReal(t)
	if _, err := os.Stat(filepath.Join(out, "adp-capture", "SKILL.md")); err != nil {
		t.Errorf("adp-capture: %v", err)
	}
	want, ok := sharedFiles(t)["references/issue-bodies.md"]
	if !ok {
		t.Fatal("no references/issue-bodies.md in the source")
	}
	want = bytes.ReplaceAll(want, []byte("{{adp-version}}"), []byte(adp.Version()))
	entries, err := os.ReadDir(out)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		got, err := os.ReadFile(filepath.Join(out, e.Name(), "references", "issue-bodies.md"))
		if err != nil {
			t.Errorf("%s: %v", e.Name(), err)
			continue
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s/references/issue-bodies.md differs from the stamped source", e.Name())
		}
	}
}

// B9, B10: a SKILL.md or a reference citing a code the CLI doesn't give
// fails the build, naming the file, the line and the code, and writes
// nothing (#123's spec §3.3).
func TestB9B10UnknownCode(t *testing.T) {
	cases := []struct {
		name, file, old, new string
	}{
		{"B9 report code", "skills/adp-spec/SKILL.md", "`spec-merged`", "`spec-mergd`"},
		{"B10 error code", "references/cli.md", "`write-failed`", "`write-faild`"},
		{"B10 refusal reason", "references/pull-requests.md", "`not-pushed`", "`not-pushd`"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			src := sourceCopy(t, c.file, c.old, c.new)
			out := t.TempDir()
			_, err := build(src, "9.9.9", out)
			want := fmt.Sprintf("%s:%d: %s isn't a code the CLI gives. Fix it, or if it isn't a code, add it to adp-bundle's non-code list",
				c.file, lineOf(t, src, c.file, c.new), c.new)
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("error %v, want one with %q", err, want)
			}
			if n := strings.Count(err.Error(), c.new); n != 1 {
				t.Errorf("the error names %s %d times, want once: a shared reference is checked once", c.new, n)
			}
			if entries, _ := os.ReadDir(out); len(entries) != 0 {
				t.Errorf("wrote %d entries", len(entries))
			}
		})
	}
}

// The non-code list holds only words the skills use that aren't codes.
func TestNonCodeList(t *testing.T) {
	cases := []struct {
		name, word, want string
	}{
		{"unused", "never-cited-word", "adp-bundle's non-code list has `never-cited-word`, which no skill or reference uses. Remove it from the list"},
		{"a code", "spec-merged", "adp-bundle's non-code list has `spec-merged`, which is a code the CLI gives. Remove it from the list"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			errs := checkCodes(adp.Source, cli.Codes(), append(slices.Clone(nonCodes), c.word))
			if len(errs) != 1 || errs[0].Error() != c.want {
				t.Errorf("errors %v, want only %q", errs, c.want)
			}
		})
	}
}

// What isn't a cited code: a span in a fenced block, a span starting with a
// digit, a skill's name, a span with other characters, and a word in the
// non-code list. Lines count from the top of a SKILL.md, frontmatter included.
func TestCitedCodeSpans(t *testing.T) {
	src := fstest.MapFS{
		"skills/adp-x/SKILL.md": {Data: []byte(goodSkill + "\nRun `adp-x`, see `103-spec` and `--skill-version`.\n\n```text\nnot-a-code\n```\n\nIt gives `pr-refused`, or `made-up-code`.\n")},
		"references/cli.md":     {Data: []byte("Spans like `idempotency-via-request-hash`.\n")},
		"devdocs/glossary.md":   {Data: []byte("# Glossary\n\n## ADP's vocabulary\n\n## For developing ADP\n")},
	}
	errs := checkCodes(src, []string{"pr-refused"}, []string{"idempotency-via-request-hash"})
	want := "skills/adp-x/SKILL.md:15: `made-up-code` isn't a code the CLI gives. Fix it, or if it isn't a code, add it to adp-bundle's non-code list"
	if len(errs) != 1 || errs[0].Error() != want {
		t.Errorf("errors %v, want only %q", errs, want)
	}
}
