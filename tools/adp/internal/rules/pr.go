package rules

import (
	"fmt"
	"slices"
	"strings"

	"adp/internal/grammar"
	"adp/internal/model"
)

// Refusal codes that aren't findings: each reason adp pr refuses for
// other than a finding's (#32's spec §2.5), and adp check's
// closing-keyword failure (§2.7).
const (
	RefusalClosingKeyword = "closing-keyword"
	RefusalADPTicketLine  = "adp-ticket-line"
	RefusalDefaultBranch  = "default-branch"
	RefusalNotPushed      = "not-pushed"
	RefusalDetachedHead   = "detached-head"
)

// RefusalSpec is one refusal code and its hint. Section names in hints
// refer to adp.md.
type RefusalSpec struct {
	Code string
	Hint string
}

// Refusals is the catalogue of refusal codes. It is the catalogue's one
// copy: each refusal carries its hint in the output.
var Refusals = []RefusalSpec{
	{RefusalClosingKeyword, "Reword it so that no form of close, fix or resolve comes directly before an issue reference, such as \"`closeout` closes ticket 10\" or \"the ticket (#10) is closed by `closeout`\". In a commit's message, reword the commit, such as with `git commit --amend` or `git rebase -i`, then `git push --force-with-lease`: merging brings the message to the default branch, where GitHub acts on it too. The `ADP-Ticket:` field names the ticket, and `closeout` closes it (Closing keywords)."},
	{RefusalADPTicketLine, "Remove the `ADP-Ticket:` line from the body: `adp pr` writes the field from `--ticket`."},
	{RefusalDefaultBranch, "Create a branch for the work, push it, and open the PR from that branch."},
	{RefusalNotPushed, "Push the branch first, such as with `git push -u origin <branch>`, then open the PR again."},
	{RefusalDetachedHead, "Check out the branch that holds the work, or create one at this commit, push it, and open the PR from it."},
}

// CheckADRInvalid is adp check's failure for an ADR file that isn't valid
// (#123's spec §2.1). adp list doesn't report it, so it isn't a finding.
const CheckADRInvalid = "adr-invalid"

// CheckFailures is the catalogue of adp check's failure codes that are
// neither findings nor refusals, with their hints.
var CheckFailures = []RefusalSpec{
	{CheckADRInvalid, "Fix each problem in this PR. An added ADR is `<N>-<slug>.md`, named for the ticket the PR names, with a slug no other ADR named for it has, and starts with `status: accepted` and `superseded_by: null`. A `superseded_by` names an ADR at the PR's head, such as `ADR-12-use-go` (Naming, Frontmatter)."},
	{CheckSkillsNotInstalled, "Run `adp install` at the repository's root, with `--claude` if its harnesses read `.claude/skills/`, and commit what it writes. A repository that runs `adp check` has adopted ADP, so its skills are committed (Packaging)."},
	{CheckSkillsVersion, "Run `adp install` from the `adp` the repository pins, and commit what it writes; or, if the pin is what's wrong, fix the pin. The committed skills and the pinned `adp` move together, in one PR (Packaging)."},
	{CheckSkillsDiffer, "Run `adp install` again, and commit what it writes: it restores its version's skills and links. Change a skill in ADP's own source, never in the installed copy."},
}

// hint gives a finding's, a refusal's or a check failure's hint.
func hint(code string) (string, bool) {
	for _, s := range Catalogue {
		if s.Code == code {
			return s.Hint, true
		}
	}
	for _, s := range Refusals {
		if s.Code == code {
			return s.Hint, true
		}
	}
	for _, s := range CheckFailures {
		if s.Code == code {
			return s.Hint, true
		}
	}
	return "", false
}

// phraseText is a phrase on one line, for a message.
func phraseText(p grammar.Phrase) string {
	return "`" + strings.Join(strings.Fields(p.Text), " ") + "`"
}

