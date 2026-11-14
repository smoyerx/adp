//go:build contract

package contract

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"adp/internal/github"
	"adp/internal/grammar"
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
	n, err := newWriter(rec).CreateIssue(context.Background(), model.Repo{}, model.NewIssue{Title: title, Body: body, Label: model.LabelQuickfix})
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

// #32's spec §2.11, the assign half of the second behavior: assigning adds
// the token's user, the viewer the reader reads, in one mutation.
func TestWriterAssignAddsViewer(t *testing.T) {
	n := newIssue(t, "writer assigns the viewer", "")
	rec := newRecorder(t)
	viewer, err := github.NewReader(rec, scratch.repo.Owner, scratch.repo.Name).Viewer(context.Background())
	if err != nil {
		t.Fatalf("Viewer: %v", err)
	}
	if err := newWriter(rec).Assign(context.Background(), model.Repo{}, n); err != nil {
		t.Fatalf("Assign: %v", err)
	}
	if got := mutations(rec); got != 1 {
		t.Errorf("sent %d mutations, want one", got)
	}
	if got := readIssues(t, rec, n)[n].Assignees; !slices.Equal(got, []string{viewer}) {
		t.Errorf("assignees %q, want [%s]", got, viewer)
	}
}

// #32's spec §2.11: assigning keeps the issue's other assignees.
func TestWriterAssignKeepsOthers(t *testing.T) {
	other := otherAssignee()
	n := newIssue(t, "writer assigns, keeping others", "", "--assignee", other)
	rec := newRecorder(t)
	viewer, err := github.NewReader(rec, scratch.repo.Owner, scratch.repo.Name).Viewer(context.Background())
	if err != nil {
		t.Fatalf("Viewer: %v", err)
	}
	if err := newWriter(rec).Assign(context.Background(), model.Repo{}, n); err != nil {
		t.Fatalf("Assign: %v", err)
	}
	got := slices.Clone(readIssues(t, rec, n)[n].Assignees)
	want := []string{other, viewer}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("assignees %q, want %q", got, want)
	}
}

// #32's spec §2.11: a PR created with a base, head, title and body reports
// that base and a description whose ADP-Ticket: line parses as written. It
// also checks the branch read adp pr makes first: a pushed branch's head on
// GitHub, and none for a branch GitHub doesn't have.
func TestWriterCreatesPR(t *testing.T) {
	ctx := context.Background()
	ticket := newIssue(t, "ticket", "Ticket.")
	branch := newBranch(t, fmt.Sprintf("adp-contract-create-pr-%d", time.Now().UnixNano()), scratch.branch)
	putFile(t, branch, "contract/"+branch+".txt", scratch.tag+"\n")

	rec := newRecorder(t)
	reader := github.NewReader(rec, scratch.repo.Owner, scratch.repo.Name)
	want := strings.TrimSpace(gh(t, "api", "repos/{owner}/{repo}/git/ref/heads/"+branch, "--jq", ".object.sha"))
	if got, err := reader.BranchHead(ctx, branch); err != nil || got != want {
		t.Errorf("BranchHead(%s) = %q, %v; want %q", branch, got, err, want)
	}
	if got, err := reader.BranchHead(ctx, branch+"-never-pushed"); err != nil || got != "" {
		t.Errorf("BranchHead of a missing branch = %q, %v; want none", got, err)
	}

	title := scratch.tag + ": writer opens a PR"
	body := "## Metadata\nADP-Ticket: #" + num(ticket) + "\n\n## Description\n\nOpened by the contract suite.\n"
	before := mutations(rec)
	ref, err := newWriter(rec).CreatePR(ctx, model.Repo{}, model.NewPR{Base: scratch.branch, Head: branch, Title: title, Body: body})
	if err != nil {
		t.Fatalf("CreatePR: %v", err)
	}
	t.Cleanup(func() {
		if out, err := ghRun("pr", "close", num(ref.Number)); err != nil {
			t.Logf("couldn't close PR #%d: %v\n%s", ref.Number, err, out)
		}
	})
	if got := mutations(rec) - before; got != 1 {
		t.Errorf("sent %d mutations, want one", got)
	}
	if !strings.HasSuffix(ref.URL, "/pull/"+num(ref.Number)) {
		t.Errorf("URL %q doesn't end with /pull/%d", ref.URL, ref.Number)
	}

	pr, err := reader.PR(ctx, ref.Number)
	if err != nil {
		t.Fatalf("reading PR #%d back: %v", ref.Number, err)
	}
	if pr.State != "OPEN" || pr.Base != scratch.branch || pr.Title != title || pr.Body != body {
		t.Errorf("PR #%d reads back as %s, base %s, title %q, body %q; want OPEN, %s, %q, %q",
			ref.Number, pr.State, pr.Base, pr.Title, pr.Body, scratch.branch, title, body)
	}
	if line := grammar.ParseTicketLine(pr.Body); !line.Names(ticket) {
		t.Errorf("the description's ADP-Ticket: line reads as %+v, want #%d", line, ticket)
	}
}

// #32's spec §2.11, the third behavior: closing an issue as completed or
// not planned sets that stateReason, in one mutation.
func TestWriterClosesWithReason(t *testing.T) {
	for _, reason := range []model.CloseReason{model.CloseCompleted, model.CloseNotPlanned} {
		t.Run(string(reason), func(t *testing.T) {
			n := newIssue(t, "writer closes as "+string(reason), "")
			rec := newRecorder(t)
			if err := newWriter(rec).Close(context.Background(), model.Repo{}, n, reason); err != nil {
				t.Fatalf("Close: %v", err)
			}
			if got := mutations(rec); got != 1 {
				t.Errorf("sent %d mutations, want one", got)
			}
			issue := readIssues(t, rec, n)[n]
			if issue.State != "CLOSED" || issue.StateReason != string(reason) {
				t.Errorf("state %s, reason %s; want CLOSED, %s", issue.State, issue.StateReason, reason)
			}
		})
	}
}

// #32's spec §2.11, the third behavior: closing with a comment posts the
// comment, after the close, as closeout makes a change ticket's.
func TestWriterCommentsAfterClose(t *testing.T) {
	n := newIssue(t, "writer closes, then comments", "")
	rec := newRecorder(t)
	w := newWriter(rec)
	body := "Closed as *completed* by `adp closeout`.\n\n| Slice | Ticket | Finished |\n|---|---|---|\n| S1: One | #1 | completed |\n"
	if err := w.Close(context.Background(), model.Repo{}, n, model.CloseCompleted); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := w.Comment(context.Background(), model.Repo{}, n, body); err != nil {
		t.Fatalf("Comment: %v", err)
	}
	if got := readIssues(t, rec, n)[n]; got.State != "CLOSED" || got.StateReason != string(model.CloseCompleted) {
		t.Errorf("state %s, reason %s; want CLOSED, COMPLETED", got.State, got.StateReason)
	}
	var comments []struct{ Body string }
	if err := json.Unmarshal(viewJSON(t, n, "comments")["comments"], &comments); err != nil {
		t.Fatalf("comments: %v", err)
	}
	if len(comments) != 1 || comments[0].Body != body {
		t.Errorf("comments %q, want exactly %q", comments, body)
	}
}
