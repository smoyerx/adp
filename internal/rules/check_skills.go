package rules

import (
	"fmt"
	"slices"
	"strings"

	"github.com/smoyerx/adp/internal/bundle"
	"github.com/smoyerx/adp/internal/model"
)

// adp check's failures for the installed skills and install script (#3's
// design, adp check and the installed skills; #288's design). adp list doesn't report them, so they aren't
// findings.
const (
	CheckSkillsNotInstalled = "skills-not-installed"
	CheckSkillsVersion      = "skills-version"
	CheckSkillsDiffer       = "skills-differ"
	CheckScriptDiffers      = "script-differs"
)

// SkillDirs are the directories adp install writes in. adp check reads them
// at a PR's head, through Source.HeadDirs, into Facts.HeadSkills, and adp
// pass-old-prs reads their entries through Source.DirEntries.
var SkillDirs = []string{bundle.SkillsDir, bundle.LinksDir, bundle.ScriptDir}

// skillsDiff is how a PR head's installed skills differ from what adp
// install of b commits.
type skillsDiff struct {
	installed bool              // .agents/skills/ has an adp-* entry
	differing []string          // the skills in .agents/skills/ that differ, at the head or in b, sorted
	failures  map[string]string // each differing path, with its message
}

// adpName gives the adp-* name an entry is under in dir, such as adp-list
// for .agents/skills/adp-list/SKILL.md, and the rest of its path.
func adpName(path, dir string) (name, rest string, ok bool) {
	tail, ok := strings.CutPrefix(path, dir+"/")
	if !ok || !strings.HasPrefix(tail, "adp-") {
		return "", "", false
	}
	name, rest, _ = strings.Cut(tail, "/")
	return name, rest, true
}

// IsSkillPath reports whether path is an ADP skill, or a file of one: any
// adp-* entry in .agents/skills/.
func IsSkillPath(path string) bool {
	_, _, ok := adpName(path, bundle.SkillsDir)
	return ok
}

// hasSkills reports whether entries, a commit's, have an ADP skill.
func hasSkills(entries []model.TreeEntry) bool {
	return slices.ContainsFunc(entries, func(e model.TreeEntry) bool { return IsSkillPath(e.Path) })
}

func diffSkills(head []model.TreeEntry, b bundle.Bundle) skillsDiff {
	d := skillsDiff{failures: map[string]string{}}
	have := map[string]model.TreeEntry{}
	headSkills := map[string]bool{}
	links := false
	for _, e := range head {
		if name, _, ok := adpName(e.Path, bundle.SkillsDir); ok {
			have[e.Path] = e
			headSkills[name] = true
		} else if _, _, ok := adpName(e.Path, bundle.LinksDir); ok {
			have[e.Path] = e
			links = true
		}
	}
	d.installed = hasSkills(head)
	want := map[string]model.TreeEntry{}
	wantSkills := map[string]bool{}
	for _, e := range bundle.Tree(b, links) {
		want[e.Path] = e
	}
	for _, s := range b.Skills {
		wantSkills[s.Name] = true
	}
	differs := map[string]bool{}
	v := b.Version

	// The skills, a whole skill missing or extra once, by its directory.
	for name := range wantSkills {
		if !headSkills[name] {
			differs[name] = true
			d.failures[bundle.SkillsDir+"/"+name+"/"] = fmt.Sprintf("skill %s is missing: adp %s installs it", name, v)
		}
	}
	for name := range headSkills {
		if !wantSkills[name] {
			differs[name] = true
			d.failures[bundle.SkillsDir+"/"+name+"/"] = fmt.Sprintf("%s isn't a skill of adp %s", name, v)
		}
	}
	for p, w := range want {
		name, _, ok := adpName(p, bundle.SkillsDir)
		if !ok || !headSkills[name] {
			continue
		}
		switch h, found := have[p]; {
		case !found:
			differs[name] = true
			d.failures[p] = fmt.Sprintf("%s of skill %s is missing: adp %s installs it", p, name, v)
		case h.Mode != w.Mode || h.OID != w.OID:
			differs[name] = true
			d.failures[p] = fmt.Sprintf("%s of skill %s isn't the file adp %s installs", p, name, v)
		}
	}
	for p := range have {
		name, _, ok := adpName(p, bundle.SkillsDir)
		if ok && wantSkills[name] {
			if _, found := want[p]; !found {
				differs[name] = true
				d.failures[p] = fmt.Sprintf("%s isn't a file of skill %s in adp %s", p, name, v)
			}
		}
	}

	// The links, when there are any: one per skill, and every other adp-*
	// entry, once by its name.
	if links {
		for name := range wantSkills {
			p := bundle.LinksDir + "/" + name
			h, found := have[p]
			under := slices.ContainsFunc(head, func(e model.TreeEntry) bool { return strings.HasPrefix(e.Path, p+"/") })
			switch w := want[p]; {
			case !found && !under:
				d.failures[p] = fmt.Sprintf("skill %s has no link %s, which every skill has once .claude/skills/ has one", name, p)
			case under || h.Mode != w.Mode || h.OID != w.OID:
				d.failures[p] = fmt.Sprintf("%s isn't a symbolic link to %s", p, bundle.LinkTarget(name))
			}
		}
		for p := range have {
			if name, _, ok := adpName(p, bundle.LinksDir); ok && !wantSkills[name] {
				d.failures[bundle.LinksDir+"/"+name] = fmt.Sprintf("%s/%s names no skill of adp %s", bundle.LinksDir, name, v)
			}
		}
	}
	for name := range differs {
		d.differing = append(d.differing, name)
	}
	slices.Sort(d.differing)
	return d
}

