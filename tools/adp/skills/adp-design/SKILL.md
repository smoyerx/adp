---
name: adp-design
description: "Writes the design of an ADP change whose spec has merged. It checks the change ticket through the adp CLI, reads the merged spec, interviews on the technical approach, and records each decision that passes the ADR tests as an ADR as it's made. Then it writes design.md, with its slices, in the change folder, and opens the design PR through adp pr and checks it with adp check. Use it when someone wants to design a change, write or draft a design, plan a change's technical approach, or break a change into slices. Also use it when someone asks to change a design that has merged: it says how to amend it."
metadata:
  adp-version: "{{adp-version}}"
---

# adp-design

Writes a change's `design.md`, the *how*, with its slices, and an ADR for each decision that deserves one, in one PR naming the change ticket. It takes an open change ticket that is Designing: its spec has merged, and it has no design yet. The skill never writes to the tracker. It opens the PR only through `adp pr`.

This skill requires the `adp` CLI at version **{{adp-version}}**.

## 1. Check the version

Follow [Version check](references/cli.md#version-check) with version {{adp-version}}. On a mismatch, stop there.

## 2. Check the change ticket

Run `adp design <N> --json` (`<N>` may have a leading `#`), following [Calling the CLI](references/cli.md#calling-the-cli). Read [`references/adp-json/common.yaml`](references/adp-json/common.yaml) and [`references/adp-json/design.yaml`](references/adp-json/design.yaml), the `"design <N>"` entry.

- **An `error`:** follow [Errors](references/cli.md#errors).
- **`reports`:** give each report's message and hint, following [Reporting](references/cli.md#reporting), and stop. Nothing has changed. These are:
    - a change whose design has merged (`design-merged`), which is how a merged design is amended: by a normal PR opened with `adp pr --ticket <N>`, not by this skill;
    - a change that is still Specifying (`design-not-specified`);
    - a slice ticket (`slice-ticket`);
    - a quickfix ticket or an issue outside ADP (`design-takes-change`);
    - a closed issue (`closed-ticket`).
- **A null `folder` and no report:** the input isn't taken. Report each finding with its hint, and stop.
- **`warnings`:** name each one, with its message and its `prs`, and ask the developer whether to continue. An open PR may be an earlier design PR for this change. If they don't continue, stop. Nothing has changed.
- **Otherwise, continue.** Keep `commit`, `folder` and `spec`.

## 3. Read

Read only at `commit` (`git show <commit>:<path>`), never from the working tree, which may hold other work.

- **The spec:** `git show <commit>:<spec>`. The design must deliver what it specifies, and its acceptance criteria.
- **The glossaries:** the root `docs/glossary.md`, and `<docs>/glossary.md` for the change's scope, where `<docs>` is `folder` without its last two parts, `changes/<name>/`.
- **The ADRs:** `adp list --adrs --json` lists them. Read those that cover the code the change touches.
- **`CLAUDE.md` and `AGENTS.md`** files that cover that code, and the code itself, enough to answer what the codebase can.

## 4. Start a branch

Start a branch of your own at `commit`, such as `git switch -c <N>-design <commit>`. If the working tree has changes, tell the developer and ask before switching branches. Every ADR, `design.md` and any glossary or spec change go in this branch.

## 5. Interview

Follow [`references/interviewing.md`](references/interviewing.md), its sections 1–4 and its `design` section: the approach, the alternatives, the seams to test at, what each slice delivers, and what blocks what. Ask only what the spec, the codebase and the conversation don't answer.

**Record each decision as it's made.** When a decision passes the ADR tests, follow [`references/adr.md`](references/adr.md) with `<N>` right away, then carry on with the interview. Its step 1 checks the ticket again. The ADR and any edits to the ADRs it supersedes stay in this branch, and go in the design PR. Keep a list of the ADRs you write, with any each one supersedes, for the PR description.

## 6. Write `design.md`

Write `<folder>design.md`, in that folder and nowhere else. It's the *how*, for engineers, with no frontmatter, in three sections:

- **Design:** the implementation decisions: the modules touched, the interfaces, and any schema and API changes. Name each ADR from step 5 where its decision applies, such as `ADR-<N>-<slug>`.
- **Test seams:** where the change is tested, preferring existing seams and the highest seam possible; ideally one.
- **Slices:** follow [`references/slicing.md`](references/slicing.md), its sections 1–3. The slice format is exact: the CLI parses it.

In the same branch:

- **Glossary terms** the interview settled, following `interviewing.md` section 2.
- **An amendment to `spec.md`,** if the interview showed the spec is wrong or incomplete. Change only what the design needs, and say so in the PR description.

## 7. Open the PR

Commit everything. Follow [`references/pull-requests.md`](references/pull-requests.md), with `--ticket <N>`. The description:

- summarizes the approach and the slices;
- names each ADR, any ADR it supersedes, and any ADR whose scope isn't the change's, with why;
- names any amendment to `spec.md`, and why.

## 8. Check the PR

Follow `slicing.md` section 4: run `adp check <PR> --json`. On a failure, fix the slices or whatever else it names, commit, push, and run it again until it passes. Never open the PR another way.

## 9. Hand off

Give the PR's number and URL. Then say:

- The design, its slices and its ADRs are approved when the PR merges.
- Once it merges, the change is Needs tickets, and its next step is `adp-tickets` on the change ticket.
- To change the design after it merges, open a normal PR naming the change ticket, with `adp pr --ticket <N>`. Once it merges, run `adp-tickets` again for any slice it adds.
