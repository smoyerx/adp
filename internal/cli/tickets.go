package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/smoyerx/adp"
	"github.com/smoyerx/adp/internal/grammar"
	"github.com/smoyerx/adp/internal/model"
	"github.com/smoyerx/adp/internal/plan"
	"github.com/smoyerx/adp/internal/rules"
)

func newTickets(src model.Source, w model.Writer, asJSON *bool) *cobra.Command {
	var apply bool
	var create string
	cmd := &cobra.Command{
		Use:   "tickets <N> [--apply --create S<n>[,S<n>…]]",
		Short: "Plan, or make, the slice tickets a change's merged design needs",
		Long: `adp tickets prints its write plan and writes nothing. Given an open change ticket whose
design has merged, it creates a slice ticket for each slice that isn't dropped and has no
ticket yet: a sub-issue of the change ticket from the start, titled with the slice's title,
with the slice ticket body, and a native blocked-by dependency for each of its blockers
that isn't dropped. Blockers' tickets are created first. It lists the slices that already
have tickets, and the dropped slices. It never edits an existing ticket. Any other input
gives a report and its hint: a change that is Specifying or Designing, a closed issue, a
slice ticket, or a quickfix ticket or an issue outside ADP. A finding that takes the
change's status away gives only the findings.

With --apply, it makes the writes a human confirmed:
  adp tickets <N> --apply --create S3,S4
works the write plan out again and makes its writes only if the slices named are exactly
the slices it creates tickets for; otherwise it writes nothing and says why.

Run it inside a clone of the repository. <N> may have a leading #.`,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 {
				return errors.New("adp tickets takes one issue number")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			n, ok := grammar.ParseIssueNumber(args[0])
			if !ok {
				return fmt.Errorf("%q isn't an issue number", args[0])
			}
			hasCreate := cmd.Flags().Changed("create")
			switch {
			case !apply && hasCreate:
				return errors.New("--create goes only with --apply")
			case !apply:
				p, err := ticketsPlan(cmd.Context(), src, n)
				if err != nil {
					return err
				}
				if *asJSON {
					if err := writeJSON(cmd.OutOrStdout(), envelope{Version: adp.Version(), Command: "tickets", Result: ticketsPlanJSON(p)}); err != nil {
						return err
					}
				} else {
					ticketsText(cmd.OutOrStdout(), p)
				}
				return nil
			case !hasCreate:
				return errors.New("--apply needs the slices to create tickets for: --create S<n>[,S<n>…]")
			}
			named, err := parseSlices(create)
			if err != nil {
				return err
			}
			made, err := applyTickets(cmd.Context(), src, w, n, named)
			if err != nil {
				return err
			}
			if *asJSON {
				if err := writeJSON(cmd.OutOrStdout(), envelope{Version: adp.Version(), Command: "tickets", Result: madeJSON(made)}); err != nil {
					return err
				}
			} else {
				madeText(cmd.OutOrStdout(), made)
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.BoolVar(&apply, "apply", false, "make the write plan's writes, if the slices named are still exactly its creates")
	f.StringVar(&create, "create", "", "with --apply: the slices to create tickets for, comma-separated, such as S3,S4")
	return cmd
}

// parseSlices parses --create's slice ids, each once.
func parseSlices(value string) ([]string, error) {
	var out []string
	for _, part := range strings.Split(value, ",") {
		part = strings.TrimSpace(part)
		id, ok := grammar.ParseSliceID(part)
		if !ok {
			return nil, fmt.Errorf("--create: %q isn't a slice id, such as S3", part)
		}
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out, nil
}

// ticketsPlan reads what adp list <N> reads and works out the write plan.
// Only when it creates a ticket does it read GitHub's render of design.md,
// at the same commit, and work the write plan out again with its anchors.
func ticketsPlan(ctx context.Context, src model.Source, n int) (plan.WritePlan, error) {
	facts, _, err := readIssue(ctx, src, n)
	if err != nil {
		return plan.WritePlan{}, err
	}
	p := plan.Tickets(facts, n)
	if !slices.ContainsFunc(p.Writes, func(w plan.Write) bool { return w.Op == plan.OpCreate }) {
		return p, nil
	}
	anchors, err := src.Render(ctx, facts.Repo, rules.DesignPath(facts.Paths, n))
	if err != nil {
		facts.Render = &model.Render{Err: err.Error()}
	} else {
		facts.Render = &model.Render{Anchors: anchors}
	}
	return plan.Tickets(facts, n), nil
}

// applyTickets works the write plan out again, checks the slices named
// against it, and makes its writes in its own order.
func applyTickets(ctx context.Context, src model.Source, w model.Writer, n int, named []string) ([]plan.Write, error) {
	p, err := ticketsPlan(ctx, src, n)
	if err != nil {
		return nil, err
	}
	if refusals := plan.CheckTickets(p, named); len(refusals) > 0 {
		return nil, &plan.WritePlanChangedError{Refusals: refusals}
	}
	repo, err := src.Repo(ctx)
	if err != nil {
		return nil, err
	}
	return plan.Apply(ctx, w, repo, p.Writes)
}

// ticketsPlanJSON is adp tickets' write plan: planJSON's, with its warnings
// and its evidence, existing and dropped, both null when it doesn't take
// the input (tickets.yaml).
func ticketsPlanJSON(p plan.WritePlan) map[string]any {
	out := planJSON(p)
	out["warnings"] = warningsJSON(p.Warnings)
	out["existing"], out["dropped"] = nil, nil
	if ev := p.Tickets; ev != nil {
		existing := []map[string]any{}
		for _, e := range ev.Existing {
			existing = append(existing, map[string]any{"slice": e.ID, "ticket": e.Ticket})
		}
		out["existing"], out["dropped"] = existing, ev.Dropped
	}
	return out
}

// ticketsText is the write plan for people: each new ticket with its title
// and body, then the slices with tickets and the dropped slices.
func ticketsText(w io.Writer, p plan.WritePlan) {
	planText(w, p)
	ev := p.Tickets
	if ev == nil {
		return
	}
	for _, wr := range p.Writes {
		if wr.Op != plan.OpCreate {
			continue
		}
		fmt.Fprintf(w, "%s's ticket:\n  title: %s\n  body:\n", wr.Slice, wr.Title)
		for _, line := range strings.Split(wr.Body, "\n") {
			fmt.Fprintln(w, strings.TrimRight("    "+line, " "))
		}
	}
	var existing []string
	for _, e := range ev.Existing {
		existing = append(existing, fmt.Sprintf("%s #%d", e.ID, e.Ticket))
	}
	fmt.Fprintf(w, "slices with tickets: %s\n", orNone(existing))
	fmt.Fprintf(w, "dropped slices: %s\n", orNone(ev.Dropped))
}

func orNone(s []string) string {
	if len(s) == 0 {
		return "none"
	}
	return strings.Join(s, ", ")
}
