package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/smoyerx/adp"
	"github.com/smoyerx/adp/internal/bundle"
	"github.com/smoyerx/adp/internal/model"
	"github.com/smoyerx/adp/internal/rules"
)

// The fake's adp pass-old-prs side: entries by commit, merge bases and
// adp-check results.

func (f *fake) DirEntries(_ context.Context, _ model.Repo, commits, dirs []string) (map[string][]model.TreeEntry, error) {
	if err := f.errs["DirEntries"]; err != nil {
		return nil, err
	}
	if !slices.Equal(dirs, []string{bundle.SkillsDir, bundle.LinksDir, bundle.ScriptDir}) {
		return nil, fmt.Errorf("fake: DirEntries(%q), want the directories adp install writes in", dirs)
	}
	out := map[string][]model.TreeEntry{}
	for _, c := range commits {
		entries, ok := f.entries[c]
		if !ok {
			return nil, fmt.Errorf("fake: no commit %q", c)
		}
		out[c] = entries
	}
	return out, nil
}

func (f *fake) MergeBase(_ context.Context, _ model.Repo, pr model.PR) (string, error) {
	if err := f.errs["MergeBase"]; err != nil {
		return "", err
	}
	base, ok := f.mergeBases[pr.HeadOID]
	if !ok || pr.BaseOID == "" {
		return "", fmt.Errorf("fake: no merge base for %+v", pr)
	}
	return base, nil
}

func (f *fake) CheckResults(_ context.Context, _ model.Repo, commits []string, name string) (map[string]model.CheckResults, error) {
	if err := f.errs["CheckResults"]; err != nil {
		return nil, err
	}
	if name != "adp-check" {
		return nil, fmt.Errorf("fake: results named %q, want adp-check", name)
	}
	out := map[string]model.CheckResults{}
	for _, c := range commits {
		out[c] = f.results[c]
	}
	return out, nil
}

// adopted puts the installed skills on the default branch.
func adopted(f *fake) {
	for _, e := range installedAt(adp.Version(), true) {
		f.facts.Paths = append(f.facts.Paths, e.Path)
	}
}

// oldPR adds open PR n, from before adoption: its head is "head<n>", its
// branch left its base at "base<n>", and neither has anything ADP installs.
func (f *fake) oldPR(n int, body string) {
	f.openPR(n, body)
	pr := &f.facts.OpenPRs[len(f.facts.OpenPRs)-1]
	pr.Title, pr.HeadOID, pr.BaseOID = fmt.Sprintf("Change %d", n), fmt.Sprintf("head%d", n), "0123abcd"
	f.entries[pr.HeadOID] = nil
	f.entries["base"+num(n)] = nil
	f.mergeBases[pr.HeadOID] = "base" + num(n)
}

func num(n int) string { return fmt.Sprint(n) }

// dirEntries gives a commit's entries as DirEntries does: each directory
// directly in one of rules.SkillDirs once, with a hash of all it holds.
func dirEntries(entries []model.TreeEntry) []model.TreeEntry {
	held := map[string]string{}
	var out []model.TreeEntry
	for _, e := range entries {
		for _, d := range rules.SkillDirs {
			rest, ok := strings.CutPrefix(e.Path, d+"/")
			if !ok {
				continue
			}
			name, _, dir := strings.Cut(rest, "/")
			if !dir {
				out = append(out, e)
			} else {
				held[d+"/"+name] += fmt.Sprintln(e)
			}
		}
	}
	for p, data := range held {
		out = append(out, model.TreeEntry{Path: p, Mode: "040000", OID: bundle.BlobHash([]byte(data))})
	}
	return out
}

// at sets the entries at a commit, from files and links by full path.
func at(commit string, entries []model.TreeEntry, edits ...func([]model.TreeEntry) []model.TreeEntry) func(*fake) {
	return func(f *fake) {
		e := slices.Clone(entries)
		for _, edit := range edits {
			e = edit(e)
		}
		f.entries[commit] = dirEntries(e)
	}
}

func result(commit string, r model.CheckResults) func(*fake) {
	return func(f *fake) { f.results[commit] = r }
}

