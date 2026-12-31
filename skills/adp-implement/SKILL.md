---
name: adp-implement
description: Builds one slice ticket of an ADP change, with tests, from an implementation plan the developer approves, and opens its PR. Use it when someone wants to implement, build, start or work on a slice, or the next piece of a change whose design has merged. For a quickfix ticket, or an issue that isn't part of a change, use adp-quickfix.
license: MIT
compatibility: Requires adp CLI.
metadata:
  adp-version: "{{adp-version}}"
---

# adp-implement

Builds one slice ticket of a change, and nothing else. The skill writes to GitHub only through `adp implement --apply`, after the developer approves the implementation plan, and opens PRs only through `adp pr`. The apply run works the write plan out again from current state, and writes only if it still holds.

This skill requires the `adp` CLI at version **{{adp-version}}**.

## 1. Check the input

Run `adp implement <N> --json --skill-version {{adp-version}}` (`<N>` may have a leading `#`), following [Calling the CLI](references/cli.md#calling-the-cli).

- **An `error`:** follow [Errors](references/cli.md#errors).
- **`reports`:** give each report's message and hint, following [Reporting](references/cli.md#reporting), and stop. These are a change ticket, a quickfix ticket, an issue outside ADP, a Blocked slice ticket, and a closed issue. Findings may come with a report: give them too.
- **`findings`, with no `reports`:** report each finding with its hint, and stop.
- **`warnings`:** name each one, following [Reporting](references/cli.md#reporting), and ask the developer whether to continue. If they don't, stop. Nothing has changed.
- **No `writes` and no `warnings`:** the developer is already assigned. Continue: there is nothing to apply.

Keep the write plan's `writes`, `commit` and `change`, for the steps below.

## 2. Read

Follow [`references/reading.md`](references/reading.md), with the write plan's `commit`. Also read the change's spec and design: `git show <commit>:<change.spec>` and `git show <commit>:<change.design>`. Focus on the slice `change.slice.id` and on what it points to: its Acceptance rows, the spec sections and design sections it names, and the slices it's blocked by.

## 3. Build it

Follow [`references/building.md`](references/building.md), from the plan to the PR, with `<N>` and the write plan's `commit` and `writes`. This skill supplies the following.

### Gaps

- **In the spec, the design or a founding document.** Check each row of the slice's Acceptance against what the slice delivers. If the plan shows the slice is wrong, such as a row that needs a later slice, a slice too big for one session, a missing dependency or a new slice that's needed, or that the spec or a founding document doesn't hold for this work, propose the amendment as part of the plan. It's a spec or design amendment PR naming the change ticket (`adp pr --ticket <change.ticket>`), such as moving the row to that slice or naming the part this slice covers.
- **A decision.** If the plan shows a decision that passes the ADR tests and that the merged design doesn't cover, propose recording it with `adp-adr` on the change ticket, `change.ticket`, in its own PR. The developer runs `adp-adr`; this skill adds no write for it.

### The apply command

```bash
adp implement <N> --apply --assign --json --skill-version {{adp-version}}
```

### The tests

Tests at the design's test seams check the slice's Acceptance, and each spec Scenario row it covers that the spec checks by a test.

### The PR's description

It lists each row of the slice's Acceptance with its evidence: the test that checks it, by name; a check that was run, with its result; or "needs a human", and why. A row this PR doesn't meet, such as one a later PR for the slice covers, says so.

## 4. Remind

Remind the developer to run `adp-closeout` on the change ticket, `change.ticket`, once they believe the slice's work is complete.
