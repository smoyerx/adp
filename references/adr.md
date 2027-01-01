# Recording an ADR

The ADR procedure, written once. `adp-adr` follows it, `adp-design` follows it for each decision its interview settles, and `adp-quickfix --adr` follows it once it has its ticket. No skill loads another: each follows this file in its own session.

Steps 1 to 8 end with the ADR and any edits that supersede older ADRs, written in the working branch. Step 9 opens the ADR's PR, for a skill whose PR is the ADR's own:

| Skill | Follows | Then |
|---|---|---|
| `adp-adr` | Step 1, stopping on a quickfix ticket; then steps 2 to 9 | One PR naming the change ticket |
| `adp-quickfix --adr` | Steps 1 to 9 | One PR naming the quickfix ticket |
| `adp-design` | Steps 1 to 8 | The ADR stays in the design branch, and goes in the design PR |

Its input is `<N>`, the ticket the ADR is named for. That's a change ticket, or a quickfix ticket that no PR names yet.

## 1. Check the ticket

Run `adp adr <N> --json --skill-version {{adp-version}}` (`<N>` may have a leading `#`), following [Calling the CLI](cli.md#calling-the-cli). With no ticket, run `adp adr --json --skill-version {{adp-version}}`.

- **An `error`:** follow [Errors](cli.md#errors).
- **`reports`:** give each report's message and hint, following [Reporting](cli.md#reporting), and stop. These are: no ticket, or an issue outside ADP; a slice ticket; a quickfix ticket that a PR names; and a closed issue.
- **`adrs` is null, with no reports:** the issue has no kind. Report each finding with its hint, and stop.
- **Otherwise,** the ticket is taken. Report each finding with its hint, if there are any. They don't stop the procedure.

Keep `commit`, `adrs` and `folder` for the steps below. Read following [`reading.md`](reading.md), with `commit`.

## 2. Interview on the one decision

Follow [the `adr` interview](interviewing.md#adr) in `interviewing.md`. Cover the forces that made the decision necessary, the alternatives and why each lost, and what would justify revisiting it. Ask only what the conversation hasn't already settled. When `adp-design` follows this file, its own interview has usually settled most of it.

**The ADR tests advise; they never block.** If the decision seems not to pass them, say which test it fails and why, and ask the developer whether to record it anyway. The developer decides.

## 3. Propose the project

An ADR lives in the `devdocs/adr/` of the project it belongs to: `<project-path>/devdocs/adr/`, or `devdocs/adr/` for the root project, which also takes a decision that is genuinely repo-wide. Propose its project yourself. Never ask a question per ADR: the path shows in the PR's diff, where the reviewer confirms or corrects it.

- **For a change ticket,** the default is the change's own project. With `folder` `<project-path>/devdocs/changes/<name>/`, that's `<project-path>`; with `devdocs/changes/<name>/`, it's the root project. Propose a different project only when the decision clearly binds another one, such as a library's public API, or the whole repo. When you do, say so and why in the PR description. If `folder` is null, the change has no folder yet: propose the project the decision governs.
- **For a quickfix ticket,** there's no default. Propose the project the decision governs, or the root project for a repo-wide decision.

## 4. Name it

The file is `<N>-<slug>.md`, and the ADR is referred to as `ADR-<N>-<slug>`.

- **The slug** is a few lowercase words, joined by hyphens, that summarize the decision, such as `idempotency-via-request-hash`.
- **It must differ from every slug** already named for `<N>`: each entry in `adrs`, in any `<devdocs>/adr/`, and each ADR for `<N>` already drafted in this branch. The filesystem only stops a clash within one directory, and one ticket's ADRs can land in several projects.

## 5. Start a branch

For `adp-design`, skip this step: the ADR goes in the design branch. Otherwise, follow [`branches.md`](branches.md), with the `commit` step 1 gives and the kind `adr-<slug>`, with the slug step 4 named.

## 6. Find the ADRs it supersedes

Use the ADR listing that [`reading.md`](reading.md#2-what-every-skill-reads)'s step gave in step 1, at the same `commit`, rather than running `adp list --adrs` again. It lists every ADR on the default branch, with its `status` and `superseded_by`. Read each `accepted` ADR whose title or project suggests it covers the same decision, at `commit`.

For each ADR that this decision replaces, edit it in the same branch. In its frontmatter, set `status: superseded` and `superseded_by: ADR-<N>-<slug>`. Change nothing else in it: an accepted ADR is frozen. Name each superseded ADR in the PR description. If none is superseded, say so to the developer.

## 7. Write it

Write the file from the template, with `status: accepted`. The PR is the proposal, and merging it is acceptance, so there's no `proposed` status.

```markdown
---
status: accepted            # accepted | superseded
superseded_by: null         # e.g. ADR-212-idempotency-via-request-hash
---
# <The decision, as a short imperative title>

## Context
<The forces at play: what made a decision necessary.>

## Decision
<What was decided.>

## Consequences
<What follows, good and bad, including what this makes harder.>

## Alternatives considered
<Optional. Only alternatives whose rejection isn't obvious, each with why it lost.>

## Revisit if
<Observable conditions that would justify reopening this decision or a rejected
alternative. Required; "nothing foreseeable" is allowed, but must be said.>
```

Each section can be a sentence or two. The value is in recording that a decision was made, why, and what would change it.

## 8. Drafting rules

- **Context holds only the forces** that made the decision necessary. It doesn't argue for the decision or against the alternatives. Each rejected design is described once, in full, in its own entry under Alternatives considered.
    - Not: "Retries could double-charge, and a lock table was considered but is slow, so we hash requests."
    - But: "A client retry after a timeout can reach the payment service twice." The lock table then goes under Alternatives considered, with why it lost.
- **Earlier drafts are alternatives, not versions.** A design the team considered while writing the ADR is an alternative, never an earlier version of the decision.
    - Not: "The service's earlier lock table…"
    - But: "A lock table, considered while this ADR was written…"
- **Self-contained.** An ADR is frozen once accepted, so it must read on its own, without the conversation that produced it.
    - Name a principle in words when you give it as a reason. Don't give only its number.
    - Refer to a section of a living document, such as a README or a guide, by its name, not its number, and don't restate its rule. For example: "see the README, Deployment".
    - Cite historical evidence by commit, such as "measured at `a1b2c3d`".
    - Never cite a temporary file, such as a session's plan, scratch notes or a local path.
- **Revisit if names conditions you could observe,** such as "p99 latency of the hash lookup exceeds 50 ms", not "if it stops working".

## 9. Open the PR

Only for a skill whose PR is the ADR's own, as the table at the top says. Commit the ADR, any superseded ADRs' edits, and the glossary terms the interview settled ([Terms and the glossaries](interviewing.md#2-terms-and-the-glossaries)). Then follow [`pull-requests.md`](pull-requests.md), with `--ticket <N>`. The PR's description:

- says what was decided, in a sentence or two;
- names any ADR it supersedes;
- explains the project: for a change ticket, only a project other than the change's own; for a quickfix ticket, whatever project step 3 proposed.
