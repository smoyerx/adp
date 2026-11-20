//go:build contract

package contract

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/cli/go-gh/v2/pkg/api"
	"github.com/cli/go-gh/v2/pkg/repository"
)

// scratch is the repository the suite runs against, and how to reach it.
var scratch struct {
	repo   repository.Repository
	token  string
	gql    *api.GraphQLClient
	rest   *api.RESTClient
	tag    string // in every title this run creates, so leftovers are recognisable
	branch string // the default branch
	setup  Setup
}

// otherAssignee is an assignable user that isn't the token's (README, step 6).
func otherAssignee() string { return scratch.setup.OtherAssignee() }

func TestMain(m *testing.M) {
	if err := setUp(context.Background()); err != nil {
		fmt.Fprintf(os.Stderr, "contract suite: %v\n", err)
		os.Exit(1)
	}
	os.Exit(m.Run())
}

func setUp(ctx context.Context) error {
	name, token := os.Getenv("ADP_SCRATCH_REPO"), os.Getenv("ADP_SCRATCH_TOKEN")
	if name == "" || token == "" {
		return errors.New("set ADP_SCRATCH_REPO (such as smoyerx/adp-scratch) and ADP_SCRATCH_TOKEN, a token limited to that repository: see internal/contract/README.md")
	}
	repo, err := repository.Parse(name)
	if err != nil {
		return fmt.Errorf("ADP_SCRATCH_REPO=%q: %w", name, err)
	}
	opts := api.ClientOptions{Host: repo.Host, AuthToken: token}
	gql, err := api.NewGraphQLClient(opts)
	if err != nil {
		return err
	}
	rest, err := api.NewRESTClient(opts)
	if err != nil {
		return err
	}
	scratch.repo, scratch.token, scratch.gql, scratch.rest = repo, token, gql, rest
	scratch.tag = fmt.Sprintf("adp-contract %d", time.Now().Unix())

	s, err := readSetup(ctx)
	if err != nil {
		return fmt.Errorf("reading %s's setup: %w", name, err)
	}
	if p := s.Problems(); len(p) > 0 {
		return fmt.Errorf("%s isn't set up for the suite, so no test ran:\n  - %s", name, strings.Join(p, "\n  - "))
	}
	scratch.branch, scratch.setup = s.DefaultBranch, s
	return nil
}

// readSetup reads what Setup.Problems checks. It only reads.
func readSetup(ctx context.Context) (Setup, error) {
	var s Setup
	r := scratch.repo
	var q struct {
		Repository struct {
			Visibility       string
			DefaultBranchRef struct{ Name string }
			Labels           struct{ Nodes []struct{ Name string } }
		}
	}
	err := scratch.gql.DoWithContext(ctx, `query($owner: String!, $name: String!) {
  repository(owner: $owner, name: $name) { visibility defaultBranchRef { name } labels(first: 100) { nodes { name } } }
}`, map[string]any{"owner": r.Owner, "name": r.Name}, &q)
	if err != nil {
		return s, err
	}
	s.Visibility, s.DefaultBranch = q.Repository.Visibility, q.Repository.DefaultBranchRef.Name
	for _, l := range q.Repository.Labels.Nodes {
		s.Labels = append(s.Labels, l.Name)
	}

	base := fmt.Sprintf("repos/%s/%s", r.Owner, r.Name)
	var list []struct{ ID int }
	if err := scratch.rest.DoWithContext(ctx, http.MethodGet, base+"/rulesets", nil, &list); err != nil {
		return s, err
	}
	for _, rs := range list {
		var detail Ruleset
		if err := scratch.rest.DoWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/rulesets/%d", base, rs.ID), nil, &detail); err != nil {
			return s, err
		}
		s.Rulesets = append(s.Rulesets, detail)
	}

	var file struct{ Content string }
	path := base + "/contents/.github/workflows/adp-check.yml?ref=" + url.QueryEscape(s.DefaultBranch)
	var httpErr *api.HTTPError
	switch err := scratch.rest.DoWithContext(ctx, http.MethodGet, path, nil, &file); {
	case errors.As(err, &httpErr) && httpErr.StatusCode == http.StatusNotFound:
	case err != nil:
		return s, err
	default:
		if s.Workflow, err = base64.StdEncoding.DecodeString(strings.ReplaceAll(file.Content, "\n", "")); err != nil {
			return s, fmt.Errorf("decoding adp-check.yml: %w", err)
		}
	}

	var dir []struct{ Name, Type string }
	path = base + "/contents/.github/ISSUE_TEMPLATE?ref=" + url.QueryEscape(s.DefaultBranch)
	switch err := scratch.rest.DoWithContext(ctx, http.MethodGet, path, nil, &dir); {
	case errors.As(err, &httpErr) && httpErr.StatusCode == http.StatusNotFound:
	case err != nil:
		return s, err
	default:
		for _, e := range dir {
			if e.Type == "file" {
				s.IssueTemplates = append(s.IssueTemplates, e.Name)
			}
		}
	}

	var user struct{ Login string }
	if err := scratch.rest.DoWithContext(ctx, http.MethodGet, "user", nil, &user); err != nil {
		return s, err
	}
	s.Viewer = user.Login
	var assignees []struct{ Login string }
	if err := scratch.rest.DoWithContext(ctx, http.MethodGet, base+"/assignees?per_page=100", nil, &assignees); err != nil {
		return s, err
	}
	for _, a := range assignees {
		s.Assignees = append(s.Assignees, a.Login)
	}

	out, err := exec.CommandContext(ctx, "gh", "--version").Output()
	if err != nil {
		return s, fmt.Errorf("running gh --version: %w", err)
	}
	s.GhVersion = string(out)
	return s, nil
}
