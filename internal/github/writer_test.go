package github

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"strings"
	"testing"

	"github.com/cli/go-gh/v2/pkg/api"

	"github.com/smoyerx/adp/internal/model"
)

// writeClient answers the writer's requests in order, recording each.
type writeClient struct {
	t       *testing.T
	answers []fakeResponse // match is a substring the request must contain
	sent    []string       // each request's query, then its variables' JSON
}

func (c *writeClient) DoWithContext(_ context.Context, query string, vars map[string]any, resp any) error {
	v, _ := json.Marshal(vars)
	c.sent = append(c.sent, query+"\n"+string(v))
	if len(c.answers) == 0 {
		c.t.Fatalf("unexpected request %s with %s", query, v)
	}
	a := c.answers[0]
	c.answers = c.answers[1:]
	if !strings.Contains(query, a.match) && !strings.Contains(string(v), a.match) {
		c.t.Fatalf("request %s with %s, want one with %q", query, v, a.match)
	}
	if a.data != "" {
		if err := json.Unmarshal([]byte(a.data), resp); err != nil {
			c.t.Fatalf("bad fixture %q: %v", a.match, err)
		}
	}
	return a.err
}

var repo = model.Repo{Host: "github.com", Owner: "o", Name: "r"}

func TestCreateIssueOneLookupOneMutation(t *testing.T) {
	c := &writeClient{t: t, answers: []fakeResponse{
		{match: `label(name: $label)`, data: `{"repository":{"id":"R1","label":{"id":"L1"}}}`},
		{match: "createIssue", data: `{"createIssue":{"issue":{"number":31}}}`},
	}}
	n, err := NewWriter(c, nil, "o", "r").CreateIssue(context.Background(), repo, model.NewIssue{Title: "T", Body: "B", Label: model.LabelQuickfix})
	if err != nil || n != 31 {
		t.Fatalf("got %d, %v; want 31", n, err)
	}
	if len(c.sent) != 2 {
		t.Fatalf("sent %d requests, want a lookup and one mutation", len(c.sent))
	}
	if strings.Contains(c.sent[0], "mutation") || strings.Contains(c.sent[0], "issue(number") {
		t.Errorf("the lookup is a query for the repository and label only:\n%s", c.sent[0])
	}
	for _, want := range []string{`"label":"adp:quickfix"`, `"owner":"o"`, `"name":"r"`} {
		if !strings.Contains(c.sent[0], want) {
			t.Errorf("lookup lacks %s:\n%s", want, c.sent[0])
		}
	}
	for _, want := range []string{"mutation", `"repositoryId":"R1"`, `"title":"T"`, `"body":"B"`, `"labelIds":["L1"]`} {
		if !strings.Contains(c.sent[1], want) {
			t.Errorf("mutation lacks %s:\n%s", want, c.sent[1])
		}
	}
}

func TestAddLabel(t *testing.T) {
	c := &writeClient{t: t, answers: []fakeResponse{
		{match: `issue(number: $number)`, data: `{"repository":{"id":"R1","label":{"id":"L1"},"issue":{"id":"I30"}}}`},
		{match: "addLabelsToLabelable", data: `{"addLabelsToLabelable":{"clientMutationId":null}}`},
	}}
	if err := NewWriter(c, nil, "o", "r").AddLabel(context.Background(), repo, 30, model.LabelQuickfix); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"mutation", `"labelableId":"I30"`, `"labelIds":["L1"]`} {
		if !strings.Contains(c.sent[1], want) {
			t.Errorf("mutation lacks %s:\n%s", want, c.sent[1])
		}
	}
	if !strings.Contains(c.sent[0], `"number":30`) {
		t.Errorf("lookup doesn't name #30:\n%s", c.sent[0])
	}
}

