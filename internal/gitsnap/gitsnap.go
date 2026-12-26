// Package gitsnap reads git facts from the default branch's head commit, as
// GitHub reports it, never from the working tree or any local ref. Its only
// change to a clone is adding the objects of that commit (spec §2.9).
package gitsnap

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/smoyerx/adp/internal/model"
)

// ErrNotClone means the working directory isn't inside a git clone.
var ErrNotClone = errors.New("not inside a git clone: run adp from a clone of the repository")

// run runs git in dir and returns its stdout. Git never prompts.
func run(ctx context.Context, dir string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("git %s: %s", args[0], msg)
	}
	return stdout.Bytes(), nil
}

// RequireClone fails unless dir is inside a full (not shallow) clone.
func RequireClone(ctx context.Context, dir string) error {
	if _, err := run(ctx, dir, "rev-parse", "--git-dir"); err != nil {
		return ErrNotClone
	}
	out, err := run(ctx, dir, "rev-parse", "--is-shallow-repository")
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(out)) == "true" {
		return errors.New("this is a shallow clone; adp list needs a full clone, since fetching into a shallow one would change it")
	}
	return nil
}

// Paths lists every file path in repo.HeadOID, fetching that commit from
// the repository's remote first if the clone doesn't have it.
func Paths(ctx context.Context, dir string, repo model.Repo) ([]string, error) {
	remote, err := FindRemote(ctx, dir, repo)
	if err != nil {
		return nil, err
	}
	if _, err := run(ctx, dir, "cat-file", "-e", repo.HeadOID+"^{commit}"); err != nil {
		_, err = run(ctx, dir,
			"-c", "gc.auto=0", "-c", "maintenance.auto=false", "-c", "fetch.writeCommitGraph=false",
			"fetch", "--no-write-fetch-head", "--no-tags", "--no-recurse-submodules", "--no-auto-maintenance",
			remote, repo.HeadOID)
		if err != nil {
			return nil, fmt.Errorf("couldn't fetch %s's head commit %s from remote %q: %w", repo.DefaultBranch, repo.HeadOID, remote, err)
		}
	}
	out, err := run(ctx, dir, "ls-tree", "-r", "-z", "--full-tree", "--name-only", repo.HeadOID)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, p := range strings.Split(string(out), "\x00") {
		if p != "" {
			paths = append(paths, p)
		}
	}
	sort.Strings(paths)
	return paths, nil
}

// Contents reads the given files at repo.HeadOID, which Paths has made
// sure the clone has, through one `git cat-file --batch`. A path that isn't
// a file in that commit is left out of the map.
func Contents(ctx context.Context, dir string, repo model.Repo, paths []string) (map[string][]byte, error) {
	files := map[string][]byte{}
	if len(paths) == 0 {
		return files, nil
	}
	var in bytes.Buffer
	// A path with a newline can't be named on cat-file's input; ADP never
	// asks for one, so it is left out.
	paths = slices.DeleteFunc(slices.Clone(paths), func(p string) bool { return strings.Contains(p, "\n") })
	for _, p := range paths {
		fmt.Fprintf(&in, "%s:%s\n", repo.HeadOID, p)
	}
	cmd := exec.CommandContext(ctx, "git", "cat-file", "--batch")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	cmd.Stdin = &in
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("git cat-file: %s", strings.TrimSpace(stderr.String()+" "+err.Error()))
	}
	out := stdout.Bytes()
	for _, p := range paths {
		header, rest, ok := bytes.Cut(out, []byte("\n"))
		if !ok {
			return nil, fmt.Errorf("git cat-file: output ended early, at %s", p)
		}
		fields := strings.Fields(string(header))
		if len(fields) == 3 {
			var size int
			if _, err := fmt.Sscan(fields[2], &size); err != nil || size+1 > len(rest) {
				return nil, fmt.Errorf("git cat-file: bad header %q for %s", header, p)
			}
			if fields[1] == "blob" {
				files[p] = bytes.Clone(rest[:size])
			}
			rest = rest[size+1:] // the content and its trailing newline
		}
		// Otherwise "<object> missing" or "ambiguous": no content follows.
		out = rest
	}
	return files, nil
}

// FindRemote returns the name of the first remote, by name, whose URL names
// the repository's host, owner and name.
func FindRemote(ctx context.Context, dir string, repo model.Repo) (string, error) {
	out, err := run(ctx, dir, "config", "--get-regexp", `^remote\..*\.url$`)
	if err != nil && len(out) == 0 {
		out = nil // no remotes at all
	}
	var names []string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		key, u, ok := strings.Cut(line, " ")
		if !ok {
			continue
		}
		name := strings.TrimSuffix(strings.TrimPrefix(key, "remote."), ".url")
		host, owner, repoName, ok := parseRemoteURL(u)
		if ok && strings.EqualFold(host, repo.Host) && strings.EqualFold(owner, repo.Owner) && strings.EqualFold(repoName, repo.Name) {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return "", fmt.Errorf("no git remote in this clone points to %s/%s/%s", repo.Host, repo.Owner, repo.Name)
	}
	sort.Strings(names)
	return names[0], nil
}

var scpLike = regexp.MustCompile(`^(?:[^@/]+@)?([^:/]+):(.+)$`)

// parseRemoteURL reads a remote URL's host, owner and repository name,
// lower-cased.
func parseRemoteURL(raw string) (host, owner, name string, ok bool) {
	var path string
	if strings.Contains(raw, "://") {
		u, err := url.Parse(raw)
		if err != nil {
			return "", "", "", false
		}
		host, path = u.Hostname(), u.Path
	} else if m := scpLike.FindStringSubmatch(raw); m != nil {
		host, path = m[1], m[2]
	} else {
		return "", "", "", false
	}
	path = strings.TrimSuffix(strings.Trim(path, "/"), ".git")
	parts := strings.Split(path, "/")
	if host == "" || len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", "", false
	}
	return strings.ToLower(host), strings.ToLower(parts[0]), strings.ToLower(parts[1]), true
}

// CurrentBranch gives the clone's current branch, by its short name, and
// its head commit, for adp pr (#32's design, adp pr). The branch is "" on a
// detached head. It only reads.
func CurrentBranch(ctx context.Context, dir string) (branch, oid string, err error) {
	if _, err := run(ctx, dir, "rev-parse", "--git-dir"); err != nil {
		return "", "", ErrNotClone
	}
	// symbolic-ref -q exits 1, saying nothing, when HEAD is detached.
	cmd := exec.CommandContext(ctx, "git", "symbolic-ref", "-q", "HEAD")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	var exit *exec.ExitError
	switch err := cmd.Run(); {
	case err == nil:
		branch = strings.TrimPrefix(strings.TrimSpace(stdout.String()), "refs/heads/")
	case errors.As(err, &exit) && exit.ExitCode() == 1 && stderr.Len() == 0:
		// detached
	default:
		return "", "", fmt.Errorf("git symbolic-ref: %s", strings.TrimSpace(stderr.String()+" "+err.Error()))
	}
	out, err := run(ctx, dir, "rev-parse", "--verify", "-q", "HEAD^{commit}")
	if err != nil {
		return "", "", fmt.Errorf("the current branch %s has no commit yet", branch)
	}
	return branch, strings.TrimSpace(string(out)), nil
}