func ran(status, conclusion string) model.CheckResults {
	return model.CheckResults{Runs: []model.CheckRun{{ID: 1, App: 1, Status: status, Conclusion: conclusion}}}
}

// passOldWant is what an adp pass-old-prs row expects.
type passOldWant struct {
	first  []string    // run before the row's run, if any
	then   func(*fake) // then this changes the state
	passes []int
	failed []int
	skips  []string // "#N code"
	posted []int    // the PRs whose heads the row's run tried to post on
}

// oldRow is a row on §3's base state for #301: ADP is adopted, and #10,
// from before, is open.
func oldRow(id string, given func(*fake), want passOldWant) row {
	return row{id: id, args: []string{"pass-old-prs"}, passOld: &want, given: func(f *fake) {
		adopted(f)
		f.oldPR(10, "Fixes a typo.")
		if given != nil {
			given(f)
		}
	}}
}

func applied(r row) row {
	r.args = []string{"pass-old-prs", "--apply"}
	return r
}

func passOldRows() []row {
	tenPasses := passOldWant{passes: []int{10}}
	skips := func(code string) passOldWant { return passOldWant{skips: []string{"#10 " + code}} }
	edit := func(edit func(*model.PR)) func(*fake) {
		return func(f *fake) { edit(&f.facts.OpenPRs[0]) }
	}
	installed := installedAt(adp.Version(), true)
	both := func(edits ...func([]model.TreeEntry) []model.TreeEntry) func(*fake) {
		return at("head10", nil, edits...)
	}
	eleven := func(f *fake) { f.oldPR(11, "") }
	const script, link = ".adp/install.sh", ".claude/skills/adp-list"
	rows := []row{
		oldRow("P1", nil, tenPasses),
		// Whether a PR is a draft isn't read, so P2 is P1's state: the
		// reader's TestOpenPRsWithPaging checks that no PR is left out.
		oldRow("P2", nil, tenPasses),
		oldRow("P3", func(f *fake) {
			eleven(f)
			f.facts.OpenPRs[0].Base = "feature-11"
		}, passOldWant{passes: []int{10, 11}}),
		oldRow("P4", edit(func(pr *model.PR) { pr.HeadRepo = "ann/shop" }), tenPasses),
		oldRow("P5", at("head10", installed), skips("has-skills")),
		oldRow("P5/one-skill", at("head10", nil, with(".agents/skills/adp-list/SKILL.md", bundle.ModeFile, "x")), skips("has-skills")),
		oldRow("P5/before-the-rest", and(at("head10", installed), edit(func(pr *model.PR) { pr.Body = "ADP-Ticket: none" }),
			result("head10", ran("completed", "failure"))), skips("has-skills")),
		oldRow("P6/script", both(with(script, bundle.ModeExec, "x")), skips("changes-installed-files")),
		oldRow("P6/link", both(with(link, bundle.ModeLink, "../../.agents/skills/adp-list")), skips("changes-installed-files")),
		oldRow("P6/edits-script", and(at("base10", nil, with(script, bundle.ModeExec, "a")), at("head10", nil, with(script, bundle.ModeExec, "b"))),
			skips("changes-installed-files")),
		oldRow("P6/script-mode", and(at("base10", nil, with(script, bundle.ModeExec, "a")), at("head10", nil, with(script, bundle.ModeFile, "a"))),
			skips("changes-installed-files")),
		oldRow("P6/script-unchanged", and(at("base10", nil, with(script, bundle.ModeExec, "a")), at("head10", nil, with(script, bundle.ModeExec, "a"))),
			tenPasses),
		oldRow("P6/before-ticket-line", and(both(with(script, bundle.ModeExec, "x")), edit(func(pr *model.PR) { pr.Body = "ADP-Ticket: #5" })),
			skips("changes-installed-files")),
		oldRow("P7", at("base10", installed), skips("changes-installed-files")),
		oldRow("P7/skills-only", and(at("base10", installed), at("head10", installed, without(".agents/skills"))), skips("changes-installed-files")),
		// Beyond the spec's rows: GitHub lists a renamed file only by its
		// new path, so moving every skill away must not look like a PR
		// that never had them.
		oldRow("rename", and(at("base10", installedAt(adp.Version(), false)), func(f *fake) {
			var moved []model.TreeEntry
			for _, e := range installedAt(adp.Version(), false) {
				if rest, ok := strings.CutPrefix(e.Path, ".agents/skills/"); ok {
					e.Path = "elsewhere/" + rest
				}
				moved = append(moved, e)
			}
			at("head10", moved)(f)
		}), skips("changes-installed-files")),
		oldRow("P8", both(with(".agents/skills/other/SKILL.md", bundle.ModeFile, "x"), with(".claude/skills/other", bundle.ModeLink, "x"),
			with(".adp/other.yml", bundle.ModeFile, "x")), tenPasses),
		oldRow("P9/issue", edit(func(pr *model.PR) { pr.Body = "ADP-Ticket: #5" }), skips("has-ticket-line")),
		oldRow("P9/none", edit(func(pr *model.PR) { pr.Body = "ADP-Ticket: none" }), skips("has-ticket-line")),
		oldRow("P9/invalid", edit(func(pr *model.PR) { pr.Body = "ADP-Ticket: banana" }), skips("has-ticket-line")),
		oldRow("P9/two", edit(func(pr *model.PR) { pr.Body = "ADP-Ticket: #5\nADP-Ticket: #5" }), skips("has-ticket-line")),
		oldRow("P10/run", result("head10", ran("completed", "success")), skips("already-passes")),
		oldRow("P10/skipped-run", result("head10", ran("completed", "skipped")), skips("already-passes")),
		oldRow("P10/neutral-run", result("head10", ran("completed", "neutral")), skips("already-passes")),
		oldRow("P10/status", result("head10", model.CheckResults{Status: "SUCCESS"}), skips("already-passes")),
		oldRow("P10/rerun", result("head10", model.CheckResults{Runs: []model.CheckRun{
			{ID: 2, App: 1, Status: "completed", Conclusion: "success"}, {ID: 1, App: 1, Status: "completed", Conclusion: "failure"}}}), skips("already-passes")),
		oldRow("P11/run", result("head10", ran("completed", "failure")), skips("check-failed")),
		oldRow("P11/cancelled", result("head10", ran("completed", "cancelled")), skips("check-failed")),
		oldRow("P11/status", result("head10", model.CheckResults{Status: "FAILURE"}), skips("check-failed")),
		oldRow("P11/beside-a-pass", result("head10", model.CheckResults{Status: "SUCCESS", Runs: ran("completed", "failure").Runs}), skips("check-failed")),
		oldRow("P11/another-app", result("head10", model.CheckResults{Runs: []model.CheckRun{
			{ID: 2, App: 1, Status: "completed", Conclusion: "success"}, {ID: 1, App: 2, Status: "completed", Conclusion: "failure"}}}), skips("check-failed")),
		oldRow("P12/run", result("head10", ran("in_progress", "")), skips("check-running")),
		oldRow("P12/status", result("head10", model.CheckResults{Status: "PENDING"}), skips("check-running")),
		oldRow("P12/beside-a-failure", result("head10", model.CheckResults{Status: "FAILURE", Runs: ran("queued", "").Runs}), skips("check-running")),
		oldRow("P13", result("earlier10", ran("completed", "success")), tenPasses),
		oldRow("P15/none-qualifies", edit(func(pr *model.PR) { pr.Body = "ADP-Ticket: none" }), skips("has-ticket-line")),
		oldRow("P15/no-open-pr", func(f *fake) { f.facts.OpenPRs = nil }, passOldWant{}),

		applied(oldRow("Q1", nil, passOldWant{passes: []int{10}, posted: []int{10}})),
		applied(oldRow("Q2", nil, passOldWant{first: []string{"pass-old-prs", "--apply"}, skips: []string{"#10 already-passes"}})),
		applied(oldRow("Q3", eleven, passOldWant{first: []string{"pass-old-prs"}, then: func(f *fake) {
			f.facts.OpenPRs[0].Body = "ADP-Ticket: none"
			f.facts.OpenPRs[1].Title = "Change 11, retitled"
		}, passes: []int{11}, skips: []string{"#10 has-ticket-line"}, posted: []int{11}})),
		applied(oldRow("Q4", and(eleven, func(f *fake) { f.failAt = 1 }),
			passOldWant{passes: []int{11}, failed: []int{10}, posted: []int{10, 11}})),
		applied(oldRow("Q4/then-again", and(eleven, func(f *fake) { f.failAt = 1 }), passOldWant{first: []string{"pass-old-prs", "--apply"},
			passes: []int{10}, skips: []string{"#11 already-passes"}, posted: []int{10}})),
		applied(oldRow("Q4/none-passed", func(f *fake) { f.failAt = 1 }, passOldWant{failed: []int{10}, posted: []int{10}})),
	}

	// Q5: more open PRs than one page of 100. The reader's paging is
	// TestOpenPRsWithPaging's.
	many := passOldWant{}
	for n := 10; n < 260; n++ {
		if n%2 == 0 {
			many.passes, many.posted = append(many.passes, n), append(many.posted, n)
		} else {
			many.skips = append(many.skips, fmt.Sprintf("#%d has-ticket-line", n))
		}
	}
	rows = append(rows, applied(oldRow("Q5", func(f *fake) {
		for n := 259; n > 10; n-- { // in no useful order
			body := ""
			if n%2 == 1 {
				body = "ADP-Ticket: none"
			}
			f.oldPR(n, body)
		}
	}, many)))

	// P14, and errors: nothing is listed or posted.
	refused := func(id, errMsg string, given func(*fake)) {
		for _, args := range [][]string{{"pass-old-prs"}, {"pass-old-prs", "--apply"}} {
			rows = append(rows, row{id: id + "/" + strings.Join(args, "_"), args: args, errMsg: errMsg, given: given})
		}
	}
	refused("P14", "merge the PR that adopts ADP", func(f *fake) { f.oldPR(10, "") })
	for _, read := range []string{"RequireClone", "Repo", "Tree", "OpenPRs", "DirEntries", "MergeBase", "CheckResults"} {
		refused("read-fails/"+read, "rate limited", func(f *fake) {
			adopted(f)
			f.oldPR(10, "")
			f.errs[read] = errors.New("rate limited")
		})
	}
	return append(rows, row{id: "pass-old-prs/number", args: []string{"pass-old-prs", "10"}, errMsg: "takes no PR numbers"})
}

