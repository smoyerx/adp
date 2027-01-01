// Package bundle builds ADP's skills for one version, in memory, with the
// install script, and installs them into a repository (#3's design, The
// bundle and adp install). adp install writes what Build gives, and adp check
// compares a repository's committed files with it, so the two can't drift.
package bundle

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing/fstest"
)

const versionPlaceholder = "{{adp-version}}"

var placeholder = regexp.MustCompile(`\{\{[^{}]*\}\}`)

// Bundle is what one version installs: its skills and the install script.
type Bundle struct {
	Version string
	Skills  []Skill // in name order
	Script  []byte  // install.sh, the same bytes in every copy of it
}

// Skill is one built skill: its directory's name, such as adp-list, and its
// files by their slash-separated paths inside that directory, such as
// SKILL.md and references/cli.md.
type Skill struct {
	Name  string
	Files map[string][]byte
}

// Paths returns the skill's file paths, sorted.
func (s Skill) Paths() []string {
	out := make([]string, 0, len(s.Files))
	for p := range s.Files {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// Build builds what version installs: every skill in src's skills/, by
// BuildSkills, and src's install.sh as it is.
func Build(src fs.FS, version string) (Bundle, error) {
	skills, err := BuildSkills(src, version)
	if err != nil {
		return Bundle{}, err
	}
	script, err := fs.ReadFile(src, "install.sh")
	if err != nil {
		return Bundle{}, err
	}
	return Bundle{Version: version, Skills: skills, Script: script}, nil
}

// BuildSkills builds every skill in src's skills/ at version, in name order,
// from a source that needs no install.sh, such as an earlier commit's: each
// skill's own files, a copy of every file in the shared references/, and
// ADP's vocabulary from devdocs/glossary.md as references/glossary.md (ADR
// 209-copy-references-and-vocabulary-into-each-skill), with every
// {{adp-version}} stamped.
// Each skill is validated before and after stamping.
func BuildSkills(src fs.FS, version string) ([]Skill, error) {
	entries, err := fs.ReadDir(src, "skills")
	if err != nil {
		return nil, err
	}
	var skills []Skill
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		files, err := Assemble(src, name)
		if err != nil {
			return nil, err
		}
		if errs := Validate(files, name); len(errs) > 0 {
			return nil, fmt.Errorf("skills/%s: %w", name, joinErrs(errs))
		}
		if err := stamp(files, name, version); err != nil {
			return nil, err
		}
		if errs := Validate(files, name); len(errs) > 0 {
			return nil, fmt.Errorf("built %s: %w", name, joinErrs(errs))
		}
		s := Skill{Name: name, Files: map[string][]byte{}}
		for p, f := range files {
			s.Files[strings.TrimPrefix(p, name+"/")] = f.Data
		}
		skills = append(skills, s)
	}
	if len(skills) == 0 {
		return nil, fmt.Errorf("skills/ holds no skills")
	}
	return skills, nil
}

// Assemble puts one skill together in memory, unstamped, at its built paths
// under <name>/: the skill's own files, every file in the shared references/,
// and ADP's vocabulary from devdocs/glossary.md, by Vocabulary, as
// references/glossary.md. A skill file at a shared path is an error (ADR
// 209-copy-references-and-vocabulary-into-each-skill).
func Assemble(src fs.FS, name string) (fstest.MapFS, error) {
	files := fstest.MapFS{}
	add := func(from, to string) error {
		if _, ok := files[to]; ok {
			return fmt.Errorf("skills/%s has its own %s, which the shared references/ also has", name, strings.TrimPrefix(to, name+"/"))
		}
		data, err := fs.ReadFile(src, from)
		if err != nil {
			return err
		}
		files[to] = &fstest.MapFile{Data: data, Mode: 0o644}
		return nil
	}
	walk := func(root, prefix string) error {
		return fs.WalkDir(src, root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			return add(p, path.Join(name, prefix, strings.TrimPrefix(p, root+"/")))
		})
	}
	if err := walk("skills/"+name, ""); err != nil {
		return nil, err
	}
	if err := walk("references", "references"); err != nil {
		return nil, err
	}
	to := path.Join(name, "references", "glossary.md")
	if _, ok := files[to]; ok {
		return nil, fmt.Errorf("skills/%s has its own references/glossary.md, which the build writes", name)
	}
	glossary, err := fs.ReadFile(src, "devdocs/glossary.md")
	if err != nil {
		return nil, err
	}
	vocabulary, err := Vocabulary(glossary)
	if err != nil {
		return nil, fmt.Errorf("devdocs/glossary.md: %w", err)
	}
	files[to] = &fstest.MapFile{Data: vocabulary, Mode: 0o644}
	return files, nil
}

// stamp puts the version into every Markdown file of a skill, SKILL.md and
// its references/ copies alike: every {{adp-version}}, including the one
// SKILL.md's metadata.adp-version must hold. Any other placeholder is an
// error.
func stamp(files fstest.MapFS, name, version string) error {
	for p, f := range files {
		if !strings.HasSuffix(p, ".md") {
			continue
		}
		data := bytes.ReplaceAll(f.Data, []byte(versionPlaceholder), []byte(version))
		if left := placeholder.FindAll(data, -1); len(left) > 0 {
			return fmt.Errorf("skills/%s: %s: unknown placeholder %s", name, strings.TrimPrefix(p, name+"/"), bytes.Join(left, []byte(", ")))
		}
		f.Data = data
	}
	fm, _, err := Frontmatter(files[name+"/SKILL.md"].Data)
	if err != nil {
		return fmt.Errorf("skills/%s/SKILL.md: %w", name, err)
	}
	if meta, _ := fm["metadata"].(map[string]any); meta["adp-version"] != version {
		return fmt.Errorf("skills/%s/SKILL.md: metadata.adp-version must be %q", name, versionPlaceholder)
	}
	return nil
}

// WriteSkill writes one skill to out/<name>: first to a temporary directory
// inside out, which is then renamed into place, replacing any entry there.
// It touches nothing else in out.
func WriteSkill(out string, s Skill) error {
	tmp, err := os.MkdirTemp(out, ".adp-"+s.Name+"-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	for _, p := range s.Paths() {
		dst := filepath.Join(tmp, "new", filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(dst, s.Files[p], 0o644); err != nil {
			return err
		}
	}
	target := filepath.Join(out, s.Name)
	if _, err := os.Lstat(target); err == nil {
		if err := os.Rename(target, filepath.Join(tmp, "old")); err != nil {
			return err
		}
	}
	return os.Rename(filepath.Join(tmp, "new"), target)
}

func joinErrs(errs []error) error {
	msgs := make([]string, len(errs))
	for i, e := range errs {
		msgs[i] = e.Error()
	}
	return errors.New(strings.Join(msgs, "; "))
}
