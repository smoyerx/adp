package remote

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// fakeGitHub answers the REST paths the tier calls, from routes keyed by
// "METHOD /path", and records every request it gets.
type fakeGitHub struct {
	t      *testing.T
	mu     sync.Mutex
	routes map[string]fakeAnswer
	seqs   map[string][]fakeAnswer // answers given in turn, before routes
	got    []fakeRequest
	srv    *httptest.Server
}

type fakeAnswer struct {
	status int
	body   string
}

type fakeRequest struct {
	Method, Path, Auth, Body string
}

func newFakeGitHub(t *testing.T) *fakeGitHub {
	f := &fakeGitHub{t: t, routes: map[string]fakeAnswer{}}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeGitHub) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	f.got = append(f.got, fakeRequest{r.Method, r.URL.Path, r.Header.Get("Authorization"), string(body)})
	// A route with the request's query, such as "GET /path?a=1&b=2", is
	// answered before the route of its path alone.
	route := r.Method + " " + r.URL.Path
	if r.URL.RawQuery != "" {
		if _, ok := f.routes[route+"?"+r.URL.RawQuery]; ok {
			route += "?" + r.URL.RawQuery
		}
	}
	a, ok := f.routes[route]
	if seq := f.seqs[route]; len(seq) > 0 {
		a, ok = seq[0], true
		if len(seq) > 1 {
			f.seqs[route] = seq[1:]
		}
	}
	f.mu.Unlock()
	if !ok {
		a = fakeAnswer{http.StatusNotFound, `{"message":"Not Found"}`}
	}
	if a.status == 0 {
		a.status = http.StatusOK
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(a.status)
	io.WriteString(w, a.body)
}

func (f *fakeGitHub) on(route string, status int, body any) {
	b, ok := body.(string)
	if !ok {
		j, _ := json.Marshal(body)
		b = string(j)
	}
	f.routes[route] = fakeAnswer{status, b}
}

// onSeq answers route with each of bodies in turn, then with the last one
// again.
func (f *fakeGitHub) onSeq(route string, status int, bodies ...any) {
	if f.seqs == nil {
		f.seqs = map[string][]fakeAnswer{}
	}
	for _, body := range bodies {
		j, _ := json.Marshal(body)
		f.seqs[route] = append(f.seqs[route], fakeAnswer{status, string(j)})
	}
}

// requests lists the requests whose "METHOD /path" starts with prefix.
func (f *fakeGitHub) requests(prefix string) []fakeRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []fakeRequest
	for _, r := range f.got {
		if strings.HasPrefix(r.Method+" "+r.Path, prefix) {
			out = append(out, r)
		}
	}
	return out
}

func (f *fakeGitHub) api() *API {
	return &API{BaseURL: f.srv.URL, HTTP: f.srv.Client()}
}

// testEnv is a well-formed configuration, as the runner's environment.
func testEnv(t *testing.T) map[string]string {
	_, runnerKey := testKey(t)
	_, dispatchKey := testKey(t)
	return map[string]string{
		"ADP_HOME_REPO":            "home-owner/home",
		"ADP_HOME_PATH":            "tools/adp",
		"ADP_RUNNER_APP_ID":        "11",
		"ADP_RUNNER_APP_KEY":       string(runnerKey),
		"ADP_DISPATCH_APP_ID":      "22",
		"ADP_DISPATCH_APP_KEY":     string(dispatchKey),
		"ADP_ASSIGNEES":            "machine-user,org-owner",
		"ADP_THROWAWAY_VISIBILITY": "",
		"GITHUB_REPOSITORY":        "test-org/adp-runner",
		"GITHUB_RUN_ID":            "900",
		"GITHUB_RUN_ATTEMPT":       "1",
	}
}

func testConfig(t *testing.T, f *fakeGitHub) Config {
	env := testEnv(t)
	cfg, problems := LoadConfig(func(k string) string { return env[k] })
	if len(problems) > 0 {
		t.Fatalf("testEnv has problems: %q", problems)
	}
	return cfg
}

// installEverything answers as a GitHub where both Apps are installed as
// adp-remote's README says.
func installEverything(f *fakeGitHub) {
	f.on("GET /app", 200, map[string]any{"id": 1, "slug": "app"})
	f.on("GET /orgs/test-org/installation", 200, map[string]any{"id": 101, "repository_selection": "all",
		"permissions": RunnerPermissions})
	f.on("GET /repos/home-owner/home/installation", 200, map[string]any{"id": 202, "repository_selection": "selected",
		"permissions": map[string]string{"actions": "write", "checks": "write", "contents": "read", "metadata": "read"}})
	f.on("GET /repos/test-org/adp-runner/installation", 200, map[string]any{"id": 203, "repository_selection": "selected",
		"permissions": map[string]string{"actions": "write", "checks": "write", "contents": "read", "metadata": "read"}})
	for _, id := range []string{"101", "202", "203"} {
		f.on("POST /app/installations/"+id+"/access_tokens", 201, map[string]any{"token": "tok-" + id})
	}
}

var ctx = context.Background()
