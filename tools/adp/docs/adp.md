# Agentic Development Protocol (ADP)

*Draft for review. Reflects decisions made through discussion.*

---

## 1. Purpose

A minimal, monorepo-native workflow and artifact protocol for AI-assisted software development, using GitHub Issues and Pull Requests as the tracker/review substrate. It exists to give small-to-medium teams: traceability from idea to merged code, work broken into vertical slices small enough for accurate agent implementation and reviewable PRs, and durable engineering knowledge that survives any single spec, ticket, or agent session.

It is not an SDD methodology competing to be more thorough than Spec Kit or OpenSpec — it is a deliberately smaller synthesis of specific mechanics borrowed from existing tools, assembled around monorepo and team requirements none of them fully address on their own.

---

## 2. Principles

1. **Simple and effective; start minimal and add machinery only once it's needed.** ADP has to be both. Where options are equally effective, the simpler one wins; a simpler option that works less well does not. Machinery is added when real use shows it's needed, not in anticipation of a need.
2. **Exact in the normal case; a human for everything else.** ADP defines its normal shapes exactly — the issues, fields and files it writes, and the states they pass through — and its skills act only on those. Anything else *needs attention*: the skill says what it found, suggests how to resolve it, and changes nothing. The suggestions help but are never a complete list; the default is what covers every case. A new edge case is handled by that default, not by a new rule.
3. **Separate work management from durable engineering knowledge.** The issue tracker (GitHub Issues) is the system of record for *work state*: what's open, who's on it, and how finished work ended. Git is the system of record for *durable engineering knowledge* — specs, designs (including their slice breakdowns), ADRs, glossaries, code. The repository records what was intended, decided and built; whether a change was completed or abandoned is recorded on its change ticket (§5).
4. **Agents draft, humans decide.** Every artifact-producing step ends in a draft — a PR, or a proposed set of tracker changes — never a completed action. No skill merges its own PR, closes a ticket without a human's confirmation, or starts the next lifecycle step on its own. A skill may call a helper skill (e.g., `ensure-ticket`, `adr`) as part of its own step; the helper's writes are covered by that step's checkpoint. Git artifacts are gated by a human PR merge; tracker artifacts (which have no PR mechanism) are gated by an explicit human confirmation before the skill writes to GitHub. There are no exceptions: even the purely mechanical revert PRs `abandon` creates (§5) are merged by a human like any other. A human owns every outcome; "an agent did it" is never a complete explanation for anything that shipped. Admin-level actions (org/repo configuration) are never delegated to a skill at all — see §8.
5. **Approve the what before the how.** A spec is approved (merged) before design starts. A design, including its slice breakdown, is approved before any tickets are created. Tickets exist before implementation starts. Each step is its own document and its own PR, so each approval has a clear scope and audience.
6. **Work is broken into vertical slices, and a ticket is a slice.** A slice is a narrow but complete path through every layer the change touches — demoable or verifiable on its own, and sized so one agent session can implement it. The first slice is usually a walking skeleton or a foundation the others build on; later slices widen it. Slices cross scope boundaries whenever the work does: concurrency comes from the slice dependency graph, not from which directories the work touches. Horizontal work is the exception, used only where slicing is the wrong tool: a shared foundation every slice needs, or a wide mechanical refactor (sequenced expand → migrate → contract).
7. **Documentation lives next to the code it documents.** Each scope's docs live in its own `<category>/<name>/docs/` (§4), not a central docs tree. The root `docs/` is reserved for the rare work that genuinely has no home scope.
8. **Related artifacts for one change are colocated; permanent knowledge is not.** Everything specific to a single change (spec, design) lives together in one folder. ADRs and glossaries outlive any change, so they never sit inside a change folder.
9. **ADP meets work already in flight.** A change, quickfix or ADR ticket doesn't have to originate from an ADP skill — a plain issue filed by a program manager or another function is a valid starting point. Any skill that would create a ticket checks for an existing one in that slot first and attaches to it rather than duplicating it. Where an ADP artifact might also have a counterpart in another system of record, ADP takes linkage as the minimum bar — every ADP artifact with an external counterpart references it, rather than requiring one system be declared the sole source of truth for everything.
10. **Work that doesn't need the full flow gets a genuinely lighter path, not a shrunk version of the full one.** Ceremony that doesn't fit the size of a change is what pushes people to route around the protocol entirely. A small, single-ticket, decision-free code change takes the fast path: one quickfix ticket and however many PRs the work takes — no spec, no design, no slices, no git artifacts of its own. A decision with no code of its own takes the standalone ADR path: one ADR ticket, one PR, one standalone ADR. Neither is the full flow with steps skipped; each is a different, deliberately minimal shape.
11. **One vocabulary per scope, written down.** Domain terms are defined once, in a glossary next to the code (§4), and every agent reads it. Agents and LLMs change between sessions; a written glossary is what keeps their language, and the code they write, consistent.

---

## 3. Artifact model

ADP has three paths. A **change** is the full lifecycle: a change ticket plus its change folder of spec and design, delivered through slice tickets. A **quickfix** is the fast path. A **standalone ADR**, one recorded outside any change, is the standalone ADR path.

### Full lifecycle

