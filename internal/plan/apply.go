package plan

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/smoyerx/adp/internal/model"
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

// Apply makes writes one at a time, in the order given, and returns them as
// made, a create with its new issue's number. Callers that have no order of
// their own sort their writes with Order first. Once a slice's ticket is
// made, each block write's Issue or Blocker for that slice is filled in
// with its number. The first failure stops the run with a
// *WriteFailedError; no write is retried.
func Apply(ctx context.Context, w model.Writer, repo model.Repo, writes []Write) ([]Write, error) {
	ordered := append([]Write(nil), writes...)
	made := make([]bool, len(ordered))
	for i, wr := range ordered {
		var err error
		switch wr.Op {
		case OpCreate:
			ordered[i].Issue, err = w.CreateIssue(ctx, repo, model.NewIssue{Title: wr.Title, Body: wr.Body, Label: wr.Label, Parent: wr.Parent})
		case OpLabel:
			err = w.AddLabel(ctx, repo, wr.Issue, wr.Label)
		case OpAssign:
			err = w.Assign(ctx, repo, wr.Issue)
		case OpClose:
			err = w.Close(ctx, repo, wr.Issue, wr.Reason)
		case OpComment:
			err = w.Comment(ctx, repo, wr.Issue, wr.Body)
		case OpBlock:
			err = w.AddBlockedBy(ctx, repo, wr.Issue, wr.Blocker)
		default:
			err = fmt.Errorf("unknown write %q", wr.Op)
		}
		if err != nil {
			return nil, &WriteFailedError{Writes: ordered, Made: made, Err: err}
		}
		made[i] = true
		if wr.Op == OpCreate && wr.Slice != "" {
			for j := i + 1; j < len(ordered); j++ {
				if b := &ordered[j]; b.Op == OpBlock {
					if b.Slice == wr.Slice {
						b.Issue = ordered[i].Issue
					}
					if b.BlockerSlice == wr.Slice {
						b.Blocker = ordered[i].Issue
					}
				}
			}
		}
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
	var byHand []string
	for i, w := range e.Writes {
		state := "not made"
		if e.Made[i] {
			state = "made"
		}
		fmt.Fprintf(&b, "\n  %s: %s", w, state)
		if e.ByHand(i) {
			byHand = append(byHand, fmt.Sprintf("#%d is blocked by #%d", w.Issue, w.Blocker))
		}
	}
	b.WriteString("\nRun the write plan again to see what's left.")
	if len(byHand) > 0 {
		b.WriteString(" A re-run never edits a ticket it already made, so add these blocked-by dependencies by hand: " + strings.Join(byHand, "; ") + ".")
	}
	return b.String()
}

// ByHand reports whether write i is a blocked-by dependency that wasn't
// made on a ticket that was: no re-run makes it, since adp tickets never
// edits an existing ticket, so a person adds it (#54's spec §2.8).
func (e *WriteFailedError) ByHand(i int) bool {
	w := e.Writes[i]
	return w.Op == OpBlock && !e.Made[i] && w.Issue != 0 && w.Blocker != 0
}

func (e *WriteFailedError) Unwrap() error { return e.Err }
