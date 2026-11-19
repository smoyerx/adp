package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
)

// HeadTree lists every file path in PR pr's head commit, oid, read from its
// head repository, "owner/name", which may be a fork. It's one REST request,
// to the trees API with recursive=1, and it only reads. The client must ask
// for JSON. A tree GitHub truncates is an error, never a partial answer.
func HeadTree(ctx context.Context, client RESTClient, pr int, headRepo, oid string) ([]string, error) {
	if headRepo == "" {
		return nil, fmt.Errorf("can't list pull request #%d's files at its head: its head repository is gone", pr)
	}
	resp, err := client.RequestWithContext(ctx, http.MethodGet,
		fmt.Sprintf("repos/%s/git/trees/%s?recursive=1", headRepo, url.PathEscape(oid)), nil)
	if err != nil {
		return nil, fmt.Errorf("can't list pull request #%d's files at its head: %w", pr, err)
	}
	defer resp.Body.Close()
	var tree struct {
		Tree []struct {
			Path, Type string
		}
		Truncated bool
	}
	if err := json.NewDecoder(resp.Body).Decode(&tree); err != nil {
		return nil, fmt.Errorf("can't list pull request #%d's files at its head: %w", pr, err)
	}
	if tree.Truncated {
		return nil, fmt.Errorf("can't list pull request #%d's files at its head: GitHub truncated the tree", pr)
	}
	out := []string{}
	for _, e := range tree.Tree {
		if e.Type == "blob" {
			out = append(out, e.Path)
		}
	}
	return out, nil
}
