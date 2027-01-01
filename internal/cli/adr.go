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

func newADR(src model.Source, asJSON *bool) *cobra.Command {
	return &cobra.Command{
		Use:   "adr [<N>]",
		Short: "Check the ticket an ADR is recorded for, and list the ADRs named for it",
		Long: `adp adr prints its write plan, which never has writes: it makes the adr skill's input
decision. Given an open change ticket, or an open quickfix ticket that no PR names, it
takes the ticket, and gives the ADRs already named for it in any devdocs/adr/ and, for a
change ticket, its change folder. Any other input gives a report and its hint: no issue
or an issue outside ADP, a slice ticket, a quickfix ticket a PR names, or a closed
issue. Findings are listed; only both labels on the issue stop it.

adp adr has no --apply. Run it inside a clone of the repository. <N> may have a leading #.`,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) > 1 {
				return errors.New("adp adr takes at most one issue number")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			n := 0
			if len(args) == 1 {
				var ok bool
				if n, ok = grammar.ParseIssueNumber(args[0]); !ok {
					return fmt.Errorf("%q isn't an issue number", args[0])
				}
			}
			p, adrs, err := adrPlan(cmd.Context(), src, n)
			if err != nil {
				return err
			}
			if *asJSON {
				if err := writeJSON(cmd.OutOrStdout(), envelope{Version: adp.Version(), Command: "adr", Result: adrPlanJSON(p, adrs)}); err != nil {
					return err
				}
			} else {
				adrText(cmd.OutOrStdout(), p, adrs)
			}
			return nil
		},
	}
}

// adrPlan reads what adp list <N> reads, or with no issue, only the
// repository, and works out the write plan. It also returns the ADRs the
// write plan names, with their frontmatter.
func adrPlan(ctx context.Context, src model.Source, n int) (plan.WritePlan, []adr, error) {
	if n == 0 {
		if err := src.RequireClone(ctx); err != nil {
			return plan.WritePlan{}, nil, err
		}
		repo, err := src.Repo(ctx)
		if err != nil {
			return plan.WritePlan{}, nil, err
		}
		return plan.ADR(&model.Facts{Repo: repo}, 0), nil, nil
	}
	facts, adrs, err := readIssue(ctx, src, n)
	if err != nil {
		return plan.WritePlan{}, nil, err
	}
	p := plan.ADR(facts, n)
	adrs = slices.DeleteFunc(adrs, func(a adr) bool { return !slices.Contains(p.ADRs, a.Name) })
	return p, adrs, nil
}

// adrPlanJSON is adp adr's write plan: planJSON's, with its evidence, adrs
// and folder, both null when it doesn't take the input (adr.yaml).
func adrPlanJSON(p plan.WritePlan, adrs []adr) map[string]any {
	out := planJSON(p)
	out["adrs"], out["folder"] = nil, nil
	if p.ADRs != nil {
		out["adrs"], out["folder"] = adrsJSON(adrs), folderJSON(p.Folder)
	}
	return out
}

// adrText is the write plan for people, with its evidence.
func adrText(w io.Writer, p plan.WritePlan, adrs []adr) {
	planText(w, p)
	if p.ADRs == nil {
		return
	}
	if p.Folder != "" {
		fmt.Fprintf(w, "change folder: %s\n", p.Folder)
	}
	if len(adrs) == 0 {
		fmt.Fprintln(w, "ADRs named for it: none")
		return
	}
	fmt.Fprintln(w, "ADRs named for it:")
	writeADRs(w, adrs, "  ")
}
