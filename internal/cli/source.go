package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/cli/go-gh/v2/pkg/api"
	"github.com/cli/go-gh/v2/pkg/auth"
	"github.com/cli/go-gh/v2/pkg/repository"

	"github.com/smoyerx/adp/internal/github"
	"github.com/smoyerx/adp/internal/gitsnap"
	"github.com/smoyerx/adp/internal/model"
)

// source is the real Source: GitHub through go-gh, and git in dir. It
// resolves the repository and login on first use, so --version and --help
// need neither.
type source struct {
	dir    string
	reader *github.Reader
	writer *github.Writer
	rest   github.RESTClient // for GitHub's render of a file
	api    github.RESTClient // for the REST requests that answer in JSON
}

// NewSource returns the real Source for a process whose working directory
// is dir.
func NewSource(dir string) model.Source { return &source{dir: dir} }

func (s *source) RequireClone(ctx context.Context) error { return gitsnap.RequireClone(ctx, s.dir) }

// Repo resolves the repository as gh does: GH_REPO, then the remote
// `gh repo set-default` marked, then the clone's remotes. go-gh's
// repository.Current does all three.
func (s *source) Repo(ctx context.Context) (model.Repo, error) {
	// With no login and no token, go-gh knows no GitHub host, so it can't
	// match any remote. Say what's actually wrong.
	if os.Getenv("GH_REPO") == "" && len(auth.KnownHosts()) == 0 {
		return model.Repo{}, &model.NoLoginError{}
	}
	r, err := repository.Current()
	if err != nil {
		return model.Repo{}, fmt.Errorf("can't tell which GitHub repository this is: %w", err)
	}
	return s.connect(ctx, r)
}

// RepoNamed is Repo for the repository host/owner/name.
func (s *source) RepoNamed(ctx context.Context, name string) (model.Repo, error) {
	r, err := repository.Parse(name)
	if err != nil {
		return model.Repo{}, fmt.Errorf("can't read the repository %q: %w", name, err)
	}
	return s.connect(ctx, r)
}

// connect sets up the GitHub reader for r with gh's login or a token, and
// reads r's default branch.
func (s *source) connect(ctx context.Context, r repository.Repository) (model.Repo, error) {
	token, _ := auth.TokenForHost(r.Host)
	if token == "" {
		return model.Repo{}, &model.NoLoginError{Host: r.Host}
	}
	client, err := api.NewGraphQLClient(api.ClientOptions{Host: r.Host, AuthToken: token})
	if err != nil {
		return model.Repo{}, fmt.Errorf("can't set up a GitHub client for %s: %w", r.Host, err)
	}
	if s.rest, err = api.NewRESTClient(api.ClientOptions{Host: r.Host, AuthToken: token,
		Headers: map[string]string{"Accept": github.RenderAccept}}); err != nil {
		return model.Repo{}, fmt.Errorf("can't set up a GitHub client for %s: %w", r.Host, err)
	}
	if s.api, err = api.NewRESTClient(api.ClientOptions{Host: r.Host, AuthToken: token}); err != nil {
		return model.Repo{}, fmt.Errorf("can't set up a GitHub client for %s: %w", r.Host, err)
	}
	s.reader = github.NewReader(client, r.Owner, r.Name)
	s.writer = github.NewWriter(client, s.api, r.Owner, r.Name)
	branch, oid, err := s.reader.Repo(ctx)
	if err != nil {
		return model.Repo{}, err
	}
	return model.Repo{Host: r.Host, Owner: r.Owner, Name: r.Name, DefaultBranch: branch, HeadOID: oid}, nil
}

func (s *source) Issues(ctx context.Context, _ model.Repo, numbers []int) (map[int]*model.Issue, error) {
	return s.reader.Issues(ctx, numbers)
}

func (s *source) Overview(ctx context.Context, _ model.Repo, numbers []int) (map[int]*model.Issue, []int, error) {
	return s.reader.Overview(ctx, numbers)
}

func (s *source) Tree(ctx context.Context, repo model.Repo) ([]string, error) {
	return gitsnap.Paths(ctx, s.dir, repo)
}

func (s *source) Contents(ctx context.Context, repo model.Repo, paths []string) (map[string][]byte, error) {
	return gitsnap.Contents(ctx, s.dir, repo, paths)
}

func (s *source) OpenPRs(ctx context.Context, _ model.Repo) ([]model.PR, error) {
	return s.reader.OpenPRs(ctx)
}

func (s *source) Timeline(ctx context.Context, _ model.Repo, tickets []int) (map[int][]model.PR, error) {
	return s.reader.Timeline(ctx, tickets)
}

func (s *source) PR(ctx context.Context, _ model.Repo, n int) (model.PR, error) {
	return s.reader.PR(ctx, n)
}

func (s *source) HeadContents(ctx context.Context, _ model.Repo, pr int, oid string, paths []string) (map[string][]byte, error) {
	return s.reader.HeadContents(ctx, pr, oid, paths)
}

