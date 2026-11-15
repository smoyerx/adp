---
name: adp-adr
description: Records one decision as an ADR (architecture decision record) for an ADP change ticket or quickfix ticket. It checks the ticket through the adp CLI, interviews on the decision, proposes the ADR's scope and name, finds the ADRs it supersedes, and opens one PR naming the ticket through adp pr. Use it when someone wants to record, write or document a decision as an ADR, or to supersede an ADR. For a decision with no ticket yet, on the fast path, use adp-quickfix with --adr.
metadata:
  adp-version: "{{adp-version}}"
---

# adp-adr

Records one decision as an ADR, named for the ticket it belongs to, in one PR. The ticket is the open change ticket the decision belongs to, or an open quickfix ticket that no PR names yet. The skill never creates or changes a ticket. It drafts the ADR, and merging its PR accepts it.

This skill requires the `adp` CLI at version **{{adp-version}}**.

## 1. Check the version

Follow [Version check](references/cli.md#version-check) with version {{adp-version}}. On a mismatch, stop there.

## 2. Check the ticket

Follow [`references/adr.md`](references/adr.md), step 1, with the ticket you were given. If you weren't given one, and the conversation doesn't name one, run `adp adr --json` with no ticket: its report says what to do. Where step 1 says to stop, stop. Nothing has changed.

## 3. Start a branch

Work on a branch of your own, started at the write plan's `commit`, such as `git switch -c <N>-adr-<slug> <commit>`. If the working tree has changes, tell the developer and ask before switching branches.

## 4. Draft the ADR

Follow [`references/adr.md`](references/adr.md), steps 2 to 7: interview on the decision, propose its scope, name it, find the ADRs it supersedes, and write it, following the drafting rules.

## 5. Open the PR

Commit the ADR, any superseded ADRs' edits, and the glossary terms the interview settled (`references/interviewing.md` section 2). Then follow [`references/pull-requests.md`](references/pull-requests.md), with `--ticket <N>`. The PR's description:

- says what was decided, in a sentence or two;
- names any ADR it supersedes;
- explains a scope other than the change's own, if you proposed one.

## 6. Hand off

Give the PR's number and URL. Then say:

- The ADR is accepted when the PR merges. A reviewer confirms or corrects its scope and name in the diff, and checks the supersession updates.
- For a quickfix ticket, the ADR is its work. Once the PR merges, `adp-closeout` on the ticket closes it.
