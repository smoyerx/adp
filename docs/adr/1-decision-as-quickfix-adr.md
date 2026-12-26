---
status: accepted
superseded_by: null
---
# Record a standalone decision as a quickfix with an ADR

## Context

Some decisions come with no code: a choice of convention or tool, or the withdrawal of an earlier decision. ADP needs to track and review them, and an ADR needs a ticket number for its name.

## Decision

A decision with no code of its own takes the fast path: a quickfix ticket, `quickfix --adr`, and one PR adding the ADR, named for the quickfix ticket. A decision that comes with code belongs in the full lifecycle, where `design` records it (adp.md's principle that small work gets a genuinely lighter path, not a shrunk full flow; see adp.md, Skill set).

## Consequences

- One fewer ticket kind, status table and path to build, test and teach.
- A standalone decision gets a full ADR, a number and a reviewed PR, without pretending to be a change.
- Quickfix tickets now cover two kinds of work, a small change or a decision, so a quickfix's eligibility review checks which it is.

## Alternatives considered

- **A separate ADR ticket kind with its own path.** Considered while adp.md was written, and rejected when it was simplified (`9875597`): more kinds, statuses and findings, for a case the quickfix shape already fits.
- **ADRs with no ticket.** Untracked, with no number to name them by, and outside ADP's review flow.

## Revisit if

Standalone decisions turn out to need a lifecycle of their own, such as proposals that stay open for discussion, or their quickfix reviews often get them wrong.
