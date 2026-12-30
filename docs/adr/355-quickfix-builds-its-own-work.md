---
status: accepted
superseded_by: null
---
# Let quickfix start and build small work, and implement build only slices

## Context

ADP has two paths, and each has a skill that starts it: `spec` for a change, and `quickfix` for small work with one ticket. Small work has no spec, design or slices, so nothing has to be approved between starting it and building it except the plan to build it. Whether work fits the fast path is judged from the request at first, but often only planning the work shows that it holds a decision worth an ADR, or is more than one ticket's worth. A ticket that turns out not to fit has to be abandoned, since no path converts into another (see adp.md, Switching paths). Developers and agents choose a skill from its description, so each skill needs a role that can be said in a sentence.

## Decision

`quickfix` starts small work and carries it to its PR: it checks the fit, plans the work, and asks for one approval that covers the ticket, the assignment and the plan, before anything is written. Given an open quickfix ticket, it resumes the work. `implement` builds slice tickets and nothing else, and points to the right skill for anything else it's given. Both follow one build procedure, a shared reference, in their own sessions (ADR-54-share-procedures-through-references).

## Consequences

- Only `spec` and `quickfix` start ADP work, and the kind of ticket decides which skill builds it.
- Work that planning shows doesn't fit goes to `spec` with no ticket to abandon.
- A quickfix takes one run and one approval, where it took two runs and two.
- The two paths aren't symmetrical: `quickfix` builds, while `spec` ends at its PR, because a change has approvals between the two.
- No skill makes a quickfix ticket for later or for someone else. Work for later is an issue outside ADP until someone starts it.
- `implement` refuses a quickfix ticket it could have built, at the cost of running one more command.

## Alternatives considered

- **`quickfix` makes the ticket, and `implement` builds slices and quickfixes.** One skill then builds everything. But the ticket exists before the work is planned, so work that doesn't fit leaves a ticket to abandon, and every quickfix takes two runs.
- **`implement` also takes an issue outside ADP as a quickfix.** It saves that second run, but it makes a third way to start work, and the eligibility check has to be repeated there or is missed.
- **A separate skill that only labels an issue as a quickfix.** It would let someone queue work in ADP, but an issue with no ADP label already does that, and a ticket nobody has started says nothing more.

## Revisit if

Developers often want a quickfix ticket that someone else will build later, agents routinely choose `implement` for quickfix tickets and have to be redirected, or quickfixes regularly need an approval between the ticket and the build.
