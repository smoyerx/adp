package rules

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/smoyerx/adp/internal/grammar"
	"github.com/smoyerx/adp/internal/model"
)

// Findings works out every finding the facts can decide (spec §2.5), each
// with the changes and quickfixes it belongs to. It decides only about
// issues in f: a folder, sub-issue or PR whose issue wasn't read is left
// alone, and a change ticket's design is checked only when its contents
// were read. The findings about numbers that aren't issues come only from
// numbers in f.NotIssues, which only the overview reads.
func Findings(f *model.Facts) []Finding {
	var out []Finding
	add := func(fd Finding) { out = append(out, belongs(f, fd)) }

	numbers := make([]int, 0, len(f.Issues))
	for n := range f.Issues {
		numbers = append(numbers, n)
	}
	sort.Ints(numbers)

	for _, n := range numbers {
		i := f.Issues[n]
		change, quickfix := i.HasLabel(model.LabelChange), i.HasLabel(model.LabelQuickfix)
		if change && quickfix {
			add(Finding{Code: "both-labels", Issues: []int{n},
				Message: fmt.Sprintf("#%d has both %s and %s", n, model.LabelChange, model.LabelQuickfix)})
		}
		p := f.Issues[i.Parent]
		underChange := p != nil && isChangeTicket(p)
		if !change && !quickfix && !underChange && grammar.ParseSliceLine(i.Body).Status != grammar.LineMissing {
			add(Finding{Code: "stray-slice-line", Issues: []int{n},
				Message: fmt.Sprintf("#%d has an `ADP-Slice:` line, but isn't a slice ticket: it has no label, and its parent isn't a change ticket", n)})
		}
		if isChangeTicket(i) {
			for _, fd := range changeFindings(f, n) {
				add(fd)
			}
		}
	}

	notIssue := map[int]bool{}
	for _, n := range f.NotIssues {
		notIssue[n] = true
	}

	byNumber := map[int][]grammar.ChangeFolder{}
	for _, folder := range grammar.ChangeFolders(f.Paths) {
		if notIssue[folder.Number] {
			byNumber[folder.Number] = append(byNumber[folder.Number], folder)
			add(Finding{Code: "folder-number-not-issue", Folders: []string{folder.Path},
				Message: fmt.Sprintf("%s is a change folder, but #%d isn't an issue in this repository", folder.Path, folder.Number)})
			continue
		}
		i := f.Issues[folder.Number]
		if i == nil {
			continue
		}
		byNumber[folder.Number] = append(byNumber[folder.Number], folder)
		if !folder.HasSpec {
			add(Finding{Code: "folder-without-spec", Folders: []string{folder.Path},
				Message: fmt.Sprintf("%s has no spec.md", folder.Path)})
		}
		if !i.HasLabel(model.LabelChange) {
			add(Finding{Code: "folder-issue-not-change", Folders: []string{folder.Path}, Issues: []int{folder.Number},
				Message: fmt.Sprintf("%s is a change folder, but its issue #%d doesn't have %s", folder.Path, folder.Number, model.LabelChange)})
		}
	}
	folderNumbers := make([]int, 0, len(byNumber))
	for n := range byNumber {
		folderNumbers = append(folderNumbers, n)
	}
	sort.Ints(folderNumbers)
	for _, n := range folderNumbers {
		if folders := byNumber[n]; len(folders) > 1 {
			var paths []string
			for _, folder := range folders {
				paths = append(paths, folder.Path)
			}
			add(Finding{Code: "folder-number-reused", Folders: paths,
				Message: fmt.Sprintf("%d change folders have the number %d: %s", len(paths), n, strings.Join(paths, ", "))})
		}
	}

	for _, pr := range f.OpenPRs {
		if pr.State != "OPEN" {
			continue
		}
		line := grammar.ParseTicketLine(pr.Body)
		switch {
		case line.Status == grammar.LineInvalid:
			add(Finding{Code: "pr-field-invalid", PRs: []int{pr.Number},
				Message: fmt.Sprintf("PR #%d's `ADP-Ticket:` line isn't valid: it must be `#` and an issue number, or `none`", pr.Number)})
			continue
		case line.Status == grammar.LineMultiple:
			add(Finding{Code: "pr-field-invalid", PRs: []int{pr.Number},
				Message: fmt.Sprintf("PR #%d has more than one `ADP-Ticket:` line", pr.Number)})
			continue
		case line.Status == grammar.LineValid && !line.None && notIssue[line.Number]:
			add(Finding{Code: "pr-names-non-issue", PRs: []int{pr.Number},
				Message: fmt.Sprintf("PR #%d names #%d, which isn't an issue in this repository", pr.Number, line.Number)})
			continue
		}
		if line.Status != grammar.LineValid || line.None || f.Issues[line.Number] == nil {
			continue
		}
		n := line.Number
		if pr.Base != f.Repo.DefaultBranch {
			add(Finding{Code: "pr-off-branch", PRs: []int{pr.Number}, named: n,
				Message: fmt.Sprintf("PR #%d names #%d, but targets %s, not %s", pr.Number, n, pr.Base, f.Repo.DefaultBranch)})
		}
		switch k := KindOf(f, n); {
		case k.Name == KindOutside:
			add(Finding{Code: "pr-names-outside-adp", PRs: []int{pr.Number}, Issues: []int{n}, named: n,
				Message: fmt.Sprintf("PR #%d names #%d, which is outside ADP", pr.Number, n)})
		case k.Name != KindNone && f.Issues[n].State == "CLOSED":
			add(Finding{Code: "pr-names-closed", PRs: []int{pr.Number}, Issues: []int{n}, named: n,
				Message: fmt.Sprintf("PR #%d is open, but names #%d, a closed %s ticket", pr.Number, n, k.Name)})
		}
	}
	return out
}

