package rules

import (
	"fmt"
	"strings"

	"github.com/smoyerx/adp/internal/grammar"
)

// NamedFor gives the ADRs named for ticket n: files <n>-*.md in any
// devdocs/adr/ (#1's spec §2.7), ordered by path.
func NamedFor(paths []string, n int) []grammar.ADR {
	var out []grammar.ADR
	prefix := fmt.Sprintf("%d-", n)
	for _, a := range grammar.ADRs(paths) {
		if strings.HasPrefix(strings.TrimPrefix(a.Path, a.Dir), prefix) {
			out = append(out, a)
		}
	}
	return out
}
