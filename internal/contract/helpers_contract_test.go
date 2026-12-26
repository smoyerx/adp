//go:build contract

package contract

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/smoyerx/adp/internal/github"
	"github.com/smoyerx/adp/internal/model"
	"github.com/smoyerx/adp/internal/remote"
)

// retry is ghRetry for the suite's process: it backs off and retries on
// GitHub's rate limits, for every gh invocation (GH) and every go-gh client
// (Transport), within one budget (#51's design, Retries). Past the budget,
// it logs remote.RateLimitMarker, which makes the run an infrastructure
// failure, not a test failure.
var retry = &remote.Retrier{Log: os.Stdout}

// ghRun runs gh against the throwaway repository with the suite's token,
// returning its combined output.
// It retries on GitHub's rate limits (retry).
func ghRun(args ...string) (string, error) {
	return retry.GH(context.Background(), func() (string, error) {
		cmd := exec.Command("gh", args...)
		cmd.Env = append(os.Environ(),
			"GH_TOKEN="+testRepo.token,
			"GH_HOST="+testRepo.repo.Host,
			"GH_REPO="+testRepo.repo.Host+"/"+testRepo.repo.Owner+"/"+testRepo.repo.Name,
			"GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1", "NO_COLOR=1",
		)
		out, err := cmd.CombinedOutput()
		return string(out), err
	})
}

// gh runs gh and fails the test if it fails.
func gh(t *testing.T, args ...string) string {
	t.Helper()
	out, err := ghRun(args...)
	if err != nil {
		t.Fatalf("gh %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return out
}

// newIssue creates an issue with gh and returns its number, read from gh's
// output, never assumed. It stays when the test ends: the run deletes the
// repository.
func newIssue(t *testing.T, title, body string, flags ...string) int {
	t.Helper()
	args := append([]string{"issue", "create", "--title", title, "--body", body}, flags...)
	out := strings.TrimSpace(gh(t, args...))
	lines := strings.Split(out, "\n")
	url := lines[len(lines)-1]
	n, err := strconv.Atoi(url[strings.LastIndex(url, "/")+1:])
	if err != nil {
		t.Fatalf("no issue number in gh's output %q", out)
	}
	return n
}

func num(n int) string { return strconv.Itoa(n) }

// viewJSON is `gh issue view <n> --json <fields>`, with each field's raw JSON.
func viewJSON(t *testing.T, n int, fields string) map[string]json.RawMessage {
	t.Helper()
	out := gh(t, "issue", "view", num(n), "--json", fields)
	var m map[string]json.RawMessage
	if err := json.Unmarshal([]byte(out), &m); err != nil {
		t.Fatalf("gh issue view %d --json %s: %v\n%s", n, fields, err, out)
	}
	return m
}

type connNode struct {
	Number int
	State  string
}

// conn checks that a gh JSON field is {nodes, totalCount}, and nothing else,
// with totalCount matching the nodes, and returns the nodes.
func conn(t *testing.T, m map[string]json.RawMessage, field string) []connNode {
	t.Helper()
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(m[field], &keys); err != nil {
		t.Fatalf("gh's %s isn't an object: %s", field, m[field])
	}
	if len(keys) != 2 || keys["nodes"] == nil || keys["totalCount"] == nil {
		t.Fatalf("gh's %s isn't {nodes, totalCount}: %s", field, m[field])
	}
	var c struct {
		Nodes      []connNode
		TotalCount int
	}
	if err := json.Unmarshal(m[field], &c); err != nil {
		t.Fatalf("gh's %s: %v: %s", field, err, m[field])
	}
	if c.TotalCount != len(c.Nodes) {
		t.Fatalf("gh's %s has totalCount %d and %d nodes: %s", field, c.TotalCount, len(c.Nodes), m[field])
	}
	return c.Nodes
}

func numbers(nodes []connNode) []int {
	var ns []int
	for _, n := range nodes {
		ns = append(ns, n.Number)
	}
	slices.Sort(ns)
	return ns
}

func sorted(ns ...int) []int {
	ns = slices.Clone(ns)
	slices.Sort(ns)
	return ns
}

// recorder passes queries to the real GraphQL client and keeps each raw
// response, so a failing test can show what GitHub actually returned beside
// what it expected.
type recorder struct {
	inner github.Client
	log   []string
}

func (r *recorder) DoWithContext(ctx context.Context, query string, vars map[string]any, resp any) error {
	var raw json.RawMessage
	err := r.inner.DoWithContext(ctx, query, vars, &raw)
	v, _ := json.Marshal(vars)
	r.log = append(r.log, fmt.Sprintf("query:\n%s\nvariables: %s\nresponse data: %s\nerror: %v", query, v, raw, err))
	if len(raw) > 0 {
		if uerr := json.Unmarshal(raw, resp); uerr != nil && err == nil {
			return uerr
		}
	}
	return err
}

// newRecorder returns a recorder whose raw responses are logged if the test
// fails.
func newRecorder(t *testing.T) *recorder {
	r := &recorder{inner: testRepo.gql}
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("raw GraphQL responses:\n\n%s", strings.Join(r.log, "\n\n"))
		}
	})
	return r
}

// readIssues reads issues back through the CLI's own GitHub reader.
func readIssues(t *testing.T, rec *recorder, ns ...int) map[int]*model.Issue {
	t.Helper()
	issues, err := github.NewReader(rec, testRepo.repo.Owner, testRepo.repo.Name).Issues(context.Background(), ns)
	if err != nil {
		t.Fatalf("reader: %v", err)
	}
	for _, n := range ns {
		if issues[n] == nil {
			t.Fatalf("reader didn't return #%d", n)
		}
	}
	return issues
}

// query sends one GraphQL query through rec.
func query(t *testing.T, rec *recorder, q string, vars map[string]any, resp any) {
	t.Helper()
	if vars == nil {
		vars = map[string]any{}
	}
	vars["owner"], vars["name"] = testRepo.repo.Owner, testRepo.repo.Name
	if err := rec.DoWithContext(context.Background(), q, vars, resp); err != nil {
		t.Fatalf("query: %v", err)
	}
}
