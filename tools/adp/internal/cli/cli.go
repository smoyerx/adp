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
	var changes bool
	cmd := &cobra.Command{
		Use:   "list [<N>]",
		Short: "Show open work, or an issue's kind and status",
		Long: `adp list shows the open work: every open change ticket, with its folder and its slices'
statuses; every open quickfix ticket, with its status; and everything that needs attention.
adp list --changes shows only the open change tickets, each with its folder and status, or
its findings in place of a status.

adp list <N> shows issue #N's kind and status, with the PRs that name it. For a change ticket,
it shows the change folder on the default branch and each slice with its ticket and status; for a
slice ticket, its change's status too. <N> may have a leading #.

Run it inside a clone of the repository.`,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) > 1 {
				return errors.New("adp list takes at most one issue number")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			var result any
			var text func(io.Writer)
			if len(args) == 0 {
				report, err := listOverview(cmd.Context(), src)
				if err != nil {
					return err
				}
				if changes {
					result, text = changesJSON(report), func(w io.Writer) { changesText(w, report) }
				} else {
					result, text = overviewJSON(report), func(w io.Writer) { overviewText(w, report) }
				}
			} else {
				if changes {
					return errors.New("--changes takes no issue number")
				}
				n, ok := grammar.ParseIssueNumber(args[0])
				if !ok {
					return fmt.Errorf("%q isn't an issue number", args[0])
				}
				report, err := listIssue(cmd.Context(), src, n)
				if err != nil {
					return err
				}
				result, text = report.json(), report.text
			}
			if *asJSON {
				writeJSON(cmd.OutOrStdout(), envelope{Version: adp.Version(), Command: "list", Result: result})
			} else {
				text(cmd.OutOrStdout())
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&changes, "changes", false, "show only the open change tickets, each with its folder and status")
	return cmd
}

// listOverview reads what spec §2.4 lists and works out the open work.
func listOverview(ctx context.Context, src model.Source) (*rules.OverviewReport, error) {
	if err := src.RequireClone(ctx); err != nil {
		return nil, err
	}
	repo, err := src.Repo(ctx)
	if err != nil {
		return nil, err
	}
	paths, err := src.Tree(ctx, repo)
	if err != nil {
		return nil, err
	}
	prs, err := src.OpenPRs(ctx, repo)
	if err != nil {
		return nil, err
	}
	// Every change folder's issue, and each issue an open PR names.
	wanted := map[int]bool{}
	var designs []string
	for _, folder := range grammar.ChangeFolders(paths) {
		wanted[folder.Number] = true
		if folder.HasDesign {
			designs = append(designs, folder.Path+"design.md")
		}
	}
	for _, pr := range prs {
		if line := grammar.ParseTicketLine(pr.Body); line.Status == grammar.LineValid && !line.None {
			wanted[line.Number] = true
		}
	}
	numbers := make([]int, 0, len(wanted))
	for n := range wanted {
		numbers = append(numbers, n)
	}
	slices.Sort(numbers)
	issues, notIssues, err := src.Overview(ctx, repo, numbers)
	if err != nil {
		return nil, err
	}
	facts := &model.Facts{Repo: repo, Issues: issues, Paths: paths, OpenPRs: prs, NotIssues: notIssues}
	if len(designs) > 0 {
		if facts.Files, err = src.Contents(ctx, repo, designs); err != nil {
			return nil, err
		}
	}
	if facts.Referencing, err = src.Timeline(ctx, repo, rules.OpenTickets(facts)); err != nil {
		return nil, err
	}
	report := rules.Overview(facts)
	return &report, nil
}

func folderJSON(folder string) any {
	if folder == "" {
		return nil
	}
	return folder
}

func overviewJSON(r *rules.OverviewReport) map[string]any {
	changes := []map[string]any{}
	for _, c := range r.Changes {
		changes = append(changes, map[string]any{"number": c.Number, "folder": folderJSON(c.Folder),
			"status": statusJSON(c.Status, true), "slices": slicesJSON(c.Slices)})
	}
	quickfixes := []map[string]any{}
	for _, q := range r.Quickfixes {
		quickfixes = append(quickfixes, map[string]any{"number": q.Number, "status": statusJSON(q.Status, true)})
	}
	return map[string]any{"changes": changes, "quickfixes": quickfixes, "findings": findingsJSON(r.Findings)}
}

func changesJSON(r *rules.OverviewReport) map[string]any {
	changes := []map[string]any{}
	for _, c := range r.Changes {
		changes = append(changes, map[string]any{"number": c.Number, "folder": folderJSON(c.Folder),
			"status": statusJSON(c.Status, true), "findings": findingsJSON(c.Findings)})
	}
	return map[string]any{"changes": changes}
}

