package cli

import (
	"slices"

	"github.com/smoyerx/adp/internal/plan"
	"github.com/smoyerx/adp/internal/rules"
)

// The error codes a skill acts on (#32's spec §2.9).
const (
	CodePRRefused        = "pr-refused"
	CodeWritePlanChanged = "write-plan-changed"
	CodeWriteFailed      = "write-failed"
)

// Codes is every value the CLI can print as a code, sorted: the findings',
// refusal reasons', check failures', adp pass-old-prs's skip reasons',
// reports' and stops', warnings' and errors'. adp-bundle fails on a code a skill or reference cites that isn't
// here (#123's design, adp-bundle and cited codes).
func Codes() []string {
	out := []string{CodePRRefused, CodeWritePlanChanged, CodeWriteFailed, CodeInstallDowngrade}
	for _, s := range rules.Catalogue {
		out = append(out, s.Code)
	}
	for _, specs := range [][]rules.RefusalSpec{rules.Refusals, rules.CheckFailures} {
		for _, s := range specs {
			out = append(out, s.Code)
		}
	}
	for _, s := range rules.Skips {
		out = append(out, s.Code)
	}
	for _, specs := range [][]plan.HintSpec{plan.Hints, plan.Warnings} {
		for _, s := range specs {
			out = append(out, s.Code)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