// changeFindings is the findings about change ticket n's sub-issues and
// its design.
func changeFindings(f *model.Facts, n int) []Finding {
	var out []Finding
	c := f.Issues[n]
	byID := map[string][]int{}
	var tickets []int // slice tickets, in sub-issue order
	for _, s := range c.SubIssues {
		si := f.Issues[s]
		if si == nil {
			continue
		}
		why := ""
		line := grammar.ParseSliceLine(si.Body)
		switch {
		case si.HasLabel(model.LabelChange) || si.HasLabel(model.LabelQuickfix):
			why = "is labeled " + strings.Join(adpLabels(si), " and ")
		case line.Status == grammar.LineMissing:
			why = "has no `ADP-Slice:` line"
		case line.Status == grammar.LineInvalid:
			why = "has an `ADP-Slice:` line that isn't valid"
		case line.Status == grammar.LineMultiple:
			why = "has more than one `ADP-Slice:` line"
		}
		if why != "" {
			out = append(out, Finding{Code: "not-a-slice-ticket", Issues: []int{s},
				Message: fmt.Sprintf("#%d is a sub-issue of change ticket #%d, but %s", s, n, why)})
			continue
		}
		byID[line.ID] = append(byID[line.ID], s)
		tickets = append(tickets, s)
	}
	ids := make([]string, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if dup := byID[id]; len(dup) > 1 {
			sorted := slices.Sorted(slices.Values(dup))
			out = append(out, Finding{Code: "duplicate-slice-id", Issues: sorted, Slices: []string{id},
				Message: fmt.Sprintf("%s of change #%d all have `ADP-Slice: %s`", refs(sorted), n, id)})
		}
	}
	// The slice tickets proper: sub-issues with a valid line and a unique id.
	tickets = slices.DeleteFunc(tickets, func(s int) bool { return len(byID[grammar.ParseSliceLine(f.Issues[s].Body).ID]) > 1 })

	if c.State == "CLOSED" {
		for _, s := range tickets {
			if f.Issues[s].State == "OPEN" {
				out = append(out, Finding{Code: "open-slice-under-closed-change", Issues: []int{s},
					Message: fmt.Sprintf("slice ticket #%d is open, but its change ticket #%d is closed", s, n)})
			}
		}
	}

	var folders []grammar.ChangeFolder
	for _, folder := range grammar.ChangeFolders(f.Paths) {
		if folder.Number == n {
			folders = append(folders, folder)
		}
	}
	switch {
	case len(folders) > 1:
		// folder-number-reused; which design to read is unknown.
	case len(folders) == 0 || !folders[0].HasDesign:
		for _, s := range tickets {
			id := grammar.ParseSliceLine(f.Issues[s].Body).ID
			out = append(out, Finding{Code: "unknown-slice", Issues: []int{s}, Slices: []string{id},
				Message: fmt.Sprintf("slice ticket #%d is for %s, but change #%d has no design.md on the default branch", s, id, n)})
		}
	default:
		path := folders[0].Path + "design.md"
		src, ok := f.Files[path]
		if !ok {
			break // not read
		}
		design, problems := grammar.ParseDesign(src)
		if len(problems) > 0 {
			out = append(out, Finding{Code: "design-invalid", Folders: []string{folders[0].Path}, Problems: problems,
				Message: fmt.Sprintf("%s doesn't fit the slice format", path)})
			break
		}
		defined := map[string]grammar.Slice{}
		for _, s := range design.Slices {
			defined[s.ID] = s
		}
		for _, s := range tickets {
			id := grammar.ParseSliceLine(f.Issues[s].Body).ID
			slice, ok := defined[id]
			switch {
			case !ok:
				out = append(out, Finding{Code: "unknown-slice", Issues: []int{s}, Slices: []string{id},
					Message: fmt.Sprintf("slice ticket #%d is for %s, which isn't a slice in %s", s, id, path)})
			case slice.Dropped != nil && f.Issues[s].State == "OPEN":
				out = append(out, Finding{Code: "open-dropped-slice", Issues: []int{s}, Slices: []string{id},
					Message: fmt.Sprintf("slice ticket #%d is open, but %s is marked `Dropped:` in %s", s, id, path)})
			}
		}
	}
	return out
}

