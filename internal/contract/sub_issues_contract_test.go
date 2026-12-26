//go:build contract

package contract

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/smoyerx/adp/internal/github"
)

// Spec §2.11: `gh issue create --parent` and `--blocked-by`, and `gh issue
// edit`'s sub-issue and blocked-by options, work, and their JSON fields
// subIssues, parent and blockedBy come back as {nodes, totalCount}.
func TestGhSubIssueAndBlockedByOptions(t *testing.T) {
	rec := newRecorder(t)
	p := newIssue(t, "change", "Change ticket.")
	a := newIssue(t, "S1", "ADP-Slice: S1", "--parent", num(p))
	b := newIssue(t, "S2", "ADP-Slice: S2", "--parent", num(p), "--blocked-by", num(a))
	c := newIssue(t, "S3", "ADP-Slice: S3")
	gh(t, "issue", "edit", num(p), "--add-sub-issue", num(c))
	gh(t, "issue", "edit", num(c), "--add-blocked-by", num(a))

	if got, want := numbers(conn(t, viewJSON(t, p, "subIssues"), "subIssues")), sorted(a, b, c); !slices.Equal(got, want) {
		t.Errorf("gh: #%d's subIssues are %v, want %v", p, got, want)
	}
	for _, n := range []int{b, c} {
		m := viewJSON(t, n, "parent,blockedBy")
		var parent struct{ Number int }
		if err := json.Unmarshal(m["parent"], &parent); err != nil || parent.Number != p {
			t.Errorf("gh: #%d's parent is %s, want #%d", n, m["parent"], p)
		}
		if got := numbers(conn(t, m, "blockedBy")); !slices.Equal(got, []int{a}) {
			t.Errorf("gh: #%d's blockedBy is %v, want [%d]", n, got, a)
		}
	}
	issues := readIssues(t, rec, p)
	if got, want := issues[p].SubIssues, sorted(a, b, c); !slices.Equal(got, want) {
		t.Errorf("reader: #%d's sub-issues are %v, want %v", p, got, want)
	}
	for _, n := range []int{a, b, c} {
		if issues[n] == nil || issues[n].Parent != p {
			t.Errorf("reader: #%d's parent isn't #%d: %+v", n, p, issues[n])
		}
	}

	gh(t, "issue", "edit", num(p), "--remove-sub-issue", num(c))
	gh(t, "issue", "edit", num(c), "--remove-blocked-by", num(a))
	m := viewJSON(t, c, "parent,blockedBy")
	if string(m["parent"]) != "null" {
		t.Errorf("gh: #%d's parent after --remove-sub-issue is %s, want null", c, m["parent"])
	}
	if got := conn(t, m, "blockedBy"); len(got) != 0 {
		t.Errorf("gh: #%d's blockedBy after --remove-blocked-by is %v, want none", c, got)
	}
	if got := readIssues(t, rec, c)[c].Parent; got != 0 {
		t.Errorf("reader: #%d's parent after removal is #%d, want none", c, got)
	}
	if got, want := readIssues(t, rec, p)[p].SubIssues, sorted(a, b); !slices.Equal(got, want) {
		t.Errorf("reader: #%d's sub-issues after removal are %v, want %v", p, got, want)
	}
}

