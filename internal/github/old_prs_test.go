package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/smoyerx/adp/internal/model"
)

// commitClient answers a query by commit from data, by alias, and keeps
// each query's variables.
type commitClient struct {
	answer func(vars map[string]any) string
	err    error
	vars   []map[string]any
	query  string
}

func (c *commitClient) DoWithContext(_ context.Context, query string, vars map[string]any, resp any) error {
	c.vars, c.query = append(c.vars, vars), query
	if c.err != nil {
		return c.err
	}
	return json.Unmarshal([]byte(`{"repository":{`+c.answer(vars)+`}}`), resp)
}

// DirEntries gives each directory's own entries with git's modes, and none
// for a path that is missing or isn't a directory.
func TestDirEntries(t *testing.T) {
	c := &commitClient{answer: func(map[string]any) string {
		return `"c0":{"__typename":"Commit"},` +
			`"c0d0":{"entries":[{"name":"adp-list","mode":16384,"oid":"t1"},{"name":"x","mode":33188,"oid":"b1"}]},` +
			`"c0d1":{"entries":[{"name":"adp-list","mode":40960,"oid":"b2"}]},` +
			`"c0d2":{"entries":[{"name":"install.sh","mode":33261,"oid":"b3"}]},` +
			`"c1":{"__typename":"Commit"},"c1d0":null,"c1d1":{},"c1d2":null`
	}}
	dirs := []string{".agents/skills", ".claude/skills", ".adp"}
	got, err := NewReader(c, "o", "r").DirEntries(context.Background(), []string{"aaa", "bbb"}, dirs)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]model.TreeEntry{
		"aaa": {
			{Path: ".agents/skills/adp-list", Mode: "040000", OID: "t1"},
			{Path: ".agents/skills/x", Mode: "100644", OID: "b1"},
			{Path: ".claude/skills/adp-list", Mode: "120000", OID: "b2"},
			{Path: ".adp/install.sh", Mode: "100755", OID: "b3"},
		},
		"bbb": {},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("DirEntries = %v, want %v", got, want)
	}
	wantVars := map[string]any{"owner": "o", "name": "r", "c0": "aaa", "c1": "bbb"}
	for i, commit := range []string{"aaa", "bbb"} {
		for j, d := range dirs {
			wantVars[fmt.Sprintf("c%dd%d", i, j)] = commit + ":" + d
		}
	}
	if len(c.vars) != 1 || !reflect.DeepEqual(c.vars[0], wantVars) {
		t.Errorf("variables %v, want %v", c.vars, wantVars)
	}
}

// Many commits are read over several queries.
func TestDirEntriesBatches(t *testing.T) {
	c := &commitClient{answer: func(vars map[string]any) string {
		var parts []string
		for i := 0; vars[fmt.Sprintf("c%d", i)] != nil; i++ {
			parts = append(parts, fmt.Sprintf(`"c%d":{"__typename":"Commit"},"c%dd0":{"entries":[{"name":"f","mode":33188,"oid":"of %s"}]}`, i, i, vars[fmt.Sprintf("c%d", i)]))
		}
		return strings.Join(parts, ",")
	}}
	var commits []string
	for i := range 2*CommitsPerQuery + 1 {
		commits = append(commits, fmt.Sprintf("commit%d", i))
	}
	got, err := NewReader(c, "o", "r").DirEntries(context.Background(), commits, []string{"d"})
	if err != nil {
		t.Fatal(err)
	}
	if len(c.vars) != 3 || len(got) != len(commits) {
		t.Errorf("%d queries for %d commits, want 3 for %d", len(c.vars), len(got), len(commits))
	}
	for _, commit := range commits {
		if e := got[commit]; len(e) != 1 || e[0].OID != "of "+commit {
			t.Errorf("%s has %v", commit, e)
		}
	}
}

