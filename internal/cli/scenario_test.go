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

	"github.com/smoyerx/adp"
	"github.com/smoyerx/adp/internal/github"
	"github.com/smoyerx/adp/internal/gitsnap"
	"github.com/smoyerx/adp/internal/grammar"
	"github.com/smoyerx/adp/internal/model"
	"github.com/smoyerx/adp/internal/rules"
)

// fake is a Source over fixed facts, with injectable errors.
type fake struct {
	facts *model.Facts
	prs   map[int]bool
	errs  map[string]error

	checkPRs  map[int]*model.PR // the PRs adp check reads by number
	headFiles map[string][]byte // files at those PRs' heads, by path
	headGone  []string          // paths at main that aren't at those PRs' heads, such as a renamed file's old path
	// headSkills is the entries under the installed skills' directories at
	// those PRs' heads; nil for what adp install of the running version
	// commits, without links (check_skills_test.go).
	headSkills []model.TreeEntry

	// For adp pass-old-prs (pass_old_prs_test.go): each commit's entries
	// in the directories adp install writes in, each open PR's merge base,
	// by its head, and each commit's adp-check results.
	entries    map[string][]model.TreeEntry
	mergeBases map[string]string
	results    map[string]model.CheckResults

	// As a Writer (quickfix_test.go): each call, in order, and the call,
	// from 1, that fails.
	calls  []string
	failAt int

	// For adp pr (pr_test.go): the clone's current branch, "" when
	// detached, and its head; and each branch's head on GitHub.
	branch, localHead string
	remoteHeads       map[string]string

	// For adp implement: the current user's login.
	viewer string

	// For adp closeout: each comment posted, by issue.
	comments map[int]string

	// For adp tickets: the anchors of GitHub's render of design.md; and
	// each path rendered.
	anchors  []string
	rendered []string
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
	out, notIssues := f.read(numbers)
	if len(notIssues) > 0 {
		n := notIssues[0]
		return nil, &model.NotIssueError{Number: n, IsPR: f.prs[n]}
	}
	return out, nil
}

// Overview returns every open labeled issue with its sub-issues, and each
// number as Issues does, with the numbers that aren't issues.
func (f *fake) Overview(_ context.Context, _ model.Repo, numbers []int) (map[int]*model.Issue, []int, error) {
	if err := f.errs["Overview"]; err != nil {
		return nil, nil, err
	}
	out, notIssues := f.read(numbers)
	for n, i := range f.facts.Issues {
		if i.State == "OPEN" && (i.HasLabel(model.LabelChange) || i.HasLabel(model.LabelQuickfix)) {
			f.copyInto(out, n)
			for _, s := range i.SubIssues {
				f.copyInto(out, s)
			}
		}
	}
	return out, notIssues, nil
}

func (f *fake) copyInto(out map[int]*model.Issue, n int) {
	if i := f.facts.Issues[n]; i != nil {
		c := *i
		c.Assignees = slices.Clone(i.Assignees)
		out[n] = &c
	}
}