// The ids are cached: a second write needs no lookup for what it knows.
func TestLookupIsCached(t *testing.T) {
	c := &writeClient{t: t, answers: []fakeResponse{
		{match: `label(name: $label)`, data: `{"repository":{"id":"R1","label":{"id":"L1"}}}`},
		{match: "createIssue", data: `{"createIssue":{"issue":{"number":31}}}`},
		{match: "createIssue", data: `{"createIssue":{"issue":{"number":32}}}`},
	}}
	w := NewWriter(c, nil, "o", "r")
	for _, want := range []int{31, 32} {
		if n, err := w.CreateIssue(context.Background(), repo, model.NewIssue{Title: "T", Body: "B", Label: model.LabelQuickfix}); err != nil || n != want {
			t.Fatalf("got %d, %v; want %d", n, err, want)
		}
	}
}

// M1: a missing label stops before any mutation, naming the label and giving
// the command that creates it (#288's spec §3.3).
func TestM1MissingLabel(t *testing.T) {
	for _, label := range []string{model.LabelChange, model.LabelQuickfix} {
		t.Run(label, func(t *testing.T) {
			c := &writeClient{t: t, answers: []fakeResponse{
				{match: `label(name: $label)`, data: `{"repository":{"id":"R1","label":null}}`},
			}}
			_, err := NewWriter(c, nil, "o", "r").CreateIssue(context.Background(), repo, model.NewIssue{Title: "T", Body: "B", Label: label})
			if err == nil || !strings.Contains(err.Error(), "the label "+label+" doesn't exist") || !strings.Contains(err.Error(), "`gh label create "+label+" --repo o/r`") {
				t.Fatalf("err = %v, want one naming the label and the command that creates it", err)
			}
			if len(c.sent) != 1 {
				t.Errorf("sent %d requests; a missing label stops before any mutation", len(c.sent))
			}
		})
	}
}

func TestMissingIssue(t *testing.T) {
	notFound := &api.GraphQLError{Errors: []api.GraphQLErrorItem{{Type: "NOT_FOUND", Path: []any{"repository", "issue"}}}}
	c := &writeClient{t: t, answers: []fakeResponse{
		{match: `issue(number: $number)`, data: `{"repository":{"id":"R1","label":{"id":"L1"},"issue":null}}`, err: notFound},
	}}
	err := NewWriter(c, nil, "o", "r").AddLabel(context.Background(), repo, 99, model.LabelQuickfix)
	var nie *model.NotIssueError
	if !errors.As(err, &nie) || nie.Number != 99 {
		t.Fatalf("err = %v, want a NotIssueError for #99", err)
	}
}

// W2's shape: GitHub refusing a write, as a GraphQL FORBIDDEN error or an
// HTTP 403, is reported as refused.
func TestRefusedWrite(t *testing.T) {
	for name, refusal := range map[string]error{
		"FORBIDDEN": &api.GraphQLError{Errors: []api.GraphQLErrorItem{{Type: "FORBIDDEN", Message: "Resource not accessible by integration"}}},
		"403":       &api.HTTPError{StatusCode: http.StatusForbidden, Message: "Forbidden"},
	} {
		t.Run(name, func(t *testing.T) {
			c := &writeClient{t: t, answers: []fakeResponse{
				{match: `issue(number: $number)`, data: `{"repository":{"id":"R1","label":{"id":"L1"},"issue":{"id":"I30"}}}`},
				{match: "addLabelsToLabelable", err: refusal},
			}}
			err := NewWriter(c, nil, "o", "r").AddLabel(context.Background(), repo, 30, model.LabelQuickfix)
			if err == nil || !strings.Contains(err.Error(), "GitHub refused the write") {
				t.Fatalf("err = %v, want GitHub refused the write", err)
			}
		})
	}
}

