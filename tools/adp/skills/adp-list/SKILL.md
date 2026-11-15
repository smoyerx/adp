---
name: adp-list
description: Shows ADP status from the adp CLI, read-only. Gives the open work (change and quickfix tickets with their statuses, and everything that needs attention), one issue's kind and status with its evidence, the open changes with their folders, or the ADRs. Use it when someone asks what's in progress, the status of a ticket or change, which slice tickets are ready to start or close, what needs attention, or which ADRs exist.
metadata:
  adp-version: "{{adp-version}}"
---

# adp-list

Answers ADP status questions with `adp list`, and presents the answer. Read-only: it never writes to GitHub, never edits a file, and never runs a command that does.

This skill requires the `adp` CLI at version **{{adp-version}}**.

## 1. Check the version

Follow [Version check](references/cli.md#version-check) with version {{adp-version}}. On a mismatch, stop there.

## 2. Pick the form

| Asked about | Run |
|---|---|
| The open work, or what needs attention | `adp list --json` |
| One issue, ticket or change, by number | `adp list <N> --json` |
| Only the current changes, and where their folders are | `adp list --changes --json` |
| ADRs, all or in one scope | `adp list --adrs [<scope>] --json` (`.` is the root `docs/adr/`) |

A request that names no number and isn't about ADRs gets the overview. `<N>` may have a leading `#`.

## 3. Run it and read the answer

Run the form, following [Calling the CLI](references/cli.md#calling-the-cli). Before presenting the answer, read [`references/adp-json/common.yaml`](references/adp-json/common.yaml) and [`references/adp-json/list.yaml`](references/adp-json/list.yaml), the entry for the form you ran. Look up terms in [`references/glossary.md`](references/glossary.md). On an `error`, follow [Errors](references/cli.md#errors).

## 4. Present it

Present the CLI's answer as it gives it, following [Reporting](references/cli.md#reporting). Don't add statuses, findings or fixes of your own.

- **`adp list <N>`:** the issue's kind and state, its status with the evidence (blockers, open and merged PRs), and the findings. For a change ticket, also its change folder, each slice (id, title, ticket, status, or dropped with its reason) and its ADRs. For a slice ticket, also its change and the change's status. For a quickfix ticket, also its ADRs. If `status` is null, say why: the issue is outside ADP, it has no kind, or a finding takes the status away, which the findings show.
- **`adp list`:** each open change ticket with its folder, status and slices; each open quickfix ticket with its status; then every finding.
- **`adp list --changes`:** each open change ticket with its folder, and its status or, in place of one, its findings.
- **`adp list --adrs`:** each ADR's name, path, scope, `status` and `superseded_by`.

Give every finding with its hint. Keep a long answer scannable, such as one line per slice or ticket.