func (s *source) HeadTree(ctx context.Context, _ model.Repo, pr model.PR) ([]string, error) {
	return github.HeadTree(ctx, s.api, pr.Number, pr.HeadRepo, pr.HeadOID)
}

func (s *source) HeadDirs(ctx context.Context, _ model.Repo, pr model.PR, dirs []string) ([]model.TreeEntry, error) {
	oids, err := s.reader.HeadTreeOIDs(ctx, pr.Number, pr.HeadOID, dirs)
	if err != nil {
		return nil, err
	}
	out := []model.TreeEntry{}
	for _, d := range dirs {
		if oid, ok := oids[d]; ok {
			entries, err := github.DirTree(ctx, s.api, pr.Number, pr.HeadRepo, d, oid)
			if err != nil {
				return nil, err
			}
			out = append(out, entries...)
		}
	}
	slices.SortFunc(out, func(a, b model.TreeEntry) int { return strings.Compare(a.Path, b.Path) })
	return out, nil
}

func (s *source) DirEntries(ctx context.Context, _ model.Repo, commits, dirs []string) (map[string][]model.TreeEntry, error) {
	return s.reader.DirEntries(ctx, commits, dirs)
}

func (s *source) MergeBase(ctx context.Context, repo model.Repo, pr model.PR) (string, error) {
	return github.MergeBase(ctx, s.api, repo.Owner, repo.Name, pr)
}

func (s *source) CheckResults(ctx context.Context, repo model.Repo, commits []string, name string) (map[string]model.CheckResults, error) {
	statuses, err := s.reader.CommitStatuses(ctx, commits, name)
	if err != nil {
		return nil, err
	}
	out := map[string]model.CheckResults{}
	for _, c := range commits {
		if _, done := out[c]; done {
			continue
		}
		runs, err := github.CheckRuns(ctx, s.api, repo.Owner, repo.Name, c, name)
		if err != nil {
			return nil, err
		}
		out[c] = model.CheckResults{Runs: runs, Status: statuses[c]}
	}
	return out, nil
}

func (s *source) CurrentBranch(ctx context.Context) (string, string, error) {
	return gitsnap.CurrentBranch(ctx, s.dir)
}

func (s *source) BranchHead(ctx context.Context, _ model.Repo, branch string) (string, error) {
	return s.reader.BranchHead(ctx, branch)
}

func (s *source) Viewer(ctx context.Context, _ model.Repo) (string, error) {
	return s.reader.Viewer(ctx)
}

func (s *source) Render(ctx context.Context, repo model.Repo, path string) ([]string, error) {
	return github.RenderAnchors(ctx, s.rest, repo.Owner, repo.Name, path, repo.HeadOID)
}

// NewWriter returns the real Writer for the real Source src: GitHub through
// the same client, host and login as src's reader. Every command calls
// src.Repo before it writes, which connects it.
func NewWriter(src model.Source) model.Writer { return writer{src.(*source)} }

type writer struct{ s *source }

func (w writer) client() (*github.Writer, error) {
	if w.s.writer == nil {
		return nil, errors.New("no GitHub connection to write with")
	}
	return w.s.writer, nil
}

func (w writer) CreateIssue(ctx context.Context, repo model.Repo, issue model.NewIssue) (int, error) {
	c, err := w.client()
	if err != nil {
		return 0, err
	}
	return c.CreateIssue(ctx, repo, issue)
}

func (w writer) AddBlockedBy(ctx context.Context, repo model.Repo, issue, blocker int) error {
	c, err := w.client()
	if err != nil {
		return err
	}
	return c.AddBlockedBy(ctx, repo, issue, blocker)
}

func (w writer) AddLabel(ctx context.Context, repo model.Repo, issue int, label string) error {
	c, err := w.client()
	if err != nil {
		return err
	}
	return c.AddLabel(ctx, repo, issue, label)
}

func (w writer) Assign(ctx context.Context, repo model.Repo, issue int) error {
	c, err := w.client()
	if err != nil {
		return err
	}
	return c.Assign(ctx, repo, issue)
}

func (w writer) Close(ctx context.Context, repo model.Repo, issue int, reason model.CloseReason) error {
	c, err := w.client()
	if err != nil {
		return err
	}
	return c.Close(ctx, repo, issue, reason)
}

func (w writer) Comment(ctx context.Context, repo model.Repo, issue int, body string) error {
	c, err := w.client()
	if err != nil {
		return err
	}
	return c.Comment(ctx, repo, issue, body)
}

func (w writer) CreatePR(ctx context.Context, repo model.Repo, pr model.NewPR) (model.PRRef, error) {
	c, err := w.client()
	if err != nil {
		return model.PRRef{}, err
	}
	return c.CreatePR(ctx, repo, pr)
}

func (w writer) PostStatus(ctx context.Context, repo model.Repo, commit, name, description string) error {
	c, err := w.client()
	if err != nil {
		return err
	}
	return c.PostStatus(ctx, repo, commit, name, description)
}
