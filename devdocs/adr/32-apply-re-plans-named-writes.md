---
status: accepted
superseded_by: null
---
# Confirm writes by naming them, and work the write plan out again before applying

## Context

Every tracker write follows a human's confirmation (adp.md's principle "Agents draft, humans decide"). The confirmation happens in a skill's conversation, and the `adp` CLI makes the writes, so what was confirmed has to reach the CLI. Time passes between showing a write plan and the confirmation, sometimes a long time, as when `implement`'s implementation plan is reviewed, and other people and merges change GitHub meanwhile. ADP keeps no state of its own: every status is worked out from GitHub and git on each run.

## Decision

A write command without `--apply` prints its write plan and writes nothing. With `--apply`, it takes the confirmed writes as arguments, works the write plan out again from current state, and checks every named write against it. If any no longer holds, it refuses, writes nothing, and says why. Otherwise it makes exactly the named writes, in a fixed order, the change ticket last. Writes are compared by what they do and to which issue, never by their evidence, so another merged PR or a new warning doesn't refuse. `adp closeout` alone accepts fewer writes than its write plan, which is how a human's deselection reaches the CLI. A write that fails partway stops the run, which reports what was and wasn't made (see adp.md, Packaging; the exact rules are in #32's spec, Write plan, confirm, apply).

## Consequences

- No write plan is stored, so there is nothing to clean up, expire or keep in sync, and a re-run is always safe.
- A confirmation that has gone stale can't write, and a harmless change doesn't make the human confirm again.
- The CLI writes only what the human named. It never writes something that became due after the confirmation, such as a ticket that is now Ready to close.
- Each command needs a rule for what "still holds" means, and each rule is specified and tested.
- An apply run reads everything again. A change in the seconds between that read and the writes isn't caught, as with `implement`'s self-assignment (see adp.md, Tickets).
- A skill maps what was confirmed to flags, so the confirmations must stay expressible as flags.

## Alternatives considered

- **A stored write plan,** written to a file or kept by id, and applied as it stands. It adds state ADP otherwise never keeps, with questions of where it lives, when it expires and what happens when GitHub has moved on.
- **A digest of the write plan passed back to apply,** which refuses if anything differs. It stores nothing, but it refuses on any change of evidence, such as one more merged PR, making people confirm again for nothing.
- **`--apply` alone, writing whatever the fresh write plan says.** It's simplest, but it can make a write nobody was shown, such as closing a ticket whose PR merged after the confirmation.
- **No write plan from the CLI,** with the skill working out the writes from `adp list` and calling simple write commands. The skill would then decide what to write from prose instructions, which is what moving the writes into tested code avoids (ADR-32-writes-in-the-cli).

## Revisit if

Refusals are common in real use and mostly over changes that didn't matter, or a skill needs a kind of partial confirmation that flags can't express.
