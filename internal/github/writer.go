package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/cli/go-gh/v2/pkg/api"

	"github.com/smoyerx/adp/internal/model"
)

// Writer makes ADP's writes to one repository with GraphQL mutations, in
// ADP's terms (#32's design, The GitHub writer). It looks up the node ids a
// write needs in one query before the write's mutation, and keeps them for
// later writes. PostStatus alone is a REST request, since GitHub has no
// mutation for it.
type Writer struct {
	client Client
	rest   RESTClient
	owner  string
	name   string

	repoID   string
	viewerID string
	labels   map[string]string // label name → node id
	issues   map[int]string    // issue number → node id
}

// NewWriter returns a writer for owner/name. The REST client must ask for
// JSON.
func NewWriter(client Client, rest RESTClient, owner, name string) *Writer {
	return &Writer{client: client, rest: rest, owner: owner, name: name, labels: map[string]string{}, issues: map[int]string{}}
}

// lookupRepo reads the repository's id, unless it is already known.
func (w *Writer) lookupRepo(ctx context.Context) error {
	if w.repoID != "" {
		return nil
	}
	const q = `query($owner: String!, $name: String!) { repository(owner: $owner, name: $name) { id } }`
	var resp struct{ Repository *struct{ ID string } }
	if err := w.client.DoWithContext(ctx, q, map[string]any{"owner": w.owner, "name": w.name}, &resp); err != nil {
		return readError("ids for the write", err)
	}
	if resp.Repository == nil {
		return fmt.Errorf("repository %s/%s not found, or not visible to this login", w.owner, w.name)
	}
	w.repoID = resp.Repository.ID
	return nil
}

// lookup reads the ids of the repository and, when they aren't "" or 0,
// the label and the issue, in one query, unless they are already known.
func (w *Writer) lookup(ctx context.Context, label string, issue int) error {
	_, haveLabel := w.labels[label]
	_, haveIssue := w.issues[issue]
	if w.repoID != "" && (label == "" || haveLabel) && (issue == 0 || haveIssue) {
		return nil
	}
	params, fields := []string{"$owner: String!", "$name: String!"}, []string{"id"}
	vars := map[string]any{"owner": w.owner, "name": w.name}
	if label != "" {
		params, fields = append(params, "$label: String!"), append(fields, "label(name: $label) { id }")
		vars["label"] = label
	}
	if issue != 0 {
		params, fields = append(params, "$number: Int!"), append(fields, "issue(number: $number) { id }")
		vars["number"] = issue
	}
	q := fmt.Sprintf("query(%s) {\n  repository(owner: $owner, name: $name) { %s }\n}", strings.Join(params, ", "), strings.Join(fields, " "))
	var resp struct {
		Repository *struct {
			ID    string
			Label *struct{ ID string }
			Issue *struct{ ID string }
		}
	}
	err := w.client.DoWithContext(ctx, q, vars, &resp)
	var gqlErr *api.GraphQLError
	if issue != 0 && errors.As(err, &gqlErr) && gqlErr.Match("NOT_FOUND", "repository.issue") {
		return &model.NotIssueError{Number: issue}
	}
	if err != nil {
		return readError("ids for the write", err)
	}
	if resp.Repository == nil {
		return fmt.Errorf("repository %s/%s not found, or not visible to this login", w.owner, w.name)
	}
	if label != "" && resp.Repository.Label == nil {
		return fmt.Errorf("the label %[1]s doesn't exist in %[2]s/%[3]s: create it with `gh label create %[1]s --repo %[2]s/%[3]s`, then try again", label, w.owner, w.name)
	}
	w.repoID = resp.Repository.ID
	if label != "" {
		w.labels[label] = resp.Repository.Label.ID
	}
	if issue != 0 {
		if resp.Repository.Issue == nil {
			return &model.NotIssueError{Number: issue}
		}
		w.issues[issue] = resp.Repository.Issue.ID
	}
	return nil
}

