//go:build contract

package contract

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"adp/internal/github"
	"adp/internal/model"
)

// The writes go through the CLI's own Writer, and are read back through
// the reader and gh, so the mutations and GitHub's behavior are tested
// together (#32's design, GitHub seam).

func newWriter(rec *recorder) *github.Writer {
	return github.NewWriter(rec, scratch.repo.Owner, scratch.repo.Name)
}

func mutations(rec *recorder) int {
	n := 0
	for _, entry := range rec.log {
		if strings.HasPrefix(entry, "query:\nmutation") {
			n++
		}
	}
	return n
}

// closeLater closes issue n as not planned when the test ends.
func closeLater(t *testing.T, n int) {
	t.Cleanup(func() {
		if out, err := ghRun("issue", "close", num(n), "--reason", "not planned"); err != nil {
			t.Logf("couldn't close #%d: %v\n%s", n, err, out)
		}
	})
}

// #32's spec §2.11: creating an issue with a title, body and label in one
// request returns its number, and the issue has exactly that label.
func TestWriterCreatesIssueWithLabelInOneRequest(t *testing.T) {
	rec := newRecorder(t)
	title, body := scratch.tag+": writer creates a quickfix ticket", "Body line one.\n\nBody line two."
	n, err := newWriter(rec).CreateIssue(context.Background(), model.Repo{}, title, body, model.LabelQuickfix)
	if err != nil {
		t.Fatalf("CreateIssue: %v", err)
	}
	closeLater(t, n)
	if got := mutations(rec); got != 1 {
		t.Errorf("sent %d mutations, want one request", got)
	}

	issue := readIssues(t, rec, n)[n]
	if !slices.Equal(issue.Labels, []string{model.LabelQuickfix}) {
		t.Errorf("labels %q, want exactly [%s]", issue.Labels, model.LabelQuickfix)
	}
	if issue.Body != body || issue.State != "OPEN" {
		t.Errorf("body %q, state %s; want %q, OPEN", issue.Body, issue.State, body)
	}
	var got string
	if err := json.Unmarshal(viewJSON(t, n, "title")["title"], &got); err != nil || got != title {
		t.Errorf("title %q (%v), want %q", got, err, title)
	}
}

// #32's spec §2.11, the label half of the second behavior: adding a label
// leaves the issue's other labels.
func TestWriterAddLabelKeepsOthers(t *testing.T) {
	n := newIssue(t, "writer adds a label", "", "--label", model.LabelChange)
	rec := newRecorder(t)
	if err := newWriter(rec).AddLabel(context.Background(), model.Repo{}, n, model.LabelQuickfix); err != nil {
		t.Fatalf("AddLabel: %v", err)
	}
	labels := slices.Clone(readIssues(t, rec, n)[n].Labels)
	slices.Sort(labels)
	if want := []string{model.LabelChange, model.LabelQuickfix}; !slices.Equal(labels, want) {
		t.Errorf("labels %q, want %q", labels, want)
	}
}