// belongs fills in the changes and quickfixes a finding belongs to, from
// its subjects (spec §2.5, Which change a finding belongs to).
func belongs(f *model.Facts, fd Finding) Finding {
	changes, quickfixes := map[int]bool{}, map[int]bool{}
	issue := func(n int) {
		i := f.Issues[n]
		if i == nil {
			return
		}
		if isChangeTicket(i) {
			changes[n] = true
		}
		if p := f.Issues[i.Parent]; p != nil && isChangeTicket(p) {
			changes[p.Number] = true
		}
		if i.HasLabel(model.LabelQuickfix) && !i.HasLabel(model.LabelChange) {
			quickfixes[n] = true
		}
	}
	for _, n := range fd.Issues {
		issue(n)
	}
	if fd.named != 0 {
		issue(fd.named) // a PR belongs where the ticket it names belongs
	}
	for _, path := range fd.Folders {
		for _, folder := range grammar.ChangeFolders(f.Paths) {
			if folder.Path == path {
				if i := f.Issues[folder.Number]; i != nil && isChangeTicket(i) {
					changes[folder.Number] = true
				}
			}
		}
	}
	fd.Changes, fd.Quickfixes = keys(changes), keys(quickfixes)
	for _, s := range []*[]int{&fd.Issues, &fd.PRs} {
		if *s == nil {
			*s = []int{}
		}
	}
	for _, s := range []*[]string{&fd.Folders, &fd.Slices} {
		if *s == nil {
			*s = []string{}
		}
	}
	return fd
}

func adpLabels(i *model.Issue) []string {
	var out []string
	for _, l := range []string{model.LabelChange, model.LabelQuickfix} {
		if i.HasLabel(l) {
			out = append(out, l)
		}
	}
	return out
}

func refs(ns []int) string {
	var out []string
	for _, n := range ns {
		out = append(out, fmt.Sprintf("#%d", n))
	}
	return strings.Join(out, ", ")
}

func keys(m map[int]bool) []int {
	out := []int{}
	for k := range m {
		out = append(out, k)
	}
	sort.Ints(out)
	return out
}
