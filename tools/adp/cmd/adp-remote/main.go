// Command adp-remote runs the remote tier (#51's design, adp-remote). The
// runner repository's adp-runner.yml starts it, from ADP's subtree in a
// checkout of the commit under test:
//
//	adp-remote run --commit <sha> --build-run <id> --check-runs live=<id>,contract=<id>
//	adp-remote finish --commit <sha> --check-runs live=<id>,contract=<id>
//	adp-remote sweep
//
// run downloads the build of adp that the home repository's run
// --build-run made, installs its skills, creates the run's throwaway
// repository with them, sets it up, runs
// the suites, completes their checks on the home repository and deletes the
// repository. finish, the job's last step whatever happened, deletes the
// repository if it remains and completes any check run that run didn't,
// which run records in the job's temp directory (completedFile). sweep,
// which the daily schedule starts, deletes the marked repositories that
// failed or interrupted runs left behind, once past the age limit. Every
// GitHub call retries on rate limits (remote.Retrier). Each check's summary
// gives its suite's time and API calls against its budget (remote.Budgets).
// README.md has the one-time setup and the configuration.
package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"adp/internal/remote"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func usage() int {
	fmt.Fprintln(os.Stderr, "usage: adp-remote run --commit <sha> --build-run <id> --check-runs <suite>=<id>[,...]\n       adp-remote finish --commit <sha> --check-runs <suite>=<id>[,...]\n       adp-remote sweep")
	return 2
}

// transport is the HTTP transport for every GitHub call: each attempt has 2
// minutes to answer, and a rate-limited one is retried, within the
// Retrier's budget, so the client itself has no timeout.
func transport() http.RoundTripper {
	base := http.DefaultTransport.(*http.Transport).Clone()
	base.ResponseHeaderTimeout = 2 * time.Minute
	return (&remote.Retrier{Log: os.Stdout}).Transport(base)
}

// completedFile is where run records the checks it completed, for finish
// to skip (#185): in the job's temp directory, RUNNER_TEMP, which the
// job's steps share and Actions empties after the job.
func completedFile() string {
	dir := os.Getenv("RUNNER_TEMP")
	if dir == "" {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "adp-remote-completed")
}

func run(args []string) int {
	if len(args) == 0 || (args[0] != "run" && args[0] != "finish" && args[0] != "sweep") {
		return usage()
	}
	cmd := args[0]
	fl := flag.NewFlagSet(cmd, flag.ContinueOnError)
	commit := fl.String("commit", "", "the commit under test")
	checkRuns := fl.String("check-runs", "", "each suite and its check run's id, such as live=12,contract=13")
	var buildRun *string
	if cmd == "run" {
		buildRun = fl.String("build-run", "", "the home repository's run whose artifact adp-dist holds the build to test")
	}
	if err := fl.Parse(args[1:]); err != nil || fl.NArg() > 0 {
		return usage()
	}
	var checks []remote.Check
	if cmd != "sweep" {
		if *commit == "" || *checkRuns == "" || (buildRun != nil && *buildRun == "") {
			return usage()
		}
		var err error
		if checks, err = remote.ParseChecks(*checkRuns); err != nil {
			fmt.Fprintln(os.Stderr, "adp-remote:", err)
			return 2
		}
	} else if *commit != "" || *checkRuns != "" {
		return usage()
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cfg, problems := remote.LoadConfig(os.Getenv)
	r := &remote.Run{
		API:    &remote.API{BaseURL: cfg.APIURL, HTTP: &http.Client{Transport: transport()}},
		Config: cfg, Cmd: remote.Exec{Log: os.Stdout}, Commit: *commit, Checks: checks, Dir: ".", Log: os.Stdout,
		Completed: completedFile(),
	}
	if buildRun != nil {
		r.BuildRun = *buildRun
	}
	if len(problems) > 0 {
		o := remote.Infra("the runner's configuration (cmd/adp-remote/README.md, Configuration):\n%s", strings.Join(problems, "\n"))
		fmt.Fprintln(os.Stderr, "adp-remote: infrastructure failure:", o.What)
		// The checks can be completed only if the dispatch App's
		// configuration is sound; Complete logs it if they can't.
		r.CompleteAll(ctx, o)
		return 1
	}

	if cmd == "sweep" {
		if err := r.Sweep(ctx); err != nil {
			fmt.Fprintln(os.Stderr, "adp-remote sweep:", err)
			return 1
		}
		return 0
	}
	if cmd == "finish" {
		if err := r.Finish(ctx); err != nil {
			fmt.Fprintln(os.Stderr, "adp-remote finish:", err)
			return 1
		}
		return 0
	}
	if o := r.Do(ctx); o.Kind != remote.Passed {
		fmt.Fprintf(os.Stderr, "adp-remote run: %s\n", o.What)
		return 1
	}
	return 0
}
