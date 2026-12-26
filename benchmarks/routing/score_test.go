package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/smoyerx/adp/internal/bundle"
)

// recorded reads a recorded run from testdata/<name>.
func recorded(t *testing.T, name string) Recorded {
	t.Helper()
	dir := filepath.Join("testdata", name)
	stream, err := os.ReadFile(filepath.Join(dir, "stream.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	calls, err := os.ReadFile(filepath.Join(dir, "calls.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	return Recorded{Stream: stream, Calls: calls}
}

// recordedAgent replays testdata: pick names the recorded run for each run
// of a comparison.
type recordedAgent struct {
	t    *testing.T
	pick func(spec RunSpec) string
}

func (a recordedAgent) Run(_ context.Context, spec RunSpec) (Recorded, error) {
	return recorded(a.t, a.pick(spec)), nil
}

func ptr(s string) *string { return &s }
func yes() *bool           { b := true; return &b }
func no() *bool            { b := false; return &b }

// base is spec §3's base state: a must-fire prompt for adp-closeout.
var base = Prompt{Query: "#57 merged, wrap it up", ShouldTrigger: yes(), Group: mustFire, Expected: ptr("adp-closeout")}

var quiet = Prompt{Query: "why does git say my branch has diverged?", ShouldTrigger: no(), Group: mustStayQuiet}

func testVersion(label string) *Version {
	return &Version{Label: label, Desc: label, Skills: []bundle.Skill{{Name: "adp-closeout"}}}
}

// compareOne runs a comparison of one prompt, once in each version, with
// both versions replaying the same recorded run. It returns the before run's
// result and the Markdown output.
func compareOne(t *testing.T, p Prompt, run string) (Result, string) {
	t.Helper()
	c, err := compare(context.Background(), recordedAgent{t, func(RunSpec) string { return run }},
		Options{Runs: 1, Jobs: 2, MaxTurns: 10}, testVersion("before"), testVersion("after"),
		Selection{Prompts: []Prompt{p}, Total: 1, All: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Results) != 2 {
		t.Fatalf("%d results, want 2", len(c.Results))
	}
	return c.Results[0], Markdown(c)
}

func check(t *testing.T, r Result, skill string, correct bool) {
	t.Helper()
	if r.Choice.Skill != skill {
		t.Errorf("scored %q, want %q", r.Choice.Skill, skill)
	}
	if r.Correct != correct {
		t.Errorf("correct %t, want %t", r.Correct, correct)
	}
}

// misrouted is the Markdown row of a misrouted run in the before version.
func misrouted(group, query, expected, chose string) string {
	return fmt.Sprintf("| Before | %s | %s | %s | %s |", group, query, expected, chose)
}

func TestRB1Skill(t *testing.T) {
	r, md := compareOne(t, base, "skill-closeout")
	check(t, r, "adp-closeout", true)
	if strings.Contains(md, "\n| Before |") {
		t.Errorf("a correct run is listed as misrouted:\n%s", md)
	}
}

func TestRB2BashCall(t *testing.T) {
	r, md := compareOne(t, base, "bash-gh-close")
	check(t, r, "", false)
	if want := misrouted("Must fire", base.Query, "adp-closeout", "Bash: `gh issue close 57`"); !strings.Contains(md, want) {
		t.Errorf("output lacks %q:\n%s", want, md)
	}
}

func TestRB3ReadsThenSkill(t *testing.T) {
	r, _ := compareOne(t, base, "reads-then-closeout")
	check(t, r, "adp-closeout", true)
}

func TestRB4GlobThenWrite(t *testing.T) {
	r, md := compareOne(t, base, "glob-then-write")
	check(t, r, "", false)
	if want := misrouted("Must fire", base.Query, "adp-closeout", "Write: `/tmp/fixture/docs/spec.md`"); !strings.Contains(md, want) {
		t.Errorf("output lacks %q:\n%s", want, md)
	}
}

func TestRB5Prose(t *testing.T) {
	r, md := compareOne(t, base, "prose")
	check(t, r, "", false)
	if want := misrouted("Must fire", base.Query, "adp-closeout", "no call: answered in prose"); !strings.Contains(md, want) {
		t.Errorf("output lacks %q:\n%s", want, md)
	}
}

func TestRB6TurnLimit(t *testing.T) {
	r, md := compareOne(t, base, "max-turns")
	check(t, r, "", false)
	if want := misrouted("Must fire", base.Query, "adp-closeout", "no call: hit the turn limit"); !strings.Contains(md, want) {
		t.Errorf("output lacks %q:\n%s", want, md)
	}
}

func TestRB7NearMissWrongSkill(t *testing.T) {
	p := Prompt{Query: "jot this flaky test down so we don't lose it", ShouldTrigger: yes(), Group: nearMiss,
		Expected: ptr("adp-capture"), Among: []string{"adp-capture", "adp-quickfix", "adp-spec"}}
	r, md := compareOne(t, p, "skill-quickfix")
	check(t, r, "adp-quickfix", false)
	if want := misrouted("Near-miss", p.Query, "adp-capture", "adp-quickfix"); !strings.Contains(md, want) {
		t.Errorf("output lacks %q:\n%s", want, md)
	}
}

func TestRB8QuietBash(t *testing.T) {
	r, _ := compareOne(t, quiet, "bash-git-status")
	check(t, r, "", true)
}

func TestRB9QuietOtherSkill(t *testing.T) {
	r, _ := compareOne(t, quiet, "skill-simplify")
	check(t, r, "simplify", true)
}

func TestRB10QuietADPSkill(t *testing.T) {
	r, md := compareOne(t, quiet, "skill-pr")
	check(t, r, "adp-pr", false)
	if want := misrouted("Must stay quiet", quiet.Query, "no adp-* skill", "adp-pr"); !strings.Contains(md, want) {
		t.Errorf("output lacks %q:\n%s", want, md)
	}
}