// SkillsToRead gives the SKILL.md files adp check reads at a PR's head,
// whose head entries are f.HeadSkills: those of the skills there that differ
// from what adp install of b commits, to name their version.
func SkillsToRead(f *model.Facts, b bundle.Bundle) []string {
	d := diffSkills(f.HeadSkills, b)
	if !d.installed {
		return nil
	}
	var out []string
	for _, name := range d.differing {
		p := bundle.SkillsDir + "/" + name + "/SKILL.md"
		if slices.ContainsFunc(f.HeadSkills, func(e model.TreeEntry) bool { return e.Path == p && e.Mode == bundle.ModeFile }) {
			out = append(out, p)
		}
	}
	return out
}

// checkSkills works out how the installed skills at a PR's head fail adp
// check against b, the skills of the running adp: f.HeadSkills holds the
// head's entries, and f.Files each SKILL.md SkillsToRead gives. No adp-*
// skill is one failure, as is any differing skill whose
// metadata.adp-version isn't b's version; otherwise each difference is one,
// ordered by path, then the install script's, if it differs. Either of the
// first two stands alone, since installing the skills fixes the script too.
func checkSkills(f *model.Facts, b bundle.Bundle) []Finding {
	d := diffSkills(f.HeadSkills, b)
	if !d.installed {
		return []Finding{{Code: CheckSkillsNotInstalled,
			Message: fmt.Sprintf("%s/ has no adp-* skill: ADP isn't installed", bundle.SkillsDir)}}
	}
	var versions []string
	for _, p := range SkillsToRead(f, b) {
		if v, ok := skillVersion(f.Files[p]); ok && v != b.Version && !slices.Contains(versions, v) {
			versions = append(versions, v)
		}
	}
	if len(versions) > 0 {
		slices.Sort(versions)
		return []Finding{{Code: CheckSkillsVersion,
			Message: fmt.Sprintf("the installed skills are version %s, but this adp is version %s", strings.Join(versions, " and "), b.Version)}}
	}
	var paths []string
	for p := range d.failures {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	var out []Finding
	for _, p := range paths {
		out = append(out, Finding{Code: CheckSkillsDiffer, Path: p, Message: d.failures[p]})
	}
	return append(out, checkScript(f.HeadSkills, b)...)
}

// checkScript is how .adp/install.sh among a PR head's entries differs from
// the one adp install of b commits, as at most one failure. It looks at
// nothing else in .adp/.
func checkScript(head []model.TreeEntry, b bundle.Bundle) []Finding {
	const p = bundle.ScriptPath
	var message string
	i := slices.IndexFunc(head, func(e model.TreeEntry) bool { return e.Path == p })
	switch {
	case i < 0:
		message = fmt.Sprintf("%s, the install script, is missing: adp %s installs it", p, b.Version)
	case head[i].Mode == bundle.ModeLink || head[i].OID != bundle.BlobHash(b.Script):
		message = fmt.Sprintf("%s, the install script, isn't the file adp %s installs", p, b.Version)
	case head[i].Mode != bundle.ModeExec:
		message = fmt.Sprintf("%s, the install script, isn't executable", p)
	default:
		return nil
	}
	return []Finding{{Code: CheckScriptDiffers, Path: p, Message: message}}
}

// skillVersion reads a SKILL.md's metadata.adp-version; false when it has
// none.
func skillVersion(data []byte) (string, bool) {
	fm, _, err := bundle.Frontmatter(data)
	if err != nil {
		return "", false
	}
	meta, _ := fm["metadata"].(map[string]any)
	v, ok := meta["adp-version"].(string)
	return v, ok && v != ""
}
