package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"sync"

	"github.com/smoyerx/adp/internal/bundle"
)

// Version is one version of the adp-* skills in a comparison.
type Version struct {
	Label  string // "before" or "after"
	Desc   string // what it was built from, for "Ran on"
	Skills []bundle.Skill
}

// Options are a comparison's settings.
type Options struct {
	Runs     int    // runs per prompt, in each version
	Jobs     int    // runs at once
	MaxTurns int    // the agent's turn limit
	Model    string // the model, or "" for the harness's default
	Set      CompetingSet
	Progress io.Writer
	// AfterOnly runs only the after version, for when the before rates
	// are already known. The before version still picks the prompts.
	AfterOnly bool
}

// Selection is the prompts a comparison runs.
type Selection struct {
	Prompts  []Prompt
	Total    int      // the prompts in the whole set
	Affected []string // the affected skills, unless All
	All      bool
}

// RunSpec is one run: one prompt, once, in one version.
type RunSpec struct {
	Version  *Version
	Prompt   Prompt
	Index    int // the prompt's index in the selection
	Run      int // 1 to Options.Runs
	Slot     int // the job slot that runs it, 1 to Options.Jobs: no two runs under way share one
	MaxTurns int
	Model    string
}

// Agent runs one prompt in one version of the skills. The real one is
// claudeAgent; tests replay recorded runs.
type Agent interface {
	Run(ctx context.Context, spec RunSpec) (Recorded, error)
}

// Result is one scored run.
type Result struct {
	Spec    RunSpec
	Choice  Choice
	Correct bool
	Info    RunInfo
}

// Comparison is a finished comparison.
type Comparison struct {
	Before, After *Version
	Selection     Selection
	Options       Options
	Results       []Result // in run order
	Harness       string
	Model         string
}

// compare runs each selected prompt opts.Runs times in each version, with
// the two versions' runs alternating, or in the after version only with
// opts.AfterOnly, opts.Jobs at once, and scores each
// run. It stops if the runs report different models or harness versions.
// When a run hits the harness's usage limit, it starts no more runs, waits
// for those under way, and scores nothing.
func compare(ctx context.Context, agent Agent, opts Options, before, after *Version, sel Selection) (*Comparison, error) {
	versions := []*Version{before, after}
	if opts.AfterOnly {
		versions = versions[1:]
	}
	var specs []RunSpec
	for run := 1; run <= opts.Runs; run++ {
		for i, p := range sel.Prompts {
			for _, v := range versions {
				specs = append(specs, RunSpec{Version: v, Prompt: p, Index: i, Run: run, MaxTurns: opts.MaxTurns, Model: opts.Model})
			}
		}
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	results := make([]Result, len(specs))
	todo := make(chan int)
	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		firstErr error
		done     int
		finished int // runs scored
		limited  bool
	)
	stop := make(chan struct{}) // closed when a run hits the usage limit
	jobs := max(opts.Jobs, 1)
	for slot := 1; slot <= jobs; slot++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range todo {
				select {
				case <-stop: // handed out as the limit was hit
					continue
				default:
				}
				spec := specs[i]
				spec.Slot = slot
				r, err := runOne(ctx, agent, spec)
				mu.Lock()
				switch {
				case errors.Is(err, errUsageLimit):
					if !limited {
						limited = true
						close(stop)
					}
				case err != nil && firstErr == nil:
					firstErr = fmt.Errorf("%s, run %d of %q: %w", spec.Version.Label, spec.Run, spec.Prompt.Query, err)
					cancel()
				case err == nil:
					finished++
				}
				results[i] = r
				done++
				if opts.Progress != nil && err == nil {
					fmt.Fprintf(opts.Progress, "[%d/%d] %s run %d: %q -> %s\n", done, len(specs), spec.Version.Label, spec.Run, spec.Prompt.Query, r.Choice)
				}
				mu.Unlock()
			}
		}()
	}
feed:
	for i := range specs {
		select {
		case todo <- i:
		case <-ctx.Done():
			break feed
		case <-stop:
			break feed
		}
	}
	close(todo)
	wg.Wait()
	if limited {
		return nil, fmt.Errorf("a run hit the harness's usage limit, so the comparison stopped with %d of %d runs finished, and nothing is scored; run it again once the limit resets", finished, len(specs))
	}
	if firstErr != nil {
		return nil, firstErr
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	c := &Comparison{Before: before, After: after, Selection: sel, Options: opts, Results: results}
	models, harnesses := map[string]bool{}, map[string]bool{}
	for _, r := range results {
		models[r.Info.Model] = true
		harnesses[r.Info.Harness] = true
	}
	if len(models) > 1 {
		return nil, fmt.Errorf("the runs report different models, %s, so their rates don't compare; run the comparison again", keys(models))
	}
	if len(harnesses) > 1 {
		return nil, fmt.Errorf("the runs report different Claude Code versions, %s, so their rates don't compare; run the comparison again", keys(harnesses))
	}
	for m := range models {
		c.Model = m
	}
	for h := range harnesses {
		c.Harness = h
	}
	return c, nil
}

func runOne(ctx context.Context, agent Agent, spec RunSpec) (Result, error) {
	rec, err := agent.Run(ctx, spec)
	if err != nil {
		return Result{}, err
	}
	choice, info, correct, err := Score(spec.Prompt, rec)
	if err != nil {
		return Result{}, err
	}
	return Result{Spec: spec, Choice: choice, Correct: correct, Info: info}, nil
}

func keys(m map[string]bool) string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return strings.Join(out, ", ")
}
