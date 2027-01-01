package rules

import (
	"slices"
	"testing"
)

// #1's spec A11: the ADRs named for #10 are 10-*.md in any devdocs/adr/, and
// not 100-*.md.
func TestNamedFor(t *testing.T) {
	paths := []string{"devdocs/adr/10-a.md", "libs/x/devdocs/adr/10-b.md", "devdocs/adr/100-c.md", "devdocs/adr/README.md", "devdocs/changes/10-pay/spec.md"}
	var got []string
	for _, a := range NamedFor(paths, 10) {
		got = append(got, a.Name)
	}
	if want := []string{"ADR-10-a", "ADR-10-b"}; !slices.Equal(got, want) {
		t.Errorf("NamedFor(10) = %v, want %v", got, want)
	}
	if got := NamedFor(paths, 20); len(got) != 0 {
		t.Errorf("NamedFor(20) = %v, want none", got)
	}
}
