package cli

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/smoyerx/adp"
	"github.com/smoyerx/adp/internal/grammar"
	"github.com/smoyerx/adp/internal/model"
	"github.com/smoyerx/adp/internal/plan"
)

func newDesign(src model.Source, asJSON *bool) *cobra.Command {
	return &cobra.Command{
		Use:   "design <N>",
		Short: "Check that a change is ready for its design, and say where its spec is",
		Long: `adp design prints its write plan, which never has writes: it makes the design skill's
input decision. Given an open change ticket that is Designing, it takes it, and gives the
change folder and its spec.md, to read at the commit it gives. It warns when an open PR
names the ticket, such as an earlier design PR. Any other input gives a report and its
hint: a change that is Specifying, or whose design has merged, a slice ticket, a quickfix
ticket or an issue outside ADP, or a closed issue. A finding that takes the change's
status away gives only the findings.

adp design has no --apply. Run it inside a clone of the repository. <N> may have a
leading #.`,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 {
				return errors.New("adp design takes one issue number")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			n, ok := grammar.ParseIssueNumber(args[0])
			if !ok {
				return fmt.Errorf("%q isn't an issue number", args[0])
			}
			p, err := designPlan(cmd.Context(), src, n)
			if err != nil {
				return err
			}
			if *asJSON {
				if err := writeJSON(cmd.OutOrStdout(), envelope{Version: adp.Version(), Command: "design", Result: designPlanJSON(p)}); err != nil {
					return err
				}
			} else {
				designText(cmd.OutOrStdout(), p)
			}
			return nil
		},
	}
}

// designPlan reads what adp list <N> reads and works out the write plan.
func designPlan(ctx context.Context, src model.Source, n int) (plan.WritePlan, error) {
	facts, _, err := readIssue(ctx, src, n)
	if err != nil {
		return plan.WritePlan{}, err
	}
	return plan.Design(facts, n), nil
}

// designPlanJSON is adp design's write plan: planJSON's, with its warnings
// and its evidence, folder and spec, both null when it doesn't take the
// input (design.yaml).
func designPlanJSON(p plan.WritePlan) map[string]any {
	out := planJSON(p)
	out["warnings"] = warningsJSON(p.Warnings)
	out["folder"], out["spec"] = nil, nil
	if ev := p.Design; ev != nil {
		out["folder"], out["spec"] = ev.Folder, ev.Spec
	}
	return out
}

// designText is the write plan for people, with its evidence.
func designText(w io.Writer, p plan.WritePlan) {
	planText(w, p)
	if ev := p.Design; ev != nil {
		fmt.Fprintf(w, "change folder: %s\nspec: %s\n", ev.Folder, ev.Spec)
	}
}
