package remote

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

// Exec is Commands with the real git, adp and go test.
type Exec struct {
	Log io.Writer // the suites' output, as text; nil discards it
}

// pushAuthEnv gives git the token as an HTTP header through its
// environment, so it is in neither the remote's URL nor git's arguments.
func pushAuthEnv(token string) []string {
	basic := base64.StdEncoding.EncodeToString([]byte("x-access-token:" + token))
	return []string{"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=http.extraHeader", "GIT_CONFIG_VALUE_0=Authorization: basic " + basic}
}

// Push makes commit in a temporary repository, on Base's head fetched from
// remote when Base isn't empty, and pushes it to Branch.
func (Exec) Push(ctx context.Context, remote, token string, commit Commit) error {
	dir, err := os.MkdirTemp("", "adp-remote-commit-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	env := append(os.Environ(), "GIT_TERMINAL_PROMPT=0",
		"GIT_AUTHOR_NAME=adp-remote", "GIT_AUTHOR_EMAIL=adp-remote@users.noreply.github.com",
		"GIT_COMMITTER_NAME=adp-remote", "GIT_COMMITTER_EMAIL=adp-remote@users.noreply.github.com")
	git := func(args ...string) error {
		cmd := exec.CommandContext(ctx, "git", args...)
		cmd.Dir, cmd.Env = dir, env
		if args[0] == "push" || args[0] == "fetch" {
			cmd.Env = append(cmd.Env, pushAuthEnv(token)...)
		}
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("git %s: %v: %s", args[0], err, strings.TrimSpace(string(out)))
		}
		return nil
	}
	if err := git("init", "-q", "-b", commit.Branch); err != nil {
		return err
	}
	if commit.Base != "" {
		if err := git("fetch", "-q", "--no-tags", remote, commit.Base); err != nil {
			return err
		}
		if err := git("switch", "-q", "-C", commit.Branch, "FETCH_HEAD"); err != nil {
			return err
		}
	}
	if err := os.CopyFS(dir, commit.Files); err != nil {
		return err
	}
	for _, args := range [][]string{
		{"add", "-A"},
		{"commit", "-q", "-m", commit.Message},
		{"push", "-q", remote, "HEAD:refs/heads/" + commit.Branch},
	} {
		if err := git(args...); err != nil {
			return err
		}
	}
	return nil
}

// Install logs the build's adp --version, then runs its adp install
// --claude into dir.
func (e Exec) Install(ctx context.Context, bin, dir string) error {
	log := e.Log
	if log == nil {
		log = io.Discard
	}
	for _, args := range [][]string{{"--version"}, {"install", "--claude", dir}} {
		out, err := exec.CommandContext(ctx, bin, args...).CombinedOutput()
		if err != nil {
			return fmt.Errorf("adp %s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
		}
		fmt.Fprintf(log, "adp %s: %s\n", strings.Join(args, " "), strings.TrimSpace(string(out)))
	}
	return nil
}

// suiteEnv is the process's environment without the Apps' keys, with add.
func suiteEnv(add []string) []string {
	var env []string
	for _, kv := range os.Environ() {
		if name, _, _ := strings.Cut(kv, "="); !strings.HasSuffix(name, "_APP_KEY") {
			env = append(env, kv)
		}
	}
	return append(env, add...)
}

// suiteArgs is the go command that runs suite's package pkg. Its parallel
// tests, TestLive's read-only commands, run eight at a time, whatever the
// runner's CPU count (#204's design, A PR's live run within its budget).
func suiteArgs(suite, pkg string) []string {
	return []string{"test", "-count=1", "-timeout", "45m", "-parallel", "8", "-tags", suite, "-json", "-v", pkg}
}

func (e Exec) Suite(ctx context.Context, dir, suite string, add []string) Outcome {
	pkg, ok := Suites[suite]
	if !ok {
		return Infra("no suite %q", suite)
	}
	cmd := exec.CommandContext(ctx, "go", suiteArgs(suite, pkg)...)
	cmd.Dir, cmd.Env = dir, suiteEnv(add)
	var out bytes.Buffer
	log := e.Log
	if log == nil {
		log = io.Discard
	}
	cmd.Stdout = io.MultiWriter(&out, textOf(log))
	cmd.Stderr = log
	err := cmd.Run()
	return SuiteOutcome(&out, err)
}

// textOf writes the Output of each go test -json line it is given to w, so
// the run's log reads as go test -v would.
func textOf(w io.Writer) io.Writer { return &jsonText{w: w} }

type jsonText struct {
	w   io.Writer
	buf []byte
}

func (j *jsonText) Write(p []byte) (int, error) {
	j.buf = append(j.buf, p...)
	for {
		i := bytes.IndexByte(j.buf, '\n')
		if i < 0 {
			return len(p), nil
		}
		var e event
		if json.Unmarshal(j.buf[:i], &e) == nil {
			io.WriteString(j.w, e.Output)
		}
		j.buf = j.buf[i+1:]
	}
}
