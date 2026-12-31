---
name: adp-implement
description: Builds one ADP ticket, a slice of a change or a quickfix, with tests, from an implementation plan the developer approves, and opens its PR. Use it when someone wants to implement, build, start or work on a slice ticket or a quickfix ticket, or to take an existing issue as a quickfix and build it.
license: MIT
compatibility: Requires adp CLI.
metadata:
  adp-version: "{{adp-version}}"
---

# adp-implement

Builds one ticket: a slice ticket of a change, or a quickfix ticket, or an open issue outside ADP that it takes as a quickfix. The skill writes to GitHub only through `adp implement --apply`, after the developer approves the implementation plan, and opens PRs only through `adp pr`. The apply run works the write plan out again from current state, and writes only if it still holds.

This skill requires the `adp` CLI at version **{{adp-version}}**.

## 1. Check the input

Run `adp implement <N> --json --skill-version {{adp-version}}` (`<N>` may have a leading `#`), following [Calling the CLI](references/cli.md#calling-the-cli).

- **An `error`:** follow [Errors](references/cli.md#errors).
- **`reports`:** give each report's message and hint, following [Reporting](references/cli.md#reporting), and stop. These are a change ticket, a Blocked slice ticket, and a closed issue.
- **`findings`, with no `writes`:** report each finding with its hint, and stop.
- **`findings`, with `writes`:** this happens only for an open issue outside ADP, such as one an open PR names. Report the findings, and continue.
- **`warnings`:** name each one, following [Reporting](references/cli.md#reporting), and ask the developer whether to continue. If they don't, stop. Nothing has changed.
- **No `writes` and no `warnings`:** the developer is already assigned. Continue: there is nothing to apply.

Keep the write plan's `writes` and `commit`, its `change`, and its `title` and `body`, for the steps below.

## 2. Read

Follow [`references/reading.md`](references/reading.md), with the write plan's `commit`. Also read:

- **For a slice ticket** (`change` isn't null): `git show <commit>:<change.spec>` and `git show <commit>:<change.design>`. Focus on the slice `change.slice.id` and on what it points to: its Acceptance rows, the spec sections and design sections it names, and the slices it's blocked by.
- **For a quickfix ticket, or an issue outside ADP:** the issue's title and body, from the write plan's `title` and `body`.

## 3. Build it

Follow [`references/building.md`](references/building.md), from the plan to the PR, with `<N>` and the write plan's `commit` and `writes`. This skill supplies the following.

### Gaps

- **In a slice's spec, design or founding documents.** Check each row of the slice's Acceptance against what the slice delivers. If the plan shows the slice is wrong, such as a row that needs a later slice, a slice too big for one session, a missing dependency or a new slice that's needed, or that the spec or a founding document doesn't hold for this work, propose the amendment as part of the plan. It's a spec or design amendment PR naming the change ticket (`adp pr --ticket <change.ticket>`), such as moving the row to that slice or naming the part this slice covers.
- **A decision on a slice.** If the plan shows a decision that passes the ADR tests and that the merged design doesn't cover, propose recording it with `adp-adr` on the change ticket, `change.ticket`, in its own PR. The developer runs `adp-adr`; this skill adds no write for it.
- **On a quickfix ticket.** It has no spec or design. For a gap in a founding document, propose the amendment as part of the plan: a PR of its own naming the quickfix ticket (`adp pr --ticket <N>`). If the work now needs a decision worth an ADR, or a spec, propose the full flow instead: `adp-abandon` on the ticket, then `adp-spec`. Then stop.

### The apply command

```bash
adp implement <N> --apply --assign --json --skill-version {{adp-version}}
```

Add `--label` exactly when the write plan's writes include adding adp:quickfix.

### The tests

For a slice, tests at the design's test seams check the slice's Acceptance, and each spec Scenario row it covers that the spec checks by a test. A quickfix that fixes a bug includes a test that reproduces the bug and fails without the fix.

### The PR's description

For a slice ticket, it lists each row of the slice's Acceptance with its evidence: the test that checks it, by name; a check that was run, with its result; or "needs a human", and why. A row this PR doesn't meet, such as one a later PR for the slice covers, says so.

## 4. Remind

Remind the developer to run `adp-closeout` once they believe the work is complete. For a slice ticket, that's on the change ticket, `change.ticket`. For a quickfix ticket, it's on the ticket itself.
