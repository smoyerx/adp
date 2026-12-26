// Command routing is ADP's routing benchmark: it compares which adp-* skill
// an agent picks for each prompt in prompts.json, in two versions of the
// skills, with Claude Code. Run it from the repository root:
//
//	go run ./benchmarks/routing --before <ref> [--after <ref>] [--all] [--runs 1]
//	    [--max-turns 4] [--jobs 4] [--model <m>] [--out <dir>]
//	    [--own-setup | --competitors <file>] [--after-only]
//
// It prints Markdown, ready to paste into a PR's body. README.md says how to
// run it and how to read its output. The same program, as "routing hook",
// is each run's PreToolUse hook.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"

	"github.com/smoyerx/adp/internal/bundle"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "hook" {
		fs := flag.NewFlagSet("hook", flag.ExitOnError)
		log := fs.String("log", "", "the file to append each call to (required)")
		_ = fs.Parse(os.Args[2:])
		if *log == "" {
			fmt.Fprintln(os.Stderr, "usage: routing hook --log <file>")
			os.Exit(2)
		}
		if err := runHook(os.Stdin, os.Stdout, *log); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	f, err := parseFlags(os.Args[1:])
	if err != nil {
		os.Exit(2) // the flag set has printed the error and the usage
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, f); err != nil {
		fmt.Fprintln(os.Stderr, "routing:", err)
		os.Exit(1)
	}
}

// flags are a comparison's command-line flags.
type flags struct {
	before, after string
	all           bool
	runs          int
	maxTurns      int
	jobs          int
	model         string
	out           string
	ownSetup      bool
	competitors   string
	afterOnly     bool
}

// parseFlags parses a comparison's flags. On an error, it has printed the
// error and the usage to stderr.
func parseFlags(args []string) (flags, error) {
	var f flags
	fs := flag.NewFlagSet("routing", flag.ContinueOnError)
	fs.StringVar(&f.before, "before", "", "the git ref of the skills before the change (required), such as origin/main")
	fs.StringVar(&f.after, "after", "", "the git ref of the skills after the change; the working tree when omitted")
	fs.BoolVar(&f.all, "all", false, "run every prompt, not only the affected skills' prompts")
	fs.IntVar(&f.runs, "runs", 1, "runs per prompt, in each version")
	fs.IntVar(&f.maxTurns, "max-turns", 4, "the agent's turn limit in each run")
	fs.IntVar(&f.jobs, "jobs", 4, "runs at once")
	fs.StringVar(&f.model, "model", "", "the model to run; the harness's default when omitted")
	fs.StringVar(&f.out, "out", "", "the directory to keep the run logs in; a new temporary directory when omitted")
	fs.BoolVar(&f.ownSetup, "own-setup", false, "run on your own setup: your own skills, plugins and connectors load")
	fs.StringVar(&f.competitors, "competitors", "", "a competing-set file: pinned skills to add to the default set")
	fs.BoolVar(&f.afterOnly, "after-only", false, "run only the after version, when the before rates are already known; --before still picks the prompts")
	if err := fs.Parse(args); err != nil {
		return flags{}, err
	}
	var err error
	switch {
	case f.before == "":
		err = fmt.Errorf("--before is required")
	case fs.NArg() > 0:
		err = fmt.Errorf("unexpected argument %q", fs.Arg(0))
	case f.runs < 1 || f.maxTurns < 1 || f.jobs < 1:
		err = fmt.Errorf("--runs, --max-turns and --jobs must be 1 or more")
	case f.ownSetup && f.competitors != "":
		err = fmt.Errorf("--own-setup and --competitors are different competing sets: give one")
	}
	if err != nil {
		fmt.Fprintln(fs.Output(), err)
		fs.Usage()
	}
	return f, err
}