// lookupAssign reads the viewer's, the repository's and issue n's ids in one
// query, unless the viewer's and the issue's are already known.
func (w *Writer) lookupAssign(ctx context.Context, n int) error {
	if _, ok := w.issues[n]; ok && w.viewerID != "" {
		return nil
	}
	const q = `query($owner: String!, $name: String!, $number: Int!) {
  viewer { id }
  repository(owner: $owner, name: $name) { id issue(number: $number) { id } }
}`
	var resp struct {
		Viewer     struct{ ID string }
		Repository *struct {
			ID    string
			Issue *struct{ ID string }
		}
	}
	err := w.client.DoWithContext(ctx, q, map[string]any{"owner": w.owner, "name": w.name, "number": n}, &resp)
	var gqlErr *api.GraphQLError
	if errors.As(err, &gqlErr) && gqlErr.Match("NOT_FOUND", "repository.issue") {
		return &model.NotIssueError{Number: n}
	}
	if err != nil {
		return readError("ids for the write", err)
	}
	if resp.Repository == nil {
		return fmt.Errorf("repository %s/%s not found, or not visible to this login", w.owner, w.name)
	}
	if resp.Repository.Issue == nil {
		return &model.NotIssueError{Number: n}
	}
	w.viewerID, w.repoID, w.issues[n] = resp.Viewer.ID, resp.Repository.ID, resp.Repository.Issue.ID
	return nil
}

// mutate sends one mutation. GitHub's refusal, a FORBIDDEN error or an HTTP
// 403, is said as such (#32's spec, W2); no write is retried.
func (w *Writer) mutate(ctx context.Context, what, q string, vars map[string]any, resp any) error {
	err := w.client.DoWithContext(ctx, q, vars, resp)
	if err == nil {
		return nil
	}
	var gqlErr *api.GraphQLError
	var httpErr *api.HTTPError
	refused := errors.As(err, &httpErr) && httpErr.StatusCode == http.StatusForbidden
	if errors.As(err, &gqlErr) {
		for _, e := range gqlErr.Errors {
			refused = refused || e.Type == "FORBIDDEN"
		}
	}
	if refused {
		return fmt.Errorf("GitHub refused the write (%s): %w", what, err)
	}
	return fmt.Errorf("%s on GitHub: %w", what, err)
}

// CreateIssue creates an issue with its title and body, and its label or
// parent, in one request, and returns its number (#54's design, The GitHub
// writer). A parent makes it a sub-issue from the start.
func (w *Writer) CreateIssue(ctx context.Context, _ model.Repo, issue model.NewIssue) (int, error) {
	if err := w.lookup(ctx, issue.Label, issue.Parent); err != nil {
		return 0, err
	}
	const q = `mutation($input: CreateIssueInput!) { createIssue(input: $input) { issue { id number } } }`
	input := map[string]any{"repositoryId": w.repoID, "title": issue.Title, "body": issue.Body}
	if issue.Label != "" {
		input["labelIds"] = []string{w.labels[issue.Label]}
	}
	if issue.Parent != 0 {
		input["parentIssueId"] = w.issues[issue.Parent]
	}
	var resp struct {
		CreateIssue struct {
			Issue struct {
				ID     string
				Number int
			}
		}
	}
	if err := w.mutate(ctx, "creating an issue", q, map[string]any{"input": input}, &resp); err != nil {
		return 0, err
	}
	made := resp.CreateIssue.Issue
	if made.Number == 0 {
		return 0, errors.New("creating an issue on GitHub: no issue number in the response")
	}
	if made.ID != "" {
		w.issues[made.Number] = made.ID
	}
	return made.Number, nil
}

// AddBlockedBy writes a native blocked-by dependency: issue is blocked by
// blocker.
func (w *Writer) AddBlockedBy(ctx context.Context, _ model.Repo, issue, blocker int) error {
	for _, n := range []int{issue, blocker} {
		if err := w.lookupIssue(ctx, n); err != nil {
			return err
		}
	}
	const q = `mutation($input: AddBlockedByInput!) { addBlockedBy(input: $input) { clientMutationId } }`
	input := map[string]any{"issueId": w.issues[issue], "blockingIssueId": w.issues[blocker]}
	var resp struct {
		AddBlockedBy struct{ ClientMutationID *string }
	}
	return w.mutate(ctx, fmt.Sprintf("marking #%d as blocked by #%d", issue, blocker), q, map[string]any{"input": input}, &resp)
}

