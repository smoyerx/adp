//go:build contract

package contract

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cli/go-gh/v2/pkg/api"

	"github.com/smoyerx/adp/internal/github"
	"github.com/smoyerx/adp/internal/grammar"
	"github.com/smoyerx/adp/internal/model"
)

// #54's spec §2.11: creating an issue with a parent in one request makes it
// a sub-issue of that parent, with the title and body as written.
func TestWriterCreatesSubIssueInOneRequest(t *testing.T) {
	p := newIssue(t, "change for a sub-issue", "Change ticket.")
	rec := newRecorder(t)
	title, body := "writer creates a slice ticket `S1` --x", "ADP-Slice: S1\n\n[Spec](https://example.com/spec.md) · [Design, S1](https://example.com/design.md#s1-x)"
	n, err := newWriter(rec).CreateIssue(context.Background(), model.Repo{}, model.NewIssue{Title: title, Body: body, Parent: p})
	if err != nil {
		t.Fatalf("CreateIssue: %v", err)
	}
	if got := mutations(rec); got != 1 {
		t.Errorf("sent %d mutations, want one request", got)
	}

	issues := readIssues(t, rec, n)
	if issues[n].Parent != p {
		t.Errorf("reader: #%d's parent is #%d, want #%d", n, issues[n].Parent, p)
	}
	if issues[p] == nil || !slices.Contains(issues[p].SubIssues, n) {
		t.Errorf("reader: #%d's sub-issues lack #%d: %+v", p, n, issues[p])
	}
	if issues[n].Body != body || issues[n].Title != title || len(issues[n].Labels) != 0 {
		t.Errorf("title %q, body %q, labels %q; want %q, %q, none", issues[n].Title, issues[n].Body, issues[n].Labels, title, body)
	}
}

// #54's spec §2.11: a native blocked-by dependency written between two
// issues shows on both, as blocked by and blocking. ADP never reads native
// dependencies, so the suite reads them with its own query.
func TestWriterBlockedByShowsOnBoth(t *testing.T) {
	a := newIssue(t, "blocker", "ADP-Slice: S1")
	b := newIssue(t, "blocked", "ADP-Slice: S2")
	rec := newRecorder(t)
	if err := newWriter(rec).AddBlockedBy(context.Background(), model.Repo{}, b, a); err != nil {
		t.Fatalf("AddBlockedBy: %v", err)
	}
	if got := mutations(rec); got != 1 {
		t.Errorf("sent %d mutations, want one", got)
	}
	const q = `query($owner: String!, $name: String!, $a: Int!, $b: Int!) {
  repository(owner: $owner, name: $name) {
    a: issue(number: $a) { blocking(first: 10) { nodes { number } } blockedBy(first: 10) { nodes { number } } }
    b: issue(number: $b) { blocking(first: 10) { nodes { number } } blockedBy(first: 10) { nodes { number } } }
  }
}`
	type deps struct {
		Blocking, BlockedBy struct{ Nodes []struct{ Number int } }
	}
	var resp struct{ Repository struct{ A, B deps } }
	query(t, rec, q, map[string]any{"a": a, "b": b}, &resp)
	nums := func(c struct{ Nodes []struct{ Number int } }) []int {
		out := []int{}
		for _, n := range c.Nodes {
			out = append(out, n.Number)
		}
		return out
	}
	r := resp.Repository
	if got := nums(r.B.BlockedBy); !slices.Equal(got, []int{a}) {
		t.Errorf("#%d is blocked by %v, want [%d]", b, got, a)
	}
	if got := nums(r.A.Blocking); !slices.Equal(got, []int{b}) {
		t.Errorf("#%d is blocking %v, want [%d]", a, got, b)
	}
	if len(r.A.BlockedBy.Nodes) != 0 || len(r.B.Blocking.Nodes) != 0 {
		t.Errorf("unexpected edges: %+v", r)
	}
}

// #54's spec §2.11: GitHub's render of a Markdown file gives each heading
// an id, and the id it gives a slice heading with backticks, <N> or -- in
// its title is the anchor a link to that heading needs. The design is
// internal/github/testdata/tricky-design.md, whose recorded render the
// unit tests use; the render here is read through the CLI's own request,
// at the commit, on a branch of its own.
func TestRenderGivesHeadingAnchors(t *testing.T) {
	src, err := os.ReadFile("../github/testdata/tricky-design.md")
	if err != nil {
		t.Fatal(err)
	}
	recorded, err := os.ReadFile("../github/testdata/tricky-design.html")
	if err != nil {
		t.Fatal(err)
	}
	branch := newBranch(t, fmt.Sprintf("render-%d", time.Now().UnixNano()), testRepo.branch)
	path := "contract/render/design.md"
	putFile(t, branch, path, string(src))
	commit := strings.TrimSpace(gh(t, "api", "repos/{owner}/{repo}/git/ref/heads/"+branch, "--jq", ".object.sha"))

	client, err := api.NewRESTClient(api.ClientOptions{Host: testRepo.repo.Host, AuthToken: testRepo.token,
		Headers: map[string]string{"Accept": github.RenderAccept}, Transport: retry.Transport(http.DefaultTransport)})
	if err != nil {
		t.Fatal(err)
	}
	anchors, err := github.RenderAnchors(context.Background(), client, testRepo.repo.Owner, testRepo.repo.Name, path, commit)
	if err != nil {
		t.Fatalf("RenderAnchors: %v", err)
	}
	resp, err := client.RequestWithContext(context.Background(), "GET",
		"repos/"+testRepo.repo.Owner+"/"+testRepo.repo.Name+"/contents/"+path+"?ref="+commit, nil)
	if err != nil {
		t.Fatal(err)
	}
	html, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatal(err)
	}

	design, probs := grammar.ParseDesign(src)
	if len(probs) > 0 {
		t.Fatalf("the test design doesn't parse: %v", probs)
	}
	if len(anchors) != design.Headings {
		t.Fatalf("the render has %d heading anchors, the design %d headings: %q", len(anchors), design.Headings, anchors)
	}
	for _, s := range design.Slices {
		if !strings.HasPrefix(anchors[s.Heading], strings.ToLower(s.ID)+"-") {
			t.Errorf("%s (%q) matches anchor %q by position", s.ID, s.Title, anchors[s.Heading])
		}
	}
	for _, p := range github.HeadingPermalinks(html) {
		if p.ID != "user-content-"+p.Anchor {
			t.Errorf("permalink id %q isn't its anchor %q with user-content-", p.ID, p.Anchor)
		}
	}
	if want := github.HeadingAnchors(recorded); !slices.Equal(anchors, want) {
		got, _ := json.Marshal(anchors)
		t.Errorf("the render's anchors differ from the recorded render's; re-record testdata/tricky-design.html:\n got %s\nwant %q", got, want)
	}
}
