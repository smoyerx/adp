package grammar

import (
	"reflect"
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
		"products/app1/sub/docs/adr/11-y.md",   // a nested scope
		"docs/changes/10-pay/docs/adr/12-z.md", // a scope inside a change folder still counts
		"libs/x/docs/adr/README.md",            //
	}
	want := []ADR{
		{Path: "docs/adr/0104-x.md", Dir: "docs/adr/", Name: "0104-x"},
		{Path: "docs/adr/10-.md", Dir: "docs/adr/", Name: "10-"},
		{Path: "docs/adr/10-use-go.md", Dir: "docs/adr/", Name: "ADR-10-use-go", Number: 10},
		{Path: "docs/adr/use-x.md", Dir: "docs/adr/", Name: "use-x"},
		{Path: "docs/changes/10-pay/docs/adr/12-z.md", Dir: "docs/changes/10-pay/docs/adr/", Scope: "docs/changes/10-pay", Name: "ADR-12-z", Number: 12},
		{Path: "products/app1/docs/adr/10-x.md", Dir: "products/app1/docs/adr/", Scope: "products/app1", Name: "ADR-10-x", Number: 10},
		{Path: "products/app1/sub/docs/adr/11-y.md", Dir: "products/app1/sub/docs/adr/", Scope: "products/app1/sub", Name: "ADR-11-y", Number: 11},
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
