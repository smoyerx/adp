---
name: adp-abandon
description: Closes ADP work that won't be finished. Given a change ticket, a slice ticket or a quickfix ticket, it shows what merged (which stays), the ADRs (which stay accepted) and the consequences, asks for one confirmation, then closes the tickets as not planned in one run of the adp CLI. It stops if an open PR still names the work. Use it when someone wants to abandon, drop, cancel or give up on a change, one slice of a change, or a quickfix, or to move a quickfix to the full flow.
metadata:
  adp-version: "{{adp-version}}"
---

# adp-abandon

Closes work that won't be finished, as *not planned*: a whole change, one slice ticket while its change continues, or a quickfix ticket. It's `adp-closeout`'s counterpart, kept separate so that no routine closeout ever closes work as not planned. It never reverts anything: what merged stays merged, and the change folder and ADRs stay. It never closes a PR, and creates none. The skill writes to GitHub only through `adp abandon --apply`, after the developer confirms.

This skill requires the `adp` CLI at version **{{adp-version}}**.

## 1. Check the version

Follow [Version check](references/cli.md#version-check) with version {{adp-version}}. On a mismatch, stop there.

## 2. Check the input

Run `adp abandon <N> --json` (`<N>` may have a leading `#`), following [Calling the CLI](references/cli.md#calling-the-cli). Read [`references/adp-json/common.yaml`](references/adp-json/common.yaml) and [`references/adp-json/abandon.yaml`](references/adp-json/abandon.yaml), the `"abandon <N>"` entry.

- **An `error`:** follow [Errors](references/cli.md#errors).
- **`stops`:** an open PR still names the work. List each stop: its `issue`, its `prs`, its `message` and its `hint`. Also report any `findings`, with their hints. Ask nothing, and stop. Nothing has changed.
- **No `writes`, and no `stops`:** give each report's message and hint, or each finding with its hint, following [Reporting](references/cli.md#reporting), and stop. These are a closed ticket, an issue outside ADP, and an issue whose kind a finding leaves unsure, such as a sub-issue of the change that isn't a slice ticket.
- **`writes`:** continue. `adp abandon` decides from kinds and PRs, not status, so `findings` may come with writes. Keep them for step 3. They don't stop it.

## 3. Show the whole plan, and confirm once

Follow [`references/writes.md`](references/writes.md). Show the developer everything below, then ask **one** question: whether to close all of it. There's no deselection. To drop less, run the skill on fewer tickets, such as one slice ticket.

- **The closes:** each `close` write in plain words, such as "close #12 as not planned". For a change, also "close change ticket #10 as not planned".
- **What merged, which stays:** for each `merged` entry, its `issue`, its `state` and its `prs`, or "none". Merged work is never reverted. To remove merged code, file a quickfix that reverts it, so the removal is a PR a person reviews.
- **The ADRs, which stay `accepted`:** each entry of `adrs`, by `name`. Any that no longer holds without this work is superseded by a new ADR (`quickfix --adr`). The list is a warning, not a record: a pre-ADP ADR with the same leading number can appear in it.
- **The warnings,** for a slice ticket, each with its `message`:
    - `unblocks-dependents`: a slice that this one blocks will look unblocked once it closes, though its prerequisite never landed.
    - `spec-may-overpromise`: the spec and design may now promise more than will be delivered. A normal PR can amend them.
- **The findings,** each with its hint. They don't stop the closes. Change nothing about them.
- **The closing comment,** for a change: the `comment` write's `body`, which will be posted on the change ticket.

If the developer declines, say: "Nothing was changed. Re-run whenever ready." Then stop.

## 4. Apply

Run one apply, naming every issue the write plan closes, which is every `close` write's `issue`, the change ticket included:

```bash
adp abandon <N> --apply --close <N>[,<N>…] --json
```

On `write-plan-changed` or `write-failed`, follow [writes.md](references/writes.md#4-when-the-apply-run-doesnt-write). If `write-failed` shows the change ticket closed but the `comment` write not made, give the comment's `body` so the developer can post it by hand. When the write plan is run again, start over from step 2.

On exit 0, report each write made: each ticket closed as not planned and, for a change, its closing comment.

## 5. Report

- **A slice ticket:** the change continues. Abandoning a slice never closes the change ticket: `adp-closeout`, or a later `adp-abandon` of the change, does. If the spec or design now promises more than will be delivered, amend it by a normal PR.
- **Moving a quickfix to the full flow:** start `adp-spec` next, with no issue, and mention the abandoned ticket in the new change ticket's body. A closed ticket stays closed, so `adp-spec` never takes it.
