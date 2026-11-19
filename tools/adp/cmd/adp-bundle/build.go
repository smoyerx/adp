package main

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing/fstest"

	"adp/internal/cli"
)

const versionPlaceholder = "{{adp-version}}"

var placeholder = regexp.MustCompile(`\{\{[^{}]*\}\}`)

// build builds every skill in src's skills/ into out, and returns the skills'
// names in order. Every skill is put together and checked before anything is
// written, so an error writes nothing.
func build(src fs.FS, version, out string) ([]string, error) {
	if errs := checkCodes(src, cli.Codes(), nonCodes); len(errs) > 0 {
		return nil, joinErrs(errs)
	}
	entries, err := fs.ReadDir(src, "skills")
	if err != nil {
		return nil, err
	}
	built := map[string]fstest.MapFS{}
	var names []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		files, err := assemble(src, name)
		if err != nil {
			return nil, err
		}
		if errs := validate(files, name); len(errs) > 0 {
			return nil, fmt.Errorf("skills/%s: %w", name, joinErrs(errs))
		}
		if err := stamp(files, name, version); err != nil {
			return nil, err
		}
		if errs := validate(files, name); len(errs) > 0 {
			return nil, fmt.Errorf("built %s: %w", name, joinErrs(errs))
		}
		built[name] = files
		names = append(names, name)
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("skills/ holds no skills")
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return nil, err
	}
	for _, name := range names {
		if err := write(built[name], name, out); err != nil {
			return nil, err
		}
	}
	return names, nil
}

// assemble puts one skill together in memory, at its built paths under
// <name>/: the skill's own files, every file in the shared references/, and
// docs/glossary.md as references/glossary.md. A skill file at a shared path is
// an error (ADR-32-copy-references-into-each-skill).
func assemble(src fs.FS, name string) (fstest.MapFS, error) {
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
	if err := add("docs/glossary.md", path.Join(name, "references", "glossary.md")); err != nil {
		return nil, err
	}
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
	fm, _, err := frontmatter(files[name+"/SKILL.md"].Data)
	if err != nil {
		return fmt.Errorf("skills/%s/SKILL.md: %w", name, err)
	}
	if meta, _ := fm["metadata"].(map[string]any); meta["adp-version"] != version {
		return fmt.Errorf("skills/%s/SKILL.md: metadata.adp-version must be %q", name, versionPlaceholder)
	}
	return nil
}

// write writes one built skill to out/<name>: first to a temporary directory
// inside out, which is then renamed into place. It touches nothing else in
// out.
func write(files fstest.MapFS, name, out string) error {
	tmp, err := os.MkdirTemp(out, ".adp-bundle-"+name+"-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		dst := filepath.Join(tmp, "new", filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(dst, files[p].Data, 0o644); err != nil {
			return err
		}
	}
	target := filepath.Join(out, name)
	if _, err := os.Lstat(target); err == nil {
		if err := os.Rename(target, filepath.Join(tmp, "old")); err != nil {
			return err
		}
	}
	return os.Rename(filepath.Join(tmp, "new", name), target)
}
