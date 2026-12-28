package bundle

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/smoyerx/adp/internal/semver"
)

// SkillsDir, LinksDir and ScriptPath are where adp install writes, relative
// to the repository's directory (#3's spec §2.3, #288's spec §2.3). In
// ScriptDir, only the script is ADP's.
const (
	SkillsDir  = ".agents/skills"
	LinksDir   = ".claude/skills"
	ScriptDir  = ".adp"
	ScriptPath = ScriptDir + "/install.sh"
)

// LinkTarget is the target of the link .claude/skills/<name>: the skill's
// directory in .agents/skills/, relative to the link.
func LinkTarget(name string) string { return "../../" + SkillsDir + "/" + name }

// Installed is what an install did.
type Installed struct {
	Skills  []string // the skills written, in name order
	Removed []string // the adp-* skills removed, which the version doesn't have, in name order
	Links   bool     // whether the .claude/skills/ links were written
}

// DowngradeError is an install refused because an installed skill has a
// greater version than the one being installed.
type DowngradeError struct {
	Installed string // the greatest installed version
	Running   string // the version being installed
}

func (e *DowngradeError) Error() string {
	return fmt.Sprintf("the installed skills are version %s, newer than this adp's %s: adp install never moves a repository to an older version. Install with adp %s or newer", e.Installed, e.Running, e.Installed)
}

// Install writes b into the repository at dir (#3's design, The bundle and
// adp install): each skill to .agents/skills/<name>/, removing each adp-*
// skill b doesn't have; and the install script to .adp/install.sh,
// executable. It writes the links in .claude/skills/ when claude
// is set, or when .claude/skills/ already has an adp-* entry. It touches no
// other entry in those directories. If any installed skill's metadata.adp-version is
// greater than b's version, it writes nothing and returns a *DowngradeError;
// one that doesn't parse is overwritten.
func Install(dir string, b Bundle, claude bool) (Installed, error) {
	running, err := semver.Parse(b.Version)
	if err != nil {
		return Installed{}, err
	}
	skillsDir := filepath.Join(dir, filepath.FromSlash(SkillsDir))
	linksDir := filepath.Join(dir, filepath.FromSlash(LinksDir))
	installed, err := adpEntries(skillsDir)
	if err != nil {
		return Installed{}, err
	}
	var newest *version
	for _, name := range installed {
		v, ok := installedVersion(filepath.Join(skillsDir, name, "SKILL.md"))
		if ok && semver.Compare(v.parsed, running) > 0 && (newest == nil || semver.Compare(v.parsed, newest.parsed) > 0) {
			newest = &v
		}
	}
	if newest != nil {
		return Installed{}, &DowngradeError{Installed: newest.text, Running: b.Version}
	}
	links, err := adpEntries(linksDir)
	if err != nil {
		return Installed{}, err
	}
	out := Installed{Skills: []string{}, Removed: []string{}, Links: claude || len(links) > 0}

	if err := os.MkdirAll(skillsDir, 0o755); err != nil {
		return Installed{}, err
	}
	var names []string
	for _, s := range b.Skills {
		if err := WriteSkill(skillsDir, s); err != nil {
			return Installed{}, err
		}
		names = append(names, s.Name)
	}
	out.Skills = names
	for _, name := range installed {
		if !slices.Contains(names, name) {
			if err := os.RemoveAll(filepath.Join(skillsDir, name)); err != nil {
				return Installed{}, err
			}
			out.Removed = append(out.Removed, name)
		}
	}
	if err := writeScript(dir, b.Script); err != nil {
		return Installed{}, err
	}
	if !out.Links {
		return out, nil
	}
	if err := os.MkdirAll(linksDir, 0o755); err != nil {
		return Installed{}, err
	}
	for _, name := range links {
		if !slices.Contains(names, name) {
			if err := os.RemoveAll(filepath.Join(linksDir, name)); err != nil {
				return Installed{}, err
			}
		}
	}
	for _, name := range names {
		p := filepath.Join(linksDir, name)
		if err := os.RemoveAll(p); err != nil {
			return Installed{}, err
		}
		if err := os.Symlink(LinkTarget(name), p); err != nil {
			return Installed{}, err
		}
	}
	return out, nil
}

// writeScript writes the install script to .adp/install.sh in the repository
// at dir, executable: first to a temporary file beside it, which is then
// renamed into place. It touches nothing else in .adp/.
func writeScript(dir string, script []byte) error {
	target := filepath.Join(dir, filepath.FromSlash(ScriptPath))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(target), ".install.sh-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // fails once it's renamed
	_, err = tmp.Write(script)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o755); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), target)
}

// adpEntries lists the names of dir's entries named adp-*, sorted; none
// when dir doesn't exist.
func adpEntries(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "adp-") {
			out = append(out, e.Name())
		}
	}
	return out, nil
}

type version struct {
	text   string
	parsed semver.Version
}

// installedVersion reads metadata.adp-version from a SKILL.md; false when
// the file, its frontmatter or the version doesn't parse.
func installedVersion(p string) (version, bool) {
	data, err := os.ReadFile(p)
	if err != nil {
		return version{}, false
	}
	fm, _, err := Frontmatter(data)
	if err != nil {
		return version{}, false
	}
	meta, _ := fm["metadata"].(map[string]any)
	text, _ := meta["adp-version"].(string)
	v, err := semver.Parse(text)
	if err != nil {
		return version{}, false
	}
	return version{text, v}, true
}
