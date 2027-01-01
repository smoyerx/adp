package grammar

import (
	"reflect"
	"testing"
)

func TestSliceLine(t *testing.T) {
	tests := []struct {
		name string
		body string
		want SliceLine
	}{
		{"plain", "ADP-Slice: S2", SliceLine{Status: LineValid, ID: "S2"}},
		{"M10 lower-case s", "ADP-Slice: s2", SliceLine{Status: LineValid, ID: "S2"}},
		{"key any case, no space, padded", "  adp-slice:S12\t", SliceLine{Status: LineValid, ID: "S12"}},
		{"CRLF and links after", "ADP-Slice: S1\r\n\r\n[Spec](x) · [Design](y)\r\n", SliceLine{Status: LineValid, ID: "S1"}},
		{"inside a code block still counts", "```\nADP-Slice: S3\n```", SliceLine{Status: LineValid, ID: "S3"}},
		{"no line", "Some text", SliceLine{Status: LineMissing}},
		{"empty body", "", SliceLine{Status: LineMissing}},
		{"something before the key", "- ADP-Slice: S1", SliceLine{Status: LineMissing}},
		{"other ADP- key", "ADP-Ticket: #5", SliceLine{Status: LineMissing}},
		{"leading zero", "ADP-Slice: S02", SliceLine{Status: LineInvalid}},
		{"zero", "ADP-Slice: S0", SliceLine{Status: LineInvalid}},
		{"M11 two ids", "ADP-Slice: S2 S3", SliceLine{Status: LineInvalid}},
		{"empty value", "ADP-Slice:", SliceLine{Status: LineInvalid}},
		{"no S", "ADP-Slice: 2", SliceLine{Status: LineInvalid}},
		{"two lines that agree", "ADP-Slice: S2\nADP-Slice: S2", SliceLine{Status: LineMultiple}},
		{"one valid one invalid", "ADP-Slice: S2\nADP-Slice: x", SliceLine{Status: LineMultiple}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ParseSliceLine(tt.body); got != tt.want {
				t.Errorf("ParseSliceLine(%q) = %+v, want %+v", tt.body, got, tt.want)
			}
		})
	}
}

func TestChangeFolders(t *testing.T) {
	paths := []string{
		"README.md",
		"devdocs/changes/10-pay/spec.md",
		"devdocs/changes/10-pay/design.md",
		"products/app1/devdocs/changes/12-x/spec.md",
		"products/app1/devdocs/changes/12-x/notes/a.md",
		"tools/adp/devdocs/changes/1-adp-cli/Design.md",
		"devdocs/changes/010-pay/spec.md",
		"devdocs/changes/10-/spec.md",
		"devdocs/changes/10/spec.md",
		"devdocs/changes/0104-x/spec.md",
		"devdocs/changes/notes/design.md",
		"Devdocs/changes/11-pay/spec.md",
		"devdocs/Changes/11-pay/spec.md",
		"devdocs/changes/13-file.md",
		"devdocs/design.md",
		"docs/changes/14-x/spec.md", // docs/ is the repository's own
		"libs/x/docs/changes/15-y/design.md",
	}
	want := []ChangeFolder{
		{Path: "devdocs/changes/10-pay/", Number: 10, HasSpec: true, HasDesign: true},
		{Path: "products/app1/devdocs/changes/12-x/", Number: 12, HasSpec: true},
		{Path: "tools/adp/devdocs/changes/1-adp-cli/", Number: 1},
	}
	got := ChangeFolders(paths)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ChangeFolders =\n%+v\nwant\n%+v", got, want)
	}
}

func TestIssueNumber(t *testing.T) {
	for in, want := range map[string]int{"10": 10, "#10": 10, "1": 1} {
		if got, ok := ParseIssueNumber(in); !ok || got != want {
			t.Errorf("ParseIssueNumber(%q) = %d, %v", in, got, ok)
		}
	}
	for _, in := range []string{"", "#", "0", "010", "#010", "10a", "-1", "##10", " 10"} {
		if _, ok := ParseIssueNumber(in); ok {
			t.Errorf("ParseIssueNumber(%q) accepted", in)
		}
	}
}

func TestTicketLine(t *testing.T) {
	tests := []struct {
		name string
		body string
		want TicketLine
	}{
		{"plain", "ADP-Ticket: #11", TicketLine{Status: LineValid, Number: 11}},
		{"M1 lower-case key", "adp-ticket: #11", TicketLine{Status: LineValid, Number: 11}},
		{"M2 padded, no space, CRLF", "## Metadata\r\n  ADP-Ticket:#11  \r\n\r\n## Description\r\n", TicketLine{Status: LineValid, Number: 11}},
		{"M3 NONE", "ADP-Ticket: NONE", TicketLine{Status: LineValid, None: true}},
		{"none", "ADP-Ticket: none", TicketLine{Status: LineValid, None: true}},
		{"M7 inside a fenced code block", "```\nADP-Ticket: #11\n```", TicketLine{Status: LineValid, Number: 11}},
		{"no line", "Fixes #11", TicketLine{Status: LineMissing}},
		{"M5 something before the key", "- ADP-Ticket: #11", TicketLine{Status: LineMissing}},
		{"M6 template comment", "<!-- ADP-Ticket: an issue number, or none -->", TicketLine{Status: LineMissing}},
		{"M8 typo in the key", "ADP-Tikcet: #11", TicketLine{Status: LineMissing}},
		{"M4 space after #", "ADP-Ticket: # 11", TicketLine{Status: LineInvalid}},
		{"M4 trailing dot", "ADP-Ticket: #11.", TicketLine{Status: LineInvalid}},
		{"M4 leading zero", "ADP-Ticket: #011", TicketLine{Status: LineInvalid}},
		{"M4 two numbers", "ADP-Ticket: #11 12", TicketLine{Status: LineInvalid}},
		{"M4 none for now", "ADP-Ticket: none for now", TicketLine{Status: LineInvalid}},
		{"M4 empty", "ADP-Ticket:", TicketLine{Status: LineInvalid}},
		{"no #", "ADP-Ticket: 11", TicketLine{Status: LineInvalid}},
		{"unfilled template", "ADP-Ticket: #<num>", TicketLine{Status: LineInvalid}},
		{"M9 two lines", "ADP-Ticket: #11\nADP-Ticket: #12", TicketLine{Status: LineMultiple}},
		{"two lines that agree", "ADP-Ticket: #11\nADP-Ticket: #11", TicketLine{Status: LineMultiple}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ParseTicketLine(tt.body); got != tt.want {
				t.Errorf("ParseTicketLine(%q) = %+v, want %+v", tt.body, got, tt.want)
			}
		})
	}
}
