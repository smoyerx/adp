package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/smoyerx/adp/internal/model"
	"github.com/smoyerx/adp/internal/plan"
)

// The fake is also the Writer (#32's design, Scenario seam): it records each
// call in order, applies it to its facts, and can fail the nth call.

func (f *fake) record(call string) error {
	f.calls = append(f.calls, call)
	if len(f.calls) == f.failAt {
		return errors.New("GitHub said no")
	}
	return nil
}

func (f *fake) CreateIssue(_ context.Context, _ model.Repo, issue model.NewIssue) (int, error) {
	call := fmt.Sprintf("create %s|%s|%s", issue.Title, issue.Body, issue.Label)
	if issue.Parent != 0 {
		call += fmt.Sprintf("|parent #%d", issue.Parent)
	}
	if err := f.record(call); err != nil {
		return 0, err
	}
	n := 0
	for i := range f.facts.Issues {
		n = max(n, i)
	}
	for i := range f.prs {
		n = max(n, i)
	}
	if issue.Label == "" {
		f.issue(n+1, issue.Body)
	} else {
		f.issue(n+1, issue.Body, issue.Label)
	}
	f.facts.Issues[n+1].Title = issue.Title
	if issue.Parent != 0 {
		f.link(issue.Parent, n+1)
	}
	return n + 1, nil
}

// AddBlockedBy records the edge; ADP never reads native dependencies, so
// the facts don't change.
func (f *fake) AddBlockedBy(_ context.Context, _ model.Repo, issue, blocker int) error {
	return f.record(fmt.Sprintf("block #%d by #%d", issue, blocker))
}

func (f *fake) AddLabel(_ context.Context, _ model.Repo, n int, label string) error {
	if err := f.record(fmt.Sprintf("label #%d %s", n, label)); err != nil {
		return err
	}
	f.facts.Issues[n].Labels = append(f.facts.Issues[n].Labels, label)
	return nil
}

func (f *fake) Assign(_ context.Context, _ model.Repo, n int) error {
	if err := f.record(fmt.Sprintf("assign #%d", n)); err != nil {
		return err
	}
	i := f.facts.Issues[n]
	i.Assignees = append(i.Assignees, f.viewer)
	return nil
}

// PostStatus records the status, and the commit then has it.
func (f *fake) PostStatus(_ context.Context, _ model.Repo, commit, name, description string) error {
	if err := f.record(fmt.Sprintf("status %s on %s|%s", name, commit, description)); err != nil {
		return err
	}
	r := f.results[commit]
	r.Status = "SUCCESS"
	f.results[commit] = r
	return nil
}

// writeWant is what a write row expects.
type writeWant struct {
	plan    []string    // run first, as the write plan the apply follows; it must have writes
	between func(*fake) // then this changes the state, before the row's run

	stdin    string // standard input
	bodyFile string // the text of the file F in args

	// A write plan: its target as targetSummary gives it, and its writes,
	// reports ("#N code") and findings (codes).
	target   string
	writes   []string
	reports  []string
	findings []string

	made []string // an apply result's writes made
	url  string   // adp capture's apply result: the new issue's url, checked when not ""

	errCode   string   // an error's code
	errWrites []string // its writes, as errWriteSummary gives them

	wrote []string // the Writer's calls; none when nil

	// A write plan's warnings ("code ann" or "code #40"), and adp
	// implement's change as changeSummary gives it, checked when not "".
	warnings []string
	change   string
	// adp implement's and adp quickfix's write plan: the issue's text, as
	// issueText gives it, checked when not "".
	issueText string
	// Each issue's assignees after the run, when not nil.
	assignees map[int][]string

	// adp closeout: the write plan's acceptance criteria, as
	// criteriaSummary gives them, checked when not ""; each close's merged
	// PRs, by issue; text the change's closing comment holds, in the write
	// plan, or as posted by an apply run; and the same text in a
	// write-failed error's comment write.
	criteria  string
	mergedPRs map[int][]int
	comment   []string
	errBody   []string
	// Each issue's state after the run, "OPEN" or "CLOSED <reason>".
	states map[int]string
	// A write plan run after the row's run, and its writes.
	rerun, rerunWrites []string

	// adp abandon's write plan: its stops ("#N code #PR…"), merged
	// entries ("#N state #PR…") and ADR names, checked whole.
	stops, merged, adrs []string

	// adp adr's evidence, as adrEvidence gives it, or adp spec's, as
	// specEvidence gives it, or adp design's, as designEvidence gives it;
	// checked for every adr, spec and design row.
	evidence string

	// adp tickets' write plan: each create as "<slice>|<title>|<body>",
	// checked when not nil.
	creates []string

	// adp spec's apply result: its folder_name, checked when not "".
	folderName string
	// Text the text output holds.
	text []string
	// Each issue's labels after the run, when not nil.
	labels map[int][]string
}

