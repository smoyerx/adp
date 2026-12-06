package cli

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"adp"
	"adp/internal/grammar"
	"adp/internal/model"
	"adp/internal/rules"
)

// prRefusedError is adp pr's refusal: every reason found, and no PR opened
// (#32's spec §2.5).
type prRefusedError struct {
	Reasons []rules.Finding
}

func (e *prRefusedError) Error() string {
	var b strings.Builder
	b.WriteString("adp pr refused, and opened no PR:")
	for _, r := range e.Reasons {
		fmt.Fprintf(&b, "\n  %s: %s\n    hint: %s", r.Code, r.Message, r.Hint())
	}
	return b.String()
}

func newPR(src model.Source, w model.Writer, asJSON *bool) *cobra.Command {
	var ticket, title, bodyFile string
	var draft bool
	cmd := &cobra.Command{
		Use:   "pr --ticket <N|none> --title <title> --body-file <file> [--draft]",
		Short: "Open a PR from the current branch, with its ADP-Ticket: field",
		Long: `adp pr opens a pull request from the current branch to the default branch. Its
description is the shape adp.md §5 gives (PRs and the ADP-Ticket: field): a Metadata
section with the line ADP-Ticket: #<N>, or ADP-Ticket: none, then a Description section
with the file's text (- reads standard input).

It refuses, opening nothing and giving every reason it found, when the title, the file, or
the message of a commit on the branch that isn't on the default branch has a closing-keyword
phrase, such as "fixes" before an issue reference (it reads the commits from GitHub once the
branch is there at its local head); when the file has
a line starting with ADP-Ticket:; when <N> isn't an issue, is closed, or is outside ADP;
or when the current branch is the default branch, a detached head, or not on GitHub at its
local head commit. It never pushes: push the branch first.

Run it inside a clone of the repository. <N> may have a leading #.`,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) > 0 {
				return errors.New("adp pr takes no arguments; give the ticket with --ticket")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			flags := cmd.Flags()
			if !flags.Changed("ticket") || strings.TrimSpace(title) == "" || !flags.Changed("body-file") {
				return errors.New("adp pr needs --ticket, --title and --body-file")
			}
			n, field := 0, "none"
			if ticket != "none" {
				var ok bool
				if n, ok = grammar.ParseIssueNumber(ticket); !ok {
					return fmt.Errorf("--ticket %q isn't an issue number or none", ticket)
				}
				field = fmt.Sprintf("#%d", n)
			}
			body, err := readBody(cmd.InOrStdin(), bodyFile)
			if err != nil {
				return err
			}
			repo, in, facts, err := prFacts(cmd.Context(), src, n)
			if err != nil {
				return err
			}
			in.Title, in.Body = title, body
			if reasons := rules.PRRefusals(facts, in); len(reasons) > 0 {
				return &prRefusedError{Reasons: reasons}
			}
			ref, err := w.CreatePR(cmd.Context(), repo, model.NewPR{Base: repo.DefaultBranch, Head: in.Branch, Title: title,
				Body: "## Metadata\nADP-Ticket: " + field + "\n\n## Description\n\n" + body, Draft: draft})
			if err != nil {
				return err
			}
			if *asJSON {
				if err := writeJSON(cmd.OutOrStdout(), envelope{Version: adp.Version(), Command: "pr",
					Result: map[string]any{"number": ref.Number, "url": ref.URL}}); err != nil {
					return err
				}
			} else {
				fmt.Fprintf(cmd.OutOrStdout(), "opened PR #%d: %s\n", ref.Number, ref.URL)
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&ticket, "ticket", "", "the issue the PR names in its ADP-Ticket: field, or none")
	f.StringVar(&title, "title", "", "the PR's title")
	f.StringVar(&bodyFile, "body-file", "", "a file holding the PR's description, below its Metadata section, or - for standard input")
	f.BoolVar(&draft, "draft", false, "open the PR as a draft")
	return cmd
}

// prFacts reads what adp pr decides from: the current branch and its head,
// here and on GitHub, its commits that aren't on the default branch, and
// ticket n, when it isn't 0, as Source.Issues
// reads it.
func prFacts(ctx context.Context, src model.Source, n int) (model.Repo, rules.PRInput, *model.Facts, error) {
	var in rules.PRInput
	var err error
	if in.Branch, in.LocalHead, err = src.CurrentBranch(ctx); err != nil {
		return model.Repo{}, in, nil, err
	}
	repo, err := src.Repo(ctx)
	if err != nil {
		return model.Repo{}, in, nil, err
	}
	if in.Branch != "" {
		if in.RemoteHead, err = src.BranchHead(ctx, repo, in.Branch); err != nil {
			return model.Repo{}, in, nil, err
		}
	}
	// The commits the PR would merge, when GitHub has them as they are here
	// (#172).
	if in.Branch != "" && in.Branch != repo.DefaultBranch && in.RemoteHead == in.LocalHead {
		if in.Commits, err = src.BranchCommits(ctx, repo, repo.DefaultBranch, in.Branch); err != nil {
			return model.Repo{}, in, nil, err
		}
	}
	facts := &model.Facts{Repo: repo, Issues: map[int]*model.Issue{}}
	if n != 0 {
		in.Ticket = n
		var notIssue *model.NotIssueError
		switch facts.Issues, err = src.Issues(ctx, repo, []int{n}); {
		case errors.As(err, &notIssue):
			facts.Issues, facts.NotIssues = map[int]*model.Issue{}, []int{n}
		case err != nil:
			return model.Repo{}, in, nil, err
		}
	}
	return repo, in, facts, nil
}
