package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/smoyerx/adp"
	"github.com/smoyerx/adp/internal/grammar"
	"github.com/smoyerx/adp/internal/model"
	"github.com/smoyerx/adp/internal/plan"
)

func newImplement(src model.Source, w model.Writer, asJSON *bool) *cobra.Command {
	var apply, assign, label bool
	cmd := &cobra.Command{
		Use:   "implement <N> [--apply --assign [--label]]",
		Short: "Plan, or make, the writes that take a ticket for the current user to build",
		Long: `adp implement prints its write plan and writes nothing. Given an open slice ticket
that isn't Blocked, or an open quickfix ticket, with a status, the write plan assigns the
current user to it, unless they already are. Given an open issue outside ADP, it also adds
adp:quickfix. It warns when the ticket is assigned to someone else, or an open PR names it.
A change ticket, a Blocked slice ticket or a closed issue gives no writes, with a report
and its hint. For a slice ticket, it gives the change's folder, spec and design, and the
slice, to read at the commit it gives. When it takes the issue, it gives the issue's title
and body.

With --apply, it makes the writes a human confirmed:
  adp implement <N> --apply --assign [--label]
works the write plan out again and makes the writes only if they are still exactly its
writes, --label naming the adp:quickfix label; otherwise it writes nothing and says why.

Run it inside a clone of the repository. <N> may have a leading #.`,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 {
				return errors.New("adp implement takes one issue number")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			n, ok := grammar.ParseIssueNumber(args[0])
			if !ok {
				return fmt.Errorf("%q isn't an issue number", args[0])
			}
			switch {
			case !apply && (assign || label):
				return errors.New("--assign and --label go only with --apply")
			case !apply:
				p, err := implementPlan(cmd.Context(), src, n)
				if err != nil {
					return err
				}
				if *asJSON {
					if err := writeJSON(cmd.OutOrStdout(), envelope{Version: adp.Version(), Command: "implement", Result: implementPlanJSON(p)}); err != nil {
						return err
					}
				} else {
					planText(cmd.OutOrStdout(), p)
				}
				return nil
			case !assign && !label:
				return errors.New("--apply needs the writes to make: --assign, and --label when the write plan adds adp:quickfix")
			case label && !assign:
				return errors.New("--label goes with --assign")
			}

			var named []plan.Write
			if label {
				named = append(named, plan.Write{Op: plan.OpLabel, Issue: n, Label: model.LabelQuickfix})
			}
			named = append(named, plan.Write{Op: plan.OpAssign, Issue: n})
			made, err := applyImplement(cmd.Context(), src, w, n, named)
			if err != nil {
				return err
			}
			if *asJSON {
				if err := writeJSON(cmd.OutOrStdout(), envelope{Version: adp.Version(), Command: "implement", Result: madeJSON(made)}); err != nil {
					return err
				}
			} else {
				madeText(cmd.OutOrStdout(), made)
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.BoolVar(&apply, "apply", false, "make the named writes, if they are still exactly the write plan's")
	f.BoolVar(&assign, "assign", false, "with --apply: assign the current user to issue <N>")
	f.BoolVar(&label, "label", false, "with --apply and --assign: add adp:quickfix to issue <N>")
	return cmd
}

// implementPlan reads what adp list <N> reads, and the current user, and
// works out the write plan.
func implementPlan(ctx context.Context, src model.Source, n int) (plan.WritePlan, error) {
	facts, _, err := readIssue(ctx, src, n)
	if err != nil {
		return plan.WritePlan{}, err
	}
	if facts.Viewer, err = src.Viewer(ctx, facts.Repo); err != nil {
		return plan.WritePlan{}, err
	}
	return plan.Implement(facts, n), nil
}

// applyImplement works the write plan out again, checks the named writes
// against it, and makes them.
func applyImplement(ctx context.Context, src model.Source, w model.Writer, n int, named []plan.Write) ([]plan.Write, error) {
	p, err := implementPlan(ctx, src, n)
	if err != nil {
		return nil, err
	}
	if refusals := plan.CheckImplement(p, named); len(refusals) > 0 {
		return nil, &plan.WritePlanChangedError{Refusals: refusals}
	}
	repo, err := src.Repo(ctx)
	if err != nil {
		return nil, err
	}
	return plan.Apply(ctx, w, repo, plan.Order(named))
}

// implementPlanJSON is adp implement's write plan: planJSON's, with its
// warnings, change, and the issue's text (implement.yaml).
func implementPlanJSON(p plan.WritePlan) map[string]any {
	out := planJSON(p)
	out["warnings"] = warningsJSON(p.Warnings)
	var change any
	if c := p.Change; c != nil {
		change = map[string]any{"ticket": c.Ticket, "folder": c.Folder, "spec": c.Spec, "design": c.Design,
			"slice": map[string]any{"id": c.SliceID, "title": c.SliceTitle}}
	}
	out["change"] = change
	issueTextJSON(out, p.Text)
	return out
}

// issueTextJSON adds the issue's title and body to a write plan's result,
// each null when the input isn't taken (implement.yaml, quickfix.yaml).
func issueTextJSON(out map[string]any, text *plan.IssueText) {
	out["title"], out["body"] = nil, nil
	if text != nil {
		out["title"], out["body"] = text.Title, text.Body
	}
}

// warningsJSON is a write plan's warnings (common.yaml, shapes: warning).
func warningsJSON(ws []plan.Warning) []map[string]any {
	out := []map[string]any{}
	for _, w := range ws {
		assignees, prs := w.Assignees, w.PRs
		if assignees == nil {
			assignees = []string{}
		}
		if prs == nil {
			prs = []int{}
		}
		out = append(out, map[string]any{"code": w.Code, "message": w.Message, "hint": w.Hint(), "assignees": assignees, "prs": prs})
	}
	return out
}
