# Spec: issue labels and simplifications for `adp.md`

*2026-10-02. Written against `tools/adp/docs/adp.md` at commit `2caf34f`. Section numbers written as "adp.md §N" refer to that document; other numbers refer to sections of this spec.*

## 1. Purpose

This spec defines one update to `adp.md`:

- **Issue kinds come from labels** instead of being worked out from how an issue is used (section 3).
- **Seven simplifications** remove machinery that costs more than it's worth (section 4).
- **One addition:** a read-only `adp check` that runs in CI (section 5).

The update is applied in one pass, because most items touch the same sections of `adp.md`: adp.md §5 Issue kinds, Status and Needs attention, the adp.md §7 skill rows, and the adp.md §8 setup checklist.

## 2. Why

Three adversarial reviews since the simplification (`9875597`) found only problems with hints, so the model is sound. The remaining weaknesses:

- **Wrong kinds are invisible.** A kind worked out from use has a single signal, so a wrong kind looks like normal behavior and never becomes a finding. The two accepted gaps in adp.md §5 are known but can't be detected. Hints can only be conditional ("if this PR is a spec PR…"). Lookalike change folders, such as test fixtures or vendored code, silently turn issues into change tickets.
- **Scale.** Telling a quickfix ticket from an issue outside ADP means knowing whether any PR, open or merged, names the issue. GitHub doesn't index the `ADP-Ticket:` field, so `list` with no arguments has to scan every merged PR. On a monorepo with tens of thousands of PRs, that decides whether the CLI can be built as designed.
- **Formats break in review.** One malformed slice line or `ADP-Ticket:` field can merge. A malformed slice takes away the status of a whole change. A merged PR with an invalid field is silently ignored, so its ticket shows Ready to start even though work has merged.
- **Confirmations get rubber-stamped.** `closeout` asks once per ticket. Confirmations asked that often tend to get approved without thought.

Labels give an issue's kind a second signal: the label, plus the change folder or the PR field. A disagreement between them becomes a finding, which is Principle 2 working as intended. Labels are tracker metadata, so they fit Principle 3. They're per repository, coexist with a team's other labels, and need no admin, unlike issue types.

## 3. Issue kinds from labels

### 3.1 Labels

ADP uses two labels, `adp:change` and `adp:quickfix`. ADP finds them by name, and the names are fixed. Making them configurable waits for `.adp.yaml` (adp.md §9).

### 3.2 Kinds

Each rule replaces the corresponding rule in adp.md §5 Issue kinds:

- **Change ticket:** an issue with the `adp:change` label.
- **Quickfix ticket:** an issue with the `adp:quickfix` label. This includes the ticket of an ADR recorded on the fast path.
- **Slice ticket:** unchanged, and it carries no label. It's a sub-issue of a change ticket with a valid `ADP-Slice:` line whose id no other sub-issue of that change ticket has.
- **Outside ADP:** any other issue.

The change folder no longer decides a kind. It becomes a consistency check: a change ticket's folder is the one whose name starts with its number.

A kind changes only when someone edits a label or a sub-issue link by hand. Delete these from adp.md §5:
- both accepted gaps;
- the paragraph on how kinds change;
- the sentence "An issue becomes a change ticket only when its spec PR merges".

Switching paths is unchanged. It ends one ticket and starts another, and is never done by relabeling: a quickfix's implementation PRs would then name a change ticket directly.

### 3.3 Who writes labels

A skill writes a label only when it creates or adopts a ticket, and each write is covered by that skill's existing human checkpoint:

| Skill | Writes | Covered by |
|---|---|---|
| `spec` | `adp:change` on the ticket it creates or adopts | Its confirmation before creating or adopting the change ticket. Today it confirms only creation, so this extends it to adoption. |
| `quickfix` | `adp:quickfix` on the ticket it creates or adopts | Its confirmation before creating or adopting the issue, extended the same way |
| `implement` | `adp:quickfix` on an issue outside ADP that it takes as a quickfix | Plan approval, which already covers self-assignment |

`adr` writes no labels. It takes an open change ticket, or an open quickfix ticket that no PR names yet. Given an issue outside ADP, its hint is `quickfix --adr`.

State this once, as one rule in adp.md §5, and have the adp.md §7 rows point to it.

### 3.4 Status

Add a first row to the open change ticket table in adp.md §5 Status:

| ADP status | Worked out from |
|---|---|
| Specifying | No change folder on the default branch |

A spec PR that closes without merging leaves the change Specifying. That's a normal state: the developer re-runs `spec` or runs `abandon`.

Remove these from adp.md §5 Status:
- "ADP doesn't add labels or its own fields to fill the gap";
- the rule's dependence on the change folder for a change's kind.

### 3.5 Finding PRs

