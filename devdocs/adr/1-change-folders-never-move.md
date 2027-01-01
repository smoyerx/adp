---
status: accepted
superseded_by: null
---
# Never move change folders; record how a change ended in the tracker

## Context

In ADP, slice tickets link to their change's `spec.md` and `design.md` by path, and a future `verify` workflow needs a stable path to them. Whether a change is current is work state, which the tracker owns, while git holds durable engineering knowledge (adp.md's principle "Separate work management from durable engineering knowledge").

## Decision

A change folder never moves. Whether a change is current is whether its change ticket is open. How it ended is the ticket's close reason and closing comment. `adp list --changes` shows every current change and its folder (see adp.md, Layout).

## Consequences

- Links in slice tickets, PRs and ADRs stay valid for good, and the `verify` hook always has a live path.
- No PR is needed just to move a folder when a change ends.
- `changes/` keeps growing, with finished and current changes side by side; telling them apart needs `adp list --changes` or the tracker.
- How a change ended exists only in the tracker, so moving to another tracker loses it (see adp.md, Open questions).

## Alternatives considered

- **An archive directory,** as some SDD tools such as OpenSpec use, so the changes directory shows only current work. Rejected 2026-10-01: moving closed change folders would break the links in slice tickets and cost a PR per move, while `adp list --changes` gives the same view without moving anything.
- **A status field in `spec.md` or `design.md`.** It would put work state in git, as a second source that could disagree with the ticket.

## Revisit if

The size of `changes/` becomes a real navigation problem for people, or ADP supports a tracker other than GitHub.
