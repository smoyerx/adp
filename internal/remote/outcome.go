package remote

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
)

// Kind is one of a run's three outcomes (#51's spec §2.3).
type Kind int

const (
	Passed Kind = iota
	TestFailure
	InfraFailure
)

// Outcome is a suite's or a run's result. What says which tests failed, or
// what stopped the run; it is empty when the suite passed.
type Outcome struct {
	Kind Kind
	What string
}

// Infra is an infrastructure failure saying what failed.
func Infra(format string, args ...any) Outcome {
	return Outcome{Kind: InfraFailure, What: fmt.Sprintf(format, args...)}
}

// event is one line of go test -json.
type event struct {
	Action  string
	Test    string
	Output  string
	Package string
}

// SuiteOutcome maps a suite's go test -json output, and the error its
// process ended with, to an outcome. A failed test is a test failure.
// Anything else that keeps the suite from passing, such as TestMain's setup
// check, a build error or go test not running, is an infrastructure failure:
// the tests didn't decide the result. So is a suite that logged
// RateLimitMarker, even if a test failed: GitHub's rate limit decided it.
func SuiteOutcome(out io.Reader, runErr error) Outcome {
	var failed, output, limited []string
	result := ""
	sc := bufio.NewScanner(out)
	sc.Buffer(make([]byte, 1024*1024), 16*1024*1024)
	for sc.Scan() {
		var e event
		if json.Unmarshal(sc.Bytes(), &e) != nil {
			continue
		}
		if e.Action == "output" && strings.Contains(e.Output, RateLimitMarker) {
			where := e.Test
			if where == "" {
				where = "the suite"
			}
			if !slices.Contains(limited, where) {
				limited = append(limited, where)
			}
		}
		switch {
		case e.Action == "fail" && e.Test != "":
			// A failed subtest fails its parent too; name only the subtest.
			if !slices.ContainsFunc(failed, func(f string) bool { return strings.HasPrefix(f, e.Test+"/") }) {
				failed = append(failed, e.Test)
			}
		case (e.Action == "pass" || e.Action == "fail") && e.Test == "":
			result = e.Action
		case (e.Action == "output" || e.Action == "build-output") && e.Test == "":
			output = append(output, strings.TrimRight(e.Output, "\n"))
		}
	}
	switch {
	case len(limited) > 0:
		return Infra("GitHub's rate limit outlasted the retry budget, in %s", strings.Join(limited, ", "))
	case len(failed) > 0:
		return Outcome{Kind: TestFailure, What: strings.Join(failed, ", ")}
	case result == "pass" && runErr == nil:
		return Outcome{Kind: Passed}
	case runErr != nil && len(output) == 0:
		return Infra("the suite didn't run: %v", runErr)
	case result == "":
		return Infra("go test gave no result for the suite (%v)", runErr)
	case result == "pass":
		return Infra("the suite's tests passed, but go test ended with %v", runErr)
	}
	return Infra("the suite stopped before its tests decided:\n%s", strings.Join(output, "\n"))
}

// CheckResult is a check's conclusion, title and summary for an outcome.
// rerun is the command that runs the suite again on demand.
func CheckResult(o Outcome, rerun string) (conclusion, title, summary string) {
	switch o.Kind {
	case Passed:
		return "success", "Passed", "Every test passed."
	case TestFailure:
		return "failure", "Test failure", "These tests failed: " + o.What + ". The run's log has their output."
	}
	first, _, _ := strings.Cut(o.What, "\n")
	return "failure", "Infrastructure failure: " + first,
		"The run failed before the tests could decide the result, so the tests didn't decide the result. " +
			"Once what failed is fixed, run it again:\n\n```\n" + rerun + "\n```\n\nWhat failed:\n\n```\n" + o.What + "\n```"
}
