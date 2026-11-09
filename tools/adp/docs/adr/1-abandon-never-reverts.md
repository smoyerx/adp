---
status: accepted
superseded_by: null
---
# `abandon` never reverts merged work

## Context

Abandoning work that has merged PRs raises the question of what happens to that code. Removing shipped code changes the codebase, so a human must review it in a PR (adp.md's principle "Agents draft, humans decide"), and `abandon` otherwise only closes issues.

## Decision

`abandon` stops on any open PR, lists the merged PRs, warns, asks for one confirmation of the whole plan, and closes the tickets as *not planned*. It never reverts. Merged code stays until someone files a quickfix that removes it in a reviewed PR; a merged ADR that no longer holds is superseded by a new one (see adp.md, Abandoning).

## Consequences

- ADP needs no revert flow, revert PR kind or `Reverts` metadata key, and `abandon` finishes in one run.
- Removing shipped code is still a PR a human reviews, tracked as its own work.
- Code from abandoned work can stay in the codebase if nobody files the quickfix.

## Alternatives considered

- **Keep-or-revert inside `abandon`.** Considered while adp.md was written (labels spec, `6eb3e39`, §4.1): `abandon` would offer to keep or revert each merged PR. It needed revert PRs as a PR kind, a `Reverts #N` metadata line, a flow over several runs while the revert PRs merged, handling for `gh pr revert` failures, special cases for ADRs and the ADRs they superseded, and "already reverted" markings in `closeout` and `abandon`. Rejected as too much machinery for a case real use hasn't shown to be common.

## Revisit if

Real use shows abandoned changes often leave merged code that needs removing, and the quickfixes to remove it are routinely forgotten.
