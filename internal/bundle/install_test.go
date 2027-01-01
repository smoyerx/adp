package bundle

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// #3's spec §3.2: adp install, against fixture sources at chosen versions.
// The CLI's scenario rows run the same rows with the real bundle.

func skillSrc(name string) string {
	return "---\nname: " + name + "\ndescription: Use it for " + name + ".\nmetadata:\n  adp-version: \"{{adp-version}}\"\n---\nRequires adp {{adp-version}}. See [the CLI](references/cli.md).\n"
}

// source is a bundle source with the named skills.
func source(names ...string) fstest.MapFS {
	src := fstest.MapFS{
		"references/cli.md":   {Data: []byte("Run `adp list --json --skill-version {{adp-version}}`.\n")},
		"devdocs/glossary.md": {Data: []byte("# Glossary\n\n## ADP's vocabulary\n\n## For developing ADP\n")},
		"install.sh":          {Data: []byte("#!/bin/sh\necho the script\n")},
	}
	for _, n := range names {
		src["skills/"+n+"/SKILL.md"] = &fstest.MapFile{Data: []byte(skillSrc(n))}
	}
	return src
}

func mustBuild(t *testing.T, version string, names ...string) Bundle {
	t.Helper()
	b, err := Build(source(names...), version)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func mustInstall(t *testing.T, dir string, b Bundle, claude bool) Installed {
	t.Helper()
	got, err := Install(dir, b, claude)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func mustWrite(t *testing.T, p, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

// tree lists every entry under dir, by slash path: a file as "path",
// a directory as "path/", a link as "path -> target".
func tree(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || p == dir {
			return err
		}
		rel := filepath.ToSlash(strings.TrimPrefix(p, dir+string(filepath.Separator)))
		switch {
		case d.Type()&os.ModeSymlink != 0:
			target, err := os.Readlink(p)
			if err != nil {
				return err
			}
			out = append(out, rel+" -> "+target)
		case d.IsDir():
			out = append(out, rel+"/")
		default:
			out = append(out, rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func wantTree(t *testing.T, dir string, want ...string) {
	t.Helper()
	got := tree(t, dir)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("tree:\n  %s\nwant:\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

// skillTree is the entries one installed skill has.
func skillTree(name string) []string {
	d := ".agents/skills/" + name
	return []string{d + "/", d + "/SKILL.md", d + "/references/", d + "/references/cli.md", d + "/references/glossary.md"}
}

func installedTree(names ...string) []string {
	out := []string{".adp/", ".adp/install.sh", ".agents/", ".agents/skills/"}
	for _, n := range names {
		out = append(out, skillTree(n)...)
	}
	return out
}

func linkTrees(names ...string) []string {
	out := []string{".claude/", ".claude/skills/"}
	for _, n := range names {
		out = append(out, ".claude/skills/"+n+" -> ../../.agents/skills/"+n)
	}
	return out
}

func read(t *testing.T, p string) string {
	t.Helper()
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// I1: every skill at X in .agents/skills/adp-<name>/, nothing else, into a
// directory given from elsewhere, from memory alone.
func TestI1Install(t *testing.T) {
	dir := t.TempDir()
	got := mustInstall(t, dir, mustBuild(t, "1.0.0", "adp-a", "adp-b"), false)
	wantTree(t, dir, installedTree("adp-a", "adp-b")...)
	if want := (Installed{Skills: []string{"adp-a", "adp-b"}, Removed: []string{}}); !equalInstalled(got, want) {
		t.Errorf("Installed = %+v, want %+v", got, want)
	}
	if s := read(t, filepath.Join(dir, ".agents/skills/adp-a/SKILL.md")); !strings.Contains(s, `adp-version: "1.0.0"`) {
		t.Errorf("SKILL.md isn't stamped:\n%s", s)
	}
	if s := read(t, filepath.Join(dir, ".agents/skills/adp-b/references/cli.md")); !strings.Contains(s, "--skill-version 1.0.0") {
		t.Errorf("references/cli.md isn't stamped:\n%s", s)
	}
}

// I2: with the option, one relative link per skill; other skills untouched.
func TestI2Links(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, ".claude/skills/other/SKILL.md"), "keep\n")
	got := mustInstall(t, dir, mustBuild(t, "1.0.0", "adp-a", "adp-b"), true)
	want := append(installedTree("adp-a", "adp-b"), linkTrees("adp-a", "adp-b")...)
	want = append(want, ".claude/skills/other/", ".claude/skills/other/SKILL.md")
	wantTree(t, dir, want...)
	if !got.Links {
		t.Error("Links = false")
	}
	if s := read(t, filepath.Join(dir, ".claude/skills/adp-a/SKILL.md")); !strings.Contains(s, "name: adp-a") {
		t.Errorf("the link doesn't resolve to the skill:\n%s", s)
	}
}

// I3: an upgrade writes every skill at Y and removes the one Y lacks, with
// its link; other skills untouched.
func TestI3Upgrade(t *testing.T) {
	dir := t.TempDir()
	mustInstall(t, dir, mustBuild(t, "1.0.0", "adp-a", "adp-gone"), true)
	mustWrite(t, filepath.Join(dir, ".agents/skills/other/SKILL.md"), "keep\n")
	got := mustInstall(t, dir, mustBuild(t, "1.1.0", "adp-a", "adp-new"), false)
	want := append(installedTree("adp-a", "adp-new"), linkTrees("adp-a", "adp-new")...)
	want = append(want, ".agents/skills/other/", ".agents/skills/other/SKILL.md")
	wantTree(t, dir, want...)
	if !slices.Equal(got.Removed, []string{"adp-gone"}) {
		t.Errorf("Removed = %v, want [adp-gone]", got.Removed)
	}
	if s := read(t, filepath.Join(dir, ".agents/skills/adp-a/SKILL.md")); !strings.Contains(s, `adp-version: "1.1.0"`) {
		t.Errorf("adp-a isn't at 1.1.0:\n%s", s)
	}
}

// I4: a downgrade is refused, writes nothing and names both versions.
func TestI4Downgrade(t *testing.T) {
	dir := t.TempDir()
	mustInstall(t, dir, mustBuild(t, "0.2.0", "adp-a"), true)
	before := tree(t, dir)
	_, err := Install(dir, mustBuild(t, "0.1.0", "adp-a", "adp-b"), true)
	var down *DowngradeError
	if !errors.As(err, &down) {
		t.Fatalf("error %v, want a DowngradeError", err)
	}
	if down.Installed != "0.2.0" || down.Running != "0.1.0" ||
		!strings.Contains(err.Error(), "0.2.0") || !strings.Contains(err.Error(), "0.1.0") {
		t.Errorf("error %+v: %v", down, err)
	}
	wantTree(t, dir, before...)
	if s := read(t, filepath.Join(dir, ".agents/skills/adp-a/SKILL.md")); !strings.Contains(s, `adp-version: "0.2.0"`) {
		t.Errorf("adp-a changed:\n%s", s)
	}
}

// I5: a prerelease upgrades to its release.
func TestI5PrereleaseUpgrade(t *testing.T) {
	dir := t.TempDir()
	mustInstall(t, dir, mustBuild(t, "0.1.0-rc.2", "adp-a"), false)
	mustInstall(t, dir, mustBuild(t, "0.1.0", "adp-a"), false)
	if s := read(t, filepath.Join(dir, ".agents/skills/adp-a/SKILL.md")); !strings.Contains(s, `adp-version: "0.1.0"`) {
		t.Errorf("adp-a isn't at 0.1.0:\n%s", s)
	}
}

// I6: reinstalling the same version restores an edited file.
func TestI6Restore(t *testing.T) {
	dir := t.TempDir()
	b := mustBuild(t, "1.0.0", "adp-a")
	mustInstall(t, dir, b, false)
	p := filepath.Join(dir, ".agents/skills/adp-a/references/cli.md")
	mustWrite(t, p, "edited\n")
	mustWrite(t, filepath.Join(dir, ".agents/skills/adp-a/extra.md"), "extra\n")
	mustInstall(t, dir, b, false)
	if got := read(t, p); got != string(b.Skills[0].Files["references/cli.md"]) {
		t.Errorf("cli.md = %q, not restored", got)
	}
	wantTree(t, dir, installedTree("adp-a")...)
}

// I7: a later install keeps the links without the option; the option adds
// them on a reinstall of the same version.
func TestI7LinksOnLaterInstall(t *testing.T) {
	t.Run("kept", func(t *testing.T) {
		dir := t.TempDir()
		mustInstall(t, dir, mustBuild(t, "1.0.0", "adp-a"), true)
		got := mustInstall(t, dir, mustBuild(t, "1.1.0", "adp-a", "adp-b"), false)
		wantTree(t, dir, append(installedTree("adp-a", "adp-b"), linkTrees("adp-a", "adp-b")...)...)
		if !got.Links {
			t.Error("Links = false")
		}
	})
	t.Run("added", func(t *testing.T) {
		dir := t.TempDir()
		b := mustBuild(t, "1.0.0", "adp-a")
		if got := mustInstall(t, dir, b, false); got.Links {
			t.Error("Links = true without the option")
		}
		wantTree(t, dir, installedTree("adp-a")...)
		mustInstall(t, dir, b, true)
		wantTree(t, dir, append(installedTree("adp-a"), linkTrees("adp-a")...)...)
	})
}

// An adp-* entry in .claude/skills/ that isn't a link, such as a built copy,
// is replaced by the link.
func TestLinkReplacesEntry(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, ".claude/skills/adp-a/SKILL.md"), "old copy\n")
	mustWrite(t, filepath.Join(dir, ".claude/skills/adp-stale/SKILL.md"), "old copy\n")
	mustInstall(t, dir, mustBuild(t, "1.0.0", "adp-a"), false)
	wantTree(t, dir, append(installedTree("adp-a"), linkTrees("adp-a")...)...)
}

// An installed skill whose version doesn't parse doesn't stop the install:
// it's overwritten.
func TestUnparsedVersionOverwritten(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, ".agents/skills/adp-a/SKILL.md"), "no frontmatter\n")
	mustWrite(t, filepath.Join(dir, ".agents/skills/adp-b/SKILL.md"), "---\nmetadata:\n  adp-version: \"not.a.version\"\n---\n")
	mustInstall(t, dir, mustBuild(t, "1.0.0", "adp-a", "adp-b"), false)
	wantTree(t, dir, installedTree("adp-a", "adp-b")...)
}

// scriptIs checks .adp/install.sh in the repository at dir: want's bytes,
// executable by everyone.
func scriptIs(t *testing.T, dir string, want []byte) {
	t.Helper()
	p := filepath.Join(dir, ".adp/install.sh")
	if got := read(t, p); got != string(want) {
		t.Errorf("install.sh = %q, want %q", got, want)
	}
	fi, err := os.Lstat(p)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode() != 0o755 {
		t.Errorf("install.sh's mode is %v, want 0755", fi.Mode())
	}
}

// #288's spec §3.2, W1: with no .adp/, the script is written, executable.
func TestW1ScriptWritten(t *testing.T) {
	dir := t.TempDir()
	b := mustBuild(t, "1.0.0", "adp-a")
	mustInstall(t, dir, b, false)
	scriptIs(t, dir, b.Script)
	wantTree(t, dir, installedTree("adp-a")...)
}

// W2: an edited script, not executable, or a link in its place, is
// restored; another file in .adp/ is untouched.
func TestW2ScriptRestored(t *testing.T) {
	b := mustBuild(t, "1.0.0", "adp-a")
	for name, edit := range map[string]func(t *testing.T, dir string){
		"edited": func(t *testing.T, dir string) { mustWrite(t, filepath.Join(dir, ".adp/install.sh"), "edited\n") },
		"a link": func(t *testing.T, dir string) {
			if err := os.Symlink("other.yml", filepath.Join(dir, ".adp/install.sh")); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			other := filepath.Join(dir, ".adp/other.yml")
			mustWrite(t, other, "keep\n")
			edit(t, dir)
			mustInstall(t, dir, b, false)
			scriptIs(t, dir, b.Script)
			if got := read(t, other); got != "keep\n" {
				t.Errorf("other.yml = %q, want it untouched", got)
			}
			wantTree(t, dir, append(installedTree("adp-a"), ".adp/other.yml")...)
		})
	}
}

// W3: a refused downgrade leaves the script as it was.
func TestW3DowngradeKeepsScript(t *testing.T) {
	dir := t.TempDir()
	mustInstall(t, dir, mustBuild(t, "0.2.0", "adp-a"), false)
	p := filepath.Join(dir, ".adp/install.sh")
	mustWrite(t, p, "the newer version's\n")
	var down *DowngradeError
	if _, err := Install(dir, mustBuild(t, "0.1.0", "adp-a"), false); !errors.As(err, &down) {
		t.Fatalf("error %v, want a DowngradeError", err)
	}
	if got := read(t, p); got != "the newer version's\n" {
		t.Errorf("install.sh changed: %q", got)
	}
}

// A source with no install.sh, such as an earlier commit's, builds its
// skills but not a bundle.
func TestBuildNeedsScript(t *testing.T) {
	src := source("adp-a")
	delete(src, "install.sh")
	if skills, err := BuildSkills(src, "1.0.0"); err != nil || len(skills) != 1 {
		t.Errorf("BuildSkills: %d skills, %v; want 1", len(skills), err)
	}
	if _, err := Build(src, "1.0.0"); err == nil {
		t.Error("Build passed without install.sh")
	}
}

func equalInstalled(a, b Installed) bool {
	return slices.Equal(a.Skills, b.Skills) && slices.Equal(a.Removed, b.Removed) && a.Links == b.Links
}
