package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"adp/internal/bundle"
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
