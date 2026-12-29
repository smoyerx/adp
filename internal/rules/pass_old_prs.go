package rules

import (
	"slices"
	"strings"

	"github.com/smoyerx/adp/internal/bundle"
	"github.com/smoyerx/adp/internal/grammar"
	"github.com/smoyerx/adp/internal/model"
)

// The reasons adp pass-old-prs skips an open PR (#301's spec §2.2).
const (
	SkipHasSkills             = "has-skills"
	SkipChangesInstalledFiles = "changes-installed-files"
	SkipHasTicketLine         = "has-ticket-line"
	SkipAlreadyPasses         = "already-passes"
	SkipCheckFailed           = "check-failed"
	SkipCheckRunning          = "check-running"
)

// SkipSpec is one skip reason: its code, what is true of the PR, and its
// hint.
type SkipSpec struct {
	Code   string
	Reason string
	Hint   string
}

// Skips is the catalogue of skip reasons, in the order they are looked for,
// but for the last three, of which at most one applies.
var Skips = []SkipSpec{
	{SkipHasSkills, "has ADP skills on its branch",
		"Nothing to do: `adp check` runs on it as on any PR."},
	{SkipChangesInstalledFiles, "changes a file ADP installs",
		"Merge the default branch into the PR's branch, so that `adp check` can run on it."},
	{SkipHasTicketLine, "has an `ADP-Ticket:` line",
		"Merge the default branch into the PR's branch, so that `adp check` can run on it."},
	{SkipAlreadyPasses, "already has a passing `adp-check` on its latest commit",
		"Nothing to do."},
	{SkipCheckFailed, "has a failed `adp-check` on its latest commit",
		"Merge the default branch into the PR's branch, so that `adp check` can run on it. GitHub requires every result named `adp-check` on a commit to pass, so posting a pass wouldn't help."},
	{SkipCheckRunning, "has an `adp-check` still running on its latest commit",
		"Run `adp pass-old-prs` again once it finishes."},
}

// OldPR is what adp pass-old-prs read about one open PR: the entries in
// SkillDirs at its head and at its merge base, and the results named
// adp-check on its head.
type OldPR struct {
	PR         model.PR
	Head, Base []model.TreeEntry
	Results    model.CheckResults
}

// HasSkills reports whether the PR's branch has ADP skills, as adp check
// means it. Then Base and Results decide nothing, so they needn't be read.
func (p OldPR) HasSkills() bool { return hasSkills(p.Head) }

// SkippedPR is an open PR adp pass-old-prs doesn't pass, and why.
type SkippedPR struct {
	PR model.PR
	SkipSpec
}

// PassOldPRs sorts open PRs into those to post a passing adp-check on and
// those to skip, each by number and with the first reason that applies
// (#301's spec §2.1). This rule is all that a pass rests on, since the owner
// confirms it and not each PR (ADR-301-pass-every-pr-that-qualifies).
func PassOldPRs(prs []OldPR) (passes []model.PR, skipped []SkippedPR) {
	prs = slices.Clone(prs)
	slices.SortFunc(prs, func(a, b OldPR) int { return a.PR.Number - b.PR.Number })
	for _, p := range prs {
		code := skipCode(p)
		if code == "" {
			passes = append(passes, p.PR)
			continue
		}
		i := slices.IndexFunc(Skips, func(s SkipSpec) bool { return s.Code == code })
		skipped = append(skipped, SkippedPR{PR: p.PR, SkipSpec: Skips[i]})
	}
	return passes, skipped
}

func skipCode(p OldPR) string {
	switch {
	case p.HasSkills():
		return SkipHasSkills
	case !slices.Equal(installedEntries(p.Head), installedEntries(p.Base)):
		return SkipChangesInstalledFiles
	case grammar.ParseTicketLine(p.PR.Body).Status != grammar.LineMissing:
		return SkipHasTicketLine
	}
	return resultCode(p.Results)
}

// installedEntries gives those of entries that adp install writes, ordered
// by path: the ADP skills, their links and the install script.
func installedEntries(entries []model.TreeEntry) []model.TreeEntry {
	var out []model.TreeEntry
	for _, e := range entries {
		_, _, link := adpName(e.Path, bundle.LinksDir)
		if link || IsSkillPath(e.Path) || e.Path == bundle.ScriptPath {
			out = append(out, e)
		}
	}
	slices.SortFunc(out, func(a, b model.TreeEntry) int { return strings.Compare(a.Path, b.Path) })
	return out
}

// resultCode gives the skip reason for a commit's results with one name, or
// "" when it has none. GitHub requires every one to pass: each app's newest
// check run, the one with the highest id, and the commit status.
func resultCode(r model.CheckResults) string {
	newest := map[int64]model.CheckRun{}
	for _, run := range r.Runs {
		if have, ok := newest[run.App]; !ok || run.ID > have.ID {
			newest[run.App] = run
		}
	}
	any, running, failed := false, false, false
	for _, run := range newest {
		any = true
		switch {
		case run.Status != "completed":
			running = true
		case !slices.Contains([]string{"success", "skipped", "neutral"}, run.Conclusion):
			failed = true
		}
	}
	switch r.Status {
	case "":
	case "SUCCESS":
		any = true
	case "PENDING", "EXPECTED":
		any, running = true, true
	default:
		any, failed = true, true
	}
	switch {
	case running:
		return SkipCheckRunning
	case failed:
		return SkipCheckFailed
	case any:
		return SkipAlreadyPasses
	}
	return ""
}
