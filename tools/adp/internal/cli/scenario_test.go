package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"adp"
	"adp/internal/gitsnap"
	"adp/internal/model"
	"adp/internal/rules"
)

// fake is a Source over fixed facts, with injectable errors.
type fake struct {
	facts *model.Facts
	prs   map[int]bool
	errs  map[string]error
}

func (f *fake) RequireClone(context.Context) error { return f.errs["RequireClone"] }

func (f *fake) Repo(context.Context) (model.Repo, error) {
	if err := f.errs["Repo"]; err != nil {
		return model.Repo{}, err
	}
	return f.facts.Repo, nil
}

// Issues returns what the real reader would: each issue, its parent, its
// parent's sub-issues and its own sub-issues.
func (f *fake) Issues(_ context.Context, _ model.Repo, numbers []int) (map[int]*model.Issue, error) {
	if err := f.errs["Issues"]; err != nil {
		return nil, err
	}
	out := map[int]*model.Issue{}
	add := func(n int) {
		if i := f.facts.Issues[n]; i != nil {
			c := *i
			out[n] = &c
		}
	}
	for _, n := range numbers {
		if f.prs[n] {
			return nil, &model.NotIssueError{Number: n, IsPR: true}
		}
		i := f.facts.Issues[n]
		if i == nil {
			return nil, &model.NotIssueError{Number: n}
		}
		add(n)
		if p := f.facts.Issues[i.Parent]; p != nil {
			add(p.Number)
			for _, s := range p.SubIssues {
				add(s)
			}
		}
		for _, s := range i.SubIssues {
			add(s)
		}
	}
	return out, nil
}

func (f *fake) Tree(context.Context, model.Repo) ([]string, error) {
	if err := f.errs["Tree"]; err != nil {
		return nil, err
	}
	return f.facts.Paths, nil
}

func (f *fake) Contents(_ context.Context, _ model.Repo, paths []string) (map[string][]byte, error) {
	if err := f.errs["Contents"]; err != nil {
		return nil, err
	}
	out := map[string][]byte{}
	for _, p := range paths {
		if data, ok := f.facts.Files[p]; ok && slices.Contains(f.facts.Paths, p) {
			out[p] = data
		}
	}
	return out, nil
}

func (f *fake) OpenPRs(context.Context, model.Repo) ([]model.PR, error) {
	if err := f.errs["OpenPRs"]; err != nil {
		return nil, err
	}
	return f.facts.OpenPRs, nil
}

func (f *fake) Timeline(_ context.Context, _ model.Repo, tickets []int) (map[int][]model.PR, error) {
	if err := f.errs["Timeline"]; err != nil {
		return nil, err
	}
	out := map[int][]model.PR{}
	for _, n := range tickets {
		if prs := f.facts.Referencing[n]; len(prs) > 0 {
			out[n] = prs
		}
	}
	return out, nil
}

// design reads a D row's design.md from testdata/designs.
func design(name string) []byte {
	data, err := os.ReadFile(filepath.Join("testdata", "designs", name+".md"))
	if err != nil {
		panic(err)
	}
	return data
}

const designPath = "docs/changes/10-pay/design.md"

// base builds spec §3's base state.
func base() *fake {
	f := &fake{
		facts: &model.Facts{
			Repo:   model.Repo{Host: "github.com", Owner: "acme", Name: "shop", DefaultBranch: "main", HeadOID: "0123abcd"},
			Issues: map[int]*model.Issue{},
			Paths:  []string{"README.md", "docs/changes/10-pay/spec.md", designPath},
			Files:  map[string][]byte{designPath: design("D1")},
		},
		prs:  map[int]bool{5: true},
		errs: map[string]error{},
	}
	f.issue(10, "", model.LabelChange)
	f.issue(11, "ADP-Slice: S1")
	f.issue(12, "ADP-Slice: S2")
	f.issue(20, "", model.LabelQuickfix)
	f.issue(30, "")
	f.link(10, 11)
	f.link(10, 12)
	return f
}

func (f *fake) issue(n int, body string, labels ...string) {
	f.facts.Issues[n] = &model.Issue{Number: n, State: "OPEN", Body: body, Labels: labels}
}

// closeIssue closes issue n with a close reason, such as "COMPLETED".
func (f *fake) closeIssue(n int, reason string) {
	f.facts.Issues[n].State, f.facts.Issues[n].StateReason = "CLOSED", reason
}

// openPR adds an open PR with the given description, based on main.
func (f *fake) openPR(n int, body string) { f.openPROn(n, "main", body) }

func (f *fake) openPROn(n int, base, body string) {
	f.prs[n] = true
	f.facts.OpenPRs = append(f.facts.OpenPRs, model.PR{Number: n, State: "OPEN", Base: base, Body: body})
}

// refPR puts PR n, in the given state and with its current description, on
// the timelines of the given tickets, as a cross-reference source.
func (f *fake) refPR(n int, state, base, body string, tickets ...int) {
	f.prs[n] = true
	if f.facts.Referencing == nil {
		f.facts.Referencing = map[int][]model.PR{}
	}
	for _, t := range tickets {
		f.facts.Referencing[t] = append(f.facts.Referencing[t], model.PR{Number: n, State: state, Base: base, Body: body})
	}
}

// mergedPR is refPR for a PR merged into main that names ticket in its field.
func (f *fake) mergedPR(n, ticket int) {
	f.refPR(n, "MERGED", "main", fmt.Sprintf("ADP-Ticket: #%d", ticket), ticket)
}

func (f *fake) link(parent, child int) {
	f.facts.Issues[parent].SubIssues = append(f.facts.Issues[parent].SubIssues, child)
	f.facts.Issues[child].Parent = parent
}

// noSubIssues unlinks #10's slice tickets, for rows whose change has no
// folder or no design.md (spec §3, base state).
func noSubIssues(f *fake) {
	for _, s := range f.facts.Issues[10].SubIssues {
		f.facts.Issues[s].Parent = 0
	}
	f.facts.Issues[10].SubIssues = nil
}

// closeAll closes #10 and its slice tickets with a close reason, for rows
// in which #10 is closed (spec §3, base state).
func closeAll(f *fake, reason string) {
	for _, n := range []int{10, 11, 12} {
		f.closeIssue(n, reason)
	}
}

// and runs each given in turn.
func and(given ...func(*fake)) func(*fake) {
	return func(f *fake) {
		for _, g := range given {
			g(f)
		}
	}
}

