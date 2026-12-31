package cli

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/smoyerx/adp"
	"github.com/smoyerx/adp/internal/model"
	"github.com/smoyerx/adp/internal/plan"
)

func newCapture(src model.Source, w model.Writer, asJSON *bool) *cobra.Command {
	var apply, create bool
	var title, bodyFile string
	cmd := &cobra.Command{
		Use:   "capture [--apply --create --title <title> --body-file <file>]",
		Short: "Plan, or make, the write that files an issue outside ADP, with no label",
		Long: `adp capture prints its write plan and writes nothing. It reads the default branch's
head commit, and no issue. Its one write creates an issue with no label: the issue is
outside ADP until adp quickfix or adp spec adopts it. When the default branch has an
issue template, it warns issue-templates, since an issue created this way doesn't use
the repository's issue templates.

With --apply, it makes the write a human confirmed:
  adp capture --apply --create --title <title> --body-file <file>
creates the issue with that title, the file's text as its body (- reads standard input),
and no label, in one request, and gives its number and URL. It never refuses.

Run it inside a clone of the repository.`,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) > 0 {
				return errors.New("adp capture takes no issue number")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			flags := cmd.Flags()
			hasTitle, hasBody := flags.Changed("title"), flags.Changed("body-file")
			switch {
			case !apply && (create || hasTitle || hasBody):
				return errors.New("--create, --title and --body-file go only with --apply")
			case !apply:
				p, _, err := capturePlan(cmd.Context(), src)
				if err != nil {
					return err
				}
				if *asJSON {
					out := planJSON(p)
					out["warnings"] = warningsJSON(p.Warnings)
					return writeJSON(cmd.OutOrStdout(), envelope{Version: adp.Version(), Command: "capture", Result: out})
				}
				planText(cmd.OutOrStdout(), p)
				return nil
			case !create:
				return errors.New("--apply needs the write to make: --create")
			case strings.TrimSpace(title) == "" || !hasBody:
				return errors.New("--create needs --title and --body-file")
			}

			body, err := readBody(cmd.InOrStdin(), bodyFile)
			if err != nil {
				return err
			}
			made, url, err := applyCapture(cmd.Context(), src, w, plan.Write{Op: plan.OpCreate, Title: title, Body: body})
			if err != nil {
				return err
			}
			if *asJSON {
				out := madeJSON(made)
				out["url"] = url
				return writeJSON(cmd.OutOrStdout(), envelope{Version: adp.Version(), Command: "capture", Result: out})
			}
			madeText(cmd.OutOrStdout(), made)
			fmt.Fprintf(cmd.OutOrStdout(), "url: %s\n", url)
			return nil
		},
	}
	f := cmd.Flags()
	f.BoolVar(&apply, "apply", false, "make the named write")
	f.BoolVar(&create, "create", false, "with --apply: create the issue")
	f.StringVar(&title, "title", "", "with --create: the new issue's title")
	f.StringVar(&bodyFile, "body-file", "", "with --create: a file holding the new issue's body, or - for standard input")
	return cmd
}

// capturePlan reads the repository and the default branch's head commit's
// paths, and works out the write plan. It reads no issue.
func capturePlan(ctx context.Context, src model.Source) (plan.WritePlan, model.Repo, error) {
	if err := src.RequireClone(ctx); err != nil {
		return plan.WritePlan{}, model.Repo{}, err
	}
	repo, err := src.Repo(ctx)
	if err != nil {
		return plan.WritePlan{}, model.Repo{}, err
	}
	paths, err := src.Tree(ctx, repo)
	if err != nil {
		return plan.WritePlan{}, model.Repo{}, err
	}
	return plan.Capture(&model.Facts{Repo: repo, Paths: paths}), repo, nil
}

// applyCapture works the write plan out again, checks the named write
// against it, makes it, and gives the new issue's URL.
func applyCapture(ctx context.Context, src model.Source, w model.Writer, named plan.Write) ([]plan.Write, string, error) {
	p, repo, err := capturePlan(ctx, src)
	if err != nil {
		return nil, "", err
	}
	if refusals := plan.CheckCapture(p, []plan.Write{named}); len(refusals) > 0 {
		return nil, "", &plan.WritePlanChangedError{Refusals: refusals}
	}
	made, err := plan.Apply(ctx, w, repo, []plan.Write{named})
	if err != nil {
		return nil, "", err
	}
	return made, fmt.Sprintf("https://%s/%s/%s/issues/%d", repo.Host, repo.Owner, repo.Name, made[0].Issue), nil
}
