package cli

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/smoyerx/adp"
	"github.com/smoyerx/adp/internal/bundle"
	"github.com/smoyerx/adp/internal/model"
	"github.com/smoyerx/adp/internal/rules"
)

// The fake's installed skills and install script at #40's head (#3's spec §3.3): by default,
// what adp install of the running version commits, without links.

func (f *fake) HeadDirs(_ context.Context, _ model.Repo, pr model.PR, dirs []string) ([]model.TreeEntry, error) {
	if err := f.errs["HeadDirs"]; err != nil {
		return nil, err
	}
	if want := f.checkPRs[pr.Number]; want == nil || want.HeadOID != pr.HeadOID || want.HeadRepo != pr.HeadRepo {
		return nil, fmt.Errorf("fake: no PR #%d at %s in %q", pr.Number, pr.HeadOID, pr.HeadRepo)
	}
	if !slices.Equal(dirs, []string{bundle.SkillsDir, bundle.LinksDir, bundle.ScriptDir}) {
		return nil, fmt.Errorf("fake: HeadDirs(%q), want the directories adp install writes in", dirs)
	}
	entries := f.headSkills
	if entries == nil {
		entries = installedAt(adp.Version(), false)
	}
	out := []model.TreeEntry{}
	for _, e := range entries {
		for _, d := range dirs {
			if strings.HasPrefix(e.Path, d+"/") {
				out = append(out, e)
			}
		}
	}
	return out, nil
}

var builtAt sync.Map // version → bundle.Bundle

// builtSkills is the real bundle at version.
func builtSkills(version string) bundle.Bundle {
	if b, ok := builtAt.Load(version); ok {
		return b.(bundle.Bundle)
	}
	b, err := bundle.Build(adp.Source, version)
	if err != nil {
		panic(err)
	}
	builtAt.Store(version, b)
	return b
}

// installedAt is what adp install at version commits.
func installedAt(version string, links bool) []model.TreeEntry {
	return bundle.Tree(builtSkills(version), links)
}

// skills sets the entries at #40's head, each changed by edit.
func skills(entries []model.TreeEntry, edits ...func([]model.TreeEntry) []model.TreeEntry) func(*fake) {
	return func(f *fake) {
		e := slices.Clone(entries)
		for _, edit := range edits {
			e = edit(e)
		}
		f.headSkills = e
	}
}

// without drops the entries at path, or under it as a directory.
func without(path string) func([]model.TreeEntry) []model.TreeEntry {
	return func(e []model.TreeEntry) []model.TreeEntry {
		return slices.DeleteFunc(e, func(x model.TreeEntry) bool {
			return x.Path == path || strings.HasPrefix(x.Path, path+"/")
		})
	}
}

// with adds an entry: a file whose content is data, or a link to target.
func with(path, mode, data string) func([]model.TreeEntry) []model.TreeEntry {
	return func(e []model.TreeEntry) []model.TreeEntry {
		return append(e, model.TreeEntry{Path: path, Mode: mode, OID: bundle.BlobHash([]byte(data))})
	}
}

// edited changes the file at path to hold data.
func edited(path, data string) func([]model.TreeEntry) []model.TreeEntry {
	return func(e []model.TreeEntry) []model.TreeEntry {
		return with(path, bundle.ModeFile, data)(without(path)(e))
	}
}

// headSkillMDs gives every skill's SKILL.md at #40's head, from the bundle
// at version.
func headSkillMDs(version string) func(*fake) {
	return func(f *fake) {
		for _, s := range builtSkills(version).Skills {
			headSkillMD(s.Name, version)(f)
		}
	}
}

// headSkillMD gives skill's SKILL.md at #40's head, from the bundle at
// version.
func headSkillMD(skill, version string) func(*fake) {
	return func(f *fake) {
		for _, s := range builtSkills(version).Skills {
			if s.Name == skill {
				f.headFile(bundle.SkillsDir+"/"+skill+"/SKILL.md", s.Files["SKILL.md"])
			}
		}
	}
}