// moveFolder replaces docs/changes/10-pay/ with the given folders.
func (f *fake) moveFolder(to ...string) {
	paths := []string{"README.md"}
	for _, d := range to {
		paths = append(paths, d+"spec.md", d+"design.md")
		f.facts.Files[d+"design.md"] = design("D1")
	}
	f.facts.Paths = paths
}

// withDesign makes docs/changes/10-pay/design.md a D row's design.
func withDesign(name string) func(*fake) {
	return func(f *fake) { f.facts.Files[designPath] = design(name) }
}

// The base design's slices, as sliceSummary gives them.
const (
	slice1 = "S1 #11 Walking skeleton — one card payment end to end | none"
	slice2 = "S2 #12 Declined cards show an error | S1"
)

// sliceSummary renders a list <N> result's slices: "S2 #12 Title | S1, S3",
// with "| dropped: why" for a dropped slice and "-" for no ticket.
func sliceSummary(result map[string]any) []string {
	var out []string
	list, _ := result["slices"].([]any)
	for _, s := range list {
		s := s.(map[string]any)
		ticket := "-"
		if n, ok := s["ticket"].(float64); ok {
			ticket = fmt.Sprintf("#%d", int(n))
		}
		var blocked []string
		for _, b := range s["blocked_by"].([]any) {
			blocked = append(blocked, b.(string))
		}
		if len(blocked) == 0 {
			blocked = []string{"none"}
		}
		line := fmt.Sprintf("%s %s %s | %s", s["id"], ticket, s["title"], strings.Join(blocked, ", "))
		if d, ok := s["dropped"].(string); ok {
			line += " | dropped: " + d
		}
		out = append(out, line)
	}
	return out
}

// statusSummary renders a status object as "value[ reason][ S1,S3]
// [ open #40][ merged #41,#42]", or "none" for null.
func statusSummary(v any) string {
	st, ok := v.(map[string]any)
	if !ok {
		return "none"
	}
	out := st["value"].(string)
	if r, ok := st["close_reason"].(string); ok {
		out += " " + r
	}
	var ids []string
	blockers, _ := st["blockers"].([]any) // a change's status has none
	for _, b := range blockers {
		ids = append(ids, b.(string))
	}
	if len(ids) > 0 {
		out += " " + strings.Join(ids, ",")
	}
	for _, k := range []string{"open", "merged"} {
		var ns []string
		for _, n := range st[k+"_prs"].([]any) {
			ns = append(ns, fmt.Sprintf("#%d", int(n.(float64))))
		}
		if len(ns) > 0 {
			out += " " + k + " " + strings.Join(ns, ",")
		}
	}
	return out
}

// statuses gives a list <N> result's statuses by key: "status",
// "change_status", and each slice's id.
func statuses(result map[string]any) map[string]string {
	out := map[string]string{}
	for _, k := range []string{"status", "change_status"} {
		if v, ok := result[k]; ok {
			out[k] = statusSummary(v)
		}
	}
	list, _ := result["slices"].([]any)
	for _, s := range list {
		s := s.(map[string]any)
		out[s["id"].(string)] = statusSummary(s["status"])
	}
	return out
}

// prob is an expected design-invalid problem: its line (0 for the whole
// file) and a substring of its message.
type prob struct {
	line int
	msg  string
}

type row struct {
	id    string
	given func(*fake)
	args  []string
	form  string // the reference document's command form, for JSON rows

	text   []string // substrings of stdout (or of stderr, when exit is 1)
	result string   // the JSON result, or "" for an error row
	errMsg string   // a substring of the error message, for an error row

	// D rows check the result's slices, or its one design-invalid finding,
	// instead of the whole result.
	slices []string // as sliceSummary gives them
	probs  []prob

	// Status rows check only the statuses named, by statuses' keys.
	status map[string]string

	// Finding rows also check every finding, as findingSummary gives them,
	// in any order, and that some finding's message has each of msgs.
	findings []string
	msgs     []string
}

// answers reports whether the row expects an answer rather than an error.
func (r row) answers() bool {
	return r.result != "" || r.slices != nil || r.probs != nil || r.status != nil || r.findings != nil
}

// findingRow runs adp list <n> and checks its findings (none, for nil),
// the statuses named, and that some finding's message has each of msgs.
func findingRow(id string, given func(*fake), n int, findings []string, status map[string]string, msgs ...string) row {
	if findings == nil {
		findings = []string{}
	}
	return row{id: id, given: given, args: []string{"list", fmt.Sprint(n)}, form: "list <N>",
		findings: findings, status: status, msgs: msgs}
}

// findingSummary renders a finding as its code, then its subjects and what
// it belongs to: "i:12" an issue, "p:40" a PR, "f:path" a folder, "s:S2" a
// slice, "c:10" a change, "q:20" a quickfix.
func findingSummary(f map[string]any) string {
	out := f["code"].(string)
	for _, k := range []struct{ field, tag string }{
		{"issues", "i"}, {"prs", "p"}, {"folders", "f"}, {"slices", "s"}, {"changes", "c"}, {"quickfixes", "q"},
	} {
		list, _ := f[k.field].([]any)
		for _, v := range list {
			if n, ok := v.(float64); ok {
				out += fmt.Sprintf(" %s:%d", k.tag, int(n))
			} else {
				out += fmt.Sprintf(" %s:%v", k.tag, v)
			}
		}
	}
	return out
}

// statusRow runs adp list <n> and checks the statuses named, and that
// stdout has each text.
func statusRow(id string, given func(*fake), n int, status map[string]string, text ...string) row {
	return row{id: id, given: given, args: []string{"list", fmt.Sprint(n)}, form: "list <N>", status: status, text: text}
}

// Status objects as JSON, for whole results.
const (
	inProgress   = `{"value": "in_progress", "close_reason": null, "open_prs": [], "merged_prs": []}`
	readyToStart = `{"value": "ready_to_start", "close_reason": null, "blockers": [], "open_prs": [], "merged_prs": []}`
	blockedByS1  = `{"value": "blocked", "close_reason": null, "blockers": ["S1"], "open_prs": [], "merged_prs": []}`
	specifying   = `{"value": "specifying", "close_reason": null, "open_prs": [], "merged_prs": []}`
	designing    = `{"value": "designing", "close_reason": null, "open_prs": [], "merged_prs": []}`
)