// writeRow is a row for a write command, args[0]: quickfix or implement.
func writeRow(id string, given func(*fake), args []string, w writeWant) row {
	return row{id: id, given: given, args: args, write: &w}
}

// adoptAndAssign30 is adp quickfix 30's writes, planned or made.
var adoptAndAssign30 = []string{"add adp:quickfix to #30", "assign the current user to #30"}

// The write plan of each row is checked whole: no writes, reports, warnings
// or findings unless listed.
var quickfixRows = []row{
	// #355's spec §3.1.
	writeRow("BQ1", nil, []string{"quickfix"}, writeWant{target: "null", reports: []string{"- no-issue"}, issueText: "null|null",
		text: []string{"write one with `capture` first"}}),
	writeRow("BQ2", nil, []string{"quickfix", "30"},
		writeWant{target: "#30 outside open none", writes: adoptAndAssign30}),
	writeRow("BQ2/apply", nil, []string{"quickfix", "30", "--apply", "--adopt", "--assign"},
		writeWant{plan: []string{"quickfix", "30"}, made: adoptAndAssign30, wrote: []string{"label #30 adp:quickfix", "assign #30"},
			labels: map[int][]string{30: {model.LabelQuickfix}}, assignees: map[int][]string{30: {"me"}}, issueText: "missing|missing",
			rerun: []string{"quickfix", "30"}, rerunWrites: []string{}}),
	writeRow("BQ2/assigned", assignees(30, "me"), []string{"quickfix", "30"},
		writeWant{target: "#30 outside open none", writes: []string{"add adp:quickfix to #30"}}),
	writeRow("BQ2/assigned-apply", assignees(30, "me"), []string{"quickfix", "30", "--apply", "--adopt"},
		writeWant{plan: []string{"quickfix", "30"}, made: []string{"add adp:quickfix to #30"}, wrote: []string{"label #30 adp:quickfix"}}),
	writeRow("BQ2/named-by-pr", func(f *fake) { f.openPR(40, "ADP-Ticket: #30") }, []string{"quickfix", "30"},
		writeWant{target: "#30 outside open none", writes: adoptAndAssign30, findings: []string{"pr-names-outside-adp"}}),
	writeRow("BQ3", nil, []string{"quickfix", "20"},
		writeWant{target: "#20 quickfix open ready_to_start", writes: []string{"assign the current user to #20"}}),
	writeRow("BQ3/apply", nil, []string{"quickfix", "20", "--apply", "--assign"},
		writeWant{plan: []string{"quickfix", "20"}, made: []string{"assign the current user to #20"}, wrote: []string{"assign #20"},
			assignees: map[int][]string{20: {"me"}}}),
	writeRow("BQ4", assignees(20, "me"), []string{"quickfix", "20"}, writeWant{target: "#20 quickfix open ready_to_start"}),
	writeRow("BQ5", assignees(20, "ann"), []string{"quickfix", "20"},
		writeWant{target: "#20 quickfix open ready_to_start", writes: []string{"assign the current user to #20"},
			warnings: []string{"assigned-to-other ann"}}),
	writeRow("BQ6", func(f *fake) { f.openPR(40, "ADP-Ticket: #20") }, []string{"quickfix", "20"},
		writeWant{target: "#20 quickfix open in_progress", writes: []string{"assign the current user to #20"},
			warnings: []string{"open-pr #40"}}),
	writeRow("BQ7", nil, []string{"quickfix", "--adr"}, writeWant{target: "null", reports: []string{"- no-issue"}}),
	writeRow("BQ7/30", assignees(30, "ann"), []string{"quickfix", "30", "--adr"},
		writeWant{target: "#30 outside open none", writes: []string{"add adp:quickfix to #30"}}),
	writeRow("BQ7/30-apply", nil, []string{"quickfix", "30", "--adr", "--apply", "--adopt"},
		writeWant{plan: []string{"quickfix", "30", "--adr"}, made: []string{"add adp:quickfix to #30"}, wrote: []string{"label #30 adp:quickfix"},
			assignees: map[int][]string{30: {}}}),
	writeRow("BQ7/20", assignees(20, "ann"), []string{"quickfix", "20", "--adr"}, writeWant{target: "#20 quickfix open ready_to_start"}),
	writeRow("BQ12", nil, []string{"quickfix", "30", "--apply", "--adopt", "--assign"},
		writeWant{plan: []string{"quickfix", "30"}, between: func(f *fake) { f.closeIssue(30, "COMPLETED") },
			errCode: "write-plan-changed", errWrites: []string{"add adp:quickfix to #30 | #30 is closed", "assign the current user to #30 | #30 is closed"}}),
	{id: "BQ14/quickfix", args: []string{"quickfix", "--apply", "--create"}, errMsg: "unknown flag: --create"},

	writeRow("Q4/10", nil, []string{"quickfix", "10"}, writeWant{target: "#10 change open in_progress", reports: []string{"#10 already-adp-ticket"}}),
	writeRow("Q4/11", nil, []string{"quickfix", "11"}, writeWant{target: "#11 slice open ready_to_start", reports: []string{"#11 already-adp-ticket"}}),
	writeRow("Q5", func(f *fake) { f.closeIssue(30, "COMPLETED") }, []string{"quickfix", "30"},
		writeWant{target: "#30 outside closed none", reports: []string{"#30 closed-stays-closed"}}),
	writeRow("Q6", func(f *fake) { f.mergedPR(41, 20) }, []string{"quickfix", "20", "--adr"},
		writeWant{target: "#20 quickfix open ready_to_close", reports: []string{"#20 quickfix-named-by-pr"}}),
	writeRow("Q7", nil, []string{"quickfix", "20", "--adr"}, writeWant{target: "#20 quickfix open ready_to_start"}),
	writeRow("Q8", func(f *fake) { f.facts.Issues[30].Labels = []string{model.LabelChange, model.LabelQuickfix} }, []string{"quickfix", "30"},
		writeWant{target: "#30 none open none", findings: []string{"both-labels"}}),
	writeRow("Q10", nil, []string{"quickfix", "30", "--apply", "--adopt", "--assign"},
		writeWant{plan: []string{"quickfix", "30"}, between: func(f *fake) { f.facts.Issues[30].Labels = []string{model.LabelChange} },
			errCode: "write-plan-changed", errWrites: []string{"add adp:quickfix to #30 | #30 is already an ADP ticket (a change ticket)",
				"assign the current user to #30 | #30 is already an ADP ticket (a change ticket)"}}),
	writeRow("Q10/quickfix", nil, []string{"quickfix", "30", "--apply", "--adopt", "--assign"},
		writeWant{plan: []string{"quickfix", "30"}, between: func(f *fake) { f.facts.Issues[30].Labels = []string{model.LabelQuickfix} },
			errCode: "write-plan-changed", errWrites: []string{"add adp:quickfix to #30 | the write plan doesn't make this write"}}),
	writeRow("Q12", withText(30, "Refund flow", "Customers can't get refunds."), []string{"quickfix", "30"},
		writeWant{target: "#30 outside open none", writes: adoptAndAssign30, issueText: "Refund flow|Customers can't get refunds."}),
	writeRow("Q12/quickfix", withText(20, "Fix the typo", "In the README."), []string{"quickfix", "20"},
		writeWant{target: "#20 quickfix open ready_to_start", writes: []string{"assign the current user to #20"}, issueText: "Fix the typo|In the README."}),
	writeRow("Q12/empty-body", withText(20, "Fix the typo", ""), []string{"quickfix", "20"},
		writeWant{target: "#20 quickfix open ready_to_start", writes: []string{"assign the current user to #20"}, issueText: "Fix the typo|"}),
	writeRow("Q14", nil, []string{"quickfix", "10"},
		writeWant{target: "#10 change open in_progress", reports: []string{"#10 already-adp-ticket"}, issueText: "null|null"}),
	writeRow("Q14/adr", func(f *fake) { f.mergedPR(41, 20) }, []string{"quickfix", "20", "--adr"},
		writeWant{target: "#20 quickfix open ready_to_close", reports: []string{"#20 quickfix-named-by-pr"}, issueText: "null|null"}),
	writeRow("Q14/finding", func(f *fake) { f.facts.Issues[30].Labels = []string{model.LabelChange, model.LabelQuickfix} }, []string{"quickfix", "30"},
		writeWant{target: "#30 none open none", findings: []string{"both-labels"}, issueText: "null|null"}),
	writeRow("Q/assign-not-named", nil, []string{"quickfix", "30", "--apply", "--adopt"},
		writeWant{plan: []string{"quickfix", "30"}, errCode: "write-plan-changed",
			errWrites: []string{"assign the current user to #30 | the write plan makes this write, but it was not named"}}),
	writeRow("Q/adopt-not-named", nil, []string{"quickfix", "30", "--apply", "--assign"},
		writeWant{plan: []string{"quickfix", "30"}, errCode: "write-plan-changed",
			errWrites: []string{"add adp:quickfix to #30 | the write plan makes this write, but it was not named"}}),
	writeRow("Q/assign-fails-after-label", func(f *fake) { f.failAt = 2 }, []string{"quickfix", "30", "--apply", "--adopt", "--assign"},
		writeWant{plan: []string{"quickfix", "30"}, errCode: "write-failed",
			errWrites: []string{"add adp:quickfix to #30 | made", "assign the current user to #30 | not made"},
			wrote:     []string{"label #30 adp:quickfix", "assign #30"},
			rerun:     []string{"quickfix", "30"}, rerunWrites: []string{"assign the current user to #30"}}),
	{id: "Q11/5", args: []string{"quickfix", "5"}, errMsg: "#5 is a pull request, not an issue"},
	{id: "Q11/99", args: []string{"quickfix", "99"}, errMsg: "#99 isn't an issue in this repository"},
	{id: "Q11/99-apply", args: []string{"quickfix", "99", "--apply", "--adopt"}, errMsg: "#99 isn't an issue in this repository"},
	{id: "Q/not-a-number", args: []string{"quickfix", "x"}, errMsg: `"x" isn't an issue number`},
	{id: "Q/two-numbers", args: []string{"quickfix", "20", "30"}, errMsg: "adp quickfix takes at most one issue number"},
	{id: "Q/adopt-without-apply", args: []string{"quickfix", "30", "--adopt"}, errMsg: "go only with --apply"},
	{id: "Q/assign-without-apply", args: []string{"quickfix", "30", "--assign"}, errMsg: "go only with --apply"},
	{id: "Q/assign-with-adr", args: []string{"quickfix", "30", "--adr", "--apply", "--adopt", "--assign"}, errMsg: "--assign doesn't go with --adr"},
	{id: "Q/apply-naming-nothing", args: []string{"quickfix", "30", "--apply"}, errMsg: "--apply needs the writes to make: --adopt, --assign or both"},
	{id: "Q/adopt-without-number", args: []string{"quickfix", "--apply", "--adopt"}, errMsg: "--apply needs an issue number"},
	{id: "Q/assign-without-number", args: []string{"quickfix", "--apply", "--assign"}, errMsg: "--apply needs an issue number"},
}

