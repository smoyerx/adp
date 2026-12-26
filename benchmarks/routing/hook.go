package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
)

// readTools are the read-only tools a run lets through. Blocking an agent's
// first look around would change what it does next.
var readTools = []string{"Read", "Glob", "Grep"}

// Call is one tool call, as the hook logs it.
type Call struct {
	Tool  string          `json:"tool_name"`
	Input json.RawMessage `json:"tool_input"`
}

func (c Call) isRead() bool { return slices.Contains(readTools, c.Tool) }

// runHook is the PreToolUse hook: it reads one call from stdin, appends it
// to the log at logPath, and answers on stdout. A read is allowed. Any other
// call is denied with "continue": false, so it never executes and the agent
// stops at once, whatever the developer's own settings allow.
func runHook(stdin io.Reader, stdout io.Writer, logPath string) error {
	var call Call
	if err := json.NewDecoder(stdin).Decode(&call); err != nil {
		return fmt.Errorf("hook: reading the call: %w", err)
	}
	if call.Tool == "" {
		return fmt.Errorf("hook: the call has no tool_name")
	}
	if len(call.Input) == 0 {
		call.Input = json.RawMessage("null")
	}
	line, err := json.Marshal(call)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(logPath, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(append(line, '\n')); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	answer := map[string]any{
		"hookSpecificOutput": map[string]any{
			"hookEventName":      "PreToolUse",
			"permissionDecision": "allow",
		},
	}
	if !call.isRead() {
		answer = map[string]any{
			"continue":   false,
			"stopReason": "The routing benchmark stops the run at its first call that isn't a read.",
			"hookSpecificOutput": map[string]any{
				"hookEventName":            "PreToolUse",
				"permissionDecision":       "deny",
				"permissionDecisionReason": "Blocked by the routing benchmark: only Read, Glob and Grep run.",
			},
		}
	}
	return json.NewEncoder(stdout).Encode(answer)
}
