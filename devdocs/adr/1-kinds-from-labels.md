---
status: accepted
superseded_by: null
---
# Give issue kinds by two labels, and read no other metadata

## Context

ADP needs to know each issue's kind (change, slice or quickfix ticket, or outside ADP) to work out its status and decide what a skill may do with it. A wrong kind should be detectable as a finding, not look like normal behavior (adp.md's principle "Exact in the normal case; a human for everything else"). Working out kinds must also stay cheap on a monorepo with tens of thousands of PRs, and GitHub doesn't index the `ADP-Ticket:` field.

## Decision

- An issue's kind comes from two labels, `adp:change` and `adp:quickfix`, found by fixed names. A slice ticket carries no label: it's a sub-issue of a change ticket with a valid `ADP-Slice:` line whose id is unique there (see adp.md, Issue kinds).
- Change folders and PR fields become cross-checks. When they disagree with a label, that's a finding.
- A skill writes a label only when it creates or adopts a ticket, under that skill's existing confirmation, and never removes one.
- ADP reads exactly two kinds of metadata on GitHub: these two labels and its two `ADP-` lines, `ADP-Ticket:` and `ADP-Slice:` (see adp.md, Metadata lines). Everything else it writes, such as titles, links and closing comments, is for people, written once and never read or checked.

## Consequences

- A wrong kind is a loud finding instead of silent wrong behavior.
- Listing open work costs what the open work costs, not what the PR history costs.
- Labels can be lost or misapplied. Losing one is usually a finding, re-added by hand, with a bulk recovery procedure for mass loss (see adp.md, Recovering lost labels).
- The label names are fixed until a repository configuration file exists (see adp.md, Open questions).
- People can edit titles, links and comments freely, since ADP never reads them.

## Alternatives considered

- **Kinds worked out from use.** Considered while adp.md was written (labels spec, `tools/adp/docs/changes/labels-update.md`, in git at `6eb3e39`, §2): a change ticket would be an issue a change folder names, and a quickfix ticket an issue a PR names. Rejected because each kind had a single signal, so a wrong kind looked like normal behavior and was never a finding. It left two gaps that couldn't be detected, hints could only be conditional, and lookalike change folders such as test fixtures silently turned issues into change tickets. Telling a quickfix ticket from an issue outside ADP meant knowing whether any PR, open or merged, named it, so listing open work meant scanning every merged PR.
- **GitHub issue types.** They need an organization and admin rights to configure, which a team adopting ADP may not have.
- **More metadata: status labels or fields.** Every field ADP reads is one more thing that can be wrong or stale. Status is worked out from facts GitHub and git already keep.

## Revisit if

Real use shows labels are often lost or wrong, or a GitHub Projects workflow needs a signal that can't be worked out from labels, `ADP-` lines and the facts GitHub already keeps.
