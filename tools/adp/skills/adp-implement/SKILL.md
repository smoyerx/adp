---
name: adp-implement
description: Builds one ADP ticket, a slice of a change or a quickfix, with tests, from an implementation plan the developer approves, and opens its PR. Use it when someone wants to implement, build, start or work on a slice ticket or a quickfix ticket, or to take an existing issue as a quickfix and build it.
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
- **No `writes` and no `warnings`:** the developer is already assigned. Continue, and skip the apply in step 4.

Keep the write plan's `writes` and `commit`, its `change`, and its `title` and `body`, for the steps below.

## 2. Read

Follow [`references/reading.md`](references/reading.md), with the write plan's `commit`. Also read:

- **For a slice ticket** (`change` isn't null): `git show <commit>:<change.spec>` and `git show <commit>:<change.design>`. Focus on the slice `change.slice.id` and on what it points to: its Acceptance rows, the spec sections and design sections it names, and the slices it's blocked by.
- **For a quickfix ticket, or an issue outside ADP:** the issue's title and body, from the write plan's `title` and `body`.

## 3. Plan the implementation

Work out the implementation plan, show it to the developer, and stop until they approve it. Write no code and run no apply before then: agents draft, and the developer decides before anything is built or written. If the harness has a plan mode, use it. Otherwise show the plan in the conversation and wait for the developer's answer. The plan says what the work builds, and where.

- **The writes.** The plan lists the write plan's writes in plain words: "assign you to #N", and also "add adp:quickfix to #N" for an issue outside ADP. Approving the plan confirms these writes. Don't add writes, and don't drop any.
- **Assumptions.** Where the slice's spec and design, or a quickfix's issue, don't say how something should work, the plan lists each assumption it makes, so the developer approves or corrects it with the plan. Where they say something the work can't follow, that's a gap, below, not an assumption.
- **Gaps in a slice's spec, design or founding documents.** Check each row of the slice's Acceptance against what the slice delivers. If the plan shows the slice is wrong, such as a row that needs a later slice, a slice too big for one session, a missing dependency or a new slice that's needed, or that the spec or a founding document doesn't hold for this work, propose the amendment as part of the plan. It's a spec or design amendment PR naming the change ticket, such as moving the row to that slice or naming the part this slice covers, and it carries any change to a founding document. The slice's PR never amends a founding document, so that each change to one is reviewed on its own, in a spec or design PR that names it.
- **A decision on a slice.** If the plan shows a decision that passes the ADR tests and that the merged design doesn't cover, propose recording it with `adp-adr` on the change ticket, `change.ticket`, in its own PR. The developer runs `adp-adr`; this skill adds no write for it.
- **Gaps on a quickfix ticket.** It has no spec or design. For a gap in a founding document, propose the amendment as part of the plan: a PR of its own naming the quickfix ticket, which carries the change to the founding document. The quickfix's implementation PR never amends a founding document. If the work now needs a decision worth an ADR, or a spec, propose the full flow instead: `adp-abandon` on the ticket, then `adp-spec`. Then stop.
- **An amendment that changes what the ticket builds.** Let the developer choose: build now, with the ticket's PR saying to merge the amendment first; or open the amendment, stop until it merges, and run `adp-implement` again.
- **An ADR that changes what the slice builds.** Let the developer choose the same way: build now, with the slice's PR saying to merge the ADR's PR first; or stop here, before the apply, and run `adp-implement` again once the ADR's PR merges.

If the developer asks for changes, revise the plan and ask again. If they decline, stop. Nothing has changed.

## 4. Apply

Once the plan is approved, the first step, before any code, is the apply run, following [`references/writes.md`](references/writes.md):

```bash
adp implement <N> --apply --assign --json --skill-version {{adp-version}}
```

Add `--label` exactly when the write plan's writes include adding adp:quickfix. Skip the apply when there are no writes.

- **`write-plan-changed`:** stop. Say which writes no longer hold, and why, from each entry's `reason`. Write no code. Start again from step 1, and work the implementation plan out again.
- **`write-failed`:** follow [writes.md](references/writes.md#4-when-the-apply-run-doesnt-write).

On exit 0, report each write made.

## 5. Build

Start the ticket's branch: follow [`references/branches.md`](references/branches.md), or the amendment's rule below when the plan includes one, with the write plan's `commit` and a kind that sums up the work in a word or two, such as `skill-version`. Then build on it, in whatever order suits the work. Change only what the approved plan covers. If you find something else worth changing, such as a nearby bug or code you'd refactor, leave it and tell the developer, who may file it as a quickfix. If the work turns out to need a change the plan doesn't cover, ask the developer before making it. When it's done, tests at the design's test seams check the slice's Acceptance, and each spec Scenario row it covers that the spec checks by a test. A quickfix that fixes a bug includes a test that reproduces the bug and fails without the fix.

If the plan includes an amendment, open it first, before the ticket's branch, as its own PR, following step 6. A spec or design amendment names the change ticket (`adp pr --ticket <change.ticket>`), and a quickfix's amendment names the quickfix ticket (`adp pr --ticket <N>`). Its description names each change to a founding document, and why. Its branch and the ticket's don't follow [Use the current branch, or start one](references/branches.md#1-use-the-current-branch-or-start-one):

- **Before the amendment,** note the current branch. If the working tree isn't clean, tell the developer what you found and ask what to do, and switch nothing until they answer.
- **The amendment** always starts a new branch at `commit`, `git switch -c <name> <commit>`, named following [Name a new branch](references/branches.md#2-name-a-new-branch), with the ticket the amendment names and the kind `spec` or `design`, or `founding` for a quickfix's amendment to a founding document.
- **The ticket's branch,** once the amendment's PR is open, is the branch you noted, `git switch <branch>`, if it was a branch other than the default branch. Otherwise start one at `commit`, named following [Name a new branch](references/branches.md#2-name-a-new-branch).

If the developer chose to wait for the amendment, stop once its PR is open: tell them to run `adp-implement` again once it merges, after `adp-tickets` if it adds a slice. Otherwise the ticket's PR says to merge the amendment first.

## 6. Open the PR

Follow [`references/pull-requests.md`](references/pull-requests.md): push the branch, then run `adp pr --ticket <N>`. If review splits the work, open more PRs the same way, each naming `#N`.

For a slice ticket, the PR's description lists each row of the slice's Acceptance with its evidence: the test that checks it, by name; a check that was run, with its result; or "needs a human", and why. A row this PR doesn't meet, such as one a later PR for the slice covers, says so.

## 7. Remind

Remind the developer to run `adp-closeout` once they believe the work is complete. For a slice ticket, that's on the change ticket, `change.ticket`. For a quickfix ticket, it's on the ticket itself.
