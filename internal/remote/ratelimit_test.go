package remote

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// Q2, as #51's R6: the decision to back off, from a response's status and headers.
func TestQ2Backoff(t *testing.T) {
	h := func(kv ...string) http.Header {
		out := http.Header{}
		for i := 0; i < len(kv); i += 2 {
			out.Set(kv[i], kv[i+1])
		}
		return out
	}
	reset := strconv.FormatInt(now.Add(90*time.Second).Unix(), 10)
	tests := []struct {
		name   string
		status int
		h      http.Header
		waited time.Duration
		want   time.Duration
		ok     bool
	}{
		{"403 with retry-after", 403, h("Retry-After", "30"), 0, 30 * time.Second, true},
		{"429 with retry-after", 429, h("Retry-After", "5"), 0, 5 * time.Second, true},
		{"403, primary limit exhausted, waits for the reset", 403, h("X-Ratelimit-Remaining", "0", "X-Ratelimit-Reset", reset), 0, 91 * time.Second, true},
		{"429 with neither header waits a minute", 429, h(), 0, time.Minute, true},
		{"403 with neither header is a permission error", 403, h(), 0, 0, false},
		{"403 with requests remaining is a permission error", 403, h("X-Ratelimit-Remaining", "10"), 0, 0, false},
		{"200 isn't retried", 200, h("Retry-After", "30"), 0, 0, false},
		{"500 isn't retried", 500, h(), 0, 0, false},
		{"a reset in the past waits a second", 403, h("X-Ratelimit-Remaining", "0", "X-Ratelimit-Reset", strconv.FormatInt(now.Add(-time.Minute).Unix(), 10)), 0, time.Second, true},
		{"within the budget", 429, h("Retry-After", "60"), MaxRetryWait - time.Minute, time.Minute, true},
		{"past the budget", 429, h("Retry-After", "61"), MaxRetryWait - time.Minute, 0, false},
	}
	for _, tt := range tests {
		got, ok := Backoff(tt.status, tt.h, now, tt.waited)
		if got != tt.want || ok != tt.ok {
			t.Errorf("%s: Backoff = %v, %v; want %v, %v", tt.name, got, ok, tt.want, tt.ok)
		}
	}
}

// fakeSleep records each wait and never sleeps.
type fakeSleep struct {
	mu    sync.Mutex
	waits []time.Duration
}

func (f *fakeSleep) sleep(_ context.Context, d time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.waits = append(f.waits, d)
	return nil
}

func newRetrier(s *fakeSleep, log io.Writer) *Retrier {
	return &Retrier{Sleep: s.sleep, Now: func() time.Time { return now }, Log: log}
}

// Q2, as #51's R6: the round tripper backs off on a rate-limit response and retries,
// with the same body.
func TestQ2RetryingTransport(t *testing.T) {
	var mu sync.Mutex
	var bodies []string
	answers := []int{403, 200}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		bodies = append(bodies, string(b))
		status := answers[0]
		if len(answers) > 1 {
			answers = answers[1:]
		}
		mu.Unlock()
		if status == 403 {
			w.Header().Set("Retry-After", "2")
		}
		w.WriteHeader(status)
		io.WriteString(w, `{}`)
	}))
	defer srv.Close()
	s := &fakeSleep{}
	r := newRetrier(s, io.Discard)
	api := &API{BaseURL: srv.URL, HTTP: &http.Client{Transport: r.Transport(http.DefaultTransport)}}
	if err := api.Do(ctx, "", http.MethodPost, "/x", map[string]string{"a": "b"}, nil); err != nil {
		t.Fatalf("Do: %v", err)
	}
	if len(bodies) != 2 || bodies[0] != bodies[1] || bodies[0] == "" {
		t.Errorf("bodies %q, want the same body twice", bodies)
	}
	if len(s.waits) != 1 || s.waits[0] != 2*time.Second {
		t.Errorf("waits %v, want [2s]", s.waits)
	}
	if r.Waited() != 2*time.Second {
		t.Errorf("Waited = %v, want 2s", r.Waited())
	}
}