func TestOtherWriteError(t *testing.T) {
	c := &writeClient{t: t, answers: []fakeResponse{
		{match: `label(name: $label)`, data: `{"repository":{"id":"R1","label":{"id":"L1"}}}`},
		{match: "createIssue", err: errors.New("boom")},
	}}
	_, err := NewWriter(c, nil, "o", "r").CreateIssue(context.Background(), repo, model.NewIssue{Title: "T", Body: "B", Label: model.LabelQuickfix})
	if err == nil || !strings.Contains(err.Error(), "boom") || strings.Contains(err.Error(), "refused") {
		t.Fatalf("err = %v", err)
	}
}

// CreatePR looks up only the repository's id, then sends one
// createPullRequest with the base, head, title, body and draft.
func TestCreatePR(t *testing.T) {
	c := &writeClient{t: t, answers: []fakeResponse{
		{match: `repository(owner: $owner, name: $name) { id }`, data: `{"repository":{"id":"R1"}}`},
		{match: "createPullRequest", data: `{"createPullRequest":{"pullRequest":{"number":45,"url":"https://github.com/o/r/pull/45"}}}`},
	}}
	pr := model.NewPR{Base: "main", Head: "work", Title: "T", Body: "## Metadata\nADP-Ticket: #11\n", Draft: true}
	got, err := NewWriter(c, nil, "o", "r").CreatePR(context.Background(), repo, pr)
	if err != nil || got != (model.PRRef{Number: 45, URL: "https://github.com/o/r/pull/45"}) {
		t.Fatalf("got %+v, %v", got, err)
	}
	if len(c.sent) != 2 || strings.Contains(c.sent[0], "label") || strings.Contains(c.sent[0], "mutation") {
		t.Fatalf("want a lookup of the repository's id only, then one mutation; sent:\n%s", strings.Join(c.sent, "\n\n"))
	}
	for _, want := range []string{"mutation", `"repositoryId":"R1"`, `"baseRefName":"main"`, `"headRefName":"work"`,
		`"title":"T"`, `"body":"## Metadata\nADP-Ticket: #11\n"`, `"draft":true`} {
		if !strings.Contains(c.sent[1], want) {
			t.Errorf("mutation lacks %s:\n%s", want, c.sent[1])
		}
	}
}

func TestCreatePRRefused(t *testing.T) {
	c := &writeClient{t: t, answers: []fakeResponse{
		{match: `{ id }`, data: `{"repository":{"id":"R1"}}`},
		{match: "createPullRequest", err: &api.GraphQLError{Errors: []api.GraphQLErrorItem{{Type: "FORBIDDEN", Message: "no"}}}},
	}}
	_, err := NewWriter(c, nil, "o", "r").CreatePR(context.Background(), repo, model.NewPR{Base: "main", Head: "work", Title: "T"})
	if err == nil || !strings.Contains(err.Error(), "GitHub refused the write (opening a PR from work)") {
		t.Fatalf("err = %v, want GitHub refused the write", err)
	}
}

// Assign looks up the viewer's and the issue's ids in one query, then sends
// one addAssigneesToAssignable naming the viewer only, so GitHub keeps the
// other assignees.
func TestAssign(t *testing.T) {
	c := &writeClient{t: t, answers: []fakeResponse{
		{match: `viewer { id }`, data: `{"viewer":{"id":"U1"},"repository":{"id":"R1","issue":{"id":"I11"}}}`},
		{match: "addAssigneesToAssignable", data: `{"addAssigneesToAssignable":{"clientMutationId":null}}`},
	}}
	if err := NewWriter(c, nil, "o", "r").Assign(context.Background(), repo, 11); err != nil {
		t.Fatal(err)
	}
	if len(c.sent) != 2 || strings.Contains(c.sent[0], "mutation") || !strings.Contains(c.sent[0], `"number":11`) {
		t.Fatalf("want one lookup naming #11, then one mutation; sent:\n%s", strings.Join(c.sent, "\n\n"))
	}
	for _, want := range []string{"mutation", `"assignableId":"I11"`, `"assigneeIds":["U1"]`} {
		if !strings.Contains(c.sent[1], want) {
			t.Errorf("mutation lacks %s:\n%s", want, c.sent[1])
		}
	}
}

