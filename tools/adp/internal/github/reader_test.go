package github

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/cli/go-gh/v2/pkg/api"

	"adp/internal/model"
)

// fakeClient answers each query with the first response whose key the query
// contains, decoding its data as go-gh does before returning any error.
type fakeClient struct {
	t         *testing.T
	responses []fakeResponse
	queries   []string
}

type fakeResponse struct {
	match string // a substring of the query, or of its variables' JSON
	data  string
	err   error
}

func (c *fakeClient) DoWithContext(_ context.Context, query string, vars map[string]any, resp any) error {
	v, _ := json.Marshal(vars)
	c.queries = append(c.queries, query)
	if strings.Contains(query, "mutation") {
		c.t.Fatalf("the reader sent a mutation: %s", query)
	}
	for i, r := range c.responses {
		if strings.Contains(query, r.match) || strings.Contains(string(v), r.match) {
			c.responses = append(c.responses[:i], c.responses[i+1:]...)
			if err := json.Unmarshal([]byte(r.data), resp); err != nil {
				c.t.Fatalf("bad fixture %q: %v", r.match, err)
			}
			return r.err
		}
	}
	c.t.Fatalf("unexpected query %s with %s", query, v)
	return nil
}

func labels(names ...string) string {
	var nodes []string
	for _, n := range names {
		nodes = append(nodes, `{"name":"`+n+`"}`)
	}
	return `{"pageInfo":{"hasNextPage":false},"nodes":[` + strings.Join(nodes, ",") + `]}`
}

func node(id string, n int, body, labelConn string) string {
	b, _ := json.Marshal(body)
	return `"id":"` + id + `","number":` + itoa(n) + `,"state":"OPEN","stateReason":null,"body":` + string(b) + `,"labels":` + labelConn
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

func TestIssuesWithPaging(t *testing.T) {
	c := &fakeClient{t: t, responses: []fakeResponse{
		{match: "i8: issueOrPullRequest", data: `{"repository":{"i8":{"__typename":"Issue",` +
			node("I8", 8, "ADP-Slice: S1", labels()) +
			`,"parent":{` + node("I1", 1, "", labels("adp:change")) +
			`,"subIssues":{"pageInfo":{"hasNextPage":true,"endCursor":"c1"},"nodes":[{` + node("I8", 8, "ADP-Slice: S1", labels()) + `}]}}` +
			`,"subIssues":{"pageInfo":{"hasNextPage":false},"nodes":[]}}}}`},
		{match: `"after":"c1"`, data: `{"node":{"subIssues":{"pageInfo":{"hasNextPage":false},"nodes":[{` +
			node("I9", 9, "ADP-Slice: S2", `{"pageInfo":{"hasNextPage":true,"endCursor":"l1"},"nodes":[{"name":"a"}]}`) + `}]}}}`},
		{match: `"after":"l1"`, data: `{"node":{"labels":` + labels("b") + `}}`},
	}}
	got, err := NewReader(c, "o", "r").Issues(context.Background(), []int{8})
	if err != nil {
		t.Fatal(err)
	}
	want := map[int]*model.Issue{
		1: {Number: 1, State: "OPEN", Labels: []string{"adp:change"}, SubIssues: []int{8, 9}},
		8: {Number: 8, State: "OPEN", Body: "ADP-Slice: S1", Parent: 1},
		9: {Number: 9, State: "OPEN", Body: "ADP-Slice: S2", Parent: 1, Labels: []string{"a", "b"}},
	}
	if !reflect.DeepEqual(got, want) {
		for n, i := range got {
			t.Logf("#%d %+v", n, *i)
		}
		t.Errorf("Issues didn't build the expected facts")
	}
}

func TestIssuesNotAnIssue(t *testing.T) {
	notFound := &api.GraphQLError{Errors: []api.GraphQLErrorItem{{Type: "NOT_FOUND", Path: []any{"repository", "i99"}}}}
	for _, tt := range []struct {
		name string
		resp fakeResponse
		want model.NotIssueError
	}{
		{"missing", fakeResponse{match: "i99", data: `{"repository":{"i99":null}}`, err: notFound}, model.NotIssueError{Number: 99}},
		{"pull request", fakeResponse{match: "i5", data: `{"repository":{"i5":{"__typename":"PullRequest"}}}`}, model.NotIssueError{Number: 5, IsPR: true}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := &fakeClient{t: t, responses: []fakeResponse{tt.resp}}
			_, err := NewReader(c, "o", "r").Issues(context.Background(), []int{tt.want.Number})
			var ni *model.NotIssueError
			if !errors.As(err, &ni) || *ni != tt.want {
				t.Errorf("err = %v, want %+v", err, tt.want)
			}
		})
	}
}

