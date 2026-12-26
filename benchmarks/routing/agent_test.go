package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/smoyerx/adp/internal/bundle"
)

func TestFixture(t *testing.T) {
	skills := []bundle.Skill{skill("adp-list", "Shows status."), skill("adp-pr", "Opens a PR.")}
	a, b := t.TempDir(), t.TempDir()
	for _, dir := range []string{a, b} {
		if err := makeFixture(dir, skills, nil); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"adp-list", "adp-pr"} {
		if _, err := os.Stat(filepath.Join(a, ".claude", "skills", name, "SKILL.md")); err != nil {
			t.Error(err)
		}
	}
	if remotes := git(t, a, "remote"); remotes != "" {
		t.Errorf("remotes %q, want none", remotes)
	}
	if status := git(t, a, "status", "--porcelain", "--", "README.md"); status != "" {
		t.Errorf("README.md isn't committed: %q", status)
	}
	// Every fixture is the same repository, but for its skills.
	if ha, hb := git(t, a, "rev-parse", "HEAD"), git(t, b, "rev-parse", "HEAD"); ha != hb {
		t.Errorf("fixtures' commits differ: %s, %s", ha, hb)
	}
}

func TestHookSettings(t *testing.T) {
	data, err := hookSettings("/path/with space/routing", "/out/it's/calls.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	var s struct {
		Hooks map[string][]struct {
			Matcher string `json:"matcher"`
			Hooks   []struct {
				Type, Command string
			} `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatal(err)
	}
	pre := s.Hooks["PreToolUse"]
	if len(s.Hooks) != 1 || len(pre) != 1 || pre[0].Matcher != "*" || len(pre[0].Hooks) != 1 {
		t.Fatalf("settings %s, want one PreToolUse hook matching every tool", data)
	}
	want := `'/path/with space/routing' hook --log '/out/it'\''s/calls.jsonl'`
	if got := pre[0].Hooks[0].Command; got != want {
		t.Errorf("command %q, want %q", got, want)
	}
}

func TestClaudeArgs(t *testing.T) {
	args := claudeArgs(RunSpec{Prompt: base, MaxTurns: 7, Model: "claude-opus-5-5"}, "/run/settings.json", false)
	want := []string{"-p", base.Query, "--output-format", "stream-json", "--verbose", "--max-turns", "7",
		"--no-session-persistence", "--settings", "/run/settings.json", "--setting-sources", "project",
		"--strict-mcp-config", "--model", "claude-opus-5-5"}
	if !slices.Equal(args, want) {
		t.Errorf("args\n%v\nwant\n%v", args, want)
	}
	if args := claudeArgs(RunSpec{Prompt: base, MaxTurns: 7}, "s", false); slices.Contains(args, "--model") {
		t.Errorf("args %v pass --model with none given", strings.Join(args, " "))
	}
}

func TestFixtureCompetitors(t *testing.T) {
	dir := t.TempDir()
	competitor := bundle.Skill{Name: "plan", Files: map[string][]byte{"SKILL.md": []byte("x"), "references/how.md": []byte("y")}}
	if err := makeFixture(dir, []bundle.Skill{skill("adp-list", "Shows status.")}, []bundle.Skill{competitor}); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"adp-list/SKILL.md", "plan/SKILL.md", "plan/references/how.md"} {
		if _, err := os.Stat(filepath.Join(dir, ".claude", "skills", filepath.FromSlash(p))); err != nil {
			t.Error(err)
		}
	}
}

func TestClaudeArgsOwnSetup(t *testing.T) {
	args := claudeArgs(RunSpec{Prompt: base, MaxTurns: 7}, "/run/settings.json", true)
	want := []string{"-p", base.Query, "--output-format", "stream-json", "--verbose", "--max-turns", "7",
		"--no-session-persistence", "--settings", "/run/settings.json"}
	if !slices.Equal(args, want) {
		t.Errorf("args\n%v\nwant\n%v", args, want)
	}
}

func TestFixturePath(t *testing.T) {
	if got, want := fixturePath("/root", 2), filepath.Join("/root", "project-2"); got != want {
		t.Errorf("fixturePath %q, want %q", got, want)
	}
}

func TestProjectStateDir(t *testing.T) {
	got := projectStateDir("/c", "/tmp/routing-fixtures/project-1")
	if want := filepath.Join("/c", "projects", "-tmp-routing-fixtures-project-1"); got != want {
		t.Errorf("projectStateDir %q, want %q", got, want)
	}
	if got := projectStateDir("/c", "/a/b.c_d e"); got != filepath.Join("/c", "projects", "-a-b-c-d-e") {
		t.Errorf("projectStateDir %q, want every character that isn't a letter or digit as -", got)
	}
}

func TestResetFixture(t *testing.T) {
	root, config := t.TempDir(), t.TempDir()
	fixture := fixturePath(root, 1)
	state := projectStateDir(config, fixture)
	for _, dir := range []string{fixture, filepath.Join(state, "memory")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(fixture, "stray.txt"), []byte("left over"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(state, "memory", "MEMORY.md"), []byte("- a memory"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := resetFixture(fixture, state, []bundle.Skill{skill("adp-list", "Shows status.")}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(fixture, "stray.txt")); !os.IsNotExist(err) {
		t.Errorf("stray.txt survived the reset: %v", err)
	}
	if _, err := os.Stat(filepath.Join(fixture, ".claude", "skills", "adp-list", "SKILL.md")); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(state); !os.IsNotExist(err) {
		t.Errorf("the per-project state survived the reset: %v", err)
	}
}

func TestLockFixtures(t *testing.T) {
	root := filepath.Join(t.TempDir(), "fixtures")
	unlock, err := lockFixtures(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lockFixtures(root); err == nil || !strings.Contains(err.Error(), "another comparison") {
		t.Errorf("second lock: %v, want the other-comparison hint", err)
	}
	unlock()
	unlock2, err := lockFixtures(root)
	if err != nil {
		t.Fatalf("lock after unlock: %v", err)
	}
	unlock2()
}