func run(ctx context.Context, f flags) error {
	opts := Options{Runs: f.runs, Jobs: f.jobs, MaxTurns: f.maxTurns, Model: f.model, Progress: os.Stderr,
		Set: CompetingSet{Own: f.ownSetup}, AfterOnly: f.afterOnly}
	out := f.out
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	if st, err := os.Stat(filepath.Join(dir, "skills")); err != nil || !st.IsDir() {
		return fmt.Errorf("run it from the directory that holds skills/ (the repository root)")
	}
	if f.competitors != "" {
		data, err := os.ReadFile(f.competitors)
		if err != nil {
			return err
		}
		if opts.Set.Pinned, err = LoadCompetitors(data); err != nil {
			return err
		}
	}
	prompts, err := LoadPrompts(promptsJSON)
	if err != nil {
		return err
	}
	before, err := VersionAt(dir, "before", f.before)
	if err != nil {
		return err
	}
	after, err := VersionAt(dir, "after", f.after)
	if err != nil {
		return err
	}
	if errs := CheckPrompts(prompts, skillUnion(before.Skills, after.Skills), false); len(errs) > 0 {
		return fmt.Errorf("prompts.json: %v", errs[0])
	}
	sel, ok, err := choosePrompts(prompts, before.Skills, after.Skills, f.all)
	if err != nil {
		return err
	}
	if !ok {
		fmt.Println("No adp-* skill's description differs between the versions, so no skill is affected and nothing ran. Run with --all to run every prompt.")
		return nil
	}
	if _, err := exec.LookPath("claude"); err != nil {
		return fmt.Errorf("claude isn't on PATH: the runner runs Claude Code")
	}
	var competitors []bundle.Skill
	if set := opts.Set.Pinned; set != nil {
		cache, err := os.UserCacheDir()
		if err != nil {
			return err
		}
		cache = filepath.Join(cache, "adp-routing", "competitors")
		fmt.Fprintf(os.Stderr, "Fetching the competing set %s into %s\n", set.Name, cache)
		if competitors, err = FetchCompetitors(set, cache); err != nil {
			return err
		}
		if err := CheckClash(competitors, before.Skills, after.Skills); err != nil {
			return err
		}
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if out == "" {
		if out, err = os.MkdirTemp("", "adp-routing-"); err != nil {
			return err
		}
	} else if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	if out, err = filepath.Abs(out); err != nil {
		return err
	}
	config, err := claudeConfigDir()
	if err != nil {
		return err
	}
	fixtures := filepath.Join(os.TempDir(), "routing-fixtures")
	unlock, err := lockFixtures(fixtures)
	if err != nil {
		return err
	}
	defer unlock()
	// The harness keys its per-project state by the real path.
	if fixtures, err = filepath.EvalSymlinks(fixtures); err != nil {
		return err
	}
	versions := "2 versions"
	n := len(sel.Prompts) * opts.Runs * 2
	if opts.AfterOnly {
		versions, n = "the after version only", n/2
	}
	fmt.Fprintf(os.Stderr, "Running %d prompts, %d times each in %s: %d runs. Logs in %s\n",
		len(sel.Prompts), opts.Runs, versions, n, out)
	c, err := compare(ctx, claudeAgent{out: out, fixtures: fixtures, config: config, exe: exe, own: opts.Set.Own, competitors: competitors}, opts, before, after, sel)
	if err != nil {
		return err
	}
	fmt.Print(Markdown(c))
	return nil
}

// choosePrompts selects the prompts to run. Unless all, it selects the
// affected skills' prompts, and ok is false when no skill is affected.
func choosePrompts(prompts []Prompt, before, after []bundle.Skill, all bool) (Selection, bool, error) {
	if all {
		return Select(prompts, nil, true), true, nil
	}
	affected, err := Affected(before, after)
	if err != nil {
		return Selection{}, false, err
	}
	if len(affected) == 0 {
		return Selection{}, false, nil
	}
	return Select(prompts, affected, false), true, nil
}

func skillUnion(a, b []bundle.Skill) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range append(append([]bundle.Skill{}, a...), b...) {
		if !seen[s.Name] {
			seen[s.Name] = true
			out = append(out, s.Name)
		}
	}
	return out
}