func TestIssuesOtherErrorFails(t *testing.T) {
	other := &api.GraphQLError{Errors: []api.GraphQLErrorItem{{Type: "RATE_LIMITED", Message: "slow down"}}}
	c := &fakeClient{t: t, responses: []fakeResponse{{match: "i8", data: `{"repository":{"i8":null}}`, err: other}}}
	_, err := NewReader(c, "o", "r").Issues(context.Background(), []int{8})
	if err == nil || !strings.Contains(err.Error(), "slow down") {
		t.Errorf("err = %v, want the GraphQL error", err)
	}
}

func TestIssuesBatchesOf20(t *testing.T) {
	const total = 45
	var responses []fakeResponse
	for _, first := range []int{1, 21, 41} {
		var parts []string
		for n := first; n < first+20 && n <= total; n++ {
			parts = append(parts, `"i`+itoa(n)+`":{"__typename":"Issue",`+node("I", n, "", labels())+`,"subIssues":{"pageInfo":{"hasNextPage":false},"nodes":[]}}`)
		}
		responses = append(responses, fakeResponse{match: "i" + itoa(first) + ": ", data: `{"repository":{` + strings.Join(parts, ",") + `}}`})
	}
	c := &fakeClient{t: t, responses: responses}
	var numbers []int
	for n := 1; n <= total; n++ {
		numbers = append(numbers, n)
	}
	got, err := NewReader(c, "o", "r").Issues(context.Background(), numbers)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != total || len(c.queries) != 3 {
		t.Errorf("read %d issues in %d queries, want %d in 3", len(got), len(c.queries), total)
	}
	for _, q := range c.queries {
		if n := strings.Count(q, "issueOrPullRequest("); n > 20 {
			t.Errorf("a query reads %d issues, want at most 20", n)
		}
	}
}

func TestRepo(t *testing.T) {
	c := &fakeClient{t: t, responses: []fakeResponse{{match: "defaultBranchRef",
		data: `{"repository":{"defaultBranchRef":{"name":"main","target":{"oid":"abc"}}}}`}}}
	name, oid, err := NewReader(c, "o", "r").Repo(context.Background())
	if err != nil || name != "main" || oid != "abc" {
		t.Errorf("Repo = %q, %q, %v", name, oid, err)
	}

	notFound := &api.GraphQLError{Errors: []api.GraphQLErrorItem{{Type: "NOT_FOUND", Path: []any{"repository"}}}}
	c = &fakeClient{t: t, responses: []fakeResponse{{match: "defaultBranchRef", data: `{"repository":null}`, err: notFound}}}
	if _, _, err := NewReader(c, "o", "r").Repo(context.Background()); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("err = %v, want not found", err)
	}
}

func prJSON(n int, state, base, body string) string {
	b, _ := json.Marshal(body)
	return `{"number":` + itoa(n) + `,"state":"` + state + `","baseRefName":"` + base + `","body":` + string(b) + `}`
}