func checkSkillsRows() []row {
	ok := "ADP-Ticket: #11"
	v := adp.Version()
	installed, linked := installedAt(v, false), installedAt(v, true)
	const (
		list    = ".agents/skills/adp-list"
		listMD  = list + "/SKILL.md"
		listCLI = list + "/references/cli.md"
		link    = ".claude/skills/adp-list"
		script  = ".adp/install.sh"
	)
	scriptDiffers := []string{"script-differs " + script}
	var otherLinks []string
	for _, sk := range builtSkills(v).Skills {
		if sk.Name != "adp-list" {
			otherLinks = append(otherLinks, ".claude/skills/"+sk.Name)
		}
	}
	differ := func(paths ...string) []string {
		var out []string
		for _, p := range paths {
			out = append(out, "skills-differ "+p)
		}
		return out
	}
	return []row{
		// K1: the skills adp install at X writes, with or without links,
		// with other skills beside them, and on a PR outside ADP.
		checkRow("K1/installed", ok, nil, nil, pass()),
		checkRow("K1/links", ok, nil, skills(linked), pass()),
		checkRow("K1/other-skills", ok, nil, skills(linked,
			with(".agents/skills/other/SKILL.md", bundle.ModeFile, "x"),
			with(".claude/skills/other", bundle.ModeLink, "../../.agents/skills/other")), pass()),
		checkRow("K1/no-line", "Bumps a dependency.", nil, skills(linked), pass()),

		// No skills: a failure, on any PR, with or without links.
		checkRow("K/no-skills", ok, nil, skills([]model.TreeEntry{}), fail([]string{"skills-not-installed"}, ".agents/skills/")),
		checkRow("K/no-skills-no-line", "Bumps a dependency.", nil, skills([]model.TreeEntry{}), fail([]string{"skills-not-installed"})),
		checkRow("K/no-skills-only-links", ok, nil, skills(linked, without(".agents/skills")), fail([]string{"skills-not-installed"})),
		checkRow("K/no-skills-only-other", ok, nil, skills(nil, with(".agents/skills/other/SKILL.md", bundle.ModeFile, "x")),
			fail([]string{"skills-not-installed"})),

		// #301's spec, G1: a branch with no ADP skills fails as before; its
		// hint is TestG1Hint's.
		checkRow("G1", "Fixes a typo.", nil, skills([]model.TreeEntry{}), fail([]string{"skills-not-installed"}, "ADP isn't installed")),

		// K2: skills at Y; one failure, naming both versions, whatever
		// else differs.
		checkRow("K2/all-skills", ok, nil, and(skills(installedAt("0.2.0", true)), headSkillMDs("0.2.0")),
			fail([]string{"skills-version"}, "0.2.0", v)),
		checkRow("K2/one-skill", ok, nil, and(
			skills(linked, without(list), func(e []model.TreeEntry) []model.TreeEntry {
				for _, x := range installedAt("0.2.0", false) {
					if strings.HasPrefix(x.Path, list+"/") {
						e = append(e, x)
					}
				}
				return e
			}, without(".agents/skills/adp-pr")), headSkillMD("adp-list", "0.2.0")),
			fail([]string{"skills-version"}, "0.2.0", v)),

		// K3: one file edited, missing or extra, named by skill and file.
		checkRow("K3/edited", ok, nil, and(skills(installed, edited(listCLI, "edited\n")), headSkillMD("adp-list", v)),
			fail(differ(listCLI), "adp-list", listCLI)),
		checkRow("K3/missing", ok, nil, and(skills(installed, without(listCLI)), headSkillMD("adp-list", v)),
			fail(differ(listCLI), "adp-list", listCLI)),
		checkRow("K3/extra", ok, nil, and(skills(installed, with(list+"/notes.md", bundle.ModeFile, "x")), headSkillMD("adp-list", v)),
			fail(differ(list+"/notes.md"), "adp-list", list+"/notes.md")),
		checkRow("K3/executable", ok, nil, and(skills(installed, func(e []model.TreeEntry) []model.TreeEntry {
			for i := range e {
				if e[i].Path == listCLI {
					e[i].Mode = "100755"
				}
			}
			return e
		}), headSkillMD("adp-list", v)), fail(differ(listCLI))),
		checkRow("K3/three", ok, nil, and(skills(installed, edited(listCLI, "x"), without(".agents/skills/adp-pr/SKILL.md"),
			with(".agents/skills/adp-pr/x.md", bundle.ModeFile, "x")), headSkillMD("adp-list", v)),
			fail(differ(listCLI, ".agents/skills/adp-pr/SKILL.md", ".agents/skills/adp-pr/x.md"))),
		// A SKILL.md whose version doesn't parse is an edited file.
		checkRow("K3/version-unreadable", ok, nil, and(skills(installed, edited(listMD, "no frontmatter\n")),
			func(f *fake) { f.headFile(listMD, []byte("no frontmatter\n")) }), fail(differ(listMD))),

		// A skill missing or extra.
		checkRow("K3/skill-missing", ok, nil, skills(installed, without(list)), fail(differ(list+"/"), "adp-list")),
		checkRow("K3/skill-extra", ok, nil, and(skills(installed, with(".agents/skills/adp-old/SKILL.md", bundle.ModeFile, "x")),
			func(f *fake) { f.headFile(".agents/skills/adp-old/SKILL.md", []byte("x")) }),
			fail(differ(".agents/skills/adp-old/"), "adp-old")),

		// Links, once .claude/skills/ has any adp-* entry: missing, extra
		// and wrong.
		checkRow("K3/link-missing", ok, nil, skills(linked, without(link)), fail(differ(link), "adp-list")),
		checkRow("K3/link-extra", ok, nil, skills(linked, with(".claude/skills/adp-old", bundle.ModeLink, "../../.agents/skills/adp-old")),
			fail(differ(".claude/skills/adp-old"), "adp-old")),
		checkRow("K3/link-wrong-target", ok, nil, skills(linked, without(link), with(link, bundle.ModeLink, "../../elsewhere/adp-list")),
			fail(differ(link), "../../.agents/skills/adp-list")),
		checkRow("K3/link-a-file", ok, nil, skills(linked, without(link), with(link, bundle.ModeFile, "../../.agents/skills/adp-list")),
			fail(differ(link))),
		checkRow("K3/link-a-directory", ok, nil, skills(linked, without(link), with(link+"/SKILL.md", bundle.ModeFile, "x")),
			fail(differ(link))),
		checkRow("K3/links-expected-from-one", ok, nil, skills(installed, with(link, bundle.ModeLink, "../../.agents/skills/adp-list")),
			fail(differ(otherLinks...))),

		// #288's spec §3.2, W4: the install script missing, edited or not
		// executable, or a link or directory in its place.
		checkRow("W4/missing", ok, nil, skills(installed, without(script)), fail(scriptDiffers, "is missing")),
		checkRow("W4/edited", ok, nil, skills(installed, without(script), with(script, bundle.ModeExec, "edited\n")),
			fail(scriptDiffers, "isn't the file adp "+v+" installs")),
		checkRow("W4/not-executable", ok, nil, skills(installed, without(script), with(script, bundle.ModeFile, string(builtSkills(v).Script))),
			fail(scriptDiffers, "isn't executable")),
		checkRow("W4/a-link", ok, nil, skills(installed, without(script), with(script, bundle.ModeLink, "elsewhere")), fail(scriptDiffers)),
		checkRow("W4/a-directory", ok, nil, skills(installed, without(script), with(script+"/x", bundle.ModeFile, "x")), fail(scriptDiffers)),
		checkRow("W4/no-line", "Bumps a dependency.", nil, skills(installed, without(script)), fail(scriptDiffers)),
		// After the skills that differ, and never beside the failures that
		// installing the skills fixes.
		checkRow("W4/after-skills", ok, nil, and(skills(installed, edited(listCLI, "x"), without(script)), headSkillMD("adp-list", v)),
			fail(append(differ(listCLI), scriptDiffers...))),
		checkRow("W4/no-skills", ok, nil, skills(installed, without(".agents"), without(script)), fail([]string{"skills-not-installed"})),
		checkRow("W4/other-version", ok, nil, and(skills(installedAt("0.2.0", false), without(script)), headSkillMDs("0.2.0")),
			fail([]string{"skills-version"})),

		// W5: ADP owns only install.sh in .adp/.
		checkRow("W5", ok, nil, skills(installed, with(".adp/other.yml", bundle.ModeFile, "x"), with(".adp/dir/install.sh", bundle.ModeFile, "x")), pass()),

		// W6: the pin moved without the skills, or the skills without the
		// pin. Either way adp runs at the pin, and the skills are at
		// another version.
		checkRow("W6/only-pin", ok, nil, and(skills(installedAt("0.0.0-a", false)), headSkillMDs("0.0.0-a")),
			fail([]string{"skills-version"}, "0.0.0-a", v)),
		checkRow("W6/only-skills", ok, nil, and(skills(installedAt("99.0.0", false)), headSkillMDs("99.0.0")),
			fail([]string{"skills-version"}, "99.0.0", v)),

		// After the other failures.
		checkRow("K3/after-field", "ADP-Ticket: #<num>", nil, skills([]model.TreeEntry{}),
			fail([]string{"pr-field-invalid", "skills-not-installed"})),

		{id: "E3/check-skills", args: []string{"check", "40"}, given: func(f *fake) {
			f.checkPR(ok)
			f.errs["HeadDirs"] = fmt.Errorf("reading directories from GitHub: rate limited")
		}, errMsg: "rate limited"},
	}
}

func init() { rows = append(rows, checkSkillsRows()...) }

// #301's spec, G1: the hint gives both reasons for having no skills.
func TestG1Hint(t *testing.T) {
	got := (rules.Finding{Code: rules.CheckSkillsNotInstalled}).Hint()
	for _, want := range []string{"from before the repository adopted ADP, merge the default branch into the PR's branch",
		"hasn't adopted ADP yet, or the PR removed the skills, run `adp install`", "commit what it writes"} {
		if !strings.Contains(got, want) {
			t.Errorf("the hint is %q, want it to say %q", got, want)
		}
	}
}

// The hints of #288's W4 and W6, which each row's failures carry (the rows
// check the code and message).
func TestScriptAndPinHints(t *testing.T) {
	for code, want := range map[string]string{
		rules.CheckScriptDiffers: "Run `adp install`",
		rules.CheckSkillsVersion: "its pin and the skills move together, in one PR",
	} {
		if got := (rules.Finding{Code: code}).Hint(); !strings.Contains(got, want) {
			t.Errorf("%s's hint is %q, want it to say %q", code, got, want)
		}
	}
}
