package github

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
)

// testdata/tree.json is GitHub's answer to
// GET repos/smoyerx/adp-scratch/git/trees/HEAD?recursive=1.
func TestHeadTree(t *testing.T) {
	body, err := os.ReadFile("testdata/tree.json")
	if err != nil {
		t.Fatal(err)
	}
	c := &restClient{body: string(body)}
	got, err := HeadTree(context.Background(), c, 40, "fork/shop", "4040beef")
	if err != nil {
		t.Fatal(err)
	}
	if c.method != "GET" || c.path != "repos/fork/shop/git/trees/4040beef?recursive=1" {
		t.Errorf("sent %s %s", c.method, c.path)
	}
	// 36 blobs; its 7 trees, such as .github, aren't listed.
	if len(got) != 36 || !slices.Contains(got, ".github/workflows/adp-check.yml") || !slices.Contains(got, "README.md") ||
		slices.Contains(got, ".github") || slices.Contains(got, ".github/workflows") {
		t.Errorf("HeadTree = %q, want the 36 blobs", got)
	}

	// A submodule is a commit entry, not a file.
	c = &restClient{body: `{"tree":[{"path":"a.md","type":"blob"},{"path":"vendor/lib","type":"commit"}],"truncated":false}`}
	if got, err := HeadTree(context.Background(), c, 40, "o/r", "beef"); err != nil || !slices.Equal(got, []string{"a.md"}) {
		t.Errorf("HeadTree = %q, %v, want [a.md]", got, err)
	}
}

func TestHeadTreeFails(t *testing.T) {
	for _, tt := range []struct {
		name, repo string
		client     *restClient
		want       string
	}{
		{"truncated", "o/r", &restClient{body: `{"tree":[{"path":"a.md","type":"blob"}],"truncated":true}`},
			"can't list pull request #40's files at its head: GitHub truncated the tree"},
		{"request", "o/r", &restClient{err: errors.New("HTTP 404: Not Found")}, "HTTP 404"},
		{"not JSON", "o/r", &restClient{body: `<html>`}, "can't list pull request #40's files at its head"},
		{"head repository gone", "", &restClient{}, "its head repository is gone"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := HeadTree(context.Background(), tt.client, 40, tt.repo, "beef")
			if err == nil || !strings.Contains(err.Error(), tt.want) || got != nil {
				t.Errorf("HeadTree = %q, %v, want an error with %q", got, err, tt.want)
			}
		})
	}
}
