package remote

import (
	"errors"
	"strings"
	"testing"
)

// go test -json lines, as test2json writes them.
const (
	passLines = `{"Action":"start","Package":"adp/internal/contract"}
{"Action":"run","Package":"adp/internal/contract","Test":"TestA"}
{"Action":"output","Package":"adp/internal/contract","Test":"TestA","Output":"--- PASS: TestA\n"}
{"Action":"pass","Package":"adp/internal/contract","Test":"TestA"}
{"Action":"pass","Package":"adp/internal/contract"}
`
	failLines = `{"Action":"run","Package":"adp/internal/contract","Test":"TestA"}
{"Action":"run","Package":"adp/internal/contract","Test":"TestA/sub"}
{"Action":"fail","Package":"adp/internal/contract","Test":"TestA/sub"}
{"Action":"fail","Package":"adp/internal/contract","Test":"TestA"}
{"Action":"run","Package":"adp/internal/contract","Test":"TestB"}
{"Action":"fail","Package":"adp/internal/contract","Test":"TestB"}
{"Action":"fail","Package":"adp/internal/contract"}
`
	// TestMain's setup check stops the suite before any test runs.
	setupLines = `{"Action":"start","Package":"adp/internal/contract"}
{"Action":"output","Package":"adp/internal/contract","Output":"contract suite: o/r isn't set up for the suite, so no test ran:\n"}
{"Action":"output","Package":"adp/internal/contract","Output":"  - the throwaway repository has no \"adp:change\" label\n"}
{"Action":"output","Package":"adp/internal/contract","Output":"FAIL\tadp/internal/contract\t0.4s\n"}
{"Action":"fail","Package":"adp/internal/contract"}
`
	buildLines = `{"ImportPath":"adp/internal/contract [adp/internal/contract.test]","Action":"build-output","Output":"x.go:1:1: undefined: y\n"}
{"Action":"start","Package":"adp/internal/contract"}
{"Action":"output","Package":"adp/internal/contract","Output":"FAIL\tadp/internal/contract [build failed]\n"}
{"Action":"fail","Package":"adp/internal/contract","FailedBuild":"adp/internal/contract [adp/internal/contract.test]"}
`
)

func TestSuiteOutcome(t *testing.T) {
	exit1 := errors.New("exit status 1")
	tests := []struct {
		name  string
		lines string
		err   error
		kind  Kind
		what  string // a substring of What
	}{
		{"passed", passLines, nil, Passed, ""},
		{"tests failed", failLines, exit1, TestFailure, "TestA/sub, TestB"},
		{"setup check stopped it", setupLines, exit1, InfraFailure, `no "adp:change" label`},
		{"build failed", buildLines, exit1, InfraFailure, "undefined: y"},
		{"go test didn't start", "", errors.New("exec: go: not found"), InfraFailure, "go: not found"},
		{"exit 0 but no package result", `{"Action":"start","Package":"p"}`, nil, InfraFailure, "no result"},
		{"passed lines but a failed exit", passLines, exit1, InfraFailure, "exit status 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := SuiteOutcome(strings.NewReader(tt.lines), tt.err)
			if got.Kind != tt.kind || !strings.Contains(got.What, tt.what) {
				t.Errorf("SuiteOutcome = %+v, want kind %v with What containing %q", got, tt.kind, tt.what)
			}
		})
	}
}

func TestCheckResult(t *testing.T) {
	rerun := "gh workflow run adp-remote.yml -f commit=abc -f suites=contract"
	tests := []struct {
		o                 Outcome
		conclusion, title string
		summary           []string
	}{
		{Outcome{Kind: Passed}, "success", "Passed", nil},
		{Outcome{Kind: TestFailure, What: "TestA"}, "failure", "Test failure", []string{"TestA"}},
		{Outcome{Kind: InfraFailure, What: "ADP_HOME_REPO is missing"}, "failure", "Infrastructure failure: ADP_HOME_REPO is missing",
			[]string{"the tests didn't decide the result", rerun}},
	}
	for _, tt := range tests {
		c, title, summary := CheckResult(tt.o, rerun)
		if c != tt.conclusion || title != tt.title {
			t.Errorf("CheckResult(%+v) = %q, %q; want %q, %q", tt.o, c, title, tt.conclusion, tt.title)
		}
		for _, s := range tt.summary {
			if !strings.Contains(summary, s) {
				t.Errorf("CheckResult(%+v)'s summary %q lacks %q", tt.o, summary, s)
			}
		}
	}
	// A check's title is short: a long infrastructure failure keeps its
	// first line, and the summary has the rest.
	_, title, summary := CheckResult(Outcome{Kind: InfraFailure, What: "first line\nsecond line"}, rerun)
	if title != "Infrastructure failure: first line" || !strings.Contains(summary, "second line") {
		t.Errorf("title %q, summary %q", title, summary)
	}
}

// R6: a suite whose test failed because GitHub's rate limit outlasted the
// retry budget is an infrastructure failure, not a test failure.
func TestSuiteOutcomeRateLimit(t *testing.T) {
	lines := `{"Action":"run","Package":"adp/internal/contract","Test":"TestA"}
{"Action":"output","Package":"adp/internal/contract","Test":"TestA","Output":"` + RateLimitMarker + `: gh (HTTP 429), after waiting 15m0s in all\n"}
{"Action":"output","Package":"adp/internal/contract","Test":"TestA","Output":"    a_test.go:9: gh issue create: ` + RateLimitMarker + `: exit status 1\n"}
{"Action":"fail","Package":"adp/internal/contract","Test":"TestA"}
{"Action":"run","Package":"adp/internal/contract","Test":"TestB"}
{"Action":"fail","Package":"adp/internal/contract","Test":"TestB"}
{"Action":"fail","Package":"adp/internal/contract"}
`
	o := SuiteOutcome(strings.NewReader(lines), errors.New("exit status 1"))
	if o.Kind != InfraFailure || !strings.Contains(o.What, "rate limit") || !strings.Contains(o.What, "TestA") {
		t.Errorf("SuiteOutcome = %+v, want an infrastructure failure naming the rate limit and TestA", o)
	}
}