// sliceRow is a D row whose design fits the slice format.
func sliceRow(id, design string, slices ...string) row {
	return row{id: id, given: withDesign(design), args: []string{"list", "10"}, form: "list <N>", slices: slices}
}

// closedDropped closes #12 as not planned, for a D row whose S2 is
// dropped, since an open dropped slice is a finding.
func closedDropped(r row) row {
	given := r.given
	r.given = func(f *fake) { given(f); f.closeIssue(12, "NOT_PLANNED") }
	return r
}

// invalidRow is a D row whose design gives design-invalid.
func invalidRow(id, design string, probs ...prob) row {
	return row{id: id, given: withDesign(design), args: []string{"list", "10"}, form: "list <N>", probs: probs}
}

// k1Result is adp list 10's result in the base state.
const k1Result = `{"number": 10, "kind": "change", "folder": "docs/changes/10-pay/", "status": ` + inProgress + `, "findings": [], "slices": [
	{"id": "S1", "title": "Walking skeleton — one card payment end to end", "blocked_by": [], "dropped": null, "ticket": 11, "status": ` + readyToStart + `},
	{"id": "S2", "title": "Declined cards show an error", "blocked_by": ["S1"], "dropped": null, "ticket": 12, "status": ` + blockedByS1 + `}]}`

// The base state's statuses for change #10, and a no-folder result.
var (
	baseStatuses   = map[string]string{"status": "in_progress", "S1": "ready_to_start", "S2": "blocked S1"}
	noFolderResult = `{"number": 10, "kind": "change", "folder": null, "status": ` + specifying + `, "slices": null, "findings": []}`
)

