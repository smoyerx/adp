---
status: accepted
superseded_by: null
---
# Share a procedure between skills through a reference each follows, never by one skill invoking another

## Context

Some of ADP's procedures belong to one skill but are needed in another skill's flow. The ADR procedure is the main case: the `design` skill records each decision that passes the ADR tests as an ADR while it interviews, and `quickfix --adr` records one decision on the fast path, each with the same interview, template, naming and supersession scan as the `adr` skill. adp.md describes this as `design` and `quickfix` calling `adr`, with the helper's writes covered by the caller's checkpoint (see adp.md, Skill set, and the principle "Agents draft, humans decide"). Under the Agent Skills spec, a skill is a directory of instructions that a harness loads. The spec defines no way for one skill to load or invoke another, and harnesses differ in whether and how a running skill can start a second one. ADP's skills must work the same in every harness, and its built skills are self-contained (ADR-32-copy-references-into-each-skill).

## Decision

A procedure that more than one skill follows is written once, in a file in the bundle's `references/`, and each skill that needs it follows that file in its own session. No skill loads or invokes another. For the ADR procedure, `references/adr.md` is followed by `adp-adr`, `adp-design` and `adp-quickfix`. Each of them first runs `adp adr <N>`, so the input check is the same tested code wherever the procedure runs. Where adp.md says one skill calls another, the bundle reads that as following the other's reference (see adp.md, Packaging).

## Consequences

- Every skill works in any harness that can load a skill, with no harness-specific way of chaining skills.
- The procedure has one text, so `adp-adr` and an ADR recorded during `adp-design` can't drift apart.
- The caller keeps its own session, conversation and checkpoint: the ADRs `adp-design` drafts go in the design PR, and the decisions it already settled in the interview aren't asked again.
- Each skill's own SKILL.md must say when to follow the reference and what to do with the result, such as adding the ADR to the design PR rather than opening one. A skill that follows a reference without its flow being written for it misses that.
- The `adr` skill is then a thin flow around the reference: the input check, the reference, and one PR.

## Alternatives considered

- **One skill invokes another,** as adp.md's wording suggests: `adp-design` starts `adp-adr` for each decision. It matches adp.md's description, but the Agent Skills spec has no way to do it, so it would rely on each harness's own mechanism, or on the model choosing to load the second skill. The invoked skill would also start its own flow from the top, with its own input check and its own PR, so it would need a mode for being called, which is a second flow in one skill.
- **Each skill carries its own copy of the procedure.** It needs nothing shared, but the copies are maintained by hand and drift, so an ADR drafted during a design could differ from one drafted by `adp-adr`.

## Revisit if

The Agent Skills spec, or every harness ADP targets, gains a portable way for one skill to invoke another and return to the caller, or a shared procedure turns out to need different behavior in each skill that follows it.
