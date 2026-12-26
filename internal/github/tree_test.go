package github

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/smoyerx/adp/internal/model"
)

// testdata/tree.json is GitHub's answer to
// GET repos/example/repo/git/trees/HEAD?recursive=1.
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

// DirTree lists a directory's tree recursively, by path from the
// repository's root, keeping every entry that isn't a tree with its mode
// and hash.
func TestDirTree(t *testing.T) {
	c := &restClient{body: `{"sha":"aaa1","tree":[` +
		`{"path":"adp-x","mode":"040000","type":"tree","sha":"t1"},` +
		`{"path":"adp-x/SKILL.md","mode":"100644","type":"blob","sha":"b1"},` +
		`{"path":"adp-y","mode":"120000","type":"blob","sha":"b2"},` +
		`{"path":"lib","mode":"160000","type":"commit","sha":"c3"}],"truncated":false}`}
	got, err := DirTree(context.Background(), c, 40, "fork/shop", ".agents/skills", "aaa1")
	if err != nil {
		t.Fatal(err)
	}
	if c.method != "GET" || c.path != "repos/fork/shop/git/trees/aaa1?recursive=1" {
		t.Errorf("sent %s %s", c.method, c.path)
	}
	want := []model.TreeEntry{
		{Path: ".agents/skills/adp-x/SKILL.md", Mode: "100644", OID: "b1"},
		{Path: ".agents/skills/adp-y", Mode: "120000", OID: "b2"},
		{Path: ".agents/skills/lib", Mode: "160000", OID: "c3"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("DirTree = %v, want %v", got, want)
	}
	for _, tt := range []struct {
		name, repo string
		client     *restClient
		want       string
	}{
		{"truncated", "o/r", &restClient{body: `{"tree":[],"truncated":true}`}, "GitHub truncated the tree"},
		{"request", "o/r", &restClient{err: errors.New("HTTP 404: Not Found")}, "HTTP 404"},
		{"head repository gone", "", &restClient{}, "its head repository is gone"},
	} {
		if _, err := DirTree(context.Background(), tt.client, 40, tt.repo, "d", "aaa1"); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: err = %v, want %q", tt.name, err, tt.want)
		}
	}
}
