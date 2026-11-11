---
name: adp-quickfix
description: Starts small, single-ticket work on ADP's fast path. It checks that the work is one ticket's worth with no decision that deserves an ADR, then, after the developer confirms, creates a quickfix ticket or adopts an existing issue by labeling it adp:quickfix, through the adp CLI. Use it when someone wants to file or track a small fix, chore or improvement as a quickfix, or to turn an existing issue into one.
metadata:
  adp-version: "{{adp-version}}"
---

# adp-quickfix

Puts small work on the fast path: one quickfix ticket, its PRs, then `adp-closeout`. The skill creates a ticket labeled `adp:quickfix`, or adopts an open issue outside ADP by adding the label. It writes to GitHub only through `adp quickfix --apply`, and only after the developer confirms the write.

This skill requires the `adp` CLI at version **{{adp-version}}**.

## 1. Check the version

Follow [Version check](references/cli.md#version-check) with version {{adp-version}}. On a mismatch, stop there.

## 2. Refuse `--adr`

If you're asked for `--adr`, or to record a decision as a quickfix ADR, say: "`adp-quickfix --adr` isn't available yet. It arrives with the `adr` skill." Change nothing, run nothing else, and stop.

## 3. Check the input

Run `adp quickfix --json` for new work, or `adp quickfix <N> --json` for an existing issue (`<N>` may have a leading `#`), following [Calling the CLI](references/cli.md#calling-the-cli). Read [`references/adp-json/common.yaml`](references/adp-json/common.yaml) and [`references/adp-json/quickfix.yaml`](references/adp-json/quickfix.yaml), the `"quickfix [<N>]"` entry.

- **An `error`:** follow [Errors](references/cli.md#errors).
- **`findings`, with no `writes`:** report each finding with its hint, following [Reporting](references/cli.md#reporting), and stop.
- **`reports`:** give each report's message and hint, and stop. These are an issue that is already an ADP ticket, or a closed one.
- **No `writes`, no reports and no findings:** the issue is already an open quickfix ticket with a status. There's nothing to create or adopt. Say so, with its status, and go to step 6.
- **One write:** continue. If the write plan also has findings about the issue, such as an open PR that names it, report them too. Adopting the issue is still the write.

## 4. Check that the work fits the fast path

Ask only what you don't already know, in a short interview. To understand an existing issue, you may read its title and body (`gh issue view <N>`). Decide its kind and status only from the CLI's JSON.

- **One ticket's worth?** Small work that one quickfix ticket can track, done in one PR or a few. It has no spec, no design and no slices.
- **No ADR-worthy decision?** Check the work against the ADR tests: would any decision in it be hard to reverse, surprising without context, and the result of a real trade-off? These tests are guidance, never a gate.

If the work doesn't fit, say why, and suggest the full flow, a change with a spec and a design. The developer decides. Until the `spec` skill exists, the full flow starts by hand. If they go that way, change nothing and stop.

## 5. Confirm and apply

Follow [`references/writes.md`](references/writes.md).

- **Creating a ticket:** draft a short title that stands on its own, and a body that describes the work. Show both, with the write, and ask the developer to confirm them or edit them. Once they confirm, run:

    ```bash
    adp quickfix --apply --create --title "<title>" --body-file - --json <<'EOF'
    <body>
    EOF
    ```

- **Adopting #N:** show the write, "add adp:quickfix to #N", and ask the developer to confirm it. Once they confirm, run `adp quickfix <N> --apply --adopt --json`. The issue's title and body stay as they are.

On `write-plan-changed` or `write-failed`, follow [writes.md](references/writes.md#4-when-the-apply-run-doesnt-write). On a write plan that is run again, start over from step 3.

## 6. Hand off

Give the quickfix ticket's number. Then say:

- Implementation is ad hoc, or through `adp-implement` on the ticket, in whatever PRs it takes. Each PR names the ticket in its `ADP-Ticket:` line, and has no closing-keyword phrase.
- `adp-closeout` on the ticket closes it once its work is merged.
