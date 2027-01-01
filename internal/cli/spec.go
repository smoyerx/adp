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

func newSpec(src model.Source, w model.Writer, asJSON *bool) *cobra.Command {
	var apply, adopt bool
	var project string
	cmd := &cobra.Command{
		Use:   "spec [<N>] [--project-path <path>] [--apply --adopt]",
		Short: "Plan, or make, the write that takes an issue as a change ticket",
		Long: `adp spec prints its write plan and writes nothing. Given an open issue outside ADP, the
write plan adds adp:change to it. Given an open change ticket that is Specifying, it has
no writes, since that is already the ticket. With no <N>, or any other issue, it gives no
writes, with a report and its hint: a change whose spec has merged, a quickfix or slice
ticket, or a closed issue. When it takes the issue, it gives the change folder, whose name
comes from the issue's title.

--project-path <path> is the project the change belongs to: a directory on the default
branch, relative to the repository root, such as products/app1. The change folder goes in
<path>/devdocs/changes/. With no --project-path, or --project-path ., it's the root project, and
the folder goes in devdocs/changes/. Only a --project-path given, . included, warns devdocs-missing
when its devdocs/ doesn't exist yet.

With --apply, it makes the write a human confirmed:
  adp spec <N> --apply --adopt
works the write plan out again and adds adp:change only if that is still its write;
otherwise it writes nothing and says why. It gives the change folder's name.

Run it inside a clone of the repository. <N> may have a leading #.`,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) > 1 {
				return errors.New("adp spec takes at most one issue number")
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
			hasProject := flags.Changed("project-path")
			switch {
			case !apply && adopt:
				return errors.New("--adopt goes only with --apply")
			case !apply:
				p, err := specPlan(cmd.Context(), src, n, project, hasProject)
				if err != nil {
					return err
				}
				if *asJSON {
					if err := writeJSON(cmd.OutOrStdout(), envelope{Version: adp.Version(), Command: "spec", Result: specPlanJSON(p)}); err != nil {
						return err
					}
				} else {
					specText(cmd.OutOrStdout(), p)
				}
				return nil
			case hasProject:
				return errors.New("--project-path goes only without --apply: the ticket needs no project")
			case !adopt:
				return errors.New("--apply needs the write to make: --adopt")
			case n == 0:
				return errors.New("--adopt needs an issue number")
			}

			made, name, err := applySpec(cmd.Context(), src, w, n)
			if err != nil {
				return err
			}
			if *asJSON {
				out := madeJSON(made)
				out["folder_name"] = name
				if err := writeJSON(cmd.OutOrStdout(), envelope{Version: adp.Version(), Command: "spec", Result: out}); err != nil {
					return err
				}
			} else {
				madeText(cmd.OutOrStdout(), made)
				fmt.Fprintf(cmd.OutOrStdout(), "change folder: %s\n", name)
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&project, "project-path", "", "the change's project, a directory relative to the repository root; . or none for the root project")
	f.BoolVar(&apply, "apply", false, "make the named write, if it still holds")
	f.BoolVar(&adopt, "adopt", false, "with --apply: add adp:change to issue <N>")
	return cmd
}

// specPlan reads what adp list <N> reads and works out the write plan. With
// no issue, it reads only the repository, for its commit.
func specPlan(ctx context.Context, src model.Source, n int, project string, hasProject bool) (plan.WritePlan, error) {
	if n == 0 {
		if err := src.RequireClone(ctx); err != nil {
			return plan.WritePlan{}, err
		}
		repo, err := src.Repo(ctx)
		if err != nil {
			return plan.WritePlan{}, err
		}
		return plan.Spec(&model.Facts{Repo: repo}, 0, "", false), nil
	}
	facts, _, err := readIssue(ctx, src, n)
	if err != nil {
		return plan.WritePlan{}, err
	}
	project, err = plan.ProjectPath(facts.Paths, project)
	if err != nil {
		return plan.WritePlan{}, err
	}
	return plan.Spec(facts, n, plan.ProjectDevdocs(project), hasProject), nil
}

// applySpec works the write plan out again, checks that adding adp:change to
// issue n is still its write, and makes it. It also returns the change
// folder's name.
func applySpec(ctx context.Context, src model.Source, w model.Writer, n int) ([]plan.Write, string, error) {
	p, err := specPlan(ctx, src, n, "", false)
	if err != nil {
		return nil, "", err
	}
	named := []plan.Write{{Op: plan.OpLabel, Issue: n, Label: model.LabelChange}}
	if refusals := plan.CheckSpec(p, named); len(refusals) > 0 {
		return nil, "", &plan.WritePlanChangedError{Refusals: refusals}
	}
	repo, err := src.Repo(ctx)
	if err != nil {
		return nil, "", err
	}
	made, err := plan.Apply(ctx, w, repo, named)
	if err != nil {
		return nil, "", err
	}
	return made, plan.FolderName(n, p.Spec.Title), nil
}

// specPlanJSON is adp spec's write plan: planJSON's, with its warnings and
// evidence, each null when the input isn't taken (spec.yaml).
func specPlanJSON(p plan.WritePlan) map[string]any {
	out := planJSON(p)
	out["warnings"] = warningsJSON(p.Warnings)
	out["title"], out["body"], out["slug"], out["devdocs"], out["folder"] = nil, nil, nil, nil, nil
	if ev := p.Spec; ev != nil {
		out["title"], out["body"], out["slug"], out["devdocs"], out["folder"] = ev.Title, ev.Body, ev.Slug, ev.Devdocs, ev.Folder
	}
	return out
}

// specText is the write plan for people, with its evidence.
func specText(w io.Writer, p plan.WritePlan) {
	planText(w, p)
	if ev := p.Spec; ev != nil {
		fmt.Fprintf(w, "title: %s\nchange folder: %s\n", ev.Title, ev.Folder)
	}
}
