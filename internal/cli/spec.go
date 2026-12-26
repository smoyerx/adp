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
)

func newSpec(src model.Source, w model.Writer, asJSON *bool) *cobra.Command {
	var apply, create, adopt bool
	var title, scope, bodyFile string
	cmd := &cobra.Command{
		Use:   "spec [<N>] [--scope <path>] [--title <title>] [--apply (--create --title <title> --body-file <file> | --adopt)]",
		Short: "Plan, or make, the write that starts a change with its change ticket",
		Long: `adp spec prints its write plan and writes nothing. With no <N>, the write plan creates
an issue labeled adp:change; --title gives the change folder's slug. Given an open issue
outside ADP, it adds adp:change to it. Given an open change ticket that is Specifying, it
has no writes, since that is already the ticket. Any other issue gives no writes, with a
report and its hint: a change whose spec has merged, a quickfix or slice ticket, or a
closed issue.

--scope <path> is the change's scope, a directory on the default branch; the change folder
goes in <path>/docs/changes/. With no --scope, or --scope ., it goes in docs/changes/.
Only a --scope given, . included, warns docs-missing when its docs/ doesn't exist yet.

With --apply, it makes the write a human confirmed:
  adp spec --apply --create --title <title> --body-file <file>
creates the issue with that title, the file's text (- reads standard input) followed by a
pointer to the change folder as its body, and adp:change, in one request.
  adp spec <N> --apply --adopt
works the write plan out again and adds adp:change only if that is still its write;
otherwise it writes nothing and says why. Each gives the change folder's name.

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
			hasTitle, hasBody, hasScope := flags.Changed("title"), flags.Changed("body-file"), flags.Changed("scope")
			switch {
			case !apply && (create || adopt || hasBody):
				return errors.New("--create, --adopt and --body-file go only with --apply")
			case !apply && hasTitle && n != 0:
				return errors.New("--title goes only with no issue number: the slug comes from the issue's title")
			case !apply:
				p, err := specPlan(cmd.Context(), src, n, title, scope, hasScope)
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
			case hasScope:
				return errors.New("--scope goes only without --apply: the ticket needs no scope")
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
				text, err := readBody(cmd.InOrStdin(), bodyFile)
				if err != nil {
					return err
				}
				named = plan.Write{Op: plan.OpCreate, Label: model.LabelChange, Title: title, Body: plan.SpecBody(text)}
			} else {
				named = plan.Write{Op: plan.OpLabel, Issue: n, Label: model.LabelChange}
			}
			made, name, err := applySpec(cmd.Context(), src, w, n, named)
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
	f.StringVar(&scope, "scope", "", "the change's scope, a directory on the default branch; . or none for the root docs/")
	f.BoolVar(&apply, "apply", false, "make the named write, if it still holds")
	f.BoolVar(&create, "create", false, "with --apply: create the change ticket")
	f.BoolVar(&adopt, "adopt", false, "with --apply: add adp:change to issue <N>")
	f.StringVar(&title, "title", "", "with no <N>: the new issue's title, which gives the change folder's slug")
	f.StringVar(&bodyFile, "body-file", "", "with --create: a file holding the new issue's body, or - for standard input")
	return cmd
}

// specPlan reads what adp list <N> reads and works out the write plan. With
// no issue, it reads only the repository, and the tree when a scope is given.
func specPlan(ctx context.Context, src model.Source, n int, title, scope string, hasScope bool) (plan.WritePlan, error) {
	var facts *model.Facts
	if n == 0 {
		if err := src.RequireClone(ctx); err != nil {
			return plan.WritePlan{}, err
		}
		repo, err := src.Repo(ctx)
		if err != nil {
			return plan.WritePlan{}, err
		}
		facts = &model.Facts{Repo: repo}
		if !hasScope {
			return plan.Spec(facts, 0, title, "", false), nil
		}
		if facts.Paths, err = src.Tree(ctx, repo); err != nil {
			return plan.WritePlan{}, err
		}
	} else {
		var err error
		if facts, _, err = readIssue(ctx, src, n); err != nil {
			return plan.WritePlan{}, err
		}
	}
	docs, err := plan.SpecDocs(facts.Paths, scope)
	if err != nil {
		return plan.WritePlan{}, err
	}
	return plan.Spec(facts, n, title, docs, hasScope), nil
}

// applySpec works the write plan out again, checks the named write against
// it, and makes it. It also returns the change folder's name.
func applySpec(ctx context.Context, src model.Source, w model.Writer, n int, named plan.Write) ([]plan.Write, string, error) {
	p, err := specPlan(ctx, src, n, "", "", false)
	if err != nil {
		return nil, "", err
	}
	if refusals := plan.CheckSpec(p, []plan.Write{named}); len(refusals) > 0 {
		return nil, "", &plan.WritePlanChangedError{Refusals: refusals}
	}
	repo, err := src.Repo(ctx)
	if err != nil {
		return nil, "", err
	}
	made, err := plan.Apply(ctx, w, repo, []plan.Write{named})
	if err != nil {
		return nil, "", err
	}
	if named.Op == plan.OpCreate {
		return made, plan.FolderName(made[0].Issue, named.Title), nil
	}
	return made, plan.FolderName(n, p.Spec.Title), nil
}

// specPlanJSON is adp spec's write plan: planJSON's, with its warnings and
// evidence, each null when it isn't known or the input isn't taken
// (spec.yaml).
func specPlanJSON(p plan.WritePlan) map[string]any {
	out := planJSON(p)
	out["warnings"] = warningsJSON(p.Warnings)
	orNull := func(s string) any {
		if s == "" {
			return nil
		}
		return s
	}
	out["title"], out["body"], out["slug"], out["docs"], out["folder"] = nil, nil, nil, nil, nil
	if ev := p.Spec; ev != nil {
		if ev.Issue {
			out["title"], out["body"] = ev.Title, ev.Body
		}
		out["slug"], out["docs"], out["folder"] = orNull(ev.Slug), orNull(ev.Docs), orNull(ev.Folder)
	}
	return out
}

// specText is the write plan for people, with its evidence.
func specText(w io.Writer, p plan.WritePlan) {
	planText(w, p)
	ev := p.Spec
	if ev == nil {
		return
	}
	if ev.Issue {
		fmt.Fprintf(w, "title: %s\n", ev.Title)
	}
	switch {
	case ev.Folder != "":
		fmt.Fprintf(w, "change folder: %s\n", ev.Folder)
	case ev.Slug != "" && ev.Docs != "":
		fmt.Fprintf(w, "change folder: %schanges/<new>-%s/\n", ev.Docs, ev.Slug)
	case ev.Slug != "":
		fmt.Fprintf(w, "change folder name: <new>-%s\n", ev.Slug)
	default:
		fmt.Fprintln(w, "change folder: worked out once the title is given")
	}
}
