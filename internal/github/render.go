package github

import (
	"context"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// RESTClient is the part of go-gh's REST client the render request uses.
// The client must send Accept: application/vnd.github.html.
type RESTClient interface {
	RequestWithContext(ctx context.Context, method, path string, body io.Reader) (*http.Response, error)
}

// RenderAccept is the media type that makes the contents API return a
// Markdown file rendered as GitHub shows it.
const RenderAccept = "application/vnd.github.html"

// RenderAnchors reads GitHub's render of the file at path in commit ref and
// returns its heading anchors (#54's design, GitHub's render of design.md).
// It's one of the CLI's REST requests, with HeadTree and DirTree, and it
// only reads.
func RenderAnchors(ctx context.Context, client RESTClient, owner, name, path, ref string) ([]string, error) {
	segments := strings.Split(path, "/")
	for i, s := range segments {
		segments[i] = url.PathEscape(s)
	}
	resp, err := client.RequestWithContext(ctx, http.MethodGet,
		fmt.Sprintf("repos/%s/%s/contents/%s?ref=%s", owner, name, strings.Join(segments, "/"), url.QueryEscape(ref)), nil)
	if err != nil {
		return nil, fmt.Errorf("reading GitHub's render of %s: %w", path, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading GitHub's render of %s: %w", path, err)
	}
	return HeadingAnchors(body), nil
}

// Permalink is one heading permalink in GitHub's render: its id, such as
// "user-content-s1-walking-skeleton", and the anchor its href gives, such
// as "s1-walking-skeleton".
type Permalink struct {
	ID, Anchor string
}

var (
	anchorTagRe = regexp.MustCompile(`(?is)<a\s[^>]*>`)
	attrRe      = regexp.MustCompile(`(?is)([a-z][a-z0-9-]*)\s*=\s*(?:"([^"]*)"|'([^']*)')`)
)

// HeadingPermalinks returns, in document order, every heading permalink in
// GitHub's rendered HTML: an <a> whose class includes anchor and whose href
// starts with #.
func HeadingPermalinks(src []byte) []Permalink {
	out := []Permalink{}
	for _, tag := range anchorTagRe.FindAll(src, -1) {
		attrs := map[string]string{}
		for _, m := range attrRe.FindAllSubmatch(tag, -1) {
			v := string(m[2]) + string(m[3])
			attrs[strings.ToLower(string(m[1]))] = html.UnescapeString(v)
		}
		href := attrs["href"]
		if !strings.HasPrefix(href, "#") || !slices.Contains(strings.Fields(attrs["class"]), "anchor") {
			continue
		}
		out = append(out, Permalink{ID: attrs["id"], Anchor: strings.TrimPrefix(href, "#")})
	}
	return out
}

// HeadingAnchors returns the anchor of every heading permalink in GitHub's
// rendered HTML, in document order: the fragment a link to that heading
// needs.
func HeadingAnchors(src []byte) []string {
	out := []string{}
	for _, p := range HeadingPermalinks(src) {
		out = append(out, p.Anchor)
	}
	return out
}
