// Command adp-remote runs the remote tier (#51's design, adp-remote). The
// runner repository's adp-runner.yml starts it, from ADP's subtree in a
// checkout of the commit under test:
//
//	adp-remote run --commit <sha> --check-runs live=<id>,contract=<id>
//	adp-remote finish --commit <sha> --check-runs live=<id>,contract=<id>
//
// run creates the run's throwaway repository, sets it up, builds adp, runs
// the suites, completes their checks on the home repository and deletes the
// repository. finish, the job's last step whatever happened, deletes the
// repository if it remains and completes any check run left open.
// README.md has the one-time setup and the configuration.
package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"adp/internal/remote"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func usage() int {
	fmt.Fprintln(os.Stderr, "usage: adp-remote run|finish --commit <sha> --check-runs <suite>=<id>[,...]")
	return 2
}

func run(args []string) int {
	if len(args) == 0 || (args[0] != "run" && args[0] != "finish") {
		return usage()
	}
	cmd := args[0]
	fl := flag.NewFlagSet(cmd, flag.ContinueOnError)
	commit := fl.String("commit", "", "the commit under test")
	checkRuns := fl.String("check-runs", "", "each suite and its check run's id, such as live=12,contract=13")
	if err := fl.Parse(args[1:]); err != nil || *commit == "" || *checkRuns == "" {
		return usage()
	}
	checks, err := remote.ParseChecks(*checkRuns)
	if err != nil {
		fmt.Fprintln(os.Stderr, "adp-remote:", err)
		return 2
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cfg, problems := remote.LoadConfig(os.Getenv)
	r := &remote.Run{
		API:    &remote.API{BaseURL: cfg.APIURL, HTTP: &http.Client{Timeout: 2 * time.Minute}},
		Config: cfg, Cmd: remote.Exec{Log: os.Stdout}, Commit: *commit, Checks: checks, Dir: ".", Log: os.Stdout,
	}
	if len(problems) > 0 {
		o := remote.Infra("the runner's configuration (cmd/adp-remote/README.md, Configuration):\n%s", strings.Join(problems, "\n"))
		fmt.Fprintln(os.Stderr, "adp-remote: infrastructure failure:", o.What)
		// The checks can be completed only if the dispatch App's
		// configuration is sound; Complete logs it if they can't.
		r.CompleteAll(ctx, o)
		return 1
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
