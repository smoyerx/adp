// Package github reads ADP's facts from GitHub's GraphQL API. It sends only
// queries, never a mutation (spec §2.9).
package github

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/cli/go-gh/v2/pkg/api"

	"adp/internal/model"
)

// Client is the part of go-gh's GraphQL client the reader uses.
type Client interface {
	DoWithContext(ctx context.Context, query string, variables map[string]any, response any) error
}

// Reader reads one repository.
type Reader struct {
	client Client
	owner  string
	name   string
}

// NewReader returns a reader for owner/name.
func NewReader(client Client, owner, name string) *Reader {
	return &Reader{client: client, owner: owner, name: name}
}

const pageSize = 100

// IssuesPerQuery is how many issues one query reads by number. GitHub
// refuses a query that could return more than 500,000 nodes, and each
// number, with its own and its parent's sub-issues and their labels, could
// return about 20,400 (design.md, The GitHub reader, Paging). The contract
// suite sends a batch of this size.
const IssuesPerQuery = 20

func (r *Reader) vars() map[string]any {
	return map[string]any{"owner": r.owner, "name": r.name}
}

func (r *Reader) do(ctx context.Context, what, query string, vars map[string]any, resp any) error {
	if err := r.client.DoWithContext(ctx, query, vars, resp); err != nil {
		return fmt.Errorf("reading %s from GitHub: %w", what, err)
	}
	return nil
}

// Repo reads the repository's default branch and its head commit.
func (r *Reader) Repo(ctx context.Context) (name, oid string, err error) {
	const q = `query($owner: String!, $name: String!) {
  repository(owner: $owner, name: $name) { defaultBranchRef { name target { oid } } }
}`
	var resp struct {
		Repository *struct {
			DefaultBranchRef *struct {
				Name   string
				Target struct{ OID string }
			}
		}
	}
	err = r.client.DoWithContext(ctx, q, r.vars(), &resp)
	var gqlErr *api.GraphQLError
	if errors.As(err, &gqlErr) && gqlErr.Match("NOT_FOUND", "repository") {
		return "", "", fmt.Errorf("repository %s/%s not found, or not visible to this login", r.owner, r.name)
	}
	if err != nil {
		return "", "", fmt.Errorf("reading repository %s/%s from GitHub: %w", r.owner, r.name, err)
	}
	if resp.Repository == nil {
		return "", "", fmt.Errorf("repository %s/%s not found, or not visible to this login", r.owner, r.name)
	}
	ref := resp.Repository.DefaultBranchRef
	if ref == nil || ref.Target.OID == "" {
		return "", "", fmt.Errorf("repository %s/%s has no default branch", r.owner, r.name)
	}
	return ref.Name, ref.Target.OID, nil
}

const issueFields = `fragment issueFields on Issue {
  id number state stateReason body
  labels(first: 100) { pageInfo { hasNextPage endCursor } nodes { name } }
}`

const subIssuesConn = `subIssues(first: 100) { pageInfo { hasNextPage endCursor } nodes { ...issueFields } }`

type pageInfo struct {
	HasNextPage bool
	EndCursor   string
}

type labelConn struct {
	PageInfo pageInfo
	Nodes    []struct{ Name string }
}

type issueNode struct {
	ID          string
	Number      int
	State       string
	StateReason *string
	Body        string
	Labels      labelConn
}

type subIssueConn struct {
	PageInfo pageInfo
	Nodes    []*issueNode
}

type parentNode struct {
	issueNode
	SubIssues subIssueConn
}

type numberedNode struct {
	TypeName string `json:"__typename"`
	issueNode
	Parent    *parentNode
	SubIssues subIssueConn
}

// Issues reads issues by number, each with its parent, its parent's
// sub-issues and its own sub-issues. A number that isn't an issue is a
// *model.NotIssueError.
func (r *Reader) Issues(ctx context.Context, numbers []int) (map[int]*model.Issue, error) {
	b := newBuilder()
	for start := 0; start < len(numbers); start += IssuesPerQuery {
		end := min(start+IssuesPerQuery, len(numbers))
		if err := r.issueBatch(ctx, numbers[start:end], b); err != nil {
			return nil, err
		}
	}
	if err := r.followPages(ctx, b); err != nil {
		return nil, err
	}
	return b.issues, nil
}

func alias(n int) string { return fmt.Sprintf("i%d", n) }

