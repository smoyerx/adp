package main

import (
	"archive/tar"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing/fstest"

	"github.com/smoyerx/adp/internal/bundle"
)

// benchVersion stamps both versions alike, so only their source differs.
const benchVersion = "0.0.0-benchmark"

// sourcePaths are the bundle's source, relative to the directory that holds
// skills/ (the repository root here).
var sourcePaths = []string{"skills", "references", glossaryPath}

const glossaryPath = "devdocs/glossary.md"

// VersionAt builds the skills in dir's source at a git ref, or in its
// working tree when ref is "". A ref's source is extracted under dir's own
// prefix in its repository, so nothing names where dir lives.
func VersionAt(dir, label, ref string) (*Version, error) {
	var src fs.FS
	var desc string
	if ref == "" {
		head, err := gitOut(dir, "rev-parse", "HEAD")
		if err != nil {
			return nil, err
		}
		status, err := gitOut(dir, append([]string{"status", "--porcelain", "--"}, sourcePaths...)...)
		if err != nil {
			return nil, err
		}
		desc = "the working tree (" + head[:12]
		if status != "" {
			desc += ", with uncommitted changes"
		}
		desc += ")"
		src = os.DirFS(dir)
	} else {
		commit, err := gitOut(dir, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
		if err != nil {
			return nil, fmt.Errorf("%s: %q isn't a commit in this repository", label, ref)
		}
		desc = "`" + ref + "` (" + commit[:12] + ")"
		if src, err = sourceAt(dir, commit); err != nil {
			return nil, fmt.Errorf("%s: %w", label, err)
		}
	}
	skills, err := bundle.BuildSkills(src, benchVersion)
	if err != nil {
		return nil, fmt.Errorf("%s: building the skills: %w", label, err)
	}
	return &Version{Label: label, Desc: desc, Skills: skills}, nil
}

// sourceAt reads the bundle's source at commit with git archive.
func sourceAt(dir, commit string) (fs.FS, error) {
	prefix, err := gitOut(dir, "rev-parse", "--show-prefix")
	if err != nil {
		return nil, err
	}
	top, err := gitOut(dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, err
	}
	// A commit from before ADP's tree moved to the repository root
	// (ADR-289-adp-lives-in-its-own-repository), such as an earlier
	// release's tag, has the source under formerPrefix instead.
	if _, err := gitOut(top, "cat-file", "-e", commit+":"+prefix+"skills"); err != nil {
		if _, ferr := gitOut(top, "cat-file", "-e", commit+":"+formerPrefix+"skills"); ferr == nil {
			prefix = formerPrefix
		}
	}
	// A commit from before ADP's documents moved to devdocs/
	// (ADR-390-keep-documents-in-devdocs) has the glossary at
	// formerGlossaryPath instead.
	glossary := glossaryPath
	if _, err := gitOut(top, "cat-file", "-e", commit+":"+prefix+glossaryPath); err != nil {
		glossary = formerGlossaryPath
	}
	var paths []string
	for _, p := range sourcePaths {
		if p == glossaryPath {
			p = glossary
		}
		paths = append(paths, prefix+p)
	}
	files, err := archive(top, commit, prefix, paths)
	if err != nil {
		return nil, err
	}
	if glossary != glossaryPath {
		// Today's bundle code reads it at the new path.
		files[glossaryPath] = files[glossary]
		delete(files, glossary)
	}
	return files, nil
}

// formerPrefix is where the bundle's source sat before ADP's tree moved to
// the repository root.
const formerPrefix = "tools/adp/"

// formerGlossaryPath is where the glossary sat, up to and including
// v0.1.0-rc.11, before ADP's documents moved to devdocs/.
const formerGlossaryPath = "docs/glossary.md"

// archive reads the files under paths at commit in the repository at dir,
// with git archive, each named without prefix.
func archive(dir, commit, prefix string, paths []string) (fstest.MapFS, error) {
	cmd := exec.Command("git", append([]string{"archive", "--format=tar", commit, "--"}, paths...)...)
	cmd.Dir = dir
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("git archive %s: %v: %s", commit, err, strings.TrimSpace(stderr.String()))
	}
	files := fstest.MapFS{}
	tr := tar.NewReader(&out)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		if h.Typeflag != tar.TypeReg {
			continue
		}
		data, err := io.ReadAll(tr)
		if err != nil {
			return nil, err
		}
		files[strings.TrimPrefix(h.Name, prefix)] = &fstest.MapFile{Data: data, Mode: 0o644}
	}
	return files, nil
}

func gitOut(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(string(out)), nil
}

var skillMention = regexp.MustCompile(`\badp-[a-z0-9]+(?:-[a-z0-9]+)*`)

// Affected gives the skills a change between two versions affects: each
// skill whose description it edits or that it adds, and each skill an
// edited or added skill's description names, in either version. A change
// to a skill's body affects nothing.
func Affected(before, after []bundle.Skill) ([]string, error) {
	b, err := descriptions(before)
	if err != nil {
		return nil, err
	}
	a, err := descriptions(after)
	if err != nil {
		return nil, err
	}
	affected := map[string]bool{}
	for name, desc := range a {
		old, ok := b[name]
		if ok && old == desc {
			continue
		}
		affected[name] = true
		for _, d := range []string{old, desc} {
			for _, m := range skillMention.FindAllString(d, -1) {
				if _, inB := b[m]; inB {
					affected[m] = true
				} else if _, inA := a[m]; inA {
					affected[m] = true
				}
			}
		}
	}
	var out []string
	for name := range affected {
		out = append(out, name)
	}
	sort.Strings(out)
	return out, nil
}

func descriptions(skills []bundle.Skill) (map[string]string, error) {
	out := map[string]string{}
	for _, s := range skills {
		fm, _, err := bundle.Frontmatter(s.Files["SKILL.md"])
		if err != nil {
			return nil, fmt.Errorf("%s: %w", s.Name, err)
		}
		desc, _ := fm["description"].(string)
		out[s.Name] = desc
	}
	return out, nil
}

// Select gives the prompts a comparison runs: with all, every prompt;
// otherwise each whose expected skill is affected, each near-miss with an
// affected skill in among, and the whole must-stay-quiet group.
func Select(prompts []Prompt, affected []string, all bool) Selection {
	sel := Selection{Total: len(prompts), Affected: affected, All: all}
	for _, p := range prompts {
		take := all || p.Group == mustStayQuiet || slices.Contains(affected, p.expected())
		for _, s := range p.Among {
			take = take || slices.Contains(affected, s)
		}
		if take {
			sel.Prompts = append(sel.Prompts, p)
		}
	}
	return sel
}
