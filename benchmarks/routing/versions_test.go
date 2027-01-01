package main

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/smoyerx/adp/internal/bundle"
)

func skill(name, description string) bundle.Skill {
	return bundle.Skill{Name: name, Files: map[string][]byte{
		"SKILL.md": []byte("---\nname: " + name + "\ndescription: " + description + "\n---\n\n# " + name + "\n"),
	}}
}

func TestAffected(t *testing.T) {
	before := []bundle.Skill{
		skill("adp-capture", "Writes an issue down. To track work now, use adp-quickfix."),
		skill("adp-list", "Shows status."),
		skill("adp-quickfix", "Starts small work."),
		skill("adp-spec", "Starts a change."),
	}
	cases := []struct {
		name  string
		after []bundle.Skill
		want  []string
	}{
		{"nothing changed", before, nil},
		{"body only", []bundle.Skill{
			before[0], before[1], before[2],
			{Name: "adp-spec", Files: map[string][]byte{"SKILL.md": []byte("---\nname: adp-spec\ndescription: Starts a change.\n---\n\nA new body.\n")}},
		}, nil},
		{"edited, with a neighbor named before", []bundle.Skill{
			skill("adp-capture", "Files an issue for later."), before[1], before[2], before[3],
		}, []string{"adp-capture", "adp-quickfix"}},
		{"edited, with a neighbor named after", []bundle.Skill{
			before[0], before[1], before[2], skill("adp-spec", "Starts a change; for small work, adp-quickfix. Not adp-check, nor adp-*."),
		}, []string{"adp-quickfix", "adp-spec"}},
		{"added", append(slices.Clone(before), skill("adp-new", "Does new work, unlike adp-list.")), []string{"adp-list", "adp-new"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := Affected(before, c.after)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("affected %v, want %v", got, c.want)
			}
		})
	}
}

func TestSelect(t *testing.T) {
	prompts := []Prompt{
		{Query: "a", Group: mustFire, Expected: ptr("adp-capture")},
		{Query: "b", Group: mustFire, Expected: ptr("adp-list")},
		{Query: "c", Group: nearMiss, Expected: ptr("adp-spec"), Among: []string{"adp-capture", "adp-spec"}},
		{Query: "d", Group: nearMiss, Expected: ptr("adp-adr"), Among: []string{"adp-adr", "adp-quickfix"}},
		{Query: "e", Group: mustStayQuiet},
	}
	sel := Select(prompts, []string{"adp-capture"}, false)
	var got []string
	for _, p := range sel.Prompts {
		got = append(got, p.Query)
	}
	if want := []string{"a", "c", "e"}; !slices.Equal(got, want) {
		t.Errorf("selected %v, want %v", got, want)
	}
	if sel.Total != 5 || sel.All {
		t.Errorf("total %d, all %t; want 5, false", sel.Total, sel.All)
	}
	if all := Select(prompts, nil, true); len(all.Prompts) != 5 || !all.All {
		t.Errorf("--all selected %d prompts, want 5", len(all.Prompts))
	}
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// copySource copies this repository's bundle source into dir, with the
// glossary at the path glossary.
func copySource(t *testing.T, dir, glossary string) {
	t.Helper()
	src := os.DirFS("../..")
	if err := fs.WalkDir(src, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		to := p
		if p == glossaryPath {
			to = glossary
		} else if !strings.HasPrefix(p, "skills/") && !strings.HasPrefix(p, "references/") {
			return nil
		}
		data, err := fs.ReadFile(src, p)
		if err != nil {
			return err
		}
		dst := filepath.Join(dir, filepath.FromSlash(to))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		return os.WriteFile(dst, data, 0o644)
	}); err != nil {
		t.Fatal(err)
	}
}