var rows = []row{
	{id: "K1", args: []string{"list", "10"}, form: "list <N>",
		text: []string{"#10: change ticket", "folder: docs/changes/10-pay/",
			"S1 #11: Walking skeleton — one card payment end to end; blocked by: none",
			"S2 #12: Declined cards show an error; blocked by: S1"},
		result: k1Result},
	{id: "K2", args: []string{"list", "11"}, form: "list <N>",
		text:   []string{"#11: slice ticket S1 of change #10"},
		result: `{"number": 11, "kind": "slice", "change": 10, "slice_id": "S1", "status": ` + readyToStart + `, "change_status": ` + inProgress + `, "findings": []}`},
	{id: "K3", args: []string{"list", "#20"}, form: "list <N>",
		text:   []string{"#20: quickfix ticket"},
		result: `{"number": 20, "kind": "quickfix", "status": ` + readyToStart + `, "findings": []}`},
	{id: "K4", args: []string{"list", "30"}, form: "list <N>",
		text:   []string{"#30: outside ADP"},
		result: `{"number": 30, "kind": "outside", "status": null, "findings": []}`},
	{id: "K15", args: []string{"list", "10"}, form: "list <N>",
		given:  func(f *fake) { f.issue(40, ""); f.link(40, 10) },
		text:   []string{"#10: change ticket", "folder: docs/changes/10-pay/"},
		result: k1Result},
	{id: "K16", args: []string{"list", "20"}, form: "list <N>",
		given:  func(f *fake) { f.issue(40, ""); f.link(40, 20) },
		text:   []string{"#20: quickfix ticket"},
		result: `{"number": 20, "kind": "quickfix", "status": ` + readyToStart + `, "findings": []}`},
	{id: "C1", args: []string{"list", "10"}, form: "list <N>",
		given:  func(f *fake) { f.moveFolder("products/app1/docs/changes/10-pay/") },
		text:   []string{"folder: products/app1/docs/changes/10-pay/"},
		result: strings.Replace(k1Result, `"docs/changes/10-pay/"`, `"products/app1/docs/changes/10-pay/"`, 1)},
	{id: "C6", args: []string{"list", "10"}, form: "list <N>",
		given:  and(noSubIssues, func(f *fake) { f.moveFolder("docs/changes/010-pay/") }),
		text:   []string{"folder: none", "status: Specifying"},
		result: noFolderResult},
	{id: "C7", args: []string{"list", "10"}, form: "list <N>",
		given:  and(noSubIssues, func(f *fake) { f.moveFolder("docs/changes/10-/", "docs/changes/10/") }),
		text:   []string{"folder: none", "status: Specifying"},
		result: noFolderResult},
	{id: "C8", args: []string{"list", "10"}, form: "list <N>",
		given:  and(noSubIssues, func(f *fake) { f.moveFolder("Docs/changes/10-pay/") }),
		text:   []string{"folder: none", "status: Specifying"},
		result: noFolderResult},
	{id: "C3", args: []string{"list", "10"}, form: "list <N>",
		given:  and(noSubIssues, func(f *fake) { f.facts.Paths = []string{"docs/changes/10-pay/spec.md"} }),
		text:   []string{"status: Designing", "slices: none; the folder has no design.md"},
		result: `{"number": 10, "kind": "change", "folder": "docs/changes/10-pay/", "status": ` + designing + `, "slices": null, "findings": []}`},
	{id: "C15", args: []string{"list", "10"}, form: "list <N>",
		given: func(f *fake) {
			noSubIssues(f)
			f.facts.Paths = []string{"docs/changes/10-pay/Design.md", "docs/changes/10-pay/spec.md"}
			f.facts.Files["docs/changes/10-pay/Design.md"] = design("D1")
		},
		text:   []string{"status: Designing", "slices: none; the folder has no design.md"},
		result: `{"number": 10, "kind": "change", "folder": "docs/changes/10-pay/", "status": ` + designing + `, "slices": null, "findings": []}`},
	statusRow("C2", func(f *fake) { noSubIssues(f); f.facts.Paths = []string{"README.md"} }, 10,
		map[string]string{"status": "specifying"}, "status: Specifying"),
	statusRow("C13", func(f *fake) {
		noSubIssues(f)
		f.facts.Paths = []string{"README.md"}
		f.openPROn(40, "main", "ADP-Ticket: #10")
	}, 10, map[string]string{"status": "specifying open #40"}, "status: Specifying (open PRs: #40)"),
	statusRow("C16", func(f *fake) { closeAll(f, "COMPLETED"); f.mergedPR(41, 10) }, 10,
		map[string]string{"status": "closed completed merged #41"}, "status: Closed, completed (merged PRs: #41)"),

	// Status, spec §3.3.
	statusRow("S1", nil, 10, baseStatuses,
		"status: In progress", "S1 #11: Walking skeleton — one card payment end to end; blocked by: none; status: Ready to start",
		"S2 #12: Declined cards show an error; blocked by: S1; status: Blocked by S1"),
	statusRow("S2", func(f *fake) { f.openPR(40, "ADP-Ticket: #11") }, 11,
		map[string]string{"status": "in_progress open #40", "change_status": "in_progress"},
		"status: In progress (open PRs: #40)", "change #10: In progress"),
	statusRow("S3", func(f *fake) { f.mergedPR(41, 11) }, 11,
		map[string]string{"status": "ready_to_close merged #41"}, "status: Ready to close (merged PRs: #41)"),
	statusRow("S4", func(f *fake) { f.mergedPR(41, 11); f.openPR(40, "ADP-Ticket: #11") }, 11,
		map[string]string{"status": "in_progress open #40 merged #41"}, "status: In progress (open PRs: #40; merged PRs: #41)"),
	statusRow("S5", func(f *fake) { f.closeIssue(11, "COMPLETED") }, 12,
		map[string]string{"status": "ready_to_start"}, "status: Ready to start"),
	statusRow("S6", func(f *fake) {
		withDesign("S6")(f)
		f.closeIssue(11, "NOT_PLANNED")
	}, 12, map[string]string{"status": "ready_to_start"}),
	statusRow("S7", withDesign("S7"), 10,
		map[string]string{"status": "needs_tickets", "S1": "ready_to_start", "S2": "blocked S1,S3", "S3": "none"},
		"status: Needs tickets", "status: Blocked by S1, S3", "S3 no ticket: Refunds; blocked by: none"),
	statusRow("S8", withDesign("S8"), 10,
		map[string]string{"status": "in_progress", "S2": "blocked S1", "S3": "none"}),
	statusRow("S9", func(f *fake) { f.closeIssue(11, "COMPLETED"); f.closeIssue(12, "COMPLETED") }, 10,
		map[string]string{"status": "ready_to_close", "S1": "closed completed", "S2": "closed completed"},
		"status: Ready to close", "status: Closed, completed"),
	statusRow("S10", func(f *fake) {
		f.closeIssue(11, "COMPLETED")
		f.closeIssue(12, "COMPLETED")
		f.openPR(40, "ADP-Ticket: #10")
	}, 10, map[string]string{"status": "in_progress open #40"}),
	statusRow("S11", func(f *fake) {
		f.facts.Issues[10].SubIssues = nil
		f.facts.Issues[11].Parent, f.facts.Issues[12].Parent = 0, 0
	}, 10, map[string]string{"status": "needs_tickets", "S1": "none", "S2": "none"}, "S1 no ticket"),
	statusRow("S12/open", func(f *fake) { f.openPR(40, "ADP-Ticket: #20") }, 20,
		map[string]string{"status": "in_progress open #40"}),
	statusRow("S12/merged", func(f *fake) { f.mergedPR(41, 20) }, 20,
		map[string]string{"status": "ready_to_close merged #41"}),
	statusRow("S12/none", nil, 20, map[string]string{"status": "ready_to_start"}),
	statusRow("S13", func(f *fake) { f.closeIssue(20, "COMPLETED"); f.mergedPR(41, 20) }, 20,
		map[string]string{"status": "closed completed merged #41"}),
	statusRow("S14", func(f *fake) { closeAll(f, "NOT_PLANNED") }, 10,
		map[string]string{"status": "closed not_planned"}, "status: Closed, not planned"),
	statusRow("S15", func(f *fake) {
		noSubIssues(f)
		f.facts.Paths = []string{"README.md"}
		f.refPR(41, "CLOSED", "main", "ADP-Ticket: #10", 10)
	}, 10, map[string]string{"status": "specifying"}),
	statusRow("S16", func(f *fake) { f.facts.Issues[12].Body = "ADP-Slice: S1" }, 20,
		map[string]string{"status": "ready_to_start"}),
	// The evidence in a change's report and a slice ticket's.
	statusRow("S2/change", func(f *fake) { f.openPR(40, "ADP-Ticket: #11"); f.mergedPR(41, 11) }, 10,
		map[string]string{"S1": "in_progress open #40 merged #41"}, "status: In progress (open PRs: #40; merged PRs: #41)"),
	statusRow("S10/slice", func(f *fake) { f.openPR(40, "ADP-Ticket: #10"); f.mergedPR(41, 10) }, 11,
		map[string]string{"change_status": "in_progress open #40 merged #41"}, "change #10: In progress (open PRs: #40; merged PRs: #41)"),
	// Reopened: GitHub reports it open, and any REOPENED reason is ignored.
	statusRow("S18", func(f *fake) { f.facts.Issues[10].StateReason = "REOPENED" }, 10, baseStatuses),

	// PRs, spec §3.4.
	statusRow("P1", func(f *fake) {
		f.openPR(40, "## Metadata\n<!-- ADP-Ticket: an issue number, or none -->\nADP-Ticket: #11\n\n## Description\n")
	}, 11, map[string]string{"status": "in_progress open #40"}),
	// The PR is on both timelines; its current field names #11.
	statusRow("P9/11", func(f *fake) { f.refPR(41, "MERGED", "main", "ADP-Ticket: #11", 11, 12) }, 11,
		map[string]string{"status": "ready_to_close merged #41"}),
	statusRow("P9/12", func(f *fake) { f.refPR(41, "MERGED", "main", "ADP-Ticket: #11", 11, 12) }, 12,
		map[string]string{"status": "blocked S1"}),
	// GitHub records the cross-reference at the edit (contract suite).
	statusRow("P10", func(f *fake) { f.mergedPR(41, 11) }, 11,
		map[string]string{"status": "ready_to_close merged #41"}),
	statusRow("P14", func(f *fake) { f.refPR(41, "MERGED", "release-1", "ADP-Ticket: #11", 11) }, 11,
		map[string]string{"status": "ready_to_start"}),
	statusRow("P15", func(f *fake) { f.refPR(41, "CLOSED", "main", "ADP-Ticket: #11", 11) }, 11,
		map[string]string{"status": "ready_to_start"}),
	statusRow("P17", func(f *fake) {
		f.closeIssue(11, "COMPLETED")
		f.refPR(41, "MERGED", "main", "Fixes #11", 11)
	}, 11, map[string]string{"status": "closed completed"}),
	statusRow("P18", func(f *fake) { f.openPR(40, "ADP-Ticket: #10") }, 10,
		map[string]string{"status": "in_progress open #40"}),

	// The ADP-Ticket: grammar, spec §3.5.
	statusRow("M1", func(f *fake) { f.openPR(40, "adp-ticket: #11") }, 11,
		map[string]string{"status": "in_progress open #40"}),
	statusRow("M2", func(f *fake) { f.openPR(40, "## Metadata\r\n  ADP-Ticket:#11  \r\n\r\n## Description\r\n") }, 11,
		map[string]string{"status": "in_progress open #40"}),
	statusRow("M3", func(f *fake) { f.openPR(40, "ADP-Ticket: NONE") }, 11,
		map[string]string{"status": "ready_to_start"}),
	statusRow("M7", func(f *fake) { f.openPR(40, "```\nADP-Ticket: #11\n```") }, 11,
		map[string]string{"status": "in_progress open #40"}),

	// List forms, spec §3.8.
	statusRow("L7", nil, 12, map[string]string{"status": "blocked S1", "change_status": "in_progress"},
		"status: Blocked by S1", "change #10: In progress"),
	statusRow("L8", func(f *fake) {
		withDesign("L8")(f)
		f.closeIssue(11, "COMPLETED")
	}, 10, map[string]string{"status": "needs_tickets", "S1": "closed completed", "S2": "ready_to_start", "S3": "none", "S4": "none"},
		"S1 #11: Walking skeleton — one card payment end to end; blocked by: none; status: Closed, completed",
		"S2 #12: Declined cards show an error; blocked by: S1; status: Ready to start",
		"S3 no ticket: Refunds; blocked by: none\n", "S4 no ticket: Receipts; blocked by: none; dropped: cut from scope\n"),

	// The slice format, spec §3.6.
	sliceRow("D1", "D1", slice1, slice2),
	sliceRow("D2", "D2", slice1, slice2),
	sliceRow("D3", "D3", slice1, slice2),
	invalidRow("D4", "D4", prob{0, "no Slices section"}),
	invalidRow("D5", "D5", prob{19, "more than one Slices section"}),
	invalidRow("D6", "D6", prob{0, "no Slices section"}),
	invalidRow("D7", "D7", prob{7, "has no slices"}),
	// S2's Blocked by: S1 then names no slice, which is a problem too.
	invalidRow("D8", "D8", prob{9, "no colon"}, prob{17, "S1 isn't a slice in this design"}),
	invalidRow("D9/S01", "D9-1", prob{9, `"S01" isn't a slice id`}),
	invalidRow("D9/S0", "D9-2", prob{9, `"S0" isn't a slice id`}),
	invalidRow("D9/Step-1", "D9-3", prob{9, `"Step 1" isn't a slice id`}),
	invalidRow("D10", "D10", prob{9, "S1 has no title"}),
	sliceRow("D11/bold", "D11-1", slice1, slice2),
	sliceRow("D11/lower-case", "D11-2", slice1, slice2),
	sliceRow("D12", "D12", "S1 #11 Pay: card only | none", slice2),
	invalidRow("D13", "D13", prob{14, "S1 is defined more than once"}),
	sliceRow("D14/code-block", "D14-1", slice1, slice2),
	sliceRow("D14/block-quote", "D14-2", slice1, slice2),
	sliceRow("D15", "D15", slice1, slice2),
	sliceRow("D16", "D16", slice1, slice2),
	sliceRow("D17", "D17", slice1, slice2),
	sliceRow("D18/bullet", "D18-1", slice1, slice2),
	sliceRow("D18/ordered", "D18-2", slice1, slice2),
	sliceRow("D18/case-and-spaces", "D18-3", slice1, slice2),
	invalidRow("D19", "D19", prob{14, "S2 has no Blocked by:"}),
	invalidRow("D20", "D20", prob{14, "S2 has no Blocked by:"}),
	invalidRow("D21", "D21", prob{14, "S2 has no Blocked by:"}),
	invalidRow("D22", "D22", prob{18, "S2 has more than one Blocked by:"}),
	invalidRow("D23/trailing-comma", "D23-1", prob{17, "empty entry"}),
	invalidRow("D23/empty-entry", "D23-2", prob{17, "empty entry"}, prob{17, "S3 isn't a slice in this design"}),
	invalidRow("D23/no-comma", "D23-3", prob{17, `"S1 S3" isn't a slice id`}),
	invalidRow("D23/none-and-id", "D23-4", prob{17, "none can't be combined"}),
	invalidRow("D23/undefined", "D23-5", prob{17, "S9 isn't a slice in this design"}),
	invalidRow("D23/twice", "D23-6", prob{17, "S1 is listed twice"}),
	invalidRow("D23/itself", "D23-7", prob{17, "S2 can't be blocked by itself"}),
	invalidRow("D24", "D24", prob{9, "cycle: S1 → S2 → S1"}),
	sliceRow("D25", "D25", slice1, slice2),
	closedDropped(sliceRow("D26", "D26", slice1, slice2+" | dropped: cut from scope")),
	invalidRow("D27/empty-reason", "D27-1", prob{18, "S2's Dropped: has no reason"}),
	invalidRow("D27/twice", "D27-2", prob{19, "S2 has more than one Dropped:"}),
	closedDropped(sliceRow("D28", "D28", slice1, slice2+" | dropped: cut from scope", "S3 - Refunds | S2")),
	// D28's status: with a ticket, S3 isn't blocked by dropped S2.
	statusRow("D28/status", func(f *fake) {
		withDesign("D28")(f)
		f.closeIssue(12, "NOT_PLANNED") // an open dropped slice is a finding
		f.issue(13, "ADP-Slice: S3")
		f.link(10, 13)
	}, 10, map[string]string{"S1": "ready_to_start", "S3": "ready_to_start"}),
	sliceRow("D29", "D29", slice1, slice2),
	// A slice ticket's report has its change's design-invalid.
	{id: "D4/slice-ticket", args: []string{"list", "11"}, form: "list <N>", given: withDesign("D4"),
		text:  []string{"#11: slice ticket S1 of change #10", "design-invalid", "no Slices section"},
		probs: []prob{{0, "no Slices section"}}},

	// Findings, spec §2.5.
	findingRow("K5", func(f *fake) { f.facts.Issues[30].Labels = []string{model.LabelChange, model.LabelQuickfix} }, 30,
		[]string{"both-labels i:30"}, map[string]string{"status": "none"}, "both"),
	findingRow("K6", func(f *fake) { f.facts.Issues[12].Labels = []string{model.LabelQuickfix} }, 10,
		[]string{"not-a-slice-ticket i:12 c:10 q:12"}, map[string]string{"status": "none", "S1": "none", "S2": "none"}, "labeled"),
	findingRow("K7", func(f *fake) { f.facts.Issues[12].Body = "" }, 10,
		[]string{"not-a-slice-ticket i:12 c:10"}, map[string]string{"status": "none", "S1": "none"}, "no `ADP-Slice:` line"),
	findingRow("K8", func(f *fake) { f.facts.Issues[12].Body = "ADP-Slice: S02" }, 10,
		[]string{"not-a-slice-ticket i:12 c:10"}, map[string]string{"status": "none"}, "isn't valid"),
	findingRow("K9", func(f *fake) { f.facts.Issues[12].Body = "ADP-Slice: S2\nADP-Slice: S2" }, 10,
		[]string{"not-a-slice-ticket i:12 c:10"}, map[string]string{"status": "none"}, "more than one"),
	findingRow("K10", func(f *fake) { f.facts.Issues[12].Body = "ADP-Slice: S1" }, 10,
		[]string{"duplicate-slice-id i:11 i:12 s:S1 c:10"}, map[string]string{"status": "none", "S1": "none"}),
	findingRow("K11", func(f *fake) { f.facts.Issues[30].Body = "ADP-Slice: S3" }, 30,
		[]string{"stray-slice-line i:30"}, map[string]string{"status": "none"}),
	findingRow("K12", func(f *fake) { f.facts.Issues[10].Labels = nil }, 11,
		[]string{"stray-slice-line i:11"}, map[string]string{"status": "none"}),
	findingRow("K13", func(f *fake) { f.facts.Issues[10].Labels = nil }, 10,
		[]string{"folder-issue-not-change i:10 f:docs/changes/10-pay/"}, map[string]string{"status": "none"}),
	findingRow("K14", func(f *fake) { f.link(10, 20) }, 10,
		[]string{"not-a-slice-ticket i:20 c:10 q:20"}, map[string]string{"status": "none"}, "labeled"),
	findingRow("K14/quickfix", func(f *fake) { f.link(10, 20) }, 20,
		[]string{"not-a-slice-ticket i:20 c:10 q:20"}, map[string]string{"status": "none"}),
	findingRow("K17", func(f *fake) { f.issue(50, "", model.LabelChange); f.link(50, 10) }, 50,
		[]string{"not-a-slice-ticket i:10 c:10 c:50"}, map[string]string{"status": "none"}, "labeled"),
	findingRow("K17/10", func(f *fake) { f.issue(50, "", model.LabelChange); f.link(50, 10) }, 10,
		[]string{"not-a-slice-ticket i:10 c:10 c:50"}, map[string]string{"status": "none", "S1": "none"}),
	findingRow("C4", func(f *fake) { f.facts.Paths = []string{designPath} }, 10,
		[]string{"folder-without-spec f:docs/changes/10-pay/ c:10"}, map[string]string{"status": "none"}),
	findingRow("C5", func(f *fake) { f.facts.Paths = append(f.facts.Paths, "libs/x/docs/changes/10-other/spec.md") }, 10,
		[]string{"folder-number-reused f:docs/changes/10-pay/ f:libs/x/docs/changes/10-other/ c:10"}, map[string]string{"status": "none"}),
	findingRow("C11", func(f *fake) { f.facts.Paths = append(f.facts.Paths, "docs/changes/30-x/spec.md") }, 30,
		[]string{"folder-issue-not-change i:30 f:docs/changes/30-x/"}, map[string]string{"status": "none"}),
	findingRow("C12", func(f *fake) { f.facts.Paths = append(f.facts.Paths, "docs/changes/20-x/spec.md") }, 20,
		[]string{"folder-issue-not-change i:20 f:docs/changes/20-x/ q:20"}, map[string]string{"status": "none"}),
	findingRow("S17", func(f *fake) { f.closeIssue(10, "COMPLETED") }, 10,
		[]string{"open-slice-under-closed-change i:11 c:10", "open-slice-under-closed-change i:12 c:10"},
		map[string]string{"status": "none", "S1": "none"}),
	findingRow("S19", withDesign("D26"), 10,
		[]string{"open-dropped-slice i:12 s:S2 c:10"}, map[string]string{"status": "none", "S1": "none"}),
	findingRow("S20", func(f *fake) { f.facts.Issues[12].Body = "ADP-Slice: S9" }, 10,
		[]string{"unknown-slice i:12 s:S9 c:10"}, map[string]string{"status": "none"}),
	findingRow("S21", func(f *fake) { f.facts.Paths = []string{"docs/changes/10-pay/spec.md"} }, 10,
		[]string{"unknown-slice i:11 s:S1 c:10", "unknown-slice i:12 s:S2 c:10"}, map[string]string{"status": "none"}, "no design.md"),
	findingRow("S21/slice-ticket", func(f *fake) { f.facts.Paths = []string{"docs/changes/10-pay/spec.md"} }, 11,
		[]string{"unknown-slice i:11 s:S1 c:10", "unknown-slice i:12 s:S2 c:10"}, map[string]string{"status": "none", "change_status": "none"}),
	findingRow("S22", func(f *fake) {
		noSubIssues(f)
		f.facts.Paths = []string{"README.md"}
		f.issue(13, "")
		f.link(10, 13)
	}, 10, []string{"not-a-slice-ticket i:13 c:10"}, map[string]string{"status": "none"}, "no `ADP-Slice:` line"),
	findingRow("S23", withDesign("D19"), 10,
		[]string{"design-invalid f:docs/changes/10-pay/ c:10"}, map[string]string{"status": "none"}),
	findingRow("S23/slice-ticket", withDesign("D19"), 12,
		[]string{"design-invalid f:docs/changes/10-pay/ c:10"}, map[string]string{"status": "none", "change_status": "none"}),
	findingRow("P2", func(f *fake) { f.openPR(40, "ADP-Ticket: #110") }, 11,
		nil, map[string]string{"status": "ready_to_start"}),
	findingRow("P11", func(f *fake) { f.openPR(40, "ADP-Ticket: #30") }, 30,
		[]string{"pr-names-outside-adp i:30 p:40"}, map[string]string{"status": "none"}),
	findingRow("P12", func(f *fake) { f.openPROn(40, "release-1", "ADP-Ticket: #11") }, 10,
		[]string{"pr-off-branch p:40 c:10"}, map[string]string{"status": "none", "S1": "none"}, "release-1"),
	findingRow("P12/slice-ticket", func(f *fake) { f.openPROn(40, "release-1", "ADP-Ticket: #11") }, 11,
		[]string{"pr-off-branch p:40 c:10"}, map[string]string{"status": "none"}),
	findingRow("P16", func(f *fake) { f.closeIssue(20, "COMPLETED"); f.openPR(40, "ADP-Ticket: #20") }, 20,
		[]string{"pr-names-closed i:20 p:40 q:20"}, map[string]string{"status": "none"}),
	// A closed slice ticket's PR takes away its change's status.
	findingRow("P16/slice-ticket", func(f *fake) { f.closeIssue(11, "COMPLETED"); f.openPR(40, "ADP-Ticket: #11") }, 10,
		[]string{"pr-names-closed i:11 p:40 c:10"}, map[string]string{"status": "none"}),
	// A finding in another change, or about another quickfix, isn't reported.
	findingRow("S16/findings", func(f *fake) { f.facts.Issues[12].Body = "ADP-Slice: S1" }, 20,
		nil, map[string]string{"status": "ready_to_start"}),
	findingRow("M5", func(f *fake) { f.openPR(40, "- ADP-Ticket: #11") }, 11,
		nil, map[string]string{"status": "ready_to_start"}),
	findingRow("M6", func(f *fake) { f.openPR(40, "<!-- ADP-Ticket: an issue number, or none -->") }, 11,
		nil, map[string]string{"status": "ready_to_start"}),
	findingRow("M8", func(f *fake) { f.openPR(40, "ADP-Tikcet: #11") }, 11,
		nil, map[string]string{"status": "ready_to_start"}),
	findingRow("M11", func(f *fake) { f.facts.Issues[12].Body = "ADP-Slice: S2 S3" }, 10,
		[]string{"not-a-slice-ticket i:12 c:10"}, map[string]string{"status": "none"}, "isn't valid"),

	{id: "M10", args: []string{"list", "12"}, form: "list <N>",
		given:  func(f *fake) { f.facts.Issues[12].Body = "ADP-Slice: s2" },
		text:   []string{"#12: slice ticket S2 of change #10"},
		result: `{"number": 12, "kind": "slice", "change": 10, "slice_id": "S2", "status": ` + blockedByS1 + `, "change_status": ` + inProgress + `, "findings": []}`},
	{id: "E1", args: []string{"list", "10"},
		given:  func(f *fake) { f.errs["Repo"] = &model.NoLoginError{Host: "github.com"} },
		errMsg: "run `gh auth login`"},
	{id: "E2", args: []string{"list", "10"},
		given:  func(f *fake) { f.errs["RequireClone"] = gitsnap.ErrNotClone },
		errMsg: "not inside a git clone"},
	{id: "E5", args: []string{"list", "10"},
		given:  func(f *fake) { f.errs["Tree"] = errors.New("couldn't fetch main's head commit 0123abcd") },
		errMsg: "couldn't fetch"},
	{id: "E8", args: []string{"list", "ten"}, errMsg: `"ten" isn't an issue number`},
	{id: "E8/no-number", args: []string{"list"}, errMsg: "takes one issue number"},
	{id: "E8/unknown-flag", args: []string{"list", "10", "--bogus"}, errMsg: "unknown flag"},
	{id: "not-an-issue/pr", args: []string{"list", "5"}, errMsg: "#5 is a pull request, not an issue"},
	{id: "not-an-issue/missing", args: []string{"list", "99"}, errMsg: "#99 isn't an issue"},
}

