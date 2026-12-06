package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
	return `"id":"` + id + `","number":` + itoa(n) + `,"title":"T` + itoa(n) + `","state":"OPEN","stateReason":null,"body":` + string(b) + `,"labels":` + labelConn
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

// subIssuePages checks that every page of sub-issues the reader asked for,
// by label, by number or as a follow-up, is SubIssuesPerPage long: a
// smaller page costs fewer GraphQL points (#204's design, A PR's live run
// within its budget).
func subIssuePages(t *testing.T, queries []string) {
	t.Helper()
	want := fmt.Sprintf("subIssues(first: %d", SubIssuesPerPage)
	seen := false
	for _, q := range queries {
		if n := strings.Count(q, "subIssues("); n > 0 {
			seen = true
			if strings.Count(q, want) != n {
				t.Errorf("a page of sub-issues isn't %d long: %s", SubIssuesPerPage, q)
			}
		}
	}
	if !seen {
		t.Error("the reader asked for no sub-issues")
	}
}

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
		1: {Number: 1, Title: "T1", State: "OPEN", Labels: []string{"adp:change"}, SubIssues: []int{8, 9}},
		8: {Number: 8, Title: "T8", State: "OPEN", Body: "ADP-Slice: S1", Parent: 1},
		9: {Number: 9, Title: "T9", State: "OPEN", Body: "ADP-Slice: S2", Parent: 1, Labels: []string{"a", "b"}},
	}
	if !reflect.DeepEqual(got, want) {
		for n, i := range got {
			t.Logf("#%d %+v", n, *i)
		}
		t.Errorf("Issues didn't build the expected facts")
	}
	subIssuePages(t, c.queries)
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

func TestOverviewWithPaging(t *testing.T) {
	page := func(more bool, cursor string, nodes ...string) string {
		pi := `{"hasNextPage":false}`
		if more {
			pi = `{"hasNextPage":true,"endCursor":"` + cursor + `"}`
		}
		return `{"repository":{"issues":{"pageInfo":` + pi + `,"nodes":[` + strings.Join(nodes, ",") + `]}}}`
	}
	noSubs := `"subIssues":{"pageInfo":{"hasNextPage":false},"nodes":[]}`
	c := &fakeClient{t: t, responses: []fakeResponse{
		{match: `"after":null,"label":"adp:change"`, data: page(true, "p1",
			`{`+node("I1", 1, "", labels("adp:change"))+
				`,"subIssues":{"pageInfo":{"hasNextPage":true,"endCursor":"s1"},"nodes":[{`+node("I2", 2, "ADP-Slice: S1", labels())+`}]}}`)},
		{match: `"after":"p1","label":"adp:change"`, data: page(false, "",
			`{`+node("I3", 3, "", labels("adp:change"))+`,`+noSubs+`}`)},
		{match: `"label":"adp:quickfix"`, data: page(false, "",
			`{`+node("I4", 4, "", labels("adp:quickfix"))+`,`+noSubs+`}`)},
		{match: "i5: issueOrPullRequest", data: `{"repository":{"i5":{"__typename":"PullRequest"},"i99":null,"i30":{"__typename":"Issue",` +
			node("I30", 30, "", labels()) + `,"parent":null,` + noSubs + `}}}`,
			err: &api.GraphQLError{Errors: []api.GraphQLErrorItem{{Type: "NOT_FOUND", Path: []any{"repository", "i99"}}}}},
		{match: `"after":"s1"`, data: `{"node":{"subIssues":{"pageInfo":{"hasNextPage":false},"nodes":[{` +
			node("I6", 6, "ADP-Slice: S2", labels()) + `}]}}}`},
	}}
	got, notIssues, err := NewReader(c, "o", "r").Overview(context.Background(), []int{5, 30, 99})
	if err != nil {
		t.Fatal(err)
	}
	want := map[int]*model.Issue{
		1:  {Number: 1, Title: "T1", State: "OPEN", Labels: []string{"adp:change"}, SubIssues: []int{2, 6}},
		2:  {Number: 2, Title: "T2", State: "OPEN", Body: "ADP-Slice: S1", Parent: 1},
		3:  {Number: 3, Title: "T3", State: "OPEN", Labels: []string{"adp:change"}},
		4:  {Number: 4, Title: "T4", State: "OPEN", Labels: []string{"adp:quickfix"}},
		6:  {Number: 6, Title: "T6", State: "OPEN", Body: "ADP-Slice: S2", Parent: 1},
		30: {Number: 30, Title: "T30", State: "OPEN"},
	}
	if !reflect.DeepEqual(got, want) {
		for n, i := range got {
			t.Logf("#%d %+v", n, *i)
		}
		t.Errorf("Overview didn't build the expected facts")
	}
	if !reflect.DeepEqual(notIssues, []int{5, 99}) {
		t.Errorf("not issues = %v, want [5 99]", notIssues)
	}
	for _, q := range c.queries {
		if strings.Contains(q, "issues(states: OPEN") && !strings.Contains(q, "first: 40,") {
			t.Errorf("a page by label isn't %d issues: %s", LabeledPerPage, q)
		}
	}
	subIssuePages(t, c.queries)
}

