package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"

	"github.com/smoyerx/adp/internal/model"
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

// DirTree lists the tree treeOID, the directory dir at PR pr's head,
// recursively, read from the PR's head repository, "owner/name", which may
// be a fork. Each entry that isn't a tree is given by its path from the
// repository's root, with its mode and hash (#3's design, adp check and the
// installed skills). It's one REST request, and it only reads. The client
// must ask for JSON. A tree GitHub truncates is an error, never a partial
// answer.
func DirTree(ctx context.Context, client RESTClient, pr int, headRepo, dir, treeOID string) ([]model.TreeEntry, error) {
	fail := func(err error) error {
		return fmt.Errorf("can't list %s at pull request #%d's head: %w", dir, pr, err)
	}
	if headRepo == "" {
		return nil, fail(fmt.Errorf("its head repository is gone"))
	}
	resp, err := client.RequestWithContext(ctx, http.MethodGet,
		fmt.Sprintf("repos/%s/git/trees/%s?recursive=1", headRepo, url.PathEscape(treeOID)), nil)
	if err != nil {
		return nil, fail(err)
	}
	defer resp.Body.Close()
	var tree struct {
		Tree []struct {
			Path, Mode, Type, SHA string
		}
		Truncated bool
	}
	if err := json.NewDecoder(resp.Body).Decode(&tree); err != nil {
		return nil, fail(err)
	}
	if tree.Truncated {
		return nil, fail(fmt.Errorf("GitHub truncated the tree"))
	}
	out := []model.TreeEntry{}
	for _, e := range tree.Tree {
		if e.Type != "tree" {
			out = append(out, model.TreeEntry{Path: dir + "/" + e.Path, Mode: e.Mode, OID: e.SHA})
		}
	}
	return out, nil
}