// A commit the repository doesn't have is an error, never one with nothing
// in it, and so is a failed request.
func TestByCommitFails(t *testing.T) {
	for _, tt := range []struct {
		name string
		c    *commitClient
		want string
	}{
		{"missing", &commitClient{answer: func(map[string]any) string { return `"c0":null,"c0d0":null` }}, "no commit aaa"},
		{"not a commit", &commitClient{answer: func(map[string]any) string { return `"c0":{"__typename":"Blob"}` }}, "no commit aaa"},
		{"request", &commitClient{err: errors.New("rate limited")}, "rate limited"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := NewReader(tt.c, "o", "r")
			if got, err := r.DirEntries(context.Background(), []string{"aaa"}, []string{"d"}); err == nil || !strings.Contains(err.Error(), tt.want) || got != nil {
				t.Errorf("DirEntries = %v, %v, want an error with %q", got, err, tt.want)
			}
			if got, err := r.CommitStatuses(context.Background(), []string{"aaa"}, "adp-check"); err == nil || !strings.Contains(err.Error(), tt.want) || got != nil {
				t.Errorf("CommitStatuses = %v, %v, want an error with %q", got, err, tt.want)
			}
		})
	}
}

func TestCommitStatuses(t *testing.T) {
	c := &commitClient{answer: func(map[string]any) string {
		return `"c0":{"__typename":"Commit","status":{"context":{"state":"SUCCESS"}}},` +
			`"c1":{"__typename":"Commit","status":null},"c2":{"__typename":"Commit","status":{"context":null}}`
	}}
	got, err := NewReader(c, "o", "r").CommitStatuses(context.Background(), []string{"a", "b", "c"}, "adp-check")
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]string{"a": "SUCCESS"}; !reflect.DeepEqual(got, want) {
		t.Errorf("CommitStatuses = %v, want %v", got, want)
	}
	if c.vars[0]["context"] != "adp-check" || !strings.Contains(c.query, "context(name: $context)") {
		t.Errorf("sent %s with %v", c.query, c.vars[0])
	}
}

func TestMergeBase(t *testing.T) {
	pr := model.PR{Number: 10, BaseOID: "ba5e", HeadOID: "beef"}
	c := &restClient{body: `{"merge_base_commit":{"sha":"f00d"},"commits":[]}`}
	got, err := MergeBase(context.Background(), c, "o", "r", pr)
	if err != nil || got != "f00d" {
		t.Errorf("MergeBase = %q, %v, want f00d", got, err)
	}
	// The second page: only the first lists the changed files.
	if c.method != "GET" || c.path != "repos/o/r/compare/ba5e...beef?per_page=1&page=2" {
		t.Errorf("sent %s %s", c.method, c.path)
	}
	for _, c := range []*restClient{{body: `{}`}, {body: `<html>`}, {err: errors.New("HTTP 404: No common ancestor")}} {
		if got, err := MergeBase(context.Background(), c, "o", "r", pr); err == nil || !strings.Contains(err.Error(), "#10") || got != "" {
			t.Errorf("MergeBase = %q, %v, want an error naming #10", got, err)
		}
	}
}

// pagesClient answers each REST request with the next of its pages.
type pagesClient struct {
	pages []string
	paths []string
}

func (c *pagesClient) RequestWithContext(_ context.Context, _, path string, _ io.Reader) (*http.Response, error) {
	c.paths = append(c.paths, path)
	page := c.pages[0]
	c.pages = c.pages[1:]
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(page))}, nil
}

func TestCheckRuns(t *testing.T) {
	full := strings.Repeat(`{"id":1,"status":"completed","conclusion":"failure","app":{"id":7}},`, 100)
	c := &pagesClient{pages: []string{
		`{"check_runs":[` + strings.TrimSuffix(full, ",") + `]}`,
		`{"check_runs":[{"id":2,"status":"in_progress","conclusion":null,"app":{"id":8}}]}`,
	}}
	got, err := CheckRuns(context.Background(), c, "o", "r", "beef", "adp-check")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 101 || got[0] != (model.CheckRun{ID: 1, App: 7, Status: "completed", Conclusion: "failure"}) ||
		got[100] != (model.CheckRun{ID: 2, App: 8, Status: "in_progress"}) {
		t.Errorf("CheckRuns gave %d runs, the last %+v", len(got), got[len(got)-1])
	}
	const path = "repos/o/r/commits/beef/check-runs?check_name=adp-check&filter=latest&per_page=100&page="
	if !slices.Equal(c.paths, []string{path + "1", path + "2"}) {
		t.Errorf("asked for %q", c.paths)
	}
	if got, err := CheckRuns(context.Background(), &restClient{err: errors.New("HTTP 500")}, "o", "r", "beef", "adp-check"); err == nil || !strings.Contains(err.Error(), "HTTP 500") || got != nil {
		t.Errorf("CheckRuns = %v, %v, want the error", got, err)
	}
}
