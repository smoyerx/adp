package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/smoyerx/adp/internal/bundle"
)

// claudeAgent runs one prompt with Claude Code, in its job slot's fixture,
// rebuilt for the run, and keeps the run's settings, stream and hook log in
// its own directory under out.
type claudeAgent struct {
	out         string         // the run logs' directory
	fixtures    string         // the fixtures' root, with symlinks resolved
	config      string         // Claude Code's configuration directory
	exe         string         // this program, which serves as the hook
	own         bool           // the developer's own setup
	competitors []bundle.Skill // a pinned set's skills, added to each fixture
}

func (a claudeAgent) Run(ctx context.Context, spec RunSpec) (Recorded, error) {
	runDir := filepath.Join(a.out, fmt.Sprintf("%s-p%02d-r%d", spec.Version.Label, spec.Index+1, spec.Run))
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		return Recorded{}, err
	}
	calls := filepath.Join(runDir, "calls.jsonl")
	if err := os.WriteFile(calls, nil, 0o644); err != nil {
		return Recorded{}, err
	}
	settings, err := hookSettings(a.exe, calls)
	if err != nil {
		return Recorded{}, err
	}
	settingsPath := filepath.Join(runDir, "settings.json")
	if err := os.WriteFile(settingsPath, settings, 0o644); err != nil {
		return Recorded{}, err
	}

	fixture := fixturePath(a.fixtures, spec.Slot)
	state := projectStateDir(a.config, fixture)
	defer os.RemoveAll(state)
	defer os.RemoveAll(fixture)
	if err := resetFixture(fixture, state, spec.Version.Skills, a.competitors); err != nil {
		return Recorded{}, fmt.Errorf("fixture: %w", err)
	}

	streamPath := filepath.Join(runDir, "stream.jsonl")
	stream, err := os.Create(streamPath)
	if err != nil {
		return Recorded{}, err
	}
	cmd := exec.CommandContext(ctx, "claude", claudeArgs(spec, settingsPath, a.own)...)
	cmd.Dir = fixture
	var stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = stream, &stderr
	runErr := cmd.Run()
	if err := stream.Close(); err != nil {
		return Recorded{}, err
	}
	if err := os.WriteFile(filepath.Join(runDir, "stderr.txt"), stderr.Bytes(), 0o644); err != nil {
		return Recorded{}, err
	}
	rec := Recorded{}
	if rec.Stream, err = os.ReadFile(streamPath); err != nil {
		return Recorded{}, err
	}
	if rec.Calls, err = os.ReadFile(calls); err != nil {
		return Recorded{}, err
	}
	// A run stopped at the turn limit exits non-zero, but has a result.
	if runErr != nil && !bytes.Contains(rec.Stream, []byte(`"type":"result"`)) {
		return Recorded{}, fmt.Errorf("claude: %v: %s (logs in %s)", runErr, strings.TrimSpace(stderr.String()), runDir)
	}
	return rec, nil
}

// claudeArgs is the command line of one run. Unless own, it limits the
// competing set to the fixture's skills and the harness's own; with own, the
// developer's own skills, plugins and connectors load too. The hook in
// settings applies either way.
func claudeArgs(spec RunSpec, settings string, own bool) []string {
	args := []string{"-p", spec.Prompt.Query, "--output-format", "stream-json", "--verbose",
		"--max-turns", strconv.Itoa(spec.MaxTurns), "--no-session-persistence", "--settings", settings}
	if !own {
		args = append(args, "--setting-sources", "project", "--strict-mcp-config")
	}
	if spec.Model != "" {
		args = append(args, "--model", spec.Model)
	}
	return args
}

// hookSettings sets this program as a PreToolUse hook matching every tool.
func hookSettings(exe, logPath string) ([]byte, error) {
	command := shellQuote(exe) + " hook --log " + shellQuote(logPath)
	return json.MarshalIndent(map[string]any{
		"hooks": map[string]any{
			"PreToolUse": []any{map[string]any{
				"matcher": "*",
				"hooks":   []any{map[string]any{"type": "command", "command": command}},
			}},
		},
	}, "", "  ")
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// fixturePath is the fixture of a job slot: one fixed path with a neutral
// name, so that every run in the slot has the same working directory, and so
// the same prompt prefix for the harness to cache.
func fixturePath(root string, slot int) string {
	return filepath.Join(root, fmt.Sprintf("project-%d", slot))
}

// claudeConfigDir is Claude Code's configuration directory:
// $CLAUDE_CONFIG_DIR, or ~/.claude.
func claudeConfigDir() (string, error) {
	if dir := os.Getenv("CLAUDE_CONFIG_DIR"); dir != "" {
		return dir, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".claude"), nil
}

// projectStateDir is where Claude Code keeps its per-project state, such as
// auto-memory, for the working directory path: under config's projects/,
// named by the path with every character that isn't a letter or a digit
// replaced by '-'.
func projectStateDir(config, path string) string {
	name := []byte(path)
	for i, c := range name {
		if !('a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9') {
			name[i] = '-'
		}
	}
	return filepath.Join(config, "projects", string(name))
}

// resetFixture rebuilds the fixture at dir from scratch, and removes the
// per-project state Claude Code keeps for it, in state, so that nothing
// carries over from an earlier run in the same slot.
func resetFixture(dir, state string, skills, competitors []bundle.Skill) error {
	for _, p := range []string{dir, state} {
		if err := os.RemoveAll(p); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return makeFixture(dir, skills, competitors)
}

// lockFixtures creates the fixtures' root and takes its lock, so that two
// comparisons never share a slot's fixture. The returned function releases
// it.
func lockFixtures(root string) (func(), error) {
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, err
	}
	lock := filepath.Join(root, ".lock")
	f, err := os.OpenFile(lock, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if errors.Is(err, fs.ErrExist) {
		return nil, fmt.Errorf("the fixtures are locked by %s: another comparison is running, or a stopped one left the lock; remove the file if none is running", lock)
	}
	if err != nil {
		return nil, err
	}
	fmt.Fprintln(f, os.Getpid())
	if err := f.Close(); err != nil {
		return nil, err
	}
	return func() { os.Remove(lock) }, nil
}

// makeFixture makes a run's fixture in dir: a git repository with one
// commit of a one-line README.md, and no remote, holding the skills and any
// competitors in .claude/skills/. Every fixture's commit is the same.
func makeFixture(dir string, skills, competitors []bundle.Skill) error {
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# Project\n"), 0o644); err != nil {
		return err
	}
	env := append(os.Environ(),
		"GIT_AUTHOR_NAME=fixture", "GIT_AUTHOR_EMAIL=fixture@example.com", "GIT_AUTHOR_DATE=2026-01-01T00:00:00Z",
		"GIT_COMMITTER_NAME=fixture", "GIT_COMMITTER_EMAIL=fixture@example.com", "GIT_COMMITTER_DATE=2026-01-01T00:00:00Z")
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"add", "README.md"},
		{"-c", "commit.gpgsign=false", "commit", "-q", "-m", "Start the project"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir, cmd.Env = dir, env
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("git %s: %v: %s", strings.Join(args, " "), err, out)
		}
	}
	out := filepath.Join(dir, ".claude", "skills")
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	for _, s := range append(append([]bundle.Skill{}, skills...), competitors...) {
		if err := bundle.WriteSkill(out, s); err != nil {
			return err
		}
	}
	return nil
}
