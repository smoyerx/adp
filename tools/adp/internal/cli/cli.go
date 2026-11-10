// Package cli is the adp command: its commands and arguments, text and JSON
// output, and exit status.
package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"adp"
	"adp/internal/grammar"
	"adp/internal/model"
	"adp/internal/rules"
)

// Result is what a run printed and its exit status.
type Result struct {
	Stdout string
	Stderr string
	Code   int
}

// Run runs adp with args. env is the process environment; src supplies the
// facts.
func Run(ctx context.Context, args, env []string, src model.Source) Result {
	var stdout, stderr bytes.Buffer
	var asJSON bool
	root := newRoot(src, &asJSON)
	root.SetArgs(args)
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	err := root.ExecuteContext(ctx)
	if err == nil {
		return Result{Stdout: stdout.String(), Stderr: stderr.String()}
	}
	// No partial report: drop anything written before the error. The flag
	// may not have been parsed, so look for it in args too.
	stdout.Reset()
	if asJSON || wantsJSON(args) {
		writeJSON(&stdout, envelope{Version: adp.Version(), Command: commandName(root, args), Error: &errorDoc{Message: err.Error()}})
	} else {
		fmt.Fprintf(&stderr, "adp: %s\n", err)
	}
	return Result{Stdout: stdout.String(), Stderr: stderr.String(), Code: 1}
}

// wantsJSON reports whether --json is among the flags, so an error found
// while parsing them is still reported as JSON.
func wantsJSON(args []string) bool {
	for _, a := range args {
		if a == "--" {
			return false
		}
		if a == "--json" || a == "--json=true" {
			return true
		}
	}
	return false
}

func commandName(root *cobra.Command, args []string) string {
	if cmd, _, err := root.Find(args); err == nil && cmd != root {
		return cmd.Name()
	}
	return "adp"
}

type envelope struct {
	Version string    `json:"version"`
	Command string    `json:"command"`
	Result  any       `json:"result,omitempty"`
	Error   *errorDoc `json:"error,omitempty"`
}

type errorDoc struct {
	Message string `json:"message"`
}

func writeJSON(w io.Writer, v any) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false) // titles such as `adp list <N>` stay readable
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		panic(err) // only plain values are marshaled
	}
	w.Write(buf.Bytes())
}

func newRoot(src model.Source, asJSON *bool) *cobra.Command {
	root := &cobra.Command{
		Use:           "adp",
		Short:         "Answer ADP's read-only questions about issues, changes and ADRs",
		Long:          "adp works out ADP kinds and statuses from GitHub and the default branch.\nIt never writes to GitHub, and never changes the working tree, the index or any ref.",
		Version:       adp.Version(),
		SilenceErrors: true,
		SilenceUsage:  true,
		Args:          cobra.NoArgs,
	}
	root.SetVersionTemplate("{{.Version}}\n")
	root.CompletionOptions.DisableDefaultCmd = true
	root.PersistentFlags().BoolVar(asJSON, "json", false, "print one JSON document, documented in references/adp-json.yaml")
	root.AddCommand(newList(src, asJSON))
	return root
}

func newList(src model.Source, asJSON *bool) *cobra.Command {
	return &cobra.Command{
		Use:   "list <N>",
		Short: "Show an issue's kind and status",
		Long:  "adp list <N> shows issue #N's kind and status, with the PRs that name it. For a change ticket,\nit shows the change folder on the default branch and each slice with its ticket and status; for a\nslice ticket, its change's status too. Run it inside a clone of the repository. <N> may have a leading #.",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 {
				return errors.New("adp list takes one issue number")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			n, ok := grammar.ParseIssueNumber(args[0])
			if !ok {
				return fmt.Errorf("%q isn't an issue number", args[0])
			}
			report, err := listIssue(cmd.Context(), src, n)
			if err != nil {
				return err
			}
			if *asJSON {
				writeJSON(cmd.OutOrStdout(), envelope{Version: adp.Version(), Command: "list", Result: report.json()})
			} else {
				report.text(cmd.OutOrStdout())
			}
			return nil
		},
	}
}

type issueReport struct {
	number int
	kind   rules.Kind
	status *rules.Status // nil when the issue has no status
	// change is the change report for a change ticket, or a slice ticket's
	// change; nil otherwise.
	change   *rules.ChangeReport
	findings []rules.Finding
}

