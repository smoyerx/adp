---
name: adp-list
description: "Shows ADP status, read-only: the open work and what needs attention, one issue's kind and status with its evidence, the open changes with their folders, or the ADRs. Use it when someone asks what's in progress, where a ticket or change stands, what's ready to start or close, what needs attention, or which ADRs exist, even when gh issue list looks enough."
license: MIT
compatibility: Requires adp CLI.
metadata:
  adp-version: "{{adp-version}}"
---

# adp-list

Answers ADP status questions with `adp list`, and presents the answer. Read-only: it never writes to GitHub, never edits a file, and never runs a command that does.

This skill requires the `adp` CLI at version **{{adp-version}}**.

## 1. Pick the form

| Asked about | Run |
|---|---|
| The open work, or what needs attention | `adp list --json --skill-version {{adp-version}}` |
| One issue, ticket or change, by number | `adp list <N> --json --skill-version {{adp-version}}` |
| Only the current changes, and where their folders are | `adp list --changes --json --skill-version {{adp-version}}` |
| ADRs, all or in one project | `adp list --adrs [<project-path>] --json --skill-version {{adp-version}}` (the path is relative to the repository root; `.` is the root project) |

A request that names no number and isn't about ADRs gets the overview. `<N>` may have a leading `#`.

## 2. Run it and read the answer

Run the form, following [Calling the CLI](references/cli.md#calling-the-cli). On an `error`, follow [Errors](references/cli.md#errors).

## 3. Present it

Present the CLI's answer as it gives it, following [Reporting](references/cli.md#reporting). Don't add statuses, findings or fixes of your own: the CLI is the one place ADP status is worked out, and the other skills act on its answer, so a status of your own could disagree with what they do.

- **`adp list <N>`:** the issue's title, kind and state, its status with the evidence (blockers, open and merged PRs), and the findings. For a change ticket, also its change folder, each slice (id, title, ticket, status, or dropped with its reason) and its ADRs. For a slice ticket, also its change and the change's status. For a quickfix ticket, also its ADRs. If `status` is null, say why: the issue is outside ADP, it has no kind, or a finding takes the status away, which the findings show.
- **`adp list`:** each open change ticket with its title, folder, status and slices; each open quickfix ticket with its title and status; then every finding.
- **`adp list --changes`:** each open change ticket with its title, folder and its status or, in place of one, its findings.
- **`adp list --adrs`:** each ADR's name, path, `project_path`, `status` and `superseded_by`.

Give every finding with its hint. Keep a long answer scannable, such as one line per slice or ticket.
