---
status: accepted
superseded_by: null
---
# A finding takes away the status of everything in its change

## Context

A finding means ADP isn't sure of a shape. In a change, statuses depend on each other: a slice's status depends on its blockers, a change's on its slices and folder, and a slice ticket's on `design.md`. A finding about one part can make another part's status wrong in ways that depend on the finding.

## Decision

A finding about anything in a change takes away the status of the change and of every one of its slice tickets: its change ticket, change folder, `design.md`, any sub-issue of its change ticket, or a PR that names any of these tickets. A finding about a quickfix ticket, or a PR that names it, takes away only that ticket's status. Skills that decide from status act on nothing without one (see adp.md, Status).

## Consequences

- No skill acts on a change it only partly understands.
- One rule covers every finding, now and later, so a new finding needs no new rule about what else to distrust.
- The blast radius is large: one bad PR field or a malformed sub-issue stops `closeout` and `tickets` for the whole change until it's fixed.
- Findings in one change never affect another change or a quickfix.

## Alternatives considered

- **Take away only the status of the subjects a finding names.** It looks smaller, but findings about `design.md` or sub-issues change other slices' blockers and the change's Needs tickets, so it would need a rule per finding about what else to distrust.

## Revisit if

Real use shows changes often have no status because of a single finding, so the blast radius costs more than it protects.