func listIssue(ctx context.Context, src model.Source, n int) (*issueReport, error) {
	if err := src.RequireClone(ctx); err != nil {
		return nil, err
	}
	repo, err := src.Repo(ctx)
	if err != nil {
		return nil, err
	}
	issues, err := src.Issues(ctx, repo, []int{n})
	if err != nil {
		return nil, err
	}
	paths, err := src.Tree(ctx, repo)
	if err != nil {
		return nil, err
	}
	facts := &model.Facts{Repo: repo, Issues: issues, Paths: paths}
	r := &issueReport{number: n, kind: rules.KindOf(facts, n), findings: []rules.Finding{}}

	// The tickets whose PRs give the status: a quickfix ticket, or the
	// change ticket the issue is or is in, with its sub-issues. Any other
	// issue has no status, but open PRs can still give findings about it.
	var tickets []int
	change := 0
	switch r.kind.Name {
	case rules.KindQuickfix:
		tickets = []int{n}
	case rules.KindChange:
		change = n
	case rules.KindSlice:
		change = r.kind.Change
	default:
		if facts.OpenPRs, err = src.OpenPRs(ctx, repo); err != nil {
			return nil, err
		}
		for _, f := range rules.Findings(facts) {
			if slices.Contains(f.Issues, n) {
				r.findings = append(r.findings, f)
			}
		}
		return r, nil
	}
	if change != 0 {
		tickets = append([]int{change}, issues[change].SubIssues...)
		if path := rules.DesignPath(paths, change); path != "" {
			if facts.Files, err = src.Contents(ctx, repo, []string{path}); err != nil {
				return nil, err
			}
		}
	}
	if facts.OpenPRs, err = src.OpenPRs(ctx, repo); err != nil {
		return nil, err
	}
	if facts.Referencing, err = src.Timeline(ctx, repo, tickets); err != nil {
		return nil, err
	}

	if change == 0 {
		r.status, r.findings = rules.QuickfixStatus(facts, n)
		return r, nil
	}
	c := rules.Change(facts, change)
	r.change = &c
	r.findings = c.Findings // every finding about a slice ticket belongs to its change
	if change == n {
		r.status = c.Status
	} else {
		r.status = c.SliceStatus(n)
	}
	return r, nil
}

// statusJSON is a status object, or null for no status. A change ticket's
// status has no blockers, since a change is never Blocked.
func statusJSON(s *rules.Status, change bool) any {
	if s == nil {
		return nil
	}
	var reason any
	if s.CloseReason != "" {
		reason = s.CloseReason
	}
	out := map[string]any{"value": string(s.Value), "close_reason": reason, "open_prs": s.OpenPRs, "merged_prs": s.MergedPRs}
	if !change {
		out["blockers"] = s.Blockers
	}
	return out
}

// statusText is a status for people, with its PRs.
func statusText(s *rules.Status) string {
	if s == nil {
		return "none; see the findings"
	}
	var out string
	switch s.Value {
	case rules.StatusBlocked:
		out = "Blocked by " + strings.Join(s.Blockers, ", ")
	case rules.StatusClosed:
		out = "Closed"
		if s.CloseReason != "" {
			out += ", " + strings.ReplaceAll(s.CloseReason, "_", " ")
		}
	default:
		out = strings.ReplaceAll(string(s.Value), "_", " ")
		out = strings.ToUpper(out[:1]) + out[1:]
	}
	var prs []string
	for _, l := range []struct {
		name string
		ns   []int
	}{{"open PRs", s.OpenPRs}, {"merged PRs", s.MergedPRs}} {
		if len(l.ns) > 0 {
			var refs []string
			for _, n := range l.ns {
				refs = append(refs, fmt.Sprintf("#%d", n))
			}
			prs = append(prs, l.name+": "+strings.Join(refs, ", "))
		}
	}
	if len(prs) > 0 {
		out += " (" + strings.Join(prs, "; ") + ")"
	}
	return out
}

