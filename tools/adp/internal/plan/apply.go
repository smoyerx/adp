package plan

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"adp/internal/model"
)

// opOrder is the fixed order of an apply run's writes (#32's design, Write
// commands): creates, then labels, then assignments, then closes of slice
// and quickfix tickets, then the change ticket's close, then its comment.
var opOrder = map[Op]int{OpCreate: 0, OpLabel: 1, OpAssign: 2, OpClose: 3, OpComment: 5}

func rank(w Write) int {
	if w.Op == OpClose && w.Change {
		return 4
	}
	return opOrder[w.Op]
}

// Order sorts writes into the fixed order, by issue number within an op.
func Order(writes []Write) []Write {
	out := append([]Write(nil), writes...)
	sort.SliceStable(out, func(i, j int) bool {
		if rank(out[i]) != rank(out[j]) {
			return rank(out[i]) < rank(out[j])
		}
		return out[i].Issue < out[j].Issue
	})
	return out
}

// Apply makes writes one at a time, in the fixed order, and returns them as
// made, a create with its new issue's number. The first failure stops the
// run with a *WriteFailedError; no write is retried.
func Apply(ctx context.Context, w model.Writer, repo model.Repo, writes []Write) ([]Write, error) {
	ordered := Order(writes)
	made := make([]bool, len(ordered))
	for i, wr := range ordered {
		var err error
		switch wr.Op {
		case OpCreate:
			ordered[i].Issue, err = w.CreateIssue(ctx, repo, wr.Title, wr.Body, wr.Label)
		case OpLabel:
			err = w.AddLabel(ctx, repo, wr.Issue, wr.Label)
		case OpAssign:
			err = w.Assign(ctx, repo, wr.Issue)
		case OpClose:
			err = w.Close(ctx, repo, wr.Issue, wr.Reason)
		case OpComment:
			err = w.Comment(ctx, repo, wr.Issue, wr.Body)
		default:
			err = fmt.Errorf("unknown write %q", wr.Op)
		}
		if err != nil {
			return nil, &WriteFailedError{Writes: ordered, Made: made, Err: err}
		}
		made[i] = true
	}
	return ordered, nil
}

// WritePlanChangedError is an apply run's refusal: a named write no longer
// holds, or isn't one the command makes. Nothing was written.
type WritePlanChangedError struct {
	Refusals []Refusal
}

func (e *WritePlanChangedError) Error() string {
	var b strings.Builder
	b.WriteString("the write plan changed, so nothing was written:")
	for _, r := range e.Refusals {
		fmt.Fprintf(&b, "\n  %s: %s", r.Write, r.Reason)
	}
	return b.String()
}

// WriteFailedError is a write that failed partway through an apply run:
// each write in order, whether it was made, and the failure.
type WriteFailedError struct {
	Writes []Write
	Made   []bool
	Err    error
}

func (e *WriteFailedError) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "a write failed, so the run stopped: %v", e.Err)
	for i, w := range e.Writes {
		state := "not made"
		if e.Made[i] {
			state = "made"
		}
		fmt.Fprintf(&b, "\n  %s: %s", w, state)
	}
	b.WriteString("\nRun the write plan again to see what's left.")
	return b.String()
}

func (e *WriteFailedError) Unwrap() error { return e.Err }
