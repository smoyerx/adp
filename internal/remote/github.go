package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// API is the tier's REST client. Every GitHub call adp-remote makes goes
// through it, and so through HTTP's transport, the one place #51's S4 adds
// retries on rate limits.
type API struct {
	BaseURL string
	HTTP    *http.Client
	// Now is the clock for App JWTs; nil means time.Now.
	Now func() time.Time

	mu            sync.Mutex
	requests      int
	installations map[string]Installation // by the path it was read from
}

// HTTPError is a response GitHub answered with a status other than 2xx.
type HTTPError struct {
	Method, Path string
	Status       int
	Body         string
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("%s %s: HTTP %d: %s", e.Method, e.Path, e.Status, strings.TrimSpace(e.Body))
}

// IsStatus reports whether err is an HTTPError with status.
func IsStatus(err error, status int) bool {
	he, ok := err.(*HTTPError)
	return ok && he.Status == status
}

// Requests is how many requests the client has sent.
func (a *API) Requests() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.requests
}

func (a *API) now() time.Time {
	if a.Now != nil {
		return a.Now()
	}
	return time.Now()
}

// Do sends one request with auth as its Authorization header, in as JSON
// unless nil, and decodes the response into out unless nil.
func (a *API) Do(ctx context.Context, auth, method, path string, in, out any) error {
	data, err := a.send(ctx, auth, method, path, in)
	if err != nil {
		return err
	}
	if out != nil && len(data) > 0 {
		return json.Unmarshal(data, out)
	}
	return nil
}

// Download gets path with auth, following any redirect, and gives the
// response's bytes, such as an artifact's zip. Go's client drops the
// Authorization header when a redirect leaves GitHub's host.
func (a *API) Download(ctx context.Context, auth, path string) ([]byte, error) {
	return a.send(ctx, auth, http.MethodGet, path, nil)
}

func (a *API) send(ctx context.Context, auth, method, path string, in any) ([]byte, error) {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(a.BaseURL, "/")+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	a.mu.Lock()
	a.requests++
	a.mu.Unlock()
	resp, err := a.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, &HTTPError{Method: method, Path: path, Status: resp.StatusCode, Body: string(data)}
	}
	return data, nil
}

// AsApp sends a request authenticated as app, with its JWT.
func (a *API) AsApp(ctx context.Context, app App, method, path string, in, out any) error {
	jwt, err := app.JWT(a.now())
	if err != nil {
		return err
	}
	return a.Do(ctx, "Bearer "+jwt, method, path, in, out)
}

// Installation is an App's installation on an account, as GitHub gives it.
type Installation struct {
	ID                  int64             `json:"id"`
	RepositorySelection string            `json:"repository_selection"`
	Permissions         map[string]string `json:"permissions"`
}

// Installation reads app's installation from path, such as
// /orgs/{org}/installation or /repos/{owner}/{repo}/installation, once.
func (a *API) Installation(ctx context.Context, app App, path string) (Installation, error) {
	a.mu.Lock()
	inst, ok := a.installations[app.ClientID+" "+path]
	a.mu.Unlock()
	if ok {
		return inst, nil
	}
	if err := a.AsApp(ctx, app, http.MethodGet, path, nil, &inst); err != nil {
		return inst, err
	}
	a.mu.Lock()
	if a.installations == nil {
		a.installations = map[string]Installation{}
	}
	a.installations[app.ClientID+" "+path] = inst
	a.mu.Unlock()
	return inst, nil
}

// Token mints an installation token of app's installation at path, narrowed
// to repos (names, without the owner; nil for every repository the
// installation has) and to perms. It expires within an hour.
func (a *API) Token(ctx context.Context, app App, path string, repos []string, perms map[string]string) (string, error) {
	inst, err := a.Installation(ctx, app, path)
	if err != nil {
		return "", err
	}
	in := map[string]any{"permissions": perms}
	if repos != nil {
		in["repositories"] = repos
	}
	var out struct{ Token string }
	if err := a.AsApp(ctx, app, http.MethodPost, fmt.Sprintf("/app/installations/%d/access_tokens", inst.ID), in, &out); err != nil {
		return "", err
	}
	return out.Token, nil
}