func (r *issueReport) json() map[string]any {
	out := map[string]any{"number": r.number, "kind": string(r.kind.Name), "status": statusJSON(r.status, r.kind.Name == rules.KindChange)}
	switch r.kind.Name {
	case rules.KindChange:
		out["folder"] = nil
		if r.change.Folder != "" {
			out["folder"] = r.change.Folder
		}
		out["slices"] = nil
		if r.change.Slices != nil {
			slices := []map[string]any{}
			for _, s := range r.change.Slices {
				row := map[string]any{"id": s.ID, "title": s.Title, "blocked_by": s.BlockedBy, "dropped": nil, "ticket": nil,
					"status": statusJSON(s.Status, false)}
				if s.Dropped != nil {
					row["dropped"] = *s.Dropped
				}
				if s.Ticket != 0 {
					row["ticket"] = s.Ticket
				}
				slices = append(slices, row)
			}
			out["slices"] = slices
		}
	case rules.KindSlice:
		out["change"] = r.kind.Change
		out["slice_id"] = r.kind.SliceID
		out["change_status"] = statusJSON(r.change.Status, true)
	}
	findings := []map[string]any{}
	for _, f := range r.findings {
		doc := map[string]any{"code": f.Code, "message": f.Message, "hint": f.Hint(), "issues": f.Issues, "prs": f.PRs,
			"folders": f.Folders, "slices": f.Slices, "changes": f.Changes, "quickfixes": f.Quickfixes}
		if f.Code == "design-invalid" {
			problems := []map[string]any{}
			for _, p := range f.Problems {
				var line any
				if p.Line != 0 {
					line = p.Line
				}
				problems = append(problems, map[string]any{"line": line, "message": p.Message})
			}
			doc["problems"] = problems
		}
		findings = append(findings, doc)
	}
	out["findings"] = findings
	return out
}

func (r *issueReport) text(w io.Writer) {
	switch r.kind.Name {
	case rules.KindChange:
		fmt.Fprintf(w, "#%d: change ticket\n", r.number)
		folder := r.change.Folder
		if folder == "" {
			folder = "none on the default branch"
		}
		fmt.Fprintf(w, "folder: %s\n", folder)
		fmt.Fprintf(w, "status: %s\n", statusText(r.status))
		switch {
		case r.change.Slices != nil:
			fmt.Fprintln(w, "slices:")
			for _, s := range r.change.Slices {
				ticket := "no ticket"
				if s.Ticket != 0 {
					ticket = fmt.Sprintf("#%d", s.Ticket)
				}
				blocked := "none"
				if len(s.BlockedBy) > 0 {
					blocked = strings.Join(s.BlockedBy, ", ")
				}
				fmt.Fprintf(w, "  %s %s: %s; blocked by: %s", s.ID, ticket, s.Title, blocked)
				if s.Dropped != nil {
					fmt.Fprintf(w, "; dropped: %s", *s.Dropped)
				}
				if s.Ticket != 0 {
					fmt.Fprintf(w, "; status: %s", statusText(s.Status))
				}
				fmt.Fprintln(w)
			}
		case r.change.Folder != "" && len(r.findings) == 0:
			fmt.Fprintln(w, "slices: none; the folder has no design.md")
		case r.change.Folder != "":
			fmt.Fprintln(w, "slices: none; see the findings")
		}
	case rules.KindSlice:
		fmt.Fprintf(w, "#%d: slice ticket %s of change #%d\n", r.number, r.kind.SliceID, r.kind.Change)
		fmt.Fprintf(w, "status: %s\n", statusText(r.status))
		fmt.Fprintf(w, "change #%d: %s\n", r.kind.Change, statusText(r.change.Status))
	case rules.KindQuickfix:
		fmt.Fprintf(w, "#%d: quickfix ticket\n", r.number)
		fmt.Fprintf(w, "status: %s\n", statusText(r.status))
	case rules.KindOutside:
		fmt.Fprintf(w, "#%d: outside ADP\n", r.number)
	default:
		fmt.Fprintf(w, "#%d: no kind; this issue needs attention\n", r.number)
	}
	if len(r.findings) > 0 {
		fmt.Fprintln(w, "needs attention:")
		for _, f := range r.findings {
			fmt.Fprintf(w, "  %s: %s\n", f.Code, f.Message)
			for _, p := range f.Problems {
				if p.Line != 0 {
					fmt.Fprintf(w, "    line %d: %s\n", p.Line, p.Message)
				} else {
					fmt.Fprintf(w, "    %s\n", p.Message)
				}
			}
			fmt.Fprintf(w, "    hint: %s\n", f.Hint())
		}
	}
}
