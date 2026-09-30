# Agentic Development Protocol (ADP)

*Draft for review. Reflects decisions made through discussion; anything marked [OPEN] is not yet settled.*

---

## 1. Purpose

A minimal, monorepo-native workflow and artifact protocol for AI-assisted software development, using GitHub Issues and Pull Requests as the tracker/review substrate. It exists to give small-to-medium teams: traceability from idea to merged code, work broken into vertical slices small enough for accurate agent implementation and reviewable PRs, and durable engineering knowledge that survives any single spec, ticket, or agent session.

It is not an SDD methodology competing to be more thorough than Spec Kit or OpenSpec — it is a deliberately smaller synthesis of specific mechanics borrowed from existing tools, assembled around monorepo and team requirements none of them fully address on their own.

---

## 2. Principles

1. **Simple and effective; start minimal and add machinery only once it's needed.** ADP has to be both. Where options are equally effective, the simpler one wins; a simpler option that works less well does not. Machinery is added when real use shows it's needed, not in anticipation of a need.
2. **Separate work management from durable engineering knowledge.** The issue tracker (GitHub Issues) is the system of record for *current work state*. Git is the system of record for *durable engineering knowledge* — specs, designs (including their slice breakdowns), ADRs, glossaries, code. The repository should remain self-describing even if the tracker changes.
3. **Agents draft, humans decide.** Every artifact-producing step ends in a draft — a PR, or a proposed set of tracker changes — never a completed action. No skill merges its own PR, closes a ticket without a human's confirmation, or starts the next lifecycle step on its own. A skill may call a helper skill (e.g., `ensure-ticket`) as part of its own step; the helper's writes are covered by that step's checkpoint. Git artifacts are gated by a human PR merge; tracker artifacts (which have no PR mechanism) are gated by an explicit human confirmation before the skill writes to GitHub. There are no exceptions: even the purely mechanical PRs that `closeout` and `abandon` create — archive moves and reverts (§5) — are merged by a human like any other. A human owns every outcome; "an agent did it" is never a complete explanation for anything that shipped. Admin-level actions (org/repo configuration) are never delegated to a skill at all — see §8.
4. **Approve the what before the how.** A spec is approved (merged) before design starts. A design, including its slice breakdown, is approved before any tickets are created. Tickets exist before implementation starts. Each step is its own document and its own PR, so each approval has a clear scope and audience.
5. **Work is broken into vertical slices, and a ticket is a slice.** A slice is a narrow but complete path through every layer the change touches — demoable or verifiable on its own, and sized so one agent session can implement it. The first slice is usually a walking skeleton or a foundation the others build on; later slices widen it. Slices cross scope boundaries whenever the work does: concurrency comes from the slice dependency graph, not from which directories the work touches. Horizontal work is the exception, used only where slicing is the wrong tool: a shared foundation every slice needs, or a wide mechanical refactor (sequenced expand → migrate → contract).
6. **Documentation lives next to the code it documents.** Each scope's docs live in its own `<category>/<name>/docs/` (§4), not a central docs tree. The root `docs/` is reserved for the rare work that genuinely has no home scope.
7. **Related artifacts for one change are colocated; permanent knowledge is not.** Everything specific to a single change's lifetime (spec, design) lives together in one folder and moves together on archive. ADRs and glossaries are permanent and never sit inside a change folder — archiving a change should never need to sort its contents into "stays" and "goes."
8. **ADP meets work already in flight.** A parent work item or ticket doesn't have to originate from an ADP skill — a plain issue filed by a program manager or another function is a valid starting point. Any skill that would create a ticket checks for an existing one in that slot first and attaches to it rather than duplicating it. Where an ADP artifact might also have a counterpart in another system of record, ADP takes linkage as the minimum bar — every ADP artifact with an external counterpart references it, rather than requiring one system be declared the sole source of truth for everything.
9. **Small, single-ticket, decision-free changes get a genuinely lighter path, not a shrunk version of the full one.** Ceremony that doesn't fit the size of a change is what pushes people to route around the protocol entirely. `quickfix` (§7) is one standalone ticket and however many PRs the work takes — no spec, no design, no slices, no git artifacts of its own. It isn't the full flow with steps skipped; it's a different, deliberately minimal shape.
10. **One vocabulary per scope, written down.** Domain terms are defined once, in a glossary next to the code (§4), and every agent reads it. Agents and LLMs change between sessions; a written glossary is what keeps their language, and the code they write, consistent.

---

## 3. Artifact model

### Full lifecycle