// AssignUser looks up the named user's and the issue's ids in one query,
// then sends the same addAssigneesToAssignable as Assign, naming that user.
func TestAssignUser(t *testing.T) {
	c := &writeClient{t: t, answers: []fakeResponse{
		{match: `user(login: $login) { id }`, data: `{"user":{"id":"U7"},"repository":{"id":"R1","issue":{"id":"I11"}}}`},
		{match: "addAssigneesToAssignable", data: `{"addAssigneesToAssignable":{"clientMutationId":null}}`},
	}}
	if err := NewWriter(c, nil, "o", "r").AssignUser(context.Background(), 11, "machine"); err != nil {
		t.Fatal(err)
	}
	if len(c.sent) != 2 || strings.Contains(c.sent[0], "viewer") || !strings.Contains(c.sent[0], `"login":"machine"`) || !strings.Contains(c.sent[0], `"number":11`) {
		t.Fatalf("want one lookup naming machine and #11, then one mutation; sent:\n%s", strings.Join(c.sent, "\n\n"))
	}
	for _, want := range []string{"addAssigneesToAssignable", `"assignableId":"I11"`, `"assigneeIds":["U7"]`} {
		if !strings.Contains(c.sent[1], want) {
			t.Errorf("mutation lacks %s:\n%s", want, c.sent[1])
		}
	}
}

func TestAssignUserUnknownLogin(t *testing.T) {
	notFound := &api.GraphQLError{Errors: []api.GraphQLErrorItem{{Type: "NOT_FOUND", Path: []any{"user"}}}}
	c := &writeClient{t: t, answers: []fakeResponse{
		{match: `user(login: $login)`, data: `{"user":null,"repository":{"id":"R1","issue":{"id":"I11"}}}`, err: notFound},
	}}
	err := NewWriter(c, nil, "o", "r").AssignUser(context.Background(), 11, "nobody")
	if err == nil || !strings.Contains(err.Error(), "nobody") {
		t.Fatalf("err = %v, want one naming the login", err)
	}
}

func TestAssignMissingIssue(t *testing.T) {
	notFound := &api.GraphQLError{Errors: []api.GraphQLErrorItem{{Type: "NOT_FOUND", Path: []any{"repository", "issue"}}}}
	c := &writeClient{t: t, answers: []fakeResponse{
		{match: `viewer { id }`, data: `{"viewer":{"id":"U1"},"repository":{"id":"R1","issue":null}}`, err: notFound},
	}}
	err := NewWriter(c, nil, "o", "r").Assign(context.Background(), repo, 99)
	var nie *model.NotIssueError
	if !errors.As(err, &nie) || nie.Number != 99 {
		t.Fatalf("err = %v, want a NotIssueError for #99", err)
	}
}

// W2's offline shape for the assign write.
func TestAssignRefused(t *testing.T) {
	c := &writeClient{t: t, answers: []fakeResponse{
		{match: `viewer { id }`, data: `{"viewer":{"id":"U1"},"repository":{"id":"R1","issue":{"id":"I11"}}}`},
		{match: "addAssigneesToAssignable", err: &api.GraphQLError{Errors: []api.GraphQLErrorItem{{Type: "FORBIDDEN", Message: "no"}}}},
	}}
	err := NewWriter(c, nil, "o", "r").Assign(context.Background(), repo, 11)
	if err == nil || !strings.Contains(err.Error(), "GitHub refused the write (assigning the current user to #11)") {
		t.Fatalf("err = %v, want GitHub refused the write", err)
	}
}

