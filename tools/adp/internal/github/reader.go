// Package github reads ADP's facts from GitHub's GraphQL API, and makes
// ADP's writes. The Reader sends only queries, never a mutation (#1's spec
// §2.9); only the Writer (writer.go) sends mutations, and only in an apply
// run (#32's spec §2.8). The REST requests, GitHub's render of a file
// (render.go, #54's design) and the trees API (tree.go), only read.
package github

import (
	"context"
	"errors"
	"fmt"
	"regexp"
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
// number, with its own and its parent's sub-issues and their labels and
// assignees, could return 2 × (1+100+10+20×111) = 4,662, so a batch could
// return 93,240 (#1's design, The GitHub reader, Paging, with #204's pages
// of SubIssuesPerPage). The contract suite sends a batch of this size.
const IssuesPerQuery = 20

func (r *Reader) vars() map[string]any {
	return map[string]any{"owner": r.owner, "name": r.name}
}

func (r *Reader) do(ctx context.Context, what, query string, vars map[string]any, resp any) error {
	if err := r.client.DoWithContext(ctx, query, vars, resp); err != nil {
		return readError(what, err)
	}
	return nil
}

// FeatureError says the GitHub host lacks a feature ADP requires (spec
// §2.10, A missing feature is an unmet requirement).
type FeatureError struct {
	Feature string
}

func (e *FeatureError) Error() string {
	return fmt.Sprintf("this GitHub host doesn't support %s, which ADP requires", e.Feature)
}

// features maps the fields the reader queries that not every GitHub host
// has to the feature each belongs to.
var features = map[string]string{"subIssues": "sub-issues", "parent": "sub-issues"}

var undefinedFieldRe = regexp.MustCompile(`^Field '(\w+)' doesn't exist on type`)

// readError is a failed read of what. A GraphQL error saying a field
// doesn't exist is reported as the feature the host lacks; the reader never
// probes the host.
func readError(what string, err error) error {
	var gqlErr *api.GraphQLError
	if errors.As(err, &gqlErr) {
		for _, e := range gqlErr.Errors {
			field, _ := e.Extensions["fieldName"].(string)
			if code, _ := e.Extensions["code"].(string); code != "undefinedField" {
				field = ""
			}
			if m := undefinedFieldRe.FindStringSubmatch(e.Message); m != nil {
				field = m[1]
			}
			if feature, ok := features[field]; ok {
				return &FeatureError{Feature: feature}
			}
		}
	}
	return fmt.Errorf("reading %s from GitHub: %w", what, err)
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
  id number title state stateReason body
  labels(first: 100) { pageInfo { hasNextPage endCursor } nodes { name } }
  assignees(first: 10) { nodes { login } }
}`

// SubIssuesPerPage is how many sub-issues one page reads. GitHub charges a
// query by the most nodes its pages could return, so a page of 20, not
// 100, cuts what reading a change costs, and a change with more slices
// costs one more query per 20 (#204's design, A PR's live run within its
// budget).
const SubIssuesPerPage = 20

var subIssuesConn = fmt.Sprintf(`subIssues(first: %d) { pageInfo { hasNextPage endCursor } nodes { ...issueFields } }`, SubIssuesPerPage)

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
	Title       string
	State       string
	StateReason *string
	Body        string
	Labels      labelConn
	Assignees   struct{ Nodes []struct{ Login string } }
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
	notIssues, err := r.byNumber(ctx, numbers, b)
	if err != nil {
		return nil, err
	}
	if len(notIssues) > 0 {
		return nil, &notIssues[0]
	}
	if err := r.followPages(ctx, b); err != nil {
		return nil, err
	}
	return b.issues, nil
}

// Overview reads every open issue with an ADP label, each with its
// sub-issues, and each of numbers as Issues does. It returns the numbers
// that aren't issues, PRs' included, rather than an error.
func (r *Reader) Overview(ctx context.Context, numbers []int) (map[int]*model.Issue, []int, error) {
	b := newBuilder()
	for _, label := range []string{model.LabelChange, model.LabelQuickfix} {
		if err := r.labeled(ctx, label, b); err != nil {
			return nil, nil, err
		}
	}
	notIssues, err := r.byNumber(ctx, numbers, b)
	if err != nil {
		return nil, nil, err
	}
	if err := r.followPages(ctx, b); err != nil {
		return nil, nil, err
	}
	var out []int
	for _, e := range notIssues {
		out = append(out, e.Number)
	}
	return b.issues, out, nil
}

func (r *Reader) byNumber(ctx context.Context, numbers []int, b *builder) ([]model.NotIssueError, error) {
	var notIssues []model.NotIssueError
	for start := 0; start < len(numbers); start += IssuesPerQuery {
		end := min(start+IssuesPerQuery, len(numbers))
		ni, err := r.issueBatch(ctx, numbers[start:end], b)
		if err != nil {
			return nil, err
		}
		notIssues = append(notIssues, ni...)
	}
	return notIssues, nil
}

// LabeledPerPage is how many open issues one page of the list by label
// reads. Each, with its labels and assignees and its sub-issues', could
// return 1+100+10+20×111 = 2,331 nodes, so a page of 93,240 stays under
// GitHub's limit of 500,000 (#1's design, The GitHub reader, Paging, with
// #204's pages of SubIssuesPerPage). GitHub
// caps an issue at 10 assignees, so they need no paging. The contract suite sends a page
// of this size.
const LabeledPerPage = 40

// labeled reads every open issue with label, each with its sub-issues.
func (r *Reader) labeled(ctx context.Context, label string, b *builder) error {
	q := fmt.Sprintf(`query($owner: String!, $name: String!, $label: String!, $after: String) {
  repository(owner: $owner, name: $name) {
    issues(states: OPEN, labels: [$label], first: %d, after: $after) {
      pageInfo { hasNextPage endCursor }
      nodes { ...issueFields %s }
    }
  }
}
`, LabeledPerPage, subIssuesConn) + issueFields
	var after any // null for the first page
	for {
		var resp struct {
			Repository struct {
				Issues struct {
					PageInfo pageInfo
					Nodes    []*struct {
						issueNode
						SubIssues subIssueConn
					}
				}
			}
		}
		vars := r.vars()
		vars["label"], vars["after"] = label, after
		if err := r.do(ctx, "open issues labeled "+label, q, vars, &resp); err != nil {
			return err
		}
		for _, n := range resp.Repository.Issues.Nodes {
			b.add(&n.issueNode, 0)
			b.addSubIssues(n.Number, n.ID, n.SubIssues)
		}
		pi := resp.Repository.Issues.PageInfo
		if !pi.HasNextPage {
			return nil
		}
		after = pi.EndCursor
	}
}

func alias(n int) string { return fmt.Sprintf("i%d", n) }

// issueBatch reads numbers into b, and returns those that aren't issues.
func (r *Reader) issueBatch(ctx context.Context, numbers []int, b *builder) ([]model.NotIssueError, error) {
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
			return nil, readError("issues", err)
		}
	} else if err != nil {
		return nil, readError("issues", err)
	}

	var notIssues []model.NotIssueError
	for _, n := range numbers {
		node := resp.Repository[alias(n)]
		switch {
		case node == nil || notFound[alias(n)]:
			notIssues = append(notIssues, model.NotIssueError{Number: n})
			continue
		case node.TypeName != "Issue":
			notIssues = append(notIssues, model.NotIssueError{Number: n, IsPR: node.TypeName == "PullRequest"})
			continue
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
	return notIssues, nil
}

// followPages reads the rest of every connection that has more pages.
func (r *Reader) followPages(ctx context.Context, b *builder) error {
	for len(b.pendingSubs) > 0 {
		p := b.pendingSubs[0]
		b.pendingSubs = b.pendingSubs[1:]
		q := fmt.Sprintf(`query($id: ID!, $after: String!) {
  node(id: $id) { ... on Issue { subIssues(first: %d, after: $after) { pageInfo { hasNextPage endCursor } nodes { ...issueFields } } } }
}
`, SubIssuesPerPage) + issueFields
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
	i.Title, i.State, i.Body = n.Title, n.State, n.Body
	i.StateReason = ""
	if n.StateReason != nil && n.State == "CLOSED" {
		i.StateReason = *n.StateReason
	}
	if parent != 0 {
		i.Parent = parent
	}
	i.Assignees = nil
	for _, a := range n.Assignees.Nodes {
		i.Assignees = append(i.Assignees, a.Login)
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

type prNode struct {
	Number      int
	State       string
	BaseRefName string
	Body        string
}

func (p *prNode) pr() model.PR {
	return model.PR{Number: p.Number, State: p.State, Base: p.BaseRefName, Body: p.Body}
}

// OpenPRs reads every open PR in the repository, whatever its base.
func (r *Reader) OpenPRs(ctx context.Context) ([]model.PR, error) {
	const q = `query($owner: String!, $name: String!, $after: String) {
  repository(owner: $owner, name: $name) {
    pullRequests(states: OPEN, first: 100, after: $after) {
      pageInfo { hasNextPage endCursor }
      nodes { number state baseRefName body }
    }
  }
}`
	out := []model.PR{}
	var after any // null for the first page
	for {
		var resp struct {
			Repository struct {
				PullRequests struct {
					PageInfo pageInfo
					Nodes    []prNode
				}
			}
		}
		vars := r.vars()
		vars["after"] = after
		if err := r.do(ctx, "open pull requests", q, vars, &resp); err != nil {
			return nil, err
		}
		for _, n := range resp.Repository.PullRequests.Nodes {
			out = append(out, n.pr())
		}
		pi := resp.Repository.PullRequests.PageInfo
		if !pi.HasNextPage {
			return out, nil
		}
		after = pi.EndCursor
	}
}

// TimelinesPerQuery is how many tickets' timelines one query reads. Each
// could return 100 events, far under GitHub's node limit (design.md, The
// GitHub reader).
const TimelinesPerQuery = 50

const timelineConn = `timelineItems(first: 100, after: $after, itemTypes: [CROSS_REFERENCED_EVENT]) {
      pageInfo { hasNextPage endCursor }
      nodes { ... on CrossReferencedEvent { isCrossRepository source { __typename ... on PullRequest { number state baseRefName body } } } }
    }`

type timelineConnNode struct {
	PageInfo pageInfo
	Nodes    []struct {
		IsCrossRepository bool
		Source            struct {
			TypeName string `json:"__typename"`
			prNode
		}
	}
}

// Timeline reads, for each ticket, the PRs in this repository that
// cross-reference it on its timeline, each PR once, in any state. Whether
// a PR names the ticket is for its current ADP-Ticket: field to say.
func (r *Reader) Timeline(ctx context.Context, tickets []int) (map[int][]model.PR, error) {
	out := map[int][]model.PR{}
	type more struct {
		number int
		id     string
		after  string
	}
	var pendingPages []more
	add := func(n int, c timelineConnNode) {
		for _, e := range c.Nodes {
			if e.IsCrossRepository || e.Source.TypeName != "PullRequest" {
				continue
			}
			dup := false
			for _, p := range out[n] {
				dup = dup || p.Number == e.Source.Number
			}
			if !dup {
				out[n] = append(out[n], e.Source.pr())
			}
		}
	}
	for start := 0; start < len(tickets); start += TimelinesPerQuery {
		batch := tickets[start:min(start+TimelinesPerQuery, len(tickets))]
		var q strings.Builder
		q.WriteString("query($owner: String!, $name: String!, $after: String) {\n  repository(owner: $owner, name: $name) {\n")
		for _, n := range batch {
			fmt.Fprintf(&q, "    %s: issue(number: %d) { id %s }\n", alias(n), n, timelineConn)
		}
		q.WriteString("  }\n}")
		var resp struct {
			Repository map[string]*struct {
				ID            string
				TimelineItems timelineConnNode
			}
		}
		vars := r.vars()
		vars["after"] = nil
		if err := r.do(ctx, "pull requests that reference tickets", q.String(), vars, &resp); err != nil {
			return nil, err
		}
		for _, n := range batch {
			node := resp.Repository[alias(n)]
			if node == nil {
				return nil, &model.NotIssueError{Number: n}
			}
			add(n, node.TimelineItems)
			if pi := node.TimelineItems.PageInfo; pi.HasNextPage {
				pendingPages = append(pendingPages, more{n, node.ID, pi.EndCursor})
			}
		}
	}
	for len(pendingPages) > 0 {
		p := pendingPages[0]
		pendingPages = pendingPages[1:]
		q := `query($id: ID!, $after: String) {
  node(id: $id) { ... on Issue { ` + timelineConn + ` } }
}`
		var resp struct {
			Node struct{ TimelineItems timelineConnNode }
		}
		if err := r.do(ctx, fmt.Sprintf("the timeline of #%d", p.number), q, map[string]any{"id": p.id, "after": p.after}, &resp); err != nil {
			return nil, err
		}
		add(p.number, resp.Node.TimelineItems)
		if pi := resp.Node.TimelineItems.PageInfo; pi.HasNextPage {
			pendingPages = append(pendingPages, more{p.number, p.id, pi.EndCursor})
		}
	}
	return out, nil
}

// PR reads PR n with its current title and description, head commit and
// changed files, by their paths at the head. A number that isn't a PR is a
// *model.NotPRError.
func (r *Reader) PR(ctx context.Context, n int) (model.PR, error) {
	const q = `query($owner: String!, $name: String!, $number: Int!, $after: String) {
  repository(owner: $owner, name: $name) {
    issueOrPullRequest(number: $number) {
      __typename
      ... on PullRequest {
        number state baseRefName title body headRefOid
        headRepository { owner { login } name }
        files(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { path changeType } }
      }
    }
  }
}`
	var out model.PR
	var after any // null for the first page
	for {
		var resp struct {
			Repository struct {
				IssueOrPullRequest *struct {
					TypeName string `json:"__typename"`
					prNode
					Title          string
					HeadRefOID     string `json:"headRefOid"`
					HeadRepository *struct {
						Owner struct{ Login string }
						Name  string
					}
					Files struct {
						PageInfo pageInfo
						Nodes    []struct{ Path, ChangeType string }
					}
				}
			}
		}
		vars := r.vars()
		vars["number"], vars["after"] = n, after
		err := r.client.DoWithContext(ctx, q, vars, &resp)
		var gqlErr *api.GraphQLError
		if errors.As(err, &gqlErr) && gqlErr.Match("NOT_FOUND", "repository.issueOrPullRequest") {
			return model.PR{}, &model.NotPRError{Number: n}
		}
		if err != nil {
			return model.PR{}, readError(fmt.Sprintf("pull request #%d", n), err)
		}
		node := resp.Repository.IssueOrPullRequest
		if node == nil {
			return model.PR{}, &model.NotPRError{Number: n}
		}
		if node.TypeName != "PullRequest" {
			return model.PR{}, &model.NotPRError{Number: n, IsIssue: node.TypeName == "Issue"}
		}
		if after == nil {
			out = node.pr()
			out.Title, out.HeadOID = node.Title, node.HeadRefOID
			if h := node.HeadRepository; h != nil {
				out.HeadRepo = h.Owner.Login + "/" + h.Name
			}
		}
		for _, f := range node.Files.Nodes {
			out.Files = append(out.Files, model.PRFile{Path: f.Path, ChangeType: f.ChangeType})
		}
		if !node.Files.PageInfo.HasNextPage {
			break
		}
		after = node.Files.PageInfo.EndCursor
	}
	var err error
	out.Commits, err = r.prCommits(ctx, n)
	return out, err
}

// commitNode is a commit as the queries below read it.
type commitNode struct {
	OID     string `json:"oid"`
	Message string
}

// prCommits reads PR n's commits, oldest first, for adp check (#172).
func (r *Reader) prCommits(ctx context.Context, n int) ([]model.Commit, error) {
	const q = `query($owner: String!, $name: String!, $number: Int!, $after: String) {
  repository(owner: $owner, name: $name) {
    pullRequest(number: $number) {
      commits(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { commit { oid message } } }
    }
  }
}`
	out := []model.Commit{}
	var after any // null for the first page
	for {
		var resp struct {
			Repository struct {
				PullRequest struct {
					Commits struct {
						PageInfo pageInfo
						Nodes    []struct{ Commit commitNode }
					}
				}
			}
		}
		vars := r.vars()
		vars["number"], vars["after"] = n, after
		if err := r.do(ctx, fmt.Sprintf("the commits of pull request #%d", n), q, vars, &resp); err != nil {
			return nil, err
		}
		c := resp.Repository.PullRequest.Commits
		for _, node := range c.Nodes {
			out = append(out, model.Commit{OID: node.Commit.OID, Message: node.Commit.Message})
		}
		if !c.PageInfo.HasNextPage {
			return out, nil
		}
		after = c.PageInfo.EndCursor
	}
}

// FilesPerQuery is how many files one query reads at a PR's head.
const FilesPerQuery = 20

// HeadContents reads files at PR pr's head commit, oid, from the PR's head
// repository, which may be a fork. Every path must be a text file there.
func (r *Reader) HeadContents(ctx context.Context, pr int, oid string, paths []string) (map[string][]byte, error) {
	out := map[string][]byte{}
	for start := 0; start < len(paths); start += FilesPerQuery {
		batch := paths[start:min(start+FilesPerQuery, len(paths))]
		var decl, fields strings.Builder
		vars := r.vars()
		vars["number"] = pr
		for i, p := range batch {
			// Paths go in variables, so no path needs escaping in the query.
			fmt.Fprintf(&decl, ", $e%d: String!", i)
			fmt.Fprintf(&fields, "        f%d: object(expression: $e%d) { __typename ... on Blob { text isBinary isTruncated } }\n", i, i)
			vars[fmt.Sprintf("e%d", i)] = oid + ":" + p
		}
		q := fmt.Sprintf(`query($owner: String!, $name: String!, $number: Int!%s) {
  repository(owner: $owner, name: $name) {
    pullRequest(number: $number) {
      headRepository {
%s      }
    }
  }
}`, decl.String(), fields.String())
		var resp struct {
			Repository struct {
				PullRequest struct {
					HeadRepository map[string]*struct {
						TypeName    string `json:"__typename"`
						Text        *string
						IsBinary    bool
						IsTruncated bool
					}
				}
			}
		}
		if err := r.do(ctx, fmt.Sprintf("files at pull request #%d's head", pr), q, vars, &resp); err != nil {
			return nil, err
		}
		head := resp.Repository.PullRequest.HeadRepository
		if head == nil {
			return nil, fmt.Errorf("can't read pull request #%d's files: its head repository is gone", pr)
		}
		for i, p := range batch {
			blob := head[fmt.Sprintf("f%d", i)]
			switch {
			case blob == nil || blob.TypeName != "Blob":
				return nil, fmt.Errorf("%s isn't a file at pull request #%d's head", p, pr)
			case blob.IsBinary || blob.Text == nil:
				return nil, fmt.Errorf("%s at pull request #%d's head isn't a text file", p, pr)
			case blob.IsTruncated:
				return nil, fmt.Errorf("%s at pull request #%d's head is too large to read", p, pr)
			}
			out[p] = []byte(*blob.Text)
		}
	}
	return out, nil
}

// HeadTreeOIDs resolves each of dirs, paths from the root, at PR pr's head
// commit, oid, in the PR's head repository, which may be a fork, to its
// tree's hash, in one query. A path that isn't a directory there is left
// out.
func (r *Reader) HeadTreeOIDs(ctx context.Context, pr int, oid string, dirs []string) (map[string]string, error) {
	var decl, fields strings.Builder
	vars := r.vars()
	vars["number"] = pr
	for i, d := range dirs {
		fmt.Fprintf(&decl, ", $e%d: String!", i)
		fmt.Fprintf(&fields, "        d%d: object(expression: $e%d) { __typename oid }\n", i, i)
		vars[fmt.Sprintf("e%d", i)] = oid + ":" + d
	}
	q := fmt.Sprintf(`query($owner: String!, $name: String!, $number: Int!%s) {
  repository(owner: $owner, name: $name) {
    pullRequest(number: $number) {
      headRepository {
%s      }
    }
  }
}`, decl.String(), fields.String())
	var resp struct {
		Repository struct {
			PullRequest struct {
				HeadRepository map[string]*struct {
					TypeName string `json:"__typename"`
					OID      string
				}
			}
		}
	}
	if err := r.do(ctx, fmt.Sprintf("directories at pull request #%d's head", pr), q, vars, &resp); err != nil {
		return nil, err
	}
	head := resp.Repository.PullRequest.HeadRepository
	if head == nil {
		return nil, fmt.Errorf("can't read pull request #%d's directories: its head repository is gone", pr)
	}
	out := map[string]string{}
	for i, d := range dirs {
		if obj := head[fmt.Sprintf("d%d", i)]; obj != nil && obj.TypeName == "Tree" {
			out[d] = obj.OID
		}
	}
	return out, nil
}

// Viewer reads the current user's login, for adp implement.
func (r *Reader) Viewer(ctx context.Context) (string, error) {
	const q = `query { viewer { login } }`
	var resp struct{ Viewer struct{ Login string } }
	if err := r.do(ctx, "the current user", q, nil, &resp); err != nil {
		return "", err
	}
	return resp.Viewer.Login, nil
}

// BranchHead reads the head commit of branch on GitHub, or "" when GitHub
// has no such branch, for adp pr (#32's design, adp pr). GitHub's own view
// is read, not a remote-tracking ref, which can be stale.
func (r *Reader) BranchHead(ctx context.Context, branch string) (string, error) {
	const q = `query($owner: String!, $name: String!, $qualifiedName: String!) {
  repository(owner: $owner, name: $name) { ref(qualifiedName: $qualifiedName) { target { oid } } }
}`
	var resp struct {
		Repository *struct {
			Ref *struct{ Target struct{ OID string } }
		}
	}
	vars := r.vars()
	vars["qualifiedName"] = "refs/heads/" + branch
	if err := r.do(ctx, "branch "+branch, q, vars, &resp); err != nil {
		return "", err
	}
	if resp.Repository == nil || resp.Repository.Ref == nil {
		return "", nil
	}
	return resp.Repository.Ref.Target.OID, nil
}

// BranchCommits reads the commits on branch that aren't on base, oldest
// first, from GitHub's comparison of the two, for adp pr (#172): the
// commits a PR from branch to base would merge.
func (r *Reader) BranchCommits(ctx context.Context, base, branch string) ([]model.Commit, error) {
	const q = `query($owner: String!, $name: String!, $base: String!, $head: String!, $after: String) {
  repository(owner: $owner, name: $name) {
    ref(qualifiedName: $base) {
      compare(headRef: $head) {
        commits(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { oid message } }
      }
    }
  }
}`
	out := []model.Commit{}
	var after any // null for the first page
	for {
		var resp struct {
			Repository *struct {
				Ref *struct {
					Compare *struct {
						Commits struct {
							PageInfo pageInfo
							Nodes    []commitNode
						}
					}
				}
			}
		}
		vars := r.vars()
		vars["base"], vars["head"], vars["after"] = "refs/heads/"+base, "refs/heads/"+branch, after
		if err := r.do(ctx, fmt.Sprintf("the commits on %s that aren't on %s", branch, base), q, vars, &resp); err != nil {
			return nil, err
		}
		if resp.Repository == nil || resp.Repository.Ref == nil || resp.Repository.Ref.Compare == nil {
			return nil, fmt.Errorf("can't compare %s with %s on GitHub", branch, base)
		}
		c := resp.Repository.Ref.Compare.Commits
		for _, node := range c.Nodes {
			out = append(out, model.Commit{OID: node.OID, Message: node.Message})
		}
		if !c.PageInfo.HasNextPage {
			return out, nil
		}
		after = c.PageInfo.EndCursor
	}
}
