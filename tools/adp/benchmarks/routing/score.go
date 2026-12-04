package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// errUsageLimit is a run that hit the harness's usage limit: its answer is
// the limit's message, not the agent's, so it isn't scored.
var errUsageLimit = errors.New("the run hit the harness's usage limit")

// Recorded is what one run leaves: the agent's stream-json output and the
// hook's log of its tool calls.
type Recorded struct {
	Stream []byte
	Calls  []byte
}

// RunInfo is what a run ran on, from its stream's init event.
type RunInfo struct {
	Harness string // the harness's version
	Model   string
	Skills  int // the number of skills loaded
}

// Choice is the skill a run chose: the skill of its first call that isn't a
// read, or no skill, with the call it made instead, or why it ended without
// one.
type Choice struct {
	Skill string // "" for no skill
	Call  *Call  // the call, when it wasn't a Skill call
	Ended string // why the run ended, when it made no such call
}

func (c Choice) String() string {
	switch {
	case c.Skill != "":
		return c.Skill
	case c.Call != nil:
		return c.Call.Tool + ": " + code(c.Call.summary())
	default:
		return "no call: " + c.Ended
	}
}

// summary is the part of a call's input that shows what it does, such as a
// Bash command or a file's path.
func (c Call) summary() string {
	var in map[string]any
	_ = json.Unmarshal(c.Input, &in)
	for _, k := range []string{"command", "file_path", "path", "pattern", "url"} {
		if s, ok := in[k].(string); ok && s != "" {
			return s
		}
	}
	s := string(c.Input)
	if len(s) > 80 {
		s = s[:77] + "..."
	}
	return s
}

// code puts s in a Markdown code span, on one line.
func code(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if strings.Contains(s, "`") {
		return "`` " + s + " ``"
	}
	return "`" + s + "`"
}

// streamEvent is the part of a stream-json event that scoring reads.
type streamEvent struct {
	Type    string   `json:"type"`
	Subtype string   `json:"subtype"`
	Model   string   `json:"model"`
	Version string   `json:"claude_code_version"`
	Skills  []string `json:"skills"`
	// RateLimit is a rate_limit_event's info. Its status is "rejected" when
	// the run hit the usage limit; "allowed" or "allowed_warning" otherwise.
	RateLimit struct {
		Status string `json:"status"`
	} `json:"rate_limit_info"`
}

// Score scores one run of a prompt: its choice, what it ran on, and whether
// it's correct. A run is correct when its choice is the expected skill; for
// a must-stay-quiet prompt, when it chose no adp-* skill.
func Score(p Prompt, rec Recorded) (Choice, RunInfo, bool, error) {
	var info RunInfo
	var initSeen bool
	var result *streamEvent
	var limited bool
	if err := eachLine(rec.Stream, func(line []byte) error {
		var e streamEvent
		if err := json.Unmarshal(line, &e); err != nil {
			return fmt.Errorf("stream: %w", err)
		}
		switch {
		case e.Type == "system" && e.Subtype == "init" && !initSeen:
			initSeen = true
			info = RunInfo{Harness: e.Version, Model: e.Model, Skills: len(e.Skills)}
		case e.Type == "result":
			result = &e
		case e.Type == "rate_limit_event" && e.RateLimit.Status == "rejected":
			limited = true
		}
		return nil
	}); err != nil {
		return Choice{}, RunInfo{}, false, err
	}
	if limited {
		return Choice{}, RunInfo{}, false, errUsageLimit
	}
	if !initSeen {
		return Choice{}, RunInfo{}, false, fmt.Errorf("stream: no init event")
	}

	var choice Choice
	err := eachLine(rec.Calls, func(line []byte) error {
		if choice.Skill != "" || choice.Call != nil {
			return nil
		}
		var c Call
		if err := json.Unmarshal(line, &c); err != nil {
			return fmt.Errorf("calls: %w", err)
		}
		switch {
		case c.isRead():
		case c.Tool == "Skill":
			var in struct {
				Skill string `json:"skill"`
			}
			_ = json.Unmarshal(c.Input, &in)
			if in.Skill == "" {
				choice.Call = &c
			}
			choice.Skill = in.Skill
		default:
			choice.Call = &c
		}
		return nil
	})
	if err != nil {
		return Choice{}, RunInfo{}, false, err
	}
	if choice.Skill == "" && choice.Call == nil {
		switch {
		case result == nil:
			choice.Ended = "ended without a result"
		case result.Subtype == "error_max_turns":
			choice.Ended = "hit the turn limit"
		case result.Subtype == "success":
			choice.Ended = "answered in prose"
		default:
			choice.Ended = "ended with " + result.Subtype
		}
	}

	correct := choice.Skill == p.expected()
	if p.Group == mustStayQuiet {
		correct = !strings.HasPrefix(choice.Skill, "adp-")
	}
	return choice, info, correct, nil
}

// eachLine calls f on each non-empty line of data.
func eachLine(data []byte, f func([]byte) error) error {
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(nil, 64<<20)
	for sc.Scan() {
		if line := bytes.TrimSpace(sc.Bytes()); len(line) > 0 {
			if err := f(line); err != nil {
				return err
			}
		}
	}
	return sc.Err()
}