func TestCloseThenCommentShareOneLookup(t *testing.T) {
	c := &writeClient{t: t, answers: []fakeResponse{
		{match: `issue(number: $number) { id }`, data: `{"repository":{"issue":{"id":"I10"}}}`},
		{match: "closeIssue", data: `{"closeIssue":{"clientMutationId":null}}`},
		{match: "addComment", data: `{"addComment":{"clientMutationId":null}}`},
	}}
	w := NewWriter(c, nil, "o", "r")
	if err := w.Close(context.Background(), repo, 10, model.CloseCompleted); err != nil {
		t.Fatal(err)
	}
	if err := w.Comment(context.Background(), repo, 10, "Closed."); err != nil {
		t.Fatal(err)
	}
	if len(c.sent) != 3 || strings.Contains(c.sent[0], "mutation") || !strings.Contains(c.sent[0], `"number":10`) {
		t.Fatalf("want one lookup naming #10, then two mutations; sent:\n%s", strings.Join(c.sent, "\n\n"))
	}
	for _, want := range []string{"mutation", `"issueId":"I10"`, `"stateReason":"COMPLETED"`} {
		if !strings.Contains(c.sent[1], want) {
			t.Errorf("close lacks %s:\n%s", want, c.sent[1])
		}
	}
	for _, want := range []string{"mutation", `"subjectId":"I10"`, `"body":"Closed."`} {
		if !strings.Contains(c.sent[2], want) {
			t.Errorf("comment lacks %s:\n%s", want, c.sent[2])
		}
	}
}

func TestCloseNotPlanned(t *testing.T) {
	c := &writeClient{t: t, answers: []fakeResponse{
		{match: `issue(number: $number) { id }`, data: `{"repository":{"issue":{"id":"I11"}}}`},
		{match: "closeIssue", data: `{"closeIssue":{"clientMutationId":null}}`},
	}}
	if err := NewWriter(c, nil, "o", "r").Close(context.Background(), repo, 11, model.CloseNotPlanned); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(c.sent[1], `"stateReason":"NOT_PLANNED"`) {
		t.Errorf("close lacks NOT_PLANNED:\n%s", c.sent[1])
	}
}

func TestCloseMissingIssue(t *testing.T) {
	notFound := &api.GraphQLError{Errors: []api.GraphQLErrorItem{{Type: "NOT_FOUND", Path: []any{"repository", "issue"}}}}
	c := &writeClient{t: t, answers: []fakeResponse{
		{match: `issue(number: $number) { id }`, data: `{"repository":{"issue":null}}`, err: notFound},
	}}
	err := NewWriter(c, nil, "o", "r").Close(context.Background(), repo, 99, model.CloseCompleted)
	var nie *model.NotIssueError
	if !errors.As(err, &nie) || nie.Number != 99 {
		t.Fatalf("err = %v, want a NotIssueError for #99", err)
	}
}

func TestCloseRefused(t *testing.T) {
	c := &writeClient{t: t, answers: []fakeResponse{
		{match: `issue(number: $number) { id }`, data: `{"repository":{"issue":{"id":"I11"}}}`},
		{match: "closeIssue", err: &api.GraphQLError{Errors: []api.GraphQLErrorItem{{Type: "FORBIDDEN", Message: "no"}}}},
	}}
	err := NewWriter(c, nil, "o", "r").Close(context.Background(), repo, 11, model.CloseCompleted)
	if err == nil || !strings.Contains(err.Error(), "GitHub refused the write (closing #11 as completed)") {
		t.Fatalf("err = %v, want GitHub refused the write", err)
	}
}

