package main

import (
	"context"
	"strings"
	"testing"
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