// A request that fails partway fails the whole read (E3).
func TestOverviewFailsPartway(t *testing.T) {
	c := &fakeClient{t: t, responses: []fakeResponse{
		{match: `"after":null,"label":"adp:change"`, data: `{"repository":{"issues":{"pageInfo":{"hasNextPage":true,"endCursor":"p1"},"nodes":[]}}}`},
		{match: `"after":"p1"`, data: `{}`, err: errors.New("API rate limit exceeded")},
	}}
	_, _, err := NewReader(c, "o", "r").Overview(context.Background(), nil)
	if err == nil || !strings.Contains(err.Error(), "rate limit") || !strings.Contains(err.Error(), "adp:change") {
		t.Errorf("err = %v, want the failed page named", err)
	}
}

// A host without sub-issues is an unmet requirement (E4).
func TestNoSubIssuesField(t *testing.T) {
	for _, item := range []api.GraphQLErrorItem{
		{Message: "Field 'subIssues' doesn't exist on type 'Issue'"},
		{Message: "unknown", Extensions: map[string]any{"code": "undefinedField", "fieldName": "parent"}},
	} {
		gqlErr := &api.GraphQLError{Errors: []api.GraphQLErrorItem{item}}
		for name, read := range map[string]func(*Reader) error{
			"by number": func(r *Reader) error { _, err := r.Issues(context.Background(), []int{8}); return err },
			"by label":  func(r *Reader) error { _, _, err := r.Overview(context.Background(), nil); return err },
		} {
			c := &fakeClient{t: t, responses: []fakeResponse{{match: "query", data: `{}`, err: gqlErr}}}
			err := read(NewReader(c, "o", "r"))
			var fe *FeatureError
			if !errors.As(err, &fe) || fe.Feature != "sub-issues" || err.Error() != "this GitHub host doesn't support sub-issues, which ADP requires" {
				t.Errorf("%s, %q: err = %v, want the sub-issues requirement", name, item.Message, err)
			}
		}
	}
}

func prPage(hasNext bool, cursor string, files ...string) string {
	var nodes []string
	for _, f := range files {
		typ, path, _ := strings.Cut(f, " ")
		nodes = append(nodes, `{"path":"`+path+`","changeType":"`+typ+`"}`)
	}
	next, _ := json.Marshal(hasNext)
	return `{"repository":{"issueOrPullRequest":{"__typename":"PullRequest","number":40,"state":"OPEN","baseRefName":"main",` +
		`"title":"Fix #12","body":"ADP-Ticket: #11","headRefOid":"beef","headRepository":{"owner":{"login":"fork"},"name":"shop"},"files":{"pageInfo":{"hasNextPage":` + string(next) +
		`,"endCursor":"` + cursor + `"},"nodes":[` + strings.Join(nodes, ",") + `]}}}}`
}

