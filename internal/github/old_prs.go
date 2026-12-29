package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/smoyerx/adp/internal/model"
)

// The reads only adp pass-old-prs makes (#301's design, What it reads). All
// of them ask the repository itself, never a fork: GitHub keeps every PR's
// head commit there.

// CommitsPerQuery is how many commits one query reads by hash. Each takes a
// few objects and no paged connection, so a batch is far under GitHub's
// node limit.
const CommitsPerQuery = 50

// byCommit sends one query for each batch of commits. fields gives the
// fields to read for commit, the i-th of its batch, and declares each
// variable they use, a string, with param. read takes the answer's data by
// alias.
func (r *Reader) byCommit(ctx context.Context, what string, commits []string,
	fields func(i int, commit string, param func(name, value string)) string,
	read func(i int, commit string, data map[string]json.RawMessage) error) error {
	for start := 0; start < len(commits); start += CommitsPerQuery {
		batch := commits[start:min(start+CommitsPerQuery, len(commits))]
		var params, body strings.Builder
		vars := r.vars()
		param := func(name, value string) {
			fmt.Fprintf(&params, ", $%s: String!", name)
			vars[name] = value
		}
		for i, c := range batch {
			body.WriteString(fields(i, c, param))
		}
		q := fmt.Sprintf("query($owner: String!, $name: String!%s) {\n  repository(owner: $owner, name: $name) {\n%s  }\n}", params.String(), body.String())
		var resp struct{ Repository map[string]json.RawMessage }
		if err := r.do(ctx, what, q, vars, &resp); err != nil {
			return err
		}
		for i, c := range batch {
			if err := read(i, c, resp.Repository); err != nil {
				return fmt.Errorf("reading %s from GitHub: %w", what, err)
			}
		}
	}
	return nil
}

// commitNode decodes alias c<i>, a commit, into v. A commit the repository
// doesn't have is an error: read as one with nothing in it, it would pass
// for a branch with no ADP skills.
func commitNode(data map[string]json.RawMessage, i int, commit string, v any) error {
	raw := data[fmt.Sprintf("c%d", i)]
	var kind *struct {
		TypeName string `json:"__typename"`
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &kind); err != nil {
			return err
		}
	}
	if kind == nil || kind.TypeName != "Commit" {
		return fmt.Errorf("the repository has no commit %s", commit)
	}
	return json.Unmarshal(raw, v)
}