// writeSummary is a write object as plan.Write's String gives it.
func writeSummary(v any) string {
	m, _ := v.(map[string]any)
	w := plan.Write{Op: plan.Op(fmt.Sprint(m["op"]))}
	if n, ok := m["issue"].(float64); ok {
		w.Issue = int(n)
	}
	w.Label, _ = m["label"].(string)
	if r, ok := m["reason"].(string); ok {
		w.Reason = model.CloseReason(strings.ToUpper(r))
	}
	w.Change, _ = m["change"].(bool)
	if n, ok := m["parent"].(float64); ok {
		w.Parent = int(n)
	}
	if n, ok := m["blocker"].(float64); ok {
		w.Blocker = int(n)
	}
	w.Slice, _ = m["slice"].(string)
	w.BlockerSlice, _ = m["blocker_slice"].(string)
	return w.String()
}

func targetSummary(v any) string {
	m, ok := v.(map[string]any)
	if !ok {
		return "null"
	}
	status := "none"
	if st, ok := m["status"].(map[string]any); ok {
		status = st["value"].(string)
	}
	return fmt.Sprintf("#%d %s %s %s", int(m["number"].(float64)), m["kind"], m["state"], status)
}

func listOf(v any, f func(any) string) []string {
	out := []string{}
	list, _ := v.([]any)
	for _, e := range list {
		out = append(out, f(e))
	}
	return out
}

