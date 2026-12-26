package grammar

import "testing"

// #32's spec §2.4, closeout's evidence: spec.md's Acceptance criteria
// section, found as the Slices section is, with an optional section number.
func TestAcceptanceCriteria(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
		ok   bool
	}{
		{"plain", lines("# Spec", "", "## Acceptance criteria", "", "1. It works.", "2. It's fast.", "", "## Next", "Not this."),
			"1. It works.\n2. It's fast.", true},
		{"numbered with a dot", lines("## 4. Acceptance criteria", "1. It works."), "1. It works.", true},
		{"numbered without a dot", lines("## 4 Acceptance criteria", "1. It works."), "1. It works.", true},
		{"case and markup", lines("## **acceptance CRITERIA**", "Done."), "Done.", true},
		{"to the end of the file", lines("## Acceptance criteria", "Done.", "", "### Detail", "More.", ""), "Done.\n\n### Detail\nMore.", true},
		{"ends at a level-1 heading", lines("## Acceptance criteria", "Done.", "# Appendix", "No."), "Done.", true},
		{"ends at a setext heading", lines("## Acceptance criteria", "Done.", "", "Next", "----", "No."), "Done.", true},
		{"setext heading", lines("Acceptance criteria", "===================", "", "Done."), "", false},
		{"setext level 2", lines("Acceptance criteria", "-------------------", "", "Done.", "## Next"), "Done.", true},
		{"a thematic break after an ATX heading is kept", lines("## Acceptance criteria", "---", "Done."), "---\nDone.", true},
		{"empty section", lines("## Acceptance criteria", "", "## Next"), "", true},
		{"first of two", lines("## Acceptance criteria", "One.", "## Acceptance criteria", "Two."), "One.", true},
		{"level 3 isn't the section", lines("### Acceptance criteria", "Done."), "", false},
		{"inside a code block", lines("```", "## Acceptance criteria", "```", "Done."), "", false},
		{"other text after the number", lines("## 4. Acceptance criteria, roughly", "Done."), "", false},
		{"number with no space", lines("## 4.Acceptance criteria", "Done."), "", false},
		{"no section", lines("# Spec", "", "## Intent", "Why."), "", false},
		{"empty file", "", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := AcceptanceCriteria([]byte(tt.src))
			if got != tt.want || ok != tt.ok {
				t.Errorf("AcceptanceCriteria = %q, %v; want %q, %v", got, ok, tt.want, tt.ok)
			}
		})
	}
}