func TestScenarios(t *testing.T) {
	ref := loadReference(t)
	seen := map[string]bool{}
	for _, r := range rows {
		t.Run(r.id, func(t *testing.T) {
			f := base()
			if r.given != nil {
				r.given(f)
			}
			// Text.
			res := Run(context.Background(), r.args, nil, f)
			if r.answers() {
				if res.Code != 0 || res.Stderr != "" {
					t.Fatalf("exit %d, stderr %q", res.Code, res.Stderr)
				}
				for _, s := range r.text {
					if !strings.Contains(res.Stdout, s) {
						t.Errorf("stdout lacks %q:\n%s", s, res.Stdout)
					}
				}
				for _, s := range r.findings {
					code, _, _ := strings.Cut(s, " ")
					hint := (rules.Finding{Code: code}).Hint()
					if !strings.Contains(res.Stdout, "  "+code+": ") || !strings.Contains(res.Stdout, "hint: "+hint) {
						t.Errorf("stdout lacks %s with its hint:\n%s", code, res.Stdout)
					}
				}
				for _, s := range r.slices {
					// sliceSummary's "S2 #12 Title | S1" is "S2 #12: Title; blocked by: S1" in text.
					id, rest, _ := strings.Cut(s, " ")
					ticket, rest, _ := strings.Cut(rest, " ")
					if ticket == "-" {
						ticket = "no ticket"
					}
					title, blocked, _ := strings.Cut(rest, " | ")
					want := fmt.Sprintf("%s %s: %s; blocked by: %s", id, ticket, title, strings.ReplaceAll(blocked, " | dropped: ", "; dropped: "))
					if !strings.Contains(res.Stdout, want) {
						t.Errorf("stdout lacks %q:\n%s", want, res.Stdout)
					}
				}
				for _, p := range r.probs {
					want := p.msg
					if p.line != 0 {
						want = fmt.Sprintf("line %d: ", p.line)
					}
					if !strings.Contains(res.Stdout, "design-invalid") || !strings.Contains(res.Stdout, want) || !strings.Contains(res.Stdout, p.msg) {
						t.Errorf("stdout lacks design-invalid with %q and %q:\n%s", want, p.msg, res.Stdout)
					}
				}
			} else {
				if res.Code != 1 || res.Stdout != "" || !strings.Contains(res.Stderr, r.errMsg) {
					t.Errorf("want exit 1, no stdout and %q on stderr; got exit %d, stdout %q, stderr %q",
						r.errMsg, res.Code, res.Stdout, res.Stderr)
				}
			}

			// JSON (E8 for error rows).
			res = Run(context.Background(), append(clone(r.args), "--json"), nil, f)
			var doc map[string]any
			if err := json.Unmarshal([]byte(res.Stdout), &doc); err != nil {
				t.Fatalf("--json stdout isn't one JSON document: %v\n%s", err, res.Stdout)
			}
			if doc["version"] != adp.Version() {
				t.Errorf("version = %v, want %s", doc["version"], adp.Version())
			}
			if doc["command"] != "list" {
				t.Errorf("command = %v, want list", doc["command"])
			}
			if r.findings != nil {
				result, _ := doc["result"].(map[string]any)
				if res.Code != 0 || result == nil {
					t.Fatalf("exit %d, %s", res.Code, res.Stdout)
				}
				checkFindings(t, result, r.findings, r.msgs)
			}
			if r.status != nil {
				result, _ := doc["result"].(map[string]any)
				if res.Code != 0 || result == nil {
					t.Fatalf("exit %d, %s", res.Code, res.Stdout)
				}
				got := statuses(result)
				for k, want := range r.status {
					if got[k] != want {
						t.Errorf("%s = %q, want %q", k, got[k], want)
					}
				}
			} else if r.slices != nil || r.probs != nil {
				result, _ := doc["result"].(map[string]any)
				if res.Code != 0 || result == nil {
					t.Fatalf("exit %d, %s", res.Code, res.Stdout)
				}
				checkDesignResult(t, result, r.slices, r.probs)
			} else if r.result != "" {
				var want any
				if err := json.Unmarshal([]byte(r.result), &want); err != nil {
					t.Fatal(err)
				}
				if res.Code != 0 || !reflect.DeepEqual(doc["result"], want) || doc["error"] != nil {
					t.Errorf("exit %d, result %v, want exit 0, result %v", res.Code, doc["result"], want)
				}
			} else {
				e, _ := doc["error"].(map[string]any)
				msg, _ := e["message"].(string)
				if res.Code != 1 || doc["result"] != nil || !strings.Contains(msg, r.errMsg) || res.Stderr != "" {
					t.Errorf("want exit 1 and an error document with %q; got exit %d, %s, stderr %q",
						r.errMsg, res.Code, res.Stdout, res.Stderr)
				}
			}
			ref.check(t, r.form, doc, seen)
		})
	}
	ref.checkAllSeen(t, seen)
}