// AddLabel adds the label to issue n; GitHub keeps its other labels.
func (w *Writer) AddLabel(ctx context.Context, _ model.Repo, n int, label string) error {
	if err := w.lookup(ctx, label, n); err != nil {
		return err
	}
	const q = `mutation($input: AddLabelsToLabelableInput!) { addLabelsToLabelable(input: $input) { clientMutationId } }`
	input := map[string]any{"labelableId": w.issues[n], "labelIds": []string{w.labels[label]}}
	var resp struct {
		AddLabelsToLabelable struct{ ClientMutationID *string }
	}
	return w.mutate(ctx, fmt.Sprintf("adding %s to #%d", label, n), q, map[string]any{"input": input}, &resp)
}

// Assign adds the current user to issue n's assignees; GitHub keeps its
// other assignees.
func (w *Writer) Assign(ctx context.Context, _ model.Repo, n int) error {
	if err := w.lookupAssign(ctx, n); err != nil {
		return err
	}
	return w.addAssignee(ctx, n, w.viewerID, "the current user")
}

// AssignUser adds the user with login to issue n's assignees, through the
// same mutation as Assign; GitHub keeps the issue's other assignees. The
// contract suite uses it, since an App's token has no user of its own to
// assign (ADR 51-short-lived-app-tokens-for-remote-tests).
func (w *Writer) AssignUser(ctx context.Context, n int, login string) error {
	const q = `query($owner: String!, $name: String!, $number: Int!, $login: String!) {
  user(login: $login) { id }
  repository(owner: $owner, name: $name) { id issue(number: $number) { id } }
}`
	var resp struct {
		User       *struct{ ID string }
		Repository *struct {
			ID    string
			Issue *struct{ ID string }
		}
	}
	err := w.client.DoWithContext(ctx, q, map[string]any{"owner": w.owner, "name": w.name, "number": n, "login": login}, &resp)
	var gqlErr *api.GraphQLError
	switch {
	case errors.As(err, &gqlErr) && gqlErr.Match("NOT_FOUND", "repository.issue"):
		return &model.NotIssueError{Number: n}
	case errors.As(err, &gqlErr) && gqlErr.Match("NOT_FOUND", "user"):
		return fmt.Errorf("no GitHub user %q", login)
	case err != nil:
		return readError("ids for the write", err)
	case resp.Repository == nil:
		return fmt.Errorf("repository %s/%s not found, or not visible to this login", w.owner, w.name)
	case resp.Repository.Issue == nil:
		return &model.NotIssueError{Number: n}
	case resp.User == nil:
		return fmt.Errorf("no GitHub user %q", login)
	}
	w.repoID, w.issues[n] = resp.Repository.ID, resp.Repository.Issue.ID
	return w.addAssignee(ctx, n, resp.User.ID, login)
}

// addAssignee sends the one addAssigneesToAssignable both assign writes use.
func (w *Writer) addAssignee(ctx context.Context, n int, userID, who string) error {
	const q = `mutation($input: AddAssigneesToAssignableInput!) { addAssigneesToAssignable(input: $input) { clientMutationId } }`
	input := map[string]any{"assignableId": w.issues[n], "assigneeIds": []string{userID}}
	var resp struct {
		AddAssigneesToAssignable struct{ ClientMutationID *string }
	}
	return w.mutate(ctx, fmt.Sprintf("assigning %s to #%d", who, n), q, map[string]any{"input": input}, &resp)
}

// lookupIssue reads issue n's id, unless it is already known.
func (w *Writer) lookupIssue(ctx context.Context, n int) error {
	if _, ok := w.issues[n]; ok {
		return nil
	}
	const q = `query($owner: String!, $name: String!, $number: Int!) {
  repository(owner: $owner, name: $name) { issue(number: $number) { id } }
}`
	var resp struct {
		Repository *struct {
			Issue *struct{ ID string }
		}
	}
	err := w.client.DoWithContext(ctx, q, map[string]any{"owner": w.owner, "name": w.name, "number": n}, &resp)
	var gqlErr *api.GraphQLError
	if errors.As(err, &gqlErr) && gqlErr.Match("NOT_FOUND", "repository.issue") {
		return &model.NotIssueError{Number: n}
	}
	if err != nil {
		return readError("ids for the write", err)
	}
	if resp.Repository == nil {
		return fmt.Errorf("repository %s/%s not found, or not visible to this login", w.owner, w.name)
	}
	if resp.Repository.Issue == nil {
		return &model.NotIssueError{Number: n}
	}
	w.issues[n] = resp.Repository.Issue.ID
	return nil
}

