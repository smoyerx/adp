---
name: adp-implement
description: Builds one ADP ticket, a slice of a change or a quickfix, from an approved implementation plan. It checks the ticket through the adp CLI, reads the spec and design at the default branch's commit, plans the work for the developer to approve, assigns the developer, builds test-first, and opens the PR through adp pr. Use it when someone wants to implement, start or work on a slice ticket or a quickfix ticket, or to take an existing issue as a quickfix and build it.
metadata:
  adp-version: "{{adp-version}}"
---

# adp-implement

Builds one ticket: a slice ticket of a change, or a quickfix ticket, or an open issue outside ADP that it takes as a quickfix. The skill writes to GitHub only through `adp implement --apply`, after the developer approves the implementation plan, and opens PRs only through `adp pr`.

This skill requires the `adp` CLI at version **{{adp-version}}**.

## 1. Check the input

Run `adp implement <N> --json --skill-version {{adp-version}}` (`<N>` may have a leading `#`), following [Calling the CLI](references/cli.md#calling-the-cli).

- **An `error`:** follow [Errors](references/cli.md#errors).
- **`reports`:** give each report's message and hint, following [Reporting](references/cli.md#reporting), and stop. These are a change ticket, a Blocked slice ticket, and a closed issue.
- **`findings`, with no `writes`:** report each finding with its hint, and stop.
- **`findings`, with `writes`:** this happens only for an open issue outside ADP, such as one an open PR names. Report the findings, and continue.
- **`warnings`:** name each one, following [Reporting](references/cli.md#reporting), and ask the developer whether to continue. If they don't, stop. Nothing has changed.
- **No `writes` and no `warnings`:** the developer is already assigned. Continue, and skip the apply in step 4.

Keep the write plan's `writes` and `commit`, and its `change`, for the steps below.

## 2. Read

Read only from the write plan's `commit`, never from the working tree, which may hold other work.

- **A slice ticket** (`change` isn't null): read `git show <commit>:<change.spec>` and `git show <commit>:<change.design>`. Focus on the slice `change.slice.id` and on what it points to: its Acceptance rows, the spec sections and design sections it names, and the slices it's blocked by. If `git show` can't find the commit, run `git fetch` and try again.
- **A quickfix ticket, or an issue outside ADP:** read the issue's title and body with `gh issue view <N>`.
- **Any ticket:** read the glossaries, the ADRs (in `docs/adr/` directories), and the `CLAUDE.md` or `AGENTS.md` files that cover the code the work touches, at the same commit.

## 3. Plan the implementation

Work out the implementation plan, show it to the developer, and stop until they approve it. Write no code and run no apply before then. If the harness has a plan mode, use it. Otherwise show the plan in the conversation and wait for the developer's answer. The plan says what the work builds, where, and in what order, test-first at the design's seams.

- **The writes.** The plan lists the write plan's writes in plain words: "assign you to #N", and also "add adp:quickfix to #N" for an issue outside ADP. Approving the plan confirms these writes. Don't add writes, and don't drop any.
- **Gaps in a slice's spec, design or founding documents.** Check each row of the slice's Acceptance against what the slice delivers. If the plan shows the slice is wrong, such as a row that needs a later slice, a slice too big for one session, a missing dependency or a new slice that's needed, or that the spec or a founding document doesn't hold for this work, propose the amendment as part of the plan. It's a spec or design amendment PR naming the change ticket, such as moving the row to that slice or naming the part this slice covers, and it carries any change to a founding document. The slice's PR never amends a founding document.
- **Gaps on a quickfix ticket.** It has no spec or design. For a gap in a founding document, propose a quickfix of its own, which the developer starts with `adp-quickfix`; this skill adds no write for it. If the work now needs a decision worth an ADR, or a spec, propose the full flow instead: `adp-abandon` on the ticket, then `adp-spec`. Then stop.
- **An amendment that changes what the slice builds.** Let the developer choose: build now, with the slice's PR saying to merge the amendment first; or open the amendment, stop until it merges, and run `adp-implement` again.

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

Start the ticket's branch: follow [`references/branches.md`](references/branches.md), with the write plan's `commit` and a kind that sums up the work in a word or two, such as `skill-version`. Then build on it, test-first, at the design's seams. Run each new test and see it fail before writing the code that makes it pass.

If the plan includes a spec or design amendment, open it first, before the ticket's branch, as its own PR that names the change ticket (`adp pr --ticket <change.ticket>`, following step 6). Its branch follows `branches.md` too, with `<change.ticket>` and the kind `spec` or `design`. Its description names each change to a founding document, and why. If the developer chose to wait for it, stop here: tell them to run `adp-implement` again once it merges, after `adp-tickets` if it adds a slice. Otherwise the slice's PR says to merge the amendment first.

## 6. Open the PR

Follow [`references/pull-requests.md`](references/pull-requests.md): push the branch, then run `adp pr --ticket <N>`. If review splits the work, open more PRs the same way, each naming `#N`.

On `pr-refused`, fix each reason and run `adp pr` again. Never open the PR another way.

## 7. Remind

Remind the developer to run `adp-closeout` once they believe the work is complete. For a slice ticket, that's on the change ticket, `change.ticket`. For a quickfix ticket, it's on the ticket itself.
