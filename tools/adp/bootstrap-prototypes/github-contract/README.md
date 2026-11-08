# GitHub contract test prototypes

*Temporary.* These are throwaway bash scripts that tested, on 2026-11-08, the GitHub and `gh` behavior ADP depends on. They are inputs to the real GitHub contract test suite, not part of it.

- **The behaviors and results** are recorded in `tools/adp/BOOTSTRAP.md`, in the CLI-spec notes under "GitHub assumptions, tested 2026-11-08".
- **The plan for the suite** is the "GitHub contract tests" note in the same section.
- **The real suite** is defined by the CLI design's test seams and written in the same form as the CLI's other tests.

Use these scripts for their procedures: the step sequences, the GraphQL queries, the `addSubIssue` call with `replaceParent`, the ruleset JSON, and the waiting for Actions runs. Delete this directory once the real suite covers every case in it.

| Script | Tests |
|---|---|
| `timeline.sh` | Editing a PR's description to add or correct `ADP-Ticket:` records a timeline cross-reference; the stale one remains; merged PRs report `MERGED` |
| `edited-and-subissues.sh` | A `pull_request` workflow re-runs on `edited`, including title-only edits; sub-issues and `blockedBy` through `gh` and GraphQL; one parent per sub-issue, and `gh`'s silent re-parenting |
| `required-check.sh` | A ruleset-required check gates on its latest run; editing a merged PR's description records a cross-reference |

**Running them:**
- They run against an existing scratch repo, by default `smoyerx/adp-scratch` (set `OWNER` and `NAME` to change it). It must be public, or on a paid plan, for `required-check.sh`.
- They create issues, PRs, branches, a label, a workflow on `main` and a ruleset, and never delete anything.
- `required-check.sh` expects an open PR from `edited-and-subissues.sh` whose latest `adp-check` run failed. Pass it as `PR=<number>`; the default, 6, was that PR in `smoyerx/adp-scratch`.
- `edited-and-subissues.sh`'s sub-issue steps were partly run by hand on 2026-11-08 and folded back into the script afterward, so the script as a whole hasn't been run end to end.
