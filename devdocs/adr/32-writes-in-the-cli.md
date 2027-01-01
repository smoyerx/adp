---
status: accepted
superseded_by: null
---
# Make every GitHub write through `adp` commands named for ADP's actions

## Context

ADP's skills write to the tracker: they create, label, assign and close issues, post closing comments and open PRs. Each write is mechanical, and each depends on details of GitHub's and `gh`'s behavior that are easy to get wrong in prose. For example, `gh issue edit --add-sub-issue` moves an issue that already has a parent without a warning, and prose in a PR description, "`closeout` can close #10", auto-closed a ticket on merge (#22). The `adp` CLI was read-only, so without a change, every skill would make these writes through `gh` calls in its own instructions. ADP runs on GitHub today, but another tracker, such as Linear, may follow, and the skills shouldn't have to be rewritten for it.

## Decision

The `adp` CLI makes every GitHub write a skill makes. The writes are commands named for ADP's actions, `adp quickfix`, `adp implement`, `adp closeout` and `adp abandon`, plus `adp pr`, which opens a PR. They take issue numbers and ADP's terms, never GitHub ids or `gh` flags. The skills keep the interviews, the confirmations and `implement`'s implementation plan, and call the CLI for the writes after a human confirms (adp.md's principle "Agents draft, humans decide"). This ends the CLI's read-only constraint as a whole: the read-only rule now covers the commands that read, and every write command without `--apply`. No adapter layer for other trackers is built (see adp.md, Packaging and Open questions).

## Consequences

- The writes are tested code: offline scenario rows check what each command writes, and the GitHub contract suite checks the GitHub behavior each write relies on.
- The skills are shorter and the same in every harness. A write a skill needs that the CLI lacks waits for a CLI release.
- Another tracker would be a new backend behind the same commands and the same scenario rows, and the skills wouldn't change.
- A bug in the CLI can now change the tracker, not just misreport it; every write follows a write plan a human confirmed (ADR-32-apply-re-plans-named-writes).
- An apply run needs a token that can write. Every other command still works with one that can only read.

## Alternatives considered

- **`gh` calls in each skill's instructions.** No new code, but an agent works out the exact commands and flags on every run, nothing tests them, behaviors like the silent re-parenting are reproduced or missed run by run, and a second tracker means rewriting every skill.
- **A thin `gh`-shaped layer,** such as `adp issue close <N> --reason`. The writes would be tested, but the commands would carry GitHub's model, so the skills would encode it too, and a second tracker would still change them. It also couldn't check that a write is what ADP's rules call for.
- **A second, writing tool beside the read-only CLI.** It keeps the read-only rule whole, at the cost of two binaries to version, release and install together, and a second copy of the rules the writes depend on.

## Revisit if

ADP gains a second tracker and the commands turn out to carry GitHub's model after all, or skills routinely need writes the CLI doesn't offer.