func TestOpenPRsWithPaging(t *testing.T) {
	c := &fakeClient{t: t, responses: []fakeResponse{
		{match: `"after":null`, data: `{"repository":{"pullRequests":{"pageInfo":{"hasNextPage":true,"endCursor":"p1"},"nodes":[` +
			prJSON(40, "OPEN", "main", "ADP-Ticket: #11") + `]}}}`},
		{match: `"after":"p1"`, data: `{"repository":{"pullRequests":{"pageInfo":{"hasNextPage":false},"nodes":[` +
			prJSON(41, "OPEN", "release-1", "") + `]}}}`},
	}}
	got, err := NewReader(c, "o", "r").OpenPRs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []model.PR{{Number: 40, State: "OPEN", Base: "main", Body: "ADP-Ticket: #11"}, {Number: 41, State: "OPEN", Base: "release-1"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("OpenPRs = %+v, want %+v", got, want)
	}
	if !strings.Contains(c.queries[0], "states: OPEN") {
		t.Errorf("query doesn't ask for open PRs only: %s", c.queries[0])
	}
}

func TestOpenPRsError(t *testing.T) {
	c := &fakeClient{t: t, responses: []fakeResponse{{match: "pullRequests", data: `{}`, err: errors.New("rate limited")}}}
	if _, err := NewReader(c, "o", "r").OpenPRs(context.Background()); err == nil || !strings.Contains(err.Error(), "rate limited") {
		t.Errorf("err = %v, want the error", err)
	}
}

func event(cross bool, source string) string {
	c, _ := json.Marshal(cross)
	return `{"isCrossRepository":` + string(c) + `,"source":` + source + `}`
}

func pr(n int, state, base, body string) string {
	return `{"__typename":"PullRequest",` + prJSON(n, state, base, body)[1:]
}

func TestTimeline(t *testing.T) {
	c := &fakeClient{t: t, responses: []fakeResponse{
		{match: "i11: issue(number: 11)", data: `{"repository":{` +
			`"i11":{"id":"I11","timelineItems":{"pageInfo":{"hasNextPage":true,"endCursor":"t1"},"nodes":[` +
			event(false, pr(41, "MERGED", "main", "ADP-Ticket: #11")) + `,` +
			event(true, pr(7, "MERGED", "main", "ADP-Ticket: #11")) + `,` + // another repository's PR
			event(false, `{"__typename":"Issue"}`) + `,` + // an issue that mentions it
			event(false, pr(41, "MERGED", "main", "ADP-Ticket: #11")) + `]}},` + // the same PR again
			`"i12":{"id":"I12","timelineItems":{"pageInfo":{"hasNextPage":false},"nodes":[]}}}}`},
		{match: `"after":"t1"`, data: `{"node":{"timelineItems":{"pageInfo":{"hasNextPage":false},"nodes":[` +
			event(false, pr(42, "CLOSED", "main", "ADP-Ticket: #11")) + `]}}}`},
	}}
	got, err := NewReader(c, "o", "r").Timeline(context.Background(), []int{11, 12})
	if err != nil {
		t.Fatal(err)
	}
	want := map[int][]model.PR{11: {
		{Number: 41, State: "MERGED", Base: "main", Body: "ADP-Ticket: #11"},
		{Number: 42, State: "CLOSED", Base: "main", Body: "ADP-Ticket: #11"},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Timeline = %+v, want %+v", got, want)
	}
	if !strings.Contains(c.queries[0], "itemTypes: [CROSS_REFERENCED_EVENT]") {
		t.Errorf("query doesn't ask for cross-references only: %s", c.queries[0])
	}
}

func TestTimelineBatchesOf50(t *testing.T) {
	const total = 120
	var responses []fakeResponse
	for _, first := range []int{1, 51, 101} {
		var parts []string
		for n := first; n < first+50 && n <= total; n++ {
			parts = append(parts, `"i`+itoa(n)+`":{"id":"I","timelineItems":{"pageInfo":{"hasNextPage":false},"nodes":[]}}`)
		}
		responses = append(responses, fakeResponse{match: "i" + itoa(first) + ": ", data: `{"repository":{` + strings.Join(parts, ",") + `}}`})
	}
	c := &fakeClient{t: t, responses: responses}
	var tickets []int
	for n := 1; n <= total; n++ {
		tickets = append(tickets, n)
	}
	if _, err := NewReader(c, "o", "r").Timeline(context.Background(), tickets); err != nil {
		t.Fatal(err)
	}
	if len(c.queries) != 3 {
		t.Errorf("sent %d queries for %d tickets, want 3", len(c.queries), total)
	}
	for _, q := range c.queries {
		if n := strings.Count(q, "timelineItems("); n > TimelinesPerQuery {
			t.Errorf("a query reads %d timelines, want at most %d", n, TimelinesPerQuery)
		}
	}
}
