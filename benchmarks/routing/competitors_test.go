package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/smoyerx/adp/internal/bundle"
)

const pinned40 = "0123456789abcdef0123456789abcdef01234567"

func TestLoadCompetitors(t *testing.T) {
	c, err := LoadCompetitors([]byte(`{"name": "spec-kit", "sources": [
		{"repo": "https://example.com/a.git", "commit": "` + pinned40 + `", "skills": ["skills/plan", "tasks"]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if c.Name != "spec-kit" || len(c.Sources) != 1 || c.Sources[0].Commit != pinned40 ||
		strings.Join(c.Sources[0].Skills, ",") != "skills/plan,tasks" {
		t.Errorf("parsed %+v", c)
	}

	src := func(repo, commit, skills string) string {
		return `{"repo": "` + repo + `", "commit": "` + commit + `", "skills": [` + skills + `]}`
	}
	ok := src("https://example.com/a.git", pinned40, `"skills/plan"`)
	cases := []struct{ name, json, want string }{
		{"not JSON", `{`, "competitors"},
		{"unknown field", `{"name": "x", "sources": [` + ok + `], "extra": 1}`, "unknown field"},
		{"no name", `{"name": "", "sources": [` + ok + `]}`, "name is empty"},
		{"no sources", `{"name": "x", "sources": []}`, "no sources"},
		{"no repo", `{"name": "x", "sources": [` + src("", pinned40, `"a"`) + `]}`, "repo is empty"},
		{"short commit", `{"name": "x", "sources": [` + src("r", "abc123", `"a"`) + `]}`, "40 hex digits"},
		{"upper-case commit", `{"name": "x", "sources": [` + src("r", strings.ToUpper(pinned40), `"a"`) + `]}`, "40 hex digits"},
		{"no skills", `{"name": "x", "sources": [` + src("r", pinned40, ``) + `]}`, "no skills"},
		{"empty skill", `{"name": "x", "sources": [` + src("r", pinned40, `""`) + `]}`, "isn't a relative path"},
		{"absolute skill", `{"name": "x", "sources": [` + src("r", pinned40, `"/etc/x"`) + `]}`, "isn't a relative path"},
		{"skill outside", `{"name": "x", "sources": [` + src("r", pinned40, `"a/../../b"`) + `]}`, "isn't a relative path"},
		{"same name twice", `{"name": "x", "sources": [` + src("r", pinned40, `"a/plan"`) + `, ` + src("s", pinned40, `"b/plan"`) + `]}`, "plan is listed twice"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := LoadCompetitors([]byte(c.json))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("error %v, want one containing %q", err, c.want)
			}
		})
	}
}

// competitorRepo makes a git repository with two commits of a skill at
// skills/plan, and returns its file:// URL and both commits.
func competitorRepo(t *testing.T) (url, first, second string) {
	t.Helper()
	repo := t.TempDir()
	write := func(p, s string) {
		dst := filepath.Join(repo, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dst, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("skills/plan/SKILL.md", "---\nname: plan\ndescription: Plans work.\n---\n")
	write("skills/plan/references/how.md", "How.\n")
	write("skills/notes/README.md", "Not a skill.\n")
	git(t, repo, "init", "-q")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-qm", "one")
	first = git(t, repo, "rev-parse", "HEAD")
	write("skills/plan/SKILL.md", "---\nname: plan\ndescription: Edited.\n---\n")
	git(t, repo, "commit", "-qam", "two")
	second = git(t, repo, "rev-parse", "HEAD")
	return "file://" + filepath.ToSlash(repo), first, second
}

func TestFetchCompetitors(t *testing.T) {
	url, first, _ := competitorRepo(t)
	cache := t.TempDir()
	c := &Competitors{Name: "toolkit", Sources: []Source{{Repo: url, Commit: first, Skills: []string{"skills/plan"}}}}
	skills, err := FetchCompetitors(c, cache)
	if err != nil {
		t.Fatal(err)
	}
	if len(skills) != 1 || skills[0].Name != "plan" {
		t.Fatalf("skills %v, want plan", skills)
	}
	if got := string(skills[0].Files["SKILL.md"]); !strings.Contains(got, "Plans work.") {
		t.Errorf("SKILL.md %q, want the pinned commit's", got)
	}
	if got := string(skills[0].Files["references/how.md"]); got != "How.\n" {
		t.Errorf("references/how.md %q", got)
	}

	// A second fetch reads the cache, even with the source gone.
	if err := os.RemoveAll(strings.TrimPrefix(url, "file://")); err != nil {
		t.Fatal(err)
	}
	again, err := FetchCompetitors(c, cache)
	if err != nil {
		t.Fatalf("from the cache: %v", err)
	}
	if len(again) != 1 || string(again[0].Files["SKILL.md"]) != string(skills[0].Files["SKILL.md"]) {
		t.Errorf("from the cache: %v", again)
	}
}

func TestFetchCompetitorsRefuses(t *testing.T) {
	url, first, _ := competitorRepo(t)
	for _, c := range []struct{ name, skill, want string }{
		{"missing directory", "skills/none", "skills/none"},
		{"no SKILL.md", "skills/notes", "no SKILL.md"},
	} {
		t.Run(c.name, func(t *testing.T) {
			set := &Competitors{Name: "x", Sources: []Source{{Repo: url, Commit: first, Skills: []string{c.skill}}}}
			_, err := FetchCompetitors(set, t.TempDir())
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("error %v, want one containing %q", err, c.want)
			}
		})
	}
	set := &Competitors{Name: "x", Sources: []Source{{Repo: url, Commit: pinned40, Skills: []string{"skills/plan"}}}}
	if _, err := FetchCompetitors(set, t.TempDir()); err == nil {
		t.Error("no error for a commit the repository doesn't have")
	}
}

func TestCheckClash(t *testing.T) {
	before := []bundle.Skill{skill("adp-list", "Shows status.")}
	after := []bundle.Skill{skill("adp-list", "Shows status."), skill("adp-new", "New.")}
	if err := CheckClash([]bundle.Skill{skill("plan", "Plans.")}, before, after); err != nil {
		t.Errorf("error %v for no clash", err)
	}
	for _, name := range []string{"adp-list", "adp-new"} {
		err := CheckClash([]bundle.Skill{skill(name, "Clashes.")}, before, after)
		if err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("error %v, want a clash with %s", err, name)
		}
	}
}

func TestRanOnOwnSetup(t *testing.T) {
	c, err := compare(context.Background(), recordedAgent{t, func(RunSpec) string { return "skill-closeout" }},
		Options{Runs: 1, Jobs: 1, MaxTurns: 4, Set: CompetingSet{Own: true}},
		testVersion("before"), testVersion("after"), Selection{Prompts: []Prompt{base}, Total: 1, All: true})
	if err != nil {
		t.Fatal(err)
	}
	want := "- **Competing set:** the developer's own setup, without `--setting-sources project` or `--strict-mcp-config`, comparable only with their own runs; 5 skills loaded before, 5 after\n"
	if md := Markdown(c); !strings.Contains(md, want) {
		t.Errorf("output lacks %q:\n%s", want, md)
	}
}

func TestRanOnPinned(t *testing.T) {
	set := &Competitors{Name: "sdd", Sources: []Source{
		{Repo: "https://example.com/a.git", Commit: pinned40, Skills: []string{"skills/plan", "skills/tasks"}},
		{Repo: "https://example.com/b.git", Commit: strings.Repeat("f", 40), Skills: []string{"spec"}},
	}}
	c, err := compare(context.Background(), recordedAgent{t, func(RunSpec) string { return "skill-closeout" }},
		Options{Runs: 1, Jobs: 1, MaxTurns: 4, Set: CompetingSet{Pinned: set}},
		testVersion("before"), testVersion("after"), Selection{Prompts: []Prompt{base}, Total: 1, All: true})
	if err != nil {
		t.Fatal(err)
	}
	want := "- **Competing set:** pinned set `sdd`, on the default set: https://example.com/a.git at `0123456789ab` (plan and tasks); https://example.com/b.git at `ffffffffffff` (spec); 5 skills loaded before, 5 after\n"
	if md := Markdown(c); !strings.Contains(md, want) {
		t.Errorf("output lacks %q:\n%s", want, md)
	}
}

func TestParseFlags(t *testing.T) {
	f, err := parseFlags([]string{"--before", "origin/main", "--own-setup"})
	if err != nil || !f.ownSetup || f.before != "origin/main" || f.runs != 1 || f.maxTurns != 4 || f.jobs != 4 {
		t.Errorf("flags %+v, err %v", f, err)
	}
	if f, err := parseFlags([]string{"--before", "x", "--competitors", "set.json"}); err != nil || f.competitors != "set.json" {
		t.Errorf("flags %+v, err %v", f, err)
	}
	if f, err := parseFlags([]string{"--before", "x", "--after-only"}); err != nil || !f.afterOnly {
		t.Errorf("flags %+v, err %v", f, err)
	}
	for _, args := range [][]string{
		{"--before", "x", "--own-setup", "--competitors", "set.json"},
		{"--own-setup"},
		{"--after-only"},
		{"--before", "x", "--runs", "0"},
		{"--before", "x", "extra"},
	} {
		if _, err := parseFlags(args); err == nil {
			t.Errorf("no error for %v", args)
		}
	}
}