| Artifact | Lives in | Lifecycle | Produced by |
|---|---|---|---|
| Parent work item | GitHub Issue | Open → closed when a human merges the archive-move PR that `closeout` creates once every slice is finished, or closed directly by `abandon` if the change is dropped (§5). May pre-exist, filed by anyone; its body is the change's intent | `spec` (created only if one doesn't already exist) |
| Specification | Git (`<docs>/changes/active/<parent>-<slug>/spec.md`, §4) | Intent and specification — the *what*. Approved by PR merge, before design starts; whole change folder archived once implemented, partially implemented, or abandoned | `spec` |
| Design | Git (`.../design.md`) | The *how*: design decisions, test seams, and the slice breakdown. Approved by PR merge, before any tickets exist; may be amended later by PR (e.g., to add a slice); archived with its change folder | `design` |
| ADR | Git (`<docs>/adr/<parent>-<slug>.md`, in the ADR's own scope, §4) | Accepted when its design PR merges, then kept permanently, named by its parent work item's number rather than a sequence, never inside a change folder or archived; a later decision supersedes rather than edits | `design` |
| Glossary | Git (`<docs>/glossary.md`, per scope, plus the root `docs/glossary.md`) | Permanent. Updated in the same PR as the spec or design work that settles a term | `spec`, `design` |
| Slice ticket | GitHub Issue (sub-issue of the parent) | Thin — title, links to the change's documents, the slice id, native dependencies. One per slice in the merged design; may pre-exist. May span several implementation PRs; closed only by `closeout`, or by `abandon` if the slice is dropped (§5). Disposable; nothing durable lives only here | `ensure-ticket` (invoked once per slice by `tickets`) |
| Implementation PR | GitHub PR | Usually one per slice, sometimes more if review splits it. Names its ticket in the `Ticket:` field, never with a closing keyword (§5). Reviewed, merged by a human | `implement` |

### Fast path (quickfix)

| Artifact | Lives in | Lifecycle | Produced by |
|---|---|---|---|
| Quickfix ticket | GitHub Issue (standalone — never a sub-issue) | Thin. Closed only by `closeout`, once every PR naming it is merged and a human confirms the work is complete, or by `abandon` if the quickfix is dropped (§5). No spec, design, or slices, ever | `ensure-ticket` (invoked by `quickfix`), or filed directly by a developer |
| Implementation PR | GitHub PR | However many the work actually takes — each names the ticket in the `Ticket:` field, never with a closing keyword (§5) | Developer/agent, ad hoc or via `implement` |

---

## 4. Directory layout

### Scope

A **scope** is a `<category>/<name>` path in the monorepo — e.g., `products/app1`, `libs/compression_lib`. The categories are whatever top-level groupings the repo actually uses (§8, setup checklist). A scope is assumed to have a `<category>/<name>/docs/` directory, which is where that scope's ADP artifacts live. Scope is always a single path, never a list.

The developer chooses the scope of each change. The rules:

- **Work that touches one scope** uses that scope.
- **Work that touches several scopes** (e.g., `products/app1` and `libs/compression_lib`) uses the scope where the bulk of the work happens — here, `products/app1`. This is best practice, not something a skill enforces.
- **Work with no meaningful home scope** — the rare repo-wide change, such as a global rename touching many scopes — specifies no scope. Its artifacts live in the repository's root `docs/`.

Throughout this document, **`<docs>`** means the chosen scope's `<category>/<name>/docs/`, or the root `docs/` when no scope is specified.

A change's scope decides only where its folder lives. Its slices, and so its tickets, cross scopes freely (Principle 5); tickets carry no scope of their own. A quickfix produces no git artifacts, so it has no scope either.

**Each ADR has its own scope,** chosen by the same rules as a change's: the scope the decision mainly governs, or the root `docs/` for a decision that is genuinely repo-wide. It defaults to the change's scope. `design` proposes a different one only when a decision clearly binds another scope — e.g., it constrains a library's public API — or the whole repo, and says so in the PR description. It never asks a question per ADR. The ADR's path is visible in the design PR's diff, so the reviewer confirms or corrects the scope there. Because ADR names don't depend on their directory (below), correcting a scope is a plain file move.

**Glossary terms follow the same rule:** a term goes in the glossary of the scope whose code it describes, or in the root `docs/glossary.md` if it's used across the repo. Where a scope's glossary and the root glossary define the same term, the scope's definition wins within that scope.

### Layout

This layout is for the full lifecycle only. A quickfix (§6) never produces anything under `changes/` (Principle 9).

```text
<docs>/                          e.g. products/app1/docs/, or docs/ for no scope
  glossary.md                    ← this scope's domain terms; created when the first term is settled
  changes/
    active/
      104-checkout-flow/         ← parent work item number + slug from its title
        spec.md                  ← intent + specification (the what)
        design.md                ← design, test seams, slices (the how)
    archive/
      104-checkout-flow/         ← closeout or abandon moves the whole folder as one operation
        spec.md
        design.md
  adr/
    104-idempotency-key-strategy.md   ← parent work item number + decision slug;
    104-use-postgres-for-orders.md       permanent, never inside changes/
```

**Numbering comes from the parent work item and is carried by names, not repeated in content.** The change folder is prefixed with the parent's issue number (one change, one folder); `spec.md` and `design.md` inherit it from the folder. ADR filenames use the same number (below). Slice tickets' own issue numbers never appear in git: a slice is identified in `design.md` by its slice id (`S1`, `S2`, …), and its ticket points back to that id (§5).

**The folder's slug comes from the parent work item's title** when `spec` creates the folder — a snapshot, not kept in sync if the title is edited on GitHub afterward. The number prefix, not the slug, is what guarantees uniqueness.

**ADRs are named `<parent>-<slug>.md`, with no sequence number.** The prefix is the issue number of the parent work item whose `design` produced the ADR. The slug summarizes the decision, and it is what tells apart several ADRs from one change. `design` keeps slugs unique within a change across every `<docs>/adr/` it writes to — the filesystem only prevents a clash within one directory, and one change's ADRs can land in several scopes. Issue numbers are unique across the repository, so:

- two open design PRs can never race for the same name;
- an ADR's name is unique repo-wide, whatever `<docs>/adr/` it lives in;
- moving an ADR to another scope never renames it.

An ADR is referred to as `ADR-<parent>-<slug>` (e.g., `ADR-104-idempotency-key-strategy`), in prose, in PRs, in code comments, and in `superseded_by`. The slug can be reworded freely during review; once the ADR merges, the name is permanent. A decision recorded outside any change still needs an issue to take its number from — file one first. No skill writes such an ADR. It's an ordinary hand-written PR, reviewed like any other: the new ADR, plus any `superseded` update to the ADR it replaces (§8). Its `Ticket:` names the issue, and it carries `Closes #<issue>`, because the issue exists only to name the ADR and has nothing else to wait on (§5).

An ADR's filename carries no date, because the one date that matters — acceptance — is the merge, which no skill observes. Listing a directory groups ADRs by change, in roughly the order their parent issues were filed. Exact acceptance order comes from git, e.g. `git log --diff-filter=A --format='%cs %s' -- <docs>/adr/`. Filesystem timestamps don't work for this: they reflect the local checkout, not the merge.

### Document structure

**`spec.md`** — the *what*, reviewed by whoever owns the problem (product, program management, engineering leads):

- **Intent** — problem, proposed outcome, affected users and systems, constraints, open questions. Copied from the parent work item's body (§5) and refined during the `spec` interview, so the *why* lives in git, not only on the tracker.
- **Specification** — externally visible behavior, as user stories or scenarios, using the glossary's terms.
- **Acceptance criteria** — how anyone can tell the change as a whole is done. `closeout` asks the human to confirm them before archiving (§5, Closing), so they are checked once for the whole change, not just slice by slice.

**`design.md`** — the *how*, reviewed by engineers:

- **Design** — implementation decisions: modules touched, interfaces, schema and API changes. Decisions significant enough to outlive the change become ADRs, linked from here by name.
- **Test seams** — where the change will be tested, preferring existing seams and the highest seam possible; ideally one.
- **Slices** — the ordered breakdown, one subsection per slice:

  ```markdown
  ### S1: Walking skeleton — one card payment end to end
  - **Delivers:** a customer can pay for a one-item cart with a test card; the order shows as paid.
  - **Acceptance:** paying with the test card returns 200 and a paid order; the order page shows "Paid".
  - **Blocked by:** none

  ### S2: Declined cards
  - **Delivers:** a declined card shows an error and leaves the order unpaid.
  - **Acceptance:** ...
  - **Blocked by:** S1
  ```

  **Slice ids are permanent.** Once a design merges, a slice keeps its id for the life of the change, even if later slices are added, reordered in the document, or dropped. A dropped slice's id is never reused. Tickets find their slice by id, so renumbering would break them.

  **Slices are dropped, never deleted.** Once a design merges, a slice that won't be built stays in `design.md` with one more line, added by a design amendment PR:

  ```markdown
  - **Dropped:** superseded by S5; cash payments were cut from scope.
  ```

  A slice is finished when its ticket is closed or it is marked dropped. That one rule is what `closeout` checks before archiving (§5, Closing). A slice that already has a ticket can equally be dropped by running `abandon` on the ticket, without amending the design.

Design work sometimes shows that the spec needs to change. The design PR may amend `spec.md`; the change is visible in the diff, to the same reviewers who approved the spec.

### Frontmatter

```yaml
# products/checkout/docs/changes/active/104-checkout-flow/spec.md
---
status: approved            # approved | implemented | partially-implemented | abandoned
---
```

```yaml
# products/checkout/docs/adr/104-idempotency-key-strategy.md
---
status: accepted            # accepted | superseded
superseded_by: null         # e.g. ADR-212-idempotency-via-request-hash
---
```

`design.md` has no frontmatter; the spec's carries the change's status for both.

Frontmatter holds only what the path can't say. The parent work item's number is the folder's prefix, and the change's scope is the directory above `docs/`, or none when the folder is under the root `docs/` (§4). Repeating either in frontmatter would give a skill two places to read one fact, and nothing to say which wins if they disagree. Skills that need either value get it from the path.

An ADR has no `proposed` status. The design PR is the proposal, and merging it is acceptance, so an ADR only reaches the default branch already accepted — `design` writes `status: accepted` from the start. The only later change is to `superseded`, made in the PR that adds the superseding ADR (§8).

A spec has no `proposed` status, for the same reason an ADR doesn't: the spec PR is the proposal, and merging it is approval, so `spec` writes `status: approved` from the start. Nor is there an `implementing` status, which no skill would ever set; a folder in `active/` and its tickets already show work under way. `approved` is the only status a spec in `active/` has.

`implemented`, `partially-implemented` and `abandoned` are only valid once the change folder has been moved under `<docs>/changes/archive/` — location and status together answer "is this current" and "why did it stop being current," rather than overloading one field with both. Which one applies is worked out from the change's slice tickets when it's archived (§5, Status), and the spec's `status` is the full record of the outcome.

---

## 5. Ticket management

This section is the one place that says how ADP uses the tracker: what tickets look like, how PRs name them, how their status is worked out, and how `closeout` and `abandon` close them. The tracker skills in §7 — `tickets`, `ensure-ticket`, `implement`, `closeout`, `abandon` and `list` — point here rather than restating these rules.

**The ticket lifecycle in brief:**

1. **Filing.** `tickets` creates one ticket per slice of the merged design, adopting any that already exist; a quickfix is a single standalone ticket.
2. **Working.** Every PR names its ticket in its `Ticket:` field, and no merge ever closes a ticket.
3. **Finishing.** `closeout` closes each ticket once its PRs have merged and a human confirms its work is done; once every slice is finished and a human confirms the spec's acceptance criteria, it opens the archive PR that closes the parent.
4. **Dropping.** `abandon` closes work that won't be finished as *not planned*, keeping or reverting whatever has merged.
5. **Status.** `list` works out every status from GitHub and git; ADP keeps no state of its own.

Everything else in this section is detail behind these five rules. A change to ticket management that would make any of them false has to justify it (Principle 1).

### Tickets

- **Tickets are thin.** No spec or design text duplicated into the issue body. A ticket exists to signal that work is happening, for planning, assignment and visibility — the durable record is the linked git artifacts.
- **Three kinds of issue.** A *parent work item* stands for a whole change. A *slice ticket* is a sub-issue of the parent, one per slice. A *quickfix ticket* is deliberately standalone — never a sub-issue of a parent. That's the structural difference that separates fast-path work from the full flow's slice tickets, visible from the tracker itself with no extra bookkeeping.
- **Hierarchy and dependencies are native GitHub features, not a custom convention:** parent/sub-issue links for the work-item → slice-ticket relationship, and native `blocked-by`/`blocking` dependencies between slice tickets. `gh issue create` sets them with `--parent`, `--blocked-by` and `--blocking`; `gh issue edit` uses `--parent`, `--add-blocked-by` and `--add-blocking`.
- **Issue type:** `Task` (GitHub's built-in type), for parent work items as well as slice and quickfix tickets, unless the setup checklist (§8) picks custom types. What distinguishes a parent from its tickets is the sub-issue link, not the type. A parent may itself be a sub-issue of a larger initiative, such as an epic or a roadmap item. ADP doesn't read or manage anything above the parent.
- **One ticket per slice** (Principle 5). `tickets` reads the merged `design.md` and creates one sub-issue of the parent per slice, with each slice's `Blocked by:` realized as native dependencies. It designs nothing itself: the slice breakdown was already reviewed and merged as part of the design (Principle 4). A change still gets a parent and a slice ticket even when the design has a single slice. The extra issue is cheap, since `tickets` creates it, and treating the parent as the ticket would need special cases in `closeout`, `abandon`, `ensure-ticket` and `list`. Work that is really one ticket's worth with no decisions in it belongs on the fast path, and `spec`'s interview checks for that up front (§7).
- **Existing tickets are always a valid starting point** (Principle 8). A parent work item doesn't have to be created by `spec` — a plain issue filed by a program manager or another function is a legitimate parent; `spec` attaches to it rather than assuming it must create one. The one exception: `spec` never adopts an issue that any PR's `Ticket:` field already references, since that issue is already carrying work — usually a quickfix being moved to the full flow (Stopping, below). Likewise, `ensure-ticket` (§7) looks for an existing issue before creating one — a sub-issue of the parent whose `Slice:` line has the given id, or, for a quickfix, an issue number the developer names — and brings it up to shape (type, body lines, parent/dependency links) if it isn't already, rather than leaving a mismatched issue in place.
- **Recommended parent work item template** — the change's intent, especially useful when a parent work item is filed by a non-engineer rather than through `spec`:

  ```markdown
  ## Problem
  ## Proposed outcome
  ## Affected users and systems
  ## Constraints
  ## Open questions
  ```

  Not required — `spec`'s interview covers this ground when a parent work item starts bare — but a good shape to reach for when capturing intent ahead of a full spec. `spec` copies it into the Intent section of `spec.md` (§4).
- **Slice ticket body**, minimally:

  ```markdown
  Spec: products/checkout/docs/changes/active/104-checkout-flow/spec.md
  Design: products/checkout/docs/changes/active/104-checkout-flow/design.md
  Slice: S2
  ```

  The ticket's title is the slice's title. The paths point at `active/`; once the change is archived they're stale, but the archive path is predictable (swap `active/` for `archive/`) and the tickets are closed by then. A quickfix ticket's body is free-form — whatever describes the change — since there's no spec or design to link.
- **A quickfix ticket is preferably created before the work starts,** but that order isn't enforced. Running `quickfix` afterward to backfill tracking for something already implemented is equally valid.
- **Who's working on a ticket is shown by its GitHub assignee, and ADP doesn't enforce it.** `implement` warns before starting on a ticket that is assigned to someone else or already has an open PR, and adds the current user as an assignee once the plan is approved (§7). Claiming isn't atomic — GitHub allows several assignees, and two sessions starting within seconds of each other could both pass the check. That risk is accepted: the window is small, and the worst case is two open PRs for one ticket, which `closeout` stops on and names.

### PRs and the `Ticket:` field

- **PR template**, installed once via the setup checklist (§8), at `.github/pull_request_template.md`:

  ```markdown
  ## Metadata
  Ticket: #<num>    <!-- or: none -->

  ## Description
  ```

  A PR names exactly one ticket, chosen by what the PR does:

  | PR | `Ticket:` |
  |---|---|
  | Implementation | Its slice or quickfix ticket |
  | Revert (from `abandon`) | The ticket of the PR it reverts |
  | Spec, design, archive, and any later amendment to the spec or design — including one `implement` proposes | The parent work item |
  | Work outside ADP — dependency bumps, CI tweaks, other chores nobody needs to track | `none` |

  Work that spans two slices is split into one PR per slice. If it can't be split, the slices were drawn wrong, and a design amendment merges them. A PR whose field is `none`, or that has no field at all — bot PRs such as Dependabot's don't use the template — is outside ADP, and every skill ignores it. `none` is for work nobody needs to track. Anything that does need tracking gets a quickfix ticket.

  Skills find a ticket's PRs by this field, never by a text search of a PR's body or by GitHub's own PR-to-issue linking — both either miss non-closing references entirely or only track PRs that were never supposed to auto-close anything. They parse it exactly — the `Ticket:` line's issue number must equal the ticket's, so `#10` never matches `#107`. A small, deliberately structured field is also just harder for a developer to accidentally lose than free text they'd have to remember to type correctly. A PR missing the field is invisible to `closeout`; the review guide (§8) checks for it.
- **Record PRs vs. implementation PRs.** A PR whose changed files are all *records* — anything inside a change folder (spec, design), an ADR in any `<docs>/adr/`, or any `<docs>/glossary.md` — is a record PR. A PR that changes any other file is an implementation PR. The check is mechanical, from the PR's list of changed files (`gh pr view --json files`), never a judgment call. Only implementation PRs count as delivered work: `closeout` requires at least one merged one that hasn't been reverted before a ticket can close as complete, and `abandon` only offers keep-or-revert for implementation PRs and ignores record PRs when deciding whether a ticket's code remains (Status, below). Open record PRs still count as in-flight work, since they may be worth finishing or salvaging.
- **Revert PRs.** A merged PR whose description has a `Reverts #<N>` line marks PR N as reverted. The revert PR is not itself delivered work, even though it changes code: it never counts as one of a ticket's merged implementation PRs. The line is parsed exactly, like `Ticket:`, so `#10` never matches `#107`. `abandon`'s revert PRs carry it (Abandoning, below), and a revert written by hand must too.

### Closing keywords

- **No implementation PR ever uses a closing keyword.** `Closes`/`Fixes`/`Resolves` would let a developer's belief that a fix is "just one PR" auto-close the ticket the moment that PR merges — but review can turn a believed-atomic fix into two PRs, and PRs can merge in a different order than they were authored, so no implementation PR can be safely trusted to know it's the last one. Every PR instead names its ticket in the `Ticket:` field, and every ticket is closed by `closeout` or `abandon`, checked explicitly rather than inferred from a merge event.
- **Two kinds of PR do use a closing keyword.** One is a standalone ADR's PR (§4), whose issue exists only to give the ADR its number. It's a record PR, so the rule above never covered it, and it's the issue's only PR by construction. The other is the archive-move PR `closeout` creates (`Closes #<parent>`). The reason for the rule above doesn't apply to it: `closeout` only creates it once every slice is finished (§4), so it is the last PR by construction. Letting its merge do the close means git and the tracker change together, with the human merge as the gate. A forgotten PR leaves the parent open, which is accurate — the change isn't finished until its git cleanup lands — and `list` flags it (Status, below). GitHub honours closing keywords only on PRs merged into the default branch, which these always target.

  `abandon`'s cleanup PRs don't get this exception, and the reason is a GitHub limitation, not a design choice. A closing keyword has no way to specify a close reason: GitHub always records an issue closed by `Closes #<num>` as *completed*, never *not planned*. Abandoned work always closes as *not planned* (Status, below), so `abandon` closes issues itself, and its PRs carry only the `Ticket:` field. The cost is a window in which an issue is closed while its folder is still in `active/`; `list` catches that if the PR is never merged. If GitHub ever lets a closing keyword set the close reason, `abandon` could close through its cleanup PR like `closeout` does (§9).

### Keeping the tracker in sync with `design.md`

After a design amendment, re-running `tickets` brings the tracker back in line with `design.md`:

- it creates issues for new slices;
- it updates existing tickets whose slice's title or `Blocked by:` changed, adding and removing dependency edges to match — only edges between tickets of the same parent, so a dependency added by hand on another change's ticket is left alone;
- it never closes an issue.

Two conditions mean the tracker and a merged `design.md` disagree. Each is defined once here; the skills that detect it react as shown:

| Condition | `tickets` | `list` | `closeout` |
|---|---|---|---|
| **Unticketed slice** — a slice that isn't marked dropped and has no ticket | Creates the ticket | Flags it | Won't create the archive PR (Stopping, below) |
| **Open dropped slice** — a slice marked dropped whose ticket is still open | Reports it and tells the human to run `abandon` on the ticket | Flags it | Won't create the archive PR (Stopping, below) |

### Status

GitHub gives an issue only two states, open and closed, plus a close reason. ADP doesn't add labels or its own fields to fill the gap, because every state it needs can be worked out from facts GitHub and git already keep: native dependencies, the PRs whose `Ticket:` field names the ticket, the close reason, and the change folder.

**Ticket status.** `list <number>` reports it:

| Ticket | ADP status | Worked out from |
|---|---|---|
| Open | Blocked, naming the blockers | Native dependencies, with any blocker still open |
| Open | Ready to start | Every blocker closed, no PRs yet |
| Open | In progress | An open PR whose `Ticket:` names it |
| Open | Ready to close | No open PR, at least one merged implementation PR that hasn't been reverted — so `closeout`'s PR check would pass |
| Closed | Delivered | Closed as *completed* |
| Closed | Dropped, code kept, listing the PRs | Closed as *not planned*, with merged implementation PRs that haven't been reverted |
| Closed | Dropped, nothing kept | Closed as *not planned*, with no code remaining |

**Change status.** A change is active (folder in `active/`, parent open), waiting on its archive PR, or archived as `implemented`, `partially-implemented` or `abandoned`. Two in-between states are always flagged by `list`, since each means a PR nobody merged:

- **Archive PR waiting** — `closeout`'s archive PR is open and the parent is still open. Merge it.
- **Closed parent, active folder** — the parent is closed but its folder is still in `active/`: `abandon`'s archive PR was never merged. Merge it, or, if it was closed unmerged, re-run `abandon` on the parent to create it again.

Given a slice ticket, `list <number>` also shows its change's status. Given a parent, it shows the change's status and one line per slice. A quickfix has no change, so it shows only the ticket's line.

**Outcome: close reason and code remaining are two separate facts.**

- *The close reason records whether the work was delivered as designed.* Only `closeout` closes a ticket as *completed*. `abandon` always closes as *not planned*, even when it keeps some of the work's code.
- *Whether code remains is never read from a close reason.* It is always worked out from the ticket's PRs: merged implementation PRs that haven't been reverted (Revert PRs, above). Spec, design, ADR and glossary changes are the change's record, not delivered work.

A change's archive status follows from both, over all of its slice tickets: `implemented` if every ticket closed as *completed*; `abandoned` if none of the change's code remains on the default branch; `partially-implemented` otherwise — some of it shipped, the rest was dropped. A slice dropped with its code kept makes the change `partially-implemented`, whether `closeout` or `abandon` archives it later. Because only implementation PRs count, a ticket whose only merged PRs are records — e.g., a design amendment — can never close as *completed*, and a spec can never be archived as `partially-implemented` without code having actually shipped.

A parent's close reason only says which skill ended the change. `closeout`'s archive PR closes it as *completed*, even when the status is `partially-implemented`, because a closing keyword can't record anything else, and `abandon` closes it as *not planned*. The spec's `status` is the full record of the outcome. So GitHub can show *not planned* on a ticket whose code shipped; `abandon`'s comment on the ticket lists the kept PRs so nobody has to guess. That comment is a note for people reading GitHub; `list` never parses it, since a comment can be edited or deleted.

**Blocked tickets wait for `closeout`.** Slices build on each other — a walking skeleton blocks the slices that widen it — so most changes have a dependency chain, with parallel branches where slices are independent. Any unblocked ticket can be picked up by any developer or agent. A blocked ticket's work starts once every blocker is closed. Because only `closeout` closes slice tickets, each link in a chain waits for someone to run it, not just for the blocker's PRs to merge. That wait is kept short by making it visible rather than by loosening the rule: `list` shows which open tickets are ready to close, `implement` reminds the developer to run `closeout` once they believe a slice is finished, and `implement` stops on a ticket whose blockers are still open (Stopping, below). Usually the same developer implements a chain's consecutive slices, so the person asked to confirm a blocker is complete is usually the one who did it.

**A closed ticket stays closed.** A defect found after `closeout` closed a ticket — or after its change was archived — is new work. It becomes a quickfix, or a new change if it's bigger, and its issue mentions the old ticket so GitHub cross-links them. Reopening would put an open ticket under an archived change, or under a closed parent, which no skill expects. Keeping closed tickets closed means ADP never has to handle that state.

### Closing (`closeout`)

`closeout` exists because nothing else in this protocol can reliably observe a PR being merged — a merge can happen through `gh`, the GitHub web UI, or auto-merge, with no ADP skill in the loop at that moment. So no implementation PR ever tries to guess whether it's "the last one"; closing is always a separate, deliberate, re-runnable check instead.

It takes a change (parent work item) or a quickfix ticket, never a slice ticket. One run:

1. **Closes finished tickets.** For each of the change's open tickets, or the quickfix ticket, it finds the PRs that name it in `Ticket:` and checks for no open PR and at least one merged implementation PR that hasn't been reverted. That check is necessary but not sufficient: between one PR for a slice merging and the next one opening, an unfinished slice looks exactly like a finished one. So when it passes, the human confirms the ticket's work is actually complete, and only then does `closeout` close it as *completed*.
2. **Archives the change once nothing is left.** For a change, once every slice in `design.md` is finished (§4), it checks that some of the change's code remains; if none does, nothing shipped, and the change belongs to `abandon` instead. Otherwise it shows the acceptance criteria from `spec.md` and asks the human to confirm the change as a whole meets them — slices can each pass and still leave a gap between them. Confirmed → it creates the archive-move PR: moves the change folder to `<docs>/changes/archive/`, sets the spec's `status` (`implemented` or `partially-implemented`, Status above), and carries `Closes #<parent>`, which closes the parent when a human merges it. Archiving is just what happens once nothing is left to wait on, not a separate step with its own trigger to remember; the human only has to merge the PR, and `list` flags it if they don't.

**A stop blocks only what it's about.** A ticket that isn't ready, or that the human says isn't complete, is left open, and the run moves on to the next ticket — one unfinished slice never keeps a finished one from closing. A condition on the change as a whole blocks only the archive PR. At the end, `closeout` reports every condition it hit (Stopping, below).

Even a one-line quickfix needs a `closeout` run to close its ticket, not just a merge. That cost is accepted deliberately in exchange for never depending on a developer correctly guessing, before review happens, whether their fix will stay a single PR.

### Abandoning (`abandon`)

`abandon` is `closeout`'s counterpart for work that won't be finished. It takes a parent work item (drop the whole change), a slice ticket (drop one slice while the change continues), or a quickfix ticket. One run:

1. **Stops on open PRs.** If any PR naming the target's tickets — or, for a parent, the parent itself — is open, it stops and lists them. It never closes a PR itself, since some of that work may be worth salvaging.
2. **Keep or revert.** For each ticket with merged implementation PRs not yet reverted, the human chooses keep or revert; record PRs are ignored. Revert → it creates a revert PR for each such PR via `gh pr revert`, each carrying `Reverts #<N>` and `Ticket: #<ticket>`, and stops until they're merged. Removing shipped code always goes through revert PRs a human reviews, never silently. If a revert won't apply cleanly because later work built on it, `gh pr revert` fails and `abandon` leaves the fix to the human.
3. **One confirmation of the whole plan.** Before confirming, it warns about two consequences: when an abandoned slice blocks others, those slices will look unblocked once it closes even though their prerequisite never landed; and when a single slice is dropped, the spec and design may now promise more than will be delivered, which a normal PR can amend.
4. **Closes and archives.** It closes each ticket directly as *not planned*, with a comment listing any kept PRs. For a parent, it closes the parent as *not planned* too, and, if its spec is on the default branch, creates the archive-move PR with `status: abandoned` or `partially-implemented` (Status, above) and no closing keyword (Closing keywords, above). The archive PR's description lists each slice's outcome — kept, reverted, or never started — and every ADR the change produced (`<parent>-*.md` in any `<docs>/adr/`). Those ADRs stay `accepted`; if a decision no longer holds, a later ADR supersedes it (§8). Abandoning a single slice ticket never archives — `closeout` or a later `abandon` of the parent does.

A change's kept code can come from a slice kept during an earlier single-slice `abandon`, a slice kept while abandoning the parent itself, or a slice that `closeout` finished normally before the rest was dropped. All three are visible from current state, so `abandon` keeps nothing between runs. Re-running it on a closed parent whose folder is still in `active/` — `abandon`'s own archive PR was closed unmerged — creates the archive PR again.

`abandon` is a separate skill rather than a `closeout` mode because it's the one skill that can remove shipped code: keeping it separate means no routine `closeout` run can ever reach a revert, and each skill's instructions stay focused on one flow. What the two share lives in the bundle's `references/` and `scripts/` (§7, Packaging).

### Switching paths

Neither path converts into the other. When a quickfix turns out to need the full flow — review finds it's more than one ticket's worth, or it involves an ADR-worthy decision — the developer runs `abandon` on the quickfix ticket, keeping or reverting anything already merged, and then starts `spec`, naming the old ticket so the new parent mentions it. Going the other way, a change that turns out to be quickfix-sized is dropped with `abandon` on its parent and restarted with `quickfix`; that should be rare, since `spec`'s interview suggests `quickfix` before any parent exists. Switching paths always means ending the old work item and starting a new one. Nothing is re-parented, so neither path ever has to handle an issue that started life as the other kind.

### Stopping

When `spec`, `tickets`, `implement`, `closeout` or `abandon` can't finish, it never just fails. It stops before changing anything that isn't confirmed. It then says which condition below it hit, names the specific tickets, PRs or slices involved, and lists that condition's options, so the developer knows exactly what to do before re-running. Every one of these skills decides from current state and keeps nothing between runs, so re-running after any option is always safe. This table is the complete list of reasons these skills stop. A new stop condition is added here, with its options, or not at all.

The *Blocks* column says what a stop holds up. Most stop the whole run; `closeout`'s stop only one ticket's close or only the archive PR (Closing, above).

| Skill | Stops when | Blocks | Options |
|---|---|---|---|
| `spec` | The existing issue to adopt as the parent is already referenced by a PR's `Ticket:` field | The run | Run `abandon` on that issue, then re-run `spec` without it, naming it as the ticket the change replaces. Or, if it's really a quickfix, finish it on the fast path. |
| `tickets` | The design isn't merged: no `design.md` in the change folder on the default branch | The run | Merge the design PR, then re-run. |
| `tickets` | The change is over: its parent is closed, or its folder is in `archive/` | The run | Nothing to create. New work becomes a quickfix or a new change (Status, above). |
| `implement` | One of the ticket's blockers is still open | The run | Run `closeout` on each blocker's change or quickfix. A blocker outside ADP is closed by whoever owns it. |
| `implement` | The ticket is closed | The run | A closed ticket stays closed. File a quickfix, or a new change, that mentions it. |
| `closeout` | It's given a slice ticket rather than its change | The run | Re-run on the parent it names. |
| `closeout` | A ticket has an open PR | That ticket | Merge it or close it, then re-run. |
| `closeout` | A ticket has no merged implementation PR that hasn't been reverted (record and revert PRs don't count) | That ticket | Implement it (`implement`), or drop it (`abandon` on the ticket). |
| `closeout` | The human says a ticket's work isn't complete | That ticket | Open the remaining PRs, then re-run; or drop the rest (`abandon` on the ticket, keeping what merged). |
| `closeout` | An unticketed slice (Keeping the tracker in sync, above) | The archive PR | Run `tickets` to create its ticket; or mark it dropped in a design amendment PR (§4). |
| `closeout` | An open dropped slice (Keeping the tracker in sync, above) | The archive PR | Run `abandon` on the ticket. |
| `closeout` | No code remains from any of the change's tickets | The archive PR | Run `abandon` on the parent; nothing shipped, so there is nothing to close out. |
| `closeout` | The human says the spec's acceptance criteria aren't met | The archive PR | Add a slice for the gap in a design amendment PR, run `tickets`, implement it, then re-run. Or, if the criteria asked for more than the change should deliver, amend them in `spec.md` by a normal PR, reviewed like the spec was, then re-run. |
| `closeout` | The archive PR is already open | The archive PR | Merge it. If it was closed unmerged, re-run to create it again. |
| `abandon` | The target is a closed slice or quickfix ticket, or a closed parent with no folder left in `active/` | The run | Nothing to abandon. To remove code that already shipped, file a quickfix. |
| `abandon` | A PR referencing the target (its tickets, or the parent itself) is open | The run | Merge it and re-run, which may change keep-or-revert choices. Or close it, first moving any work worth salvaging to a PR for another ticket. |
| `abandon` | Revert PRs it created are waiting to merge | The run | Merge them, then re-run. |
| `abandon` | `gh pr revert` fails because later work built on the PR | The run | Write the revert by hand as a PR with `Reverts #<N>` and `Ticket: #<ticket>`, merge it, and re-run; or choose keep for that PR instead. |
| `abandon` | The human declines the plan | The run | Nothing was changed. Re-run with different choices whenever ready. |

`implement`'s other two checks — the ticket is assigned to someone else, or already has an open PR — are warnings, not stops: it names them and asks whether to continue, since taking over or pairing on a ticket is sometimes intended.

The stops are also the test cases for the shared `scripts/` (§7, Packaging). Each one is a state the scripts must detect and report, which keeps the decision logic in tested code rather than in prose an agent re-interprets on every run.

Repo/org provisioning is deliberately not in this table — see §8.

---

## 6. Lifecycle

```mermaid
flowchart TD
    Idea(["Idea<br/>(or an existing parent issue)"]) --> Spec["`**spec**<br/>interview, then spec.md:<br/>intent, specification, acceptance<br/><i>creates the parent issue if needed,<br/>after confirmation</i>`"]
    Spec --> SpecReview[/"Human reviews &amp;<br/>merges spec PR"/]
    SpecReview --> Design["`**design**<br/>technical interview, then design.md:<br/>design, test seams, slices<br/><i>ADRs and glossary terms,<br/>same PR</i>`"]
    Design --> DesignReview[/"Human reviews &amp;<br/>merges design PR<br/><i>including the slice breakdown</i>"/]
    DesignReview --> Tickets["`**tickets**<br/>one sub-issue per slice,<br/>blocked-by edges from design.md,<br/>via **ensure-ticket**`"]
    Tickets --> TicketsConfirm[/"Human confirms the<br/>issues before they're written"/]
    TicketsConfirm --> Implement["`**implement**, per unblocked slice ticket<br/>plan mode, then TDD at the agreed seams<br/><i>PR carries 'Ticket: #num' —<br/>never a closing keyword</i>`"]
    Implement --> ImplReview[/"Human reviews &amp;<br/>merges the slice's PR(s)"/]
    ImplReview -.->|not yet built| Verify["`future **verify** gh-aw review<br/><i>advisory only, never auto-merge</i>`"]
    ImplReview --> Closeout["`**closeout**<br/>for each ticket, checks whether<br/>≥1 implementation PR is merged<br/>and not reverted, and no PR is open`"]
    Closeout -->|not ready| Report["Reports why, left alone —<br/>safe to run again later"]
    Closeout -->|PR check passes| ConfirmDone[/"Human confirms the<br/>slice is complete"/]
    ConfirmDone -->|not complete| Report
    ConfirmDone -->|complete| CloseIt["Closes the ticket<br/><i>its dependents are now unblocked</i>"]
    CloseIt -->|once every slice ticket<br/>under the parent is closed| AcceptConfirm[/"Human confirms the spec's<br/>acceptance criteria are met"/]
    AcceptConfirm -->|not met| Report
    AcceptConfirm -->|met| Archive["`Same **closeout** pass creates the<br/>archive-move PR: folder to archive/,<br/>spec status: implemented (or<br/>partially-implemented if a slice<br/>was abandoned), 'Closes #parent'<br/><i>if no code remains at all,<br/>points to abandon instead</i>`"]
    Archive --> ArchiveReview[/"Human reviews &amp;<br/>merges archive PR<br/><i>merge closes the parent</i>"/]
    ArchiveReview --> Done(["Done"])
```

### Fast path — small, single-ticket, decision-free changes

```mermaid
flowchart TD
    Change(["Small, single-ticket,<br/>decision-free change<br/>(or an existing plain issue)"]) --> Quickfix["`**quickfix**<br/>ensures a standalone ticket exists,<br/>via **ensure-ticket**<br/><i>preferably before implementation starts —<br/>not enforced; may equally well run<br/>after, to backfill tracking</i>`"]
    Quickfix --> Implementation["`Implementation — ad hoc or via **implement**<br/><i>however many PRs it actually takes —<br/>an outcome, not chosen up front</i>`"]
    Implementation --> Review[/"`Human reviews &amp; merges each PR<br/>— none carry a closing keyword; every<br/>PR's template records 'Ticket: #num'.<br/>Also confirms: one ticket's worth, no ADR-worthy<br/>decision — otherwise, bounce to the full flow`"/]
    Review --> Closeout["`**closeout**<br/>checks: any open PR referencing<br/>the ticket? Any implementation<br/>PR merged and not reverted?`"]
    Closeout -->|not ready| Report["Reports why, stops —<br/>safe to run again later"]
    Closeout -->|PR check passes| Confirm[/"Human confirms the work<br/>is complete"/]
    Confirm -->|not complete| Report
    Confirm -->|complete| CloseDirect["Closes the ticket"]
    CloseDirect --> Done(["Done"])
```

### Abandoning work — a whole change, one slice ticket, or a quickfix

```mermaid
flowchart TD
    Drop(["Work that won't be finished:<br/>a parent work item, one<br/>slice ticket, or a quickfix"]) --> Abandon["`**abandon**<br/>any open PR referencing<br/>the target?`"]
    Abandon -->|yes| Stop["Lists them and stops —<br/>human closes or salvages them,<br/>then re-runs"]
    Abandon -->|no| Choose[/"For each ticket with merged,<br/>unreverted implementation PRs,<br/>human chooses keep or revert"/]
    Choose -->|any revert| Reverts["Creates revert PRs<br/>('Reverts #N', 'Ticket: #num')"]
    Reverts --> RevertReview[/"Human reviews &amp; merges<br/>the reverts, then re-runs"/]
    Choose -->|all kept, or<br/>nothing merged| Confirm[/"Human confirms the plan:<br/>each issue's close reason<br/>and the archive PR"/]
    Confirm --> Close["Closes issues directly as<br/><i>not planned</i>, noting any<br/>kept code on the ticket"]
    Close --> NeedsCleanup{"Change folder<br/>to archive?"}
    NeedsCleanup -->|"no (single slice,<br/>quickfix, or spec<br/>never merged)"| Done(["Done"])
    NeedsCleanup -->|yes| Cleanup["Creates archive PR<br/>(status: abandoned or<br/>partially-implemented) —<br/>no closing keyword"]
    Cleanup --> CleanupReview[/"Human reviews &amp;<br/>merges it"/]
    CleanupReview --> Done
```

---

## 7. Skill set

### Full lifecycle

| Skill | Input | Output | Human checkpoint |
|---|---|---|---|
| `spec` | A conversation, an idea, or an existing parent issue; the change's scope, chosen by the developer, or none (§4); optionally, an abandoned quickfix ticket the change replaces | Refuses to adopt an existing issue that any PR's `Ticket:` field references, and stops (§5, Stopping). Interviews to fill gaps (below), then writes `<docs>/changes/active/<parent>-<slug>/spec.md` — intent, specification, acceptance criteria — plus glossary updates, in one PR. Creates the parent work item issue only if one doesn't already exist. When it replaces a quickfix ticket, the new parent's body mentions it (e.g. `Replaces #57`), which GitHub shows on both issues as a cross-reference, and its Problem section starts from that ticket's description | Confirmation before creating the parent issue; PR merge |
| `design` | Approved spec | Interviews on the technical approach (below), then writes `.../design.md` — design, test seams, slices with ids and dependencies — plus new `<parent>-<slug>.md` ADR files (slugs unique within the change, `status: accepted`), each in its own scope's `<docs>/adr/` — the change's scope unless `design` proposes another, noted in the PR description (§4) — and glossary updates, in one PR. May amend `spec.md` in the same PR | PR merge |
| `tickets` | A change whose design is merged | Reads the slices from `design.md` and, for each slice not marked dropped, invokes `ensure-ticket` (below) with the slice's title, id, parent, and `Blocked by:` edges. That creates tickets for new slices and brings existing ones in line with any amendment; it reports each open dropped slice and never closes an issue (§5, Keeping the tracker in sync). Re-runnable after a design amendment | In-session confirmation of the whole set of issue creations and edits, before any `ensure-ticket` calls |

### Fast path

| Skill | Input | Output | Human checkpoint |
|---|---|---|---|
| `quickfix` | A small, single-ticket, decision-free change — a description, or an existing plain issue | Ensures a standalone ticket exists, via `ensure-ticket` (below). Implementation from there is ad hoc or via `implement`, in whatever PRs it takes. `closeout` (below) is what actually closes the ticket | Ticket creation follows `ensure-ticket`'s own checkpoint; PR review confirms eligibility (§8) |

### Shared

| Skill | Input | Output | Human checkpoint |
|---|---|---|---|
| `ensure-ticket` | A title; for a slice, the parent work item, change folder, slice id and `blocked-by` issues; for a quickfix, a description or an existing issue number | Creates the issue (type `Task`, body lines per §5, given parent/dependencies) only if none already satisfies the slot — a sub-issue of the parent with the same `Slice:` id, or the quickfix issue named (Principle 8). If an existing issue satisfies the slot but isn't yet in the right shape — wrong type, missing body lines, missing parent links, or dependency links to sibling tickets that don't match the slice's `Blocked by:` — brings it up to shape rather than leaving it as found | In-session confirmation before creating a new issue or editing an existing one to match — asked directly when reached via `quickfix`; already covered by `tickets`' single batched confirmation when reached as part of a decomposition |
| `implement` | A slice ticket or a quickfix ticket | Stops if the ticket is closed or any of its blockers is still open, and warns if it's assigned to someone else or already has an open PR (§5, Stopping). Otherwise reads everything the ticket links to — spec, design, the slice, the relevant glossaries and ADRs, and whatever `CLAUDE.md`/`AGENTS.md` covers the touched code — then works out the implementation in the agent's plan mode. Once the plan is approved, adds the current user as an assignee — never removing anyone — then builds it test-first at the design's seams, and opens a PR carrying `Ticket: #<ticket>` — never a closing keyword (§5). More PRs if review splits the work. Ends by reminding the developer to run `closeout` on the ticket's change, or on the quickfix ticket, once they believe its work is complete | The plan, reviewed in-session before any code is written — its approval also covers the self-assignment; PR merge |
| `closeout` | A change (parent work item) or a quickfix ticket, by name/number — never a slice ticket | Closes each of the change's tickets, or the quickfix ticket, as *completed* once no PR naming it is open, at least one implementation PR has merged and not been reverted, and the human confirms its work is complete. Once every slice is finished and the human confirms the spec's acceptance criteria are met, creates the archive-move PR, whose `Closes #<parent>` closes the parent when merged. A ticket that isn't ready blocks only its own close, never another's. Procedure: §5, Closing | Human confirmation that each ticket's work is complete before closing it; confirmation that the spec's acceptance criteria are met before creating the archive PR; the archive PR's merge, like any other PR's |
| `abandon` | A parent work item (drop the whole change), a slice ticket (drop one slice while the change continues), or a quickfix ticket, by number | Stops while any PR naming the target is open. For each ticket with merged implementation work, the human chooses keep or revert; reverts go through revert PRs. Then closes each issue as *not planned* and, for a parent whose spec is on the default branch, creates the archive-move PR with no closing keyword. Procedure: §5, Abandoning | Keep-or-revert choice for each ticket with merged work; one confirmation of the whole plan before closing any issue or creating the archive PR; the normal merge of every revert and archive PR |

### Utility

| Skill | Input | Output | Human checkpoint |
|---|---|---|---|
| `list` | Nothing, or one issue number | With a number: the ADP status of that one ticket, parent or quickfix, open or closed (§5, Status). With nothing: every open change (parent work item, with its slice tickets' progress, which are unblocked, and which are ready to close) and open standalone quickfix ticket in the tracker — mainly to supply the change/quickfix name most other skills need as input. Flags every change waiting on an archive PR, every closed parent with an active folder (§5, Status), and every unticketed slice and open dropped slice (§5, Keeping the tracker in sync) | None — read-only |

### Interviewing (`spec` and `design`)

`spec` and `design` both start with an interview, and both follow the same discipline, written once in the bundle's `references/` (Packaging, below):

- **Ask until the open questions are resolved, one decision at a time**, preferring questions the codebase can't answer. Skip anything the conversation has already settled — when the discussion happened before the skill was invoked, the interview only fills gaps, and may be empty.
- **Hold terms to the glossaries.** When someone uses a term that conflicts with a glossary definition, say so at once ("the glossary defines *cancellation* as X, but you seem to mean Y — which is it?"). When a term is settled, add or update it in the right glossary (§4) in the same PR. A glossary holds definitions, what to call a thing and what to avoid calling it, and relationships between terms — never implementation detail.
- **Record decisions as they're made.** In `design`, a decision significant enough to outlive the change becomes an ADR in that PR, not in a later cleanup.

`spec`'s interview is about the problem and the behavior: who it's for, what they can do afterward, what's out of scope, how anyone will know it's done. It also checks early whether the work is one ticket's worth with no decision that would warrant an ADR. If so, it suggests `quickfix` instead (Principle 9), and the developer decides. `design`'s is about the approach: alternatives, the seams to test at, what each slice delivers, and what blocks what.

### Slicing (`design`)

`design` writes the slice breakdown, and the design PR is where it's reviewed — the granularity, what each slice delivers, and the dependency edges. The rules, also in the bundle's `references/`:

- **Vertical by default.** Each slice is a narrow but complete path through every layer the change touches, and is demoable or verifiable on its own.
- **One agent session per slice.** A slice that won't fit in one fresh context window is split.
- **Foundation first.** The first slice is usually a walking skeleton — the thinnest end-to-end path — or a foundation every other slice needs; the rest widen it.
- **Wide refactors are the exception.** A mechanical change whose blast radius spans the codebase is sequenced expand → migrate (in batches, each its own slice) → contract, not forced into vertical slices.
- **Real dependencies only.** A slice is blocked only by slices that genuinely gate it, so independent slices can run in parallel.

The slice breakdown is part of the design, not an afterthought on the tracker: it's reviewed line by line in the PR, and `tickets` only maps it onto issues.

### Implementation (`implement`)

A slice is sized so that one agent session can implement it, so its detailed plan doesn't need to outlive that session. `implement` works out the plan in the agent's plan mode and a human reviews it before any code is written — the same checkpoint a persisted plan file would have given, at the moment it's actually useful. What persists is what matters later: the slice definition in `design.md` (the what and how of the slice, approved before implementation), the PR and its description (what was actually done), and ADRs for any decision significant enough to outlive the change. If implementation shows that a slice is wrong — too big, missing a dependency, or a new slice is needed — `implement` proposes a design amendment as its own small PR rather than silently diverging; after it merges, `tickets` picks up any new slice.

On the fast path, `implement` works the same way from a quickfix ticket, with the ticket's description in place of a spec and design. A developer may equally do the work by hand.

### Packaging

ADP ships as a single bundle — e.g., a Claude Code plugin — installed as a whole. Installing an individual skill on its own isn't supported, because the skills depend on each other's artifacts: `tickets` and `implement` read the slice format `design` writes, `closeout` relies on the ticket shape `ensure-ticket` guarantees, `spec` and `design` share one interviewing discipline, and every PR-inspecting skill depends on the `Ticket:` field (§5).

```text
adp/
  <manifest>              e.g. plugin.json
  skills/
    spec/SKILL.md
    closeout/SKILL.md
    ...                   one directory per skill in this section
  references/             instructions shared by several skills
  scripts/                shared mechanical operations, mostly `gh` calls
```

Each skill stays focused on its own flow and points to shared material by relative path (e.g., `../../references/...`) rather than repeating it. What's shared:

- **`references/`** — procedures and rules more than one skill follows, written once. For example: the interviewing discipline and glossary format (`spec`, `design`); the slicing rules and slice format (`design`, `tickets`, `implement`); finding a ticket's PRs by the `Ticket:` field, creating the archive PR, deciding what to do from current state on a re-run, and the stop conditions with their options (the skills in §5, Stopping).
- **`scripts/`** — the mechanical GitHub operations behind those procedures, as tested scripts rather than prose an agent must reproduce correctly each time. For example: listing PRs by `Ticket:` field, classifying a PR as record or implementation from its changed files (§5), checking PR and issue state, reading the slices from a `design.md`, creating issues with their type, parent and dependency links, and working out a ticket's ADP status (§5, Status). That last script is the single place ticket status is worked out, so anything else that needs it later, such as a GitHub Projects workflow (§9), calls it rather than reimplementing it.

The scripts require the GitHub CLI (`gh`) at a version that supports issue types, sub-issues and dependencies (§5); the setup checklist (§8) confirms it.

---

## 8. Supporting documents (human-run, not skills)

Not everything in this protocol is a skill. Two things are checklists a human works through directly, because what they cover either needs admin permissions no skill should hold (Principle 3) or needs judgment no automated mechanism can enforce.

### Setup checklist

Provisioning a repository or organization for this protocol needs admin-level actions — configuring org issue types, branch protection, Actions permissions for a future `verify` workflow — that shouldn't be delegated to an agent regardless of convenience. A living document (e.g. `docs/adp-setup.md`), not a one-time note, since it's also what a human checks against when standing up a *new* repo under the same organization:

- Confirm GitHub as the tracker (already decided for this project).
- Install the ADP bundle (§7, Packaging), and confirm the GitHub CLI (`gh`) is installed at a version that supports issue types, sub-issues and dependencies.
- Review the org's configured issue types; adopt `Task` for parents and tickets, or choose custom types (§5).
- Confirm the monorepo's `<category>/<name>` scopes (§4) — e.g., `products/`, `libs/` — and that each scope has a `docs/` directory, plus a root `docs/` for work with no home scope.
- Configure branch protection / required reviews on the default branch, consistent with Principle 3 (no self-merge).
- Give agents least-privilege GitHub access. An agent runs with the developer's own `gh` credentials or a dedicated token. Either way, that identity needs write access to issues, PRs and branches, and nothing more. It has no admin rights, and it isn't on any branch-protection bypass list — otherwise branch protection doesn't stop an agent merging its own PR.
- Install the PR template (`.github/pull_request_template.md`) with its `Ticket:` metadata field — what `closeout` and `abandon` search on (§5).
- Leave GitHub's automatic closing of issues by merged PRs enabled. `closeout`'s archive PR closes the parent through `Closes #<parent>` (§5); with that setting off, merging it would leave the parent open indefinitely.
- When adopting ADP in a repository that already has history:
  - Existing ADRs stay where they are, under their existing names, and are referred to by those names. They aren't renamed. New ADRs follow ADP's naming (§4). When a new ADR supersedes an old one, the old file gets `status` and `superseded_by` frontmatter if it doesn't already have it.
  - Existing glossaries, or glossary-like files such as `CONTEXT.md`, move to `<docs>/glossary.md` for their scope (§4).
  - Work already in flight finishes the way it started. Anything that needs tracking from here on gets a quickfix ticket, backfilled if necessary (§5, Tickets). Only new changes start with `spec`.
- Confirm `CLAUDE.md`/`AGENTS.md` coverage per scope (or at the root), since `implement` sessions draw on it for context — and make sure it tells every agent to read the root `docs/glossary.md` and the glossary of each scope it works in (Principle 10). Without that instruction, a new agent or LLM starts without the vocabulary.
- (Later, optional) Install a `verify` `gh-aw` workflow once one exists — needs Actions permissions.

### Review guide

A checklist consulted during PR review, alongside whatever else a reviewer already checks.

- **Spec PRs.** The intent is captured, the behavior is described from the user's side in the glossary's terms, and the acceptance criteria would let anyone tell the change is done. No implementation decisions — those belong in the design.
- **Design PRs — slices.** Each slice is vertical (or a justified foundation or wide-refactor step), demoable or verifiable on its own, and small enough for one agent session. The first slice is a walking skeleton or foundation. Each `Blocked by:` is a real prerequisite, so independent slices can run in parallel. Slice ids are unique, and none from an earlier version of the design have been renumbered, reused or deleted — a slice that won't be built is marked `Dropped:` instead (§4).
- **Glossary.** New or changed terms are in the right glossary (§4), contain no implementation detail, and don't conflict with existing definitions.
- **ADR scope.** Check that each new ADR sits in the scope the decision actually governs (§4), not just the change's scope by default. If not, move the file — its name doesn't change.
- **ADR supersession.** When a design PR adds or edits an ADR, check whether it supersedes an existing one in *any* `<docs>/adr/`, not just its own directory. If so, update the existing ADR's `status` to `superseded` and `superseded_by` to the new ADR's `ADR-<parent>-<slug>` name, in the same PR. This is inherently manual and easy to miss; no currently defined mechanism catches a missed supersession automatically (see §9).
- **`Ticket:` field.** Every PR has it, naming exactly one issue — the right one for what the PR does (§5) — or `none` for untracked work. A PR that should name a ticket and doesn't is invisible to `closeout` and `abandon`. If `none` is covering work that should be tracked, ask for a quickfix ticket.
- **`quickfix` eligibility.** Confirm the change is one ticket's worth of work — nothing that should be split into slices — and involves no decision that would warrant an ADR. If either doesn't hold, don't merge it. The developer runs `abandon` on the quickfix ticket and starts the full flow with `spec`, naming the old ticket (§5, Switching paths).

---

## 9. Open questions / deferred

- **GitHub Stacked PRs for slice dependency chains.** Public preview as of this writing. Deferred — the default is sequential (a blocked slice waits for its blocker to close). Revisit only if that wait becomes a real bottleneck in practice, not preemptively.
- **`verify` automation.** The hook (spec and design stay at a live, resolvable path for the life of any open implementation PR) exists now; the actual `gh-aw` workflow, or similar mechanism, is deferred.
- **Automated ADR-supersession detection.** The review guide's manual check (§8) is currently the only mitigation for a missed `superseded_by` update. A `gh-aw` workflow that scans a new/edited ADR against the existing ADR corpus (every `<docs>/adr/`) and flags likely supersession candidates is plausible future work, in the same advisory-only spirit as `verify`.
- **`superseded_by` linking between specs for the same scope.** Deferred — archived changes are ordered by parent work item number, which is sufficient until there's a specific need to make a replacement relationship explicit.
- **Fully unattended `closeout`** (no human present to confirm at all — e.g., a scheduled run). The default always asks a human to confirm the work is complete before closing a ticket or creating the archive PR; skipping that entirely is a different, lower-stakes-tolerant scenario that is deferred.
- **Closing abandoned issues through the archive PR.** Blocked by GitHub, not deferred by choice: closing keywords always record *completed*, so `abandon` closes issues directly (§5). Revisit if GitHub adds a way for a closing keyword to set *not planned*.
- **An `adr` utility skill.** Next up, not deferred indefinitely. It would write a standalone ADR outside any change: create the issue that names it, draft the file from a shared ADR template, check every `<docs>/adr/` for ADRs it might supersede, and open the PR with `Closes #<issue>` (§4, §5). It would also list ADRs in acceptance order (§4, from `git log`). This needs research into ADR templates first. §4 defines the ADR's frontmatter but not its body, and `design` needs the same template.
- **Installing individual skills.** Deferred — ADP ships as one bundle (§7, Packaging). If single-skill installs become a real need, a build step can copy the shared `references/` and `scripts/` into each skill directory, with a CI check that the copies match.
- **GitHub Projects integration.** Deferred. Every ADP ticket status can be worked out from GitHub's own data (§5, Status), so a future Action can drive a Projects board's Status field from the same script `list` uses. Add labels or custom fields only if a Projects workflow turns out to need a signal that can't be worked out that way.
- **Duplicate slice tickets.** Deferred. Two sub-issues of one parent with the same `Slice:` id can only come from a hand-filed issue or two `tickets` runs racing, since `ensure-ticket` checks for a match before creating one. Detecting them is easy; the remedy isn't. Abandoning the duplicate closes it as *not planned*, which under the archive-status rule (§5, Status) would turn a fully delivered change into `partially-implemented`. Handling it needs a rule for which tickets count toward the status, so it isn't a stop condition yet.
- **Cross-change dependencies, ADP version markers, branch naming.** Deferred until real use needs them. Slice `Blocked by:` names only slices in the same change; a dependency on another change's slice can be added by hand as a native GitHub dependency, and ADP's skills treat it like any other blocker. Artifacts carry no ADP version, so a later format change will need a migration note rather than detection. Branch names are left to team convention.
- **Founding documents.** A project may start from documents written outside of ADP. A map like `ARCHITECTURE.md` stays outside ADP: agents read it through `CLAUDE.md`/`AGENTS.md`, and a standalone edit to it carries `Ticket: none`. A founding *spec* is different, and ADP has one example so far, its own `tools/adp/docs/adp.md`. Decide how to treat founding specs if the pattern recurs.
- **Multi-tracker adapters, formal verification-evidence schema, living/delta specs.** Explicitly out of scope until ADP has been run on real work and a concrete need appears.

---

## Appendix A: Inspirations and attributions

ADP synthesizes specific mechanics from several existing SDD/SDLC efforts examined during design, rather than inventing a methodology from scratch (§1). Noted here for acknowledgement and credit, not as a citation apparatus — ADP wasn't developed in a vacuum. This section is expected to grow as design continues.

- **Matt Pocock's skills** (`mattpocock/skills`) — the largest single influence on ADP's content: tracer-bullet vertical slices sized to one context window, with the wide-refactor expand/migrate/contract exception (`to-tickets`); blocking edges as native tracker links; the interview-first approach of `grill-with-docs`; the glossary discipline of `CONTEXT.md` and `domain-modeling` — definitions only, terms to avoid, conflicts called out on the spot, per-context files beside per-context ADRs; and agreeing test seams, as high and as few as possible, before implementation.
- **Addy Osmani's agent-skills** (`addyosmani/agent-skills`) — vertical slicing as the default task breakdown (`planning-and-task-breakdown`), and incremental implementation.
- **GitHub Spec Kit** — independently testable, prioritized user stories as slices of a spec; `taskstoissues` as a precedent for pushing a task breakdown into GitHub issues; the `spec → plan → tasks` naming lineage.
- **OpenSpec** — the capability-scoped directory pattern that informed ADP's scope-based `docs/` layout; the propose/apply/archive lifecycle framing.
- **AWS's AI-DLC** — the walking skeleton as the first unit of delivery; its workflow-profile spectrum (Classic, Express, Feature, Bugfix, Refactor, and others) also helped shape ADP's two-path split between the full lifecycle and `quickfix`.
- **Anthropic's AI-Native SDLC Playbook** — the intent template used for the parent work item and the Intent section of `spec.md` (§4–§5), adapted from `intent.md`; the "linkage as the minimum bar" framing for artifacts with an external counterpart (Principle 8); and `CLAUDE.md` as durable, versioned context for agent sessions (§8).
- **Earlier practice** — the ideas behind vertical slicing long predate these tools: tracer bullets (Hunt and Thomas, *The Pragmatic Programmer*), the walking skeleton and "elephant carpaccio" (Alistair Cockburn), and agile story splitting.
