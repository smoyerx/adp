---
name: adp-pr
description: Opens a pull request for work that's already on a branch, in ADP or outside it, naming its ADP ticket if it has one. Use it when someone wants to open, create or make a PR or pull request, or to push their work and open one, such as for a small edit, a spec or design amendment, or a slice or quickfix finished by hand, even when gh pr create looks simpler. adp-spec, adp-design, adp-adr, adp-implement and adp-quickfix open their own PRs; during one of their runs, that skill's own step opens it.
license: MIT
compatibility: Requires adp CLI.
metadata:
  adp-version: "{{adp-version}}"
---

# adp-pr

Opens one PR for work that's already on a branch, in ADP or outside it, naming its ADP ticket if it has one. Work done outside ADP is a normal use, whether a person made the edit or an agent was asked for it directly: it needs no ticket, and no issue. The skill opens the PR only through `adp pr`, which writes the PR's `ADP-Ticket:` field and refuses a PR that would break ADP's rules. It never writes the work: an amendment, a fix or a chore is done before this skill opens its PR.

This skill requires the `adp` CLI at version **{{adp-version}}**.

**Another skill's PR.** If an adp-* skill that opens its own PR is running in this session, such as `adp-implement` at its PR step, follow that skill's step instead, and stop here. Its hand-off depends on it.

## 1. Check the work

Run `git status`, and check the branch and the working tree before anything is committed or pushed. Create no branch and commit nothing without asking.

- **On a branch other than the default branch:** if there are uncommitted changes, tell the developer what you found and ask whether to commit them first.
- **On the default branch, or a detached `HEAD`:** if there are no uncommitted changes, and no commits that the default branch on GitHub lacks, say there's no work to open a PR for, and stop. Otherwise, tell the developer what you found, and ask one question: whether to create a branch at `HEAD`, with `git switch -c <name>`, and commit any uncommitted changes there. Give the name, following [Name a new branch](references/branches.md#2-name-a-new-branch), or a few words that sum up the work when no issue is known. If they decline, stop: create no branch, and commit and push nothing. If the local default branch has commits that GitHub's lacks, the new branch carries them: say that the local default branch still has them, and don't reset it.

Read what the PR carries, `git log` and `git diff` from the default branch on GitHub, such as `origin/main`, to `HEAD`, so that you can tell what the PR names, and the title and body say what it does.

## 2. Decide what the PR names

**Find the issue.** Use the number the developer gives. Otherwise, look at each of these:

- the branch's name, which is often `<N>-<kind>` ([Name a new branch](references/branches.md#2-name-a-new-branch)). A number there that isn't an issue in this repository, such as `2026-cleanup`'s, doesn't count: look it up, as below, before comparing it with the others;
- the conversation, when it says which issue the work is for;
- the diff: the number that starts the change folder's name, when it amends a `spec.md` or `design.md` that's already on the default branch, or the number that starts the file name of an ADR it adds.

If these give different issues, ask the developer which one the PR is for. If none gives an issue, use `none`, without asking.

**Look it up.** Run `adp list <N> --json --skill-version {{adp-version}}`, following [Calling the CLI](references/cli.md#calling-the-cli). If the error says that a number from the branch's name isn't an issue, or is a pull request, ignore that number and go on as if the branch gave none. On any other `error`, follow [Errors](references/cli.md#errors).

**Decide,** from its `kind` and `state`:

| `kind` and `state` | `--ticket` |
|---|---|
| `slice` or `quickfix`, open | `<N>`. If the diff amends a change's spec or design, ask first: that PR names the change ticket |
| `change`, open | `<N>`, if the diff amends the change's spec or design, or adds an ADR for the change. Otherwise ask, since an implementation names its slice ticket |
| `outside`, open | `none`, and the description has a sentence that mentions `#<N>`, with no closing-keyword phrase |
| Any `kind`, closed | Open no PR: say that the issue is closed, and stop |
| `none` | Open no PR: give the issue's findings, following [Reporting](references/cli.md#reporting), and stop |

## 3. Open the PR

Follow [`references/pull-requests.md`](references/pull-requests.md), from [Write the title and the body](references/pull-requests.md#2-write-the-title-and-the-body) to its end: write the title and the body, push, run `adp pr --ticket <N|none>`, fix each reason it refuses, and check the PR. Opening it needs no confirmation of its own: a human reviews and merges it.

## 4. Hand off

Give the PR's number and URL. Then say what follows its merge, by what it does:

- **A design amendment that adds a slice:** run `adp-tickets` on the change once it merges.
- **An implementation on a quickfix ticket:** run `adp-closeout` on the ticket once its work is complete.
- **An implementation on a slice ticket:** run `adp-closeout` on its change once its work is complete.
- **Work for an issue outside ADP:** close the issue by hand once the PR merges. Neither the PR nor `adp-closeout` closes it.
- **Work with no issue:** nothing follows. Say that the PR has `ADP-Ticket: none`, because nothing named an issue for it.
