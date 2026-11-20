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

	"adp"
	"adp/internal/cli"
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
	glossary, err := fs.ReadFile(adp.Source, "docs/glossary.md")
	if err != nil {
		t.Fatal(err)
	}
	files["references/glossary.md"] = glossary
	return files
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
			want = bytes.ReplaceAll(want, []byte(versionPlaceholder), []byte(adp.Version()))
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
		files, err := assemble(adp.Source, s.Name())
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range validate(files, s.Name()) {
			t.Errorf("source %s: %v", s.Name(), e)
		}
	}
	out := buildReal(t)
	for _, s := range skills {
		for _, e := range validate(os.DirFS(out), s.Name()) {
			t.Errorf("built %s: %v", s.Name(), e)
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

// The version: each built SKILL.md has VERSION's value in its body and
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
	fm, body, err := frontmatter(data)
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
		"docs/glossary.md":      {Data: fixtureGlossary()},
	}
}

// fixtureGlossary cites each word in nonCodes, which a build fails on if no
// file uses it.
func fixtureGlossary() []byte {
	var b strings.Builder
	for _, w := range nonCodes {
		b.WriteString("`" + w + "`\n")
	}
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

// refCLI is TestValidate's references/cli.md, with one heading to link to.
const refCLI = "# Calling\n\n## 1. Calling it\n\ncli\n"

// Links and citations in a shared reference are checked too, relative to the
// reference's own directory.
func TestValidateReferences(t *testing.T) {
	cases := []struct {
		name string
		ref  string
		want string
	}{
		{"valid", refCLI + "See [writes](writes.md#4-when-it-fails), [above](#1-calling-it) and step 2.\n", ""},
		{"broken link", "[x](missing.md)\n", "missing.md"},
		{"broken same-file anchor", "[x](#nowhere)\n", "#nowhere"},
		{"broken fragment", "[x](writes.md#5-gone)\n", "#5-gone"},
		{"prose citation", "Follow [x](writes.md), steps 1 to 3.\n", "link to its heading"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fsys := fstest.MapFS{
				"adp-x/SKILL.md":             {Data: []byte(goodSkill)},
				"adp-x/references/cli.md":    {Data: []byte(c.ref)},
				"adp-x/references/writes.md": {Data: []byte("## 4. When it fails\n\nx\n")},
			}
			errs := validate(fsys, "adp-x")
			if c.want == "" {
				if len(errs) > 0 {
					t.Fatalf("errors: %v", errs)
				}
				return
			}
			found := false
			for _, e := range errs {
				found = found || (strings.Contains(e.Error(), c.want) && strings.Contains(e.Error(), "references/cli.md"))
			}
			if !found {
				t.Errorf("want an error in references/cli.md naming %q, got %v", c.want, errs)
			}
		})
	}
}

func TestValidate(t *testing.T) {
	long := strings.Repeat("x", 1025)
	cases := []struct {
		name  string
		dir   string
		skill string
		want  string
	}{
		{"valid", "adp-x", goodSkill, ""},
		{"no frontmatter", "adp-x", "# x\n", "frontmatter"},
		{"name not the directory", "adp-y", goodSkill, "name"},
		{"uppercase name", "Adp-X", strings.Replace(goodSkill, "adp-x", "Adp-X", 1), "name"},
		{"leading hyphen", "-adp", strings.Replace(goodSkill, "adp-x", "-adp", 1), "name"},
		{"double hyphen", "adp--x", strings.Replace(goodSkill, "adp-x", "adp--x", 1), "name"},
		{"no description", "adp-x", strings.Replace(goodSkill, "description: Use it for x.\n", "", 1), "description"},
		{"long description", "adp-x", strings.Replace(goodSkill, "Use it for x.", long, 1), "description"},
		{"unknown field", "adp-x", strings.Replace(goodSkill, "metadata:", "version: 1\nmetadata:", 1), "version"},
		{"metadata not a string", "adp-x", strings.Replace(goodSkill, `"{{adp-version}}"`, "1", 1), "metadata"},
		{"broken link", "adp-x", goodSkill + "[x](references/none.md)\n", "references/none.md"},
		{"link outside the skill", "adp-x", goodSkill + "[x](../other/SKILL.md)\n", "outside"},
		{"good fragment", "adp-x", goodSkill + "[x](references/cli.md#1-calling-it)\n", ""},
		{"broken fragment", "adp-x", goodSkill + "[x](references/cli.md#none)\n", "#none"},
		{"broken same-file anchor", "adp-x", goodSkill + "[x](#nowhere)\n", "#nowhere"},
		{"prose citation", "adp-x", goodSkill + "Follow `cli.md` section 2.\n", "link to its heading"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fsys := fstest.MapFS{
				c.dir + "/SKILL.md":          {Data: []byte(c.skill)},
				c.dir + "/references/cli.md": {Data: []byte(refCLI)},
				"other/SKILL.md":             {Data: []byte("x\n")},
			}
			errs := validate(fsys, c.dir)
			if c.want == "" {
				if len(errs) > 0 {
					t.Fatalf("errors: %v", errs)
				}
				return
			}
			found := false
			for _, e := range errs {
				found = found || strings.Contains(e.Error(), c.want)
			}
			if !found {
				t.Errorf("want an error naming %q, got %v", c.want, errs)
			}
		})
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
	want = bytes.ReplaceAll(want, []byte(versionPlaceholder), []byte(adp.Version()))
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
		"docs/glossary.md":      {Data: []byte("glossary\n")},
	}
	errs := checkCodes(src, []string{"pr-refused"}, []string{"idempotency-via-request-hash"})
	want := "skills/adp-x/SKILL.md:15: `made-up-code` isn't a code the CLI gives. Fix it, or if it isn't a code, add it to adp-bundle's non-code list"
	if len(errs) != 1 || errs[0].Error() != want {
		t.Errorf("errors %v, want only %q", errs, want)
	}
}
