package remote

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// MaxRetryWait is the most a process of a run waits on rate limits, in
// total, before the failure is an infrastructure failure (R6). Each process
// keeps its own: adp-remote, and each suite's go test, which can't report
// what it waited back to adp-remote. The runner job's 120-minute timeout
// bounds the run as a whole.
const MaxRetryWait = 15 * time.Minute

// secondaryWait is how long to wait on a rate limit that names no time,
// GitHub's documented minimum.
const secondaryWait = time.Minute

// RateLimitMarker starts the line a process logs when GitHub's rate limit
// outlasts MaxRetryWait. SuiteOutcome maps a suite that logs it to an
// infrastructure failure, not a test failure.
const RateLimitMarker = "adp-remote: rate limit outlasted the retry budget"

// Backoff decides whether to retry a response with status and headers h,
// given how long the process has waited on rate limits so far, and how long
// to wait first. It retries a 403 or 429 with retry-after, or with
// x-ratelimit-remaining: 0, which waits until x-ratelimit-reset, and a 429
// with neither, which waits a minute. A 403 with neither is a permission
// error, never retried. It gives false once the wait would take the total
// past MaxRetryWait.
func Backoff(status int, h http.Header, now time.Time, waited time.Duration) (time.Duration, bool) {
	if status != http.StatusForbidden && status != http.StatusTooManyRequests {
		return 0, false
	}
	var wait time.Duration
	switch {
	case h.Get("Retry-After") != "":
		s, err := strconv.Atoi(strings.TrimSpace(h.Get("Retry-After")))
		if err != nil || s < 0 {
			return 0, false
		}
		wait = time.Duration(s) * time.Second
	case strings.TrimSpace(h.Get("X-Ratelimit-Remaining")) == "0":
		reset, err := strconv.ParseInt(strings.TrimSpace(h.Get("X-Ratelimit-Reset")), 10, 64)
		if err != nil {
			wait = secondaryWait
			break
		}
		wait = time.Unix(reset, 0).Sub(now)
		if wait < 0 {
			wait = 0
		}
		wait += time.Second
	case status == http.StatusTooManyRequests:
		wait = secondaryWait
	default:
		return 0, false
	}
	if waited+wait > MaxRetryWait {
		return 0, false
	}
	return wait, true
}

// Retrier backs off and retries on GitHub's rate limits, for one process:
// its Transport for HTTP clients, and GH for gh invocations. They share its
// budget, MaxRetryWait.
type Retrier struct {
	// Sleep waits d, or until ctx ends; nil sleeps.
	Sleep func(ctx context.Context, d time.Duration) error
	// Now is the clock for reset headers; nil means time.Now.
	Now func() time.Time
	// Log gets a line for each wait, and RateLimitMarker's line when the
	// budget runs out; nil discards them.
	Log io.Writer

	mu     sync.Mutex
	waited time.Duration
}

// Waited is how long the retrier has waited, in total.
func (r *Retrier) Waited() time.Duration {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.waited
}

func (r *Retrier) logf(format string, args ...any) {
	if r.Log != nil {
		fmt.Fprintf(r.Log, format+"\n", args...)
	}
}

func (r *Retrier) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

func (r *Retrier) sleep(ctx context.Context, d time.Duration) error {
	if r.Sleep != nil {
		return r.Sleep(ctx, d)
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// decide is Backoff on the retrier's budget. On a retry it counts the wait
// and logs it; when the rate limit outlasts the budget, it logs the marker.
func (r *Retrier) decide(status int, h http.Header, what string) (time.Duration, bool) {
	r.mu.Lock()
	wait, ok := Backoff(status, h, r.now(), r.waited)
	if ok {
		r.waited += wait
	}
	waited := r.waited
	r.mu.Unlock()
	switch {
	case ok:
		r.logf("adp-remote: rate limited on %s (HTTP %d); retrying in %v", what, status, wait)
	case isRateLimit(status, h):
		r.logf("%s: %s (HTTP %d), after waiting %v in all", RateLimitMarker, what, status, waited)
	}
	return wait, ok
}

// isRateLimit reports whether a response is a rate limit, retried or not.
func isRateLimit(status int, h http.Header) bool {
	return status == http.StatusTooManyRequests || status == http.StatusForbidden &&
		(h.Get("Retry-After") != "" || strings.TrimSpace(h.Get("X-Ratelimit-Remaining")) == "0")
}

// Transport is base, retrying each request GitHub rate-limits as Backoff
// says. A request with a body is replayed through its GetBody.
func (r *Retrier) Transport(base http.RoundTripper) http.RoundTripper {
	return &retrying{r: r, base: base}
}

type retrying struct {
	r    *Retrier
	base http.RoundTripper
}

func (t *retrying) RoundTrip(req *http.Request) (*http.Response, error) {
	for {
		resp, err := t.base.RoundTrip(req)
		if err != nil {
			return nil, err
		}
		wait, ok := t.r.decide(resp.StatusCode, resp.Header, req.Method+" "+req.URL.Path)
		if !ok || (req.Body != nil && req.GetBody == nil) {
			return resp, nil
		}
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		if err := t.r.sleep(req.Context(), wait); err != nil {
			return nil, err
		}
		if req.GetBody != nil {
			body, err := req.GetBody()
			if err != nil {
				return nil, err
			}
			req = req.Clone(req.Context())
			req.Body = body
		}
	}
}

// GHRateLimited reports whether gh's output says GitHub rate-limited it.
// gh gives no headers, so this is all a retry of gh goes on.
func GHRateLimited(out string) bool {
	o := strings.ToLower(out)
	return strings.Contains(o, "rate limit exceeded") || strings.Contains(o, "rate limit already exceeded") ||
		strings.Contains(o, "secondary rate limit") || strings.Contains(o, "http 429")
}

// GH runs a gh invocation, run, giving its output and error. When it fails
// and its output says GitHub rate-limited it, GH waits a minute and runs it
// again, within the retrier's budget. Past the budget, the error carries
// RateLimitMarker. This is ghRetry: the suites wrap every gh invocation in
// it.
func (r *Retrier) GH(ctx context.Context, run func() (string, error)) (string, error) {
	for {
		out, err := run()
		if err == nil || !GHRateLimited(out) {
			return out, err
		}
		h := http.Header{"Retry-After": []string{strconv.Itoa(int(secondaryWait / time.Second))}}
		wait, ok := r.decide(http.StatusTooManyRequests, h, "gh")
		if !ok {
			return out, fmt.Errorf("%s: %w", RateLimitMarker, err)
		}
		if err := r.sleep(ctx, wait); err != nil {
			return out, err
		}
	}
}