| Artifact | Lives in | Lifecycle | Produced by |
|---|---|---|---|
| Change ticket | GitHub Issue | Its body is the change's intent. May pre-exist, filed by anyone. Becomes a change ticket when its spec merges (§5, Issue kinds). Closed by `closeout` once every slice is finished, or by `abandon` if the change is dropped; either way a human chooses the outcome, recorded in a closing comment (§5, Status) | `spec` (created only if one doesn't already exist) |
| Specification | Git (`<docs>/changes/<change>-<slug>/spec.md`, §4) | Intent and specification — the *what*. Approved by PR merge, before design starts. Stays where it is for good | `spec` |
| Design | Git (`.../design.md`) | The *how*: design decisions, test seams, and the slice breakdown. Approved by PR merge, before any tickets exist; may be amended later by PR (e.g., to add or drop a slice) | `design` |
| ADR | Git (`<docs>/adr/<change>-<slug>.md`, in the ADR's own scope, §4) | Accepted when its PR merges, then kept permanently, named by its ticket's number rather than a sequence; a later decision supersedes rather than edits | `adr`, called by `design` |
| Glossary | Git (`<docs>/glossary.md`, per scope, plus the root `docs/glossary.md`) | Permanent. Updated in the same PR as the spec, design or ADR that settles a term | `spec`, `design`, `adr` |
| Slice ticket | GitHub Issue (sub-issue of the change ticket) | Thin — title, links to the change's documents, the slice id, native dependencies. One per slice in the merged design not marked `Dropped:`; may pre-exist. May span several PRs; closed only by `closeout`, or by `abandon` if the slice is dropped (§5). Disposable; nothing durable lives only here | `ensure-ticket` (invoked once per slice by `tickets`) |
| Implementation PR | GitHub PR | Usually one per slice, sometimes more if review splits it. Names its ticket in the `ADP-Ticket:` field, never with a closing keyword (§5). Reviewed, merged by a human | `implement` |

### Fast path (quickfix)

| Artifact | Lives in | Lifecycle | Produced by |
|---|---|---|---|
| Quickfix ticket | GitHub Issue | Thin. Closed only by `closeout`, once a PR naming it has merged, none is open, it isn't Blocked, and a human confirms the work is complete; or by `abandon` if the quickfix is dropped (§5). No spec, design, or slices, ever | `quickfix`, or filed directly by a developer |
| Implementation PR | GitHub PR | However many the work actually takes — each names the ticket in the `ADP-Ticket:` field, never with a closing keyword (§5) | Developer/agent, ad hoc or via `implement` |

### Standalone ADR path

| Artifact | Lives in | Lifecycle | Produced by |
|---|---|---|---|
| ADR ticket | GitHub Issue | The ticket of a standalone ADR; an ADR a change produces has no ticket of its own. Exists to give the ADR its number, and to hold any discussion before it's written. May pre-exist. Closed by its PR's merge (§5, Closing keywords), or by hand if the ADR is dropped before merging — never by `closeout` or `abandon` | `adr` (created only if one doesn't already exist) |
| Standalone ADR | Git (`<docs>/adr/<ticket>-<slug>.md`, §4) | As in the full lifecycle | `adr` |
| ADR PR | GitHub PR | Exactly one: the standalone ADR, any glossary updates, and the `superseded` updates to ADRs it replaces. Names the ADR ticket in `ADP-Ticket:` and carries `Closes #<ticket>` | `adr` |

---

## 4. Directory layout

### Scope

A **scope** is a `<category>/<name>` path in the monorepo — e.g., `products/app1`, `libs/compression_lib`. The categories are whatever top-level groupings the repo actually uses (§8, setup checklist). A scope is assumed to have a `<category>/<name>/docs/` directory, which is where that scope's ADP artifacts live. Scope is always a single path, never a list, and always exactly two levels deep.

The developer chooses the scope of each change. The rules:

- **Work that touches one scope** uses that scope.
- **Work that touches several scopes** (e.g., `products/app1` and `libs/compression_lib`) uses the scope where the bulk of the work happens — here, `products/app1`. This is best practice, not something a skill enforces.
- **Work with no meaningful home scope** — the rare repo-wide change, such as a global rename touching many scopes — specifies no scope. Its artifacts live in the repository's root `docs/`.

Throughout this document, **`<docs>`** means the chosen scope's `<category>/<name>/docs/`, or the root `docs/` when no scope is specified.

A change's scope decides only where its folder lives. Its slices, and so its tickets, cross scopes freely (Principle 6); tickets carry no scope of their own. A quickfix produces no git artifacts, so it has no scope either.

**Each ADR has its own scope,** chosen by the same rules as a change's: the scope the decision mainly governs, or the root `docs/` for a decision that is genuinely repo-wide. Within a change, it defaults to the change's scope. `adr` proposes a different one only when a decision clearly binds another scope — e.g., it constrains a library's public API — or the whole repo, and says so in the PR description. It never asks a question per ADR. The ADR's path is visible in the PR's diff, so the reviewer confirms or corrects the scope there. Because ADR names don't depend on their directory (below), correcting a scope is a plain file move.

**Glossary terms follow the same rule:** a term goes in the glossary of the scope whose code it describes, or in the root `docs/glossary.md` if it's used across the repo. Where a scope's glossary and the root glossary define the same term, the scope's definition wins within that scope.

### Layout

```text
<docs>/                          e.g. products/app1/docs/, or docs/ for no scope
  glossary.md                    ← this scope's domain terms; created when the first term is settled
  changes/
    104-checkout-flow/           ← change ticket number + slug from its title; never moves
      spec.md                    ← intent + specification (the what)
      design.md                  ← design, test seams, slices (the how)
  adr/
    104-idempotency-key-strategy.md   ← ticket number + decision slug;
    104-use-postgres-for-orders.md       permanent, never inside changes/
    212-retire-legacy-sessions.md     ← a standalone ADR, from its ADR ticket
```

A change folder never moves. Whether a change is current is work state, so the tracker holds it: the change is current while its change ticket is open (Principle 3). `list` shows every current change and where its folder is (§7).

**Numbering comes from tickets and is carried by names, not repeated in content.** The change folder is prefixed with the change ticket's number (one change, one folder); `spec.md` and `design.md` inherit it from the folder. An ADR's filename uses its change ticket's or ADR ticket's number (below). Slice tickets' own issue numbers never appear in git: a slice is identified in `design.md` by its slice id (`S1`, `S2`, …), and its ticket points back to that id (§5).

**The folder's slug comes from the change ticket's title** when `spec` creates the folder — a snapshot, not kept in sync if the title is edited on GitHub afterward. The number prefix, not the slug, is what guarantees uniqueness.

**ADRs are named `<ticket>-<slug>.md`, with no sequence number.** The prefix is the issue number of the change ticket whose design produced the ADR, or of the ADR ticket for a standalone ADR. The slug summarizes the decision, and it is what tells apart several ADRs from one change. `adr` keeps slugs unique within a change across every `<docs>/adr/` it writes to — the filesystem only prevents a clash within one directory, and one change's ADRs can land in several scopes. Issue numbers are unique across the repository, so:

- two open PRs can never race for the same name;
- an ADR's name is unique repo-wide, whatever `<docs>/adr/` it lives in;
- moving an ADR to another scope never renames it.

An ADR is referred to as `ADR-<ticket>-<slug>` (e.g., `ADR-104-idempotency-key-strategy`), in prose, in PRs, in code comments, and in `superseded_by`. The slug can be reworded freely during review; once the ADR merges, the name is permanent.

An ADR's filename carries no date, because the one date that matters — acceptance — is the merge, which no skill observes. Listing a directory groups ADRs by ticket, in roughly the order their tickets were filed. Exact acceptance order comes from git, e.g. `git log --diff-filter=A --format='%cs %s' -- <docs>/adr/`. Filesystem timestamps don't work for this: they reflect the local checkout, not the merge.

### Document structure

**`spec.md`** — the *what*, reviewed by whoever owns the problem (product, program management, engineering leads):

- **Intent** — problem, proposed outcome, affected users and systems, constraints, open questions. Copied from the change ticket's body (§5) and refined during the `spec` interview, so the *why* lives in git, not only on the tracker.
- **Specification** — externally visible behavior, as user stories or scenarios, using the glossary's terms.
- **Acceptance criteria** — how anyone can tell the change as a whole is done. `closeout` asks the human to confirm them before closing the change (§5, Closing), so they are checked once for the whole change, not just slice by slice.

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

    **The slice format is exact, because the `adp` CLI reads it (§7, Packaging).** `design.md` is read as CommonMark with no extensions, so nothing inside a code block counts, and a task-list box such as `[ ]` is plain text:

    - **Plain text** is an element's text, code-span content and link text, without markup, with each line break read as one space and surrounding whitespace trimmed; images and inline HTML add nothing. A list item's plain text is that of its first paragraph only. So emphasis such as `**Blocked by:**` is for readers only.
    - **Only top-level blocks count.** A heading or list inside a block quote or a list is prose.
    - **Slices** are the level-3 ATX headings (`###`) in the section under the design's one level-2 ATX heading whose plain text is `Slices`, in any case, and every level-3 heading in that section must be one. A section, or a slice, runs to the next heading of its own level or above, which may be ATX or setext. A slice's heading is `S<n>`, optional spaces or tabs, a colon, then the title: the rest of the plain text, trimmed and not empty. Only the first colon separates them, so a title may contain colons. `<n>` is a positive integer with no leading zeros, and each id is unique within the design. A design has at least one slice.
    - **Fields** are the items of the lists that sit directly in the slice, not nested in another list, whose plain text starts with `Blocked by` or `Dropped`, in any case, then optional spaces or tabs and a colon — the rule metadata keys follow (§5, Metadata lines). A slice has exactly one `Blocked by:` item, whose value — the rest of its plain text — is `none` or a comma-separated list of slice ids from the same design, with optional spaces; an id listed twice is one edge. It may have one `Dropped: <reason>` item (below), whose reason is prose and isn't checked. Each blocker that has a ticket becomes a native dependency on that ticket (§5, Tickets); a blocker marked `Dropped:` that has no ticket gets none, and so counts as satisfied. The `Blocked by:` edges form no cycle.
    - **Slice ids** and `none` are compared ignoring case, so `s2` is `S2`, in headings and fields alike.

    Everything else in a slice, including `Delivers:` and `Acceptance:`, is prose for readers and is never parsed. Anything that doesn't fit this format needs attention (§5).

    **Slice ids are permanent.** Once a design merges, a slice keeps its id for the life of the change, even if later slices are added, reordered in the document, or dropped. A dropped slice's id is never reused. Tickets find their slice by id, so renumbering would break them.

    **Slices are dropped, never deleted.** A slice that won't be built stays in `design.md`. One that has no ticket yet is dropped by a design amendment PR adding one line:

    ```markdown
    - **Dropped:** superseded by S5; cash payments were cut from scope.
    ```

    One that already has a ticket is dropped by running `abandon` on the ticket, which keeps or reverts whatever merged (§5).

    A slice is **finished** when its ticket is closed or it is marked `Dropped:`.

Design work sometimes shows that the spec needs to change. The design PR may amend `spec.md`; the change is visible in the diff, to the same reviewers who approved the spec.

**ADR** — written by `adr` from one template, whether it comes from a change or is a standalone ADR:

```markdown
---
status: accepted            # accepted | superseded
superseded_by: null         # e.g. ADR-212-idempotency-via-request-hash
---
# <The decision, as a short imperative title>

## Context
<The forces at play: what made a decision necessary.>

## Decision
<What was decided.>

## Consequences
<What follows, good and bad, including what this makes harder.>

## Alternatives considered
<Optional. Only alternatives whose rejection isn't obvious, each with why it lost.>

## Revisit if
<Observable conditions that would justify reopening this decision or a rejected
alternative. Required; "nothing foreseeable" is allowed, but must be said.>
```

Each section can be a sentence or two. The value is in recording that a decision was made, why, and what would change it — not in filling out sections.

### Frontmatter

Only ADRs have frontmatter. `spec.md` and `design.md` have none: whether a change is current, and how it ended, is on its change ticket (Principle 3).

An ADR's frontmatter holds only what its path can't say. The ticket number is the filename's prefix, and the scope is the directory above `docs/`. Repeating either would give a skill two places to read one fact, and nothing to say which wins if they disagree.

An ADR has no `proposed` status. The PR is the proposal, and merging it is acceptance, so an ADR only reaches the default branch already accepted — `adr` writes `status: accepted` from the start. The only later change is to `superseded`, made in the PR that adds the superseding ADR (`adr`, §7).

---

## 5. Ticket management

This section is the one place that says how ADP uses the tracker: what tickets look like, how PRs name them, how their status is worked out, and how `closeout` and `abandon` close them. The tracker skills in §7 — `spec`, `tickets`, `ensure-ticket`, `quickfix`, `adr`, `implement`, `closeout`, `abandon` and `list` — point here rather than restating these rules.

**The ticket lifecycle in brief:**

1. **Filing.** `spec` creates a change's change ticket, or adopts an existing issue, and `tickets` creates one slice ticket per slice of the merged design, adopting any that already exist; a quickfix or a standalone ADR is a single ticket.
2. **Working.** Every PR names its ticket in its `ADP-Ticket:` field, and no merge closes a change, slice or quickfix ticket.
3. **Finishing.** A standalone ADR's ticket closes when its PR merges. For everything else, `closeout` closes each ticket once a PR naming it has merged, none is open, it isn't Blocked, and a human confirms its work is done. Once every slice is finished, and a human confirms the spec's acceptance criteria and chooses the outcome, it closes the change ticket.
4. **Dropping.** `abandon` closes a change, slice or quickfix that won't be finished as *not planned*, keeping or reverting whatever has merged. A standalone ADR is dropped by closing its PR and ticket, or reversed later by a superseding ADR.
5. **Status.** `list` works out every status from GitHub and git; ADP keeps no state of its own. Anything outside the normal states needs attention.

Everything else in this section is detail behind these five rules. A change to ticket management that would make any of them false has to justify it (Principle 1).

### Metadata lines

The metadata ADP writes on GitHub is one line per fact, starting with `ADP-` so a reader can see where it came from:

| Key | Value | Where | Defined in |
|---|---|---|---|
| `ADP-Ticket:` | `#<num>` or `none` | PR description | PRs and the `ADP-Ticket:` field, below |
| `ADP-Spec:`, `ADP-Design:` | A path from the repository root, with no whitespace | Slice ticket body | Tickets, below |
| `ADP-Slice:` | `S<n>` | Slice ticket body | Tickets, below |
| `ADP-Outcome:` | `implemented`, `partially-implemented` or `abandoned` | First line of a comment on a closed change ticket | Status, below |

`<num>` and `<n>` are positive integers with no leading zeros.

ADP reads each key only where the table puts it, and reads it line by line. After leading whitespace is trimmed, a line *starts with a key* if it begins with the key, in any case, then optional spaces or tabs and the colon. Its value is the rest of the line with surrounding whitespace trimmed, and the line is *valid* only if that whole value has the key's form, in any case. So `ADP-Ticket: #12 34`, `ADP-Ticket: none for now` and the PR template's unfilled `#<num>` are all invalid. A line that starts with a key but isn't valid needs attention, since whoever wrote it meant something ADP can't read. Values are compared whole, ignoring case, so `#10` never matches `#107`, and `S2` never matches `S20`. A body has at most one line that starts with each key; more than one needs attention, since ADP can't tell which was meant. An `ADP-Outcome:` line counts only as a comment's literal first line, before any blank line; anywhere else in a comment it's ignored.

GitHub's own `Closes #<num>` and `Reverts #<num>` lines keep their usual form, since GitHub and other tools write them too. ADP reads `Reverts` lines in a PR description by the same rule, except that the key is followed by one or more spaces or tabs instead of a colon, with `#<num>` or `<owner>/<repo>#<num>` for this repository as the value, since GitHub's own revert button writes the second. A PR may have several `Reverts` lines, and each valid one counts. An invalid `Reverts` line is ignored rather than needing attention, since only a marker depends on it (Revert PRs, below).

### Issue kinds

ADP labels nothing. An issue's kind comes from how ADP uses it, worked out in this order:

1. **Change ticket** — its number `N` prefixes a change folder on the default branch: `<category>/<name>/docs/changes/<N>-<slug>/` or `docs/changes/<N>-<slug>/`.
2. **ADR ticket** — the ticket of a standalone ADR: its number prefixes an ADR file on the default branch, `<category>/<name>/docs/adr/<N>-<slug>.md` or `docs/adr/<N>-<slug>.md`, and no change folder.
3. **Slice ticket** — a sub-issue of a change ticket with a valid `ADP-Slice:` line whose id no other sub-issue of that change ticket has. Any other sub-issue of a change ticket, including a change or ADR ticket, is a finding about the change; one that isn't a change or ADR ticket has no kind. An issue with no kind isn't outside ADP: any skill given it reports the finding.
4. **Quickfix ticket** — any other issue that a PR names (PRs and the `ADP-Ticket:` field, below).

`<N>` is written with no leading zeros, so `0104-` never matches issue 104. `<slug>` is not empty. `<category>/<name>` is any directory two levels deep: ADP keeps no list of scopes. A change folder must contain `spec.md`. A change folder without one, a number that prefixes more than one change folder, and a change folder or ADR file whose number isn't an issue in this repository all need attention.

Any other issue is *outside ADP*. `quickfix` and `implement` take an open issue outside ADP as a quickfix ticket, and `spec` and `adr` adopt one (Tickets, below). An issue becomes a change or ADR ticket only when its spec or ADR PR merges; until then its open PR makes it a quickfix ticket (see the second gap below).

An issue's kind changes only in the two ways the known gaps below allow: an issue outside ADP becomes a quickfix ticket when a PR first names it, and a quickfix ticket whose spec or ADR PR merges becomes a change or ADR ticket. Neither harms anything, since each follows the gap it comes from. Otherwise, in the normal case, it never changes; only an edit by hand, such as removing a sub-issue link, can change it. Switching paths ends one ticket and starts another (Switching paths, below), so nothing is re-parented from one kind to another.

Identifying kinds by use leaves two known gaps, both accepted because they cause no harm and closing them would mean ADP adding state of its own, on GitHub or in git:

- **A quickfix ticket that no PR names yet can't be told apart from any other issue.** So `list` with no arguments can show a quickfix only once a PR names it.
- **An issue whose spec or ADR PR hasn't merged is treated as a quickfix ticket,** since that PR names it and it isn't yet a change or ADR ticket. Its open PR is what a skill finds: `list` shows it as a quickfix In progress, `closeout` reports the ticket In progress, and `abandon` stops on the open PR, so nothing is closed, and each hint points to the PR.

### Tickets

- **Tickets are thin.** No spec or design text duplicated into the issue body. A ticket exists to signal that work is happening, for planning, assignment and visibility — the durable record is the linked git artifacts.
- **Hierarchy and dependencies are native GitHub features, not a custom convention:** sub-issue links for change ticket → slice ticket, and native `blocked-by`/`blocking` dependencies between slice tickets. `gh issue create` sets them with `--parent`, `--blocked-by` and `--blocking`; `gh issue edit` uses `--parent`, `--add-blocked-by` and `--add-blocking`. A change ticket may itself be a sub-issue of a larger initiative, such as an epic or a roadmap item, and so may a quickfix or ADR ticket, as long as that initiative isn't a change ticket. ADP doesn't read or manage anything above them.
- **Issue type:** `Task` (GitHub's built-in type) for every kind of ticket. The type never decides a ticket's kind.
- **One ticket per slice** (Principle 6). `tickets` reads the merged `design.md` and creates one sub-issue of the change ticket per slice not marked dropped, with each slice's `Blocked by:` realized as native dependencies. It designs nothing itself: the slice breakdown was already reviewed and merged as part of the design (Principle 5). A change still gets a slice ticket even when the design has a single slice, so that `closeout`, `abandon` and `list` handle every change the same way. Work that is really one ticket's worth with no decisions in it belongs on the fast path, and `spec`'s interview checks for that up front (§7).
- **Existing issues are always a valid starting point** (Principle 9). `spec` and `adr` adopt an existing issue rather than creating one, and `quickfix` and `implement` accept any open issue outside ADP (§7 gives each skill's normal case). One check applies to adoption: `spec` and `adr` don't adopt an issue that is already an ADP ticket, since that issue is already carrying work — usually a quickfix being moved to another path (Switching paths, below). `ensure-ticket` looks for the sub-issue of the change ticket whose `ADP-Slice:` line has the given id before creating one, and brings it up to shape (type, title, body lines, dependency links) if it isn't already.
- **Recommended change ticket template** — the change's intent, especially useful when a change ticket is filed by a non-engineer rather than through `spec`:

    ```markdown
    ## Problem
    ## Proposed outcome
    ## Affected users and systems
    ## Constraints
    ## Open questions
    ```

    Not required — `spec`'s interview covers this ground when an issue starts bare — but a good shape to reach for when capturing intent ahead of a full spec. `spec` copies it into the Intent section of `spec.md` (§4).
- **Slice ticket body**, exactly these lines, plus anything else a person adds:

    ```markdown
    ADP-Spec: products/checkout/docs/changes/104-checkout-flow/spec.md
    ADP-Design: products/checkout/docs/changes/104-checkout-flow/design.md
    ADP-Slice: S2
    ```

    The ticket's title is the slice's title. The `ADP-Spec:` and `ADP-Design:` paths are for people; skills find the change through the sub-issue link. A quickfix or ADR ticket's body is free-form — whatever describes the change or the decision.

    An open slice ticket is *in shape* when it is exactly what `ensure-ticket` writes: type `Task`, its slice's title, exactly as written, `ADP-Spec:` and `ADP-Design:` lines giving its change folder's `spec.md` and `design.md`, and blocked-by dependencies on other tickets of its change that are exactly the tickets of its slice's `Blocked by:` slices (§4). Every `Blocked by:` slice not marked `Dropped:` must have a ticket, so a ticket whose blocker has none yet isn't in shape. One that isn't in shape needs attention (Keeping the tracker in sync, below). A ticket whose `ADP-Slice:` id isn't in the design, or whose change has no `design.md` yet, has no slice to match, and is an unknown slice instead.
- **A quickfix ticket is preferably created before the work starts,** but that order isn't enforced. Running `quickfix` afterward to backfill tracking for something already implemented is equally valid.
- **Who's working on a ticket is shown by its GitHub assignee, and ADP doesn't enforce it.** `implement` warns before starting on a ticket that is assigned to someone else or already has an open PR, and adds the current user as an assignee once the plan is approved (§7). Claiming isn't atomic — two sessions starting within seconds of each other could both pass the check. That risk is accepted: the worst case is two open PRs for one ticket, which `closeout` reports.

### PRs and the `ADP-Ticket:` field

- **PR template**, installed once via the setup checklist (§8), at `.github/pull_request_template.md`:

    ```markdown
    ## Metadata
    <!-- ADP-Ticket: an issue number, or none -->
    ADP-Ticket: #<num>

    ## Description
    ```

    A PR names exactly one ticket, chosen by what the PR does:

    | PR | `ADP-Ticket:` |
    |---|---|
    | Implementation | Its slice or quickfix ticket |
    | Revert (from `abandon`) | The ticket `abandon` was run on |
    | Spec, design, and any later amendment to the spec or design — including one `implement` proposes | The change ticket |
    | Standalone ADR | The ADR ticket |
    | Work outside ADP — dependency bumps, CI tweaks, other chores nobody needs to track | `none` |

    Work that spans two slices is split into one PR per slice. If it can't be split, the slices were drawn wrong, and a design amendment merges them. `none` is for work nobody needs to track. Anything that does need tracking gets a quickfix ticket.

- **The field's format is exact.** It's the PR description's one `ADP-Ticket:` line (Metadata lines, above); the template's comment line doesn't start with the key, so it's never read. A PR *names* the issue its field gives; a field whose number isn't an issue in this repository — a PR's number, say — needs attention. A PR with no `ADP-Ticket:` line at all, such as a bot PR from Dependabot, which doesn't use the template, is outside ADP, and every skill ignores it. One whose line isn't valid, including a template left unfilled, needs attention (Metadata lines, above). These field findings apply only to open PRs: a merged PR whose field isn't valid, or whose number isn't an issue, names no ticket and is otherwise ignored. The review guide (§8) checks the field.

    Skills find a ticket's PRs by this field, never by a text search of a PR's body or by GitHub's own PR-to-issue linking — both either miss non-closing references or track only PRs meant to close something. The current value is what counts: editing a PR's field is how a mistake in it is corrected.
- **PRs target the default branch.** Only open PRs, and PRs merged into the repository's default branch, count anywhere in ADP — for an issue's kind, its status, and what `closeout` and `abandon` list — and "merged" always means merged into the default branch. A PR closed without merging is ignored. A PR whose field names an issue but whose base is another branch doesn't count either; while it's open, it needs attention, whatever the issue's kind.
- **Revert PRs.** A revert PR that `abandon` creates carries a `Reverts #<N>` line as well as its `ADP-Ticket:`, and so should one written by hand. A *revert PR* is a merged PR with a valid `Reverts` line, whatever its `ADP-Ticket:` line says or even with none — the one use ADP makes of a PR outside ADP, since GitHub's revert button doesn't fill in the template — and a PR is *already reverted* when any revert PR's `Reverts` line gives its number, whatever ticket that revert PR names: a change's revert PRs name the change ticket, while the PRs they revert name its slice tickets. The line is informational: `closeout` and `abandon` use it to mark a PR as already reverted when they list a ticket's PRs, so the human doesn't have to work it out, and `abandon` never offers a revert PR itself for keep or revert. No status is worked out from it.

### Closing keywords

- **No PR on the full or fast path uses a closing keyword.** `Closes`/`Fixes`/`Resolves` would let a developer's belief that a fix is "just one PR" auto-close the ticket the moment that PR merges — but review can turn a believed-atomic fix into two PRs, and PRs can merge in a different order than they were authored, so no implementation PR can be safely trusted to know it's the last one. Every PR instead names its ticket in the `ADP-Ticket:` field, and every change, slice and quickfix ticket is closed by `closeout` or `abandon`, checked explicitly rather than inferred from a merge event.
- **A standalone ADR's PR does use one** (`Closes #<ticket>`). That path has exactly one PR by construction, so the reason above doesn't apply, and letting the merge close the ticket means git and the tracker change together. GitHub honours closing keywords only on PRs merged into the default branch, which ADP PRs always target.

### Keeping the tracker in sync with `design.md`

After a design amendment, re-running `tickets` brings the tracker back in line with `design.md`:

- it creates tickets for new slices;
- it creates a slice's blockers before the slice, so each new ticket's dependencies can be set;
- it brings every open ticket of a slice not marked `Dropped:` that isn't in shape (Tickets, above) back into shape, adding and removing dependency edges to match — only edges between tickets of the same change, so a dependency added by hand on another change's ticket is left alone;
- it never edits a closed ticket, and never closes an issue.

A slice with no ticket yet is a normal state (Needs tickets, below). Three ways the tracker can disagree with the merged design need attention, and `tickets` and `list` report them:

- **Out-of-sync slice ticket** — an open slice ticket that isn't in shape, such as one whose `Blocked by:` changed in a design amendment. Re-run `tickets`.
- **Open dropped slice** — a slice marked `Dropped:` whose ticket is still open. Run `abandon` on the ticket.
- **Unknown slice** — a slice ticket whose `ADP-Slice:` id isn't in the merged `design.md`, or whose change has no `design.md` yet. Fix the ticket's `ADP-Slice:` line, or, if the ticket is open, run `abandon` on it.

### Status

GitHub gives an issue only two states, open and closed, plus a close reason. ADP doesn't add labels or its own fields to fill the gap, because every normal state can be worked out from facts GitHub and git already keep: native dependencies, the PRs whose `ADP-Ticket:` field names the ticket, the close reason, and the change folder. `list` reports these states, and `design`, `tickets`, `quickfix`, `implement` and `closeout` decide from them (`abandon` decides from kinds and PRs, §7). Status is defined only for normal shapes: a ticket or change in any other shape has no status, and `list` shows the finding in its place (Needs attention, below). A finding about a change ticket, a PR that names it, its change folder or its `design.md` takes away the change's status. One about the change folder or `design.md` also takes away the status of each of its slice tickets, since their shape can't be checked. A finding about a slice or quickfix ticket, or about a PR that names it, takes away only that ticket's status. Its change keeps its own status, except that a change that would be Ready to close has none until the finding is resolved.

**Open slice or quickfix ticket** — the first row that matches:

| ADP status | Worked out from |
|---|---|
| Blocked, naming the blockers | A native blocker that is open, or that can't be read |
| In progress | An open PR names it |
| Ready to close | A merged PR names it |
| Ready to start | Otherwise |

**Closed slice or quickfix ticket:** its close reason, such as *completed* or *not planned*, with the merged PRs that name it. No open PR names a closed ticket; one that does needs attention.

**Open change ticket** — the first row that matches:

| ADP status | Worked out from |
|---|---|
| Designing | No `design.md` in the change folder |
| Needs tickets | A slice not marked `Dropped:` has no ticket |
| In progress | A slice isn't finished (§4), or an open PR names the change ticket |
| Ready to close | Otherwise |

Given a change ticket, `list` also shows one line per slice. Given a slice ticket, it also shows its change's status.

**Closed change ticket:** its outcome. A human chooses it when the change ticket is closed, and the closing skill records it in a comment on the change ticket whose first line is `ADP-Outcome: <outcome>`:

| Outcome | Meaning | Closed by | Close reason |
|---|---|---|---|
| `implemented` | Delivered as specified | `closeout` | *completed* |
| `partially-implemented` | Some of it shipped; the rest was dropped | `closeout` or `abandon` | *completed* from `closeout`, *not planned* from `abandon` |
| `abandoned` | Nothing of it remains | `abandon` | *not planned* |

The close reason says which skill ended the change: `closeout` closes as *completed*, because something was delivered, and `abandon` as *not planned*. The outcome says how it ended. The skill suggests one from what it can see — every slice ticket closed as *completed* suggests `implemented` — but the human decides, since only a human knows what actually remains on the default branch. `list` shows the outcome; no skill decides anything from it. `list` reads the latest comment, by creation time, whose first line is a valid `ADP-Outcome:` line; if there is none, it shows only the close reason.

**ADR ticket:** closed when its PR merges; `list` shows it as closed, with the path of every ADR file its number prefixes. One that is still open once its ADR is on the default branch needs attention: close it.

**Blocked tickets wait for `closeout`.** Slices build on each other — a walking skeleton blocks the slices that widen it — so most changes have a dependency chain, with parallel branches where slices are independent. A blocked ticket's work starts once every blocker is closed. Because only `closeout` closes slice tickets, each link in a chain waits for someone to run it, not just for the blocker's PRs to merge. That wait is kept short by making it visible rather than by loosening the rule: `list` shows which open tickets are ready to close, `implement` reminds the developer to run `closeout` once they believe a slice is finished, and `implement` stops on a ticket whose blockers are still open. Usually the same developer implements a chain's consecutive slices, so the person asked to confirm a blocker is complete is usually the one who did it.

**A closed ticket stays closed.** A defect found after a ticket closed — or after its change closed — is new work. It becomes a quickfix, or a new change if it's bigger, and its issue mentions the old ticket so GitHub cross-links them. Reopening would put an open ticket under a closed change ticket, which no skill expects. An open slice ticket under a closed change ticket needs attention.

### Needs attention

A shape that isn't one of the normal ones above needs attention. When a skill finds one, it doesn't guess. It changes nothing that isn't confirmed, says what it found, names the tickets, PRs, slices or folders involved, and suggests how to resolve it. A normal state that a skill doesn't act on — `closeout` finding a ticket In progress, say — isn't a finding: the skill reports it the same way, with the next step, but `list` doesn't count it as needing attention. Every skill decides from current state and keeps nothing between runs, so re-running after any fix is always safe.

A finding blocks only what it's about. `closeout` leaves a ticket that isn't ready open and moves on to the next one, and a finding about the change as a whole blocks only closing the change ticket. At the end, it reports everything it found.

These are the common findings and reports, with their hints. The list is deliberately incomplete: anything else is reported the same way, with whatever hint the skill can give.

| Skill | Finds | Hint |
|---|---|---|
| `spec`, `adr` | The issue to adopt is a change ticket | To change its spec or design, amend `spec.md` or `design.md` by a normal PR naming the change ticket. |
| `spec`, `adr` | The issue to adopt is a slice or quickfix ticket | Run `abandon` on it, then re-run without it, naming it as the ticket this work replaces. Or, if it's really a quickfix, finish it on the fast path. |
| `spec`, `adr` | The issue to adopt is an ADR ticket | Its decision is already recorded. Re-run without it; to reverse the decision, supersede it with a new ADR (`adr`). |
| `design` | The change isn't Designing | Amend `design.md` by a normal PR naming the change ticket; once it merges, re-run `tickets`. |
| `tickets` | The change is Designing | Merge the design PR, then re-run. |
| `tickets` | The change ticket is closed | Nothing to create. New work becomes a quickfix or a new change. |
| `implement` | A change ticket or ADR ticket | Pick a slice ticket that is Ready to start (`list <change>`). Any code a decision needs is a quickfix or a change. |
| `implement` | The ticket is Blocked | Run `closeout` on each blocker's change or quickfix. An ADR ticket blocker closes when its ADR PR merges; a blocker outside ADP is closed by whoever owns it. |
| `implement` | The ticket is closed | File a quickfix, or a new change, that mentions it. |
| `closeout` | A slice ticket | Re-run on its change ticket. |
| `closeout`, `abandon` | An ADR ticket | Nothing to do: its PR's merge closed it, or should have — close it by hand if it's still open. To reverse the decision, supersede it with a new ADR (`adr`). |
| `closeout` | A ticket is In progress | Merge or close its open PR, then re-run. |
| `closeout` | A ticket is Ready to start | Implement it (`implement`), or drop it (`abandon` on the ticket). |
| `closeout` | The human says a ticket's work isn't complete | Open the remaining PRs, then re-run; or drop the rest (`abandon` on the ticket, keeping what merged). |
| `closeout` | The change Needs tickets | Run `tickets`; or mark the slice dropped in a design amendment PR (§4). |
| `closeout` | The human says the acceptance criteria aren't met | Add a slice for the gap in a design amendment PR, run `tickets`, implement it, then re-run. Or, if the criteria asked for more than the change should deliver, amend them in `spec.md` by a normal PR, then re-run. |
| `closeout` | The human says nothing of the change remains | Run `abandon` on the change ticket. |
| `abandon` | The target is closed | Nothing to abandon. To remove code that already shipped, file a quickfix. |
| `abandon` | An open PR names the target or one of its tickets, including its own revert PRs | Merge it and re-run, which may change keep-or-revert choices. Or close it, first moving any work worth salvaging to a PR for another ticket. |
| `abandon` | `gh pr revert` fails because later work built on the PR | Write the revert by hand as a PR with `Reverts #<N>` and `ADP-Ticket:` naming the target, merge it, and re-run; or keep that PR instead. |
| `abandon` | The human declines the plan | Nothing was changed. Re-run with different choices whenever ready. |
| any | A PR naming an ADP ticket targets another branch | Retarget it to the default branch, or set its `ADP-Ticket:` to `none` if it's outside ADP. |
| any | An out-of-sync slice ticket, an open dropped slice, or an unknown slice (above) | As above. |
| any | An open PR names a closed ticket | Set its `ADP-Ticket:` to the right open ticket; a closed ticket stays closed, so new work gets a quickfix. |
| any | A line that starts with an `ADP-` key but isn't valid, or an `ADP-Ticket:` number that isn't an issue in this repository | Correct the line to the key's form (Metadata lines); in a PR, set `ADP-Ticket:` to the right issue, or `none` if the work is outside ADP. |
| any | Two change folders with the same number, a change folder without `spec.md`, a change folder or ADR file whose number isn't an issue, a sub-issue of a change ticket that is a change or ADR ticket or has no valid `ADP-Slice:` line, or two with the same id | Fix by hand: rename the folder or file that doesn't belong to the ticket, or give its number a leading zero (§8); add the missing `spec.md` by a normal PR; add the `ADP-Slice:` line by hand, or remove the sub-issue link; for a duplicate, remove the extra ticket's sub-issue link and close it. |

`implement`'s other two checks — the ticket is assigned to someone else, or already has an open PR — are warnings, not findings: it names them and asks whether to continue, since taking over or pairing on a ticket is sometimes intended.

The normal states and these findings are also the test cases for the `adp` CLI (§7, Packaging), which keeps the decision logic in tested code rather than in prose an agent re-interprets on every run.

Repo/org provisioning is deliberately not a skill finding — see §8.

### Closing (`closeout`)

`closeout` exists because nothing else in this protocol can reliably observe a PR being merged — a merge can happen through `gh`, the GitHub web UI, or auto-merge, with no ADP skill in the loop at that moment. So no implementation PR ever tries to guess whether it's "the last one"; closing is always a separate, deliberate, re-runnable check instead.

It takes a change ticket or a quickfix ticket, never a slice ticket or an ADR ticket: a slice ticket is closed through its change, and an ADR ticket by its PR's merge. One run:

1. **Closes finished tickets.** For each of the change's open slice tickets, or the quickfix ticket, that is Ready to close, it lists the PRs that name it, marking any already reverted. Ready to close is necessary but not sufficient: between one PR for a slice merging and the next one opening, an unfinished slice looks exactly like a finished one. So the human confirms the ticket's work is actually complete, and only then does `closeout` close it as *completed*. A ticket in any other state is reported and left open.
2. **Closes the change once nothing is left.** For a change that is Ready to close, it shows the acceptance criteria from `spec.md` and asks the human to confirm the change as a whole meets them — slices can each pass and still leave a gap between them. It then suggests an outcome, and the human chooses `implemented` or `partially-implemented` (Status, above). Confirmed → it closes the change ticket as *completed*, with the outcome comment. If nothing of the change remains, the change belongs to `abandon` instead.

Even a one-line quickfix needs a `closeout` run to close its ticket, not just a merge. That cost is accepted deliberately in exchange for never depending on a developer correctly guessing, before review happens, whether their fix will stay a single PR.

### Abandoning (`abandon`)

`abandon` is `closeout`'s counterpart for work that won't be finished. It takes a change ticket (drop the whole change), a slice ticket (drop one slice while the change continues), or a quickfix ticket — never an ADR ticket. A standalone ADR that hasn't merged is dropped by closing its PR and its issue by hand; one that has merged is permanent, and is reversed by a later ADR that supersedes it. One run:

1. **Stops on open PRs.** If any PR naming the target, or any of a change's tickets, is open — including revert PRs from an earlier run — it lists them and stops. It never closes a PR itself, since some of that work may be worth salvaging.
2. **Keep or revert.** For each slice or quickfix ticket — for a change, each of its slice tickets, open or closed — it lists the merged PRs that name it, other than revert PRs, marking any already reverted, and the human chooses keep or revert for the rest. A change ticket's own PRs — spec, design and amendments — are never offered: the change folder and its ADRs stay (§4). Revert → it creates a revert PR for each via `gh pr revert`, each carrying `Reverts #<N>` and an `ADP-Ticket:` naming the target — open throughout, even when the reverted PR's own ticket is closed — and stops until they're merged. Removing shipped code always goes through revert PRs a human reviews, never silently. If a revert won't apply cleanly because later work built on it, `gh pr revert` fails and `abandon` leaves the fix to the human.
3. **One confirmation of the whole plan.** Before confirming, it warns about two consequences: when an abandoned slice blocks others, those slices will look unblocked once it closes even though their prerequisite never landed; and when a single slice is dropped, the spec and design may now promise more than will be delivered, which a normal PR can amend. For a change ticket, the plan includes the outcome: it suggests one, and the human chooses `abandoned` or `partially-implemented`.
4. **Closes.** It closes each open ticket as *not planned*, with a comment listing any kept PRs, and, for a change ticket, closes it as *not planned* with the outcome comment. That comment also lists every ADR the change produced (`<change>-*.md` in any `<docs>/adr/`). Those ADRs stay `accepted`; if a decision no longer holds, a later ADR supersedes it (`adr`, §7). Abandoning a single slice ticket never closes the change ticket — `closeout` or a later `abandon` of the change does. `abandon` creates no PR other than reverts.

`abandon` is a separate skill rather than a `closeout` mode because it's the one skill that can remove shipped code: keeping it separate means no routine `closeout` run can ever reach a revert, and each skill's instructions stay focused on one flow. What the two share lives in the bundle's `references/` and the `adp` CLI (§7, Packaging).

### Switching paths

No path converts into another. When a quickfix turns out to need the full flow — review finds it's more than one ticket's worth, or it involves an ADR-worthy decision — the developer runs `abandon` on the quickfix ticket, keeping or reverting anything already merged, and then starts `spec`, naming the old ticket so the new change ticket mentions it. Going the other way, a change that turns out to be quickfix-sized is dropped with `abandon` on its change ticket and restarted with `quickfix`; that should be rare, since `spec`'s interview suggests `quickfix` before any change ticket exists. Switching paths always means ending the old ticket and starting a new one. Nothing is re-parented, so no skill ever has to handle an issue that started life as another kind.

---

## 6. Lifecycle

```mermaid
flowchart TD
    Idea(["Idea<br/>(or an existing issue)"]) --> Spec["`**spec**<br/>interview, then spec.md:<br/>intent, specification, acceptance<br/><i>creates the change ticket if needed,<br/>after confirmation</i>`"]
    Spec --> SpecReview[/"Human reviews &amp;<br/>merges spec PR"/]
    SpecReview --> Design["`**design**<br/>technical interview, then design.md:<br/>design, test seams, slices<br/><i>ADRs via **adr** and glossary terms,<br/>same PR</i>`"]
    Design --> DesignReview[/"Human reviews &amp;<br/>merges design PR<br/><i>including the slice breakdown</i>"/]
    DesignReview --> Tickets["`**tickets**<br/>one sub-issue per slice,<br/>blocked-by edges from design.md,<br/>via **ensure-ticket**`"]
    Tickets --> TicketsConfirm[/"Human confirms the<br/>issues before they're written"/]
    TicketsConfirm --> Implement["`**implement**, per unblocked slice ticket<br/>plan mode, then TDD at the agreed seams<br/><i>PR carries 'ADP-Ticket: #num' —<br/>never a closing keyword</i>`"]
    Implement --> ImplReview[/"Human reviews &amp;<br/>merges the slice's PR(s)"/]
    ImplReview -.->|not yet built| Verify["`future **verify** gh-aw review<br/><i>advisory only, never auto-merge</i>`"]
    ImplReview --> Closeout["`**closeout**<br/>for each ticket: a PR merged,<br/>none open, not Blocked?`"]
    Closeout -->|not ready| Report["Reports why, left alone —<br/>safe to run again later"]
    Closeout -->|ready to close| ConfirmDone[/"Human confirms the<br/>slice is complete"/]
    ConfirmDone -->|not complete| Report
    ConfirmDone -->|complete| CloseIt["Closes the ticket<br/><i>its dependents are now unblocked</i>"]
    CloseIt -->|once every slice<br/>is finished| AcceptConfirm[/"Human confirms the spec's<br/>acceptance criteria and<br/>chooses the outcome"/]
    AcceptConfirm -->|not met| Report
    AcceptConfirm -->|met| CloseChange["`Same **closeout** pass closes<br/>the change ticket as <i>completed</i>,<br/>with an 'ADP-Outcome:' comment<br/><i>if nothing remains,<br/>points to abandon instead</i>`"]
    CloseChange --> Done(["Done"])
```

### Fast path — small, single-ticket, decision-free changes

```mermaid
flowchart TD
    Change(["Small, single-ticket,<br/>decision-free change<br/>(or an existing plain issue)"]) --> Quickfix["`**quickfix**<br/>picks or creates the ticket<br/><i>preferably before implementation starts —<br/>not enforced; may equally well run<br/>after, to backfill tracking</i>`"]
    Quickfix --> Implementation["`Implementation — ad hoc or via **implement**<br/><i>however many PRs it actually takes —<br/>an outcome, not chosen up front</i>`"]
    Implementation --> Review[/"`Human reviews &amp; merges each PR<br/>— none carry a closing keyword; every<br/>PR's template records 'ADP-Ticket: #num'.<br/>Also confirms: one ticket's worth, no ADR-worthy<br/>decision — otherwise, bounce to the full flow`"/]
    Review --> Closeout["`**closeout**<br/>a PR merged,<br/>none open, not Blocked?`"]
    Closeout -->|not ready| Report["Reports why, stops —<br/>safe to run again later"]
    Closeout -->|ready to close| Confirm[/"Human confirms the work<br/>is complete"/]
    Confirm -->|not complete| Report
    Confirm -->|complete| CloseDirect["Closes the ticket"]
    CloseDirect --> Done(["Done"])
```

### Standalone ADR path — a decision with no code of its own

```mermaid
flowchart TD
    Decision(["A decision to record<br/>(or an existing issue)"]) --> Adr["`**adr**<br/>interview, then the ADR from the template,<br/>plus supersession updates<br/><i>creates the ADR ticket if needed,<br/>after confirmation</i>`"]
    Adr --> AdrReview[/"`Human reviews &amp; merges the PR<br/><i>'Closes #ticket' closes the ADR ticket</i>`"/]
    AdrReview --> Done(["Done"])
```

### Abandoning work — a whole change, one slice ticket, or a quickfix

```mermaid
flowchart TD
    Drop(["Work that won't be finished:<br/>a change ticket, one<br/>slice ticket, or a quickfix"]) --> Abandon["`**abandon**<br/>any open PR naming<br/>the target or, for a change,<br/>one of its tickets?`"]
    Abandon -->|yes| Stop["Lists them and stops —<br/>human merges, closes or salvages<br/>them, then re-runs"]
    Abandon -->|no| Choose[/"For each slice or quickfix<br/>ticket with merged PRs<br/>not yet reverted,<br/>human chooses keep or revert"/]
    Choose -->|any revert| Reverts["Creates revert PRs<br/>('Reverts #N', 'ADP-Ticket: #num')"]
    Reverts --> RevertReview[/"Human reviews &amp; merges<br/>the reverts, then re-runs"/]
    Choose -->|all kept, or<br/>nothing merged| Confirm[/"Human confirms the plan:<br/>each issue's closing and,<br/>for a change, its outcome"/]
    Confirm --> Close["Closes issues directly as<br/><i>not planned</i>, noting any<br/>kept code; a change ticket gets<br/>its 'ADP-Outcome:' comment"]
    Close --> Done(["Done"])
```

---

## 7. Skill set

### Full lifecycle

| Skill | Input | Output | Human checkpoint |
|---|---|---|---|
| `spec` | A conversation, an idea, or an existing issue; the change's scope, chosen by the developer, or none (§4); optionally, an abandoned quickfix ticket the change replaces | Normal with no issue, or an open issue outside ADP (§5, Issue kinds); won't adopt an issue that is already an ADP ticket (§5, Needs attention). Interviews to fill gaps (below), then writes `<docs>/changes/<change>-<slug>/spec.md` — intent, specification, acceptance criteria — plus glossary updates, in one PR. Creates the change ticket only if one doesn't already exist. When it replaces a quickfix ticket, the new change ticket's body mentions it (e.g. `Replaces #57`), which GitHub shows on both issues as a cross-reference, and its Problem section starts from that ticket's description | Confirmation before creating the change ticket; PR merge |
| `design` | A change whose spec is merged | Normal when the change ticket is open and Designing (§5, Status); a later design amendment is a normal PR instead. Interviews on the technical approach (below), then writes `.../design.md` — design, test seams, slices with ids and dependencies — plus an ADR for each decision significant enough to outlive the change, via `adr`, and glossary updates, in one PR. May amend `spec.md` in the same PR | PR merge |
| `tickets` | A change whose design is merged | Normal when the change ticket is open and has a status other than Designing (§5, Status). Reads the slices from `design.md` and, for each slice not marked dropped, invokes `ensure-ticket` (below) with the slice's title, id, change ticket, and `Blocked by:` edges. That creates tickets for new slices and brings existing ones in line with any amendment. Reports open dropped slices and unknown slices, and never closes an issue (§5, Keeping the tracker in sync). Re-runnable after a design amendment | In-session confirmation of the whole set of issue creations and edits, before any `ensure-ticket` calls |

### Fast path

| Skill | Input | Output | Human checkpoint |
|---|---|---|---|
| `quickfix` | A small, single-ticket, decision-free change — a description, or an existing issue | Normal with no issue, an open issue outside ADP, or an open quickfix ticket with a status (§5, Status). Checks the change is one ticket's worth with no ADR-worthy decision; if not, suggests `spec` or `adr`, and the developer decides. Uses the given issue, or creates one. Implementation from there is ad hoc or via `implement`, in whatever PRs it takes. `closeout` (below) is what actually closes the ticket | Confirmation before creating the issue; PR review confirms eligibility (§8) |

### Standalone ADR path

| Skill | Input | Output | Human checkpoint |
|---|---|---|---|
| `adr` | A decision to record, and optionally an existing issue. Also called by `design`, with the change ticket, for each of a change's decisions | Checks the decision deserves an ADR: it's hard to reverse, surprising without context, and the result of a real trade-off; if not, says so. Interviews to fill gaps (below). Proposes the ADR's scope (§4), writes `<docs>/adr/<ticket>-<slug>.md` from the template (§4), and scans every `<docs>/adr/` for ADRs this one supersedes, setting their `status` and `superseded_by` in the same PR. Called by `design`, it adds these to the design PR. For a standalone ADR, it's normal with no issue or an open issue outside ADP (§5, Issue kinds); it won't adopt an issue that is already an ADP ticket, creates the ADR ticket only if none was given, and opens the PR with `ADP-Ticket: #<ticket>` and `Closes #<ticket>` | For a standalone ADR, confirmation before creating the ADR ticket; PR merge |

### Shared

| Skill | Input | Output | Human checkpoint |
|---|---|---|---|
| `ensure-ticket` | A slice: its title, change ticket, change folder, slice id and `blocked-by` tickets | Creates the slice ticket (type `Task`, body lines per §5, sub-issue link, dependencies) only if the change ticket has no sub-issue with that `ADP-Slice:` id (Principle 9). If one exists, is open, and isn't in shape (§5, Tickets), brings it up to shape rather than leaving it as found | Covered by `tickets`' single batched confirmation |
| `implement` | A slice ticket, a quickfix ticket, or an open issue outside ADP | Normal when the ticket is open, with a status other than Blocked (§5, Status), taking an issue outside ADP as a quickfix ticket (§5, Issue kinds); warns if it's assigned to someone else or already has an open PR. Reads everything the ticket links to — spec, design, the slice, the relevant glossaries and ADRs, and whatever `CLAUDE.md`/`AGENTS.md` covers the touched code — then works out the implementation in the agent's plan mode. Once the plan is approved, adds the current user as an assignee — never removing anyone — then builds it test-first at the design's seams, and opens a PR carrying `ADP-Ticket: #<ticket>` — never a closing keyword (§5). More PRs if review splits the work. Ends by reminding the developer to run `closeout` on the ticket's change, or on the quickfix ticket, once they believe its work is complete | The plan, reviewed in-session before any code is written — its approval also covers the self-assignment; PR merge |
| `closeout` | A change ticket or a quickfix ticket, by number — never a slice or ADR ticket | Normal when the target is open. Closes each of the change's slice tickets, or the quickfix ticket, as *completed* once it's Ready to close and the human confirms its work is complete. Once the change is Ready to close and the human confirms the spec's acceptance criteria and chooses the outcome, closes the change ticket as *completed* with the outcome comment. A ticket that isn't ready blocks only its own close, never another's. Procedure: §5, Closing | Human confirmation that each ticket's work is complete before closing it; confirmation of the acceptance criteria and the choice of outcome before closing the change ticket |
| `abandon` | A change ticket (drop the whole change), a slice ticket (drop one slice while the change continues), or a quickfix ticket, by number — never an ADR ticket | Normal when the target is open and, for a change, every sub-issue of the change ticket is a slice ticket (§5, Issue kinds). It decides from kinds and PRs, not status, so a finding that takes away a ticket's status, such as an open dropped slice or an unknown slice, doesn't stop it. Stops while any PR naming the target or, for a change, any of its tickets is open. For each slice or quickfix ticket with merged PRs not yet reverted, other than revert PRs, the human chooses keep or revert; reverts go through revert PRs. Then closes each issue as *not planned*, with the outcome comment on a change ticket. Procedure: §5, Abandoning | Keep-or-revert choice for each ticket with merged work; one confirmation of the whole plan, including a change's outcome, before closing any issue; the normal merge of every revert PR |

### Utility

| Skill | Input | Output | Human checkpoint |
|---|---|---|---|
| `list` | Nothing, or one issue number | With a number: that issue's kind and ADP status, with the evidence — blockers, PRs, slices (§5, Status). With nothing: every open change ticket, from the change folders on the default branch, with its folder and its slices' statuses; every other open issue that a PR names, which is how quickfixes appear (§5, Issue kinds); and everything that needs attention among what it reads — every change folder on the default branch with its change ticket and that ticket's sub-issues, the ticket of every ADR file, and every open PR with a line that starts with `ADP-Ticket:`. Its main use is supplying the ticket numbers the other skills take as input | None — read-only |

### Interviewing (`spec`, `design` and `adr`)

`spec`, `design` and `adr` all start with an interview, and all follow the same discipline, written once in the bundle's `references/` (Packaging, below):

- **Ask until the open questions are resolved, one decision at a time**, preferring questions the codebase can't answer. Skip anything the conversation has already settled — when the discussion happened before the skill was invoked, the interview only fills gaps, and may be empty.
- **Hold terms to the glossaries.** When someone uses a term that conflicts with a glossary definition, say so at once ("the glossary defines *cancellation* as X, but you seem to mean Y — which is it?"). When a term is settled, add or update it in the right glossary (§4) in the same PR. A glossary holds definitions, what to call a thing and what to avoid calling it, and relationships between terms — never implementation detail.
- **Record decisions as they're made.** In `design`, a decision significant enough to outlive the change becomes an ADR in that PR, not in a later cleanup.

`spec`'s interview is about the problem and the behavior: who it's for, what they can do afterward, what's out of scope, how anyone will know it's done. It also checks early whether the work is one ticket's worth with no decision that would warrant an ADR. If so, it suggests `quickfix` instead (Principle 10), and the developer decides. `design`'s is about the approach: alternatives, the seams to test at, what each slice delivers, and what blocks what. `adr`'s is about one decision: the forces behind it, the alternatives, and what would justify revisiting it.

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

ADP ships as a single bundle — e.g., a Claude Code plugin — installed as a whole, together with the `adp` command-line tool. Installing an individual skill on its own isn't supported, because the skills depend on each other's artifacts: `tickets`, `closeout` and `list` rely on the slice format `design` writes, `closeout` relies on the ticket shape `ensure-ticket` guarantees, `spec`, `design` and `adr` share one interviewing discipline, and every PR-inspecting skill depends on the `ADP-Ticket:` field (§5).

```text
adp/
  <manifest>              e.g. plugin.json
  skills/
    spec/SKILL.md
    closeout/SKILL.md
    ...                   one directory per skill in this section
  references/             instructions shared by several skills
```

Each skill stays focused on its own flow and points to shared material by relative path (e.g., `../../references/...`) rather than repeating it. What's shared:

- **`references/`** — procedures and rules more than one skill follows, written once. For example: the interviewing discipline and glossary format (`spec`, `design`, `adr`); the slicing rules and slice format (`design`, `implement`); the ADR template (`adr`); and the needs-attention findings with their hints (§5).
- **The `adp` CLI** — the mechanical GitHub and git queries behind those procedures, as tested code rather than prose an agent must reproduce correctly each time: an issue's kind, a ticket's PRs, a design's slices, the normal statuses of tickets and changes, and the needs-attention findings (§5, Status and Needs attention). It is the single place ADP status is worked out, so anything else that needs it later, such as a GitHub Projects workflow (§9), calls it rather than reimplementing it. It uses the developer's existing `gh` login, and is released and versioned together with the bundle; each skill declares it as a requirement.

**Packaging depends on the agent harness.** The layout above is one example. Harnesses — Claude Code, Codex, Pi and others — differ in how skills are installed and found: some don't support nested skill directories, so skills are flattened and prefixed (`adp-spec`, `adp-design`, …), and some may not resolve a relative path to shared `references/`. ADP defines the skills, the shared references and the CLI; how they're packaged for each harness is decided per harness (§9).

The skills and the `adp` CLI require the GitHub CLI (`gh`) at a version that supports issue types, sub-issues and dependencies (§5); the setup checklist (§8) confirms it.

---

## 8. Supporting documents (human-run, not skills)

Not everything in this protocol is a skill. Two things are checklists a human works through directly, because what they cover either needs admin permissions no skill should hold (Principle 4) or needs judgment no automated mechanism can enforce.

### Setup checklist

Provisioning a repository or organization for this protocol needs admin-level actions — configuring org issue types, branch protection, Actions permissions for a future `verify` workflow — that shouldn't be delegated to an agent regardless of convenience. A living document (e.g. `docs/adp-setup.md`), not a one-time note, since it's also what a human checks against when standing up a *new* repo under the same organization:

- Confirm GitHub as the tracker (already decided for this project).
- Install the ADP bundle and the `adp` CLI (§7, Packaging), and confirm the GitHub CLI (`gh`) is installed at a version that supports issue types, sub-issues and dependencies.
- Confirm the repository is owned by an organization, since GitHub offers issue types only to organizations, and that the org's issue types include `Task`, which ADP uses for every kind of ticket (§5).
- Confirm the monorepo's `<category>/<name>` scopes (§4) — e.g., `products/`, `libs/` — and that each scope has a `docs/` directory, plus a root `docs/` for work with no home scope.
- Configure branch protection / required reviews on the default branch, consistent with Principle 4 (no self-merge).
- Give agents least-privilege GitHub access. An agent runs with the developer's own `gh` credentials or a dedicated token. Either way, that identity needs write access to issues, PRs and branches, and nothing more. It has no admin rights, and it isn't on any branch-protection bypass list — otherwise branch protection doesn't stop an agent merging its own PR.
- Install the PR template (`.github/pull_request_template.md`) with its `ADP-Ticket:` metadata field — how every skill finds a ticket's PRs (§5).
- Leave GitHub's automatic closing of issues by merged PRs enabled. A standalone ADR's PR closes its ticket through `Closes #<ticket>` (§5); with that setting off, the ADR ticket stays open and needs attention.
- When adopting ADP in a repository that already has history:
    - Existing ADRs stay where they are, under their existing names, and are referred to by those names. The one exception: a name that starts with a number with no leading zero, such as `7-use-kafka.md` or `2023-01-05-use-kafka.md`, gets one (`07-use-kafka.md`, `02023-01-05-use-kafka.md`), since ADP would otherwise read that number as an ADR ticket's (§5, Issue kinds); links to it are updated in the same PR. New ADRs follow ADP's naming (§4). When a new ADR supersedes an old one, the old file gets `status` and `superseded_by` frontmatter if it doesn't already have it.
    - Existing folders under a `<docs>/changes/` get the same treatment: one whose name starts with a number with no leading zero, such as `2024-q1-release/`, gets one, or moves out of `changes/`, since ADP would otherwise read that number as a change ticket's (§5, Issue kinds).
    - Existing glossaries, or glossary-like files such as `CONTEXT.md`, move to `<docs>/glossary.md` for their scope (§4).
    - Work already in flight finishes the way it started. Anything that needs tracking from here on gets a quickfix ticket, backfilled if necessary (§5, Tickets). Only new changes start with `spec`.
- Confirm `CLAUDE.md`/`AGENTS.md` coverage per scope (or at the root), since `implement` sessions draw on it for context — and make sure it tells every agent to read the root `docs/glossary.md` and the glossary of each scope it works in (Principle 11). Without that instruction, a new agent or LLM starts without the vocabulary.
- (Later, optional) Install a `verify` `gh-aw` workflow once one exists — needs Actions permissions.

### Review guide

A checklist consulted during PR review, alongside whatever else a reviewer already checks.

- **Spec PRs.** The intent is captured, the behavior is described from the user's side in the glossary's terms, and the acceptance criteria would let anyone tell the change is done. No implementation decisions — those belong in the design.
- **Design PRs — slices.** Each slice is vertical (or a justified foundation or wide-refactor step), demoable or verifiable on its own, and small enough for one agent session. The first slice is a walking skeleton or foundation. Each `Blocked by:` is a real prerequisite, so independent slices can run in parallel. Slice ids are unique, and none from an earlier version of the design have been renumbered, reused or deleted — a slice that won't be built is marked `Dropped:` instead, or its ticket abandoned (§4).
- **Glossary.** New or changed terms are in the right glossary (§4), contain no implementation detail, and don't conflict with existing definitions.
- **ADRs.** The decision passes `adr`'s three tests — hard to reverse, surprising without context, a real trade-off. Its "Revisit if" names conditions someone could actually observe. It sits in the scope the decision actually governs (§4), not just the change's scope by default; if not, move the file — its name doesn't change.
- **ADR supersession.** `adr` proposes updates to the ADRs a new one supersedes, in any `<docs>/adr/`. Check them, and check for any it missed: a superseded ADR gets `status: superseded` and `superseded_by` naming the new ADR, in the same PR.
- **`ADP-Ticket:` field.** Every PR has it, naming exactly one open issue — the right one for what the PR does (§5) — or `none` for untracked work, and targets the default branch. No PR carries a closing keyword (`Closes`, `Fixes`, `Resolves`) except a standalone ADR's PR (§5, Closing keywords): one would close its ticket on merge, skipping `closeout`'s confirmation, and nothing in ADP would notice. A PR that should name a ticket and doesn't is invisible to `closeout` and `abandon`. If `none` is covering work that should be tracked, ask for a quickfix ticket.
- **`quickfix` eligibility.** Confirm the change is one ticket's worth of work — nothing that should be split into slices — and involves no decision that would warrant an ADR. If either doesn't hold, don't merge it. The developer runs `abandon` on the quickfix ticket and starts the full flow with `spec`, naming the old ticket (§5, Switching paths).

---

## 9. Open questions / deferred

- **GitHub Stacked PRs for slice dependency chains.** Public preview as of this writing. Deferred — the default is sequential (a blocked slice waits for its blocker to close), and every ADP PR targets the default branch (§5). Revisit only if that wait becomes a real bottleneck in practice, not preemptively.
- **`verify` automation.** The hook (spec and design stay at a live, resolvable path, since change folders never move) exists now; the actual `gh-aw` workflow, or similar mechanism, is deferred.
- **`superseded_by` linking between specs for the same scope.** Deferred — changes are ordered by change ticket number, which is sufficient until there's a specific need to make a replacement relationship explicit.
- **Fully unattended `closeout`** (no human present to confirm at all — e.g., a scheduled run). The default always asks a human to confirm the work is complete before closing a ticket, and to choose a change's outcome; skipping that entirely is a different, lower-stakes-tolerant scenario that is deferred.
- **Outcomes live only in the tracker.** A change's outcome is recorded on its change ticket, not in git (Principle 3), so a repository moved to another tracker loses it. Revisit if ADP ever supports another tracker, or if the outcome turns out to be needed where only the repository is available.
- **Packaging per harness, and installing individual skills.** Deferred. ADP ships as one bundle with the `adp` CLI (§7, Packaging), but how skills are named, laid out and share `references/` differs between agent harnesses. Decide each harness's packaging when ADP first targets it; a build step that generates each harness's layout from one source is the likely shape. The same step could copy `references/` into each skill directory if single-skill installs become a real need, with a CI check that the copies match.
- **GitHub Projects integration.** Deferred. Every ADP ticket status can be worked out from GitHub's own data (§5, Status), so a future Action can drive a Projects board's Status field from the same `adp` CLI `list` uses. Add labels or custom fields only if a Projects workflow turns out to need a signal that can't be worked out that way.
- **Cross-change dependencies, ADP version markers, branch naming.** Deferred until real use needs them. Slice `Blocked by:` names only slices in the same change; a dependency on another change's slice can be added by hand as a native GitHub dependency, and ADP's skills treat it like any other blocker. Artifacts carry no ADP version, so a later format change will need a migration note rather than detection. Branch names are left to team convention.
- **Founding documents.** A project may start from documents written outside of ADP. A map like `ARCHITECTURE.md` stays outside ADP: agents read it through `CLAUDE.md`/`AGENTS.md`, and a standalone edit to it carries `ADP-Ticket: none`. A founding *spec* is different, and ADP has one example so far, its own `tools/adp/docs/adp.md`. Decide how to treat founding specs if the pattern recurs.
- **Multi-tracker adapters, formal verification-evidence schema, living/delta specs.** Explicitly out of scope until ADP has been run on real work and a concrete need appears.

---

## Appendix A: Inspirations and attributions

ADP synthesizes specific mechanics from several existing SDD/SDLC efforts examined during design, rather than inventing a methodology from scratch (§1). Noted here for acknowledgement and credit, not as a citation apparatus — ADP wasn't developed in a vacuum. This section is expected to grow as design continues.

- **Matt Pocock's skills** (`mattpocock/skills`) — the largest single influence on ADP's content: tracer-bullet vertical slices sized to one context window, with the wide-refactor expand/migrate/contract exception (`to-tickets`); blocking edges as native tracker links; the interview-first approach of `grill-with-docs`; the glossary discipline of `CONTEXT.md` and `domain-modeling` — definitions only, terms to avoid, conflicts called out on the spot, per-context files beside per-context ADRs; the three tests for whether a decision deserves an ADR, and the idea that an ADR can be a few sentences; and agreeing test seams, as high and as few as possible, before implementation.
- **Addy Osmani's agent-skills** (`addyosmani/agent-skills`) — vertical slicing as the default task breakdown (`planning-and-task-breakdown`), and incremental implementation; the Context, Decision, Alternatives and Consequences sections of ADP's ADR template (`documentation-and-adrs`).
- **GitHub Spec Kit** — independently testable, prioritized user stories as slices of a spec; `taskstoissues` as a precedent for pushing a task breakdown into GitHub issues; the `spec → plan → tasks` naming lineage.
- **OpenSpec** — the capability-scoped directory pattern that informed ADP's scope-based `docs/` layout; the propose/apply/archive lifecycle framing.
- **AWS's AI-DLC** — the walking skeleton as the first unit of delivery; its workflow-profile spectrum (Classic, Express, Feature, Bugfix, Refactor, and others) also helped shape ADP's split between the full lifecycle and its lighter paths.
- **Anthropic's AI-Native SDLC Playbook** — the intent template used for the change ticket and the Intent section of `spec.md` (§4–§5), adapted from `intent.md`; the "linkage as the minimum bar" framing for artifacts with an external counterpart (Principle 9); and `CLAUDE.md` as durable, versioned context for agent sessions (§8).
- **"Decision records were written for people who remember"** ([StartupStash blog](https://blog.startupstash.com/decision-records-were-written-for-people-who-remember-e740e7192288)) — the ADR template's "Revisit if" section: a decision record should say what would justify reopening it.
- **Earlier practice** — the ideas behind vertical slicing long predate these tools: tracer bullets (Hunt and Thomas, *The Pragmatic Programmer*), the walking skeleton and "elephant carpaccio" (Alistair Cockburn), and agile story splitting; Michael Nygard's original ADR format.