// Spec §2.11: one GraphQL query returns the open adp:change issues with each
// sub-issue's state, stateReason, body, labels, parent and blockedBy.
//
// The reader never reads blockedBy, so the query here is the suite's own;
// the reader's own list of open issues by label is checked too.
func TestOneQueryReturnsChangeTicketsWithSubIssues(t *testing.T) {
	rec := newRecorder(t)
	p := newIssue(t, "change", "Change ticket.", "--label", "adp:change")
	a := newIssue(t, "S1", "ADP-Slice: S1", "--parent", num(p))
	b := newIssue(t, "S2", "ADP-Slice: S2", "--parent", num(p), "--blocked-by", num(a), "--label", "adp:quickfix")
	c := newIssue(t, "S3", "ADP-Slice: S3", "--parent", num(p))
	gh(t, "issue", "close", num(c), "--reason", "not planned")

	type sub struct {
		Number      int
		State       string
		StateReason *string
		Body        string
		Labels      struct{ Nodes []struct{ Name string } }
		Parent      *struct{ Number int }
		BlockedBy   struct{ Nodes []connNode }
	}
	// GitHub refuses a query that could return more than 500,000 nodes, so
	// 20 issues a page: 20 × 100 sub-issues × (100 labels + 100 blockers).
	const q = `query($owner: String!, $name: String!, $after: String) {
  repository(owner: $owner, name: $name) {
    issues(first: 20, after: $after, labels: ["adp:change"], states: OPEN) {
      pageInfo { hasNextPage endCursor }
      nodes { number subIssues(first: 100) { nodes {
        number state stateReason body
        labels(first: 100) { nodes { name } }
        parent { number }
        blockedBy(first: 100) { nodes { number state } }
      } } }
    }
  }
}`
	var subs []sub
	found := false
	var after any
	for !found {
		var resp struct {
			Repository struct {
				Issues struct {
					PageInfo struct {
						HasNextPage bool
						EndCursor   string
					}
					Nodes []struct {
						Number    int
						SubIssues struct{ Nodes []sub }
					}
				}
			}
		}
		query(t, rec, q, map[string]any{"after": after}, &resp)
		for _, n := range resp.Repository.Issues.Nodes {
			if n.Number == p {
				found, subs = true, n.SubIssues.Nodes
			}
		}
		pi := resp.Repository.Issues.PageInfo
		if !pi.HasNextPage {
			break
		}
		after = pi.EndCursor
	}
	if !found {
		t.Fatalf("the open adp:change issues don't include #%d", p)
	}

	want := map[int]struct {
		state, reason, body string
		labels              []string
		blockedBy           []connNode
	}{
		a: {"OPEN", "", "ADP-Slice: S1", nil, nil},
		b: {"OPEN", "", "ADP-Slice: S2", []string{"adp:quickfix"}, []connNode{{a, "OPEN"}}},
		c: {"CLOSED", "NOT_PLANNED", "ADP-Slice: S3", nil, nil},
	}
	if len(subs) != len(want) {
		t.Fatalf("#%d has %d sub-issues in the query, want %d", p, len(subs), len(want))
	}
	for _, s := range subs {
		w, ok := want[s.Number]
		if !ok {
			t.Errorf("unexpected sub-issue #%d", s.Number)
			continue
		}
		reason := ""
		if s.StateReason != nil && s.State == "CLOSED" {
			reason = *s.StateReason
		}
		var labels []string
		for _, l := range s.Labels.Nodes {
			labels = append(labels, l.Name)
		}
		if s.State != w.state || reason != w.reason || s.Body != w.body || !slices.Equal(labels, w.labels) ||
			s.Parent == nil || s.Parent.Number != p || !slices.Equal(s.BlockedBy.Nodes, w.blockedBy) {
			t.Errorf("query: sub-issue #%d is %+v, want %+v with parent #%d", s.Number, s, w, p)
		}
	}

	issues, _, err := github.NewReader(rec, testRepo.repo.Owner, testRepo.repo.Name).Overview(context.Background(), nil)
	if err != nil {
		t.Fatalf("reader: %v", err)
	}
	if issues[p] == nil {
		t.Fatalf("reader: the open adp:change issues don't include #%d", p)
	}
	if !issues[p].HasLabel("adp:change") {
		t.Errorf("reader: #%d's labels are %v, want adp:change", p, issues[p].Labels)
	}
	for n, w := range want {
		i := issues[n]
		if i == nil || i.State != w.state || i.StateReason != w.reason || i.Body != w.body ||
			!slices.Equal(i.Labels, w.labels) || i.Parent != p {
			t.Errorf("reader: #%d is %+v, want %+v with parent #%d", n, i, w, p)
		}
	}
}