func (f *fake) read(numbers []int) (map[int]*model.Issue, []int) {
	out := map[int]*model.Issue{}
	var notIssues []int
	for _, n := range numbers {
		i := f.facts.Issues[n]
		if i == nil || f.prs[n] {
			notIssues = append(notIssues, n)
			continue
		}
		f.copyInto(out, n)
		if p := f.facts.Issues[i.Parent]; p != nil {
			f.copyInto(out, p.Number)
			for _, s := range p.SubIssues {
				f.copyInto(out, s)
			}
		}
		for _, s := range i.SubIssues {
			f.copyInto(out, s)
		}
	}
	return out, notIssues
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

func (f *fake) Viewer(context.Context, model.Repo) (string, error) {
	if err := f.errs["Viewer"]; err != nil {
		return "", err
	}
	return f.viewer, nil
}

func (f *fake) Render(_ context.Context, _ model.Repo, path string) ([]string, error) {
	f.rendered = append(f.rendered, path)
	if err := f.errs["Render"]; err != nil {
		return nil, err
	}
	if f.anchors != nil {
		return f.anchors, nil
	}
	// By default, one anchor per heading of the design, as GitHub's render
	// gives them: a slice's is its id, lower-cased, then "-anchor".
	d, _ := grammar.ParseDesign(f.facts.Files[path])
	out := make([]string, d.Headings)
	for i := range out {
		out[i] = fmt.Sprintf("heading-%d", i)
	}
	for _, sl := range d.Slices {
		out[sl.Heading] = strings.ToLower(sl.ID) + "-anchor"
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

const designPath = "devdocs/changes/10-pay/design.md"

// base builds spec §3's base state.
func base() *fake {
	f := &fake{
		facts: &model.Facts{
			Repo:   model.Repo{Host: "github.com", Owner: "acme", Name: "shop", DefaultBranch: "main", HeadOID: "0123abcd"},
			Issues: map[int]*model.Issue{},
			// libs/x/devdocs/ exists, and libs/y/ with no devdocs/ (#54's spec §3).
			Paths: []string{"README.md", "devdocs/changes/10-pay/spec.md", designPath, "libs/x/devdocs/glossary.md", "libs/y/main.go"},
			Files: map[string][]byte{designPath: design("D1")},
		},
		prs:       map[int]bool{5: true},
		errs:      map[string]error{},
		checkPRs:  map[int]*model.PR{},
		headFiles: map[string][]byte{},

		entries:    map[string][]model.TreeEntry{},
		mergeBases: map[string]string{},
		results:    map[string]model.CheckResults{},

		branch:      "work",
		localHead:   "w0rk",
		remoteHeads: map[string]string{"main": "0123abcd", "work": "w0rk"},
		viewer:      "me",
	}
	f.issue(10, "", model.LabelChange)
	f.issue(11, "ADP-Slice: S1")
	f.issue(12, "ADP-Slice: S2")
	f.issue(20, "", model.LabelQuickfix)
	f.issue(30, "")
	for n, title := range map[int]string{10: "Card payments", 11: "Walking skeleton", 12: "Declined cards",
		20: "Fix the receipt's rounding", 30: "Refund flow"} {
		f.facts.Issues[n].Title = title
	}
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

// moveFolder replaces devdocs/changes/10-pay/ with the given folders.
func (f *fake) moveFolder(to ...string) {
	paths := []string{"README.md"}
	for _, d := range to {
		paths = append(paths, d+"spec.md", d+"design.md")
		f.facts.Files[d+"design.md"] = design("D1")
	}
	f.facts.Paths = paths
}

// withDesign makes devdocs/changes/10-pay/design.md a D row's design.
func withDesign(name string) func(*fake) {
	return func(f *fake) { f.facts.Files[designPath] = design(name) }
}

// withADR adds an ADR file to the default branch.
func withADR(path, content string) func(*fake) {
	return func(f *fake) {
		f.facts.Paths = append(f.facts.Paths, path)
		f.facts.Files[path] = []byte(content)
	}
}

// ADR texts.
const (
	acceptedADR   = "---\nstatus: accepted\nsuperseded_by: null\n---\n# Use Go\n"
	supersededADR = "---\nstatus: superseded\nsuperseded_by: ADR-12-y\n---\n# X\n"
)

// adrsRow runs adp list with args and checks its adrs.
func adrsRow(id string, given func(*fake), args []string, adrs ...string) row {
	if adrs == nil {
		adrs = []string{}
	}
	return row{id: id, given: given, args: append([]string{"list"}, args...), adrs: adrs}
}

// adrSummary renders a result's adrs as "name|project_path|status|superseded_by",
// with "-" for null.
func adrSummary(result map[string]any) []string {
	out := []string{}
	list, _ := result["adrs"].([]any)
	for _, a := range list {
		a := a.(map[string]any)
		var parts []string
		for _, k := range []string{"name", "project_path", "status", "superseded_by"} {
			v, _ := a[k].(string)
			if a[k] == nil {
				v = "-"
			}
			parts = append(parts, v)
		}
		out = append(out, strings.Join(parts, "|"))
	}
	return out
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
	env   []string // the process environment

	text   []string // substrings of stdout (or of stderr, when exit is 1)
	result string   // the JSON result, or "" for an error row
	errMsg string   // a substring of the error message, for an error row

	// D rows check the result's slices, or its one design-invalid finding,
	// instead of the whole result.
	slices []string // as sliceSummary gives them
	probs  []prob

	// Status rows check only the statuses named, by statuses' keys.
	status map[string]string

	// Overview rows check the result as overviewSummary gives it.
	overview []string

	// Finding rows also check every finding, as findingSummary gives them,
	// in any order, and that some finding's message has each of msgs.
	findings []string
	msgs     []string

	// ADR rows check the result's adrs, as adrSummary gives them; with
	// noADRs, that the result has no adrs field.
	adrs   []string
	noADRs bool

	// adp check rows check whether it passes and its failures.
	check *checkWant

	// Evidence rows check list <N>'s state, prs and tickets, which don't
	// depend on findings, as evidenceSummary gives them.
	evidence []string

	// Write rows run a write command (quickfix_test.go).
	write *writeWant

	// adp pr rows (pr_test.go).
	pr *prWant

	// adp pass-old-prs rows (pass_old_prs_test.go).
	passOld *passOldWant

	// adp install rows (install_test.go).
	install *installWant
}

// answers reports whether the row expects an answer rather than an error.
func (r row) answers() bool {
	return r.result != "" || r.slices != nil || r.probs != nil || r.status != nil || r.findings != nil || r.overview != nil ||
		r.adrs != nil || r.noADRs || r.evidence != nil
}

// evidenceRow runs adp list <n> and checks its findings, and its state,
// prs and tickets as evidenceSummary gives them.
func evidenceRow(id string, given func(*fake), n int, findings []string, evidence ...string) row {
	r := findingRow(id, given, n, findings, nil)
	r.evidence = evidence
	return r
}

// evidenceSummary renders a list <N> result's state, prs and tickets, one
// line each: "state open", "prs open 40 | merged 41", and "ticket #12 S2
// open: open 40 | merged" for each of tickets.
func evidenceSummary(result map[string]any) []string {
	prs := func(v any) string {
		m, _ := v.(map[string]any)
		out := []string{}
		for _, k := range []string{"open", "merged"} {
			part := k
			list, _ := m[k].([]any)
			for _, n := range list {
				part += fmt.Sprintf(" %v", n)
			}
			out = append(out, part)
		}
		return strings.Join(out, " | ")
	}
	out := []string{fmt.Sprintf("state %v", result["state"])}
	if v, ok := result["prs"]; ok {
		out = append(out, "prs "+prs(v))
	}
	list, _ := result["tickets"].([]any)
	for _, v := range list {
		t := v.(map[string]any)
		out = append(out, fmt.Sprintf("ticket #%v %v %v: %s", t["number"], t["slice_id"], t["state"], prs(t["prs"])))
	}
	return out
}

// overviewRow runs adp list with args and checks its result as
// overviewSummary gives it, and, for the overview, its findings.
func overviewRow(id string, given func(*fake), args []string, overview, findings []string, msgs ...string) row {
	if !slices.Contains(args, "--changes") && findings == nil {
		findings = []string{}
	}
	return row{id: id, given: given, args: append([]string{"list"}, args...),
		overview: overview, findings: findings, msgs: msgs}
}

// overviewSummary renders an overview or --changes result: "change #10
// folder status" for each change, then "  S1 #11 status" for each of its
// slices and "  <finding>" for each of its findings, then "quickfix #20
// status" for each quickfix. Statuses are as statusSummary gives them.
func overviewSummary(result map[string]any) []string {
	out := []string{}
	changes, _ := result["changes"].([]any)
	for _, c := range changes {
		c := c.(map[string]any)
		folder := "-"
		if f, ok := c["folder"].(string); ok {
			folder = f
		}
		out = append(out, fmt.Sprintf("change #%d %s %s", int(c["number"].(float64)), folder, statusSummary(c["status"])))
		list, _ := c["slices"].([]any)
		for _, sl := range list {
			sl := sl.(map[string]any)
			ticket := "-"
			if n, ok := sl["ticket"].(float64); ok {
				ticket = fmt.Sprintf("#%d", int(n))
			}
			out = append(out, fmt.Sprintf("  %s %s %s", sl["id"], ticket, statusSummary(sl["status"])))
		}
		fs, _ := c["findings"].([]any)
		for _, f := range fs {
			out = append(out, "  "+findingSummary(f.(map[string]any)))
		}
	}
	quickfixes, _ := result["quickfixes"].([]any)
	for _, q := range quickfixes {
		q := q.(map[string]any)
		out = append(out, fmt.Sprintf("quickfix #%d %s", int(q["number"].(float64)), statusSummary(q["status"])))
	}
	return out
}

// The base state's overview, as overviewSummary gives it.
var baseOverview = []string{
	"change #10 devdocs/changes/10-pay/ in_progress",
	"  S1 #11 ready_to_start",
	"  S2 #12 blocked S1",
	"quickfix #20 ready_to_start",
}

// prRow is an overview row with one open PR, #40, with the given
// description, and the base state's overview.
func prRow(id, body string, findings []string, msgs ...string) row {
	return overviewRow(id, func(f *fake) { f.openPR(40, body) }, nil, baseOverview, findings, msgs...)
}

// findingRow runs adp list <n> and checks its findings (none, for nil),
// the statuses named, and that some finding's message has each of msgs.
func findingRow(id string, given func(*fake), n int, findings []string, status map[string]string, msgs ...string) row {
	if findings == nil {
		findings = []string{}
	}
	return row{id: id, given: given, args: []string{"list", fmt.Sprint(n)},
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
	return row{id: id, given: given, args: []string{"list", fmt.Sprint(n)}, status: status, text: text}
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
	return row{id: id, given: withDesign(design), args: []string{"list", "10"}, slices: slices}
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
	return row{id: id, given: withDesign(design), args: []string{"list", "10"}, probs: probs}
}

// k1Result is adp list 10's result in the base state.
const k1Result = `{"number": 10, "title": "Card payments", "kind": "change", "state": "open", "prs": ` + noPRs + `, "tickets": ` + baseTickets + `, "folder": "devdocs/changes/10-pay/", "status": ` + inProgress + `, "findings": [], "slices": [
	{"id": "S1", "title": "Walking skeleton — one card payment end to end", "blocked_by": [], "dropped": null, "ticket": 11, "status": ` + readyToStart + `},
	{"id": "S2", "title": "Declined cards show an error", "blocked_by": ["S1"], "dropped": null, "ticket": 12, "status": ` + blockedByS1 + `}], "adrs": []}`

// A ticket named by no PR, and the base state's slice tickets.
const (
	noPRs       = `{"open": [], "merged": []}`
	baseTickets = `[{"number": 11, "slice_id": "S1", "state": "open", "prs": ` + noPRs + `},
		{"number": 12, "slice_id": "S2", "state": "open", "prs": ` + noPRs + `}]`
)

// The base state's statuses for change #10, and a no-folder result.
var (
	baseStatuses   = map[string]string{"status": "in_progress", "S1": "ready_to_start", "S2": "blocked S1"}
	noFolderResult = `{"number": 10, "title": "Card payments", "kind": "change", "state": "open", "prs": ` + noPRs + `, "tickets": [], "folder": null, "status": ` + specifying + `, "slices": null, "findings": [], "adrs": []}`
)

var rows = []row{
	{id: "K1", args: []string{"list", "10"},
		text: []string{"#10: change ticket", "title: Card payments", "folder: devdocs/changes/10-pay/",
			"S1 #11: Walking skeleton — one card payment end to end; blocked by: none",
			"S2 #12: Declined cards show an error; blocked by: S1"},
		result: k1Result},
	{id: "K2", args: []string{"list", "11"},
		text:   []string{"#11: slice ticket S1 of change #10"},
		result: `{"number": 11, "title": "Walking skeleton", "kind": "slice", "state": "open", "prs": ` + noPRs + `, "change": 10, "slice_id": "S1", "status": ` + readyToStart + `, "change_status": ` + inProgress + `, "findings": []}`},
	{id: "K3", args: []string{"list", "#20"},
		text:   []string{"#20: quickfix ticket", "title: Fix the receipt's rounding"},
		result: `{"number": 20, "title": "Fix the receipt's rounding", "kind": "quickfix", "state": "open", "prs": ` + noPRs + `, "status": ` + readyToStart + `, "findings": [], "adrs": []}`},
	{id: "K4", args: []string{"list", "30"},
		text:   []string{"#30: outside ADP", "title: Refund flow"},
		result: `{"number": 30, "title": "Refund flow", "kind": "outside", "state": "open", "status": null, "findings": []}`},
	{id: "K15", args: []string{"list", "10"},
		given:  func(f *fake) { f.issue(40, ""); f.link(40, 10) },
		text:   []string{"#10: change ticket", "folder: devdocs/changes/10-pay/"},
		result: k1Result},
	{id: "K16", args: []string{"list", "20"},
		given:  func(f *fake) { f.issue(40, ""); f.link(40, 20) },
		text:   []string{"#20: quickfix ticket"},
		result: `{"number": 20, "title": "Fix the receipt's rounding", "kind": "quickfix", "state": "open", "prs": ` + noPRs + `, "status": ` + readyToStart + `, "findings": [], "adrs": []}`},
	{id: "C1", args: []string{"list", "10"},
		given:  func(f *fake) { f.moveFolder("products/app1/devdocs/changes/10-pay/") },
		text:   []string{"folder: products/app1/devdocs/changes/10-pay/"},
		result: strings.Replace(k1Result, `"devdocs/changes/10-pay/"`, `"products/app1/devdocs/changes/10-pay/"`, 1)},
	{id: "C6", args: []string{"list", "10"},
		given:  and(noSubIssues, func(f *fake) { f.moveFolder("devdocs/changes/010-pay/") }),
		text:   []string{"folder: none", "status: Specifying"},
		result: noFolderResult},
	{id: "C7", args: []string{"list", "10"},
		given:  and(noSubIssues, func(f *fake) { f.moveFolder("devdocs/changes/10-/", "devdocs/changes/10/") }),
		text:   []string{"folder: none", "status: Specifying"},
		result: noFolderResult},
	{id: "C8", args: []string{"list", "10"},
		given:  and(noSubIssues, func(f *fake) { f.moveFolder("Devdocs/changes/10-pay/") }),
		text:   []string{"folder: none", "status: Specifying"},
		result: noFolderResult},
	{id: "C3", args: []string{"list", "10"},
		given:  and(noSubIssues, func(f *fake) { f.facts.Paths = []string{"devdocs/changes/10-pay/spec.md"} }),
		text:   []string{"status: Designing", "slices: none; the folder has no design.md"},
		result: `{"number": 10, "title": "Card payments", "kind": "change", "state": "open", "prs": ` + noPRs + `, "tickets": [], "folder": "devdocs/changes/10-pay/", "status": ` + designing + `, "slices": null, "findings": [], "adrs": []}`},
	{id: "C15", args: []string{"list", "10"},
		given: func(f *fake) {
			noSubIssues(f)
			f.facts.Paths = []string{"devdocs/changes/10-pay/Design.md", "devdocs/changes/10-pay/spec.md"}
			f.facts.Files["devdocs/changes/10-pay/Design.md"] = design("D1")
		},
		text:   []string{"status: Designing", "slices: none; the folder has no design.md"},
		result: `{"number": 10, "title": "Card payments", "kind": "change", "state": "open", "prs": ` + noPRs + `, "tickets": [], "folder": "devdocs/changes/10-pay/", "status": ` + designing + `, "slices": null, "findings": [], "adrs": []}`},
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
	{id: "D4/slice-ticket", args: []string{"list", "11"}, given: withDesign("D4"),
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
		[]string{"folder-issue-not-change i:10 f:devdocs/changes/10-pay/"}, map[string]string{"status": "none"}),
	findingRow("K14", func(f *fake) { f.link(10, 20) }, 10,
		[]string{"not-a-slice-ticket i:20 c:10 q:20"}, map[string]string{"status": "none"}, "labeled"),
	findingRow("K14/quickfix", func(f *fake) { f.link(10, 20) }, 20,
		[]string{"not-a-slice-ticket i:20 c:10 q:20"}, map[string]string{"status": "none"}),
	findingRow("K17", func(f *fake) { f.issue(50, "", model.LabelChange); f.link(50, 10) }, 50,
		[]string{"not-a-slice-ticket i:10 c:10 c:50"}, map[string]string{"status": "none"}, "labeled"),
	findingRow("K17/10", func(f *fake) { f.issue(50, "", model.LabelChange); f.link(50, 10) }, 10,
		[]string{"not-a-slice-ticket i:10 c:10 c:50"}, map[string]string{"status": "none", "S1": "none"}),
	findingRow("C4", func(f *fake) { f.facts.Paths = []string{designPath} }, 10,
		[]string{"folder-without-spec f:devdocs/changes/10-pay/ c:10"}, map[string]string{"status": "none"}),
	findingRow("C5", func(f *fake) { f.facts.Paths = append(f.facts.Paths, "libs/x/devdocs/changes/10-other/spec.md") }, 10,
		[]string{"folder-number-reused f:devdocs/changes/10-pay/ f:libs/x/devdocs/changes/10-other/ c:10"}, map[string]string{"status": "none"}),
	findingRow("C11", func(f *fake) { f.facts.Paths = append(f.facts.Paths, "devdocs/changes/30-x/spec.md") }, 30,
		[]string{"folder-issue-not-change i:30 f:devdocs/changes/30-x/"}, map[string]string{"status": "none"}),
	findingRow("C12", func(f *fake) { f.facts.Paths = append(f.facts.Paths, "devdocs/changes/20-x/spec.md") }, 20,
		[]string{"folder-issue-not-change i:20 f:devdocs/changes/20-x/ q:20"}, map[string]string{"status": "none"}),
	findingRow("S17", func(f *fake) { f.closeIssue(10, "COMPLETED") }, 10,
		[]string{"open-slice-under-closed-change i:11 c:10", "open-slice-under-closed-change i:12 c:10"},
		map[string]string{"status": "none", "S1": "none"}),
	findingRow("S19", withDesign("D26"), 10,
		[]string{"open-dropped-slice i:12 s:S2 c:10"}, map[string]string{"status": "none", "S1": "none"}),
	findingRow("S20", func(f *fake) { f.facts.Issues[12].Body = "ADP-Slice: S9" }, 10,
		[]string{"unknown-slice i:12 s:S9 c:10"}, map[string]string{"status": "none"}),
	findingRow("S21", func(f *fake) { f.facts.Paths = []string{"devdocs/changes/10-pay/spec.md"} }, 10,
		[]string{"unknown-slice i:11 s:S1 c:10", "unknown-slice i:12 s:S2 c:10"}, map[string]string{"status": "none"}, "no design.md"),
	findingRow("S21/slice-ticket", func(f *fake) { f.facts.Paths = []string{"devdocs/changes/10-pay/spec.md"} }, 11,
		[]string{"unknown-slice i:11 s:S1 c:10", "unknown-slice i:12 s:S2 c:10"}, map[string]string{"status": "none", "change_status": "none"}),
	findingRow("S22", func(f *fake) {
		noSubIssues(f)
		f.facts.Paths = []string{"README.md"}
		f.issue(13, "")
		f.link(10, 13)
	}, 10, []string{"not-a-slice-ticket i:13 c:10"}, map[string]string{"status": "none"}, "no `ADP-Slice:` line"),
	findingRow("S23", withDesign("D19"), 10,
		[]string{"design-invalid f:devdocs/changes/10-pay/ c:10"}, map[string]string{"status": "none"}),
	findingRow("S23/slice-ticket", withDesign("D19"), 12,
		[]string{"design-invalid f:devdocs/changes/10-pay/ c:10"}, map[string]string{"status": "none", "change_status": "none"}),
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

	// What abandon, adr and quickfix decide from when a finding takes the
	// status away (spec §3.10, SK21–SK29): an issue's state, the PRs that
	// name a ticket, and a change's slice tickets.
	evidenceRow("SK21/off-branch", func(f *fake) {
		f.openPROn(40, "release-1", "ADP-Ticket: #11")
		f.openPR(41, "ADP-Ticket: #12")
	}, 10, []string{"pr-off-branch p:40 c:10"},
		"state open", "prs open | merged", "ticket #11 S1 open: open 40 | merged", "ticket #12 S2 open: open 41 | merged"),
	evidenceRow("SK22", func(f *fake) { f.mergedPR(40, 11); f.mergedPR(41, 10) }, 10, nil,
		"state open", "prs open | merged 41", "ticket #11 S1 open: open | merged 40", "ticket #12 S2 open: open | merged"),
	evidenceRow("SK24/S19", and(withDesign("D26"), func(f *fake) { f.openPR(40, "ADP-Ticket: #12"); f.mergedPR(41, 12) }), 12,
		[]string{"open-dropped-slice i:12 s:S2 c:10"}, "state open", "prs open 40 | merged 41"),
	evidenceRow("SK24/S20", func(f *fake) { f.facts.Issues[12].Body = "ADP-Slice: S9"; f.mergedPR(40, 12) }, 10,
		[]string{"unknown-slice i:12 s:S9 c:10"},
		"state open", "prs open | merged", "ticket #11 S1 open: open | merged", "ticket #12 S9 open: open | merged 40"),
	evidenceRow("SK25", func(f *fake) { f.facts.Issues[12].Body = "" }, 10,
		[]string{"not-a-slice-ticket i:12 c:10"}, "state open", "prs open | merged", "ticket #11 S1 open: open | merged"),
	evidenceRow("SK26/closed", func(f *fake) { f.closeIssue(20, "COMPLETED"); f.openPR(40, "ADP-Ticket: #20") }, 20,
		[]string{"pr-names-closed i:20 p:40 q:20"}, "state closed", "prs open 40 | merged"),
	evidenceRow("SK26/outside", nil, 30, nil, "state open"),
	evidenceRow("SK28", func(f *fake) { f.openPROn(40, "release-1", "ADP-Ticket: #20") }, 20,
		[]string{"pr-off-branch p:40 q:20"}, "state open", "prs open 40 | merged"),

	{id: "M10", args: []string{"list", "12"},
		given:  func(f *fake) { f.facts.Issues[12].Body = "ADP-Slice: s2" },
		text:   []string{"#12: slice ticket S2 of change #10"},
		result: `{"number": 12, "title": "Declined cards", "kind": "slice", "state": "open", "prs": ` + noPRs + `, "change": 10, "slice_id": "S2", "status": ` + blockedByS1 + `, "change_status": ` + inProgress + `, "findings": []}`},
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

	// The overview and --changes, spec §3.8.
	{id: "L1", args: []string{"list"}, overview: baseOverview, findings: []string{},
		text: []string{"changes:", "#10: Card payments; folder: devdocs/changes/10-pay/; status: In progress",
			"S1 #11: Walking skeleton — one card payment end to end; blocked by: none; status: Ready to start",
			"S2 #12: Declined cards show an error; blocked by: S1; status: Blocked by S1",
			"quickfixes:", "#20: Fix the receipt's rounding; status: Ready to start", "needs attention: nothing"}},
	{id: "L1/titles", args: []string{"list"}, result: `{"changes": [{"number": 10, "title": "Card payments", "folder": "devdocs/changes/10-pay/",
		"status": ` + inProgress + `, "slices": [
		{"id": "S1", "title": "Walking skeleton — one card payment end to end", "blocked_by": [], "dropped": null, "ticket": 11, "status": ` + readyToStart + `},
		{"id": "S2", "title": "Declined cards show an error", "blocked_by": ["S1"], "dropped": null, "ticket": 12, "status": ` + blockedByS1 + `}]}],
		"quickfixes": [{"number": 20, "title": "Fix the receipt's rounding", "status": {"value": "ready_to_start", "close_reason": null, "open_prs": [], "merged_prs": []}}],
		"findings": []}`},
	prRow("L2", "ADP-Ticket: #<num>", []string{"pr-field-invalid p:40"}),
	overviewRow("L3", func(f *fake) { f.facts.Issues[30].Body = "ADP-Slice: S3" }, nil, baseOverview, nil),
	{id: "L4", args: []string{"list", "--changes"},
		overview: []string{"change #10 devdocs/changes/10-pay/ in_progress"},
		text:     []string{"#10: Card payments; folder: devdocs/changes/10-pay/; status: In progress"}},
	{id: "L4/titles", args: []string{"list", "--changes"}, result: `{"changes": [{"number": 10, "title": "Card payments",
		"folder": "devdocs/changes/10-pay/", "status": ` + inProgress + `, "findings": []}]}`},
	overviewRow("L5", func(f *fake) { f.facts.Issues[12].Body = "ADP-Slice: S1" }, []string{"--changes"},
		[]string{"change #10 devdocs/changes/10-pay/ none", "  duplicate-slice-id i:11 i:12 s:S1 c:10"}, nil),
	overviewRow("L6", func(f *fake) { f.closeIssue(10, "COMPLETED") }, nil,
		[]string{"quickfix #20 ready_to_start"},
		[]string{"open-slice-under-closed-change i:11 c:10", "open-slice-under-closed-change i:12 c:10"}),
	// Every kind of evidence, and findings with each kind of subject.
	overviewRow("L1/evidence", func(f *fake) {
		f.openPR(40, "ADP-Ticket: #11")
		f.mergedPR(41, 11)
		f.openPR(42, "ADP-Ticket: #10")
		f.mergedPR(43, 10)
		f.openPR(44, "ADP-Ticket: #20")
		f.mergedPR(45, 20)
	}, nil, []string{
		"change #10 devdocs/changes/10-pay/ in_progress open #42 merged #43",
		"  S1 #11 in_progress open #40 merged #41",
		"  S2 #12 blocked S1",
		"quickfix #20 in_progress open #44 merged #45",
	}, nil),
	overviewRow("L1/findings", func(f *fake) {
		f.facts.Issues[12].Body = "ADP-Slice: S1"
		f.closeIssue(20, "COMPLETED")
		f.openPR(40, "ADP-Ticket: #20")
	}, nil, []string{"change #10 devdocs/changes/10-pay/ none", "  S1 - none", "  S2 - none"},
		[]string{"duplicate-slice-id i:11 i:12 s:S1 c:10", "pr-names-closed i:20 p:40 q:20"}),
	overviewRow("L4/evidence", func(f *fake) { f.openPR(42, "ADP-Ticket: #10"); f.mergedPR(43, 10) }, []string{"--changes"},
		[]string{"change #10 devdocs/changes/10-pay/ in_progress open #42 merged #43"}, nil),
	overviewRow("L5/subjects", func(f *fake) { f.link(10, 20); f.openPROn(40, "release-1", "ADP-Ticket: #11") }, []string{"--changes"},
		[]string{"change #10 devdocs/changes/10-pay/ none", "  not-a-slice-ticket i:20 c:10 q:20", "  pr-off-branch p:40 c:10"}, nil),
	// An overview and --changes with design-invalid, for its problems.
	overviewRow("L1/design-invalid", withDesign("D19"), nil,
		[]string{"change #10 devdocs/changes/10-pay/ none", "quickfix #20 ready_to_start"},
		[]string{"design-invalid f:devdocs/changes/10-pay/ c:10"}),
	overviewRow("L4/design-invalid", withDesign("D19"), []string{"--changes"},
		[]string{"change #10 devdocs/changes/10-pay/ none", "  design-invalid f:devdocs/changes/10-pay/ c:10"}, nil),
	overviewRow("C9", func(f *fake) { f.facts.Paths = append(f.facts.Paths, "devdocs/changes/99-x/spec.md") }, nil,
		baseOverview, []string{"folder-number-not-issue f:devdocs/changes/99-x/"}, "#99"),
	overviewRow("C10", func(f *fake) { f.facts.Paths = append(f.facts.Paths, "devdocs/changes/5-x/spec.md") }, nil,
		baseOverview, []string{"folder-number-not-issue f:devdocs/changes/5-x/"}, "#5"),
	prRow("P2/overview", "ADP-Ticket: #110", []string{"pr-names-non-issue p:40"}, "#110"),
	prRow("P3", "Fixes a typo.", nil),
	prRow("P4", "ADP-Ticket: none", nil),
	prRow("P5", "## Metadata\nADP-Ticket: #<num>\n", []string{"pr-field-invalid p:40"}, "isn't valid"),
	prRow("P6", "ADP-Ticket: #11\nADP-Ticket: #11", []string{"pr-field-invalid p:40"}, "more than one"),
	prRow("P7", "ADP-Ticket: #5", []string{"pr-names-non-issue p:40"}, "#5"),
	overviewRow("P13", func(f *fake) { f.openPROn(40, "release-1", "ADP-Ticket: #30") }, nil, baseOverview,
		[]string{"pr-off-branch p:40", "pr-names-outside-adp i:30 p:40"}),
	prRow("M4/space", "ADP-Ticket: # 11", []string{"pr-field-invalid p:40"}, "isn't valid"),
	prRow("M4/period", "ADP-Ticket: #11.", []string{"pr-field-invalid p:40"}),
	prRow("M4/leading-zero", "ADP-Ticket: #011", []string{"pr-field-invalid p:40"}),
	prRow("M4/two-numbers", "ADP-Ticket: #11 12", []string{"pr-field-invalid p:40"}),
	prRow("M4/none-for-now", "ADP-Ticket: none for now", []string{"pr-field-invalid p:40"}),
	prRow("M4/empty", "ADP-Ticket:", []string{"pr-field-invalid p:40"}),
	prRow("M9", "ADP-Ticket: #11\nADP-Ticket: #12", []string{"pr-field-invalid p:40"}, "more than one"),
	{id: "E3", args: []string{"list"},
		given: func(f *fake) {
			f.errs["Timeline"] = errors.New("reading pull requests that reference tickets from GitHub: API rate limit exceeded")
		},
		errMsg: "rate limit exceeded"},
	{id: "E4", args: []string{"list"},
		given:  func(f *fake) { f.errs["Overview"] = &github.FeatureError{Feature: "sub-issues"} },
		errMsg: "this GitHub host doesn't support sub-issues"},
	{id: "E4/list-N", args: []string{"list", "10"},
		given:  func(f *fake) { f.errs["Issues"] = &github.FeatureError{Feature: "sub-issues"} },
		errMsg: "this GitHub host doesn't support sub-issues"},
	// ADRs, spec §3.7.
	adrsRow("A1", withADR("devdocs/adr/10-use-go.md", acceptedADR), []string{"--adrs"}, "ADR-10-use-go|.|accepted|-"),
	adrsRow("A2", withADR("products/app1/devdocs/adr/10-x.md", supersededADR), []string{"--adrs"},
		"ADR-10-x|products/app1|superseded|ADR-12-y"),
	adrsRow("A3", withADR("devdocs/adr/use-x.md", acceptedADR), []string{"--adrs"}, "use-x|.|accepted|-"),
	adrsRow("A4/no-frontmatter", withADR("devdocs/adr/10-x.md", "# X\n\nstatus: accepted\n"), []string{"--adrs"}, "ADR-10-x|.|-|-"),
	adrsRow("A4/unparseable", withADR("devdocs/adr/10-x.md", "---\nstatus: [accepted\n---\n# X\n"), []string{"--adrs"}, "ADR-10-x|.|-|-"),
	adrsRow("A4/proposed", withADR("devdocs/adr/10-x.md", "---\nstatus: proposed\nsuperseded_by: null\n---\n# X\n"), []string{"--adrs"},
		"ADR-10-x|.|-|-"),
	adrsRow("A5", and(withADR("devdocs/adr/README.md", "# ADRs\n"), withADR("devdocs/adr/10-a.md", acceptedADR)), []string{"--adrs"},
		"ADR-10-a|.|accepted|-"),
	adrsRow("A6", withADR("devdocs/adr/old/10-x.md", acceptedADR), []string{"--adrs"}),
	adrsRow("A7", and(withADR("products/app1/devdocs/adr/10-x.md", acceptedADR), withADR("products/app1/sub/devdocs/adr/11-y.md", acceptedADR)),
		[]string{"--adrs", "products/app1"}, "ADR-10-x|products/app1|accepted|-"),
	adrsRow("A7/trailing-slash", and(withADR("products/app1/devdocs/adr/10-x.md", acceptedADR), withADR("products/app1/sub/devdocs/adr/11-y.md", acceptedADR)),
		[]string{"--adrs", "products/app1/"}, "ADR-10-x|products/app1|accepted|-"),
	adrsRow("A7/cleaned", withADR("products/app1/devdocs/adr/10-x.md", acceptedADR), []string{"--adrs", "/products/app1/"}, "ADR-10-x|products/app1|accepted|-"),
	adrsRow("A7/order", and(withADR("libs/x/devdocs/adr/2-b.md", acceptedADR), withADR("devdocs/adr/use-x.md", acceptedADR), withADR("devdocs/adr/10-a.md", acceptedADR)),
		[]string{"--adrs"}, "ADR-10-a|.|accepted|-", "use-x|.|accepted|-", "ADR-2-b|libs/x|accepted|-"),
	adrsRow("A8", and(withADR("devdocs/adr/10-a.md", acceptedADR), withADR("libs/x/devdocs/adr/11-b.md", acceptedADR)),
		[]string{"--adrs", "."}, "ADR-10-a|.|accepted|-"),
	{id: "A9", args: []string{"list", "--adrs", "no/such"}, errMsg: badProjectPath("no/such")},
	{id: "A9/file", args: []string{"list", "--adrs", "README.md"}, errMsg: badProjectPath("README.md")},
	adrsRow("A10", func(f *fake) { f.facts.Paths = append(f.facts.Paths, "libs/x/main.go") }, []string{"--adrs", "libs/x"}),
	adrsRow("A11", and(withADR("devdocs/adr/10-a.md", acceptedADR), withADR("libs/x/devdocs/adr/10-b.md", supersededADR), withADR("devdocs/adr/100-c.md", acceptedADR)),
		[]string{"10"}, "ADR-10-a|.|accepted|-", "ADR-10-b|libs/x|superseded|ADR-12-y"),
	adrsRow("A11/quickfix", and(withADR("devdocs/adr/20-q.md", acceptedADR), withADR("devdocs/adr/10-a.md", acceptedADR)), []string{"20"},
		"ADR-20-q|.|accepted|-"),
	{id: "A11/slice-ticket", args: []string{"list", "11"}, given: withADR("devdocs/adr/11-a.md", acceptedADR), noADRs: true},
	{id: "A11/outside", args: []string{"list", "30"}, given: withADR("devdocs/adr/30-a.md", acceptedADR), noADRs: true},
	{id: "E8/adrs-with-changes", args: []string{"list", "--adrs", "--changes"}, errMsg: "--adrs and --changes can't be used together"},
	{id: "E8/adrs-two-project-paths", args: []string{"list", "--adrs", "a", "b"}, errMsg: "adp list --adrs takes at most one project path"},
	{id: "E8/two-numbers", args: []string{"list", "10", "11"}, errMsg: "takes at most one issue number"},
	{id: "E8/changes-with-number", args: []string{"list", "10", "--changes"}, errMsg: "--changes takes no issue number"},
	{id: "E8/unknown-flag", args: []string{"list", "10", "--bogus"}, errMsg: "unknown flag"},
	{id: "not-an-issue/pr", args: []string{"list", "5"}, errMsg: "#5 is a pull request, not an issue"},
	{id: "not-an-issue/missing", args: []string{"list", "99"}, errMsg: "#99 isn't an issue"},
}

func TestScenarios(t *testing.T) {
	ref := readReference(t)
	seen := map[string]bool{}
	for _, r := range append(append(append(append(append(append(append(append(append(append(clone2(rows), quickfixRows...), implementRows...), closeoutRows...), abandonRows...), adrRows...), specRows...), designRows...), ticketsRows...), captureRows...), installRows...) {
		t.Run(r.id, func(t *testing.T) {
			plain := recordRow(t, false, func(t *testing.T) { runRow(t, ref, r, seen) })
			// V1: the same row, given --skill-version at the CLI's own
			// version, gives the same output, exit status and writes.
			t.Run("V1", func(t *testing.T) {
				if got := recordRow(t, true, func(t *testing.T) { runRow(t, ref, r, seen) }); !slices.Equal(got, plain) {
					t.Errorf("with --skill-version %s:\n%s\nwithout it:\n%s", adp.Version(), strings.Join(got, "\n"), strings.Join(plain, "\n"))
				}
			})
		})
	}
	ref.checkAllSeen(t, seen)
}

// runRow runs a scenario row on a fresh state, as text and as JSON, and
// checks it.
func runRow(t *testing.T, ref refDoc, r row, seen map[string]bool) {
	t.Helper()
	f := base()
	if r.given != nil {
		r.given(f)
	}
	if r.write != nil {
		runWriteRow(t, ref, r, seen)
		return
	}
	if r.pr != nil {
		runPRRow(t, ref, r, seen)
		return
	}
	if r.check != nil {
		runCheckRow(t, ref, r, f, seen)
		return
	}
	if r.passOld != nil {
		runPassOldRow(t, ref, r, f, seen)
		return
	}
	if r.install != nil {
		runInstallRow(t, ref, r, f, seen)
		return
	}
	// Only write rows write.
	defer func() {
		if len(f.calls) > 0 {
			t.Errorf("wrote %q", f.calls)
		}
	}()
	// Text.
	res := run(r.args, r.env, nil, f)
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
		for _, a := range r.adrs {
			name, _, _ := strings.Cut(a, "|")
			if !strings.Contains(res.Stdout, name+"  ") {
				t.Errorf("stdout lacks ADR %s:\n%s", name, res.Stdout)
			}
		}
		if r.adrs != nil && len(r.adrs) == 0 && !strings.Contains(res.Stdout, "no ADRs") {
			t.Errorf("stdout doesn't say there are no ADRs:\n%s", res.Stdout)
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
	res = run(append(clone(r.args), "--json"), r.env, nil, f)
	var doc map[string]any
	if err := json.Unmarshal([]byte(res.Stdout), &doc); err != nil {
		t.Fatalf("--json stdout isn't one JSON document: %v\n%s", err, res.Stdout)
	}
	if doc["version"] != adp.Version() {
		t.Errorf("version = %v, want %s", doc["version"], adp.Version())
	}
	if doc["command"] != r.args[0] {
		t.Errorf("command = %v, want %s", doc["command"], r.args[0])
	}
	if r.overview != nil {
		result, _ := doc["result"].(map[string]any)
		if res.Code != 0 || result == nil {
			t.Fatalf("exit %d, %s", res.Code, res.Stdout)
		}
		if got := overviewSummary(result); !slices.Equal(got, r.overview) {
			t.Errorf("overview:\n  %s\nwant:\n  %s", strings.Join(got, "\n  "), strings.Join(r.overview, "\n  "))
		}
	}
	if r.adrs != nil || r.noADRs {
		result, _ := doc["result"].(map[string]any)
		if res.Code != 0 || result == nil {
			t.Fatalf("exit %d, %s", res.Code, res.Stdout)
		}
		_, has := result["adrs"]
		if r.noADRs && has {
			t.Errorf("adrs = %v, want no adrs field", result["adrs"])
		}
		if got := adrSummary(result); r.adrs != nil && (!has || !slices.Equal(got, r.adrs)) {
			t.Errorf("adrs:\n  %s\nwant:\n  %s", strings.Join(got, "\n  "), strings.Join(r.adrs, "\n  "))
		}
	}
	if r.evidence != nil {
		result, _ := doc["result"].(map[string]any)
		if got := evidenceSummary(result); !slices.Equal(got, r.evidence) {
			t.Errorf("evidence:\n  %s\nwant:\n  %s", strings.Join(got, "\n  "), strings.Join(r.evidence, "\n  "))
		}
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
	} else if !r.answers() {
		e, _ := doc["error"].(map[string]any)
		msg, _ := e["message"].(string)
		if res.Code != 1 || doc["result"] != nil || !strings.Contains(msg, r.errMsg) || res.Stderr != "" {
			t.Errorf("want exit 1 and an error document with %q; got exit %d, %s, stderr %q",
				r.errMsg, res.Code, res.Stdout, res.Stderr)
		}
	}
	ref.check(t, doc, seen)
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
		"folders": []any{"devdocs/changes/10-pay/"}, "changes": []any{float64(10)}}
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

func clone2(rs []row) []row { return append([]row(nil), rs...) }

func TestVersionAndHelp(t *testing.T) {
	// E9 is also #103's spec V5: --version is unchanged by --skill-version.
	t.Run("E9", func(t *testing.T) {
		res := Run(context.Background(), []string{"--version"}, nil, nil, nil, nil)
		if res.Code != 0 || res.Stdout != adp.Version()+"\n" {
			t.Errorf("adp --version: exit %d, stdout %q", res.Code, res.Stdout)
		}
	})
	for _, args := range [][]string{{"--help"}, {"list", "--help"}, {"help", "list"}, {"check", "--help"}, {"quickfix", "--help"}, {"pass-old-prs", "--help"}, {}} {
		t.Run("E10/"+strings.Join(args, "_"), func(t *testing.T) {
			res := Run(context.Background(), args, nil, nil, nil, nil)
			if res.Code != 0 || !strings.Contains(res.Stdout, "Usage:") {
				t.Errorf("adp %v: exit %d, stdout %q, stderr %q", args, res.Code, res.Stdout, res.Stderr)
			}
		})
	}
}
