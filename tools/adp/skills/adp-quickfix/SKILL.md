---
name: adp-quickfix
description: Starts small, single-ticket work on ADP's fast path. It checks that the work is one ticket's worth with no decision that deserves an ADR, then, after the developer confirms, creates a quickfix ticket or adopts an existing issue by labeling it adp:quickfix, through the adp CLI. With --adr, the work is one decision with no code, which it then records as an ADR in one PR naming the ticket. Use it when someone wants to file or track a small fix, chore or improvement as a quickfix, to turn an existing issue into one, or to record a decision that has no ticket yet as an ADR.
metadata:
  adp-version: "{{adp-version}}"
---

# adp-quickfix

Puts small work on the fast path: one quickfix ticket, its PRs, then `adp-closeout`. The skill creates a ticket labeled `adp:quickfix`, or adopts an open issue outside ADP by adding the label. It writes to GitHub only through `adp quickfix --apply`, and only after the developer confirms the write.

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

Follow [`references/interviewing.md`](references/interviewing.md), its `quickfix` section, which uses the ADR tests. Ask only what you don't already know, in a short interview. To understand an existing issue, you may read its title and body (`gh issue view <N>`). Decide its kind and status only from the CLI's JSON.

- **Without `--adr`:** the work is one ticket's worth, with no decision that passes the ADR tests.
- **With `--adr`:** the work is exactly one decision, with no code. Work that has code as well as a decision belongs in the full flow.

If the work doesn't fit, say why, and suggest the full flow, a change with a spec and a design, which `adp-spec` starts. The developer decides. If they go that way, change nothing and stop: `adp-spec` with no issue, or with the issue you were given, takes it from there.

## 3. Confirm and apply

Follow [`references/writes.md`](references/writes.md).

- **Creating a ticket:** draft a short title that stands on its own, and a body that describes the work. Show both, with the write, and ask the developer to confirm them or edit them. Once they confirm, run:

    ```bash
    adp quickfix --apply --create --title "<title>" --body-file - --json --skill-version {{adp-version}} <<'EOF'
    <body>
    EOF
    ```

- **Adopting #N:** show the write, "add adp:quickfix to #N", and ask the developer to confirm it. Once they confirm, run `adp quickfix <N> --apply --adopt --json --skill-version {{adp-version}}`. The issue's title and body stay as they are.

On `write-plan-changed` or `write-failed`, follow [writes.md](references/writes.md#4-when-the-apply-run-doesnt-write). On a write plan that is run again, start over from step 1.

## 4. Record the ADR (only with `--adr`)

With the quickfix ticket's number, `<N>`, the one that was created or adopted, or the one that already was:

1. **Draft it.** Follow [`references/adr.md`](references/adr.md), all of it, in this session. Once its step 4 names the ADR, and before its step 5, start a branch: follow [`references/branches.md`](references/branches.md), with the `commit` its step 1 gives and the kind `adr-<slug>`. The decision is the one the eligibility check settled, so the interview only fills the gaps. Where step 1 says to stop, stop: the ticket stays, for the developer to continue or abandon.
2. **Open its PR.** Commit the ADR, any superseded ADRs' edits, and the glossary terms the interview settled (`references/interviewing.md` section 2). Follow [`references/pull-requests.md`](references/pull-requests.md), with `--ticket <N>`. The description says what was decided, names any ADR it supersedes, and explains the scope.

Then give the PR's number and URL, and say that once it merges, `adp-closeout` on the ticket closes it. Stop there: step 5 is for work with code.

## 5. Hand off

Give the quickfix ticket's number. Then say:

- Implementation is ad hoc, or through `adp-implement` on the ticket, in whatever PRs it takes. Each PR names the ticket in its `ADP-Ticket:` line, and has no closing-keyword phrase.
- `adp-closeout` on the ticket closes it once its work is merged.