Replace the rule that skills never find PRs "by a text search of a PR's body or by GitHub's own PR-to-issue linking" (adp.md §5, PRs) with this: **GitHub data may find candidate PRs, but only the strictly parsed `ADP-Ticket:` field decides whether a PR names a ticket.** The current value of the field still counts.

How the CLI uses this belongs in the CLI spec, not `adp.md`:
- open PRs come from one paged query;
- merged PRs for a ticket come from the cross-reference events on that issue's timeline, batched in GraphQL, and each candidate's current field is then checked.

`list` with no arguments then lists open tickets by label. Its cost no longer grows with the repository's PR history.

### 3.6 Metadata

ADP now reads exactly two kinds of metadata on GitHub:
- the two labels;
- the two `ADP-` lines.

Rewrite these accordingly:
- the opening of adp.md §5 Metadata lines ("A line that starts with `ADP-` is one ADP reads");
- "ADP labels nothing";
- the adp.md §9 GitHub Projects item ("Add labels or custom fields only if…").

### 3.7 New findings

Add these to adp.md §5 Needs attention:

| Finds | Hint |
|---|---|
| An issue with both labels | Remove the label that's wrong. |
| A change folder whose issue doesn't have `adp:change`, including one labeled `adp:quickfix` | Add `adp:change` if the folder belongs to that ticket. Otherwise, rename the folder that doesn't belong, or give its number a leading zero (adp.md §8). |
| An open PR naming an issue with no label that isn't a slice ticket | Add the label for the issue's kind; otherwise, set the PR's `ADP-Ticket:` to the right ticket or `none`. |
| A labeled issue that is a sub-issue of a change ticket | Fold it into the existing finding for a sub-issue that isn't a slice ticket. |

Rewrite these existing rows:
- **`spec` adopting an ADP ticket:** see 4.6.
- **`abandon` on an issue outside ADP:** it's now "the target has no label and isn't a slice ticket".
- **`adr` given a quickfix ticket that a PR already names:** unchanged.

Recheck every other hint that relied on the accepted gaps.

### 3.8 Lost labels

Add to adp.md §8. Setup checklist:
- create both labels;
- never rename or delete them.

Losing a label is usually a finding (3.7), and the hint is to re-add it. No skill re-adds a label on its own: after the spec merges, the folder is the source of truth, and the label is fixed by hand.

Add this bulk recovery procedure to adp.md §8 as a human-run step, not a skill. Run the steps in order:

1. **Change tickets, from git.** For every change folder on the default branch (`<scope>/docs/changes/<N>-<slug>/` or `docs/changes/<N>-<slug>/`), add `adp:change` to issue `N`.
2. **Quickfix tickets, from PRs.** Add `adp:quickfix` to every open issue named by the valid `ADP-Ticket:` field of an open or merged PR, except:
    - change tickets from step 1;
    - slice tickets.

   PRs with no field, or an invalid one, name nothing. This step scans every merged PR, which is acceptable for a rare run. Closed tickets need no label.

Two kinds of ticket can't be recovered:
- a change ticket whose spec PR hasn't merged;
- a quickfix that no PR names yet.

Both are short-lived and are today's accepted gaps, so labels make nothing worse. Whoever is working on the issue re-adds the label.

## 4. Simplifications

### 4.1 `abandon` never reverts

`abandon`:
1. stops on open PRs;
2. lists the merged PRs that name the target, and for a change, its tickets;
3. gives the warnings it gives today, including the change's ADRs;
4. closes everything as *not planned* after one confirmation of the whole plan.

To remove merged code, the hint is to file a quickfix and revert there. That's still a reviewed PR, so Principle 4 holds.

Remove from `adp.md`:
- the Revert row in the PR table;
- adp.md §5 Revert PRs;
- the `Reverts #N` paragraph under Metadata lines;
- the keep-or-revert step and the multi-run flow;
- the `gh pr revert` failure row;
- "including its own reverts from an earlier run";
- the special case for dropping a quickfix's ADR PR and restoring superseded ADRs;
- "already reverted" markings in `closeout` and `abandon`;
- kept and reverted PRs in closing comments;
- the revert path in the abandon diagram;
- the adp.md §7 `abandon` checkpoint "Keep-or-revert choice… the normal merge of every revert PR".

The closing comment on a change keeps the slices finished and dropped, and the change's ADRs. It drops PR lists.

### 4.2 Blocked comes only from `design.md`

ADP stops reading native dependencies. The Blocked row becomes: "a `Blocked by:` slice that isn't finished".

Remove:
- the rule that native blockers outside a change count, including "or that can't be read";
- `tickets` refreshing the edges (adp.md §5 Keeping the tracker in sync, second bullet);
- "a blocker outside ADP is closed by whoever owns it" in `implement`'s Blocked hint.

`tickets` writes native edges only for the tickets it creates, for GitHub's views. It never refreshes or removes them, so they may go stale. Blockers between changes stay deferred (adp.md §9). Rewrite that adp.md §9 item, since a native dependency added by hand is no longer read.

