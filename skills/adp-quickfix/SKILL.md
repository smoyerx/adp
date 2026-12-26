---
name: adp-quickfix
description: "Starts small, single-ticket ADP work on the fast path: a quickfix ticket, created or adopted from an existing issue after one confirmation; with --adr, also one decision with no code, recorded as an ADR. Use it when someone wants to track a small fix, chore or improvement as ADP work, turn an existing issue into a quickfix, or record a decision that has no ticket yet. To write an issue down for later without ADP tracking it, use adp-capture; when a request could be either, it asks."
license: MIT
compatibility: Requires adp CLI.
metadata:
  adp-version: "{{adp-version}}"
---

# adp-quickfix

Puts small work on the fast path: one quickfix ticket, its PRs, then `adp-closeout`. The skill creates a ticket labeled `adp:quickfix`, or adopts an open issue outside ADP by adding the label. It writes to GitHub only through `adp quickfix --apply`, and only after the developer confirms the write. The apply run works the write plan out again from current state, and writes only if it still holds.

**With `--adr`,** the work is one decision with no code: the skill takes the ticket the same way, then records the decision as an ADR named for it, in one PR. Use `--adr` when you're asked for it, or to record a decision as a quickfix ADR.

This skill requires the `adp` CLI at version **{{adp-version}}**.

## 1. Check the input

Run `adp quickfix --json --skill-version {{adp-version}}` for new work, or `adp quickfix <N> --json --skill-version {{adp-version}}` for an existing issue (`<N>` may have a leading `#`), adding `--adr` when you're recording a decision, following [Calling the CLI](references/cli.md#calling-the-cli).

- **An `error`:** follow [Errors](references/cli.md#errors).
- **`findings`, with no `writes`:** report each finding with its hint, following [Reporting](references/cli.md#reporting), and stop.
- **`reports`:** give each report's message and hint, and stop. These are an issue that is already an ADP ticket, a closed one, or, with `--adr`, a quickfix ticket that a PR already names.
- **No `writes`, no reports and no findings:** the issue is already an open quickfix ticket with a status. There's nothing to create or adopt. Say so, with its status. Without `--adr`, go to step 5. With `--adr`, no PR names it yet, such as a ticket an interrupted earlier run created: check the work in step 2, then skip step 3 and go to step 4.
- **One write:** continue. If the write plan also has findings about the issue, such as an open PR that names it, report them too. Adopting the issue is still the write.

## 2. Check that the work fits the fast path

If a request to file something could be either, tracking it as ADP work now or writing it down for later, such as "file a bug for this", ask the developer which they mean first. If it's for later, change nothing and stop: `adp-capture` writes it down.

Follow [the `quickfix` interview](references/interviewing.md#quickfix) in `interviewing.md`. Ask only what you don't already know, in a short interview. To understand an existing issue, read its title and body from the write plan's `title` and `body`. Decide its kind and status only from the CLI's JSON: the CLI checks labels against change folders and PRs, and reports a disagreement as a finding that the label alone would hide.

- **Without `--adr`:** the work is one ticket's worth, with no decision that passes the ADR tests.
- **With `--adr`:** the work is exactly one decision, with no code. Work that has code as well as a decision belongs in the full flow.

If the work doesn't fit, say why, and suggest the full flow, a change with a spec and a design, which `adp-spec` starts. The developer decides. If they go that way, change nothing and stop: `adp-spec` with no issue, or with the issue you were given, takes it from there.

## 3. Confirm and apply

Follow [`references/writes.md`](references/writes.md).

- **Creating a ticket:** draft a short title that stands on its own, and a body following [`issue-bodies.md`](references/issue-bodies.md). Show both, with the write, and ask the developer to confirm them or edit them. Once they confirm, run:

    ```bash
    adp quickfix --apply --create --title "<title>" --body-file - --json --skill-version {{adp-version}} <<'EOF'
    <body>
    EOF
    ```

- **Adopting #N:** show the write, "add adp:quickfix to #N", and ask the developer to confirm it. Once they confirm, run `adp quickfix <N> --apply --adopt --json --skill-version {{adp-version}}`. The issue's title and body stay as they are.

On `write-plan-changed` or `write-failed`, follow [writes.md](references/writes.md#4-when-the-apply-run-doesnt-write).

## 4. Record the ADR (only with `--adr`)

With the quickfix ticket's number, `<N>`, the one that was created or adopted, or the one that already was:

Follow [`references/adr.md`](references/adr.md) in this session: it drafts the ADR in a branch of its own and opens its PR. The decision is the one the eligibility check settled, so the interview only fills the gaps. Where it says to stop, stop: the ticket stays, for the developer to continue or abandon.

Then give the PR's number and URL, and say that once it merges, `adp-closeout` on the ticket closes it. Stop there: step 5 is for work with code.

## 5. Hand off

Give the quickfix ticket's number. Then say:

- Implementation is ad hoc, with each PR opened through `adp-pr`, or through `adp-implement` on the ticket, in whatever PRs it takes. Each PR names the ticket in its `ADP-Ticket:` line, and has no closing-keyword phrase, since GitHub would close the ticket when that PR merges, and no PR can know it's the last one.
- `adp-closeout` on the ticket closes it once its work is merged.