// commitsPage is one page of a PR's commits: oid, message pairs.
func commitsPage(hasNext bool, cursor string, pairs ...string) string {
	var nodes []string
	for i := 0; i < len(pairs); i += 2 {
		m, _ := json.Marshal(pairs[i+1])
		nodes = append(nodes, `{"commit":{"oid":"`+pairs[i]+`","message":`+string(m)+`}}`)
	}
	next, _ := json.Marshal(hasNext)
	return `{"repository":{"pullRequest":{"commits":{"pageInfo":{"hasNextPage":` + string(next) + `,"endCursor":"` + cursor + `"},"nodes":[` + strings.Join(nodes, ",") + `]}}}}`
}

func TestPRWithFilesPaging(t *testing.T) {
	c := &fakeClient{t: t, responses: []fakeResponse{
		// The commits are read after the files, each page by its cursor.
		{match: "commits(first", data: commitsPage(true, "c1", "a1", "Start")},
		{match: "commits(first", data: commitsPage(false, "", "b2", "Fix #51's design\n\nMore.")},
		{match: `"after":null`, data: prPage(true, "f1", "MODIFIED docs/changes/10-pay/design.md")},
		{match: `"after":"f1"`, data: prPage(false, "", "DELETED README.md")},
	}}
	got, err := NewReader(c, "o", "r").PR(context.Background(), 40)
	if err != nil {
		t.Fatal(err)
	}
	want := model.PR{Number: 40, State: "OPEN", Base: "main", Title: "Fix #12", Body: "ADP-Ticket: #11", HeadOID: "beef", HeadRepo: "fork/shop", Files: []model.PRFile{
		{Path: "docs/changes/10-pay/design.md", ChangeType: "MODIFIED"}, {Path: "README.md", ChangeType: "DELETED"}},
		Commits: []model.Commit{{OID: "a1", Message: "Start"}, {OID: "b2", Message: "Fix #51's design\n\nMore."}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("PR = %+v, want %+v", got, want)
	}
}

func TestPRNotAPR(t *testing.T) {
	notFound := &api.GraphQLError{Errors: []api.GraphQLErrorItem{{Type: "NOT_FOUND", Path: []any{"repository", "issueOrPullRequest"}}}}
	for _, tt := range []struct {
		name string
		resp fakeResponse
		want model.NotPRError
	}{
		{"missing", fakeResponse{match: "issueOrPullRequest", data: `{"repository":{"issueOrPullRequest":null}}`, err: notFound}, model.NotPRError{Number: 99}},
		{"issue", fakeResponse{match: "issueOrPullRequest", data: `{"repository":{"issueOrPullRequest":{"__typename":"Issue"}}}`}, model.NotPRError{Number: 99, IsIssue: true}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := &fakeClient{t: t, responses: []fakeResponse{tt.resp}}
			_, err := NewReader(c, "o", "r").PR(context.Background(), 99)
			var np *model.NotPRError
			if !errors.As(err, &np) || *np != tt.want {
				t.Errorf("err = %v, want %+v", err, tt.want)
			}
		})
	}
}

func TestHeadContents(t *testing.T) {
	c := &fakeClient{t: t, responses: []fakeResponse{{match: "headRepository", data: `{"repository":{"pullRequest":{"headRepository":{` +
		`"f0":{"__typename":"Blob","text":"# A\n","isBinary":false,"isTruncated":false},` +
		`"f1":{"__typename":"Blob","text":"# B\n","isBinary":false,"isTruncated":false}}}}}`}}}
	got, err := NewReader(c, "o", "r").HeadContents(context.Background(), 40, "beef", []string{"a/design.md", `b "q"/design.md`})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]byte{"a/design.md": []byte("# A\n"), `b "q"/design.md`: []byte("# B\n")}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("HeadContents = %q, want %q", got, want)
	}
	// Paths go in variables, as oid:path, never into the query's text.
	if strings.Contains(c.queries[0], "design.md") {
		t.Errorf("a path is in the query text: %s", c.queries[0])
	}
}