// #54's design, The GitHub writer: a ticket with its parent and no label is
// one lookup, of the repository and the parent, and one createIssue.
func TestCreateIssueWithParent(t *testing.T) {
	c := &writeClient{t: t, answers: []fakeResponse{
		{match: `issue(number: $number)`, data: `{"repository":{"id":"R1","issue":{"id":"I10"}}}`},
		{match: "createIssue", data: `{"createIssue":{"issue":{"id":"I13","number":13}}}`},
	}}
	n, err := NewWriter(c, nil, "o", "r").CreateIssue(context.Background(), repo, model.NewIssue{Title: "T", Body: "B", Parent: 10})
	if err != nil || n != 13 {
		t.Fatalf("got %d, %v; want 13", n, err)
	}
	if len(c.sent) != 2 {
		t.Fatalf("sent %d requests, want a lookup and one mutation", len(c.sent))
	}
	if strings.Contains(c.sent[0], "label(") || !strings.Contains(c.sent[0], `"number":10`) {
		t.Errorf("the lookup reads the parent and no label:\n%s", c.sent[0])
	}
	for _, want := range []string{`"repositoryId":"R1"`, `"parentIssueId":"I10"`, `"title":"T"`, `"body":"B"`} {
		if !strings.Contains(c.sent[1], want) {
			t.Errorf("mutation lacks %s:\n%s", want, c.sent[1])
		}
	}
	if strings.Contains(c.sent[1], "labelIds") {
		t.Errorf("mutation has labelIds with no label:\n%s", c.sent[1])
	}
}

