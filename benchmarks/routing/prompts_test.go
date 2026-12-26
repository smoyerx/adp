package main

import (
	"os"
	"strings"
	"testing"
)

// skillNames lists the adp-* skills in tools/adp/skills.
func skillNames(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir("../../skills")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	return names
}

// TestPromptsFormat checks prompts.json's format. It checks only the format,
// and that every adp-* skill has must-fire prompts, never a result.
func TestPromptsFormat(t *testing.T) {
	prompts, err := LoadPrompts(promptsJSON)
	if err != nil {
		t.Fatal(err)
	}
	for _, err := range CheckPrompts(prompts, skillNames(t), true) {
		t.Error(err)
	}
}

func TestPromptsFormatRules(t *testing.T) {
	skills := []string{"adp-capture", "adp-quickfix", "adp-spec"}
	cases := []struct {
		name, json, want string
	}{
		{"unknown field", `[{"query":"q","should_trigger":true,"group":"must-fire","expected":"adp-spec","extra":1}]`, "unknown field"},
		{"no query", `[{"query":"","should_trigger":true,"group":"must-fire","expected":"adp-spec"}]`, "query"},
		{"duplicate query", `[{"query":"q","should_trigger":true,"group":"must-fire","expected":"adp-spec"},{"query":"q","should_trigger":true,"group":"must-fire","expected":"adp-spec"}]`, "more than once"},
		{"bad group", `[{"query":"q","should_trigger":true,"group":"maybe","expected":"adp-spec"}]`, "group"},
		{"no should_trigger", `[{"query":"q","group":"must-fire","expected":"adp-spec"}]`, "should_trigger"},
		{"should_trigger on quiet", `[{"query":"q","should_trigger":true,"group":"must-stay-quiet","expected":null}]`, "should_trigger"},
		{"no expected on must-fire", `[{"query":"q","should_trigger":true,"group":"must-fire","expected":null}]`, "expected"},
		{"expected on quiet", `[{"query":"q","should_trigger":false,"group":"must-stay-quiet","expected":"adp-spec"}]`, "expected"},
		{"unknown skill", `[{"query":"q","should_trigger":true,"group":"must-fire","expected":"adp-nope"}]`, "adp-nope"},
		{"among on must-fire", `[{"query":"q","should_trigger":true,"group":"must-fire","expected":"adp-spec","among":["adp-spec","adp-capture"]}]`, "among"},
		{"no among on near-miss", `[{"query":"q","should_trigger":true,"group":"near-miss","expected":"adp-spec"}]`, "among"},
		{"among without expected", `[{"query":"q","should_trigger":true,"group":"near-miss","expected":"adp-spec","among":["adp-capture","adp-quickfix"]}]`, "among"},
		{"among of one", `[{"query":"q","should_trigger":true,"group":"near-miss","expected":"adp-spec","among":["adp-spec"]}]`, "among"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			prompts, err := LoadPrompts([]byte(c.json))
			if err != nil {
				if !strings.Contains(err.Error(), c.want) {
					t.Fatalf("error %q, want it to mention %q", err, c.want)
				}
				return
			}
			errs := CheckPrompts(prompts, skills, false)
			if len(errs) == 0 {
				t.Fatalf("no error, want one mentioning %q", c.want)
			}
			if !strings.Contains(errs[0].Error(), c.want) {
				t.Fatalf("error %q, want it to mention %q", errs[0], c.want)
			}
		})
	}
}

func TestPromptsCoverEverySkill(t *testing.T) {
	prompts, err := LoadPrompts([]byte(`[{"query":"q","should_trigger":true,"group":"must-fire","expected":"adp-spec"}]`))
	if err != nil {
		t.Fatal(err)
	}
	errs := CheckPrompts(prompts, []string{"adp-spec", "adp-capture"}, true)
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), "adp-capture has no must-fire prompts") {
		t.Fatalf("errors %v, want adp-capture without must-fire prompts", errs)
	}
}
