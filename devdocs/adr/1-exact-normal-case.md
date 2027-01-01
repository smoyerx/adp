---
status: accepted
superseded_by: null
---
# Define the normal case exactly and send everything else to a human

## Context

ADP's skills act on GitHub issues, PRs and git artifacts that people also edit by hand, so they meet shapes no rule anticipated. ADP has to say what a skill does with a shape it doesn't recognize, and keep its rules small enough to state exactly and test.

## Decision

ADP defines its normal shapes exactly: the issues, fields and files it writes, and the states they pass through. Skills act only on those. Any other shape *needs attention*: the skill says what it found, suggests how to resolve it, and changes nothing that isn't confirmed. The hints help but are never a complete list. A new edge case is handled by this default, not by a new rule (see adp.md's principle "Exact in the normal case; a human for everything else", and adp.md, Needs attention).

## Consequences

- The rules stay small enough to state exactly and test as a scenario table.
- A skill never takes a wrong action on a shape it half understands.
- People resolve every unusual shape by hand, including some a cleverer rule could have handled.
- Hints are written per finding and can be incomplete, by design.

## Alternatives considered

- **A rule for every shape found.** Tried while adp.md was written. Three gap analyses of it each found about 15 gaps, and patching them added rules without bringing the count down (`838a16f`). Rejected because it didn't converge: each rule added more shapes to analyze.
- **Skills inferring intent from unusual shapes.** Rejected: a wrong guess is a silent wrong action on the tracker or the repository.

## Revisit if

Real use shows one finding is common and always resolved the same way; that shape may then earn a normal state, with its own rule and scenario rows.