// A label and a parent share the one lookup.
func TestCreateIssueWithLabelAndParent(t *testing.T) {
	c := &writeClient{t: t, answers: []fakeResponse{
		{match: `label(name: $label)`, data: `{"repository":{"id":"R1","label":{"id":"L1"},"issue":{"id":"I10"}}}`},
		{match: "createIssue", data: `{"createIssue":{"issue":{"id":"I13","number":13}}}`},
	}}
	if _, err := NewWriter(c, nil, "o", "r").CreateIssue(context.Background(), repo, model.NewIssue{Title: "T", Body: "B", Label: model.LabelQuickfix, Parent: 10}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(c.sent[0], `issue(number: $number)`) {
		t.Errorf("the lookup lacks the parent:\n%s", c.sent[0])
	}
	for _, want := range []string{`"labelIds":["L1"]`, `"parentIssueId":"I10"`} {
		if !strings.Contains(c.sent[1], want) {
			t.Errorf("mutation lacks %s:\n%s", want, c.sent[1])
		}
	}
}

func TestCreateIssueMissingParent(t *testing.T) {
	notFound := &api.GraphQLError{Errors: []api.GraphQLErrorItem{{Type: "NOT_FOUND", Path: []any{"repository", "issue"}}}}
	c := &writeClient{t: t, answers: []fakeResponse{
		{match: `issue(number: $number)`, data: `{"repository":{"id":"R1","issue":null}}`, err: notFound},
	}}
	_, err := NewWriter(c, nil, "o", "r").CreateIssue(context.Background(), repo, model.NewIssue{Title: "T", Parent: 99})
	var notIssue *model.NotIssueError
	if !errors.As(err, &notIssue) || notIssue.Number != 99 {
		t.Fatalf("err = %v, want #99 isn't an issue", err)
	}
}

// AddBlockedBy on a ticket the writer just created needs only the blocker's
// id, then one addBlockedBy.
func TestAddBlockedBy(t *testing.T) {
	c := &writeClient{t: t, answers: []fakeResponse{
		{match: `issue(number: $number)`, data: `{"repository":{"id":"R1","issue":{"id":"I10"}}}`},
		{match: "createIssue", data: `{"createIssue":{"issue":{"id":"I13","number":13}}}`},
		{match: `issue(number: $number) { id }`, data: `{"repository":{"issue":{"id":"I12"}}}`},
		{match: "addBlockedBy", data: `{"addBlockedBy":{"clientMutationId":null}}`},
	}}
	w := NewWriter(c, nil, "o", "r")
	if _, err := w.CreateIssue(context.Background(), repo, model.NewIssue{Title: "T", Body: "B", Parent: 10}); err != nil {
		t.Fatal(err)
	}
	if err := w.AddBlockedBy(context.Background(), repo, 13, 12); err != nil {
		t.Fatal(err)
	}
	if len(c.sent) != 4 || !strings.Contains(c.sent[2], `"number":12`) {
		t.Fatalf("want one lookup, of #12 only, before the mutation; sent:\n%s", strings.Join(c.sent, "\n---\n"))
	}
	for _, want := range []string{"mutation", `"issueId":"I13"`, `"blockingIssueId":"I12"`} {
		if !strings.Contains(c.sent[3], want) {
			t.Errorf("mutation lacks %s:\n%s", want, c.sent[3])
		}
	}
}

func TestAddBlockedByRefused(t *testing.T) {
	c := &writeClient{t: t, answers: []fakeResponse{
		{match: `issue(number: $number) { id }`, data: `{"repository":{"issue":{"id":"I13"}}}`},
		{match: `issue(number: $number) { id }`, data: `{"repository":{"issue":{"id":"I12"}}}`},
		{match: "addBlockedBy", err: &api.GraphQLError{Errors: []api.GraphQLErrorItem{{Type: "FORBIDDEN", Message: "no"}}}},
	}}
	err := NewWriter(c, nil, "o", "r").AddBlockedBy(context.Background(), repo, 13, 12)
	if err == nil || !strings.Contains(err.Error(), "GitHub refused the write (marking #13 as blocked by #12)") {
		t.Fatalf("err = %v", err)
	}
}

// PostStatus is one REST request, to the commit's statuses, with no lookup.
func TestPostStatus(t *testing.T) {
	c := &restClient{body: `{"id":1,"state":"success"}`}
	if err := NewWriter(&writeClient{t: t}, c, "o", "r").PostStatus(context.Background(), repo, "abc123", "adp-check", "Why it passes"); err != nil {
		t.Fatal(err)
	}
	if c.method != "POST" || c.path != "repos/o/r/statuses/abc123" {
		t.Errorf("sent %s %s", c.method, c.path)
	}
	var got map[string]string
	if err := json.Unmarshal([]byte(c.sent), &got); err != nil {
		t.Fatalf("body %q: %v", c.sent, err)
	}
	want := map[string]string{"state": "success", "context": "adp-check", "description": "Why it passes"}
	if !maps.Equal(got, want) {
		t.Errorf("body = %v, want %v", got, want)
	}
}

// GitHub refuses a login without access with a 403 or a 404, which say what
// access posting needs. A rate limit's 403, and any other failure, don't.
func TestPostStatusFails(t *testing.T) {
	const access = "needs write access to the repository"
	for _, tt := range []struct {
		name    string
		err     error
		message string
		refused bool
	}{
		{"403", &api.HTTPError{StatusCode: 403, Message: "Resource not accessible"}, "Resource not accessible", true},
		{"404", &api.HTTPError{StatusCode: 404, Message: "Not Found"}, "Not Found", true},
		{"primary rate limit", &api.HTTPError{StatusCode: 403, Message: "Slow down",
			Headers: http.Header{"X-Ratelimit-Remaining": {"0"}}}, "Slow down", false},
		{"secondary rate limit", &api.HTTPError{StatusCode: 403, Message: "Slow down",
			Headers: http.Header{"Retry-After": {"60"}}}, "Slow down", false},
		{"rate limit by its message", &api.HTTPError{StatusCode: 403,
			Message: "You have exceeded a secondary rate limit"}, "You have exceeded a secondary rate limit", false},
		{"422", &api.HTTPError{StatusCode: 422, Message: "No commit found for SHA: abc123"}, "No commit found", false},
		{"no response", errors.New("boom"), "boom", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := NewWriter(&writeClient{t: t}, &restClient{err: tt.err}, "o", "r").PostStatus(context.Background(), repo, "abc123", "adp-check", "d")
			if err == nil || !errors.Is(err, tt.err) || !strings.Contains(err.Error(), tt.message) ||
				!strings.Contains(err.Error(), "posting adp-check on commit abc123") {
				t.Fatalf("err = %v, want one naming the write, with GitHub's message %q", err, tt.message)
			}
			if got := strings.Contains(err.Error(), access); got != tt.refused {
				t.Errorf("err = %v; says it %s: %v, want %v", err, access, got, tt.refused)
			}
		})
	}
}
