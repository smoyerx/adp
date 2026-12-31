---
name: adp-quickfix
description: "Carries an issue for small, single-ticket work to its pull request: after one approval of an implementation plan, it makes the issue a quickfix ticket, builds the work with tests, and opens the PR; with --adr, it records one decision with no code as an ADR instead. Use it when someone wants to take on, pick up, fix or build an existing issue that's small, make an issue a quickfix, build or resume a quickfix ticket, or record the decision an issue asks for. For work that has no issue yet, use adp-capture first. For an edit that's already made, use adp-pr."
license: MIT
compatibility: Requires adp CLI.
metadata:
  adp-version: "{{adp-version}}"
---

# adp-quickfix

Carries small work from its issue to its PR: one quickfix ticket, an implementation plan the developer approves, the build, and the PR that names the ticket. The skill takes an open issue outside ADP, whoever filed it, or resumes an open quickfix ticket. It never creates an issue. It writes to GitHub only through `adp quickfix --apply`, after the developer approves the plan, and opens PRs only through `adp pr`. The apply run works the write plan out again from current state, and writes only if it still holds.

**With `--adr`,** the work is one decision with no code: the skill takes the issue after one confirmation, then records the decision as an ADR named for the ticket, in one PR. Use `--adr` when you're asked for it, or to record a decision as a quickfix ADR.

This skill requires the `adp` CLI at version **{{adp-version}}**.

## 1. Check the input

The work starts from an issue: the number the developer gives, or the issue the conversation already names. Run `adp quickfix <N> --json --skill-version {{adp-version}}` (`<N>` may have a leading `#`), adding `--adr` when you're recording a decision, following [Calling the CLI](references/cli.md#calling-the-cli). With no issue, run it without `<N>`.

- **An `error`:** follow [Errors](references/cli.md#errors).
- **`reports`:** give each report's message and hint, following [Reporting](references/cli.md#reporting), and stop. These are an issue that is a change or slice ticket, a closed one, with `--adr`, a quickfix ticket that a PR already names, and no issue given. For `no-issue`, say that the work needs an issue, and that `adp-capture` writes one from the conversation. Don't draft one here.
- **`findings`, with no `writes`:** report each finding with its hint, and stop.
- **`findings`, with `writes`:** this happens only for an open issue outside ADP, such as one an open PR names. Report the findings, and continue.
- **`warnings`:** name each one, following [Reporting](references/cli.md#reporting), and ask the developer whether to continue. If they don't, stop. Nothing has changed.
- **No `writes`, no reports and no findings:** `<N>` is already the quickfix ticket, and the developer is already assigned or, with `--adr`, needn't be. Continue: there is nothing to apply.

Keep the write plan's `target`, `writes` and `commit`, and its `title` and `body`, for the steps below.

## 2. Check that the work fits the fast path

Follow [the `quickfix` interview](references/interviewing.md#quickfix) in `interviewing.md`. Ask only what you don't already know, in a short interview. To understand the issue, read its title and body from the write plan's `title` and `body`. Decide its kind and status only from the CLI's JSON: the CLI checks labels against change folders and PRs, and reports a disagreement as a finding that the label alone would hide.

- **Without `--adr`:** the work is one ticket's worth, with no decision that passes the ADR tests.
- **With `--adr`:** the work is exactly one decision, with no code. Work that has code as well as a decision belongs in the full flow.

**A quickfix ticket that looks like a decision.** Without `--adr`, if `target.kind` is `quickfix` and its text asks for one decision with no code, ask the developer whether they meant `--adr`, before you plan anything. If they did, start again from step 1 with `--adr`.

**If the work doesn't fit,** say why, and suggest the full flow, a change with a spec and a design. The developer decides. If they go that way, change nothing and stop:

- **An issue outside ADP:** `adp-spec <N>` takes it as it is.
- **A quickfix ticket:** run `adp-abandon` on it, then `adp-spec` on a new issue that mentions it, which `adp-capture` can write.

With `--adr`, go to step 6. Otherwise, continue.

## 3. Read

Follow [`references/reading.md`](references/reading.md), with the write plan's `commit`. The work's own source is the issue's `title` and `body`.

**For a quickfix ticket,** also work out what's left, from its text, the PRs in `target.status` (`open_prs` and `merged_prs`), and the current branch. If nothing is left, say so, say that `adp-closeout` on the ticket closes it once its PRs have merged, and stop.

## 4. Build it

Follow [`references/building.md`](references/building.md), from the plan to the PR, with `<N>` and the write plan's `commit` and `writes`. For a quickfix ticket, the plan covers only what's left. If the developer chose to continue an open PR's work, build on that PR's branch and push to it, rather than opening another PR for the same work. This skill supplies the following.

### Gaps

- **The work doesn't fit after all.** If planning turns up a decision that passes the ADR tests, or more than one ticket's worth of work, say why, suggest the full flow as step 2 does, for an issue outside ADP or a quickfix ticket, and stop. Show no plan to approve, and write nothing.
- **A founding document doesn't hold for this work.** Propose the amendment as part of the plan: a PR of its own naming the quickfix ticket (`adp pr --ticket <N>`), which carries the change to the founding document.

### The apply command

```bash
adp quickfix <N> --apply --adopt --assign --json --skill-version {{adp-version}}
```

Give `--adopt` exactly when the write plan's writes include adding adp:quickfix, and `--assign` exactly when they include the assignment. The issue's title and body stay as they are.

### The tests

Tests check the outcome the issue asks for. A quickfix that fixes a bug includes a test that reproduces the bug and fails without the fix.

## 5. Remind

Give the PR's number and URL. Remind the developer to run `adp-closeout` on the ticket once its work is merged and they believe it's complete: merging a PR doesn't close the ticket. Stop there: step 6 is only for `--adr`.

## 6. Record the ADR (only with `--adr`)

**Take the ticket.** Skip this when there are no writes. Otherwise follow [`references/writes.md`](references/writes.md): show the write, "add adp:quickfix to #N", and ask the developer to confirm it. Once they confirm, run:

```bash
adp quickfix <N> --adr --apply --adopt --json --skill-version {{adp-version}}
```

The issue's title and body stay as they are. On `write-plan-changed` or `write-failed`, follow [When the apply run doesn't write](references/writes.md#4-when-the-apply-run-doesnt-write).

**Record the decision.** Follow [`references/adr.md`](references/adr.md) in this session, with the ticket's number, `<N>`: it drafts the ADR in a branch of its own and opens its PR. The decision is the one the eligibility check settled, so the interview only fills the gaps. Where it says to stop, stop: the ticket stays, for the developer to continue or abandon.

Then give the PR's number and URL, and say that once it merges, `adp-closeout` on the ticket closes it.
