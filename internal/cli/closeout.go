package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/smoyerx/adp"
	"github.com/smoyerx/adp/internal/grammar"
	"github.com/smoyerx/adp/internal/model"
	"github.com/smoyerx/adp/internal/plan"
	"github.com/smoyerx/adp/internal/rules"
)

func newCloseout(src model.Source, w model.Writer, asJSON *bool) *cobra.Command {
	var apply, closeChange bool
	var closing []int
	cmd := &cobra.Command{
		Use:   "closeout <N> [--apply [--close <N>[,<N>…]] [--close-change]]",
		Short: "Plan, or make, the closes of finished tickets and changes",
		Long: `adp closeout prints its write plan and writes nothing. Given an open change ticket, the
write plan closes each of its slice tickets that is Ready to close, as completed, and,
if the change would then be Ready to close with something delivered, the change ticket
as completed, followed by its closing comment, with the spec's acceptance criteria as
evidence. It reports every other open slice ticket with its hint. Given an open
quickfix ticket, it closes it if it's Ready to close. A slice ticket, a closed issue or
an issue outside ADP gives no writes, with a report and its hint.

With --apply, it makes the closes a human confirmed:
  adp closeout <N> --apply --close <N>[,<N>…] [--close-change]
works the write plan out again and closes each named ticket only if the write plan still
closes it, and, with --close-change, the change ticket and its comment only if the change
would then be Ready to close; otherwise it writes nothing and says why. The named tickets
may be fewer than the write plan's.

Run it inside a clone of the repository. <N> may have a leading #.`,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 {
				return errors.New("adp closeout takes one issue number")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			n, ok := grammar.ParseIssueNumber(args[0])
			if !ok {
				return fmt.Errorf("%q isn't an issue number", args[0])
			}
			switch {
			case !apply && (len(closing) > 0 || closeChange):
				return errors.New("--close and --close-change go only with --apply")
			case !apply:
				p, _, err := closeoutPlan(cmd.Context(), src, n)
				if err != nil {
					return err
				}
				if *asJSON {
					if err := writeJSON(cmd.OutOrStdout(), envelope{Version: adp.Version(), Command: "closeout", Result: closeoutPlanJSON(p)}); err != nil {
						return err
					}
				} else {
					planText(cmd.OutOrStdout(), p)
					criteriaText(cmd.OutOrStdout(), p)
				}
				return nil
			case len(closing) == 0 && !closeChange:
				return errors.New("--apply needs the writes to make: --close with the tickets, or --close-change")
			}

			var named []plan.Write
			for _, c := range closing {
				named = append(named, plan.Write{Op: plan.OpClose, Issue: c, Reason: model.CloseCompleted})
			}
			if closeChange {
				named = append(named, plan.Write{Op: plan.OpClose, Issue: n, Reason: model.CloseCompleted, Change: true},
					plan.Write{Op: plan.OpComment, Issue: n})
			}
			made, err := applyCloseout(cmd.Context(), src, w, n, named)
			if err != nil {
				return err
			}
			if *asJSON {
				if err := writeJSON(cmd.OutOrStdout(), envelope{Version: adp.Version(), Command: "closeout", Result: madeJSON(made)}); err != nil {
					return err
				}
			} else {
				madeText(cmd.OutOrStdout(), made)
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.BoolVar(&apply, "apply", false, "make the named closes, if they still hold")
	f.IntSliceVar(&closing, "close", nil, "with --apply: close these slice or quickfix tickets as completed")
	f.BoolVar(&closeChange, "close-change", false, "with --apply: close change ticket <N> as completed, with its closing comment")
	return cmd
}

// closeoutPlan reads what adp list <N> reads, and the change's spec.md, and
// works out the write plan. It also returns the facts it read.
func closeoutPlan(ctx context.Context, src model.Source, n int) (plan.WritePlan, *model.Facts, error) {
	facts, adrs, err := readIssueWith(ctx, src, n, true)
	if err != nil {
		return plan.WritePlan{}, nil, err
	}
	var names []string
	for _, a := range adrs {
		names = append(names, a.Name)
	}
	return plan.Closeout(facts, n, names), facts, nil
}

// applyCloseout works the write plan out again, checks the named writes
// against it, and makes them.
func applyCloseout(ctx context.Context, src model.Source, w model.Writer, n int, named []plan.Write) ([]plan.Write, error) {
	p, facts, err := closeoutPlan(ctx, src, n)
	if err != nil {
		return nil, err
	}
	writes, refusals := plan.CheckCloseout(facts, p, named)
	if len(refusals) > 0 {
		return nil, &plan.WritePlanChangedError{Refusals: refusals}
	}
	return plan.Apply(ctx, w, facts.Repo, plan.Order(writes))
}

// closeoutPlanJSON is adp closeout's write plan: planJSON's, with its
// acceptance criteria (closeout.yaml).
func closeoutPlanJSON(p plan.WritePlan) map[string]any {
	out := planJSON(p)
	var criteria any
	if c := p.Criteria; c != nil {
		var text any
		if c.Found {
			text = c.Text
		}
		criteria = map[string]any{"path": c.Path, "found": c.Found, "text": text}
	}
	out["acceptance_criteria"] = criteria
	return out
}

// criteriaText writes the closing comment and the acceptance criteria, when
// the write plan closes the change.
func criteriaText(out io.Writer, p plan.WritePlan) {
	c := p.Criteria
	if c == nil {
		return
	}
	for _, w := range p.Writes {
		if w.Op == plan.OpComment {
			fmt.Fprintf(out, "closing comment on #%d:\n%s", w.Issue, indent(w.Body, "  "))
		}
	}
	if !c.Found {
		fmt.Fprintf(out, "acceptance criteria: %s has no Acceptance criteria section\n", c.Path)
		return
	}
	fmt.Fprintf(out, "acceptance criteria, from %s:\n%s", c.Path, indent(c.Text+"\n", "  "))
}

func indent(s, by string) string {
	lines := strings.SplitAfter(s, "\n")
	for i, l := range lines {
		if strings.TrimSpace(l) != "" {
			lines[i] = by + l
		}
	}
	return strings.Join(lines, "")
}

// The change status of a report on a change ticket has no blockers; any
// other report's status keeps them.
func reportUnblocked(p plan.WritePlan, r plan.Report) bool {
	return p.Target != nil && r.Issue == p.Target.Number && p.Target.Kind.Name == rules.KindChange
}