func errWriteSummary(v any) string {
	m := v.(map[string]any)
	s := writeSummary(m["write"])
	if r, ok := m["reason"].(string); ok {
		s += " | " + r
	}
	if made, ok := m["made"].(bool); ok {
		s += map[bool]string{true: " | made", false: " | not made"}[made]
	}
	if byHand, _ := m["by_hand"].(bool); byHand {
		s += " | by hand"
	}
	return s
}

func orEmpty(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// runWriteRow runs a write row's command as text and as JSON, each on a
// fresh state, and checks the output, the JSON against the reference, and
// what was written.
func runWriteRow(t *testing.T, ref refDoc, r row, seen map[string]bool) {
	t.Helper()
	w := r.write
	for _, asJSON := range []bool{false, true} {
		f := base()
		if r.given != nil {
			r.given(f)
		}
		args := clone(r.args)
		if i := slices.Index(args, "F"); i > 0 && args[i-1] == "--body-file" {
			path := filepath.Join(t.TempDir(), "body.md")
			if err := os.WriteFile(path, []byte(w.bodyFile), 0o644); err != nil {
				t.Fatal(err)
			}
			args[i] = path
		}
		if w.plan != nil {
			res := run(append(clone(w.plan), "--json"), nil, nil, f)
			if res.Code != 0 || !strings.Contains(res.Stdout, `"op"`) {
				t.Fatalf("the write plan first: exit %d, %s", res.Code, res.Stdout)
			}
		}
		if w.between != nil {
			w.between(f)
		}
		if asJSON {
			args = append(args, "--json")
		}
		res := run(args, r.env, strings.NewReader(w.stdin), f)
		if !slices.Equal(f.calls, w.wrote) && (len(f.calls) > 0 || len(w.wrote) > 0) {
			t.Errorf("json=%v: wrote %q, want %q", asJSON, f.calls, w.wrote)
		}
		for n, want := range w.assignees {
			if got := f.facts.Issues[n].Assignees; !slices.Equal(got, want) {
				t.Errorf("json=%v: #%d's assignees %q, want %q", asJSON, n, got, want)
			}
		}
		for n, want := range w.labels {
			if got := f.facts.Issues[n].Labels; !slices.Equal(got, want) {
				t.Errorf("json=%v: #%d's labels %q, want %q", asJSON, n, got, want)
			}
		}
		for n, want := range w.states {
			if got := strings.TrimSpace(f.facts.Issues[n].State + " " + f.facts.Issues[n].StateReason); got != want {
				t.Errorf("json=%v: #%d is %q, want %q", asJSON, n, got, want)
			}
		}
		if w.comment != nil && w.made != nil {
			if missing := containsAll(f.comments[10], w.comment); missing != nil {
				t.Errorf("json=%v: the comment posted lacks %q:\n%s", asJSON, missing, f.comments[10])
			}
		}
		if w.rerun != nil {
			res := run(append(clone(w.rerun), "--json"), nil, nil, f)
			var doc map[string]any
			_ = json.Unmarshal([]byte(res.Stdout), &doc)
			result, _ := doc["result"].(map[string]any)
			if got := listOf(result["writes"], writeSummary); !slices.Equal(got, w.rerunWrites) {
				t.Errorf("json=%v: the write plan afterwards writes %q, want %q", asJSON, got, w.rerunWrites)
			}
		}

		if !asJSON {
			if w.errCode != "" {
				if res.Code != 1 || res.Stdout != "" {
					t.Errorf("exit %d, stdout %q; want exit 1 and an error", res.Code, res.Stdout)
				}
				for _, e := range w.errWrites {
					ws, _, _ := strings.Cut(e, " | ")
					if !strings.Contains(res.Stderr, ws) {
						t.Errorf("stderr lacks %q:\n%s", ws, res.Stderr)
					}
				}
				continue
			}
			if res.Code != 0 || res.Stderr != "" {
				t.Fatalf("exit %d, stderr %q", res.Code, res.Stderr)
			}
			for _, s := range w.warnings {
				code, _, _ := strings.Cut(s, " ")
				if !strings.Contains(res.Stdout, code) {
					t.Errorf("stdout lacks warning %q:\n%s", code, res.Stdout)
				}
			}
			if w.change != "" && w.change != "null" {
				if folder := strings.Fields(w.change)[1]; !strings.Contains(res.Stdout, folder) {
					t.Errorf("stdout lacks the change folder %q:\n%s", folder, res.Stdout)
				}
			}
			if w.url != "" && !strings.Contains(res.Stdout, "url: "+w.url) {
				t.Errorf("stdout lacks the url %q:\n%s", w.url, res.Stdout)
			}
			for _, s := range append(append(append(clone(w.writes), w.made...), w.findings...), w.text...) {
				if !strings.Contains(res.Stdout, s) {
					t.Errorf("stdout lacks %q:\n%s", s, res.Stdout)
				}
			}
			for _, rep := range w.reports {
				_, code, _ := strings.Cut(rep, " ")
				hint := plan.Report{Code: code}.Hint()
				if !strings.Contains(res.Stdout, code) || !strings.Contains(res.Stdout, "hint: "+hint) {
					t.Errorf("stdout lacks report %s with its hint:\n%s", code, res.Stdout)
				}
			}
			for _, st := range w.stops {
				code := strings.Fields(st)[1]
				hint := plan.Report{Code: code}.Hint()
				if !strings.Contains(res.Stdout, "stop "+code) || !strings.Contains(res.Stdout, "hint: "+hint) {
					t.Errorf("stdout lacks stop %s with its hint:\n%s", code, res.Stdout)
				}
			}
			for _, a := range w.adrs {
				if !strings.Contains(res.Stdout, a) {
					t.Errorf("stdout lacks ADR %s:\n%s", a, res.Stdout)
				}
			}
			if len(w.writes) == 0 && w.made == nil && !strings.Contains(res.Stdout, "writes: none") {
				t.Errorf("stdout doesn't say there are no writes:\n%s", res.Stdout)
			}
			continue
		}

		var doc map[string]any
		if err := json.Unmarshal([]byte(res.Stdout), &doc); err != nil {
			t.Fatalf("--json stdout isn't one JSON document: %v\n%s", err, res.Stdout)
		}
		if doc["command"] != r.args[0] {
			t.Errorf("command = %v", doc["command"])
		}
		ref.check(t, doc, seen)
		if w.errCode != "" {
			e, _ := doc["error"].(map[string]any)
			if res.Code != 1 || e == nil || e["code"] != w.errCode || doc["result"] != nil {
				t.Fatalf("exit %d, %s; want error %s", res.Code, res.Stdout, w.errCode)
			}
			if got := listOf(e["writes"], errWriteSummary); !slices.Equal(got, w.errWrites) {
				t.Errorf("error writes %q, want %q", got, w.errWrites)
			}
			if w.errBody != nil {
				body := ""
				for _, x := range e["writes"].([]any) {
					if wr := x.(map[string]any)["write"].(map[string]any); wr["op"] == "comment" {
						body, _ = wr["body"].(string)
					}
				}
				if missing := containsAll(body, w.errBody); missing != nil {
					t.Errorf("the error's comment write lacks %q:\n%s", missing, body)
				}
			}
			continue
		}
		result, _ := doc["result"].(map[string]any)
		if res.Code != 0 || result == nil {
			t.Fatalf("exit %d, %s", res.Code, res.Stdout)
		}
		if w.made != nil {
			if got := listOf(result["made"], writeSummary); !slices.Equal(got, w.made) {
				t.Errorf("made %q, want %q", got, w.made)
			}
			if got, _ := result["url"].(string); got != w.url {
				t.Errorf("url %q, want %q", got, w.url)
			}
			if got, _ := result["folder_name"].(string); w.folderName != "" && got != w.folderName {
				t.Errorf("folder_name %q, want %q", got, w.folderName)
			}
			continue
		}
		if got := targetSummary(result["target"]); got != w.target {
			t.Errorf("target %q, want %q", got, w.target)
		}
		if got := listOf(result["writes"], writeSummary); !slices.Equal(got, orEmpty(w.writes)) {
			t.Errorf("writes %q, want %q", got, w.writes)
		}
		reports := listOf(result["reports"], func(v any) string {
			m := v.(map[string]any)
			if m["hint"] != (plan.Report{Code: m["code"].(string)}).Hint() {
				t.Errorf("report %v: hint isn't its code's", m)
			}
			if m["issue"] == nil {
				return fmt.Sprintf("- %s", m["code"])
			}
			return fmt.Sprintf("#%d %s", int(m["issue"].(float64)), m["code"])
		})
		if !slices.Equal(reports, orEmpty(w.reports)) {
			t.Errorf("reports %q, want %q", reports, w.reports)
		}
		findings := listOf(result["findings"], func(v any) string { return v.(map[string]any)["code"].(string) })
		if !slices.Equal(findings, orEmpty(w.findings)) {
			t.Errorf("findings %q, want %q", findings, w.findings)
		}
		if r.args[0] == "quickfix" || r.args[0] == "implement" || r.args[0] == "abandon" || r.args[0] == "spec" || r.args[0] == "design" || r.args[0] == "tickets" || r.args[0] == "capture" {
			if got := listOf(result["warnings"], warningSummary); !slices.Equal(got, orEmpty(w.warnings)) {
				t.Errorf("warnings %q, want %q", got, w.warnings)
			}
		}
		if w.change != "" {
			if got := changeSummary(result["change"]); got != w.change {
				t.Errorf("change %q, want %q", got, w.change)
			}
		}
		if w.issueText != "" {
			if got := issueText(result); got != w.issueText {
				t.Errorf("title and body %q, want %q", got, w.issueText)
			}
		}
		if r.args[0] == "abandon" {
			for name, pair := range map[string]struct {
				got  []string
				want []string
			}{
				"stops":  {listOf(result["stops"], stopSummary), w.stops},
				"merged": {listOf(result["merged"], mergedSummary), w.merged},
				"adrs":   {listOf(result["adrs"], adrName), w.adrs},
			} {
				if !slices.Equal(pair.got, orEmpty(pair.want)) {
					t.Errorf("%s %q, want %q", name, pair.got, pair.want)
				}
			}
		}
		if r.args[0] == "spec" {
			if got := specEvidence(result); got != w.evidence {
				t.Errorf("evidence %q, want %q", got, w.evidence)
			}
		}
		if r.args[0] == "design" {
			if got := designEvidence(result); got != w.evidence {
				t.Errorf("evidence %q, want %q", got, w.evidence)
			}
		}
		if r.args[0] == "tickets" {
			if got := ticketsEvidence(result); got != w.evidence {
				t.Errorf("evidence %q, want %q", got, w.evidence)
			}
			if w.creates != nil {
				if got := listOf(result["writes"], createSummary); !slices.Equal(got, w.creates) {
					t.Errorf("creates\n%q\nwant\n%q", got, w.creates)
				}
			}
		}
		if r.args[0] == "adr" {
			if got := adrEvidence(result); got != w.evidence {
				t.Errorf("evidence %q, want %q", got, w.evidence)
			}
		}
		if r.args[0] == "closeout" || r.args[0] == "abandon" {
			if got := criteriaSummary(result["acceptance_criteria"]); w.criteria != "" && got != w.criteria {
				t.Errorf("acceptance criteria %q, want %q", got, w.criteria)
			}
			for _, x := range result["writes"].([]any) {
				wr := x.(map[string]any)
				n := int(wr["issue"].(float64))
				if want, ok := w.mergedPRs[n]; ok && wr["op"] == "close" && fmt.Sprint(wr["merged_prs"]) != fmt.Sprint(intsAsAny(want)) {
					t.Errorf("#%d's merged PRs %v, want %v", n, wr["merged_prs"], want)
				}
				if wr["op"] == "comment" && w.comment != nil {
					if missing := containsAll(wr["body"].(string), w.comment); missing != nil {
						t.Errorf("the closing comment lacks %q:\n%s", missing, wr["body"])
					}
				}
			}
		}
		if result["commit"] != "0123abcd" {
			t.Errorf("commit = %v", result["commit"])
		}
	}
}

func intsAsAny(ns []int) []any {
	out := []any{}
	for _, n := range ns {
		out = append(out, float64(n))
	}
	return out
}