// TestVersionFromRef extracts the skills' source at a ref from a repository
// in which they sit under a prefix, as a monorepo's might, and builds them.
func TestVersionFromRef(t *testing.T) {
	repo := t.TempDir()
	dir := filepath.Join(repo, "tools", "x")
	copySource(t, dir, glossaryPath)
	if err := os.WriteFile(filepath.Join(repo, "outside.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, repo, "init", "-q")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-qm", "one")
	first := git(t, repo, "rev-parse", "HEAD")

	// Edit a description, and commit it.
	md := filepath.Join(dir, "skills", "adp-list", "SKILL.md")
	data, _ := os.ReadFile(md)
	// Inside the quotes when the value is quoted, so the YAML still parses.
	edited := string(data)
	if strings.Contains(edited, `description: "`) {
		edited = strings.Replace(edited, `description: "`, `description: "Edited. `, 1)
	} else {
		edited = strings.Replace(edited, "description: ", "description: Edited. ", 1)
	}
	if err := os.WriteFile(md, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, repo, "commit", "-qam", "two")

	before, err := VersionAt(dir, "before", first)
	if err != nil {
		t.Fatal(err)
	}
	if want := "`" + first + "` (" + first[:12] + ")"; before.Desc != want {
		t.Errorf("desc %q, want %q", before.Desc, want)
	}
	after, err := VersionAt(dir, "after", "")
	if err != nil {
		t.Fatal(err)
	}
	if want := "the working tree (" + git(t, repo, "rev-parse", "HEAD")[:12] + ")"; after.Desc != want {
		t.Errorf("desc %q, want %q", after.Desc, want)
	}
	if len(before.Skills) != len(after.Skills) || len(before.Skills) == 0 {
		t.Fatalf("%d skills before, %d after", len(before.Skills), len(after.Skills))
	}
	got, err := Affected(before.Skills, after.Skills)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(got, "adp-list") {
		t.Errorf("affected %v, want adp-list among them", got)
	}

	// An uncommitted change to the source shows in the working tree's desc.
	if err := os.WriteFile(md, data, 0o644); err != nil {
		t.Fatal(err)
	}
	dirty, err := VersionAt(dir, "after", "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(dirty.Desc, ", with uncommitted changes)") {
		t.Errorf("desc %q, want it to say the tree has uncommitted changes", dirty.Desc)
	}
	if _, err := VersionAt(dir, "before", "no-such-ref"); err == nil {
		t.Error("no error for a ref that doesn't exist")
	}
}

func TestNothingAffected(t *testing.T) {
	skills := []bundle.Skill{skill("adp-list", "Shows status.")}
	prompts := []Prompt{{Query: "a", Group: mustFire, Expected: ptr("adp-list")}, {Query: "e", Group: mustStayQuiet}}
	_, ok, err := choosePrompts(prompts, skills, skills, false)
	if err != nil || ok {
		t.Fatalf("ok %t, err %v; want nothing to run", ok, err)
	}
	sel, ok, err := choosePrompts(prompts, skills, skills, true)
	if err != nil || !ok || len(sel.Prompts) != 2 {
		t.Fatalf("--all: ok %t, %d prompts, err %v; want both prompts", ok, len(sel.Prompts), err)
	}
}

// TestVersionFromBeforeTheMove builds the skills at a commit from before
// ADP's tree moved to the repository root, when the source sat under
// tools/adp and its glossary in docs/, from a directory at the root.
func TestVersionFromBeforeTheMove(t *testing.T) {
	repo := t.TempDir()
	former := filepath.Join(repo, "tools", "adp")
	copySource(t, former, formerGlossaryPath)
	git(t, repo, "init", "-q")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-qm", "under tools/adp")
	first := git(t, repo, "rev-parse", "HEAD")
	git(t, repo, "mv", "tools/adp/skills", "skills")
	git(t, repo, "mv", "tools/adp/references", "references")
	git(t, repo, "mv", "tools/adp/docs", "devdocs")
	git(t, repo, "commit", "-qm", "at the root")

	before, err := VersionAt(repo, "before", first)
	if err != nil {
		t.Fatal(err)
	}
	after, err := VersionAt(repo, "after", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if len(before.Skills) == 0 || len(before.Skills) != len(after.Skills) {
		t.Fatalf("%d skills before, %d after", len(before.Skills), len(after.Skills))
	}
	if got, err := Affected(before.Skills, after.Skills); err != nil || len(got) != 0 {
		t.Errorf("affected %v, %v; want none, since only the place moved", got, err)
	}
}

// TestVersionWithGlossaryInDocs builds the skills at a commit from before
// ADP's documents moved to devdocs/, when the glossary was in docs/.
func TestVersionWithGlossaryInDocs(t *testing.T) {
	repo := t.TempDir()
	copySource(t, repo, formerGlossaryPath)
	git(t, repo, "init", "-q")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-qm", "in docs/")
	first := git(t, repo, "rev-parse", "HEAD")
	git(t, repo, "mv", "docs", "devdocs")
	git(t, repo, "commit", "-qm", "in devdocs/")

	before, err := VersionAt(repo, "before", first)
	if err != nil {
		t.Fatal(err)
	}
	after, err := VersionAt(repo, "after", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if len(before.Skills) == 0 || !reflect.DeepEqual(before.Skills, after.Skills) {
		t.Errorf("%d skills before, %d after; want the same skills, since only the glossary's place moved", len(before.Skills), len(after.Skills))
	}
}
