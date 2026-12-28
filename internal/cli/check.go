package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/smoyerx/adp"
	"github.com/smoyerx/adp/internal/bundle"
	"github.com/smoyerx/adp/internal/grammar"
	"github.com/smoyerx/adp/internal/model"
	"github.com/smoyerx/adp/internal/rules"
)

// errCheckFailed ends a run whose adp check reported failures: the report
// is printed, and the exit status is 1 (spec §2.10).
var errCheckFailed = errors.New("adp check failed")

func newCheck(src model.Source, env []string, asJSON *bool) *cobra.Command {
	return &cobra.Command{
		Use:   "check [<PR>]",
		Short: "Check a PR's ADP-Ticket: field, closing-keyword phrases, any design.md and ADR files it changes, and the installed skills and install script, for CI",
		Long: `adp check checks pull request <PR>, or with no number, the PR of the GitHub Actions
pull_request event it runs in. It fails when the PR's description has an ADP-Ticket: line that
isn't valid, more than one ADP-Ticket: line, or a line that names a number that isn't an issue
in the repository; when a PR with any ADP-Ticket: line has a closing-keyword phrase, such as
"fixes" before an issue reference, anywhere in its title or description; or when the PR adds
or changes a change folder's design.md and the version at the PR's head doesn't fit the slice
format; or when a PR with one valid ADP-Ticket: line adds, changes or renames an ADR file that
isn't valid at its head. An added ADR is <N>-<slug>.md, with <N> the ticket the PR names (so a PR
with ADP-Ticket: none adds none), with a slug no other ADR named for <N> has, and starts with
status: accepted. An added or changed ADR's frontmatter parses, and its superseded_by names an
ADR at the PR's head. Whatever the PR changes, it also fails when the installed skills at its
head, in .agents/skills/ and, once it has any adp-* entry, the links in .claude/skills/, aren't
exactly what adp install of this adp's version commits: none installed, another version, or a
skill, file or link edited, missing or extra; or when .adp/install.sh, the install script, is
missing, edited or not executable. It passes otherwise, including a PR with no
ADP-Ticket: line. It exits 1 when the check fails.

It reads the PR's current title, description and files, and the installed skills and install
script at its head, from GitHub, and needs no clone. In GitHub
Actions it takes the repository from GITHUB_REPOSITORY; otherwise it resolves the repository as
gh does.`,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) > 1 {
				return errors.New("adp check takes at most one PR number")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			var repo model.Repo
			var n int
			var err error
			if len(args) == 1 {
				var ok bool
				if n, ok = grammar.ParseIssueNumber(args[0]); !ok {
					return fmt.Errorf("%q isn't a PR number", args[0])
				}
				repo, err = src.Repo(ctx)
			} else {
				var name string
				if n, name, err = actionsPR(env); err != nil {
					return err
				}
				repo, err = src.RepoNamed(ctx, name)
			}
			if err != nil {
				return err
			}
			pr, err := src.PR(ctx, repo, n)
			if err != nil {
				return err
			}
			facts := &model.Facts{Repo: repo}
			if line := grammar.ParseTicketLine(pr.Body); line.Status == grammar.LineValid && !line.None {
				var notIssue *model.NotIssueError
				_, err := src.Issues(ctx, repo, []int{line.Number})
				switch {
				case errors.As(err, &notIssue):
					facts.NotIssues = []int{line.Number}
				case err != nil:
					return err
				}
			}
			// The design.md and ADR files to check, read at the PR's head,
			// with its tree when there is an ADR file.
			read := rules.CheckedDesigns(pr)
			if adrs := rules.CheckedADRs(pr); len(adrs) > 0 {
				if facts.HeadPaths, err = src.HeadTree(ctx, repo, pr); err != nil {
					return err
				}
				for _, a := range adrs {
					read = append(read, a.Path)
				}
			}
			// The installed skills and install script, on every PR.
			b, err := bundle.Build(adp.Source, adp.Version())
			if err != nil {
				return fmt.Errorf("bug in adp: its skills don't build: %w", err)
			}
			if facts.HeadSkills, err = src.HeadDirs(ctx, repo, pr, rules.SkillDirs); err != nil {
				return err
			}
			read = append(read, rules.SkillsToRead(facts, b)...)
			if len(read) > 0 {
				if facts.Files, err = src.HeadContents(ctx, repo, pr.Number, pr.HeadOID, read); err != nil {
					return err
				}
			}
			failures := rules.Check(facts, pr, b)
			if *asJSON {
				if err := writeJSON(cmd.OutOrStdout(), envelope{Version: adp.Version(), Command: "check", Result: checkJSON(n, failures)}); err != nil {
					return err
				}
			} else {
				checkText(cmd.OutOrStdout(), n, failures)
			}
			if len(failures) > 0 {
				return errCheckFailed
			}
			return nil
		},
	}
}

func getenv(env []string, key string) string {
	for _, kv := range env {
		if k, v, ok := strings.Cut(kv, "="); ok && k == key {
			return v
		}
	}
	return ""
}

// actionsPR gives the number of the PR of the GitHub Actions pull_request
// event this runs in, and the repository as host/owner/name.
func actionsPR(env []string) (int, string, error) {
	if getenv(env, "GITHUB_EVENT_NAME") != "pull_request" {
		return 0, "", errors.New("no PR number, and not in a GitHub Actions pull_request event: run `adp check <PR>`")
	}
	path := getenv(env, "GITHUB_EVENT_PATH")
	data, err := os.ReadFile(path)
	var ev struct {
		PullRequest struct{ Number int } `json:"pull_request"`
	}
	if err == nil {
		err = json.Unmarshal(data, &ev)
	}
	if err == nil && ev.PullRequest.Number <= 0 {
		err = errors.New("it names no pull request")
	}
	if err != nil {
		return 0, "", fmt.Errorf("can't read the pull_request event at GITHUB_EVENT_PATH=%q: %v", path, err)
	}
	name := getenv(env, "GITHUB_REPOSITORY")
	if name == "" {
		return 0, "", errors.New("in a GitHub Actions pull_request event, but GITHUB_REPOSITORY isn't set")
	}
	host := "github.com"
	if u, err := url.Parse(getenv(env, "GITHUB_SERVER_URL")); err == nil && u.Host != "" {
		host = u.Host
	}
	return ev.PullRequest.Number, host + "/" + name, nil
}

func checkJSON(n int, failures []rules.Finding) map[string]any {
	out := []map[string]any{}
	for _, f := range failures {
		doc := map[string]any{"code": f.Code, "message": f.Message, "hint": f.Hint(), "path": nil}
		switch f.Code {
		case "design-invalid":
			doc["path"] = f.Folders[0] + "design.md"
			doc["problems"] = problemsJSON(f.Problems)
		case rules.CheckADRInvalid:
			doc["path"] = f.Path
			doc["problems"] = problemsJSON(f.Problems)
		case rules.CheckSkillsDiffer, rules.CheckScriptDiffers:
			doc["path"] = f.Path
		}
		out = append(out, doc)
	}
	return map[string]any{"pr": n, "passed": len(failures) == 0, "failures": out}
}

func checkText(w io.Writer, n int, failures []rules.Finding) {
	if len(failures) == 0 {
		fmt.Fprintf(w, "PR #%d passes adp check\n", n)
		return
	}
	fmt.Fprintf(w, "PR #%d fails adp check:\n", n)
	writeFindings(w, failures, "  ")
}