// changeLine is an overview's line for a change ticket.
func changeLine(w io.Writer, c rules.OverviewChange) {
	folder := c.Folder
	if folder == "" {
		folder = "no folder on the default branch"
	}
	fmt.Fprintf(w, "  #%d: %s; status: %s\n", c.Number, folder, statusText(c.Status))
}

func overviewText(w io.Writer, r *rules.OverviewReport) {
	fmt.Fprintln(w, "changes:")
	if len(r.Changes) == 0 {
		fmt.Fprintln(w, "  none open")
	}
	for _, c := range r.Changes {
		changeLine(w, c)
		writeSlices(w, c.Slices, "    ")
	}
	fmt.Fprintln(w, "quickfixes:")
	if len(r.Quickfixes) == 0 {
		fmt.Fprintln(w, "  none open")
	}
	for _, q := range r.Quickfixes {
		fmt.Fprintf(w, "  #%d: %s\n", q.Number, statusText(q.Status))
	}
	if len(r.Findings) == 0 {
		fmt.Fprintln(w, "needs attention: nothing")
		return
	}
	fmt.Fprintln(w, "needs attention:")
	writeFindings(w, r.Findings, "  ")
}

func changesText(w io.Writer, r *rules.OverviewReport) {
	fmt.Fprintln(w, "changes:")
	if len(r.Changes) == 0 {
		fmt.Fprintln(w, "  none open")
	}
	for _, c := range r.Changes {
		changeLine(w, c)
		if len(c.Findings) > 0 {
			fmt.Fprintln(w, "    needs attention:")
			writeFindings(w, c.Findings, "      ")
		}
	}
}

// writeSlices writes one line per slice, each with its ticket and status.
func writeSlices(w io.Writer, rows []rules.SliceRow, indent string) {
	for _, s := range rows {
		ticket := "no ticket"
		if s.Ticket != 0 {
			ticket = fmt.Sprintf("#%d", s.Ticket)
		}
		blocked := "none"
		if len(s.BlockedBy) > 0 {
			blocked = strings.Join(s.BlockedBy, ", ")
		}
		fmt.Fprintf(w, "%s%s %s: %s; blocked by: %s", indent, s.ID, ticket, s.Title, blocked)
		if s.Dropped != nil {
			fmt.Fprintf(w, "; dropped: %s", *s.Dropped)
		}
		if s.Ticket != 0 {
			fmt.Fprintf(w, "; status: %s", statusText(s.Status))
		}
		fmt.Fprintln(w)
	}
}

// writeFindings writes each finding with its problems and its hint.
func writeFindings(w io.Writer, fs []rules.Finding, indent string) {
	for _, f := range fs {
		fmt.Fprintf(w, "%s%s: %s\n", indent, f.Code, f.Message)
		for _, p := range f.Problems {
			if p.Line != 0 {
				fmt.Fprintf(w, "%s  line %d: %s\n", indent, p.Line, p.Message)
			} else {
				fmt.Fprintf(w, "%s  %s\n", indent, p.Message)
			}
		}
		fmt.Fprintf(w, "%s  hint: %s\n", indent, f.Hint())
	}
}

// slicesJSON is a change's slices, or null when there is no design to read.
func slicesJSON(rows []rules.SliceRow) any {
	if rows == nil {
		return nil
	}
	out := []map[string]any{}
	for _, s := range rows {
		row := map[string]any{"id": s.ID, "title": s.Title, "blocked_by": s.BlockedBy, "dropped": nil, "ticket": nil,
			"status": statusJSON(s.Status, false)}
		if s.Dropped != nil {
			row["dropped"] = *s.Dropped
		}
		if s.Ticket != 0 {
			row["ticket"] = s.Ticket
		}
		out = append(out, row)
	}
	return out
}

func findingsJSON(fs []rules.Finding) []map[string]any {
	out := []map[string]any{}
	for _, f := range fs {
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
		out = append(out, doc)
	}
	return out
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

// statusJSON is a status object, or null for no status. With unblocked it
// has no blockers: a change is never Blocked, and in the overview neither
// is a quickfix.
func statusJSON(s *rules.Status, unblocked bool) any {
	if s == nil {
		return nil
	}
	var reason any
	if s.CloseReason != "" {
		reason = s.CloseReason
	}
	out := map[string]any{"value": string(s.Value), "close_reason": reason, "open_prs": s.OpenPRs, "merged_prs": s.MergedPRs}
	if !unblocked {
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
		out["folder"] = folderJSON(r.change.Folder)
		out["slices"] = slicesJSON(r.change.Slices)
	case rules.KindSlice:
		out["change"] = r.kind.Change
		out["slice_id"] = r.kind.SliceID
		out["change_status"] = statusJSON(r.change.Status, true)
	}
	out["findings"] = findingsJSON(r.findings)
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
			writeSlices(w, r.change.Slices, "  ")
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
		writeFindings(w, r.findings, "  ")
	}
}