// checkFindings checks a list <N> result's findings against want, in any
// order, each with its catalogue hint, and that some message has each of
// msgs.
func checkFindings(t *testing.T, result map[string]any, want, msgs []string) {
	t.Helper()
	list, _ := result["findings"].([]any)
	var got, messages []string
	for _, f := range list {
		f := f.(map[string]any)
		got = append(got, findingSummary(f))
		messages = append(messages, f["message"].(string))
		if f["hint"] != (rules.Finding{Code: f["code"].(string)}).Hint() {
			t.Errorf("%s: hint %v", f["code"], f["hint"])
		}
	}
	slices.Sort(got)
	want = slices.Sorted(slices.Values(want))
	if !slices.Equal(got, want) {
		t.Errorf("findings:\n  %s\nwant:\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
	for _, m := range msgs {
		if !slices.ContainsFunc(messages, func(s string) bool { return strings.Contains(s, m) }) {
			t.Errorf("no finding's message has %q: %q", m, messages)
		}
	}
}

// checkDesignResult checks a list <N> result's slices, or its one
// design-invalid finding and its problems.
func checkDesignResult(t *testing.T, result map[string]any, slices []string, probs []prob) {
	t.Helper()
	findings, _ := result["findings"].([]any)
	if probs == nil {
		if len(findings) != 0 {
			t.Errorf("findings: %v", findings)
		}
		if got := sliceSummary(result); strings.Join(got, "\n") != strings.Join(slices, "\n") {
			t.Errorf("slices:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(slices, "\n"))
		}
		return
	}
	if result["kind"] == "change" && result["slices"] != nil {
		t.Errorf("slices = %v, want null for an invalid design", result["slices"])
	}
	if len(findings) != 1 {
		t.Fatalf("findings = %v, want one design-invalid", findings)
	}
	f := findings[0].(map[string]any)
	want := map[string]any{"code": "design-invalid", "message": designPath + " doesn't fit the slice format",
		"folders": []any{"docs/changes/10-pay/"}, "changes": []any{float64(10)}}
	for k, v := range want {
		if !reflect.DeepEqual(f[k], v) {
			t.Errorf("finding %s = %v, want %v", k, f[k], v)
		}
	}
	if f["hint"] != (rules.Finding{Code: "design-invalid"}).Hint() {
		t.Errorf("finding hint = %v", f["hint"])
	}
	got, _ := f["problems"].([]any)
	if len(got) != len(probs) {
		t.Fatalf("problems = %v, want %d", got, len(probs))
	}
	for i, p := range got {
		p := p.(map[string]any)
		var wantLine any
		if probs[i].line != 0 {
			wantLine = float64(probs[i].line)
		}
		msg, _ := p["message"].(string)
		if p["line"] != wantLine || !strings.Contains(msg, probs[i].msg) {
			t.Errorf("problem %d = line %v %q, want line %v with %q", i, p["line"], msg, wantLine, probs[i].msg)
		}
	}
}

func clone(s []string) []string { return append([]string(nil), s...) }

func TestVersionAndHelp(t *testing.T) {
	t.Run("E9", func(t *testing.T) {
		res := Run(context.Background(), []string{"--version"}, nil, nil)
		if res.Code != 0 || res.Stdout != adp.Version()+"\n" {
			t.Errorf("adp --version: exit %d, stdout %q", res.Code, res.Stdout)
		}
	})
	// E10's `adp check --help` comes with `adp check` (S8).
	for _, args := range [][]string{{"--help"}, {"list", "--help"}, {"help", "list"}, {}} {
		t.Run("E10/"+strings.Join(args, "_"), func(t *testing.T) {
			res := Run(context.Background(), args, nil, nil)
			if res.Code != 0 || !strings.Contains(res.Stdout, "Usage:") {
				t.Errorf("adp %v: exit %d, stdout %q, stderr %q", args, res.Code, res.Stdout, res.Stderr)
			}
		})
	}
}
