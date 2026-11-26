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

// Exec is Commands with the real git, go build and go test.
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

func (Exec) Build(ctx context.Context, dir, out string) error {
	cmd := exec.CommandContext(ctx, "go", "build", "-o", out, "./cmd/adp")
	cmd.Dir = dir
	if b, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(b)))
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

func (e Exec) Suite(ctx context.Context, dir, suite string, add []string) Outcome {
	pkg, ok := Suites[suite]
	if !ok {
		return Infra("no suite %q", suite)
	}
	cmd := exec.CommandContext(ctx, "go", "test", "-count=1", "-timeout", "45m", "-tags", suite, "-json", "-v", pkg)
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