func init() { rows = append(rows, passOldRows()...) }

// runPassOldRow runs an adp pass-old-prs row as text and as JSON, each on a
// fresh state, and checks what it reports and posts.
func runPassOldRow(t *testing.T, ref refDoc, r row, _ *fake, seen map[string]bool) {
	t.Helper()
	want := r.passOld
	apply := slices.Contains(r.args, "--apply")
	code := 0
	if len(want.failed) > 0 {
		code = 1
	}
	var wrote []string
	for _, n := range want.posted {
		wrote = append(wrote, fmt.Sprintf("status adp-check on head%d|Not a run of adp check: this PR is from before ADP was adopted", n))
	}
	do := func(args ...string) (Result, *fake) {
		f := base()
		r.given(f)
		if want.first != nil {
			run(want.first, nil, nil, f)
		}
		if want.then != nil {
			want.then(f)
		}
		before := len(f.calls)
		res := run(append(clone(r.args), args...), nil, nil, f)
		if res.Code != code || res.Stderr != "" {
			t.Errorf("exit %d, stderr %q, want exit %d and no stderr", res.Code, res.Stderr, code)
		}
		if got := f.calls[before:]; !slices.Equal(got, wrote) {
			t.Errorf("wrote %q, want %q", got, wrote)
		}
		return res, f
	}

	res, f := do()
	title := map[int]string{}
	for _, pr := range f.facts.OpenPRs {
		title[pr.Number] = pr.Title
	}
	// The text's sections, by heading, each with its PRs' lines.
	sections := map[string][]string{}
	heading := ""
	for _, l := range strings.Split(strings.TrimSuffix(res.Stdout, "\n"), "\n") {
		if !strings.HasPrefix(l, " ") {
			heading = l
			if _, again := sections[heading]; again {
				t.Errorf("%q is there twice", heading)
			}
			sections[heading] = []string{}
		} else {
			sections[heading] = append(sections[heading], l)
		}
	}
	wantText := map[string][]string{}
	add := func(heading string, n int, more ...string) {
		wantText[heading] = append(append(wantText[heading], fmt.Sprintf("  #%d: %s", n, title[n])), more...)
	}
	for _, n := range want.passes {
		if apply {
			add("passed:", n)
		} else {
			add("to pass; nothing is posted until you run `adp pass-old-prs --apply`:", n)
		}
	}
	for _, n := range want.failed {
		add("couldn't pass; run `adp pass-old-prs --apply` again to retry:", n, "    GitHub said no")
	}
	if len(want.passes)+len(want.failed) == 0 {
		wantText["no open PR to pass"] = nil
	}
	hints := map[string]string{}
	for _, s := range want.skips {
		var n int
		var code string
		fmt.Sscanf(s, "#%d %s", &n, &code)
		i := slices.IndexFunc(rules.Skips, func(s rules.SkipSpec) bool { return s.Code == code })
		h := "skipped, since each " + rules.Skips[i].Reason + ":"
		add(h, n)
		hints[h] = "  hint: " + rules.Skips[i].Hint
	}
	for h, hint := range hints {
		wantText[h] = append(wantText[h], hint)
	}
	if len(sections) != len(wantText) {
		t.Errorf("text has %d sections, want %d:\n%s", len(sections), len(wantText), res.Stdout)
	}
	for h, lines := range wantText {
		if got, ok := sections[h]; !ok || !slices.Equal(got, lines) {
			t.Errorf("section %q:\n  %q\nwant\n  %q", h, got, lines)
		}
	}

	res, _ = do("--json")
	var doc map[string]any
	if err := json.Unmarshal([]byte(res.Stdout), &doc); err != nil {
		t.Fatalf("--json stdout isn't one JSON document: %v\n%s", err, res.Stdout)
	}
	ref.check(t, doc, seen)
	got, _ := doc["result"].(map[string]any)
	if got["applied"] != apply {
		t.Errorf("applied = %v, want %v", got["applied"], apply)
	}
	list := func(field string, summary func(pr map[string]any) string) []string {
		out := []string{}
		entries, _ := got[field].([]any)
		for _, e := range entries {
			pr := e.(map[string]any)
			n := int(pr["number"].(float64))
			if pr["title"] != title[n] {
				t.Errorf("%s: #%d's title is %v, want %q", field, n, pr["title"], title[n])
			}
			if field != "skipped" && pr["commit"] != "head"+num(n) {
				t.Errorf("%s: #%d's commit is %v", field, n, pr["commit"])
			}
			out = append(out, strings.TrimSpace(fmt.Sprintf("#%d %s", n, summary(pr))))
		}
		return out
	}
	numbers := func(ns []int) []string {
		out := []string{}
		for _, n := range ns {
			out = append(out, "#"+num(n))
		}
		return out
	}
	if p := list("passes", func(map[string]any) string { return "" }); !slices.Equal(p, numbers(want.passes)) {
		t.Errorf("passes %q, want %v", p, want.passes)
	}
	if p := list("failed", func(pr map[string]any) string {
		if pr["message"] != "GitHub said no" {
			t.Errorf("failed message %v", pr["message"])
		}
		return ""
	}); !slices.Equal(p, numbers(want.failed)) {
		t.Errorf("failed %q, want %v", p, want.failed)
	}
	if p := list("skipped", func(pr map[string]any) string { return pr["code"].(string) }); !slices.Equal(p, want.skips) {
		t.Errorf("skipped %q, want %q", p, want.skips)
	}
}

// GitHub refuses a commit status whose description is over 140 characters.
func TestPassDescriptionFits(t *testing.T) {
	if n := len(passDescription); n > 140 {
		t.Errorf("the description has %d characters, over GitHub's 140", n)
	}
}
