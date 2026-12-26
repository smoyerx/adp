package main

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestRB13Rates(t *testing.T) {
	// Two of three runs correct before, three of three after.
	agent := recordedAgent{t, func(s RunSpec) string {
		if s.Version.Label == "before" && s.Run == 2 {
			return "bash-gh-close"
		}
		return "skill-closeout"
	}}
	c, err := compare(context.Background(), agent, Options{Runs: 3, Jobs: 4, MaxTurns: 10},
		testVersion("before"), testVersion("after"), Selection{Prompts: []Prompt{base}, Total: 1, All: true})
	if err != nil {
		t.Fatal(err)
	}
	md := Markdown(c)
	if want := "| Must fire | 2/3 | 3/3 |"; !strings.Contains(md, want) {
		t.Errorf("output lacks %q:\n%s", want, md)
	}
	if n := strings.Count(md, "| Before | Must fire |"); n != 1 {
		t.Errorf("%d misrouted runs listed under before, want 1:\n%s", n, md)
	}
	if strings.Contains(md, "\n| After |") {
		t.Errorf("a run listed as misrouted under after:\n%s", md)
	}
}

func TestRunOrderAlternates(t *testing.T) {
	var order []string
	agent := recordedAgent{t, func(s RunSpec) string {
		order = append(order, s.Version.Label)
		return "skill-closeout"
	}}
	_, err := compare(context.Background(), agent, Options{Runs: 2, Jobs: 1, MaxTurns: 10},
		testVersion("before"), testVersion("after"), Selection{Prompts: []Prompt{base, quiet}, Total: 2, All: true})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(order, " "); got != "before after before after before after before after" {
		t.Errorf("order %q, want the versions alternating", got)
	}
}

func TestRB14RanOn(t *testing.T) {
	before, after := testVersion("before"), testVersion("after")
	before.Desc, after.Desc = "`origin/main` (9d37a37543dd)", "the working tree (00bb88d9f29c, with uncommitted changes)"
	c, err := compare(context.Background(), recordedAgent{t, func(RunSpec) string { return "skill-closeout" }},
		Options{Runs: 3, Jobs: 4, MaxTurns: 7}, before, after,
		Selection{Prompts: []Prompt{base, quiet}, Total: 16, Affected: []string{"adp-closeout", "adp-pr"}})
	if err != nil {
		t.Fatal(err)
	}
	md := Markdown(c)
	for _, want := range []string{
		"- **Harness:** Claude Code 2.1.336",
		"- **Model:** claude-opus-5-5",
		"- **Competing set:** default, `--setting-sources project` and `--strict-mcp-config`; 5 skills loaded before, 5 after",
		"- **Versions:** before `origin/main` (9d37a37543dd), after the working tree (00bb88d9f29c, with uncommitted changes)",
		"- **Prompts:** the affected skills adp-closeout and adp-pr, and the whole must-stay-quiet group: 2 of 16",
		"- **Runs per prompt:** 3; turn limit 7",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("output lacks %q:\n%s", want, md)
		}
	}
}

func TestMixedModelsStop(t *testing.T) {
	agent := recordedAgent{t, func(s RunSpec) string {
		if s.Version.Label == "after" {
			return "other-model"
		}
		return "skill-closeout"
	}}
	_, err := compare(context.Background(), agent, Options{Runs: 1, Jobs: 1, MaxTurns: 10},
		testVersion("before"), testVersion("after"), Selection{Prompts: []Prompt{base}, Total: 1, All: true})
	if err == nil || !strings.Contains(err.Error(), "claude-sonnet-5-5") {
		t.Fatalf("error %v, want the comparison stopped on mixed models", err)
	}
}

func TestOutputLayout(t *testing.T) {
	agent := recordedAgent{t, func(s RunSpec) string {
		if s.Prompt.Group == mustStayQuiet {
			return "bash-git-status"
		}
		return "skill-closeout"
	}}
	c, err := compare(context.Background(), agent, Options{Runs: 1, Jobs: 1, MaxTurns: 10},
		testVersion("before"), testVersion("after"), Selection{Prompts: []Prompt{base, quiet}, Total: 2, All: true})
	if err != nil {
		t.Fatal(err)
	}
	md := Markdown(c)
	for _, want := range []string{
		"### Routing benchmark\n\n| Group | Before | After |\n|---|---|---|\n",
		"| Near-miss | — | — |",
		"| Must stay quiet | 1/1 | 1/1 |",
		"#### Misrouted runs\n\nNone.",
		"- **Prompts:** all: 2 of 2",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("output lacks %q:\n%s", want, md)
		}
	}
}

