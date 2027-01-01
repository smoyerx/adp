package cli

import (
	"encoding/json"
	"testing"
)

// devdocsBase is #390's spec §3, base state: #10 has a spec and an ADR, no
// design.md and no slice tickets, and there is no docs/.
func devdocsBase(f *fake) {
	noSubIssues(f)
	f.facts.Paths = []string{"README.md", specPath}
	withADR("devdocs/adr/10-use-go.md", acceptedADR)(f)
}

// specAt moves #10's spec to path.
func specAt(path string) func(*fake) {
	return func(f *fake) {
		for i, p := range f.facts.Paths {
			if p == specPath {
				f.facts.Paths[i] = path
			}
		}
	}
}

// ADP's documents are in devdocs/, and it reads nothing in docs/ as its own:
// #390's spec §3, D1-D9. The slice format's rows in TestScenarios use the
// same ids, so these have a function of their own.
func TestDevdocs(t *testing.T) {
	const evidence30 = "Refund flow||refund-flow|"
	adopt30 := writeWant{target: "#30 outside open none", writes: []string{"add adp:change to #30"},
		warnings: []string{"devdocs-missing"}, evidence: evidence30 + "libs/x/devdocs/|libs/x/devdocs/changes/30-refund-flow/"}

	ref := readReference(t)
	for _, tt := range []struct {
		row
		folder any  // for adp list 10: the result's folder
		same   bool // the same output as in the base state
	}{
		{row: row{id: "D1", args: []string{"list", "10"}, text: []string{"devdocs/changes/10-pay/"},
			status: map[string]string{"status": "designing"}, findings: []string{}}, folder: "devdocs/changes/10-pay/"},
		{row: row{id: "D2", given: specAt("docs/changes/10-pay/spec.md"), args: []string{"list", "10"},
			status: map[string]string{"status": "specifying"}, findings: []string{}}},
		{row: row{id: "D3", given: specAt("libs/x/devdocs/changes/10-pay/spec.md"), args: []string{"list", "10"},
			text:   []string{"libs/x/devdocs/changes/10-pay/"},
			status: map[string]string{"status": "designing"}, findings: []string{}}, folder: "libs/x/devdocs/changes/10-pay/"},
		{row: row{id: "D4", given: withPaths("docs/changes/10-old/notes.md", "docs/changes/2024-q1-release/plan.md"),
			args: []string{"list"}, findings: []string{}}, same: true},
		{row: adrsRow("D5", withADR("docs/adr/0001-use-postgres.md", acceptedADR), []string{"--adrs"}, "ADR-10-use-go|.|accepted|-")},
		{row: writeRow("D6", nil, []string{"spec", "30"},
			writeWant{target: "#30 outside open none", writes: []string{"add adp:change to #30"},
				evidence: evidence30 + "devdocs/|devdocs/changes/30-refund-flow/"})},
		{row: writeRow("D7", withPaths("libs/x/main.go"), []string{"spec", "30", "--project-path", "libs/x"}, adopt30)},
		{row: writeRow("D8", withPaths("libs/x/docs/guide.md"), []string{"spec", "30", "--project-path", "libs/x"}, adopt30)},
		{row: writeRow("D9", withPaths("docs/issue_template.md"), []string{"capture"},
			writeWant{target: "null", writes: []string{"create an issue with no label"}, warnings: []string{"issue-templates"},
				text: []string{"docs/issue_template.md"}})},
	} {
		t.Run(tt.id, func(t *testing.T) {
			r := tt.row
			r.given = devdocsBase
			if tt.given != nil {
				r.given = and(devdocsBase, tt.given)
			}
			runRow(t, ref, r, map[string]bool{})

			output := func(given func(*fake)) string {
				f := base()
				given(f)
				return run(append(clone(r.args), "--json"), nil, nil, f).Stdout
			}
			got := output(r.given)
			if tt.same {
				if want := output(devdocsBase); got != want {
					t.Errorf("got:\n%s\nin the base state:\n%s", got, want)
				}
			}
			if len(r.args) == 2 && r.args[0] == "list" && r.args[1] == "10" {
				var doc struct{ Result map[string]any }
				if err := json.Unmarshal([]byte(got), &doc); err != nil {
					t.Fatal(err)
				}
				if folder, ok := doc.Result["folder"]; !ok || folder != tt.folder {
					t.Errorf("folder = %v, want %v", folder, tt.folder)
				}
			}
		})
	}
}
