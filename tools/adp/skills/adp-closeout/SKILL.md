---
name: adp-closeout
description: Closes finished ADP work. Given a change ticket or a quickfix ticket, it lists the tickets that are Ready to close, with the PRs that name each, has the developer deselect any whose work isn't complete, confirms the change's acceptance criteria before closing the change, then closes everything confirmed in one run of the adp CLI. Use it when someone wants to close out, finish or wrap up a change, a quickfix or the slices of a change, or asks to close tickets whose PRs have merged.
metadata:
  adp-version: "{{adp-version}}"
---

# adp-closeout

Closes finished work: the slice tickets of a change, then the change itself once nothing is left, or a quickfix ticket. Nothing in ADP closes a ticket when a PR merges, because no PR can know it's the last one. Closing is this deliberate, re-runnable step instead. The skill writes to GitHub only through `adp closeout --apply`, after the developer confirms.

This skill requires the `adp` CLI at version **{{adp-version}}**.

## 1. Check the version

Follow [Version check](references/cli.md#version-check) with version {{adp-version}}. On a mismatch, stop there.

## 2. Check the input

It takes a change ticket or a quickfix ticket, never a slice ticket. Run `adp closeout <N> --json` (`<N>` may have a leading `#`), following [Calling the CLI](references/cli.md#calling-the-cli). Read [`references/adp-json/common.yaml`](references/adp-json/common.yaml) and [`references/adp-json/closeout.yaml`](references/adp-json/closeout.yaml), the `"closeout <N>"` entry.

- **An `error`:** follow [Errors](references/cli.md#errors).
- **`findings`:** report each finding with its hint, following [Reporting](references/cli.md#reporting). A finding anywhere in a change or quickfix stops `closeout` closing anything in it, so the write plan has no writes. Stop.
- **No `writes`:** give each report's message and hint, following [Reporting](references/cli.md#reporting), and stop. Among these are a slice ticket (re-run on its change ticket), a closed ticket, a change in which nothing is Ready to close yet, and a change in which nothing was delivered, which belongs to `adp-abandon` instead.
- **`writes`:** continue. Keep the reports for step 6.

## 3. Confirm which tickets are complete

Ready to close means a PR that names the ticket has merged and none is open. It doesn't mean the work is done: between one PR merging and the next one opening, an unfinished ticket looks exactly like a finished one.

List each slice or quickfix ticket the write plan closes (each `close` write whose `change` is false) with its `merged_prs`. Ask the developer once which of them, if any, aren't complete. They can deselect any. Nothing is written yet.

## 4. Confirm the acceptance criteria

Ask this only when the write plan closes the change ticket (a `close` write whose `change` is true) and the developer deselected nothing. A deselected ticket stays open, so the change isn't Ready to close, and its close and comment are left out.

Slices can each pass and still leave a gap between them, so the change as a whole is checked against the spec's acceptance criteria:

- **`acceptance_criteria.found` is true:** show its `text`, from `acceptance_criteria.path` at the write plan's `commit`.
- **It's false:** say that the spec has no Acceptance criteria section, and that the change will be checked against the spec as a whole. Name `acceptance_criteria.path` and the `commit`, so the developer can read it, such as with `git show <commit>:<path>`.

Show the closing comment, the `comment` write's `body`, which will be posted on the change ticket. Ask whether the change meets the criteria. If it doesn't, the change ticket stays open. Keep the developer's answer for step 6.

## 5. Apply

Follow [`references/writes.md`](references/writes.md). Run one apply with what was confirmed:

```bash
adp closeout <N> --apply --close <N>[,<N>…] [--close-change] --json
```

- `--close` lists the slice or quickfix tickets that weren't deselected. Leave it out if every one was deselected.
- Add `--close-change` only if the developer confirmed the acceptance criteria in step 4.
- If nothing is left to write, skip the apply.

On `write-plan-changed` or `write-failed`, follow [writes.md](references/writes.md#4-when-the-apply-run-doesnt-write). If `write-failed` shows the change ticket closed but the `comment` write not made, give the comment's `body` so the developer can post it by hand. On a write plan that is run again, start over from step 2.

On exit 0, report each write made: each ticket closed as completed and, for a change, its closing comment.

## 6. Report

End by reporting everything still open, each with its next step:

- **Each report from step 2,** with its message and hint.
- **A ticket the developer deselected:** "Open the remaining PRs, then re-run; or drop the rest (`abandon` on the ticket)."
- **Acceptance criteria not met:** "Add a slice for the gap in a design amendment PR, run `tickets`, implement it, then re-run. Or, if the criteria asked for more than the change should deliver, amend them in `spec.md` by a normal PR, then re-run."
- **The developer says nothing of the change remains:** "Run `abandon` on the change ticket."

Re-running `adp-closeout` is always safe: it decides from current state, and closes only what is still Ready to close.