func TestRB15UsageLimitStops(t *testing.T) {
	// One job, so the runs go in order: before p1, after p1, before p2,
	// after p2. The second run hits the usage limit.
	var started int
	agent := recordedAgent{t, func(s RunSpec) string {
		started++
		if s.Version.Label == "after" && s.Index == 0 {
			return "usage-limit"
		}
		return "skill-closeout"
	}}
	c, err := compare(context.Background(), agent, Options{Runs: 1, Jobs: 1, MaxTurns: 4},
		testVersion("before"), testVersion("after"), Selection{Prompts: []Prompt{base, quiet}, Total: 2, All: true})
	if err == nil {
		t.Fatalf("no error, want the comparison stopped at the usage limit; output:\n%s", Markdown(c))
	}
	if !strings.Contains(err.Error(), "usage limit") || !strings.Contains(err.Error(), "1 of 4 runs finished") {
		t.Errorf("error %q, want it to name the usage limit and 1 of 4 runs finished", err)
	}
	if started != 2 {
		t.Errorf("%d runs started, want none after the run at the limit", started)
	}
}

func TestLimitWarningScores(t *testing.T) {
	r, _ := compareOne(t, base, "limit-warning-closeout")
	if r.Choice.Skill != "adp-closeout" || !r.Correct {
		t.Errorf("choice %v, correct %t; want adp-closeout, correct", r.Choice, r.Correct)
	}
}

// slotAgent checks that every run under way has its own slot, from 1 to jobs.
type slotAgent struct {
	recordedAgent
	jobs   int
	mu     *sync.Mutex
	active map[int]bool
	used   map[int]bool
	errs   *[]string
}

func (a slotAgent) Run(ctx context.Context, spec RunSpec) (Recorded, error) {
	a.mu.Lock()
	if spec.Slot < 1 || spec.Slot > a.jobs {
		*a.errs = append(*a.errs, fmt.Sprintf("slot %d, want 1 to %d", spec.Slot, a.jobs))
	}
	if a.active[spec.Slot] {
		*a.errs = append(*a.errs, fmt.Sprintf("slot %d used by two runs at once", spec.Slot))
	}
	a.active[spec.Slot], a.used[spec.Slot] = true, true
	a.mu.Unlock()
	time.Sleep(5 * time.Millisecond)
	a.mu.Lock()
	a.active[spec.Slot] = false
	a.mu.Unlock()
	return a.recordedAgent.Run(ctx, spec)
}

func TestRunsGetTheirOwnSlot(t *testing.T) {
	var errs []string
	agent := slotAgent{recordedAgent: recordedAgent{t, func(RunSpec) string { return "skill-closeout" }},
		jobs: 3, mu: &sync.Mutex{}, active: map[int]bool{}, used: map[int]bool{}, errs: &errs}
	_, err := compare(context.Background(), agent, Options{Runs: 4, Jobs: 3, MaxTurns: 10},
		testVersion("before"), testVersion("after"), Selection{Prompts: []Prompt{base, quiet}, Total: 2, All: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range errs {
		t.Error(e)
	}
	if len(agent.used) != 3 {
		t.Errorf("slots used %v, want 1 to 3", agent.used)
	}
}

func TestAfterOnlyRunsOnlyAfter(t *testing.T) {
	var order []string
	agent := recordedAgent{t, func(s RunSpec) string {
		order = append(order, s.Version.Label)
		if s.Index == 0 && s.Run == 1 {
			return "bash-gh-close"
		}
		return "skill-closeout"
	}}
	before, after := testVersion("before"), testVersion("after")
	before.Desc = "`origin/main` (9d37a37543dd)"
	c, err := compare(context.Background(), agent, Options{Runs: 2, Jobs: 1, MaxTurns: 4, AfterOnly: true},
		before, after, Selection{Prompts: []Prompt{base, quiet}, Total: 2, All: true})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(order, " "); got != "after after after after" {
		t.Errorf("order %q, want only the after version", got)
	}
	md := Markdown(c)
	for _, want := range []string{
		"| Must fire | — | 1/2 |",
		"| After | Must fire |",
		"; 5 skills loaded after\n",
		"- **Versions:** before `origin/main` (9d37a37543dd), not run; after after\n",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("output lacks %q:\n%s", want, md)
		}
	}
	if strings.Contains(md, "\n| Before |") {
		t.Errorf("a run listed under before:\n%s", md)
	}
}