// closingPhraseFailures is one failure per closing-keyword phrase in the
// title, then in the text, whose lines are named as in where, then in each
// commit's message, in order (#172): merging brings a commit's message to
// the default branch, where GitHub acts on the phrase too.
func closingPhraseFailures(title, text, where string, commits []model.Commit, prs []int) []Finding {
	var out []Finding
	for _, p := range grammar.ClosingPhrases(title) {
		out = append(out, Finding{Code: RefusalClosingKeyword, PRs: prs,
			Message: fmt.Sprintf("the title has the closing-keyword phrase %s", phraseText(p))})
	}
	for _, p := range grammar.ClosingPhrases(text) {
		out = append(out, Finding{Code: RefusalClosingKeyword, PRs: prs,
			Message: fmt.Sprintf("line %d of %s has the closing-keyword phrase %s", p.Line, where, phraseText(p))})
	}
	for _, c := range commits {
		for _, p := range grammar.ClosingPhrases(c.Message) {
			out = append(out, Finding{Code: RefusalClosingKeyword, PRs: prs,
				Message: fmt.Sprintf("line %d of commit %s's message has the closing-keyword phrase %s", p.Line, shortOID(c.OID), phraseText(p))})
		}
	}
	return out
}

// shortOID is a commit's id as git abbreviates it by default.
func shortOID(oid string) string {
	if len(oid) > 7 {
		return oid[:7]
	}
	return oid
}

// PRInput is what adp pr is given and reads, beside the facts: the PR's
// title and the body file's text, the ticket (0 for none), the current
// branch ("" when detached) with its head here and on GitHub ("" when
// GitHub has no such branch), and the branch's commits on GitHub that
// aren't on the default branch, read only when the branch isn't the
// default branch and is on GitHub at its local head.
type PRInput struct {
	Title, Body           string
	Ticket                int
	Branch                string
	LocalHead, RemoteHead string
	Commits               []model.Commit
}

// PRRefusals gives every reason adp pr refuses to open a PR (#32's spec
// §2.5), in order: closing-keyword phrases, the title's, the body's, then
// the commits' (#172);
// an ADP-Ticket: line in the body; the ticket, as the finding the PR would
// be once open; then the branch. None means it may open the PR. f holds the
// repository, the ticket's issues as Source.Issues reads them, and in
// NotIssues the ticket when it isn't an issue.
func PRRefusals(f *model.Facts, in PRInput) []Finding {
	out := closingPhraseFailures(in.Title, in.Body, "the body file", in.Commits, nil)
	if grammar.ParseTicketLine(in.Body).Status != grammar.LineMissing {
		out = append(out, Finding{Code: RefusalADPTicketLine,
			Message: "the body file has a line starting with `ADP-Ticket:`; adp pr writes that line itself"})
	}
	if n := in.Ticket; n != 0 {
		switch i := f.Issues[n]; {
		case i == nil || slices.Contains(f.NotIssues, n):
			out = append(out, Finding{Code: "pr-names-non-issue",
				Message: fmt.Sprintf("--ticket names #%d, which isn't an issue in this repository", n)})
		case KindOf(f, n).Name == KindOutside:
			out = append(out, Finding{Code: "pr-names-outside-adp", Issues: []int{n},
				Message: fmt.Sprintf("--ticket names #%d, which is outside ADP", n)})
		case KindOf(f, n).Name != KindNone && i.State == "CLOSED":
			out = append(out, Finding{Code: "pr-names-closed", Issues: []int{n},
				Message: fmt.Sprintf("--ticket names #%d, a closed %s ticket", n, KindOf(f, n).Name)})
		}
	}
	if in.Branch == "" {
		return append(out, Finding{Code: RefusalDetachedHead,
			Message: "HEAD is detached, so there's no branch to open the PR from"})
	}
	if in.Branch == f.Repo.DefaultBranch {
		out = append(out, Finding{Code: RefusalDefaultBranch,
			Message: fmt.Sprintf("the current branch, %s, is the default branch", in.Branch)})
	}
	switch in.RemoteHead {
	case in.LocalHead:
	case "":
		out = append(out, Finding{Code: RefusalNotPushed,
			Message: fmt.Sprintf("branch %s isn't on GitHub", in.Branch)})
	default:
		out = append(out, Finding{Code: RefusalNotPushed,
			Message: fmt.Sprintf("branch %s is at %s here, but at %s on GitHub", in.Branch, in.LocalHead, in.RemoteHead)})
	}
	return out
}
