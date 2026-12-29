package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/spf13/cobra"

	"github.com/smoyerx/adp"
	"github.com/smoyerx/adp/internal/model"
	"github.com/smoyerx/adp/internal/rules"
)

// The commit status adp pass-old-prs posts: the name of the check a
// repository requires, and a description that nobody mistakes for a run of
// it (#301's spec §2.2).
const (
	passName        = "adp-check"
	passDescription = "Not a run of adp check: this PR is from before ADP was adopted"
)

// errPassesFailed ends an adp pass-old-prs run that couldn't post every
// pass: the report is printed, and the exit status is 1.
var errPassesFailed = errors.New("adp pass-old-prs couldn't post every pass")

// passReport is what an adp pass-old-prs run did, or would do.
type passReport struct {
	applied bool
	passes  []model.PR // to pass, or passed
	failed  []failedPass
	skipped []rules.SkippedPR
}

type failedPass struct {
	pr  model.PR
	err error
}

func newPassOldPRs(src model.Source, w model.Writer, asJSON *bool) *cobra.Command {
	var apply bool
	cmd := &cobra.Command{
		Use:   "pass-old-prs [--apply]",
		Short: "Pass the PRs that were open before the repository adopted ADP, so that requiring adp-check doesn't block them",
		Long: `adp pass-old-prs is for a repository's owner to run when adopting ADP, once the PR that
installs ADP has merged and before adp-check becomes a required check. It finds each open PR
from before that, which has no result for the check, and posts a passing one, so that the PR
can merge with nobody updating its branch.

It passes every open PR, drafts and PRs from forks included, whatever its base, whose branch
has no ADP skills, that changes none of the files adp install writes, and whose description
has no ADP-Ticket: line. It skips every other PR, and any with an adp-check result on its
latest commit, and says why.

Without --apply it writes nothing, and lists the PRs it would pass and those it skips. With
--apply it works the list out again, and passes every PR that qualifies at that moment. A
pass is a successful commit status named adp-check on the PR's latest commit, so a later push
to the PR needs a result of its own. Posting one needs write access to the repository.

If a pass can't be posted, it goes on with the rest, reports the failure, and exits 1.
Running it again is always safe: it posts only what's missing.

Run it inside a clone of the repository.`,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) > 0 {
				return errors.New("adp pass-old-prs takes no PR numbers: it passes every open PR that qualifies")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			report, err := passOldPRs(cmd.Context(), src, w, apply)
			if err != nil {
				return err
			}
			if *asJSON {
				if err := writeJSON(cmd.OutOrStdout(), envelope{Version: adp.Version(), Command: "pass-old-prs", Result: report.json()}); err != nil {
					return err
				}
			} else {
				report.text(cmd.OutOrStdout())
			}
			if len(report.failed) > 0 {
				return errPassesFailed
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&apply, "apply", false, "post a pass on every open PR that qualifies now")
	return cmd
}

// passOldPRs makes every read, sorts the open PRs, and with apply posts the
// passes, one at a time. A failed read is an error, before anything is
// posted; a failed post is reported, and the rest go on.
func passOldPRs(ctx context.Context, src model.Source, w model.Writer, apply bool) (*passReport, error) {
	repo, prs, err := readOldPRs(ctx, src)
	if err != nil {
		return nil, err
	}
	r := &passReport{applied: apply}
	r.passes, r.skipped = rules.PassOldPRs(prs)
	if !apply {
		return r, nil
	}
	var passed []model.PR
	for _, pr := range r.passes {
		if err := w.PostStatus(ctx, repo, pr.HeadOID, passName, passDescription); err != nil {
			r.failed = append(r.failed, failedPass{pr, err})
			continue
		}
		passed = append(passed, pr)
	}
	r.passes = passed
	return r, nil
}

// readOldPRs reads what the rule decides from about every open PR (#301's
// design, What it reads): a merge base only for a PR with no ADP skills, and
// results only for one that would otherwise pass.
func readOldPRs(ctx context.Context, src model.Source) (model.Repo, []rules.OldPR, error) {
	fail := func(err error) (model.Repo, []rules.OldPR, error) { return model.Repo{}, nil, err }
	if err := src.RequireClone(ctx); err != nil {
		return fail(err)
	}
	repo, err := src.Repo(ctx)
	if err != nil {
		return fail(err)
	}
	paths, err := src.Tree(ctx, repo)
	if err != nil {
		return fail(err)
	}
	if !slices.ContainsFunc(paths, rules.IsSkillPath) {
		return fail(fmt.Errorf("the default branch, %s, has no ADP skills: merge the PR that adopts ADP, with what `adp install` writes, then run this again", repo.DefaultBranch))
	}
	open, err := src.OpenPRs(ctx, repo)
	if err != nil {
		return fail(err)
	}
	prs := make([]rules.OldPR, len(open))
	var heads []string
	for i, pr := range open {
		prs[i].PR = pr
		heads = append(heads, pr.HeadOID)
	}
	if len(prs) == 0 {
		return repo, prs, nil
	}
	entries, err := src.DirEntries(ctx, repo, heads, rules.SkillDirs)
	if err != nil {
		return fail(err)
	}
	bases := make([]string, len(prs)) // each PR's merge base, "" when not needed
	var commits []string
	for i := range prs {
		prs[i].Head = entries[prs[i].PR.HeadOID]
		if prs[i].HasSkills() {
			continue
		}
		if bases[i], err = src.MergeBase(ctx, repo, prs[i].PR); err != nil {
			return fail(err)
		}
		if !slices.Contains(commits, bases[i]) {
			commits = append(commits, bases[i])
		}
	}
	if len(commits) > 0 {
		if entries, err = src.DirEntries(ctx, repo, commits, rules.SkillDirs); err != nil {
			return fail(err)
		}
		for i := range prs {
			prs[i].Base = entries[bases[i]]
		}
	}
	heads = nil
	passes, _ := rules.PassOldPRs(prs)
	for _, pr := range passes {
		heads = append(heads, pr.HeadOID)
	}
	if len(heads) > 0 {
		results, err := src.CheckResults(ctx, repo, heads, passName)
		if err != nil {
			return fail(err)
		}
		for i := range prs {
			prs[i].Results = results[prs[i].PR.HeadOID]
		}
	}
	return repo, prs, nil
}

func (r *passReport) json() map[string]any {
	passes, failed, skipped := []map[string]any{}, []map[string]any{}, []map[string]any{}
	for _, pr := range r.passes {
		passes = append(passes, map[string]any{"number": pr.Number, "title": pr.Title, "commit": pr.HeadOID})
	}
	for _, f := range r.failed {
		failed = append(failed, map[string]any{"number": f.pr.Number, "title": f.pr.Title, "commit": f.pr.HeadOID, "message": f.err.Error()})
	}
	for _, s := range r.skipped {
		skipped = append(skipped, map[string]any{"number": s.PR.Number, "title": s.PR.Title, "code": s.Code, "hint": s.Hint})
	}
	return map[string]any{"applied": r.applied, "passes": passes, "failed": failed, "skipped": skipped}
}

func (r *passReport) text(w io.Writer) {
	line := func(pr model.PR) { fmt.Fprintf(w, "  #%d: %s\n", pr.Number, pr.Title) }
	switch {
	case len(r.passes) == 0 && len(r.failed) == 0:
		fmt.Fprintln(w, "no open PR to pass")
	case !r.applied:
		fmt.Fprintln(w, "to pass; nothing is posted until you run `adp pass-old-prs --apply`:")
	case len(r.passes) > 0:
		fmt.Fprintln(w, "passed:")
	}
	for _, pr := range r.passes {
		line(pr)
	}
	if len(r.failed) > 0 {
		fmt.Fprintln(w, "couldn't pass; run `adp pass-old-prs --apply` again to retry:")
		for _, f := range r.failed {
			line(f.pr)
			fmt.Fprintf(w, "    %s\n", f.err)
		}
	}
	for _, spec := range rules.Skips {
		first := true
		for _, s := range r.skipped {
			if s.Code != spec.Code {
				continue
			}
			if first {
				fmt.Fprintf(w, "skipped, since each %s:\n", spec.Reason)
				first = false
			}
			line(s.PR)
		}
		if !first {
			fmt.Fprintf(w, "  hint: %s\n", spec.Hint)
		}
	}
}
