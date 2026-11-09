---
status: accepted
superseded_by: null
---
# Take blockers only from `design.md`; write native dependencies but never read them

## Context

A slice's blockers are decided in the design and reviewed with it, as `design.md`'s `Blocked by:` fields. GitHub also has native `blocked-by` dependencies between issues, which `gh` can set and GitHub's own views show. ADP has to choose which of the two decides whether a ticket is Blocked.

## Decision

A ticket's blockers come only from its slice's `Blocked by:` field in the merged `design.md`, which is reviewed in the design PR. `tickets` writes native dependencies once, for the tickets it creates, so GitHub's own views show them, and never refreshes, removes or reads them (see adp.md, Tickets and Status).

## Consequences

- One source for blockers, reviewed line by line with the design.
- Native edges may go stale after a design amendment; that's cosmetic, since status never reads them.
- A dependency between changes can't be expressed in ADP yet (see adp.md, Open questions). A native dependency added by hand shows in GitHub's views but blocks nothing in ADP, which may surprise people.

## Alternatives considered

- **Read native dependencies too.** Considered while adp.md was written (labels spec, `6eb3e39`, §4.2): blockers outside a change would count, a blocker that couldn't be read would need a rule, and `tickets` would refresh the native edges after each design amendment. Rejected: two sources of one fact need rules for when they disagree, and refreshing them is machinery of its own.
- **Write no native dependencies.** Simpler, but GitHub's own views, which people use, would show no ordering.

## Revisit if

Dependencies between changes become a real need, or people regularly add native dependencies by hand and expect ADP to honor them.