func TestHeadContentsBatches(t *testing.T) {
	var paths []string
	for i := range 25 {
		paths = append(paths, fmt.Sprintf("p%d/design.md", i))
	}
	blob := func(from, to int) string {
		var out []string
		for i := from; i < to; i++ {
			out = append(out, fmt.Sprintf(`"f%d":{"__typename":"Blob","text":"x","isBinary":false,"isTruncated":false}`, i-from))
		}
		return `{"repository":{"pullRequest":{"headRepository":{` + strings.Join(out, ",") + `}}}}`
	}
	c := &fakeClient{t: t, responses: []fakeResponse{
		{match: `p0/design.md`, data: blob(0, 20)},
		{match: `p20/design.md`, data: blob(20, 25)},
	}}
	got, err := NewReader(c, "o", "r").HeadContents(context.Background(), 40, "beef", paths)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 25 || len(c.queries) != 2 {
		t.Errorf("read %d files in %d queries, want 25 in 2", len(got), len(c.queries))
	}
}

func TestHeadContentsFails(t *testing.T) {
	for _, tt := range []struct{ name, data, want string }{
		{"no head repository", `{"repository":{"pullRequest":{"headRepository":null}}}`, "head repository"},
		{"not a file", `{"repository":{"pullRequest":{"headRepository":{"f0":null}}}}`, "isn't a file"},
		{"binary", `{"repository":{"pullRequest":{"headRepository":{"f0":{"__typename":"Blob","text":null,"isBinary":true,"isTruncated":false}}}}}`, "isn't a text file"},
		{"truncated", `{"repository":{"pullRequest":{"headRepository":{"f0":{"__typename":"Blob","text":"x","isBinary":false,"isTruncated":true}}}}}`, "too large"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := &fakeClient{t: t, responses: []fakeResponse{{match: "headRepository", data: tt.data}}}
			_, err := NewReader(c, "o", "r").HeadContents(context.Background(), 40, "beef", []string{"d/design.md"})
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want %q", err, tt.want)
			}
		})
	}
}

// BranchHead reads a branch's head on GitHub for adp pr, and "" for a
// branch GitHub doesn't have.
func TestBranchHead(t *testing.T) {
	for _, tt := range []struct {
		name, data string
		want       string
	}{
		{"pushed", `{"repository":{"ref":{"target":{"oid":"beef"}}}}`, "beef"},
		{"not on GitHub", `{"repository":{"ref":null}}`, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := &fakeClient{t: t, responses: []fakeResponse{{match: `"qualifiedName":"refs/heads/work/s3"`, data: tt.data}}}
			got, err := NewReader(c, "o", "r").BranchHead(context.Background(), "work/s3")
			if err != nil || got != tt.want {
				t.Errorf("BranchHead = %q, %v; want %q", got, err, tt.want)
			}
		})
	}
	c := &fakeClient{t: t, responses: []fakeResponse{{match: "qualifiedName", data: `{}`, err: errors.New("rate limited")}}}
	if _, err := NewReader(c, "o", "r").BranchHead(context.Background(), "work"); err == nil || !strings.Contains(err.Error(), "rate limited") {
		t.Errorf("err = %v, want the read's error", err)
	}
}

