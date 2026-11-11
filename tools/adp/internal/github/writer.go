package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/cli/go-gh/v2/pkg/api"

	"adp/internal/model"
)

// Writer makes ADP's writes to one repository with GraphQL mutations, in
// ADP's terms (#32's design, The GitHub writer). It looks up the node ids a
// write needs in one query before the write's mutation, and keeps them for
// later writes.
type Writer struct {
	client Client
	owner  string
	name   string

	repoID   string
	viewerID string
	labels   map[string]string // label name → node id
	issues   map[int]string    // issue number → node id
}

// NewWriter returns a writer for owner/name.
func NewWriter(client Client, owner, name string) *Writer {
	return &Writer{client: client, owner: owner, name: name, labels: map[string]string{}, issues: map[int]string{}}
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

// lookup reads the ids of the repository, the label and, when issue isn't 0,
// the issue, in one query, unless they are already known.
func (w *Writer) lookup(ctx context.Context, label string, issue int) error {
	_, haveLabel := w.labels[label]
	_, haveIssue := w.issues[issue]
	if w.repoID != "" && haveLabel && (issue == 0 || haveIssue) {
		return nil
	}
	q := `query($owner: String!, $name: String!, $label: String!) {
  repository(owner: $owner, name: $name) { id label(name: $label) { id } }
}`
	vars := map[string]any{"owner": w.owner, "name": w.name, "label": label}
	if issue != 0 {
		q = `query($owner: String!, $name: String!, $label: String!, $number: Int!) {
  repository(owner: $owner, name: $name) { id label(name: $label) { id } issue(number: $number) { id } }
}`
		vars["number"] = issue
	}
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
	if resp.Repository.Label == nil {
		return fmt.Errorf("the label %s doesn't exist in %s/%s: create it, as the setup checklist says (adp.md §8)", label, w.owner, w.name)
	}
	w.repoID, w.labels[label] = resp.Repository.ID, resp.Repository.Label.ID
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

// CreateIssue creates an issue with the title, body and label in one
// request, and returns its number.
func (w *Writer) CreateIssue(ctx context.Context, _ model.Repo, title, body, label string) (int, error) {
	if err := w.lookup(ctx, label, 0); err != nil {
		return 0, err
	}
	const q = `mutation($input: CreateIssueInput!) { createIssue(input: $input) { issue { number } } }`
	input := map[string]any{"repositoryId": w.repoID, "title": title, "body": body, "labelIds": []string{w.labels[label]}}
	var resp struct {
		CreateIssue struct {
			Issue struct{ Number int }
		}
	}
	if err := w.mutate(ctx, "creating an issue", q, map[string]any{"input": input}, &resp); err != nil {
		return 0, err
	}
	if resp.CreateIssue.Issue.Number == 0 {
		return 0, errors.New("creating an issue on GitHub: no issue number in the response")
	}
	return resp.CreateIssue.Issue.Number, nil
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
	const q = `mutation($input: AddAssigneesToAssignableInput!) { addAssigneesToAssignable(input: $input) { clientMutationId } }`
	input := map[string]any{"assignableId": w.issues[n], "assigneeIds": []string{w.viewerID}}
	var resp struct {
		AddAssigneesToAssignable struct{ ClientMutationID *string }
	}
	return w.mutate(ctx, fmt.Sprintf("assigning the current user to #%d", n), q, map[string]any{"input": input}, &resp)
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
