# Agentic Development Protocol (ADP)

*Draft for review. Reflects decisions made through discussion; anything marked [OPEN] is not yet settled.*

---

## 1. Purpose

A minimal, monorepo-native workflow and artifact protocol for AI-assisted software development, using GitHub Issues and Pull Requests as the tracker/review substrate. It exists to give small teams: traceability from idea to merged code, task decomposition small enough for accurate agent implementation and reviewable PRs, and durable engineering knowledge that survives any single spec, ticket, or agent session.

It is not an SDD methodology competing to be more thorough than Spec Kit or OpenSpec — it is a deliberately smaller synthesis of specific mechanics borrowed from existing tools, assembled around a monorepo-scope requirement none of them fully address on their own.

---

## 2. Principles

1. **Separate work management from durable engineering knowledge.** The issue tracker (GitHub Issues) is the system of record for *current work state*. Git is the system of record for *durable engineering knowledge* — specs, design docs, ADRs, plans, code. The repository should remain self-describing even if the tracker changes.
2. **Agents draft, humans decide.** Every artifact-producing step ends in a draft — a PR, or a proposed ticket graph — never a completed action. No skill merges its own PR, closes its own ticket, or triggers the next skill without a human-visible checkpoint. This applies uniformly: git artifacts are gated by a human PR merge; tracker artifacts (which have no PR mechanism) are gated by an explicit human confirmation before the skill writes to GitHub. There are no exceptions: even the purely mechanical PRs that `closeout` and `abandon` create — archive moves, task-file deletions, reverts (§7) — are merged by a human like any other. A human owns every outcome; "an agent did it" is never a complete explanation for anything that shipped. Admin-level actions (org/repo configuration) are never delegated to a skill at all — see §8.
3. **Approve the what before optimizing the how.** A spec is approved (merged) before ticket decomposition happens. Decomposition happens before implementation.
4. **Ticket boundaries follow repository scope, not implementation steps.** A new execution ticket is created per scope touched by a spec — not per item in an implementation plan. Two pieces of work in different scopes are the case where independent, concurrently-assignable work actually exists, so each gets its own ticket. Sequential steps *within* one ticket's scope are the plan's milestones, not separate tickets — a plan can be split into further tickets later if a specific piece of it genuinely warrants a second concurrent agent, but that's a deliberate exception, not the default.
5. **Documentation lives next to the code it documents.** Each scope's docs live in its own `<category>/<name>/docs/` (§4), not a central docs tree. The root `docs/` is reserved for the rare work that genuinely has no home scope.
6. **Related artifacts for one change are colocated; permanent knowledge is not.** Everything specific to a single spec's lifetime (spec, design, tasks) lives together in one folder and moves together on archive. ADRs are permanent from the moment they're drafted and never sit inside a change folder — archiving a change should never need to sort its contents into "stays" and "goes."
7. **ADP meets work already in flight.** A parent work item or execution ticket doesn't have to originate from an ADP skill — a plain issue filed by a program manager or another function is a valid starting point. Any skill that would create a ticket checks for an existing one in that slot first and attaches to it rather than duplicating it. Where an ADP artifact might also have a counterpart in another system of record, ADP takes linkage as the minimum bar — every ADP artifact with an external counterpart references it, rather than requiring one system be declared the sole source of truth for everything.
8. **Small, single-ticket, decision-free changes get a genuinely lighter path, not a shrunk version of the full one.** Ceremony that doesn't fit the size of a change is what pushes people to route around the protocol entirely. `quickfix` (§7) has no spec or design requirement, ever — a task file only enters the picture if `plan` is chosen, independent of how many PRs the work ends up taking. It isn't the full flow with steps skipped; it's a different, deliberately minimal shape that never requires spec or design, whether it stays ad hoc or uses planning.
9. **Start minimal; add machinery only once it's needed.** No multi-tracker adapters, no formal verification-evidence schema, no living/delta-spec tracking, no stacked PRs initially. See §9.

---

## 3. Artifact model

### Full lifecycle

