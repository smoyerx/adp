package grammar

import (
	"reflect"
	"strings"
	"testing"
)

func TestADRs(t *testing.T) {
	paths := []string{
		"README.md",
		"docs/adr/10-use-go.md",                // A1
		"docs/adr/README.md",                   // A5: not listed
		"docs/adr/old/10-x.md",                 // A6: not directly in docs/adr/
		"docs/adr/use-x.md",                    // A3: named by its file name
		"docs/adr/0104-x.md",                   // a leading zero: no number
		"docs/adr/10-.md",                      // no slug: no number
		"docs/adr/notes.txt",                   // not *.md
		"Docs/adr/1-x.md",                      // components compare case-sensitively
		"docs/ADR/1-x.md",                      //
		"products/app1/docs/adr/10-x.md",       // A2
		"products/app1/sub/docs/adr/11-y.md",   // a nested project
		"docs/changes/10-pay/docs/adr/12-z.md", // a project inside a change folder still counts
		"libs/x/docs/adr/README.md",            //
	}
	want := []ADR{
		{Path: "docs/adr/0104-x.md", Dir: "docs/adr/", ProjectPath: ".", Name: "0104-x"},
		{Path: "docs/adr/10-.md", Dir: "docs/adr/", ProjectPath: ".", Name: "10-"},
		{Path: "docs/adr/10-use-go.md", Dir: "docs/adr/", ProjectPath: ".", Name: "ADR-10-use-go", Number: 10},
		{Path: "docs/adr/use-x.md", Dir: "docs/adr/", ProjectPath: ".", Name: "use-x"},
		{Path: "docs/changes/10-pay/docs/adr/12-z.md", Dir: "docs/changes/10-pay/docs/adr/", ProjectPath: "docs/changes/10-pay", Name: "ADR-12-z", Number: 12},
		{Path: "products/app1/docs/adr/10-x.md", Dir: "products/app1/docs/adr/", ProjectPath: "products/app1", Name: "ADR-10-x", Number: 10},
		{Path: "products/app1/sub/docs/adr/11-y.md", Dir: "products/app1/sub/docs/adr/", ProjectPath: "products/app1/sub", Name: "ADR-11-y", Number: 11},
	}
	if got := ADRs(paths); !reflect.DeepEqual(got, want) {
		t.Errorf("ADRs:\n got %+v\nwant %+v", got, want)
	}
}

func TestADRFrontmatter(t *testing.T) {
	tests := []struct {
		name, data         string
		status, superseded string
	}{
		{"accepted", "---\nstatus: accepted\nsuperseded_by: null\n---\n# Title\n", "accepted", ""},
		{"superseded", "---\nstatus: superseded\nsuperseded_by: ADR-12-y\n---\n# Title\n", "superseded", "ADR-12-y"},
		{"comments as in the template", "---\nstatus: accepted            # accepted | superseded\nsuperseded_by: null         # e.g. ADR-1-x\n---\n", "accepted", ""},
		{"CRLF", "---\r\nstatus: accepted\r\n---\r\n# Title\r\n", "accepted", ""},
		{"A4 no frontmatter", "# Title\n\nstatus: accepted\n", "", ""},
		{"empty file", "", "", ""},
		{"not on the first line", "\n---\nstatus: accepted\n---\n", "", ""},
		{"unterminated", "---\nstatus: accepted\n# Title\n", "", ""},
		{"A4 unparseable", "---\nstatus: [accepted\n---\n", "", ""},
		{"not a mapping", "---\n- accepted\n---\n", "", ""},
		{"A4 proposed", "---\nstatus: proposed\nsuperseded_by: null\n---\n", "", ""},
		{"status in another case", "---\nstatus: Accepted\n---\n", "", ""},
		{"status not a string", "---\nstatus: 1\n---\n", "", ""},
		{"no status, but superseded_by", "---\nsuperseded_by: ADR-12-y\n---\n", "", "ADR-12-y"},
		{"superseded_by not a string", "---\nstatus: superseded\nsuperseded_by: [ADR-12-y]\n---\n", "superseded", ""},
		{"superseded_by empty", "---\nstatus: superseded\nsuperseded_by: \"\"\n---\n", "superseded", ""},
		{"empty frontmatter", "---\n---\n# Title\n", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, superseded := ParseADRFrontmatter([]byte(tt.data))
			if status != tt.status || superseded != tt.superseded {
				t.Errorf("got (%q, %q), want (%q, %q)", status, superseded, tt.status, tt.superseded)
			}
		})
	}
}

func TestADRFrontmatterOf(t *testing.T) {
	type field struct {
		line  int
		value string
		tag   string
	}
	tests := []struct {
		name, data   string
		present      bool
		err          string // a substring of the error; "" for none
		status, supd *field
	}{
		{name: "accepted", data: "---\nstatus: accepted\nsuperseded_by: null\n---\n# Title\n", present: true,
			status: &field{2, "accepted", "!!str"}, supd: &field{3, "null", "!!null"}},
		{name: "keys in another order", data: "---\nsuperseded_by: ADR-12-y\n\nstatus: superseded\n---\n", present: true,
			status: &field{4, "superseded", "!!str"}, supd: &field{2, "ADR-12-y", "!!str"}},
		{name: "CRLF", data: "---\r\nstatus: accepted\r\n---\r\n", present: true, status: &field{2, "accepted", "!!str"}},
		{name: "at the end of the file", data: "---\nstatus: accepted\n---", present: true, status: &field{2, "accepted", "!!str"}},
		{name: "no frontmatter", data: "# Title\n\nstatus: accepted\n"},
		{name: "empty file", data: ""},
		{name: "not on the first line", data: "\n---\nstatus: accepted\n---\n"},
		{name: "empty frontmatter", data: "---\n---\n# Title\n", present: true},
		{name: "unterminated", data: "---\nstatus: accepted\n# Title\n", present: true, err: "no closing `---`"},
		{name: "unparseable", data: "---\nstatus: [accepted\n---\n", present: true, err: "yaml"},
		{name: "not a mapping", data: "---\n- accepted\n---\n", present: true, err: "isn't a mapping"},
		{name: "duplicate key", data: "---\nstatus: accepted\nstatus: superseded\n---\n", present: true, err: "already defined"},
		{name: "a number", data: "---\nstatus: 1\nsuperseded_by: [a]\n---\n", present: true,
			status: &field{2, "1", "!!int"}, supd: &field{3, "", "!!seq"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fm := ADRFrontmatterOf([]byte(tt.data))
			if fm.Present != tt.present {
				t.Fatalf("Present = %v, want %v", fm.Present, tt.present)
			}
			if tt.err == "" && fm.Err != nil || tt.err != "" && (fm.Err == nil || !strings.Contains(fm.Err.Error(), tt.err)) {
				t.Fatalf("Err = %v, want %q", fm.Err, tt.err)
			}
			for _, c := range []struct {
				key  string
				got  *ADRField
				want *field
			}{{"status", fm.Status, tt.status}, {"superseded_by", fm.SupersededBy, tt.supd}} {
				switch {
				case c.want == nil && c.got != nil:
					t.Errorf("%s = %+v, want none", c.key, c.got)
				case c.want != nil && c.got == nil:
					t.Errorf("%s missing, want %+v", c.key, c.want)
				case c.want != nil && (c.got.Line != c.want.line || c.got.Value != c.want.value || c.got.Tag != c.want.tag):
					t.Errorf("%s = %+v, want %+v", c.key, *c.got, *c.want)
				}
			}
		})
	}
}
