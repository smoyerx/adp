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
		Short: "Show an issue's kind",
		Long:  "adp list <N> shows issue #N's kind and, for a change ticket, its change folder on the default branch.\nRun it inside a clone of the repository. <N> may have a leading #.",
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
	number   int
	kind     rules.Kind
	folder   string           // change tickets only; "" when none
	slices   []rules.SliceRow // change tickets only; nil when no design is read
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

	// The change the issue is in, if any: its design gives the slices and
	// may give a finding about the change.
	change := 0
	switch r.kind.Name {
	case rules.KindChange:
		change = n
		if f, ok := rules.FolderOf(paths, n); ok {
			r.folder = f.Path
		}
	case rules.KindSlice:
		change = r.kind.Change
	}
	if change == 0 {
		return r, nil
	}
	if path := rules.DesignPath(paths, change); path != "" {
		if facts.Files, err = src.Contents(ctx, repo, []string{path}); err != nil {
			return nil, err
		}
	}
	slices, findings := rules.ChangeSlices(facts, change)
	r.findings = append(r.findings, findings...)
	if change == n {
		r.slices = slices
	}
	return r, nil
}

func (r *issueReport) json() map[string]any {
	out := map[string]any{"number": r.number, "kind": string(r.kind.Name)}
	switch r.kind.Name {
	case rules.KindChange:
		out["folder"] = nil
		if r.folder != "" {
			out["folder"] = r.folder
		}
		out["slices"] = nil
		if r.slices != nil {
			slices := []map[string]any{}
			for _, s := range r.slices {
				row := map[string]any{"id": s.ID, "title": s.Title, "blocked_by": s.BlockedBy, "dropped": nil, "ticket": nil}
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
	}
	findings := []map[string]any{}
	for _, f := range r.findings {
		doc := map[string]any{"code": f.Code, "message": f.Message, "hint": f.Hint(), "folders": f.Folders, "changes": f.Changes}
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
		folder := r.folder
		if folder == "" {
			folder = "none on the default branch"
		}
		fmt.Fprintf(w, "folder: %s\n", folder)
		switch {
		case r.slices != nil:
			fmt.Fprintln(w, "slices:")
			for _, s := range r.slices {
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
				fmt.Fprintln(w)
			}
		case r.folder != "" && len(r.findings) == 0:
			fmt.Fprintln(w, "slices: none; the folder has no design.md")
		case r.folder != "":
			fmt.Fprintln(w, "slices: none; see the findings")
		}
	case rules.KindSlice:
		fmt.Fprintf(w, "#%d: slice ticket %s of change #%d\n", r.number, r.kind.SliceID, r.kind.Change)
	case rules.KindQuickfix:
		fmt.Fprintf(w, "#%d: quickfix ticket\n", r.number)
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
