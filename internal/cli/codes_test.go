package cli

import (
	"slices"
	"testing"
)

// Codes gives one code from each catalogue, and the error codes, sorted with
// no repeats (#123's design, adp-bundle and cited codes).
func TestCodes(t *testing.T) {
	codes := Codes()
	for _, want := range []string{
		"both-labels",        // rules.Catalogue
		"closing-keyword",    // rules.Refusals
		"adr-invalid",        // rules.CheckFailures
		"has-ticket-line",    // rules.Skips
		"spec-merged",        // plan.Hints
		"assigned-to-other",  // plan.Warnings
		"pr-refused",         // the error codes
		"write-plan-changed", //
		"write-failed",       //
	} {
		if !slices.Contains(codes, want) {
			t.Errorf("Codes() has no %q", want)
		}
	}
	if !slices.IsSorted(codes) || len(slices.Compact(slices.Clone(codes))) != len(codes) {
		t.Errorf("Codes() isn't sorted with no repeats: %q", codes)
	}
}
