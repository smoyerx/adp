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

	"github.com/smoyerx/adp"
	"github.com/smoyerx/adp/internal/bundle"
	"github.com/smoyerx/adp/internal/grammar"
	"github.com/smoyerx/adp/internal/model"
	"github.com/smoyerx/adp/internal/plan"
	"github.com/smoyerx/adp/internal/reference"
	"github.com/smoyerx/adp/internal/rules"
)

// Result is what a run printed and its exit status.
type Result struct {
	Stdout string
	Stderr string
	Code   int
}

// Run runs adp with args. env is the process environment and stdin its
// standard input; src supplies the facts, and w makes the writes an apply
// run names.
func Run(ctx context.Context, args, env []string, stdin io.Reader, src model.Source, w model.Writer) Result {
	var stdout, stderr bytes.Buffer
	var asJSON bool
	if stdin == nil {
		stdin = strings.NewReader("")
	}
	root := newRoot(src, w, env, &asJSON)
	root.SetIn(stdin)
	root.SetArgs(args)
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	err := root.ExecuteContext(ctx)
	if err == nil {
		return Result{Stdout: stdout.String(), Stderr: stderr.String()}
	}
	// A failing adp check, or an adp pass-old-prs that couldn't post every
	// pass, answered: its report stands, with exit status 1.
	if errors.Is(err, errCheckFailed) || errors.Is(err, errPassesFailed) {
		return Result{Stdout: stdout.String(), Stderr: stderr.String(), Code: 1}
	}
	// No partial report: drop anything written before the error. The flag
	// may not have been parsed, so look for it in args too.
	stdout.Reset()
	if asJSON || wantsJSON(args) {
		if err := writeJSON(&stdout, envelope{Version: adp.Version(), Command: commandName(root, args), Error: errorJSON(err)}); err != nil {
			panic(err) // an error document has only envelope paths, which are always documented
		}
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
	Message string           `json:"message"`
	Code    string           `json:"code,omitempty"`
	Writes  []map[string]any `json:"writes,omitempty"`
	Reasons []map[string]any `json:"reasons,omitempty"`
}

// errorJSON is the error object: a message, and for the errors a skill acts
// on, a code and the writes or reasons concerned (#32's spec §2.9).
func errorJSON(err error) *errorDoc {
	doc := &errorDoc{Message: err.Error()}
	var changed *plan.WritePlanChangedError
	var failed *plan.WriteFailedError
	var refused *prRefusedError
	var downgrade *bundle.DowngradeError
	switch {
	case errors.As(err, &downgrade):
		doc.Code = CodeInstallDowngrade
	case errors.As(err, &refused):
		doc.Code = CodePRRefused
		for _, r := range refused.Reasons {
			doc.Reasons = append(doc.Reasons, map[string]any{"code": r.Code, "message": r.Message, "hint": r.Hint()})
		}
	case errors.As(err, &changed):
		doc.Code = CodeWritePlanChanged
		for _, r := range changed.Refusals {
			doc.Writes = append(doc.Writes, map[string]any{"write": writeJSONValue(r.Write), "reason": r.Reason})
		}
	case errors.As(err, &failed):
		doc.Code = CodeWriteFailed
		for i, w := range failed.Writes {
			doc.Writes = append(doc.Writes, map[string]any{"write": writeJSONValue(w), "made": failed.Made[i], "by_hand": failed.ByHand(i)})
		}
	}
	return doc
}

// loadReference loads the JSON reference document; a test may replace it.
var loadReference = reference.Load

// referenceBugError is a document's field with no description in the JSON
// reference document: a bug in adp (#94's design, The reference section).
type referenceBugError struct{ err error }

func (e *referenceBugError) Error() string {
	return fmt.Sprintf("bug in adp: its JSON reference document doesn't describe the output, so it printed none: %v. Any write the command made before this was made", e.err)
}

// writeJSON prints env with its reference section: version, command, result
// or error, then reference, whose keys are sorted, so the same document
// always gives the same bytes.
func writeJSON(w io.Writer, env envelope) error {
	doc, err := loadReference()
	if err != nil {
		return &referenceBugError{err}
	}
	section, err := doc.Section(env.Command, env)
	if err != nil {
		return &referenceBugError{err}
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false) // titles such as `adp list <N>` stay readable
	enc.SetIndent("", "  ")
	out := struct {
		envelope
		Reference map[string]string `json:"reference"`
	}{env, section}
	if err := enc.Encode(out); err != nil {
		panic(err) // only plain values are marshaled
	}
	_, err = w.Write(buf.Bytes())
	return err
}

func newRoot(src model.Source, w model.Writer, env []string, asJSON *bool) *cobra.Command {
	root := &cobra.Command{
		Use:   "adp",
		Short: "Answer ADP's questions about issues, changes and ADRs, and make ADP's writes",
		Long: `adp works out ADP kinds and statuses from GitHub and the default branch.
Its write commands, such as adp quickfix, print a write plan and write nothing; given
--apply and the writes a human confirmed, they work the write plan out again and make
those writes only if they still hold. adp pass-old-prs alone names no writes: given --apply,
it passes every PR that qualifies at that moment. adp pr opens a PR. adp install writes the skills
into a repository's directory; otherwise adp never changes the working tree, the index or
any ref.`,
		Version:       adp.Version(),
		SilenceErrors: true,
		SilenceUsage:  true,
		Args:          cobra.NoArgs,
	}
	root.SetVersionTemplate("{{.Version}}\n")
	root.CompletionOptions.DisableDefaultCmd = true
	root.PersistentFlags().BoolVar(asJSON, "json", false, "print one JSON document, with a reference section that describes each of its fields")
	var skillVersion string
	root.PersistentFlags().StringVar(&skillVersion, "skill-version", "", "for skills: the adp version the skill requires; given another version, the command refuses before doing anything")
	// Cobra runs this once, after parsing flags and arguments and before any
	// command's RunE, so a refusal reads and writes nothing (#103's design).
	root.PersistentPreRunE = func(cmd *cobra.Command, _ []string) error {
		if !cmd.Flags().Changed("skill-version") || skillVersion == adp.Version() {
			return nil
		}
		return fmt.Errorf("this adp is version %s, but --skill-version asks for %s: run .adp/install.sh at the repository's root, or install adp %s with the tool that manages it, then start a new session if this adp is still found", adp.Version(), skillVersion, skillVersion)
	}
	root.AddCommand(newList(src, asJSON), newCheck(src, env, asJSON), newQuickfix(src, w, asJSON), newCapture(src, w, asJSON), newImplement(src, w, asJSON), newCloseout(src, w, asJSON), newAbandon(src, w, asJSON), newPR(src, w, asJSON), newADR(src, asJSON), newSpec(src, w, asJSON), newDesign(src, asJSON), newTickets(src, w, asJSON), newPassOldPRs(src, w, asJSON), newInstall(asJSON))
	return root
}

func newList(src model.Source, asJSON *bool) *cobra.Command {
	var changes, adrs bool
	cmd := &cobra.Command{
		Use:   "list [<N> | --changes | --adrs [<scope>]]",
		Short: "Show open work, or an issue's kind and status",
		Long: `adp list shows the open work: every open change ticket, with its title, folder and its
slices' statuses; every open quickfix ticket, with its title and status; and everything that
needs attention. adp list --changes shows only the open change tickets, each with its title,
folder and status, or its findings in place of a status.

adp list <N> shows issue #N's title, kind and status, with the PRs that name it. For a change
ticket, it shows the change folder on the default branch and each slice with its ticket and
status; for a slice ticket, its change's status too; for a change or quickfix ticket, the ADRs
named for it (files <N>-*.md in any docs/adr/). <N> may have a leading #.

adp list --adrs lists every ADR on the default branch, with its scope, status and
superseded_by. Given a scope, it lists only the ADRs directly in <scope>/docs/adr/; "." is
the root docs/adr/.

Run it inside a clone of the repository.`,
		Args: func(_ *cobra.Command, args []string) error {
			if adrs && len(args) > 1 {
				return errors.New("adp list --adrs takes at most one scope")
			}
			if len(args) > 1 {
				return errors.New("adp list takes at most one issue number")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			var result any
			var text func(io.Writer)
			if adrs {
				if changes {
					return errors.New("--adrs and --changes can't be used together")
				}
				scope := ""
				if len(args) == 1 {
					scope = args[0]
				}
				list, err := listADRs(cmd.Context(), src, scope, len(args) == 1)
				if err != nil {
					return err
				}
				result = map[string]any{"adrs": adrsJSON(list)}
				text = func(w io.Writer) { writeADRs(w, list, "") }
			} else if len(args) == 0 {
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
				if err := writeJSON(cmd.OutOrStdout(), envelope{Version: adp.Version(), Command: "list", Result: result}); err != nil {
					return err
				}
			} else {
				text(cmd.OutOrStdout())
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&changes, "changes", false, "show only the open change tickets, each with its folder and status")
	cmd.Flags().BoolVar(&adrs, "adrs", false, "list the ADRs, or with a scope, only those in <scope>/docs/adr/")
	return cmd
}

// adr is an ADR with its frontmatter's values, "" for none.
type adr struct {
	grammar.ADR
	status, supersededBy string
}

// readADRs reads the frontmatter of the given ADRs, along with any other
// files, in one Contents call, and returns the ADRs and the other files.
func readADRs(ctx context.Context, src model.Source, repo model.Repo, list []grammar.ADR, others ...string) ([]adr, map[string][]byte, error) {
	paths := slices.Clone(others)
	for _, a := range list {
		paths = append(paths, a.Path)
	}
	out := []adr{}
	if len(paths) == 0 {
		return out, map[string][]byte{}, nil
	}
	files, err := src.Contents(ctx, repo, paths)
	if err != nil {
		return nil, nil, err
	}
	for _, a := range list {
		status, by := grammar.ParseADRFrontmatter(files[a.Path])
		out = append(out, adr{ADR: a, status: status, supersededBy: by})
	}
	return out, files, nil
}

// listADRs lists the ADRs on the default branch, or with hasScope, only
// those directly in <scope>/docs/adr/ (spec §2.7).
func listADRs(ctx context.Context, src model.Source, scope string, hasScope bool) ([]adr, error) {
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
	all := grammar.ADRs(paths)
	if hasScope {
		dir := strings.TrimSuffix(scope, "/")
		if dir == "." {
			dir = ""
		} else if dir == "" || !slices.ContainsFunc(paths, func(p string) bool { return strings.HasPrefix(p, dir+"/") }) {
			return nil, fmt.Errorf("%s isn't a directory on %s's head commit", scope, repo.DefaultBranch)
		}
		all = slices.DeleteFunc(all, func(a grammar.ADR) bool { return a.Scope != dir })
	}
	list, _, err := readADRs(ctx, src, repo, all)
	return list, err
}

func adrsJSON(list []adr) []map[string]any {
	str := func(s string) any {
		if s == "" {
			return nil
		}
		return s
	}
	out := []map[string]any{}
	for _, a := range list {
		out = append(out, map[string]any{"name": a.Name, "path": a.Path, "scope": str(a.Scope),
			"status": str(a.status), "superseded_by": str(a.supersededBy)})
	}
	return out
}

// writeADRs writes one line per ADR: its name, path and status.
func writeADRs(w io.Writer, list []adr, indent string) {
	if len(list) == 0 {
		fmt.Fprintf(w, "%sno ADRs\n", indent)
	}
	for _, a := range list {
		status := a.status
		switch {
		case status == "":
			status = "no status"
		case status == "superseded" && a.supersededBy != "":
			status = "superseded by " + a.supersededBy
		}
		fmt.Fprintf(w, "%s%s  %s  %s\n", indent, a.Name, a.Path, status)
	}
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
		changes = append(changes, map[string]any{"number": c.Number, "title": c.Title, "folder": folderJSON(c.Folder),
			"status": statusJSON(c.Status, true), "slices": slicesJSON(c.Slices)})
	}
	quickfixes := []map[string]any{}
	for _, q := range r.Quickfixes {
		quickfixes = append(quickfixes, map[string]any{"number": q.Number, "title": q.Title, "status": statusJSON(q.Status, true)})
	}
	return map[string]any{"changes": changes, "quickfixes": quickfixes, "findings": findingsJSON(r.Findings)}
}

func changesJSON(r *rules.OverviewReport) map[string]any {
	changes := []map[string]any{}
	for _, c := range r.Changes {
		changes = append(changes, map[string]any{"number": c.Number, "title": c.Title, "folder": folderJSON(c.Folder),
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
	fmt.Fprintf(w, "  #%d: %s; folder: %s; status: %s\n", c.Number, c.Title, folder, statusText(c.Status))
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
		fmt.Fprintf(w, "  #%d: %s; status: %s\n", q.Number, q.Title, statusText(q.Status))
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
			doc["problems"] = problemsJSON(f.Problems)
		}
		out = append(out, doc)
	}
	return out
}

// problemsJSON is a design-invalid or adr-invalid failure's problems.
func problemsJSON(ps []grammar.Problem) []map[string]any {
	out := []map[string]any{}
	for _, p := range ps {
		var line any
		if p.Line != 0 {
			line = p.Line
		}
		out = append(out, map[string]any{"line": line, "message": p.Message})
	}
	return out
}

type issueReport struct {
	number int
	title  string // the issue's current title
	kind   rules.Kind
	state  string        // "open" or "closed"
	status *rules.Status // nil when the issue has no status
	// prs is the PRs that name a change, slice or quickfix ticket, whatever
	// its status; nil for any other issue.
	prs *rules.TicketPRs
	// tickets is a change ticket's slice tickets; nil for any other issue.
	tickets []ticketRow
	// change is the change report for a change ticket, or a slice ticket's
	// change; nil otherwise.
	change   *rules.ChangeReport
	findings []rules.Finding
	adrs     []adr // the ADRs named for a change or quickfix ticket
}

// ticketRow is one of a change's slice tickets, with its PRs.
type ticketRow struct {
	number  int
	sliceID string
	state   string
	prs     rules.TicketPRs
}

// readIssue reads what adp list <N> reads for issue n (#1's spec §2.4):
// the issue, its parent and siblings, the default branch's paths, and, for
// an ADP ticket, its change's design.md, the open PRs and the PRs that
// cross-reference its tickets; for any other issue, the open PRs. It also
// returns the ADRs named for a change or quickfix ticket.
func readIssue(ctx context.Context, src model.Source, n int) (*model.Facts, []adr, error) {
	return readIssueWith(ctx, src, n, false)
}

// readIssueWith is readIssue, also reading, with spec, the spec.md of a
// change ticket's change, for adp closeout.
func readIssueWith(ctx context.Context, src model.Source, n int, spec bool) (*model.Facts, []adr, error) {
	if err := src.RequireClone(ctx); err != nil {
		return nil, nil, err
	}
	repo, err := src.Repo(ctx)
	if err != nil {
		return nil, nil, err
	}
	issues, err := src.Issues(ctx, repo, []int{n})
	if err != nil {
		return nil, nil, err
	}
	paths, err := src.Tree(ctx, repo)
	if err != nil {
		return nil, nil, err
	}
	facts := &model.Facts{Repo: repo, Issues: issues, Paths: paths}

	// The tickets whose PRs give the status: a quickfix ticket, or the
	// change ticket the issue is or is in, with its sub-issues. Any other
	// issue has no status, but open PRs can still give findings about it.
	var tickets []int
	change := 0
	switch kind := rules.KindOf(facts, n); kind.Name {
	case rules.KindQuickfix:
		tickets = []int{n}
	case rules.KindChange:
		change = n
	case rules.KindSlice:
		change = kind.Change
	default:
		if facts.OpenPRs, err = src.OpenPRs(ctx, repo); err != nil {
			return nil, nil, err
		}
		return facts, nil, nil
	}
	var design []string
	if change != 0 {
		tickets = append([]int{change}, issues[change].SubIssues...)
		if path := rules.DesignPath(paths, change); path != "" {
			design = []string{path}
		}
		if folder, ok := rules.FolderOf(paths, change); ok && spec && change == n {
			design = append(design, folder.Path+"spec.md")
		}
	}
	// A change or quickfix ticket's ADRs, read with its design.md.
	named := []grammar.ADR{}
	if change == n || change == 0 {
		named = rules.NamedFor(paths, n)
	}
	var adrs []adr
	if adrs, facts.Files, err = readADRs(ctx, src, repo, named, design...); err != nil {
		return nil, nil, err
	}
	if facts.OpenPRs, err = src.OpenPRs(ctx, repo); err != nil {
		return nil, nil, err
	}
	if facts.Referencing, err = src.Timeline(ctx, repo, tickets); err != nil {
		return nil, nil, err
	}
	return facts, adrs, nil
}

func listIssue(ctx context.Context, src model.Source, n int) (*issueReport, error) {
	facts, adrs, err := readIssue(ctx, src, n)
	if err != nil {
		return nil, err
	}
	r := &issueReport{number: n, title: facts.Issues[n].Title, kind: rules.KindOf(facts, n), state: strings.ToLower(facts.Issues[n].State),
		findings: []rules.Finding{}, adrs: adrs}
	change := 0
	switch r.kind.Name {
	case rules.KindQuickfix:
	case rules.KindChange:
		change = n
	case rules.KindSlice:
		change = r.kind.Change
	default:
		for _, f := range rules.Findings(facts) {
			if slices.Contains(f.Issues, n) {
				r.findings = append(r.findings, f)
			}
		}
		return r, nil
	}

	prs := rules.PRsNaming(facts, n)
	r.prs = &prs
	if change == 0 {
		r.status, r.findings = rules.QuickfixStatus(facts, n)
		return r, nil
	}
	if change == n {
		r.tickets = []ticketRow{}
		for _, t := range rules.SliceTickets(facts, n) {
			r.tickets = append(r.tickets, ticketRow{number: t, sliceID: rules.KindOf(facts, t).SliceID,
				state: strings.ToLower(facts.Issues[t].State), prs: rules.PRsNaming(facts, t)})
		}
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
	out := map[string]any{"number": r.number, "title": r.title, "kind": string(r.kind.Name), "state": r.state,
		"status": statusJSON(r.status, r.kind.Name == rules.KindChange)}
	if r.prs != nil {
		out["prs"] = prsJSON(*r.prs)
	}
	if r.tickets != nil {
		tickets := []map[string]any{}
		for _, t := range r.tickets {
			tickets = append(tickets, map[string]any{"number": t.number, "slice_id": t.sliceID, "state": t.state, "prs": prsJSON(t.prs)})
		}
		out["tickets"] = tickets
	}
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
	if r.kind.Name == rules.KindChange || r.kind.Name == rules.KindQuickfix {
		out["adrs"] = adrsJSON(r.adrs)
	}
	return out
}

func prsJSON(p rules.TicketPRs) map[string]any {
	return map[string]any{"open": p.Open, "merged": p.Merged}
}

// prsText is the PRs that name a ticket, for people.
func prsText(p rules.TicketPRs) string {
	var parts []string
	for _, l := range []struct {
		name string
		ns   []int
	}{{"open", p.Open}, {"merged", p.Merged}} {
		if len(l.ns) > 0 {
			var ns []string
			for _, n := range l.ns {
				ns = append(ns, fmt.Sprintf("#%d", n))
			}
			parts = append(parts, l.name+" "+strings.Join(ns, ", "))
		}
	}
	if len(parts) == 0 {
		return "none"
	}
	return strings.Join(parts, "; ")
}

func (r *issueReport) text(w io.Writer) {
	switch r.kind.Name {
	case rules.KindChange:
		fmt.Fprintf(w, "#%d: change ticket\n", r.number)
	case rules.KindSlice:
		fmt.Fprintf(w, "#%d: slice ticket %s of change #%d\n", r.number, r.kind.SliceID, r.kind.Change)
	case rules.KindQuickfix:
		fmt.Fprintf(w, "#%d: quickfix ticket\n", r.number)
	case rules.KindOutside:
		fmt.Fprintf(w, "#%d: outside ADP\n", r.number)
	default:
		fmt.Fprintf(w, "#%d: no kind; this issue needs attention\n", r.number)
	}
	fmt.Fprintf(w, "title: %s\n", r.title)
	switch r.kind.Name {
	case rules.KindChange:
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
		fmt.Fprintf(w, "status: %s\n", statusText(r.status))
		fmt.Fprintf(w, "change #%d: %s\n", r.kind.Change, statusText(r.change.Status))
	case rules.KindQuickfix:
		fmt.Fprintf(w, "status: %s\n", statusText(r.status))
	}
	fmt.Fprintf(w, "state: %s\n", r.state)
	if r.prs != nil && r.status == nil {
		fmt.Fprintf(w, "PRs naming it: %s\n", prsText(*r.prs))
	}
	if r.tickets != nil {
		if len(r.tickets) == 0 {
			fmt.Fprintln(w, "slice tickets: none")
		} else {
			fmt.Fprintln(w, "slice tickets:")
			for _, t := range r.tickets {
				fmt.Fprintf(w, "  #%d %s: %s; PRs naming it: %s\n", t.number, t.sliceID, t.state, prsText(t.prs))
			}
		}
	}
	if r.kind.Name == rules.KindChange || r.kind.Name == rules.KindQuickfix {
		if len(r.adrs) == 0 {
			fmt.Fprintln(w, "ADRs: none")
		} else {
			fmt.Fprintln(w, "ADRs:")
			writeADRs(w, r.adrs, "  ")
		}
	}
	if len(r.findings) > 0 {
		fmt.Fprintln(w, "needs attention:")
		writeFindings(w, r.findings, "  ")
	}
}
