//go:build contract

package contract

import (
	"encoding/json"
	"testing"

	"adp/internal/github"
)

// The reader's batch of issues by number stays under GitHub's limit of
// 500,000 possible nodes in one query (design.md, The GitHub reader,
// Paging). GitHub works the count out from the query's page sizes, so any
// existing issues will do.
func TestReaderIssueBatchFitsNodeLimit(t *testing.T) {
	rec := newRecorder(t)
	out := gh(t, "issue", "list", "--state", "all", "--limit", num(github.IssuesPerQuery), "--json", "number")
	var list []struct{ Number int }
	if err := json.Unmarshal([]byte(out), &list); err != nil {
		t.Fatalf("gh issue list: %v\n%s", err, out)
	}
	if len(list) < github.IssuesPerQuery {
		t.Fatalf("the scratch repository has %d issues; this test needs %d", len(list), github.IssuesPerQuery)
	}
	var ns []int
	for _, i := range list {
		ns = append(ns, i.Number)
	}
	readIssues(t, rec, ns...)
	if len(rec.log) != 1 {
		t.Errorf("the reader sent %d queries for %d issues, want 1", len(rec.log), len(ns))
	}
}
