---
name: adp-adr
description: Records one decision as an ADR (architecture decision record) for an ADP change ticket. It checks the ticket through the adp CLI, interviews on the decision, proposes the ADR's scope and name, finds the ADRs it supersedes, and opens one PR naming the ticket through adp pr. Use it when someone wants to record, write or document a decision as an ADR for a change, or to supersede an ADR. For a decision with no ticket yet, or on a quickfix ticket, use adp-quickfix with --adr. During a design, adp-design records its decisions itself.
metadata:
  adp-version: "{{adp-version}}"
---

# adp-adr

Records one decision as an ADR, named for the change ticket it belongs to, in one PR. The ticket is the open change ticket the decision belongs to. The skill never creates or changes a ticket. It drafts the ADR, and merging its PR accepts it.

This skill requires the `adp` CLI at version **{{adp-version}}**.

## 1. Record the ADR

Follow [`references/adr.md`](references/adr.md), with the ticket you were given: it checks the ticket, interviews on the decision, proposes its scope and names it, starts a branch, finds the ADRs it supersedes, writes it, and opens one PR naming the ticket. If you weren't given a ticket, and the conversation doesn't name one, follow it with no ticket: the report says what to do. Where it says to stop, stop.

**A quickfix ticket:** once [Check the ticket](references/adr.md#1-check-the-ticket) takes the ticket, if `target.kind` is `quickfix`, say to run `/adp-quickfix --adr #<N>`, which records a quickfix's decision, and stop, before the interview.

## 2. Hand off

Give the PR's number and URL. Then say:

- The ADR is accepted when the PR merges. A reviewer confirms or corrects its scope and name in the diff, and checks the supersession updates.