// Spec §2.11: closed sub-issues stay listed under their parent, and
// blockedBy keeps a closed blocker with state CLOSED.
func TestClosedSubIssuesStayListed(t *testing.T) {
	rec := newRecorder(t)
	p := newIssue(t, "change", "Change ticket.")
	a := newIssue(t, "S1", "ADP-Slice: S1", "--parent", num(p))
	b := newIssue(t, "S2", "ADP-Slice: S2", "--parent", num(p), "--blocked-by", num(a))
	gh(t, "issue", "close", num(a), "--reason", "completed")

	issues := readIssues(t, rec, p)
	if got, want := issues[p].SubIssues, sorted(a, b); !slices.Equal(got, want) {
		t.Errorf("reader: #%d's sub-issues are %v, want %v, closed #%d included", p, got, want, a)
	}
	if i := issues[a]; i == nil || i.State != "CLOSED" || i.StateReason != "COMPLETED" || i.Parent != p {
		t.Errorf("reader: #%d is %+v, want CLOSED, COMPLETED, parent #%d", a, i, p)
	}
	if got := readIssues(t, rec, a)[a].Parent; got != p {
		t.Errorf("reader: closed #%d's parent is #%d, want #%d", a, got, p)
	}
	if got := conn(t, viewJSON(t, b, "blockedBy"), "blockedBy"); !slices.Equal(got, []connNode{{a, "CLOSED"}}) {
		t.Errorf("gh: #%d's blockedBy is %v, want [{%d CLOSED}]", b, got, a)
	}
}

// Spec §2.11: a sub-issue has at most one parent: addSubIssue fails without
// replaceParent, and `gh issue edit --add-sub-issue` silently moves an issue
// that already has a parent. The CLI doesn't rely on the second; the later
// write-side change does.
func TestOneParentPerSubIssue(t *testing.T) {
	rec := newRecorder(t)
	p := newIssue(t, "change", "Change ticket.")
	q := newIssue(t, "other change", "Another change ticket.")
	s := newIssue(t, "S1", "ADP-Slice: S1", "--parent", num(p))
	id := func(n int) string {
		return strings.TrimSpace(gh(t, "issue", "view", num(n), "--json", "id", "-q", ".id"))
	}

	const m = `mutation($p: ID!, $s: ID!) { addSubIssue(input: {issueId: $p, subIssueId: $s, replaceParent: false}) { subIssue { number } } }`
	out, err := ghRun("api", "graphql", "-F", "p="+id(q), "-F", "s="+id(s), "-f", "query="+m)
	if err == nil || !strings.Contains(strings.ToLower(out), "only have one parent") {
		t.Errorf("addSubIssue without replaceParent: err %v, output %q; want a failure saying a sub-issue may only have one parent", err, out)
	}
	issues := readIssues(t, rec, s)
	if issues[s].Parent != p || !slices.Contains(issues[p].SubIssues, s) {
		t.Errorf("reader: after the failed addSubIssue, #%d's parent is #%d, want #%d", s, issues[s].Parent, p)
	}

	out = gh(t, "issue", "edit", num(q), "--add-sub-issue", num(s))
	if strings.Contains(strings.ToLower(out), "parent") {
		t.Logf("gh now mentions the parent when moving a sub-issue: %q", out)
	}
	issues = readIssues(t, rec, s)
	if issues[s].Parent != q || !slices.Equal(issues[q].SubIssues, []int{s}) {
		t.Errorf("reader: after gh issue edit --add-sub-issue, #%d's parent is #%d and #%d's sub-issues are %v; want #%d moved to #%d",
			s, issues[s].Parent, q, issues[q].SubIssues, s, q)
	}
	if got := readIssues(t, rec, p)[p].SubIssues; len(got) != 0 {
		t.Errorf("reader: #%d still lists sub-issues %v after #%d moved", p, got, s)
	}
}
