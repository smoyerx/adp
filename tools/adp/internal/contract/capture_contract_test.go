//go:build contract

package contract

import (
	"context"
	"encoding/json"
	"testing"

	"adp/internal/model"
)

// #86's spec §2.10: in a repository with issue templates, including an issue
// form with default labels and a config.yml with blank_issues_enabled:
// false, an issue created with a title and body and no label, in one
// request, has exactly that body and no labels, and its number is returned.
// readSetup has checked the templates are on the default branch (README,
// step 7).
func TestWriterCreatesIssueWithNoLabelDespiteTemplates(t *testing.T) {
	rec := newRecorder(t)
	title, body := scratch.tag+": writer captures an issue", "## Problem\n\nBody line one.\n\n## Outcome\n\nBody line two."
	n, err := newWriter(rec).CreateIssue(context.Background(), model.Repo{}, model.NewIssue{Title: title, Body: body})
	if err != nil {
		t.Fatalf("CreateIssue: %v", err)
	}
	closeLater(t, n)
	if got := mutations(rec); got != 1 {
		t.Errorf("sent %d mutations, want one request", got)
	}

	issue := readIssues(t, rec, n)[n]
	if issue == nil {
		t.Fatalf("the reader doesn't find #%d", n)
	}
	if len(issue.Labels) != 0 {
		t.Errorf("labels %q, want none", issue.Labels)
	}
	if issue.Body != body || issue.State != "OPEN" {
		t.Errorf("body %q, state %s; want %q, OPEN", issue.Body, issue.State, body)
	}
	view := viewJSON(t, n, "number,title,body,labels")
	var got struct {
		Number int
		Title  string
		Body   string
		Labels []json.RawMessage
	}
	for k, v := range map[string]any{"number": &got.Number, "title": &got.Title, "body": &got.Body, "labels": &got.Labels} {
		if err := json.Unmarshal(view[k], v); err != nil {
			t.Fatalf("gh's %s: %v", k, err)
		}
	}
	if got.Number != n || got.Title != title || got.Body != body || len(got.Labels) != 0 {
		t.Errorf("gh shows #%d %q, body %q, %d labels; want #%d %q, body %q, no labels", got.Number, got.Title, got.Body, len(got.Labels), n, title, body)
	}
}