| Artifact | Lives in | Lifecycle | Produced by |
|---|---|---|---|
| Parent work item | GitHub Issue | Open → closed when the archive-move PR that `closeout` creates (after all execution tickets close) is merged, via that PR's closing keyword (§5) — or closed directly by `abandon` (§7) if the change is dropped. May pre-exist, filed by anyone | `spec` (created only if one doesn't already exist) |
| Specification | Git (`<docs>/changes/active/<parent>-<slug>/spec.md`, §4) | Spec-first: draft → approved (PR merge) → whole change folder archived once implemented, partially implemented, or abandoned | `spec` |
| Design doc | Git (`.../design.md`) | Spec-first, archived with its change folder | `design` |
| ADR | Git (`<docs>/adr/<parent>-<slug>.md`, in the ADR's own scope, §4) | Accepted when its design PR merges, then kept permanently, named by its parent work item's number rather than a sequence, never inside a change folder or archived; a later decision supersedes rather than edits | `design` |
| Execution ticket | GitHub Issue (sub-issue of parent) | Thin — title, scope, links, native dependencies. One per scope touched, which may differ from the change's own scope (§4); may pre-exist. May span several linked implementation PRs (one per plan milestone) before `closeout` closes it directly (§7), or `abandon` does if its work is dropped — no implementation PR ever carries a closing keyword. Disposable; nothing durable lives only here | `ensure-ticket` (invoked once per scope by `tickets`) |
| Task (execution plan) | Git (`.../tasks/<ticket>-<slug>.md`) | Spec-first, one per ticket, broken into milestones, archived with its change folder. Living document across the ticket's PRs until the ticket closes — a human-readable record of what happened; `closeout` reads its milestone checkboxes only to warn, never to decide readiness (§7) | `plan` |
| Implementation PR | GitHub PR | One per plan milestone, each carrying `Ticket: #<ticket>` in its PR-template metadata (§5) — never a closing keyword. Reviewed, merged by a human | `implement` |

### Fast path (quickfix)

| Artifact | Lives in | Lifecycle | Produced by |
|---|---|---|---|
| Quickfix ticket | GitHub Issue (standalone — never a sub-issue) | Thin. Never closes via an implementation PR's merge, whether the work was one PR or several — `closeout` (§7) handles it once every referencing PR is merged and a human confirms the work is complete. Without a task file, `closeout` closes it directly; with one, the task-file deletion PR's closing keyword closes it on merge. If the quickfix is dropped, `abandon` (§7) closes it directly instead. No spec/design requirement, ever | `ensure-ticket` (invoked by `quickfix`), or filed directly by a developer |
| Quickfix task | Git (`<docs>/quickfix/<ticket>-<slug>.md`) | Only created if `plan` is used — a choice independent of how many PRs the work ends up taking, not a prediction about it. Same schema as the full lifecycle's task file. Deleted — not archived — by a small PR that `closeout` creates once the work is confirmed complete (merging it also closes the ticket), or that `abandon` creates if the quickfix is dropped | `plan` |
| Implementation PR | GitHub PR | However many the work actually takes, whether or not a task file exists — every PR carries `Ticket: #<num>` in its template (§5) and none ever use a closing keyword | Developer/agent (ad hoc) or `implement` (when a task file exists) |

---

## 4. Directory layout

### Scope

A **scope** is a `<category>/<name>` path in the monorepo — e.g., `products/app1`, `libs/compression_lib`. The categories are whatever top-level groupings the repo actually uses (§8, setup checklist). A scope is assumed to have a `<category>/<name>/docs/` directory, which is where that scope's ADP artifacts live. Scope is always a single path, never a list.

The developer chooses the scope of each change (spec) and each quickfix. The rules:

- **Work that touches one scope** uses that scope.
- **Work that touches several scopes** (e.g., `products/app1` and `libs/compression_lib`) uses the scope where the bulk of the work happens — here, `products/app1`. This is best practice, not something a skill enforces.
- **Work with no meaningful home scope** — the rare repo-wide change, such as a global rename touching many scopes — specifies no scope. Its artifacts live in the repository's root `docs/`.

Throughout this document, **`<docs>`** means the chosen scope's `<category>/<name>/docs/`, or the root `docs/` when no scope is specified.

A change's scope decides only where its folder lives. Its execution tickets are still one per scope touched (Principle 4), each with its own `Scope:` (§5), and all of their task files live in the one change folder, whatever each ticket's own scope is. An execution ticket that has no home scope of its own — a repo-wide piece of work — has no `Scope:` line.

**Each ADR has its own scope,** chosen by the same rules as a change's: the scope the decision mainly governs, or the root `docs/` for a decision that is genuinely repo-wide. It defaults to the change's scope. `design` proposes a different one only when a decision clearly binds another scope — e.g., it constrains a library's public API — or the whole repo, and says so in the PR description. It never asks a question per ADR. The ADR's path is visible in the design PR's diff, so the reviewer confirms or corrects the scope there. Because ADR names don't depend on their directory (below), correcting a scope is a plain file move.

### Layout

This layout is for the full lifecycle only. A `quickfix` change (§6) never produces a spec or design doc (Principle 8); if it needs a task file, that file lives flat under `<docs>/quickfix/`, not in this structure — see §7.

```text
<docs>/                          e.g. products/app1/docs/, or docs/ for no scope
  changes/
    active/
      104-checkout-flow/         ← folder slug from the PARENT WORK ITEM's title
        spec.md
        design.md
        tasks/
          107-payment-api.md     ← slug from EXECUTION TICKET #107's own title
          109-checkout-ui.md     ← slug from EXECUTION TICKET #109's own title
    archive/
      104-checkout-flow/         ← closeout or abandon moves the whole folder as one operation
        spec.md
        design.md
        tasks/
          107-payment-api.md
          109-checkout-ui.md
  adr/
    104-idempotency-key-strategy.md   ← parent work item number + decision slug;
    104-use-postgres-for-orders.md       permanent, never inside changes/
  quickfix/
    142-flaky-test-cleanup.md    ← only exists if that quickfix used `plan`;
                                    deleted by closeout once its work is confirmed done,
                                    or by abandon if it's dropped (§7)
```

**Two numbering schemes, carried by folder and file names rather than repeated in content:** the change folder is prefixed with the *parent work item's* issue number (one spec, one folder). Task filenames within it are prefixed with their own *execution ticket's* issue number (one ticket per scope touched, one task file each). `spec.md` and `design.md` need no number prefix of their own — they inherit it from the folder they live in. ADR filenames also use the parent work item's number (below). A quickfix task file follows the same rule as a full-lifecycle task file — prefixed with its own ticket's number — just flat under `<docs>/quickfix/` instead of nested under a change folder, since there's no parent work item to nest it under.

**ADRs are named `<parent>-<slug>.md`, with no sequence number.** The prefix is the issue number of the parent work item whose `design` produced the ADR. The slug summarizes the decision, and it is what tells apart several ADRs from one change. `design` keeps slugs unique within a change across every `<docs>/adr/` it writes to — the filesystem only prevents a clash within one directory, and one change's ADRs can land in several scopes. Issue numbers are unique across the repository, so:

- two open design PRs can never race for the same name;
- an ADR's name is unique repo-wide, whatever `<docs>/adr/` it lives in;
- moving an ADR to another scope never renames it.

An ADR is referred to as `ADR-<parent>-<slug>` (e.g., `ADR-104-idempotency-key-strategy`), in prose, in PRs, in code comments, and in `superseded_by`. The slug can be reworded freely during review; once the ADR merges, the name is permanent. A decision recorded outside any change still needs an issue to take its number from — file one first.

An ADR's filename carries no date, because the one date that matters — acceptance — is the merge, which no skill observes. Listing a directory groups ADRs by change, in roughly the order their parent issues were filed. Exact acceptance order comes from git, e.g. `git log --diff-filter=A --format='%cs %s' -- <docs>/adr/`. Filesystem timestamps don't work for this: they reflect the local checkout, not the merge.

**Each slug is derived from its own issue's title, not inherited from the folder.** The folder's slug comes from the parent work item's title; each task file's slug comes from its own execution ticket's title. The skill that creates a task file (`plan`) reads the ticket's title at that moment to build the slug — it's a snapshot, not kept in sync if the title is edited on GitHub afterward, same as the folder's slug relative to the parent issue. Because sibling tickets under one spec almost always have distinct titles, their slugs end up genuinely distinct too, which is the actual point of keeping them: `ls tasks/` should let a human tell tickets apart without opening files or cross-referencing issue numbers. The number prefix, not the slug, is what guarantees uniqueness either way — a slug collision between tickets would be harmless, just less useful.

### Frontmatter

```yaml
# products/checkout/docs/changes/active/104-checkout-flow/spec.md
---
ticket: 104                # parent work item issue number
status: approved            # approved | implemented | partially-implemented | abandoned
scope: products/checkout    # the change's scope (§4); null when it lives in the root docs/
---
```

```yaml
# products/checkout/docs/adr/104-idempotency-key-strategy.md
---
status: accepted            # accepted | superseded
superseded_by: null         # e.g. ADR-212-idempotency-via-request-hash
---
```

An ADR has no `proposed` status. The design PR is the proposal, and merging it is acceptance, so an ADR only reaches the default branch already accepted — `design` writes `status: accepted` from the start. The only later change is to `superseded`, made in the PR that adds the superseding ADR (§8).

A spec has no `proposed` status, for the same reason an ADR doesn't: the spec PR is the proposal, and merging it is approval, so `spec` writes `status: approved` from the start. Nor is there an `implementing` status, which no skill would ever set; a folder in `active/` and its tickets already show work under way. `approved` is the only status a spec in `active/` has.

`implemented`, `partially-implemented` and `abandoned` are only valid once the change folder has been moved under `<docs>/changes/archive/` — location and status together answer "is this current" and "why did it stop being current," rather than overloading one field with both. Which one applies follows from the change's execution tickets when it's archived: `implemented` if every ticket closed as completed, `abandoned` if none of the change's code remains on the default branch, and `partially-implemented` otherwise — some of it shipped, the rest was dropped (§7, `abandon`).

---

## 5. Issue tracker model

- **Tickets are thin.** No spec text duplicated into the issue body. A ticket exists to signal that work is happening, for planning and visibility — the durable record is the linked git artifacts.
- **Ticket count tracks scope, not step count** (Principle 4). When `tickets` decomposes an approved spec, it opens one ticket per scope (§4) the spec touches — three scopes means three tickets. This is a different axis from the ticket-to-task cardinality above: a ticket still gets exactly one task file regardless of how many sequential steps its own work needs — those steps are that task's milestones (§6–§7), not additional tickets.
- **Existing tickets are always a valid starting point** (Principle 7). A parent work item doesn't have to be created by `spec` — a plain issue filed by a program manager or another function is a legitimate parent; `spec` attaches to it rather than assuming it must create one. Likewise, ticket creation (§7, `ensure-ticket`) checks for an existing sub-issue in a given scope, or an existing standalone issue for a quickfix, before creating a new one — and brings it up to shape (type, `Scope:` line, parent/dependency links) if it isn't already, rather than leaving a mismatched issue in place.
- **Recommended parent work item template**, especially useful when a parent work item is filed by a non-engineer rather than through `spec`:

  ```markdown
  ## Problem
  ## Proposed outcome
  ## Affected users and systems
  ## Constraints
  ## Open questions
  ```

  Not required — `spec`'s own grilling session covers this ground when a parent work item starts bare — but a good shape to reach for when capturing intent ahead of a full spec.
- **A quickfix ticket is deliberately standalone — never a sub-issue of a parent.** That's the structural difference that separates fast-path work from the full flow's execution tickets, visible from the tracker itself with no extra bookkeeping.
- **Hierarchy and dependencies are native GitHub features, not a custom convention:** parent/sub-issue links for the work-item → execution-ticket relationship, and native `blocked-by`/`blocking` dependencies for the execution ticket graph. Both are settable via `gh issue create/edit --parent/--blocked-by/--blocking`.
- **`blocked-by`/`blocking` are for real cross-scope ordering only** — e.g., a shared-types package's ticket blocking the service ticket that consumes it. They're the exception, not the default connective tissue between tickets. A blocked ticket's work defaults to starting only once its blocker's ticket is fully closed.
- **No implementation PR ever uses a closing keyword.** `Closes`/`Fixes`/`Resolves` would let a developer's belief that a fix is "just one PR" auto-close the ticket the moment that PR merges — but review can turn a believed-atomic fix into two PRs, and PRs can merge in a different order than they were authored, so no implementation PR can be safely trusted to know it's the last one. Every PR instead records its ticket via the PR template's metadata field (below), and every close goes through `closeout` or `abandon` (§7), checked explicitly rather than inferred from a merge event.
- **The one PR that does use a closing keyword is the one `closeout` creates** — the archive-move PR for a change (`Closes #<parent>`) or the task-file deletion PR for a quickfix (`Closes #<ticket>`). The reason for the rule above doesn't apply to it: `closeout` only creates it after a human has confirmed all the work is complete, so it is the last PR by construction. Letting its merge do the close means git and the tracker change together, in one `closeout` run, with the human merge as the gate. A forgotten PR leaves the parent (or quickfix ticket) open, which is accurate — the change isn't finished until its git cleanup lands — and `list` (§7) flags it. GitHub honours closing keywords only on PRs merged into the default branch, which these always target.

  `abandon`'s cleanup PRs don't get this exception, and the reason is a GitHub limitation, not a design choice. A closing keyword has no way to specify a close reason: GitHub always records an issue closed by `Closes #<num>` as *completed*, never *not planned*. Abandoned work usually needs *not planned*, so `abandon` closes issues itself with the right reason, and its PRs carry only the `Ticket:` field. It does this even when the outcome happens to be *completed*, so that it always behaves the same way. The cost is a window in which an issue is closed while its folder is still in `active/`; `list` catches that if the PR is never merged. If GitHub ever lets a closing keyword set the close reason, `abandon` could close through its cleanup PR like `closeout` does (§9).
- **PR template**, installed once via the setup checklist (§8), at `.github/pull_request_template.md`:

  ```markdown
  ## Metadata
  Ticket: #<num>

  ## Description
  ```

  `closeout` and `abandon` search for this field rather than any text search of a PR's body or GitHub's own PR-to-issue linking — both either miss non-closing references entirely or only track PRs that were never supposed to auto-close anything. A small, deliberately structured field is also just harder for a developer to accidentally lose than free text they'd have to remember to type correctly.
- **Record PRs vs. implementation PRs.** A PR whose changed files are all *records* — anything inside a change folder (spec, design, task files), a quickfix task file under `<docs>/quickfix/`, or an ADR in any `<docs>/adr/` — is a record PR. A PR that changes any other file is an implementation PR. The check is mechanical, from the PR's list of changed files (`gh pr view --json files`), never a judgment call. Only implementation PRs count as delivered work: `closeout` requires at least one merged implementation PR before a ticket can close as complete, and `abandon` only offers keep-or-revert for implementation PRs and ignores record PRs when deciding whether a ticket's code remains (§7). So a ticket whose only merged PRs are records — e.g., a PR that added just the task file — can never close as *completed*, and a spec can never be archived as `partially-implemented` without code having actually shipped. Open record PRs still count as in-flight work, since they may be worth finishing or salvaging.
- **Issue type:** `Task` (GitHub's built-in type) unless the setup checklist (§8) identifies a need for a custom one.
- **`Scope:`** on a ticket is the single `<category>/<name>` scope its work touches (§4) — not a separate taxonomy. It is omitted for repo-wide work with no home scope.
- **Ticket body**, minimally:

  ```markdown
  Scope: products/checkout
  Spec: products/checkout/docs/changes/active/104-checkout-flow/spec.md (PR #201)
  Task: products/checkout/docs/changes/active/104-checkout-flow/tasks/107-payment-api.md   ← added once `plan` runs
  ```

  (A quickfix ticket's body has only the `Scope:` line, if it has a scope, plus a `Task:` line pointing at `<docs>/quickfix/...` once `plan` runs, if it ever does — there's no spec to link either way.)

---

## 6. Lifecycle

```mermaid
flowchart TD
    Idea(["Idea"]) --> Spec["`**spec**<br/>interview/grill, draft spec.md, open PR<br/><i>attaches to an existing parent work item<br/>if one exists, otherwise creates it</i>`"]
    Spec --> SpecReview[/"Human reviews &amp;<br/>merges spec PR"/]
    SpecReview -->|approved| Design["`**design**<br/>design.md in the change folder + PR<br/><i>ADRs land directly in &lt;docs&gt;/adr/,<br/>same PR</i>`"]
    Design --> DesignReview[/"Human reviews &amp;<br/>merges design PR"/]
    DesignReview --> Tickets["`**tickets**<br/>determines the scope decomposition<br/>and dependency graph`"]
    Tickets --> TicketsConfirm[/"Human confirms the whole<br/>graph in-session"/]
    TicketsConfirm --> EnsureTicket["`For each scope, **ensure-ticket** creates<br/>or reuses that scope's sub-issue, with<br/>any computed blocked-by/blocking<br/>edges set natively`"]
    EnsureTicket --> Plan["`**plan**<br/>self-contained task file per ticket,<br/>broken into milestones<br/><i>tickets in unblocked scopes proceed<br/>independently; a blocked ticket waits<br/>for its blocker to fully close</i>`"]
    Plan --> Implement["`**implement**<br/>executes milestones sequentially,<br/>one small PR per milestone<br/><i>task file added in the first milestone's PR;<br/>each PR updates its progress section and<br/>carries 'Ticket: #num' — never a closing keyword</i>`"]
    Implement --> ImplReview[/"Human reviews &amp;<br/>merges each milestone PR"/]
    ImplReview -.->|not yet built| Verify["`future **verify** gh-aw review<br/><i>advisory only, never auto-merge</i>`"]
    ImplReview --> Closeout["`**closeout**<br/>for each ticket, checks whether<br/>≥1 implementation PR is merged<br/>and no PR is open`"]
    Closeout -->|not ready| Report["Reports why, left alone —<br/>safe to run again later"]
    Closeout -->|PR check passes| ConfirmDone[/"Human confirms the ticket's<br/>work is complete<br/><i>warned first if any task-file<br/>milestone is still unchecked</i>"/]
    ConfirmDone -->|not complete| Report
    ConfirmDone -->|complete| CloseIt["Closes it<br/><i>bare issue close — nothing in<br/>git changes yet</i>"]
    CloseIt -->|once every sibling ticket<br/>under the parent is closed| Archive["`Same **closeout** pass creates the<br/>archive-move PR: folder to archive/,<br/>spec status: implemented (or<br/>partially-implemented if a ticket<br/>was abandoned), 'Closes #parent'`"]
    Archive --> ArchiveReview[/"Human reviews &amp;<br/>merges archive PR<br/><i>merge closes the parent</i>"/]
    ArchiveReview --> Done(["Done"])
```

### Fast path — small, single-ticket, decision-free changes

```mermaid
flowchart TD
    Change(["Small, single-ticket,<br/>decision-free change<br/>(or an existing plain issue)"]) --> Quickfix["`**quickfix**<br/>ensures a standalone ticket exists,<br/>via **ensure-ticket**<br/><i>preferably before implementation starts —<br/>not enforced; may equally well run<br/>after, to backfill tracking</i>`"]
    Quickfix --> Implementation["`Implementation — ad hoc (no task file),<br/>or via **plan** + **implement** if planning<br/>is preferred (task file at<br/>&lt;docs&gt;/quickfix/&lt;ticket&gt;-&lt;slug&gt;.md)<br/><i>however many PRs it actually takes —<br/>an outcome, not chosen up front</i>`"]
    Implementation --> Review[/"`Human reviews &amp; merges each PR<br/>— none carry a closing keyword; every<br/>PR's template records 'Ticket: #num'.<br/>Also confirms: one ticket's worth, no ADR-worthy<br/>decision — otherwise, bounce to the full flow`"/]
    Review --> Closeout["`**closeout**<br/>checks: any open PR referencing<br/>the ticket? Any implementation<br/>PR merged yet?`"]
    Closeout -->|not ready| Report["Reports why, stops —<br/>safe to run again later"]
    Closeout -->|PR check passes| Confirm[/"Human confirms the work<br/>is complete<br/><i>warned first if a task file exists<br/>with any milestone unchecked</i>"/]
    Confirm -->|not complete| Report
    Confirm -->|complete| HasTask{"Task file<br/>exists?"}
    HasTask -->|no| CloseDirect["Closes the ticket"]
    HasTask -->|yes| DeletePR["Creates a PR deleting the<br/>task file ('Closes #num')"]
    DeletePR --> DeleteReview[/"Human reviews &amp; merges it<br/><i>merge closes the ticket</i>"/]
    CloseDirect --> Done(["Done"])
    DeleteReview --> Done
```

### Abandoning work — a whole change, one execution ticket, or a quickfix

```mermaid
flowchart TD
    Drop(["Work that won't be finished:<br/>a parent work item, one<br/>execution ticket, or a quickfix"]) --> Abandon["`**abandon**<br/>any open PR referencing<br/>the target?`"]
    Abandon -->|yes| Stop["Lists them and stops —<br/>human closes or salvages them,<br/>then re-runs"]
    Abandon -->|no| Choose[/"For each ticket with merged,<br/>unreverted implementation PRs,<br/>human chooses keep or revert"/]
    Choose -->|any revert| Reverts["Creates revert PRs<br/>('Reverts #N', 'Ticket: #num')"]
    Reverts --> RevertReview[/"Human reviews &amp; merges<br/>the reverts, then re-runs"/]
    Choose -->|all kept, or<br/>nothing merged| Confirm[/"Human confirms the plan:<br/>each issue's close reason<br/>and the cleanup PR"/]
    Confirm --> Close["Closes issues directly:<br/><i>not planned</i> if none of their code<br/>remains, <i>completed</i> otherwise"]
    Close --> NeedsCleanup{"Spec or task file<br/>to clean up?"}
    NeedsCleanup -->|"no (single ticket,<br/>or spec never merged)"| Done(["Done"])
    NeedsCleanup -->|yes| Cleanup["Creates archive PR (status: abandoned<br/>or partially-implemented) or<br/>task-file deletion PR —<br/>no closing keyword"]
    Cleanup --> CleanupReview[/"Human reviews &amp;<br/>merges it"/]
    CleanupReview --> Done
```

---

## 7. Skill set

### Full lifecycle

| Skill | Input | Output | Human checkpoint |
|---|---|---|---|
| `spec` | Conversation / grilling session; the change's scope, chosen by the developer, or none (§4); may attach to an existing parent issue | `<docs>/changes/active/<parent>-<slug>/spec.md` + PR; parent work item issue only if one doesn't already exist | PR merge |
| `design` | Approved spec | `.../design.md` + new `<parent>-<slug>.md` ADR files (slugs unique within the change, `status: accepted`), each in its own scope's `<docs>/adr/` — the change's scope unless `design` proposes another, noted in the PR description (§4) + PR | PR merge |
| `tickets` | Approved spec + design | The scope decomposition and dependency graph, proposed to the human, then realized by invoking `ensure-ticket` (below) once per scope | In-session confirmation of the whole graph, before any `ensure-ticket` calls |

### Fast path

| Skill | Input | Output | Human checkpoint |
|---|---|---|---|
| `quickfix` | A small, single-ticket, decision-free change — a description, or an existing plain issue — plus its scope, chosen by the developer, or none (§4) | Ensures a standalone ticket exists, via `ensure-ticket` (below). Implementation from there is either ad hoc — no task file, no `plan`/`implement` involvement, whatever PRs it takes — or, if `plan` is chosen instead, a task file at `<docs>/quickfix/<ticket>-<slug>.md` with `implement` executing its milestones. That choice doesn't depend on how many PRs the work turns out to need either way. `closeout` (below) is what actually closes the ticket regardless of which path was taken | Ticket creation follows `ensure-ticket`'s own checkpoint; PR review confirms eligibility (§8) |

### Shared

| Skill | Input | Output | Human checkpoint |
|---|---|---|---|
| `ensure-ticket` | A title/description and scope (or none, for repo-wide work); optionally a parent work item and/or `blocked-by`/`blocking` issues | Creates the issue (type `Task`, `Scope:` line, given parent/dependencies) only if none already satisfies the given slot (Principle 7). If an existing issue satisfies the slot but isn't yet in the right shape — missing `Scope:`, wrong type, missing parent/dependency links — brings it up to shape rather than leaving it as found | In-session confirmation before creating a new issue or editing an existing one to match — asked directly when reached via `quickfix`; already covered by `tickets`' single batched confirmation when reached as part of a decomposition |
| `plan` | An execution ticket (full lifecycle, always) or a standalone quickfix ticket, when planning is chosen over ad hoc implementation | A task file: `.../tasks/<ticket>-<slug>.md` under the change folder for an execution ticket, or `<docs>/quickfix/<ticket>-<slug>.md` for a standalone one. Same schema either way (Purpose, milestones, validation commands, decisions, progress) | Reviewed as part of the first milestone's PR |
| `implement` | A task file | One small PR per milestone, each carrying `Ticket: #<ticket>` in its template (§5) — never a closing keyword. Each PR updates the task file's progress section | PR merge, per milestone |
| `closeout` | A change (parent work item) or a quickfix ticket, by name/number | For each of its not-yet-closed tickets: searches PRs for the `Ticket:` field referencing it (§5). Not ready → reports which PR(s) are still open, or that no implementation PR has merged yet (record PRs don't count, §5), and stops — safe to re-run any time. PR check passes → asks the human to confirm the ticket's work is actually complete, first warning if the ticket has a task file with any milestone not yet checked off; the PR check alone is never sufficient, since a gap between milestone PRs looks identical to finished work. Confirmed complete → for an execution ticket, or a quickfix without a task file, closes the ticket directly. Once every execution ticket under a parent is closed, creates the archive-move PR: moves the change folder to `<docs>/changes/archive/`, sets the spec's `status` to `implemented` (or `partially-implemented` if any ticket was abandoned as not planned, §4), and carries `Closes #<parent>`. If no ticket closed as completed, nothing shipped, so it points the human to `abandon` instead. For a quickfix with a task file, creates a PR deleting it, carrying `Closes #<ticket>`. Either PR closes its issue when a human merges it (§5). Re-runs decide from current state: if the cleanup PR is already open, it reports it and stops; if the folder (or task file) is still in place with no open cleanup PR, it offers to create one again | Human confirmation that each ticket's work is complete before closing it or creating a cleanup PR; the cleanup PR's merge, like any other PR's |
| `abandon` | A parent work item (drop the whole change), an execution ticket (drop one scope's work while the change continues), or a quickfix ticket, by number | If any PR referencing the target's tickets — or, for a parent, the parent itself — is open, lists them and stops; the human closes or salvages them. For each ticket with merged implementation PRs not yet reverted, the human chooses keep or revert; record PRs are ignored (§5). Revert → creates a revert PR for each merged implementation PR via `gh pr revert`, each carrying `Reverts #<N>` and `Ticket: #<ticket>`, and stops until they're merged. Then, after one confirmation of the whole plan, closes each ticket directly — *not planned* if none of its code remains on the default branch, *completed* if kept code does. For a parent, closes it the same way, judged across all its tickets, and, if its spec is on the default branch, creates the archive-move PR with `status: abandoned` or `partially-implemented` (§4). For a quickfix with a task file, creates the deletion PR. Neither cleanup PR carries a closing keyword (§5). Abandoning a single execution ticket never archives — `closeout` or a later `abandon` of the parent does. Re-runs decide from current state | Keep-or-revert choice for each ticket with merged work; one confirmation of the whole plan before closing any issue or creating a cleanup PR; the normal merge of every revert and cleanup PR |

### Utility

| Skill | Input | Output | Human checkpoint |
|---|---|---|---|
| `list` | — | Every open change (parent work item, with its tickets' progress) and open standalone quickfix ticket in the tracker — mainly to supply the change/quickfix name most other skills need as input. Flags any parent (or quickfix ticket) whose `closeout` cleanup PR is open and waiting to be merged, so a forgotten archive PR stays visible. Also checks git: flags any folder in `<docs>/changes/active/` whose parent is already closed — a cleanup PR from `abandon` that was never merged | None — read-only |

`ensure-ticket`'s actual value is shape-conformance, not novelty: a developer or program manager can file an issue however they like, but only `ensure-ticket` guarantees it ends up with the right type, a `Scope:` line, and correct parent/dependency structure before anything downstream relies on it being there. That's true whether it creates the issue fresh or brings an existing one up to shape; the mechanism is the same either way.

`plan`'s task file is intended to be produced via exactly this kind of interactive, read-only investigation — an agent's plan mode (e.g., Claude Code's), informed by whatever `CLAUDE.md` covers the touched scope, is the recommended mechanism for arriving at a ticket's milestones, not a separate thing happening alongside it. The task file is what makes that session's output durable: committed, PR-reviewed, and checked against by later PRs, rather than left in an ephemeral session. This holds the same way whether `plan` was reached through the full lifecycle or through `quickfix` — the only difference is where the task file lives. Its progress section is a human-readable record of what happened, not something `closeout` relies on for its own checks — that's driven by the PR template field instead (§5), plus the human's confirmation that the work is complete. `closeout` does read the milestone checkboxes, but only to warn the human when some are still unchecked; it never decides readiness from them.

`quickfix` has two implementation shapes, and which one applies is a choice, not a prediction about how many PRs the work will take. Working ad hoc — no `plan`, no task file — is one valid shape, and it might land in one PR or, after review, more than one; going ad hoc doesn't cap it at one. Using `plan` and `implement` (above) is the other shape, chosen because the work benefits from being broken into milestones, or simply because that's the preferred way to work — and that too might turn out to be one PR or several, since a plan can have exactly one milestone. The two axes — plan-or-ad-hoc, one-PR-or-many — are independent of each other; §6's diagram doesn't branch on PR count, because PR count was never the right thing to branch on. What holds across every combination: no implementation PR ever uses a closing keyword (§5), and `closeout` (above) is what actually closes the ticket once it confirms every referencing PR is merged — directly, or through the task-file deletion PR it creates when a task file exists. This is a real cost on the smallest quickfixes — even a one-line fix needs a `closeout` run to actually close its ticket, not just a merge — accepted deliberately in exchange for never depending on a developer correctly guessing, before review happens, whether their fix will stay a single PR. Ticket creation is preferably done before the work starts, though that order isn't enforced — running it afterward to backfill tracking for something already implemented is equally valid. A developer may do any of this by hand or have an agent run the relevant skills. An agent involved in implementation may also use its own plan mode or equivalent pre-execution review — ephemeral when there's no task file, or the same recommended mechanism `plan` uses in the full lifecycle when there is one.

`closeout` exists because nothing else in this protocol can reliably observe a PR being merged — a merge can happen through `gh`, the GitHub web UI, or auto-merge, with no ADP skill in the loop at that moment, and a plan's milestones can be reviewed and merged in a different order than they were authored. So no implementation PR ever tries to guess whether it's "the last one"; closing is always a separate, deliberate, re-runnable check instead, driven by the PR template field rather than any text search or GitHub's own PR-to-issue linking (§5). "No open PR and at least one merged implementation PR" is necessary but not sufficient: between one milestone's PR merging and the next one opening, an unfinished ticket looks exactly like a finished one. That's why the human always confirms the work is complete before `closeout` closes anything, with a warning when the task file still shows unchecked milestones. For a full-lifecycle change, `closeout` also handles archiving: once every sibling ticket is closed, in that same pass it creates the archive-move PR too — archiving is just what happens once nothing is left to wait on, not a separate step with its own trigger to remember. That PR's closing keyword closes the parent when a human merges it (§5), so one `closeout` run is enough; the human only has to merge the PR, and `list` flags it if they don't.

`abandon` is `closeout`'s counterpart for work that won't be finished, and it follows one rule: an issue closes as *not planned* only if none of its work remains on the default branch. "Work" here means implementation PRs, classified mechanically by their changed files (§5); spec, design, task-file and ADR changes are the change's record, not delivered work. When merged code is kept, that piece was delivered, so its ticket closes as *completed* — and a parent closes as *completed*, with its spec archived as `partially-implemented`, if any of its tickets' code remains. That can happen three ways: a ticket kept during an earlier single-ticket `abandon`, a ticket kept while abandoning the parent itself, or a ticket that `closeout` finished normally before the rest was dropped. All three are visible from current state — a ticket closed as completed with merged implementation PRs that weren't reverted — so, like `closeout`, `abandon` keeps nothing between runs. It never closes a PR itself, since some of that work may be worth salvaging, and it never undoes kept code silently: removing shipped code always goes through revert PRs a human reviews. If a revert won't apply cleanly because later work built on it, `gh pr revert` fails and `abandon` leaves the fix to the human. Before confirming, it warns about two consequences: when an abandoned ticket blocks others, those tickets will look unblocked once it closes even though their prerequisite never landed; and when a single ticket is dropped, the spec may now promise more than will be delivered, which a normal PR can amend. The archive PR's description lists each ticket's outcome — kept, reverted, or never started — and every ADR the change produced (`<parent>-*.md` in any `<docs>/adr/`). Those ADRs stay `accepted`; if a decision no longer holds, a later ADR supersedes it (§8). `abandon` is a separate skill rather than a `closeout` mode because it's the one skill that can remove shipped code: keeping it separate means no routine `closeout` run can ever reach a revert, and each skill's instructions stay focused on one flow. What the two share lives in the bundle's `references/` and `scripts/` (Packaging, below).

Repo/org provisioning is deliberately not in any of these tables — see §8.

### Packaging

ADP ships as a single bundle — e.g., a Claude Code plugin — installed as a whole. Installing an individual skill on its own isn't supported, because the skills depend on each other's artifacts: `closeout` relies on the ticket shape `ensure-ticket` guarantees, `implement` executes the task-file format `plan` writes, `tickets` realizes its graph through `ensure-ticket`, and every PR-inspecting skill depends on the `Ticket:` field (§5).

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

- **`references/`** — procedures more than one skill follows, written once. For example: finding a ticket's PRs by the `Ticket:` field, creating a cleanup PR (archive move or task-file deletion), and deciding what to do from current state on a re-run — all used by both `closeout` and `abandon`.
- **`scripts/`** — the mechanical GitHub operations behind those procedures, as tested scripts rather than prose an agent must reproduce correctly each time. For example: listing PRs by `Ticket:` field, classifying a PR as record or implementation from its changed files (§5), checking PR and issue state, and creating issues with their type, parent and dependency links.

The scripts require the GitHub CLI (`gh`) at a version that supports issue types, sub-issues and dependencies (§5); the setup checklist (§8) confirms it.

---

## 8. Supporting documents (human-run, not skills)

Not everything in this protocol is a skill. Two things are checklists a human works through directly, because what they cover either needs admin permissions no skill should hold (Principle 2) or needs judgment no automated mechanism can enforce.

### Setup checklist

Provisioning a repository or organization for this protocol needs admin-level actions — configuring org issue types, branch protection, Actions permissions for a future `verify` workflow — that shouldn't be delegated to an agent regardless of convenience. A living document (e.g. `docs/adp-setup.md`), not a one-time note, since it's also what a human checks against when standing up a *new* repo under the same organization:

- Confirm GitHub as the tracker (already decided for this project).
- Install the ADP bundle (§7, Packaging), and confirm the GitHub CLI (`gh`) is installed at a version that supports issue types, sub-issues and dependencies.
- Review the org's configured issue types; adopt `Task` or define a custom one (§5).
- Confirm the monorepo's `<category>/<name>` scopes (§4) — e.g., `products/`, `libs/` — and that each scope has a `docs/` directory, plus a root `docs/` for work with no home scope.
- Configure branch protection / required reviews on the default branch, consistent with Principle 2 (no self-merge).
- Install the PR template (`.github/pull_request_template.md`) with its `Ticket:` metadata field — what `closeout` and `abandon` (§7) search on (§5).
- Confirm `CLAUDE.md` coverage per scope (or a root `CLAUDE.md`), since `plan` and `implement` sessions draw on it for context.
- (Later, optional) Install a `verify` `gh-aw` workflow once one exists — needs Actions permissions.

### Review guide

A checklist consulted during PR review, alongside whatever else a reviewer already checks.

- **ADR scope.** Check that each new ADR sits in the scope the decision actually governs (§4), not just the change's scope by default. If not, move the file — its name doesn't change.
- **ADR supersession.** When a design PR adds or edits an ADR, check whether it supersedes an existing one in *any* `<docs>/adr/`, not just its own directory. If so, update the existing ADR's `status` to `superseded` and `superseded_by` to the new ADR's `ADR-<parent>-<slug>` name, in the same PR. This is inherently manual and easy to miss; no currently defined mechanism catches a missed supersession automatically (see §9).
- **`quickfix` eligibility.** Confirm the change is one ticket's worth of work — nothing that should be split into concurrent per-scope tickets — and involves no decision that would warrant an ADR. Its scope follows §4, including no scope for a repo-wide mechanical change such as a global rename. If either doesn't hold, route the work back to the full flow instead of merging it as a quickfix.

---

## 9. Open questions / deferred

- **GitHub Stacked PRs for cross-scope `blocked-by` chains.** Public preview as of this writing. Deferred — the default is sequential (a blocked ticket waits for its blocker to close). Revisit only if that wait becomes a real bottleneck in practice, not preemptively.
- **`verify` automation.** The hook (spec stays at a live, resolvable path for the life of any open implementation PR) exists now; the actual `gh-aw` workflow, or similar mechanism, is deferred.
- **Automated ADR-supersession detection.** The review guide's manual check (§8) is currently the only mitigation for a missed `superseded_by` update. A `gh-aw` workflow that scans a new/edited ADR against the existing ADR corpus (every `<docs>/adr/`) and flags likely supersession candidates is plausible future work, in the same advisory-only spirit as `verify`.
- **`superseded_by` linking between specs for the same scope.** Deferred — archived changes are ordered by parent work item number, which is sufficient until there's a specific need to make a replacement relationship explicit.
- **Fully unattended `closeout`** (no human present to confirm at all — e.g., a scheduled run). The default always asks a human to confirm the work is complete before closing a ticket or creating a cleanup PR; skipping that entirely is a different, lower-stakes-tolerant scenario that is deferred.
- **Closing abandoned issues through the cleanup PR.** Blocked by GitHub, not deferred by choice: closing keywords always record *completed*, so `abandon` closes issues directly (§5). Revisit if GitHub adds a way for a closing keyword to set *not planned*.
- **Installing individual skills.** Deferred — ADP ships as one bundle (§7, Packaging). If single-skill installs become a real need, a build step can copy the shared `references/` and `scripts/` into each skill directory, with a CI check that the copies match.
- **Multi-tracker adapters, formal verification-evidence schema, living/delta specs.** Explicitly out of scope until ADP has been run on real work and a concrete need appears.

---

## Appendix A: Inspirations and attributions

ADP synthesizes specific mechanics from several existing SDD/SDLC efforts examined during design, rather than inventing a methodology from scratch (§1). Noted here for acknowledgement and credit, not as a citation apparatus — ADP wasn't developed in a vacuum. This section is expected to grow as design continues.

- **Matt Pocock's skills** (`mattpocock/skills`) — the execution-ticket decomposition model and blocking edges as native tracker links; the `wayfinder` "fog" concept for work not yet scoped.
- **GitHub Spec Kit** — the `spec → plan → tasks` naming lineage that informed ADP's own `spec`/`design`/task terminology; the constitution-as-standing-constraints pattern.
- **OpenSpec** — the capability-scoped, living-spec directory pattern that informed ADP's scope-based `docs/` layout; the propose/apply/archive lifecycle framing.
- **OpenAI's `PLANS.md`/`AGENTS.md` convention** (via Codex) — the ExecPlan structure (purpose, milestones, decisions, progress) ADP's task-file schema is directly modeled on.
- **Anthropic's AI-Native SDLC Playbook** — the recommended parent work item template (§5), adapted from `intent.md`; the practice of producing a durable, PR-reviewed task file via an agent's plan mode (§7, `plan`); the "linkage as the minimum bar" framing for artifacts with an external counterpart (Principle 7); and `CLAUDE.md` as durable, versioned context for planning and implementation sessions (§7, §8).
- **AWS's AI-DLC** — no mechanics adopted directly, but its workflow-profile spectrum (Classic, Express, Feature, Bugfix, Refactor, and others) helped surface a real gap in ADP's original two-tier split, resolved by extending `quickfix` (§7) to scale from one PR to several rather than adding a third named path.