func (r *Reader) issueBatch(ctx context.Context, numbers []int, b *builder) error {
	var q strings.Builder
	q.WriteString("query($owner: String!, $name: String!) {\n  repository(owner: $owner, name: $name) {\n")
	for _, n := range numbers {
		fmt.Fprintf(&q, "    %s: issueOrPullRequest(number: %d) { __typename ... on Issue { ...issueFields parent { ...issueFields %s } %s } }\n",
			alias(n), n, subIssuesConn, subIssuesConn)
	}
	q.WriteString("  }\n}\n" + issueFields)

	var resp struct{ Repository map[string]*numberedNode }
	err := r.client.DoWithContext(ctx, q.String(), r.vars(), &resp)
	notFound := map[string]bool{}
	var gqlErr *api.GraphQLError
	if errors.As(err, &gqlErr) {
		for _, e := range gqlErr.Errors {
			if e.Type == "NOT_FOUND" && len(e.Path) == 2 && e.Path[0] == "repository" {
				if a, ok := e.Path[1].(string); ok {
					notFound[a] = true
					continue
				}
			}
			return fmt.Errorf("reading issues from GitHub: %w", err)
		}
	} else if err != nil {
		return fmt.Errorf("reading issues from GitHub: %w", err)
	}

	for _, n := range numbers {
		node := resp.Repository[alias(n)]
		switch {
		case node == nil || notFound[alias(n)]:
			return &model.NotIssueError{Number: n}
		case node.TypeName != "Issue":
			return &model.NotIssueError{Number: n, IsPR: node.TypeName == "PullRequest"}
		}
		if p := node.Parent; p != nil {
			b.add(&p.issueNode, 0)
			b.addSubIssues(p.Number, p.ID, p.SubIssues)
		}
		parent := 0
		if node.Parent != nil {
			parent = node.Parent.Number
		}
		b.add(&node.issueNode, parent)
		b.addSubIssues(n, node.ID, node.SubIssues)
	}
	return nil
}

// followPages reads the rest of every connection that has more pages.
func (r *Reader) followPages(ctx context.Context, b *builder) error {
	for len(b.pendingSubs) > 0 {
		p := b.pendingSubs[0]
		b.pendingSubs = b.pendingSubs[1:]
		const q = `query($id: ID!, $after: String!) {
  node(id: $id) { ... on Issue { subIssues(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { ...issueFields } } } }
}
` + issueFields
		var resp struct {
			Node struct{ SubIssues subIssueConn }
		}
		if err := r.do(ctx, fmt.Sprintf("sub-issues of #%d", p.number), q, map[string]any{"id": p.id, "after": p.after}, &resp); err != nil {
			return err
		}
		b.addSubIssues(p.number, p.id, resp.Node.SubIssues)
	}
	for len(b.pendingLabels) > 0 {
		p := b.pendingLabels[0]
		b.pendingLabels = b.pendingLabels[1:]
		const q = `query($id: ID!, $after: String!) {
  node(id: $id) { ... on Issue { labels(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { name } } } }
}`
		var resp struct {
			Node struct{ Labels labelConn }
		}
		if err := r.do(ctx, fmt.Sprintf("labels of #%d", p.number), q, map[string]any{"id": p.id, "after": p.after}, &resp); err != nil {
			return err
		}
		b.addLabels(p.number, p.id, resp.Node.Labels)
	}
	return nil
}

type pending struct {
	number int
	id     string
	after  string
}

// builder turns nodes into model issues, merging repeats and noting
// connections with more pages.
type builder struct {
	issues        map[int]*model.Issue
	labelsRead    map[int]bool
	pendingSubs   []pending
	pendingLabels []pending
}

func newBuilder() *builder {
	return &builder{issues: map[int]*model.Issue{}, labelsRead: map[int]bool{}}
}

func (b *builder) add(n *issueNode, parent int) {
	i := b.issues[n.Number]
	if i == nil {
		i = &model.Issue{Number: n.Number}
		b.issues[n.Number] = i
	}
	i.State, i.Body = n.State, n.Body
	i.StateReason = ""
	if n.StateReason != nil && n.State == "CLOSED" {
		i.StateReason = *n.StateReason
	}
	if parent != 0 {
		i.Parent = parent
	}
	if !b.labelsRead[n.Number] {
		b.labelsRead[n.Number] = true
		b.addLabels(n.Number, n.ID, n.Labels)
	}
}

func (b *builder) addLabels(number int, id string, c labelConn) {
	i := b.issues[number]
	for _, l := range c.Nodes {
		i.Labels = append(i.Labels, l.Name)
	}
	if c.PageInfo.HasNextPage {
		b.pendingLabels = append(b.pendingLabels, pending{number, id, c.PageInfo.EndCursor})
	}
}

func (b *builder) addSubIssues(parent int, id string, c subIssueConn) {
	p := b.issues[parent]
	for _, s := range c.Nodes {
		b.add(s, parent)
		if !containsInt(p.SubIssues, s.Number) {
			p.SubIssues = append(p.SubIssues, s.Number)
		}
	}
	sort.Ints(p.SubIssues)
	if c.PageInfo.HasNextPage {
		b.pendingSubs = append(b.pendingSubs, pending{parent, id, c.PageInfo.EndCursor})
	}
}

func containsInt(s []int, v int) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}
