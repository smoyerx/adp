// Command routing is ADP's routing benchmark: it compares which adp-* skill
// an agent picks for each prompt in prompts.json, in two versions of the
// skills, with Claude Code. Run it from tools/adp:
//
//	go run ./benchmarks/routing --before <ref> [--after <ref>] [--all] [--runs 3]
//	    [--max-turns 10] [--jobs 4] [--model <m>] [--out <dir>]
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

	"adp/internal/bundle"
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

	before := flag.String("before", "", "the git ref of the skills before the change (required), such as origin/main")
	after := flag.String("after", "", "the git ref of the skills after the change; the working tree when omitted")
	all := flag.Bool("all", false, "run every prompt, not only the affected skills' prompts")
	runs := flag.Int("runs", 3, "runs per prompt, in each version")
	maxTurns := flag.Int("max-turns", 10, "the agent's turn limit in each run")
	jobs := flag.Int("jobs", 4, "runs at once")
	model := flag.String("model", "", "the model to run; the harness's default when omitted")
	out := flag.String("out", "", "the directory to keep the run logs in; a new temporary directory when omitted")
	flag.Parse()
	if *before == "" || flag.NArg() > 0 || *runs < 1 || *maxTurns < 1 || *jobs < 1 {
		flag.Usage()
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, *before, *after, *all, Options{Runs: *runs, Jobs: *jobs, MaxTurns: *maxTurns, Model: *model, Progress: os.Stderr}, *out); err != nil {
		fmt.Fprintln(os.Stderr, "routing:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, beforeRef, afterRef string, all bool, opts Options, out string) error {
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	if st, err := os.Stat(filepath.Join(dir, "skills")); err != nil || !st.IsDir() {
		return fmt.Errorf("run it from the directory that holds skills/ (tools/adp)")
	}
	prompts, err := LoadPrompts(promptsJSON)
	if err != nil {
		return err
	}
	before, err := VersionAt(dir, "before", beforeRef)
	if err != nil {
		return err
	}
	after, err := VersionAt(dir, "after", afterRef)
	if err != nil {
		return err
	}
	if errs := CheckPrompts(prompts, skillUnion(before.Skills, after.Skills), false); len(errs) > 0 {
		return fmt.Errorf("prompts.json: %v", errs[0])
	}
	sel, ok, err := choosePrompts(prompts, before.Skills, after.Skills, all)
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
	fmt.Fprintf(os.Stderr, "Running %d prompts, %d times each in 2 versions: %d runs. Logs in %s\n",
		len(sel.Prompts), opts.Runs, len(sel.Prompts)*opts.Runs*2, out)
	c, err := compare(ctx, claudeAgent{out: out, exe: exe}, opts, before, after, sel)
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