// Close closes issue n with the close reason.
func (w *Writer) Close(ctx context.Context, _ model.Repo, n int, reason model.CloseReason) error {
	if err := w.lookupIssue(ctx, n); err != nil {
		return err
	}
	const q = `mutation($input: CloseIssueInput!) { closeIssue(input: $input) { clientMutationId } }`
	input := map[string]any{"issueId": w.issues[n], "stateReason": string(reason)}
	var resp struct {
		CloseIssue struct{ ClientMutationID *string }
	}
	what := fmt.Sprintf("closing #%d as %s", n, strings.ReplaceAll(strings.ToLower(string(reason)), "_", " "))
	return w.mutate(ctx, what, q, map[string]any{"input": input}, &resp)
}

// Comment posts a comment on issue n.
func (w *Writer) Comment(ctx context.Context, _ model.Repo, n int, body string) error {
	if err := w.lookupIssue(ctx, n); err != nil {
		return err
	}
	const q = `mutation($input: AddCommentInput!) { addComment(input: $input) { clientMutationId } }`
	input := map[string]any{"subjectId": w.issues[n], "body": body}
	var resp struct {
		AddComment struct{ ClientMutationID *string }
	}
	return w.mutate(ctx, fmt.Sprintf("commenting on #%d", n), q, map[string]any{"input": input}, &resp)
}

// CreatePR opens a pull request from pr.Head to pr.Base, both branches of
// this repository.
func (w *Writer) CreatePR(ctx context.Context, _ model.Repo, pr model.NewPR) (model.PRRef, error) {
	if err := w.lookupRepo(ctx); err != nil {
		return model.PRRef{}, err
	}
	const q = `mutation($input: CreatePullRequestInput!) { createPullRequest(input: $input) { pullRequest { number url } } }`
	input := map[string]any{"repositoryId": w.repoID, "baseRefName": pr.Base, "headRefName": pr.Head,
		"title": pr.Title, "body": pr.Body, "draft": pr.Draft}
	var resp struct {
		CreatePullRequest struct {
			PullRequest struct {
				Number int
				URL    string
			}
		}
	}
	if err := w.mutate(ctx, "opening a PR from "+pr.Head, q, map[string]any{"input": input}, &resp); err != nil {
		return model.PRRef{}, err
	}
	out := resp.CreatePullRequest.PullRequest
	if out.Number == 0 {
		return model.PRRef{}, errors.New("opening a PR on GitHub: no PR number in the response")
	}
	return model.PRRef{Number: out.Number, URL: out.URL}, nil
}

// PostStatus posts a successful commit status with a name and a description
// on a commit of this repository (#301's design, Posting a pass). GitHub
// answers a login without access with a 403 or a 404, so both say what
// access it needs; a rate limit's 403 keeps GitHub's own message.
func (w *Writer) PostStatus(ctx context.Context, _ model.Repo, commit, name, description string) error {
	body, err := json.Marshal(map[string]string{"state": "success", "context": name, "description": description})
	if err != nil {
		return err
	}
	what := fmt.Sprintf("posting %s on commit %s", name, commit)
	resp, err := w.rest.RequestWithContext(ctx, http.MethodPost,
		fmt.Sprintf("repos/%s/%s/statuses/%s", w.owner, w.name, url.PathEscape(commit)), bytes.NewReader(body))
	if err == nil {
		return resp.Body.Close()
	}
	var httpErr *api.HTTPError
	if errors.As(err, &httpErr) && !rateLimited(httpErr) &&
		(httpErr.StatusCode == http.StatusForbidden || httpErr.StatusCode == http.StatusNotFound) {
		return fmt.Errorf("GitHub refused the write (%s), which needs write access to the repository: %w", what, err)
	}
	return fmt.Errorf("%s on GitHub: %w", what, err)
}

// rateLimited reports whether a 403 is one of GitHub's rate limits, by its
// headers or, for a secondary limit that sends none, its message.
func rateLimited(e *api.HTTPError) bool {
	return e.StatusCode == http.StatusForbidden && (e.Headers.Get("Retry-After") != "" ||
		e.Headers.Get("X-Ratelimit-Remaining") == "0" ||
		strings.Contains(strings.ToLower(e.Message), "rate limit"))
}
