package grammar

import (
	"fmt"
	"strings"
	"testing"
)

// summary renders parsed slices compactly: "S2 Title | S1, S3 | dropped: why".
func summary(d Design) []string {
	var out []string
	for _, s := range d.Slices {
		blocked := "none"
		if len(s.BlockedBy) > 0 {
			blocked = strings.Join(s.BlockedBy, ", ")
		}
		line := fmt.Sprintf("%s@%d %s | %s", s.ID, s.Line, s.Title, blocked)
		if s.Dropped != nil {
			line += " | dropped: " + *s.Dropped
		}
		out = append(out, line)
	}
	return out
}

// prob is an expected problem: its line, and a substring of its message.
type prob struct {
	line int
	msg  string
}

func lines(ls ...string) string { return strings.Join(ls, "\n") + "\n" }

// twoSlices is a minimal valid design with S1 and S2.
var twoSlices = lines(
	"# Design",               // 1
	"",                       // 2
	"## Slices",              // 3
	"",                       // 4
	"### S1: First",          // 5
	"- **Blocked by:** none", // 6
	"",                       // 7
	"### S2: Second",         // 8
	"- **Blocked by:** S1",   // 9
)

func TestParseDesign(t *testing.T) {
	tests := []struct {
		name   string
		src    string
		slices []string
		probs  []prob
	}{
		{name: "minimal", src: twoSlices,
			slices: []string{"S1@5 First | none", "S2@8 Second | S1"}},
		{name: "setext Slices heading", src: lines("Slices", "---", "", "### S1: A", "- Blocked by: none"),
			slices: []string{"S1@4 A | none"}},
		{name: "Slices in any case, padded", src: lines("##   sLiCeS  ", "### S1: A", "- Blocked by: none"),
			slices: []string{"S1@2 A | none"}},
		{name: "section ends at a level-1 heading", src: lines("## Slices", "### S1: A", "- Blocked by: none", "# Next", "### S2: B"),
			slices: []string{"S1@2 A | none"}},
		{name: "prose before the first slice", src: lines("## Slices", "Some prose.", "", "- Blocked by: S9", "", "### S1: A", "- Blocked by: none"),
			slices: []string{"S1@6 A | none"}},
		{name: "CRLF line endings", src: strings.ReplaceAll(twoSlices, "\n", "\r\n"),
			slices: []string{"S1@5 First | none", "S2@8 Second | S1"}},
		{name: "plain text drops markup and collapses whitespace", src: lines("## Slices", "### **S1**:  Pay   with `card` [now](x)", "- Blocked by: none"),
			slices: []string{"S1@2 Pay with card now | none"}},
		{name: "title keeps later colons", src: lines("## Slices", "### S1: Pay: card only", "- Blocked by: none"),
			slices: []string{"S1@2 Pay: card only | none"}},
		{name: "blocked-by list with spaces", src: lines("## Slices", "### S1: A", "- Blocked by: none", "### S2: B", "- Blocked by: none", "### S3: C", "- Blocked by: S1 ,S2"),
			slices: []string{"S1@2 A | none", "S2@4 B | none", "S3@6 C | S1, S2"}},
		{name: "dropped", src: lines("## Slices", "### S1: A", "- Blocked by: none", "- Dropped:  cut  "),
			slices: []string{"S1@2 A | none | dropped: cut"}},
		{name: "fields in an ordered list and later lists", src: lines("## Slices", "### S1: A", "1. Delivers: x", "", "Prose.", "", "* Blocked by: none"),
			slices: []string{"S1@2 A | none"}},
		{name: "item key is read from its first paragraph only", src: lines("## Slices", "### S1: A", "- Blocked by: none", "", "  Blocked by: S1"),
			slices: []string{"S1@2 A | none"}},

		{name: "no Slices section", src: lines("# Design", "", "## Design"),
			probs: []prob{{0, "no Slices section"}}},
		{name: "two Slices sections", src: twoSlices + lines("", "## Slices", "### S3: C", "- Blocked by: none"),
			probs: []prob{{11, "more than one Slices section"}}},
		{name: "Slices only in a block quote", src: lines("> ## Slices", "> ### S1: A"),
			probs: []prob{{0, "no Slices section"}}},
		{name: "no slices", src: lines("# Design", "## Slices", "Prose only."),
			probs: []prob{{2, "no slices"}}},
		{name: "no colon", src: lines("## Slices", "### S1 Walking skeleton", "- Blocked by: none"),
			probs: []prob{{2, "no colon"}}},
		{name: "bad ids", src: lines("## Slices", "### S01: x", "- Blocked by: none", "### S0: y", "- Blocked by: none", "### Step 1: z", "- Blocked by: none"),
			probs: []prob{{2, `"S01" isn't a slice id`}, {4, `"S0" isn't a slice id`}, {6, `"Step 1" isn't a slice id`}}},
		{name: "empty title", src: lines("## Slices", "### S1:", "- Blocked by: none"),
			probs: []prob{{2, "no title"}}},
		{name: "duplicate id", src: lines("## Slices", "### S1: A", "- Blocked by: none", "### s1: B", "- Blocked by: none"),
			probs: []prob{{4, "S1 is defined more than once"}}},
		{name: "no Blocked by", src: lines("## Slices", "### S1: A", "- Delivers: x"),
			probs: []prob{{2, "S1 has no Blocked by:"}}},
		{name: "two Blocked by", src: lines("## Slices", "### S1: A", "- Blocked by: none", "- Blocked by: none"),
			probs: []prob{{4, "S1 has more than one Blocked by:"}}},
		{name: "bad Blocked by values", src: lines(
			"## Slices",                       // 1
			"### S1: A", "- Blocked by: none", // 2, 3
			"### S2: B", "- Blocked by: S1,", // 4, 5
			"### S3: C", "- Blocked by: S1,,S2", // 6, 7
			"### S4: D", "- Blocked by: S1 S2", // 8, 9
			"### S5: E", "- Blocked by: none, S1", // 10, 11
			"### S6: F", "- Blocked by: S20", // 12, 13
			"### S7: G", "- Blocked by: S1, S1", // 14, 15
			"### S8: H", "- Blocked by: S8", // 16, 17
			"### S9: I", "- Blocked by:", // 18, 19
		),
			probs: []prob{
				{5, "empty entry"}, {7, "empty entry"}, {9, `"S1 S2" isn't a slice id`},
				{11, "none can't be combined"}, {13, "S20 isn't a slice in this design"}, {15, "S1 is listed twice"},
				{17, "S8 can't be blocked by itself"}, {19, "empty"},
			}},
		{name: "cycle", src: lines("## Slices", "### S1: A", "- Blocked by: S3", "### S2: B", "- Blocked by: S1", "### S3: C", "- Blocked by: S2"),
			probs: []prob{{2, "cycle: S1 → S3 → S2 → S1"}}},
		{name: "two Dropped and an empty one", src: lines("## Slices", "### S1: A", "- Blocked by: none", "- Dropped: x", "- Dropped: y", "### S2: B", "- Blocked by: none", "- Dropped:"),
			probs: []prob{{5, "S1 has more than one Dropped:"}, {8, "S2's Dropped: has no reason"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, probs := ParseDesign([]byte(tt.src))
			if len(tt.probs) == 0 {
				if len(probs) != 0 {
					t.Fatalf("problems: %+v", probs)
				}
				if got := summary(d); strings.Join(got, "\n") != strings.Join(tt.slices, "\n") {
					t.Errorf("slices:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(tt.slices, "\n"))
				}
				return
			}
			if len(probs) != len(tt.probs) {
				t.Fatalf("got %d problems, want %d: %+v", len(probs), len(tt.probs), probs)
			}
			for i, p := range probs {
				if p.Line != tt.probs[i].line || !strings.Contains(p.Message, tt.probs[i].msg) {
					t.Errorf("problem %d = line %d %q, want line %d with %q", i, p.Line, p.Message, tt.probs[i].line, tt.probs[i].msg)
				}
			}
		})
	}
}

// #54's design, GitHub's render of design.md: each slice's Heading is its
// position among every heading in the document, and Headings is their
// count, setext headings and headings outside the Slices section included.
func TestDesignHeadingPositions(t *testing.T) {
	src := lines(
		"# Design",           // heading 0
		"",                   //
		"Intro",              //
		"=====",              // heading 1: setext
		"",                   //
		"## Design",          // heading 2
		"",                   //
		"> ### Quoted",       // heading 3, in a blockquote
		"",                   //
		"- ### In a list",    // heading 4, in a list item
		"",                   //
		"```",                //
		"## not a heading",   //
		"```",                //
		"",                   //
		"## Slices",          // heading 5
		"",                   //
		"### S1: `adp list`", // heading 6
		"- **Blocked by:** none",
		"",
		"#### Notes", // heading 7
		"",
		"### S2: <N> and --x", // heading 8
		"- **Blocked by:** S1",
		"",
		"## After", // heading 9
	)
	d, probs := ParseDesign([]byte(src))
	if len(probs) > 0 {
		t.Fatalf("problems: %v", probs)
	}
	if d.Headings != 10 {
		t.Errorf("Headings = %d, want 10", d.Headings)
	}
	if len(d.Slices) != 2 || d.Slices[0].Heading != 6 || d.Slices[1].Heading != 8 {
		t.Errorf("slices %+v, want S1 at heading 6 and S2 at 8", d.Slices)
	}
}