// BranchCommits reads, page by page, the commits a PR from a branch would
// merge, from GitHub's comparison with the base (#172).
func TestBranchCommits(t *testing.T) {
	page := func(hasNext bool, cursor, oid, msg string) string {
		m, _ := json.Marshal(msg)
		next, _ := json.Marshal(hasNext)
		return `{"repository":{"ref":{"compare":{"commits":{"pageInfo":{"hasNextPage":` + string(next) + `,"endCursor":"` + cursor +
			`"},"nodes":[{"oid":"` + oid + `","message":` + string(m) + `}]}}}}}`
	}
	c := &fakeClient{t: t, responses: []fakeResponse{
		{match: `"after":null`, data: page(true, "c1", "a1", "Start")},
		{match: `"after":"c1"`, data: page(false, "", "b2", "Fix #51")},
	}}
	got, err := NewReader(c, "o", "r").BranchCommits(context.Background(), "main", "work/s3")
	want := []model.Commit{{OID: "a1", Message: "Start"}, {OID: "b2", Message: "Fix #51"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("BranchCommits = %+v, %v; want %+v", got, err, want)
	}
	if !strings.Contains(c.queries[0], "compare(headRef: $head)") {
		t.Errorf("query = %s, want a comparison", c.queries[0])
	}
	c = &fakeClient{t: t, responses: []fakeResponse{{match: `"head":"refs/heads/gone"`, data: `{"repository":{"ref":{"compare":null}}}`}}}
	if _, err := NewReader(c, "o", "r").BranchCommits(context.Background(), "main", "gone"); err == nil || !strings.Contains(err.Error(), "can't compare gone with main") {
		t.Errorf("err = %v, want can't compare", err)
	}
}

func TestIssuesAssignees(t *testing.T) {
	c := &fakeClient{t: t, responses: []fakeResponse{
		{match: "i8: issueOrPullRequest", data: `{"repository":{"i8":{"__typename":"Issue",` +
			node("I8", 8, "", labels()) + `,"assignees":{"nodes":[{"login":"ann"},{"login":"me"}]}` +
			`,"parent":null,"subIssues":{"pageInfo":{"hasNextPage":false},"nodes":[{` + node("I9", 9, "", labels()) + `}]}}}}`},
	}}
	got, err := NewReader(c, "o", "r").Issues(context.Background(), []int{8})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"ann", "me"}; !reflect.DeepEqual(got[8].Assignees, want) {
		t.Errorf("#8's assignees = %v, want %v", got[8].Assignees, want)
	}
	if got[9].Assignees != nil {
		t.Errorf("#9's assignees = %v, want nil", got[9].Assignees)
	}
	if !strings.Contains(c.queries[0], "assignees(first: 10) { nodes { login } }") {
		t.Errorf("the query doesn't read assignees: %s", c.queries[0])
	}
}

func TestViewer(t *testing.T) {
	c := &fakeClient{t: t, responses: []fakeResponse{{match: "viewer", data: `{"viewer":{"login":"me"}}`}}}
	got, err := NewReader(c, "o", "r").Viewer(context.Background())
	if err != nil || got != "me" {
		t.Errorf("Viewer = %q, %v, want me", got, err)
	}
	c = &fakeClient{t: t, responses: []fakeResponse{{match: "viewer", data: `{}`, err: errors.New("rate limited")}}}
	_, err = NewReader(c, "o", "r").Viewer(context.Background())
	if err == nil || !strings.Contains(err.Error(), "reading the current user from GitHub: rate limited") {
		t.Errorf("err = %v, want the read error", err)
	}
}

// HeadTreeOIDs resolves each directory at a PR's head to its tree, in one
// query; a path that is no tree there, or isn't there, has none.
func TestHeadTreeOIDs(t *testing.T) {
	c := &fakeClient{t: t, responses: []fakeResponse{{match: "headRepository", data: `{"repository":{"pullRequest":{"headRepository":{` +
		`"d0":{"__typename":"Tree","oid":"aaa1"},"d1":null,"d2":{"__typename":"Blob","oid":"bbb2"}}}}}`}}}
	got, err := NewReader(c, "o", "r").HeadTreeOIDs(context.Background(), 40, "beef", []string{".agents/skills", ".claude/skills", "x"})
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]string{".agents/skills": "aaa1"}; !reflect.DeepEqual(got, want) {
		t.Errorf("HeadTreeOIDs = %v, want %v", got, want)
	}
	if len(c.queries) != 1 || strings.Contains(c.queries[0], ".agents") {
		t.Errorf("want one query with the paths in variables: %q", c.queries)
	}
	c = &fakeClient{t: t, responses: []fakeResponse{{match: "headRepository", data: `{"repository":{"pullRequest":{"headRepository":null}}}`}}}
	if _, err := NewReader(c, "o", "r").HeadTreeOIDs(context.Background(), 40, "beef", []string{"d"}); err == nil || !strings.Contains(err.Error(), "head repository is gone") {
		t.Errorf("err = %v, want the head repository gone", err)
	}
}
