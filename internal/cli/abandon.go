package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/spf13/cobra"

	"github.com/smoyerx/adp"
	"github.com/smoyerx/adp/internal/grammar"
	"github.com/smoyerx/adp/internal/model"
	"github.com/smoyerx/adp/internal/plan"
)

func newAbandon(src model.Source, w model.Writer, asJSON *bool) *cobra.Command {
	var apply bool
	var closing []int
	cmd := &cobra.Command{
		Use:   "abandon <N> [--apply --close <N>[,<N>…]]",
		Short: "Plan, or make, the closes of work that won't be finished",
		Long: `adp abandon prints its write plan and writes nothing. Given an open change ticket, the
write plan closes each of its open slice tickets, then the change ticket, as not planned,
followed by the change's closing comment. Given an open slice or quickfix ticket, it
closes that ticket as not planned; for a slice ticket it warns that the slices it blocks
will look unblocked, and that the spec and design may promise more than will be
delivered. It lists the merged PRs that name each ticket, which stay merged, and the
ADRs named for a change or quickfix ticket, which stay accepted. An open PR, on any
base, naming a ticket it would close stops it: no writes. It decides from kinds and PRs,
not status, so only a finding that leaves a kind unsure gives no writes. A closed issue
or an issue outside ADP gives no writes, with a report and its hint.

With --apply, it makes the closes a human confirmed:
  adp abandon <N> --apply --close <N>[,<N>…]
naming every issue the write plan closes, the change ticket included. It works the write
plan out again and makes the closes only if they are still exactly its closes; otherwise
it writes nothing and says why.

Run it inside a clone of the repository. <N> may have a leading #.`,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 {
				return errors.New("adp abandon takes one issue number")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			n, ok := grammar.ParseIssueNumber(args[0])
			if !ok {
				return fmt.Errorf("%q isn't an issue number", args[0])
			}
			switch {
			case !apply && len(closing) > 0:
				return errors.New("--close goes only with --apply")
			case !apply:
				p, adrs, _, err := abandonPlan(cmd.Context(), src, n)
				if err != nil {
					return err
				}
				if *asJSON {
					if err := writeJSON(cmd.OutOrStdout(), envelope{Version: adp.Version(), Command: "abandon", Result: abandonPlanJSON(p, adrs)}); err != nil {
						return err
					}
				} else {
					planText(cmd.OutOrStdout(), p)
					abandonText(cmd.OutOrStdout(), p)
				}
				return nil
			case len(closing) == 0:
				return errors.New("--apply needs the writes to make: --close with every issue the write plan closes")
			}

			var named []plan.Write
			for _, c := range closing {
				named = append(named, plan.Write{Op: plan.OpClose, Issue: c, Reason: model.CloseNotPlanned})
			}
			made, err := applyAbandon(cmd.Context(), src, w, n, named)
			if err != nil {
				return err
			}
			if *asJSON {
				if err := writeJSON(cmd.OutOrStdout(), envelope{Version: adp.Version(), Command: "abandon", Result: madeJSON(made)}); err != nil {
					return err
				}
			} else {
				madeText(cmd.OutOrStdout(), made)
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.BoolVar(&apply, "apply", false, "make the named closes, if they are still exactly the write plan's")
	f.IntSliceVar(&closing, "close", nil, "with --apply: close these issues as not planned, the change ticket included")
	return cmd
}

// abandonPlan reads what adp list <N> reads and works out the write plan.
// It also returns the ADRs the write plan lists.
func abandonPlan(ctx context.Context, src model.Source, n int) (plan.WritePlan, []adr, *model.Facts, error) {
	facts, adrs, err := readIssue(ctx, src, n)
	if err != nil {
		return plan.WritePlan{}, nil, nil, err
	}
	var names []string
	for _, a := range adrs {
		names = append(names, a.Name)
	}
	p := plan.Abandon(facts, n, names)
	listed := []adr{}
	for _, a := range adrs {
		if slices.Contains(p.ADRs, a.Name) {
			listed = append(listed, a)
		}
	}
	return p, listed, facts, nil
}

// applyAbandon works the write plan out again, checks the named closes
// against it, and makes them, with the change's closing comment.
func applyAbandon(ctx context.Context, src model.Source, w model.Writer, n int, named []plan.Write) ([]plan.Write, error) {
	p, _, facts, err := abandonPlan(ctx, src, n)
	if err != nil {
		return nil, err
	}
	writes, refusals := plan.CheckAbandon(p, named)
	if len(refusals) > 0 {
		return nil, &plan.WritePlanChangedError{Refusals: refusals}
	}
	return plan.Apply(ctx, w, facts.Repo, plan.Order(writes))
}

// abandonPlanJSON is adp abandon's write plan: planJSON's, with its
// warnings, stops, merged PRs and ADRs (abandon.yaml).
func abandonPlanJSON(p plan.WritePlan, adrs []adr) map[string]any {
	out := planJSON(p)
	out["warnings"] = warningsJSON(p.Warnings)
	stops := []map[string]any{}
	for _, s := range p.Stops {
		stops = append(stops, map[string]any{"issue": s.Issue, "prs": s.PRs, "code": s.Code, "message": s.Message, "hint": s.Hint()})
	}
	merged := []map[string]any{}
	for _, m := range p.Merged {
		merged = append(merged, map[string]any{"issue": m.Issue, "state": m.State, "prs": m.PRs})
	}
	out["stops"], out["merged"], out["adrs"] = stops, merged, adrsJSON(adrs)
	return out
}

// abandonText writes the stops, the merged PRs, the ADRs and the closing
// comment.
func abandonText(out io.Writer, p plan.WritePlan) {
	if len(p.Stops) > 0 {
		fmt.Fprintln(out, "stops:")
		for _, s := range p.Stops {
			fmt.Fprintf(out, "  stop %s: %s\n    hint: %s\n", s.Code, s.Message, s.Hint())
		}
	}
	if len(p.Merged) > 0 {
		fmt.Fprintln(out, "merged PRs, which stay merged:")
		for _, m := range p.Merged {
			fmt.Fprintf(out, "  #%d (%s): %s\n", m.Issue, m.State, prsOrNone(m.PRs))
		}
	}
	if len(p.ADRs) > 0 {
		fmt.Fprintln(out, "ADRs, which stay accepted:")
		for _, a := range p.ADRs {
			fmt.Fprintf(out, "  %s\n", a)
		}
	}
	for _, w := range p.Writes {
		if w.Op == plan.OpComment {
			fmt.Fprintf(out, "closing comment on #%d:\n%s", w.Issue, indent(w.Body, "  "))
		}
	}
}

func prsOrNone(ns []int) string {
	if len(ns) == 0 {
		return "none"
	}
	s := ""
	for i, n := range ns {
		if i > 0 {
			s += ", "
		}
		s += fmt.Sprintf("#%d", n)
	}
	return s
}
