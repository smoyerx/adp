---
name: adp-pr
description: Opens a pull request through adp pr for work that no other adp-* skill is opening a PR for, such as a spec or design amendment, a quickfix or slice built by hand, or a chore. It chooses the ticket the PR names, checking its kind through the adp CLI, writes the title and body without a closing-keyword phrase, pushes, opens the PR and handles a refusal. Use it when someone wants to open, create or make a PR or pull request, or to push their work and open one, even when the PR seems simple to open with gh. adp-spec, adp-design, adp-adr, adp-implement and adp-quickfix --adr open their own PRs; during one of their runs, that skill's own step opens it.
metadata:
  adp-version: "{{adp-version}}"
---

# adp-pr

Opens one PR for work that's already on a branch, naming the ticket it belongs to. It opens the PR only through `adp pr`, which writes the PR's `ADP-Ticket:` field and refuses a PR that would break ADP's rules. It never writes the work: an amendment, a fix or a chore is done before this skill opens its PR.

This skill requires the `adp` CLI at version **{{adp-version}}**.

**Another skill's PR.** If an adp-* skill that opens its own PR is running in this session, such as `adp-implement` at its PR step, follow that skill's step instead, and stop here. Its hand-off depends on it.

## 1. Choose the ticket

Choose `--ticket` by what the PR does, following [Which ticket the PR names](references/pull-requests.md#1-which-ticket-the-pr-names). Take the number from the conversation, or from the branch name, which is often `<N>-<kind>` ([Name a new branch](references/branches.md#2-name-a-new-branch)).

For a number, run `adp list <N> --json --skill-version {{adp-version}}`, following [Calling the CLI](references/cli.md#calling-the-cli), and check that its `kind` fits the row for what the PR does: a change ticket for a spec or design amendment, a slice or quickfix ticket for an implementation. On an `error`, follow [Errors](references/cli.md#errors).

Ask the developer when the ticket is unclear, when its kind doesn't fit the row, or when the issue is closed. Use `none` only for work nobody needs to track: anything that needs tracking gets a ticket.

## 2. Check the work

Run `git status`. If the working tree has uncommitted changes, tell the developer what you found and ask whether to commit them first. Commit nothing without asking.

Read what the PR carries, `git log` and `git diff` from the default branch to `HEAD`, so the title and body say what it does.

## 3. Open the PR

Follow [`references/pull-requests.md`](references/pull-requests.md), from [Write the title and the body](references/pull-requests.md#2-write-the-title-and-the-body) to its end: write the title and the body, push, run `adp pr --ticket <N|none>`, fix each reason it refuses, and check the PR. Opening it needs no confirmation of its own: a human reviews and merges it.

## 4. Hand off

Give the PR's number and URL. Then say what follows its merge, by what it does:

- **A design amendment that adds a slice:** run `adp-tickets` on the change once it merges.
- **An implementation on a quickfix ticket:** run `adp-closeout` on the ticket once its work is complete.
- **An implementation on a slice ticket:** run `adp-closeout` on its change once its work is complete.
