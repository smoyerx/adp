package github

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/smoyerx/adp/internal/grammar"
)

// testdata/tricky-design.html is GitHub's render of testdata/tricky-design.md,
// recorded from the contents API with Accept: application/vnd.github.html
// (#54's design, Test seams).
func TestHeadingAnchorsOnRecordedRender(t *testing.T) {
	html, err := os.ReadFile("testdata/tricky-design.html")
	if err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile("testdata/tricky-design.md")
	if err != nil {
		t.Fatal(err)
	}
	got := HeadingAnchors(html)
	want := []string{"design-tricky-headings", "design", "notes", "slices", "s1-adp-list-and---changes", "notes-1",
		"s2-adp-list-n-shows-one-issue", "s3-cafés--refunds--quoted-v20", "s4-edge----cases_with-emphasis-and-a-link"}
	if !slices.Equal(got, want) {
		t.Fatalf("anchors\n%q\nwant\n%q", got, want)
	}
	d, probs := grammar.ParseDesign(src)
	if len(probs) > 0 || d.Headings != len(got) {
		t.Fatalf("design: %d headings, problems %v; the render has %d anchors", d.Headings, probs, len(got))
	}
	for _, s := range d.Slices {
		if a := got[s.Heading]; !strings.HasPrefix(a, strings.ToLower(s.ID)+"-") {
			t.Errorf("%s matches anchor %q", s.ID, a)
		}
	}
	for _, p := range HeadingPermalinks(html) {
		if p.ID != "user-content-"+p.Anchor {
			t.Errorf("permalink id %q, anchor %q", p.ID, p.Anchor)
		}
	}
}

func TestHeadingAnchorsEdgeCases(t *testing.T) {
	for name, c := range map[string]struct {
		html string
		want []string
	}{
		"no permalinks":                   {`<div><h2>Slices</h2><a href="#slices">not an anchor</a></div>`, []string{}},
		"entity in the href":              {`<a class="anchor" id="user-content-a-b" href="#a&amp;b">x</a>`, []string{"a&b"}},
		"other classes, single quotes":    {`<a href='#s1-x' class='foo anchor bar'>x</a>`, []string{"s1-x"}},
		"anchor class off a fragment":     {`<a class="anchor" href="https://example.com/#x">x</a>`, []string{}},
		"class anchored only as a prefix": {`<a class="anchors" href="#x">x</a>`, []string{}},
	} {
		if got := HeadingAnchors([]byte(c.html)); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// restClient answers one REST request.
type restClient struct {
	method, path string
	sent         string // the request's body
	body         string
	err          error
}

func (c *restClient) RequestWithContext(_ context.Context, method, path string, body io.Reader) (*http.Response, error) {
	c.method, c.path = method, path
	if body != nil {
		sent, err := io.ReadAll(body)
		if err != nil {
			return nil, err
		}
		c.sent = string(sent)
	}
	if c.err != nil {
		return nil, c.err
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(c.body))}, nil
}

func TestRenderAnchors(t *testing.T) {
	c := &restClient{body: `<a class="anchor" href="#s1-one">x</a>`}
	got, err := RenderAnchors(context.Background(), c, "o", "r", "libs/my x/devdocs/changes/10-pay/design.md", "abc123")
	if err != nil || !slices.Equal(got, []string{"s1-one"}) {
		t.Fatalf("got %q, %v", got, err)
	}
	if c.method != "GET" || c.path != "repos/o/r/contents/libs/my%20x/devdocs/changes/10-pay/design.md?ref=abc123" {
		t.Errorf("sent %s %s", c.method, c.path)
	}
	_, err = RenderAnchors(context.Background(), &restClient{err: errors.New("HTTP 404")}, "o", "r", "d.md", "abc")
	if err == nil || !strings.Contains(err.Error(), "HTTP 404") {
		t.Errorf("err = %v", err)
	}
}