// Q2, as #51's R6: once the run's retry budget is spent, the rate-limit response is the
// answer, and the marker is logged; a 403 that isn't a rate limit is never
// retried.
func TestQ2RetryingTransportGivesUp(t *testing.T) {
	for _, tt := range []struct {
		name       string
		retryAfter string
		wantCalls  int
		wantMarker bool
	}{
		{"past the budget", "600", 2, true},
		{"a permission error", "", 1, false},
	} {
		calls := 0
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls++
			if tt.retryAfter != "" {
				w.Header().Set("Retry-After", tt.retryAfter)
			}
			w.WriteHeader(403)
			io.WriteString(w, `{"message":"nope"}`)
		}))
		var log strings.Builder
		r := newRetrier(&fakeSleep{}, &log)
		r.waited = MaxRetryWait - 10*time.Minute // one 600s wait fits, a second doesn't
		api := &API{BaseURL: srv.URL, HTTP: &http.Client{Transport: r.Transport(http.DefaultTransport)}}
		err := api.Do(ctx, "", http.MethodGet, "/x", nil, nil)
		srv.Close()
		if !IsStatus(err, 403) {
			t.Errorf("%s: Do = %v, want the 403", tt.name, err)
		}
		if calls != tt.wantCalls {
			t.Errorf("%s: %d calls, want %d", tt.name, calls, tt.wantCalls)
		}
		if got := strings.Contains(log.String(), RateLimitMarker); got != tt.wantMarker {
			t.Errorf("%s: marker logged %v, want %v: %q", tt.name, got, tt.wantMarker, log.String())
		}
	}
}

// Q2, as #51's R6, for gh: its message says when GitHub rate-limited it.
func TestGHRateLimited(t *testing.T) {
	for out, want := range map[string]bool{
		"gh: API rate limit exceeded for installation ID 123. (HTTP 403)":                                 true,
		"GraphQL: API rate limit already exceeded for installation ID 123.":                               true,
		"gh: You have exceeded a secondary rate limit. Please wait a few minutes. (HTTP 403)":             true,
		"HTTP 429: Too Many Requests":                                                                     true,
		"gh: Resource not accessible by integration (HTTP 403)":                                           false,
		"GraphQL: Could not resolve to an issue or pull request with the number of 9. (repository.issue)": false,
		"": false,
	} {
		if got := GHRateLimited(out); got != want {
			t.Errorf("GHRateLimited(%q) = %v, want %v", out, got, want)
		}
	}
}

// Q2, as #51's R6, for gh: a rate-limited gh is run again after a minute; past the
// budget, the error carries the marker.
func TestQ2RetryGH(t *testing.T) {
	s := &fakeSleep{}
	r := newRetrier(s, io.Discard)
	calls := 0
	out, err := r.GH(ctx, func() (string, error) {
		calls++
		if calls == 1 {
			return "gh: API rate limit exceeded (HTTP 403)", errors.New("exit status 1")
		}
		return "ok", nil
	})
	if err != nil || out != "ok" || calls != 2 {
		t.Errorf("GH = %q, %v after %d calls; want ok after 2", out, err, calls)
	}
	if len(s.waits) != 1 || s.waits[0] != time.Minute {
		t.Errorf("waits %v, want [1m]", s.waits)
	}

	// Another failure is gh's answer, not retried.
	calls = 0
	_, err = r.GH(ctx, func() (string, error) { calls++; return "gh: Not Found (HTTP 404)", errors.New("exit status 1") })
	if err == nil || calls != 1 || strings.Contains(err.Error(), RateLimitMarker) {
		t.Errorf("GH on a 404 = %v after %d calls, want gh's error after 1", err, calls)
	}

	// Past the budget.
	var log strings.Builder
	r = newRetrier(&fakeSleep{}, &log)
	r.waited = MaxRetryWait
	_, err = r.GH(ctx, func() (string, error) { return "HTTP 429", errors.New("exit status 1") })
	if err == nil || !strings.Contains(err.Error(), RateLimitMarker) || !strings.Contains(log.String(), RateLimitMarker) {
		t.Errorf("GH past the budget = %v, log %q; want the marker in both", err, log.String())
	}
}
