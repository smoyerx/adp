//go:build contract

package contract

import (
	"context"
	"encoding/base64"
	"encoding/json"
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

// testRepo is the throwaway repository the suite runs against, and how to
// reach it.
var testRepo struct {
	repo   repository.Repository
	token  string
	gql    *api.GraphQLClient
	rest   *api.RESTClient
	branch string // the default branch
	setup  Setup
}

// machineUser and humanMember are ADP_ASSIGNEES' two logins, which the
// assign tests assign (ADR 51-short-lived-app-tokens-for-remote-tests).
func machineUser() string { return testRepo.setup.WantAssignees[0] }
func humanMember() string { return testRepo.setup.WantAssignees[1] }

func TestMain(m *testing.M) {
	if err := setUp(context.Background()); err != nil {
		fmt.Fprintf(os.Stderr, "contract suite: %v\n", err)
		os.Exit(1)
	}
	os.Exit(m.Run())
}

func setUp(ctx context.Context) error {
	name, token := os.Getenv("ADP_TEST_REPO"), os.Getenv("ADP_TEST_TOKEN")
	if name == "" || token == "" {
		return errors.New("set ADP_TEST_REPO (owner/name), ADP_TEST_TOKEN and ADP_ASSIGNEES; a remote run sets them: see internal/contract/README.md")
	}
	repo, err := repository.Parse(name)
	if err != nil {
		return fmt.Errorf("ADP_TEST_REPO=%q: %w", name, err)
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
	testRepo.repo, testRepo.token, testRepo.gql, testRepo.rest = repo, token, gql, rest
	want := strings.Fields(strings.ReplaceAll(os.Getenv("ADP_ASSIGNEES"), ",", " "))
	s, err := readSetup(ctx, want)
	s.WantAssignees = want
	s.WantVisibility = strings.ToUpper(os.Getenv("ADP_THROWAWAY_VISIBILITY"))
	if err != nil {
		return fmt.Errorf("reading %s's setup: %w", name, err)
	}
	if p := s.Problems(); len(p) > 0 {
		return fmt.Errorf("%s isn't set up for the suite, so no test ran:\n  - %s", name, strings.Join(p, "\n  - "))
	}
	testRepo.branch, testRepo.setup = s.DefaultBranch, s
	return nil
}

// readSetup reads what Setup.Problems checks. It only reads.
func readSetup(ctx context.Context, wantAssignees []string) (Setup, error) {
	var s Setup
	r := testRepo.repo
	var q struct {
		Repository struct {
			Visibility       string
			DefaultBranchRef struct{ Name string }
			Labels           struct{ Nodes []struct{ Name string } }
		}
	}
	err := testRepo.gql.DoWithContext(ctx, `query($owner: String!, $name: String!) {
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
	if err := testRepo.rest.DoWithContext(ctx, http.MethodGet, base+"/rulesets", nil, &list); err != nil {
		return s, err
	}
	for _, rs := range list {
		var detail Ruleset
		if err := testRepo.rest.DoWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/rulesets/%d", base, rs.ID), nil, &detail); err != nil {
			return s, err
		}
		s.Rulesets = append(s.Rulesets, detail)
	}

	var file struct{ Content string }
	path := base + "/contents/.github/workflows/adp-check.yml?ref=" + url.QueryEscape(s.DefaultBranch)
	var httpErr *api.HTTPError
	switch err := testRepo.rest.DoWithContext(ctx, http.MethodGet, path, nil, &file); {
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
	switch err := testRepo.rest.DoWithContext(ctx, http.MethodGet, path, nil, &dir); {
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

	// Each configured login GitHub says can be assigned, asked one by one.
	for _, login := range wantAssignees {
		switch err := testRepo.rest.DoWithContext(ctx, http.MethodGet, base+"/assignees/"+url.PathEscape(login), nil, nil); {
		case err == nil:
			s.Assignees = append(s.Assignees, login)
		case errors.As(err, &httpErr) && httpErr.StatusCode == http.StatusNotFound:
		default:
			return s, err
		}
	}
	diagnoseAssignees(ctx, base, wantAssignees)

	out, err := exec.CommandContext(ctx, "gh", "--version").Output()
	if err != nil {
		return s, fmt.Errorf("running gh --version: %w", err)
	}
	s.GhVersion = string(out)
	return s, nil
}

// diagnoseAssignees prints what the run's token sees of each configured
// login's assignability and membership. TEMPORARY, for #158's PR: it shows
// why a fresh throwaway repository lists no assignees, and goes before the
// PR merges.
func diagnoseAssignees(ctx context.Context, base string, logins []string) {
	status := func(path string) string {
		err := testRepo.rest.DoWithContext(ctx, http.MethodGet, path, nil, nil)
		var he *api.HTTPError
		switch {
		case err == nil:
			return "2xx"
		case errors.As(err, &he):
			return fmt.Sprint(he.StatusCode)
		}
		return err.Error()
	}
	var list []struct{ Login string }
	listErr := testRepo.rest.DoWithContext(ctx, http.MethodGet, base+"/assignees?per_page=100", nil, &list)
	fmt.Fprintf(os.Stderr, "diagnostic: GET %s/assignees lists %v (err %v)\n", base, list, listErr)
	var q struct {
		Repository struct {
			AssignableUsers struct{ Nodes []struct{ Login string } }
		}
	}
	gqlErr := testRepo.gql.DoWithContext(ctx, `query($owner: String!, $name: String!) {
  repository(owner: $owner, name: $name) { assignableUsers(first: 100) { nodes { login } } }
}`, map[string]any{"owner": testRepo.repo.Owner, "name": testRepo.repo.Name}, &q)
	fmt.Fprintf(os.Stderr, "diagnostic: GraphQL assignableUsers %v (err %v)\n", q.Repository.AssignableUsers.Nodes, gqlErr)
	for _, login := range logins {
		fmt.Fprintf(os.Stderr, "diagnostic: %s: assignees/%s %s, orgs/%s/members/%s %s, orgs/%s/public_members/%s %s\n",
			login, login, status(base+"/assignees/"+url.PathEscape(login)),
			testRepo.repo.Owner, login, status("orgs/"+testRepo.repo.Owner+"/members/"+url.PathEscape(login)),
			testRepo.repo.Owner, login, status("orgs/"+testRepo.repo.Owner+"/public_members/"+url.PathEscape(login)))
		var perm struct {
			Permission string
			RoleName   string `json:"role_name"`
		}
		err := testRepo.rest.DoWithContext(ctx, http.MethodGet, base+"/collaborators/"+url.PathEscape(login)+"/permission", nil, &perm)
		fmt.Fprintf(os.Stderr, "diagnostic: %s: permission %q, role %q (err %v)\n", login, perm.Permission, perm.RoleName, err)
	}
	// Timing: does assignability appear a while after the repository is
	// created?
	start := time.Now()
	for _, wait := range []time.Duration{15, 30, 60, 120} {
		time.Sleep(time.Until(start.Add(wait * time.Second)))
		var got []string
		for _, login := range logins {
			got = append(got, login+" "+status(base+"/assignees/"+url.PathEscape(login)))
		}
		fmt.Fprintf(os.Stderr, "diagnostic: after %ds: %s\n", wait, strings.Join(got, ", "))
	}
	// A real assignment: REST drops any login it can't assign, so the
	// issue's assignees say who could be.
	var issue struct{ Number int }
	if err := testRepo.rest.DoWithContext(ctx, http.MethodPost, base+"/issues", strings.NewReader(`{"title":"diagnostic: assign"}`), &issue); err != nil {
		fmt.Fprintf(os.Stderr, "diagnostic: creating an issue: %v\n", err)
		return
	}
	body, _ := json.Marshal(map[string]any{"assignees": logins})
	var assigned struct{ Assignees []struct{ Login string } }
	err := testRepo.rest.DoWithContext(ctx, http.MethodPost, fmt.Sprintf("%s/issues/%d/assignees", base, issue.Number), strings.NewReader(string(body)), &assigned)
	fmt.Fprintf(os.Stderr, "diagnostic: assigning %v to #%d gave %v (err %v)\n", logins, issue.Number, assigned.Assignees, err)
}
