package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/smoyerx/adp/internal/bundle"
)

// CompetingSet is the skills that compete with the adp-* skills in a run.
// The zero value is the default set: the skills built into the harness.
type CompetingSet struct {
	Own    bool         // the developer's own setup
	Pinned *Competitors // a pinned set, added to the default set
}

// Competitors is a pinned competing set, as a --competitors file gives it.
type Competitors struct {
	Name    string   `json:"name"`
	Sources []Source `json:"sources"`
}

// Source is one repository of a pinned set, at one commit, with the skill
// directories it adds.
type Source struct {
	Repo   string   `json:"repo"`
	Commit string   `json:"commit"`
	Skills []string `json:"skills"`
}

var fullCommit = regexp.MustCompile(`^[0-9a-f]{40}$`)

// LoadCompetitors parses a competing-set file. A field it doesn't know is an
// error, and so is a skill named twice.
func LoadCompetitors(data []byte) (*Competitors, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var c Competitors
	if err := dec.Decode(&c); err != nil {
		return nil, fmt.Errorf("competitors: %w", err)
	}
	if c.Name == "" {
		return nil, fmt.Errorf("competitors: name is empty")
	}
	if len(c.Sources) == 0 {
		return nil, fmt.Errorf("competitors: no sources")
	}
	names := map[string]bool{}
	for i, s := range c.Sources {
		bad := func(format string, a ...any) error {
			return fmt.Errorf("competitors: source %d: %s", i+1, fmt.Sprintf(format, a...))
		}
		if s.Repo == "" {
			return nil, bad("repo is empty")
		}
		if !fullCommit.MatchString(s.Commit) {
			return nil, bad("commit %q isn't 40 hex digits in lower case", s.Commit)
		}
		if len(s.Skills) == 0 {
			return nil, bad("no skills")
		}
		for _, p := range s.Skills {
			clean := path.Clean(p)
			if p == "" || path.IsAbs(p) || clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
				return nil, bad("skill %q isn't a relative path in the repository", p)
			}
			name := path.Base(clean)
			if names[name] {
				return nil, bad("a skill named %s is listed twice", name)
			}
			names[name] = true
		}
	}
	return &c, nil
}

// FetchCompetitors gives a pinned set's skills, each named by its directory's
// base name. It fetches each source's commit once into a bare repository
// under cacheDir, and reads the skill directories from there.
func FetchCompetitors(c *Competitors, cacheDir string) ([]bundle.Skill, error) {
	var skills []bundle.Skill
	for _, s := range c.Sources {
		sum := sha256.Sum256([]byte(s.Repo))
		repo := filepath.Join(cacheDir, hex.EncodeToString(sum[:8]))
		if _, err := gitOut(repo, "cat-file", "-e", s.Commit+"^{commit}"); err != nil {
			if err := os.MkdirAll(repo, 0o755); err != nil {
				return nil, err
			}
			if _, err := gitOut(repo, "init", "-q", "--bare"); err != nil {
				return nil, err
			}
			if _, err := gitOut(repo, "fetch", "-q", "--depth", "1", s.Repo, s.Commit); err != nil {
				return nil, fmt.Errorf("fetching %s at %s: %w", s.Repo, s.Commit, err)
			}
		}
		for _, p := range s.Skills {
			dir := path.Clean(p)
			files, err := archive(repo, s.Commit, dir+"/", []string{dir})
			if err != nil {
				return nil, fmt.Errorf("%s at %s: skill %s: %w", s.Repo, s.Commit[:12], dir, err)
			}
			if _, ok := files["SKILL.md"]; !ok {
				return nil, fmt.Errorf("%s at %s: skill %s has no SKILL.md", s.Repo, s.Commit[:12], dir)
			}
			sk := bundle.Skill{Name: path.Base(dir), Files: map[string][]byte{}}
			for name, f := range files {
				sk.Files[name] = f.Data
			}
			skills = append(skills, sk)
		}
	}
	return skills, nil
}

// CheckClash refuses a competitor whose name is an adp-* skill's in either
// version, since one would replace the other in the fixture.
func CheckClash(competitors, before, after []bundle.Skill) error {
	ours := map[string]bool{}
	for _, s := range append(append([]bundle.Skill{}, before...), after...) {
		ours[s.Name] = true
	}
	var clash []string
	for _, s := range competitors {
		if ours[s.Name] {
			clash = append(clash, s.Name)
		}
	}
	if len(clash) > 0 {
		sort.Strings(clash)
		return fmt.Errorf("the competing set has skills named like adp-* skills: %s", joinAnd(clash))
	}
	return nil
}

// describe is the competing set's part of "Ran on", before the skills loaded.
func (s CompetingSet) describe() string {
	switch {
	case s.Own:
		return "the developer's own setup, without `--setting-sources project` or `--strict-mcp-config`, comparable only with their own runs"
	case s.Pinned != nil:
		var parts []string
		for _, src := range s.Pinned.Sources {
			var names []string
			for _, p := range src.Skills {
				names = append(names, path.Base(path.Clean(p)))
			}
			parts = append(parts, fmt.Sprintf("%s at `%s` (%s)", src.Repo, src.Commit[:12], joinAnd(names)))
		}
		return fmt.Sprintf("pinned set `%s`, on the default set: %s", s.Pinned.Name, strings.Join(parts, "; "))
	}
	return "default, `--setting-sources project` and `--strict-mcp-config`"
}
