package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/smoyerx/adp"
	"github.com/smoyerx/adp/internal/grammar"
	"github.com/smoyerx/adp/internal/model"
	"github.com/smoyerx/adp/internal/plan"
	"github.com/smoyerx/adp/internal/rules"
)

func newQuickfix(src model.Source, w model.Writer, asJSON *bool) *cobra.Command {
	var adr, apply, create, adopt bool
	var title, bodyFile string
	cmd := &cobra.Command{
		Use:   "quickfix [<N>] [--adr] [--apply (--create --title <title> --body-file <file> | --adopt)]",
		Short: "Plan, or make, the write that takes work on the fast path as a quickfix ticket",
		Long: `adp quickfix prints its write plan and writes nothing. With no <N>, the write plan
creates an issue labeled adp:quickfix. Given an open issue outside ADP, it adds adp:quickfix
to it. Given an open quickfix ticket with a status, it has no writes, since that is already
the ticket; with --adr, only if no PR names it yet. Any other issue gives no writes, with a
report and its hint. When it takes an issue, it gives the issue's title and body.

With --apply, it makes the write a human confirmed:
  adp quickfix --apply --create --title <title> --body-file <file>
creates the issue with that title, the file's text as its body (- reads standard input),
and adp:quickfix, in one request.
  adp quickfix <N> --apply --adopt
works the write plan out again and adds adp:quickfix only if that is still its write;
otherwise it writes nothing and says why.

Run it inside a clone of the repository. <N> may have a leading #.`,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) > 1 {
				return errors.New("adp quickfix takes at most one issue number")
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
			flags := cmd.Flags()
			hasTitle, hasBody := flags.Changed("title"), flags.Changed("body-file")
			switch {
			case !apply && (create || adopt || hasTitle || hasBody):
				return errors.New("--create, --adopt, --title and --body-file go only with --apply")
			case !apply:
				p, err := quickfixPlan(cmd.Context(), src, n, adr)
				if err != nil {
					return err
				}
				if *asJSON {
					if err := writeJSON(cmd.OutOrStdout(), envelope{Version: adp.Version(), Command: "quickfix", Result: quickfixPlanJSON(p)}); err != nil {
						return err
					}
				} else {
					planText(cmd.OutOrStdout(), p)
				}
				return nil
			case create && adopt:
				return errors.New("--create and --adopt can't be used together")
			case !create && !adopt:
				return errors.New("--apply needs the write to make: --create or --adopt")
			case create && n != 0:
				return errors.New("--create takes no issue number; to take an existing issue, use --adopt")
			case adopt && n == 0:
				return errors.New("--adopt needs an issue number")
			case create && (strings.TrimSpace(title) == "" || !hasBody):
				return errors.New("--create needs --title and --body-file")
			case adopt && (hasTitle || hasBody):
				return errors.New("--title and --body-file go only with --create")
			}

			var named plan.Write
			if create {
				body, err := readBody(cmd.InOrStdin(), bodyFile)
				if err != nil {
					return err
				}
				named = plan.Write{Op: plan.OpCreate, Label: model.LabelQuickfix, Title: title, Body: body}
			} else {
				named = plan.Write{Op: plan.OpLabel, Issue: n, Label: model.LabelQuickfix}
			}
			made, err := applyQuickfix(cmd.Context(), src, w, n, adr, named)
			if err != nil {
				return err
			}
			if *asJSON {
				if err := writeJSON(cmd.OutOrStdout(), envelope{Version: adp.Version(), Command: "quickfix", Result: madeJSON(made)}); err != nil {
					return err
				}
			} else {
				madeText(cmd.OutOrStdout(), made)
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.BoolVar(&adr, "adr", false, "take a quickfix ticket only if no PR names it yet, to record one decision")
	f.BoolVar(&apply, "apply", false, "make the named write, if it still holds")
	f.BoolVar(&create, "create", false, "with --apply: create the quickfix ticket")
	f.BoolVar(&adopt, "adopt", false, "with --apply: add adp:quickfix to issue <N>")
	f.StringVar(&title, "title", "", "with --create: the new issue's title")
	f.StringVar(&bodyFile, "body-file", "", "with --create: a file holding the new issue's body, or - for standard input")
	return cmd
}

// quickfixPlanJSON is adp quickfix's write plan: planJSON's, with the
// issue's text (quickfix.yaml).
func quickfixPlanJSON(p plan.WritePlan) map[string]any {
	out := planJSON(p)
	issueTextJSON(out, p.Text)
	return out
}

// readBody reads a body from a file, or from stdin when path is "-".
func readBody(stdin io.Reader, path string) (string, error) {
	var data []byte
	var err error
	if path == "-" {
		data, err = io.ReadAll(stdin)
	} else {
		data, err = os.ReadFile(path)
	}
	if err != nil {
		return "", fmt.Errorf("reading the body: %w", err)
	}
	return string(data), nil
}

// quickfixPlan reads what adp list <N> reads and works out the write plan.
// With no issue, it reads only the repository, for its commit.
func quickfixPlan(ctx context.Context, src model.Source, n int, adr bool) (plan.WritePlan, error) {
	if n == 0 {
		if err := src.RequireClone(ctx); err != nil {
			return plan.WritePlan{}, err
		}
		repo, err := src.Repo(ctx)
		if err != nil {
			return plan.WritePlan{}, err
		}
		return plan.Quickfix(&model.Facts{Repo: repo}, 0, adr), nil
	}
	facts, _, err := readIssue(ctx, src, n)
	if err != nil {
		return plan.WritePlan{}, err
	}
	return plan.Quickfix(facts, n, adr), nil
}

// applyQuickfix works the write plan out again, checks the named write
// against it, and makes it.
func applyQuickfix(ctx context.Context, src model.Source, w model.Writer, n int, adr bool, named plan.Write) ([]plan.Write, error) {
	p, err := quickfixPlan(ctx, src, n, adr)
	if err != nil {
		return nil, err
	}
	if refusals := plan.CheckQuickfix(p, []plan.Write{named}); len(refusals) > 0 {
		return nil, &plan.WritePlanChangedError{Refusals: refusals}
	}
	repo, err := src.Repo(ctx)
	if err != nil {
		return nil, err
	}
	return plan.Apply(ctx, w, repo, []plan.Write{named})
}

// writeJSONValue is a write object (common.yaml, shapes: write).
func writeJSONValue(w plan.Write) map[string]any {
	var issue any
	if w.Issue != 0 {
		issue = w.Issue
	}
	out := map[string]any{"op": string(w.Op), "issue": issue}
	if w.Label != "" {
		out["label"] = w.Label
	}
	if w.Op == plan.OpClose {
		merged := w.MergedPRs
		if merged == nil {
			merged = []int{}
		}
		out["reason"], out["change"], out["merged_prs"] = strings.ToLower(string(w.Reason)), w.Change, merged
	}
	if w.Op == plan.OpComment {
		out["body"] = w.Body
	}
	if w.Op == plan.OpCreate && w.Slice != "" {
		out["parent"], out["slice"], out["title"], out["body"] = w.Parent, w.Slice, w.Title, w.Body
	}
	if w.Op == plan.OpBlock {
		var blocker any
		if w.Blocker != 0 {
			blocker = w.Blocker
		}
		out["slice"], out["blocker"], out["blocker_slice"] = w.Slice, blocker, w.BlockerSlice
	}
	return out
}

func writesJSON(ws []plan.Write) []map[string]any {
	out := []map[string]any{}
	for _, w := range ws {
		out = append(out, writeJSONValue(w))
	}
	return out
}

// planJSON is a write plan's result. A change's status has no blockers.
func planJSON(p plan.WritePlan) map[string]any {
	var target any
	unblocked := false
	if t := p.Target; t != nil {
		unblocked = t.Kind.Name == rules.KindChange
		target = map[string]any{"number": t.Number, "kind": string(t.Kind.Name), "state": t.State,
			"status": statusJSON(t.Status, unblocked)}
	}
	reports := []map[string]any{}
	for _, r := range p.Reports {
		var issue any = r.Issue
		if r.Issue == 0 {
			issue = nil // adp adr given no issue
		}
		reports = append(reports, map[string]any{"issue": issue, "status": statusJSON(r.Status, unblocked && reportUnblocked(p, r)),
			"code": r.Code, "message": r.Message, "hint": r.Hint()})
	}
	return map[string]any{"target": target, "commit": p.Commit, "writes": writesJSON(p.Writes),
		"reports": reports, "findings": findingsJSON(p.Findings)}
}

func madeJSON(made []plan.Write) map[string]any {
	return map[string]any{"made": writesJSON(made)}
}

// planText is a write plan for people.
func planText(out io.Writer, p plan.WritePlan) {
	if t := p.Target; t == nil {
		fmt.Fprintln(out, "no issue given")
	} else {
		kind := map[rules.KindName]string{rules.KindChange: "change ticket", rules.KindSlice: "slice ticket",
			rules.KindQuickfix: "quickfix ticket", rules.KindOutside: "outside ADP", rules.KindNone: "no kind; it needs attention"}[t.Kind.Name]
		fmt.Fprintf(out, "#%d: %s, %s\n", t.Number, kind, t.State)
		if t.Status != nil {
			fmt.Fprintf(out, "status: %s\n", statusText(t.Status))
		}
	}
	fmt.Fprintf(out, "commit: %s\n", p.Commit)
	if len(p.Writes) == 0 {
		fmt.Fprintln(out, "writes: none")
	} else {
		fmt.Fprintln(out, "writes:")
		for _, w := range p.Writes {
			fmt.Fprintf(out, "  %s\n", w)
		}
	}
	if len(p.Reports) > 0 {
		fmt.Fprintln(out, "reports:")
		for _, r := range p.Reports {
			fmt.Fprintf(out, "  %s: %s\n    hint: %s\n", r.Code, r.Message, r.Hint())
		}
	}
	if len(p.Warnings) > 0 {
		fmt.Fprintln(out, "warnings:")
		for _, w := range p.Warnings {
			fmt.Fprintf(out, "  %s: %s\n", w.Code, w.Message)
		}
	}
	if c := p.Change; c != nil {
		fmt.Fprintf(out, "change: #%d %s (spec.md, design.md), %s: %s\n", c.Ticket, c.Folder, c.SliceID, c.SliceTitle)
	}
	if len(p.Findings) > 0 {
		fmt.Fprintln(out, "needs attention:")
		writeFindings(out, p.Findings, "  ")
	}
}

func madeText(out io.Writer, made []plan.Write) {
	fmt.Fprintln(out, "made:")
	for _, w := range made {
		fmt.Fprintf(out, "  %s\n", w)
	}
}