### 4.3 `ensure-ticket` becomes part of `tickets`

For each slice not marked `Dropped:`, `tickets` adopts the change ticket's sub-issue with that `ADP-Slice:` id, or creates one with the body in adp.md §5 Tickets. Remove `ensure-ticket` from:
- the adp.md §7 Shared table;
- adp.md §3, §5 (Tickets, "Filing") and §6;
- Principle 4's example of helper skills.

### 4.4 Drop the `Task` issue type

Remove:
- the Issue type bullet in adp.md §5 Tickets, and "type `Task`" in the slice ticket body text;
- the setup checklist item requiring an organization and the `Task` type;
- issue types from the `gh` version requirement in adp.md §7 Packaging and §8.

`gh` still needs to support sub-issues and dependencies.

### 4.5 One `closeout` confirmation per run

`closeout` lists every ticket that is Ready to close, with the PRs that name each. The human deselects any ticket whose work isn't complete and confirms once, and `closeout` closes the rest as *completed*. Confirming the acceptance criteria before closing the change stays a separate step.

Update:
- adp.md §5 Closing, step 1;
- the `closeout` checkpoint in adp.md §7;
- the adp.md §6 diagrams;
- the Needs attention row "The human says a ticket's work isn't complete", which becomes "The human deselects a ticket", with the same hint.

### 4.6 Simpler adoption in `spec`

`spec` adopts an open issue outside ADP, or creates a new one. A labeled issue, or a slice ticket, gets one finding: "#N is already an ADP ticket (kind). To change a change's spec, amend `spec.md` by a normal PR. To move a quickfix or slice to the full flow, run `abandon` on it, then re-run `spec` naming it as the ticket this change replaces."

This replaces the three `spec` rows. The replaced ticket appears only as a `Replaces #N` line in the new change ticket's body.

Drop the rule that starts Problem from the replaced ticket's description, or from its slice in `design.md`.

### 4.7 `list --adrs` without acceptance order

`list --adrs` lists every ADR with its name, scope, `status` and `superseded_by`, without the per-file `git log`.

Update:
- the adp.md §4 sentence "`list --adrs` gives exact acceptance order";
- the `list` row in adp.md §7;
- the "ADRs in acceptance order" item in adp.md §7 Packaging.

## 5. Addition: `adp check` in CI

`adp check` is a read-only CLI command, run on every PR as a required status check. It reuses the CLI's parsers and fails when:
- the PR's description has an `ADP-Ticket:` line that isn't valid, or that names a number that isn't an issue in this repository;
- the PR changes a `design.md` under a `changes/` folder and the new version's slices don't parse.

A PR with no `ADP-Ticket:` line passes, so bot PRs are unaffected.

Add to `adp.md`:
- the command, in adp.md §7 Packaging;
- a setup checklist item to install the workflow and make it required, in adp.md §8;
- a note in the review guide that `adp check` covers the field's format, while the reviewer still checks the field names the *right* ticket.

This is the one mechanism added before real use asks for it (Principle 1), because the failure it prevents, a merged PR with an invalid field, can't be detected afterward. Say so in adp.md §9 or alongside the command.

## 6. Unchanged

- `closeout` as a separate step, and no closing keywords.
- The exact slice format, and permanent slice ids.
- A finding takes away the status of everything in its change.
- Switching paths ends one ticket and starts another.
- Slice tickets carry no label.

## 7. Not in this update

- **Which source wins once skills exist.** The rules will also live in `references/`, the SKILL.md files and the CLI spec. Decide before writing the skills: the CLI spec wins for mechanics, `references/` for procedure, and `adp.md` holds the rationale.
- **Tickets closed by hand,** or auto-closed by a `Fixes #N` in a squash commit, still count as finished. ADP can't detect this, and first real use should measure how often it happens.
- **Skipped quickfix `closeout` runs.** Measure them in real use.
- **Reading PR file paths.** Labels remove the need.

## 8. Process

1. **Impact list first.** For each item (3, 4.1–4.7, 5), list every place in `adp.md` that states or relies on the rule being changed before editing. Each rule is stated in one place, and other places point to it.
2. **One commit per item,** in this order: 3, 4.1–4.7, 5. Commit titles summarize the change.
3. **Verify.** After the pass, `adp.md` has:
    - no mention of `ensure-ticket`, `Reverts`, revert PRs, `gh pr revert`, the `Task` type, "accepted gaps" or acceptance order;
    - no rule that reads native dependencies;
    - exactly one statement of which skills write labels;
    - every Needs attention row pointing to a rule that still exists.
4. **Then the CLI spec.** The walking skeleton's first test checks that GitHub records a timeline cross-reference when a PR's `ADP-Ticket:` field is added or corrected by *editing* the description, not only when the PR is created. If it doesn't, merged PRs named only after an edit are missed, which gives wrong statuses, and 3.5 needs another way to find merged PRs.
