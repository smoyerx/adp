package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// callHook runs hook mode on one call and returns its answer and the log.
func callHook(t *testing.T, call string) (map[string]any, string) {
	t.Helper()
	log := filepath.Join(t.TempDir(), "calls.jsonl")
	var out bytes.Buffer
	if err := runHook(strings.NewReader(call), &out, log); err != nil {
		t.Fatal(err)
	}
	var answer map[string]any
	if err := json.Unmarshal(out.Bytes(), &answer); err != nil {
		t.Fatalf("answer %q: %v", out.String(), err)
	}
	logged, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	return answer, string(logged)
}

func decision(answer map[string]any) string {
	out, _ := answer["hookSpecificOutput"].(map[string]any)
	d, _ := out["permissionDecision"].(string)
	return d
}

func hookCall(tool, input string) string {
	return `{"session_id":"s","hook_event_name":"PreToolUse","tool_name":"` + tool + `","tool_input":` + input + `,"tool_use_id":"t"}`
}

func TestRB11ReadsAllowed(t *testing.T) {
	for _, tool := range []string{"Read", "Glob", "Grep"} {
		answer, logged := callHook(t, hookCall(tool, `{"pattern":"x"}`))
		if d := decision(answer); d != "allow" {
			t.Errorf("%s: decision %q, want allow", tool, d)
		}
		if c, ok := answer["continue"]; ok && c != true {
			t.Errorf("%s: continue %v, want the run to go on", tool, c)
		}
		if want := `{"tool_name":"` + tool + `","tool_input":{"pattern":"x"}}` + "\n"; logged != want {
			t.Errorf("%s: logged %q, want %q", tool, logged, want)
		}
	}
}

func TestRB12OthersBlocked(t *testing.T) {
	calls := map[string]string{
		"Bash":                 `{"command":"gh issue close 57"}`,
		"Write":                `{"file_path":"/x/spec.md","content":"y"}`,
		"Edit":                 `{"file_path":"/x","old_string":"a","new_string":"b"}`,
		"Skill":                `{"skill":"adp-closeout","args":"57"}`,
		"mcp__github__comment": `{"body":"hi"}`,
	}
	for tool, input := range calls {
		answer, logged := callHook(t, hookCall(tool, input))
		if d := decision(answer); d != "deny" {
			t.Errorf("%s: decision %q, want deny", tool, d)
		}
		if answer["continue"] != false {
			t.Errorf("%s: continue %v, want false, so the agent stops", tool, answer["continue"])
		}
		if want := `{"tool_name":"` + tool + `","tool_input":` + input + "}\n"; logged != want {
			t.Errorf("%s: logged %q, want %q", tool, logged, want)
		}
	}
}

func TestHookAppends(t *testing.T) {
	log := filepath.Join(t.TempDir(), "calls.jsonl")
	for _, c := range []string{hookCall("Read", `{"file_path":"a"}`), hookCall("Bash", `{"command":"ls"}`)} {
		if err := runHook(strings.NewReader(c), &bytes.Buffer{}, log); err != nil {
			t.Fatal(err)
		}
	}
	data, _ := os.ReadFile(log)
	if n := strings.Count(string(data), "\n"); n != 2 {
		t.Fatalf("logged %d lines, want 2:\n%s", n, data)
	}
}