// DirEntries lists the entries directly in each of dirs, paths from the
// root, at each of commits. An entry's path is from the root and its mode is
// as git gives it, "040000" for a directory, whose hash covers everything in
// it. A dir that isn't a directory there gives no entries, and a commit the
// repository doesn't have is an error.
func (r *Reader) DirEntries(ctx context.Context, commits, dirs []string) (map[string][]model.TreeEntry, error) {
	out := map[string][]model.TreeEntry{}
	fields := func(i int, commit string, param func(name, value string)) string {
		var b strings.Builder
		param(fmt.Sprintf("c%d", i), commit)
		fmt.Fprintf(&b, "    c%d: object(expression: $c%d) { __typename }\n", i, i)
		for j, d := range dirs {
			alias := fmt.Sprintf("c%dd%d", i, j)
			param(alias, commit+":"+d)
			fmt.Fprintf(&b, "    %s: object(expression: $%s) { ... on Tree { entries { name mode oid } } }\n", alias, alias)
		}
		return b.String()
	}
	err := r.byCommit(ctx, "installed files", commits, fields, func(i int, commit string, data map[string]json.RawMessage) error {
		var node struct{}
		if err := commitNode(data, i, commit, &node); err != nil {
			return err
		}
		entries := []model.TreeEntry{}
		for j, d := range dirs {
			var tree struct {
				Entries []struct {
					Name string
					Mode int
					OID  string
				}
			}
			// Null when there's nothing at d, and with no entries when
			// it isn't a directory.
			if raw := data[fmt.Sprintf("c%dd%d", i, j)]; len(raw) > 0 {
				if err := json.Unmarshal(raw, &tree); err != nil {
					return err
				}
			}
			for _, e := range tree.Entries {
				entries = append(entries, model.TreeEntry{Path: d + "/" + e.Name, Mode: fmt.Sprintf("%06o", e.Mode), OID: e.OID})
			}
		}
		out[commit] = entries
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// CommitStatuses reads the state of the commit status called name on each of
// commits, such as "SUCCESS"; a commit with none is left out.
func (r *Reader) CommitStatuses(ctx context.Context, commits []string, name string) (map[string]string, error) {
	out := map[string]string{}
	fields := func(i int, commit string, param func(name, value string)) string {
		if i == 0 {
			param("context", name)
		}
		param(fmt.Sprintf("c%d", i), commit)
		return fmt.Sprintf("    c%d: object(expression: $c%d) { __typename ... on Commit { status { context(name: $context) { state } } } }\n", i, i)
	}
	err := r.byCommit(ctx, name+" statuses", commits, fields,
		func(i int, commit string, data map[string]json.RawMessage) error {
			var node struct {
				Status *struct{ Context *struct{ State string } }
			}
			if err := commitNode(data, i, commit, &node); err != nil {
				return err
			}
			if node.Status != nil && node.Status.Context != nil {
				out[commit] = node.Status.Context.State
			}
			return nil
		})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// getJSON sends a REST GET and decodes its answer.
func getJSON(ctx context.Context, client RESTClient, path string, v any) error {
	resp, err := client.RequestWithContext(ctx, http.MethodGet, path, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return json.NewDecoder(resp.Body).Decode(v)
}

// MergeBase finds the commit where PR pr's head left its base, from the
// compare endpoint. It asks for the second page with one commit a page,
// since only the first page lists the changed files.
func MergeBase(ctx context.Context, client RESTClient, owner, name string, pr model.PR) (string, error) {
	var resp struct {
		MergeBaseCommit struct{ SHA string } `json:"merge_base_commit"`
	}
	err := getJSON(ctx, client, fmt.Sprintf("repos/%s/%s/compare/%s...%s?per_page=1&page=2", owner, name,
		url.PathEscape(pr.BaseOID), url.PathEscape(pr.HeadOID)), &resp)
	if err == nil && resp.MergeBaseCommit.SHA == "" {
		err = errors.New("GitHub gave none")
	}
	if err != nil {
		return "", fmt.Errorf("can't find where pull request #%d's branch left its base: %w", pr.Number, err)
	}
	return resp.MergeBaseCommit.SHA, nil
}

// checkRunsPerPage is the most check runs GitHub gives in one page.
const checkRunsPerPage = 100

// CheckRuns lists the check runs called check on commit that GitHub counts
// as the latest, one or more for each app.
func CheckRuns(ctx context.Context, client RESTClient, owner, name, commit, check string) ([]model.CheckRun, error) {
	var out []model.CheckRun
	for page := 1; ; page++ {
		var resp struct {
			CheckRuns []struct {
				ID         int64
				Status     string
				Conclusion *string
				App        *struct{ ID int64 }
			} `json:"check_runs"`
		}
		if err := getJSON(ctx, client, fmt.Sprintf("repos/%s/%s/commits/%s/check-runs?check_name=%s&filter=latest&per_page=%d&page=%d",
			owner, name, url.PathEscape(commit), url.QueryEscape(check), checkRunsPerPage, page), &resp); err != nil {
			return nil, fmt.Errorf("reading %s runs on commit %s from GitHub: %w", check, commit, err)
		}
		for _, r := range resp.CheckRuns {
			run := model.CheckRun{ID: r.ID, Status: r.Status}
			if r.Conclusion != nil {
				run.Conclusion = *r.Conclusion
			}
			if r.App != nil {
				run.App = r.App.ID
			}
			out = append(out, run)
		}
		if len(resp.CheckRuns) < checkRunsPerPage {
			return out, nil
		}
	}
}
