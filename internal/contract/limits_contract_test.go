//go:build contract

package contract

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/smoyerx/adp/internal/github"
	"github.com/smoyerx/adp/internal/model"
)

// The reader's batch of issues by number stays under GitHub's limit of
// 500,000 possible nodes in one query (design.md, The GitHub reader,
// Paging). GitHub works the count out from the query's page sizes before it
// runs the query, so the numbers needn't be issues: a batch GitHub accepts
// gives issues or a NotIssueError, and one it refuses gives neither.
func TestReaderIssueBatchFitsNodeLimit(t *testing.T) {
	rec := newRecorder(t)
	var ns []int
	for n := 1; n <= github.IssuesPerQuery; n++ {
		ns = append(ns, n)
	}
	_, err := github.NewReader(rec, testRepo.repo.Owner, testRepo.repo.Name).Issues(context.Background(), ns)
	var nie *model.NotIssueError
	if err != nil && !errors.As(err, &nie) {
		t.Fatalf("reader: %v", err)
	}
	if len(rec.log) != 1 {
		t.Errorf("the reader sent %d queries for %d issues, want 1", len(rec.log), len(ns))
	}
}

// A page of the reader's list of open issues by label stays under the same
// limit. GitHub works the count out from the page sizes, so the page is
// refused, if at all, whatever issues the repository has open.
func TestReaderLabelPageFitsNodeLimit(t *testing.T) {
	rec := newRecorder(t)
	if _, _, err := github.NewReader(rec, testRepo.repo.Owner, testRepo.repo.Name).Overview(context.Background(), nil); err != nil {
		t.Fatalf("reader: %v", err)
	}
	pages := 0
	for _, q := range rec.log {
		if strings.Contains(q, "issues(states: OPEN") {
			pages++
		}
	}
	if pages < 2 {
		t.Errorf("the reader sent %d pages by label, want at least one per ADP label", pages)
	}
}
