---
name: adp-tickets
description: "Files the slice tickets of an ADP change whose design has merged. It checks the change ticket through the adp CLI, shows every ticket it would create, each with its title, body and blocked-by dependencies, and the slices that already have tickets, asks for one confirmation, then creates them as sub-issues of the change ticket in one run of the adp CLI. Use it when someone wants to create, file or generate a change's slice tickets, turn a merged design into tickets, or bring the tickets in line after a design amendment adds a slice."
metadata:
  adp-version: "{{adp-version}}"
---

# adp-tickets

Creates a change's slice tickets from its merged `design.md`: one for each slice that isn't dropped and has no ticket yet, each a sub-issue of the change ticket, with a native blocked-by dependency for each of its blockers that isn't dropped. It never edits or closes an existing ticket. The skill writes to GitHub only through `adp tickets --apply`, after the developer confirms the whole write plan.

This skill requires the `adp` CLI at version **{{adp-version}}**.

## 1. Check the version

Follow [Version check](references/cli.md#version-check) with version {{adp-version}}. On a mismatch, stop there.

## 2. Check the change ticket

Run `adp tickets <N> --json` (`<N>` may have a leading `#`), following [Calling the CLI](references/cli.md#calling-the-cli). Read [`references/adp-json/common.yaml`](references/adp-json/common.yaml) and [`references/adp-json/tickets.yaml`](references/adp-json/tickets.yaml), the `"tickets <N>"` entry.

- **An `error`:** follow [Errors](references/cli.md#errors).
- **`reports`:** give each report's message and hint, following [Reporting](references/cli.md#reporting), and stop. Nothing has changed. These are:
    - every slice already has a ticket (`every-slice-has-ticket`); also list `existing` and `dropped`;
    - a change that is Specifying or Designing (`tickets-not-designed`);
    - a closed change ticket (`tickets-closed-change`), or another closed issue (`closed-ticket`);
    - a slice ticket (`slice-ticket`);
    - a quickfix ticket or an issue outside ADP (`tickets-takes-change`).
- **`findings`, with no `writes`:** report each finding with its hint, and stop. A finding anywhere in the change stops `tickets` creating anything in it.
- **`warnings`:** name each one with its message, and ask the developer whether to continue. `plain-design-links` means each new ticket's design link goes to `design.md` with no anchor, and still names the slice; the message says why. If they don't continue, stop. Nothing has changed.
- **Otherwise, continue** with the write plan.

## 3. Confirm

Follow [`references/writes.md`](references/writes.md). Show the whole write plan:

- **Each ticket to create,** in the write plan's order, by its `slice`: its `title`, its `body` exactly as the write plan gives it, and that it's a sub-issue of `parent`.
- **Its blocked-by dependencies:** the `block` writes straight after its create. Name each blocker by its slice, `blocker_slice`, with its ticket's number, `blocker`, when it already exists, or as the ticket created earlier in this run when `blocker` is null.
- **The slices that already have tickets** (`existing`, each with its `ticket`), which stay as they are, and the dropped slices (`dropped`), which get no ticket.

Ask for one confirmation of the whole write plan. The developer can't deselect a ticket here. To leave a slice out, it's marked `Dropped:` in a design amendment PR first. If they decline, stop. Nothing has changed.

## 4. Apply

Once the developer confirms, run the apply with every slice the write plan creates a ticket for, comma-separated:

```bash
adp tickets <N> --apply --create S<n>[,S<n>…] --json
```

The blocked-by dependencies aren't named: they follow from the slices.

- **Exit 0:** report each write made: each new ticket's number with its slice, and each blocked-by dependency.
- **`write-plan-changed`:** follow [writes.md](references/writes.md#4-when-the-apply-run-doesnt-write). Nothing was written. Start again from step 2.
- **`write-failed`:** follow [writes.md](references/writes.md#4-when-the-apply-run-doesnt-write). For each entry with `by_hand` true, tell the developer to add that dependency by hand: `issue` is blocked by `blocker`, such as with `gh issue edit <issue> --add-blocked-by <blocker>`. Running the write plan again creates only the tickets still missing, with their dependencies, so offer to start again from step 2.

## 5. Hand off

List the change's slice tickets with their numbers. Say that each slice is built with `adp-implement` on its ticket, starting with one that is Ready to start (`adp-list` on the change ticket shows which).
