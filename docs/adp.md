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
4. **Agents draft, humans decide.** Every artifact-producing step ends in a draft — a PR, or a proposed set of tracker changes — never a completed action. No skill merges its own PR, closes a ticket without a human's confirmation, or starts the next lifecycle step on its own. A step may follow a shared procedure (e.g., the ADR procedure, §7, Packaging); its writes are covered by that step's checkpoint. Git artifacts are gated by a human PR merge; tracker artifacts (which have no PR mechanism) are gated by an explicit human confirmation before the skill writes to GitHub. There are no exceptions: even a purely mechanical PR is merged by a human like any other. A human owns every outcome; "an agent did it" is never a complete explanation for anything that shipped. Admin-level actions (org/repo configuration) are never delegated to a skill at all — see §8.
5. **Approve the what before the how.** A spec is approved (merged) before design starts. A design, including its slice breakdown, is approved before any tickets are created. Tickets exist before implementation starts. Each step is its own document and its own PR, so each approval has a clear scope and audience.
6. **Work is broken into vertical slices, and a ticket is a slice.** A slice is a narrow but complete path through every layer the change touches — demoable or verifiable on its own, and sized so one agent session can implement it. The first slice is usually a walking skeleton or a foundation the others build on; later slices widen it. Slices cross project boundaries whenever the work does: concurrency comes from the slice dependency graph, not from which directories the work touches. Horizontal work is the exception, used only where slicing is the wrong tool: a shared foundation every slice needs, or a wide mechanical refactor (sequenced expand → migrate → contract).
7. **Documentation lives next to the code it documents.** Each project's docs live in its own `docs/` (§4), not a central docs tree. The root project's `docs/` also holds the rare work that is genuinely repo-wide.
8. **Related artifacts for one change are colocated; permanent knowledge is not.** Everything specific to a single change (spec, design) lives together in one folder. ADRs and glossaries outlive any change, so they never sit inside a change folder.
9. **ADP meets work already in flight.** A change or quickfix ticket doesn't have to originate from an ADP skill — a plain issue filed by a program manager or another function is a valid starting point. `spec` and `quickfix` always start from an issue, whoever filed it, and `tickets` attaches to a slice's existing ticket rather than duplicating it. Where an ADP artifact might also have a counterpart in another system of record, ADP takes linkage as the minimum bar — every ADP artifact with an external counterpart references it, rather than requiring one system be declared the sole source of truth for everything.
10. **Work that doesn't need the full flow gets a genuinely lighter path, not a shrunk version of the full one.** Ceremony that doesn't fit the size of a change is what pushes people to route around the protocol entirely. A small, single-ticket piece of work takes the fast path: one quickfix ticket and however many PRs the work takes — no spec, no design, no slices. It is either a code change with no decision worth an ADR, or the recording of one decision with no code of its own, whose only git artifact is the ADR. The fast path isn't the full flow with steps skipped; it's a different, deliberately minimal shape.
11. **One vocabulary per project, written down.** Domain terms are defined once, in a glossary next to the code (§4), and every agent reads it. Agents and LLMs change between sessions; a written glossary is what keeps their language, and the code they write, consistent.

---

## 3. Artifact model

ADP has two paths. A **change** is the full lifecycle: a change ticket plus its change folder of spec and design, delivered through slice tickets. A **quickfix** is the fast path, which also records a decision that has no code of its own. Both start from an issue, which anyone can file and `capture` can write from a conversation: a change starts with `spec`, and a quickfix with `quickfix`.

### Full lifecycle

This section says where each artifact lives and what produces it. The rules for each are in the sections it points to.

| Artifact | Lives in | Summary | Produced by |
|---|---|---|---|
| Change ticket | GitHub Issue | The change's intent and work state; filed by anyone, or by `capture` (§5: Issue kinds, Status, Closing) | `spec`, which adopts the issue |
| Specification | Git (`<docs>/changes/<change>-<slug>/spec.md`, §4) | The *what* (§4, Document structure); approved before design starts (Principle 5) | `spec` |
| Design | Git (`.../design.md`) | The *how*, including the slice breakdown (§4, Document structure); approved before any tickets exist (Principle 5), and may be amended by PR | `design` |
| ADR | Git (`<docs>/adr/<change>-<slug>.md`, in the ADR's own project, §4) | A decision that outlives the change (§4: naming, ADR template, Frontmatter) | The ADR procedure, followed by `design`, or by `adr` given the change ticket directly |
| Glossary | Git (`<docs>/glossary.md`, one per project, the root project included) | Permanent domain terms (§4, §7 Interviewing) | `spec`, `design`, `adr` |
| Slice ticket | GitHub Issue (sub-issue of the change ticket) | One per slice not marked `Dropped:`; thin and disposable (§5, Tickets); closed by `closeout` or `abandon` (§5) | `tickets` |
| Implementation PR | GitHub PR | Usually one per slice, sometimes more if review splits it; names its ticket (§5, PRs); merged by a human | `implement` |

### Fast path (quickfix)

| Artifact | Lives in | Summary | Produced by |
|---|---|---|---|
| Quickfix ticket | GitHub Issue | Thin; no spec, design or slices, ever (Principle 10); closed by `closeout` or `abandon` (§5) | `quickfix`, which adopts an issue filed by anyone, or by `capture` |
| Implementation PR | GitHub PR | However many the work actually takes; each names the ticket (§5, PRs) | `quickfix`, or a developer who finishes the ticket by hand |
| ADR | Git (`<docs>/adr/<ticket>-<slug>.md`, §4) | A decision with no code of its own, in place of implementation PRs (§7, `quickfix` and `adr`); otherwise as in the full lifecycle | The ADR procedure, followed by `quickfix --adr` |

### Founding documents

A project may start from documents written outside of ADP, such as a PRD, `ARCHITECTURE.md` or ADP's own `docs/adp.md`. ADP doesn't produce or track them, but its work reads them as guidance. The project's `CLAUDE.md`/`AGENTS.md` names each one, says where it is and how to use it, and agents read them through it. A document it doesn't name isn't a founding document.

- **A spec or design PR, or a quickfix's amendment PR, may amend one where its work requires it,** adding to, changing or removing what the document says. Its description names each change to the document and says why.
- **An implementation PR doesn't amend one as a side effect of its work.** For a slice, the amendment goes in a spec or design amendment PR, which `implement` opens first (§7, Implementation). For a quickfix, it goes in an amendment PR of its own that names the same quickfix ticket, which `quickfix` opens first.
- **Any other edit is standalone:** made outside ADP with `ADP-Ticket: none`, or through ADP as its own work, such as a quickfix. ADP doesn't police which.

---

## 4. Directory layout

### Project

A **project** is a directory whose work is documented in its own `docs/` — a product, component, library, tool, script and so on — e.g., `products/app1`, `libs/compression_lib`. A project can be at any depth, and one project can sit inside another. The repository root is always a project, the **root project**, and its `docs/` also holds repo-wide work. A repository that isn't a monorepo usually has only the root project. "Repository" always means the whole, never one project.

A project is named by its **project path**, relative to the repository root, with `.` for the root project. It's always a single path, never a list.

The developer chooses the project each change belongs to. The rules:

- **Work that touches one project** belongs to that project.
- **Work that touches several projects** (e.g., `products/app1` and `libs/compression_lib`) belongs to the project where the bulk of the work happens — here, `products/app1`. This is best practice, not something a skill enforces.
- **Repo-wide work** — the rare change with no one project as its home, such as a global rename touching many projects — belongs to the root project.

Throughout this document, **`<docs>`** means the chosen project's `<project-path>/docs/`, which for the root project is `docs/`.

A change's project decides only where its folder lives. Its slices, and so its tickets, cross projects freely (Principle 6); tickets carry no project of their own. A quickfix carries none either; an ADR it records goes in one by the ADR rule below.

**Each ADR has its own project,** chosen by the same rules as a change's: the project the decision mainly governs, or the root project for a decision that is genuinely repo-wide. Within a change, it defaults to the change's project; on the fast path there's no default, and `adr` proposes the project the decision governs. Within a change, `adr` proposes a different one only when a decision clearly binds another project — e.g., it constrains a library's public API — or the whole repo, and says so in the PR description. It never asks a question per ADR. The ADR's path is visible in the PR's diff, so the reviewer confirms or corrects the project there. Because ADR names don't depend on their directory (below), correcting the project is a plain file move.

**Glossary terms follow the same rule:** a term goes in the glossary of the project whose code it describes, or in the root project's `docs/glossary.md` if it's used across the repo. Where several glossaries define the same term, the innermost project's definition wins within that project; the root project's glossary is the outermost.

### Layout

```text
<docs>/                          e.g. products/app1/docs/, or docs/ for the root project
  glossary.md                    ← this project's domain terms; created when the first term is settled
  changes/
    104-checkout-flow/           ← change ticket number + slug from its title; never moves
      spec.md                    ← intent + specification (the what)
      design.md                  ← design, test seams, slices (the how)
  adr/
    104-idempotency-key-strategy.md   ← ticket number + decision slug;
    104-use-postgres-for-orders.md       permanent, never inside changes/
    212-retire-legacy-sessions.md     ← an ADR recorded on the fast path, from its quickfix ticket
```

A change folder never moves. Whether a change is current is work state, so the tracker holds it: the change is current while its change ticket is open (Principle 3). `list --changes` shows every current change and where its folder is (§7).

**Numbering comes from tickets and is carried by names, not repeated in content.** The change folder is prefixed with the change ticket's number (one change, one folder); `spec.md` and `design.md` inherit it from the folder. An ADR's filename uses its change ticket's or quickfix ticket's number (below). Slice tickets' own issue numbers never appear in git: a slice is identified in `design.md` by its slice id (`S1`, `S2`, …), and its ticket points back to that id (§5).

**The folder's slug comes from the change ticket's title** when `spec` creates the folder — a snapshot, not kept in sync if the title is edited on GitHub afterward. The number prefix, not the slug, is what guarantees uniqueness.

**ADRs are named `<ticket>-<slug>.md`, with no sequence number.** The prefix is the issue number of the change ticket the ADR belongs to, or of the quickfix ticket that recorded it. The slug summarizes the decision, and it is what tells apart several ADRs from one change. `adr` keeps slugs unique within a change across every `<docs>/adr/` it writes to — the filesystem only prevents a clash within one directory, and one change's ADRs can land in several projects. Issue numbers are unique across the repository, so:

- two open PRs can never race for the same name;
- an ADR's name is unique repo-wide, whatever `<docs>/adr/` it lives in;
- moving an ADR to another project never renames it.

An ADR is referred to as `ADR-<ticket>-<slug>` (e.g., `ADR-104-idempotency-key-strategy`), in prose, in PRs, in code comments, and in `superseded_by`. The slug can be reworded freely during review; once the ADR merges, the name is permanent.

An ADR's filename carries no date, because the one date that matters — acceptance — is the merge, which only git's history records. Listing a directory groups ADRs by ticket, in roughly the order their tickets were filed; `list --adrs` lists every ADR with its status (§7).

### Document structure

**`spec.md`** — the *what*, reviewed by whoever owns the problem (product, program management, engineering leads):

- **Intent** — problem, proposed outcome, affected users and systems, constraints, open questions. Started from the change ticket's body (§5) and refined during the `spec` interview, so the *why* lives in git, not only on the tracker.
- **Specification** — externally visible behavior, as user stories or scenarios, using the glossary's terms.
- **Scenarios** (optional) — the behavior as test cases, each with a permanent id, that the acceptance criteria can point to.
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

    ### S2: Declined cards show an error
    - **Delivers:** a declined card shows an error and leaves the order unpaid.
    - **Acceptance:** ...
    - **Blocked by:** S1
    ```

    **The slice format is exact, because the `adp` CLI reads it (§7, Packaging).** `design.md` is read as CommonMark, so nothing inside a code block counts, and emphasis such as `**Blocked by:**` is for readers only:

    - **Slices** are the `###` headings under the design's one `## Slices` heading, each `S<n>: <title>`. Every `###` heading in that section is a slice, and a design has at least one. `<n>` is a positive integer with no leading zeros, and each id is unique within the design.
    - **Fields** are list items directly in the slice. A slice has exactly one `Blocked by:` item, whose value is `none` or a comma-separated list of slice ids from the same design, and may have one `Dropped: <reason>` item (below), whose reason is prose. The `Blocked by:` edges form no cycle.
    - **`Blocked by:` is the only source of a ticket's blockers.** How they decide a ticket's status is in §5, Status.

    Everything else in a slice, including `Delivers:` and `Acceptance:`, is prose for readers and is never parsed. Anything that doesn't fit this format needs attention (§5). The exact grammar — which text counts, where a section ends, case and whitespace — is defined in the `adp` CLI's spec and tested there, not here.

    **Slice ids are permanent.** Once a design merges, a slice keeps its id for the life of the change, even if later slices are added, reordered in the document, or dropped. A dropped slice's id is never reused. Tickets find their slice by id, so renumbering would break them.

    **Slices are dropped, never deleted.** A slice that won't be built stays in `design.md`. One that has no ticket yet is dropped by a design amendment PR adding one line:

    ```markdown
    - **Dropped:** superseded by S5; cash payments were cut from scope.
    ```

    One that already has a ticket is dropped by running `abandon` on the ticket (§5).

    A slice is **finished** when its ticket is closed or it is marked `Dropped:`.

Design work sometimes shows that the spec needs to change. The design PR may amend `spec.md`; the change is visible in the diff, to the same reviewers who approved the spec.

**ADR** — written by `adr` from one template, whether it comes from a change or a quickfix:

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

An ADR's frontmatter holds only what its path can't say. The ticket number is the filename's prefix, and the project is the directory above `docs/`. Repeating either would give a skill two places to read one fact, and nothing to say which wins if they disagree.

An ADR has no `proposed` status. The PR is the proposal, and merging it is acceptance, so an ADR only reaches the default branch already accepted — `adr` writes `status: accepted` from the start. The only later change is to `superseded`, made in the PR that adds the superseding ADR (`adr`, §7).

---

## 5. Ticket management

This section is the one place that says how ADP uses the tracker: what tickets look like, how PRs name them, how their status is worked out, and how `closeout` and `abandon` close them. The skills in §7 point here rather than restating these rules.

**The ticket lifecycle in brief:**

1. **Filing.** `spec` adopts an issue as a change's change ticket, and `tickets` creates one slice ticket per slice of the merged design, adopting any that already exist; a quickfix is a single ticket, an issue `quickfix` adopts.
2. **Working.** Every PR names its ticket in its `ADP-Ticket:` field, and no merge closes a ticket.
3. **Finishing.** `closeout` closes the tickets that are Ready to close once a human confirms their work is done, in one confirmation per run. Once every slice is finished and a human confirms the spec's acceptance criteria, it closes the change ticket.
4. **Dropping.** `abandon` closes a change, slice or quickfix that won't be finished as *not planned*. It never reverts: whatever has merged stays unless a quickfix removes it.
5. **Status.** `list` works out every status from GitHub and git; ADP keeps no state of its own. Anything outside the normal states needs attention.

Everything else in this section is detail behind these five rules. A change to ticket management that would make any of them false has to justify it (Principle 1).

### Metadata lines

ADP reads exactly two kinds of metadata on GitHub: its two labels, which give an issue's kind (Issue kinds, below), and its `ADP-` lines, each one line per fact. **A line that starts with `ADP-` is one ADP reads,** and there are only two:

| Key | Value | Where | Defined in |
|---|---|---|---|
| `ADP-Ticket:` | `#<num>` or `none` | PR description | PRs and the `ADP-Ticket:` field, below |
| `ADP-Slice:` | `S<n>` | Issue body (a slice ticket's) | Tickets, below |

`<num>` and `<n>` are positive integers with no leading zeros.

ADP reads each key only where the table puts it, line by line, and strictly: a line is valid only if its whole value has the key's form, so `ADP-Ticket: #12 34`, `ADP-Ticket: none for now` and an unfilled `ADP-Ticket: #<num>` are all invalid. A line that starts with a key but isn't valid needs attention, since whoever wrote it meant something ADP can't read, and so does more than one line with the same key in one body, since ADP can't tell which was meant. Values are compared whole, so `#10` never matches `#107`, and `S2` never matches `S20`. The exact grammar — what counts as starting with a key, case and whitespace — is defined in the `adp` CLI's spec and tested there, not here.

Everything else ADP writes on GitHub — a slice ticket's title and links, a closing comment — is for people. ADP writes it once and never reads or checks it, so people may edit it freely.

### Issue kinds

ADP uses two labels, `adp:change` and `adp:quickfix`, found by name; the names are fixed (§9, Repository configuration). An issue's kind is:

- **Change ticket** — an issue with the `adp:change` label.
- **Quickfix ticket** — an issue with the `adp:quickfix` label. This includes the ticket of an ADR recorded on the fast path.
- **Slice ticket** — an issue with neither label that is a sub-issue of a change ticket and has a valid `ADP-Slice:` line whose id no other sub-issue of that change ticket has. Slice tickets carry no label.
- **Outside ADP** — any other issue; §7 says which skills take one.

Three shapes need attention instead, and any skill given one reports the finding: an issue with both labels; a sub-issue of a change ticket that isn't a slice ticket, labeled or not, which is a finding about the change; and an issue with no label that isn't a slice ticket but that a change folder names (below) or that has an `ADP-Slice:` line, which has likely lost its label (§8) or been detached from its change ticket.

**Who writes labels.** A skill writes a label only when it adopts an issue, and each write is covered by that skill's existing checkpoint (§7): `spec` writes `adp:change` on the issue it adopts, and `quickfix` writes `adp:quickfix` on the issue it adopts. No skill removes a label or re-adds a lost one; a lost label is re-added by hand (§8).

A kind changes only when someone edits a label or a sub-issue link by hand; switching paths never does (Switching paths, below).

**Change folders.** A change ticket's folder is the one on the default branch whose name starts with its number: `<project-path>/docs/changes/<N>-<slug>/`, or `docs/changes/<N>-<slug>/` in the root project. `<N>` is written with no leading zeros, so `0104-` never matches issue 104. `<slug>` is not empty. `<project-path>` is any directory path: ADP keeps no list of projects. A change folder must contain `spec.md`. A change folder without one, a number that prefixes more than one change folder, a change folder whose number isn't an issue in this repository, and a change folder whose issue doesn't have `adp:change` all need attention. A change folder never decides a kind, and neither does an ADR filename.

### Tickets

- **Tickets are thin.** No spec or design text duplicated into the issue body. A ticket exists to signal that work is happening, for planning, assignment and visibility — the durable record is the linked git artifacts.
- **Hierarchy is a native GitHub feature, not a custom convention:** sub-issue links for change ticket → slice ticket. Native `blocked-by`/`blocking` dependencies are written only for GitHub's own views. `gh issue create` sets them with `--parent`, `--blocked-by` and `--blocking`. Between the slice tickets of one change, the native dependencies mirror `design.md`'s `Blocked by:` so GitHub's own views show them. `tickets` writes them only for the tickets it creates, and never refreshes or removes them, so they may go stale. ADP never reads native dependencies, since `design.md` is the source (Status, below). A change ticket may itself be a sub-issue of a larger initiative, such as an epic or a roadmap item, and so may a quickfix ticket, as long as that initiative isn't a change ticket. ADP doesn't read or manage anything above them.
- **One ticket per slice** (Principle 6), created by `tickets` from the merged `design.md` (Keeping the tracker in sync, below). It designs nothing itself: the slice breakdown was already reviewed and merged as part of the design (Principle 5). A change still gets a slice ticket even when the design has a single slice, so that `closeout`, `abandon` and `list` handle every change the same way. Work that fits the fast path (§7, `quickfix`) belongs there, and `spec`'s interview checks for that up front.
- **ADP work starts from an issue** (Principle 9). `spec` and `quickfix` adopt one, whoever filed it, and never create one. `capture` writes an issue from a conversation, and it stays outside ADP until one of them adopts it.
- **Issue bodies.** The issues `capture` drafts take one shape, written once in the bundle's `references/issue-bodies.md`. It suits an issue filed by hand too, such as a change ticket filed by a non-engineer. Slice tickets take the body below.
- **Slice ticket body**, as `tickets` writes it:

    ```markdown
    ADP-Slice: S2

    [Spec](https://github.com/<owner>/<repo>/blob/main/products/checkout/docs/changes/104-checkout-flow/spec.md) · [Design, S2](https://github.com/<owner>/<repo>/blob/main/products/checkout/docs/changes/104-checkout-flow/design.md#s2-declined-cards-show-an-error)
    ```

    The links point at the change's files on the default branch. The `ADP-Slice:` line is the only part ADP reads; skills find the change through the sub-issue link. The ticket's title — the slice's title when created — and the links are for people, written once and never checked. No skill edits an existing ticket's title or body. People often edit ticket titles, and that's fine: a ticket keeps whatever title it's given, even if a later amendment renames its slice.
- **An issue becomes a quickfix ticket before the work starts,** once its plan is approved (§7, `quickfix`). A small edit already made, by hand or by an agent asked directly, needs no ticket: its PR is outside ADP (PRs, below).
- **Who's working on a ticket is shown by its GitHub assignee, and ADP doesn't enforce it.** `implement` and `quickfix` warn before starting on a ticket that is assigned to someone else or already has an open PR, and add the current user as an assignee once the plan is approved (§7). These are warnings, not findings: the skill names them and asks whether to continue, since taking over or pairing on a ticket is sometimes intended. Claiming isn't atomic — two sessions starting within seconds of each other could both pass the check. That risk is accepted: the worst case is two open PRs for one ticket, which `closeout` reports.

### PRs and the `ADP-Ticket:` field

- **PR description**, as `adp pr` writes it for every PR an agent opens (§7, `pr`):

    ```markdown
    ## Metadata
    ADP-Ticket: #<num>

    ## Description

    <the PR's description>
    ```

    A PR opened by hand names its ticket the same way, with one `ADP-Ticket:` line in its description. ADP installs no PR template: a repository's own template is for its other PRs, and an ADP PR doesn't use it.

    A PR names exactly one ticket, chosen by what the PR does:

    | PR | `ADP-Ticket:` |
    |---|---|
    | Implementation | Its slice or quickfix ticket |
    | ADR recorded on the fast path | Its quickfix ticket |
    | Spec, design, any later amendment to the spec or design — including one `implement` proposes — and an ADR for the change | The change ticket |
    | Work outside ADP — dependency bumps, CI tweaks, small edits made without an ADP skill, whether or not an issue outside ADP describes them | `none` |

    Work that spans two slices is split into one PR per slice. If it can't be split, the slices were drawn wrong, and a design amendment merges them. `none` means the work is outside ADP. If an issue outside ADP describes it, the PR's description mentions the issue, and a person closes it by hand.

- **The field's format is exact.** It's the PR description's one `ADP-Ticket:` line (Metadata lines, above). A PR *names* the issue its field gives; a field whose number isn't an issue in this repository — a PR's number, say — needs attention. A PR with no `ADP-Ticket:` line at all, such as a bot PR from Dependabot, is outside ADP, and every skill ignores it. One whose line isn't valid, including an unfilled `#<num>`, needs attention (Metadata lines, above). These field findings apply only to open PRs: a merged PR whose field isn't valid, or whose number isn't an issue, names no ticket and is otherwise ignored. `adp check` checks its format on every PR (§7, Packaging), and the review guide (§8) checks it names the right ticket.

    GitHub data may find candidate PRs, but only the strictly parsed `ADP-Ticket:` field decides whether a PR names a ticket. How the CLI finds candidates is in its spec. The current value is what counts: editing a PR's field is how a mistake in it is corrected.
- **PRs target the default branch.** Only open PRs, and PRs merged into the repository's default branch, count anywhere in ADP — for a ticket's status and what `closeout` and `abandon` list, except that `abandon` stops on an open PR whatever its base (Abandoning, below) — and "merged" always means merged into the default branch. A PR closed without merging is ignored. A PR whose field names an issue but whose base is another branch doesn't count either; while it's open, it needs attention, whatever the issue's kind.

### Closing keywords

**No ADP PR uses a closing keyword.** `Closes`/`Fixes`/`Resolves` would let a developer's belief that a fix is "just one PR" auto-close the ticket the moment that PR merges — but review can turn a believed-atomic fix into two PRs, and PRs can merge in a different order than they were authored, so no PR can be safely trusted to know it's the last one. Every PR instead names its ticket in the `ADP-Ticket:` field, and every ticket is closed by `closeout` or `abandon`, checked explicitly rather than inferred from a merge event.

**The rule is checked, not only reviewed.** GitHub acts on a closing keyword anywhere in a PR's description, not only on a keyword line, so prose such as "`closeout` can close #10" auto-closed a ticket in real use. So `adp check` fails a PR that has an `ADP-Ticket:` line and whose title or description has a closing-keyword phrase, and `adp pr` refuses to open one (§7, Packaging). The phrase is matched more broadly than GitHub matches it, since a false positive costs a rewording and a miss an auto-closed ticket; the exact matcher is in the CLI's spec. A PR with no `ADP-Ticket:` line, such as a bot's, isn't checked.

### Keeping the tracker in sync with `design.md`

After a design amendment, re-running `tickets` brings the tracker back in line with `design.md`:

- it creates tickets for new slices not marked `Dropped:`;
- it never edits an existing ticket, including its native dependencies (Tickets, above), and never closes an issue.

A slice with no ticket yet is a normal state (Needs tickets, below). The mirrored dependencies may go stale; that's cosmetic, since status reads `design.md`. Two ways the tracker can disagree with the merged design need attention, and `tickets` and `list` report them. Like any finding in a change, either one stops `tickets` creating anything in that change (Status, below):

- **Open dropped slice** — a slice marked `Dropped:` whose ticket is still open. Run `abandon` on the ticket.
- **Unknown slice** — a slice ticket whose `ADP-Slice:` id isn't in the merged `design.md`, or whose change has no `design.md` yet. Fix the ticket's `ADP-Slice:` line, or remove its sub-issue link (it can be re-linked once a merged design defines its slice, before running `tickets`, and until then a skill given it reports it (Issue kinds)); if its work won't be done and the ticket is open, run `abandon` on it.

### Status

GitHub gives an issue only two states, open and closed, plus a close reason. Beyond an issue's kind (Issue kinds, above), every normal state can be worked out from facts GitHub and git already keep: the change folder and its `design.md`, the PRs whose `ADP-Ticket:` field names the ticket, and the close reason. `list` reports these states, and §7 says which skills decide from them. Status is defined only for normal shapes: a ticket or change in any other shape has no status, and `list` shows the finding in its place (Needs attention, below).

**A finding takes away the status of everything in its change.** A finding about anything in a change — its change ticket, change folder, `design.md`, any sub-issue of its change ticket, or a PR that names any of these tickets — takes away the status of the change and of every one of its slice tickets. A finding about a quickfix ticket, or a PR that names it, takes away only that ticket's status.

**Open slice or quickfix ticket** — the first row that matches:

| ADP status | Worked out from |
|---|---|
| Blocked, naming the blockers | A `Blocked by:` slice that isn't finished (§4) |
| In progress | An open PR names it |
| Ready to close | A merged PR names it |
| Ready to start | Otherwise |

**Closed slice or quickfix ticket:** its close reason, such as *completed* or *not planned*, with the merged PRs that name it. No open PR names a closed ticket; one that does needs attention.

**Open change ticket** — the first row that matches:

| ADP status | Worked out from |
|---|---|
| Specifying | No change folder on the default branch. A spec PR closed without merging leaves the change here; the developer re-runs `spec` or runs `abandon` |
| Designing | No `design.md` in the change folder |
| Needs tickets | A slice not marked `Dropped:` has no ticket |
| In progress | A slice isn't finished (§4), or an open PR names the change ticket |
| Ready to close | Otherwise |

**Closed change ticket:** its close reason, which says which skill ended the change: `closeout` closes as *completed*, because something was delivered, and `abandon` as *not planned*. The closing comment says the rest for people — the slices finished and dropped, and the change's ADRs. No skill reads it.

**Blocked tickets wait for `closeout`.** Slices build on each other — a walking skeleton blocks the slices that widen it — so most changes have a dependency chain, with parallel branches where slices are independent. A blocked ticket's work starts once no blocker remains (above). Because only `closeout` closes a slice ticket as *completed*, a blocking slice that has a ticket stays a blocker until someone runs it, not just until its PRs merge. That wait is kept short by making it visible rather than by loosening the rule: `list` shows which open tickets are ready to close, `implement` reminds the developer to run `closeout` once they believe a slice is finished, and `implement` stops on a ticket that is Blocked. Usually the same developer implements a chain's consecutive slices, so the person asked to confirm a blocker is complete is usually the one who did it.

**A closed ticket stays closed.** A defect found after a ticket closed — or after its change closed — is new work. It becomes a quickfix, or a new change if it's bigger, and its issue mentions the old ticket so GitHub cross-links them. Reopening would put an open ticket under a closed change ticket, which no skill expects. An open slice ticket under a closed change ticket needs attention. The one exception is a change ticket closed by mistake — by hand, or by a closing keyword — while its work continues: it is reopened, since nothing has ended.

### Needs attention

A shape that isn't one of the normal ones above needs attention. When a skill finds one, it doesn't guess. It changes nothing that isn't confirmed, says what it found, names the tickets, PRs, slices or folders involved, and suggests how to resolve it. A normal state that a skill doesn't act on — `closeout` finding a ticket In progress, say — isn't a finding: the skill reports it the same way, with the next step, but `list` doesn't count it as needing attention. Every skill decides from current state and keeps nothing between runs, so re-running after any fix is always safe.

A finding blocks only the change or quickfix it belongs to (Status, above).

These are the common findings and reports, with their hints. The list is deliberately incomplete: anything else is reported the same way, with whatever hint the skill can give.

| Skill | Finds | Hint |
|---|---|---|
| `spec` | The issue to adopt is already an ADP ticket: a labeled issue, other than its own Specifying change ticket, or a slice ticket | #N is already an ADP ticket (its kind). To change a change's spec, amend `spec.md` by a normal PR. To move a quickfix or slice to the full flow, run `abandon` on it, then run `spec` on a new issue, which `capture` can write. |
| `spec`, `quickfix` | No issue given | Give an issue's number. If the work has no issue yet, write one with `capture` first. |
| `spec` | A closed issue | #N is closed, and a closed ticket stays closed. For new work, write a new issue with `capture`, then run `spec` on it. |
| `adr` | No ticket given, or an issue outside ADP | Give the change ticket the decision belongs to. If it belongs to none, run `quickfix --adr` on an issue for it, which `capture` can write. |
| `adr` | A slice ticket | Give its change ticket: a change's ADRs are named for the change. |
| `adr` | A quickfix ticket that no PR names, given directly | Run `quickfix --adr #N`: a quickfix's decision is recorded there. |
| `adr` | A quickfix ticket, which a PR already names | If it's this decision's ADR PR, continue on that PR. A further decision gets its own quickfix (`quickfix --adr`); a decision that comes with this ticket's code belongs in the full flow (Switching paths, below). |
| `design` | The change is Specifying | Merge the spec PR, then re-run. |
| `design` | The change is past Designing | Amend `design.md` by a normal PR naming the change ticket; once it merges, re-run `tickets`. |
| `tickets` | The change is Specifying or Designing | Merge the spec and design PRs, then re-run. |
| `tickets` | The change ticket is closed | If it was closed by mistake while its work continues, reopen it (Status, above). Otherwise there is nothing to create, and new work becomes a quickfix or a new change. |
| `implement` | A change ticket | Pick a slice ticket that is Ready to start (`list <change>`). |
| `implement` | A quickfix ticket | Run `quickfix` on it. |
| `implement` | An issue outside ADP | Run `quickfix` on it for small work, or `spec` for a change. |
| `implement` | The ticket is Blocked | Finish each blocker: run `closeout` on its change once its work is done. A blocking slice with no ticket needs `tickets` first, or a design amendment marking it dropped. |
| `implement`, `adr` | The ticket is closed | If it's a change ticket closed by mistake while its work continues, reopen it (Status, above). Otherwise file a quickfix, or a new change, that mentions it. |
| `closeout` | A slice ticket | Re-run on its change ticket. |
| `closeout` | A ticket is In progress | Merge or close its open PR, then re-run. |
| `closeout` | A ticket is Ready to start | Build it (`implement` for a slice ticket, `quickfix` for a quickfix ticket), or drop it (`abandon` on the ticket). |
| `closeout` | The human deselects a ticket | Open the remaining PRs, then re-run; or drop the rest (`abandon` on the ticket). |
| `closeout` | The change Needs tickets | Run `tickets`; or mark the slice dropped in a design amendment PR (§4). |
| `closeout` | The human says the acceptance criteria aren't met | Add a slice for the gap in a design amendment PR, run `tickets`, implement it, then re-run. Or, if the criteria asked for more than the change should deliver, amend them in `spec.md` by a normal PR, then re-run. |
| `closeout` | The human says nothing of the change remains | Run `abandon` on the change ticket. |
| `abandon` | The target is open and outside ADP (Issue kinds) | If it's an ADP ticket that lost its label, add the label (§8) and re-run. If its work is moving to the full flow, run `spec` and adopt it. Otherwise close it by hand as *not planned*. |
| `abandon` | The target is closed | Nothing to abandon. To remove code that already shipped, file a quickfix; to withdraw a decision a closed quickfix recorded, supersede its ADR (`quickfix --adr`). |
| `abandon` | An open PR names the target or one of its tickets | Merge it and re-run, or close it, first moving any work worth salvaging to a PR for another ticket. |
| `abandon` | The human declines the plan | Nothing was changed. Re-run whenever ready. |
| any | An open PR whose field names an issue targets another branch | Retarget it to the default branch, or set its `ADP-Ticket:` to `none` if it's outside ADP. |
| any | An open dropped slice or an unknown slice (above) | As above. |
| any | An open PR names a closed ticket | If it's a change ticket closed by mistake while its work continues, reopen it (Status, above). Otherwise set its `ADP-Ticket:` to the right open ticket; a closed ticket stays closed, so new work gets a quickfix. |
| any | A line that starts with an `ADP-` key but isn't valid, or an `ADP-Ticket:` number that isn't an issue in this repository | Correct the line to the key's form (Metadata lines); in a PR, set `ADP-Ticket:` to the right issue, or `none` if the work is outside ADP. |
| any | An issue with both labels | Remove the label that's wrong. |
| any | An issue with no label that isn't a slice ticket but has an `ADP-Slice:` line | If its change ticket lost `adp:change`, re-add it (§8). If it was detached to wait for its slice, re-link it once a merged design defines the slice. Otherwise remove the line. |
| any | An open slice ticket under a closed change ticket | If the change ticket was closed by mistake, reopen it (Status, above). Otherwise run `abandon` on the slice ticket. |
| any | A change folder whose issue doesn't have `adp:change`, including one labeled `adp:quickfix` | Add `adp:change` if the folder belongs to that ticket. Otherwise, rename the folder that doesn't belong, or give its number a leading zero (§8). |
| any | An open PR names an issue with no label that isn't a slice ticket | Add the label for the issue's kind; otherwise, set the PR's `ADP-Ticket:` to the right ticket, or `none`. |
| any | Two change folders with the same number, a change folder without `spec.md`, a change folder whose number isn't an issue, a sub-issue of a change ticket that is labeled or has no valid `ADP-Slice:` line, or two with the same id | Fix by hand: rename the folder that doesn't belong to the ticket, or give its number a leading zero (§8); add the missing `spec.md` by a normal PR; remove a sub-issue's wrong label, add its `ADP-Slice:` line by hand, or remove its sub-issue link; for a duplicate, remove the extra ticket's sub-issue link and its `ADP-Slice:` line, and close it. |

The normal states and these findings are also the test cases for the `adp` CLI (§7, Packaging), which keeps the decision logic in tested code rather than in prose an agent re-interprets on every run.

Repo/org provisioning is deliberately not a skill finding — see §8.

### Closing (`closeout`)

`closeout` exists because nothing else in this protocol can reliably observe a PR being merged — a merge can happen through `gh`, the GitHub web UI, or auto-merge, with no ADP skill in the loop at that moment. So no PR ever tries to guess whether it's "the last one"; closing is always a separate, deliberate, re-runnable check instead.

It takes a change ticket or a quickfix ticket, never a slice ticket, which is closed through its change. One run:

1. **Closes finished tickets.** It lists every one of the change's open slice tickets, or the quickfix ticket, that is Ready to close, with the PRs that name each. Ready to close is necessary but not sufficient: between one PR for a slice merging and the next one opening, an unfinished slice looks exactly like a finished one. So the human deselects any ticket whose work isn't actually complete and confirms once, and `closeout` closes the rest as *completed*. A ticket in any other state is reported and left open, and `closeout` moves on to the next; a finding anywhere in the change stops it closing anything in that change (Status, above).
2. **Closes the change once nothing is left.** For a change that is Ready to close, it shows the acceptance criteria from `spec.md` and asks the human to confirm the change as a whole meets them — slices can each pass and still leave a gap between them. Confirmed → it closes the change ticket as *completed*, with a closing comment (Status, above). If nothing of the change remains, the change belongs to `abandon` instead.

At the end, it reports everything it found.

Even a one-line quickfix needs a `closeout` run to close its ticket, not just a merge. That cost is accepted deliberately in exchange for never depending on a developer correctly guessing, before review happens, whether their fix will stay a single PR.

### Abandoning (`abandon`)

`abandon` is `closeout`'s counterpart for work that won't be finished. It takes a change ticket (drop the whole change), a slice ticket (drop one slice while the change continues), or a quickfix ticket, including one that recorded an ADR. One run:

1. **Stops on open PRs.** If any PR naming the target, or any of a change's tickets, is open, whatever branch it targets, it lists them and stops. It never closes a PR itself, since some of that work may be worth salvaging.
2. **Lists what merged.** It lists the merged PRs that name the target and, for a change, each of its tickets, open or closed. Merged work stays: the change folder and its ADRs stay (§4), and so does merged code. To remove merged code, the hint is to file a quickfix and revert it there, so removing shipped code is still a PR a human reviews (Principle 4); a merged ADR is superseded instead (step 3).
3. **One confirmation of the whole plan.** Before confirming, it warns about two consequences: when an abandoned slice blocks others, those slices will look unblocked once it closes even though their prerequisite never landed; and when a single slice is dropped, the spec and design may now promise more than will be delivered, which a normal PR can amend. For a change ticket or a quickfix ticket, it also lists every ADR named for it (`<ticket>-*.md` in any `<docs>/adr/`): they stay `accepted`, and any that no longer holds without the change is superseded by a new ADR (`quickfix --adr`).
4. **Closes.** It closes each open slice or quickfix ticket as *not planned*, and, for a change, closes the change ticket as *not planned* with a closing comment (Status, above). Abandoning a single slice ticket never closes the change ticket — `closeout` or a later `abandon` of the change does. `abandon` creates no PR.

`abandon` is a separate skill rather than a `closeout` mode because it ends work that won't be delivered: keeping it separate means no routine `closeout` run can ever close work as *not planned*, and each skill's instructions stay focused on one flow. What the two share lives in the bundle's `references/` and the `adp` CLI (§7, Packaging).

### Switching paths

No path converts into another. When a quickfix turns out to need the full flow — review finds it's more than one ticket's worth, or it comes with a decision worth an ADR (§7, `quickfix`) — the developer runs `abandon` on the quickfix ticket and then starts `spec` on a new issue, which `capture` can write. Going the other way, a change that turns out to be quickfix-sized is dropped with `abandon` on its change ticket and restarted with `quickfix` on a new issue; that should be rare, since `spec`'s interview suggests `quickfix` before the issue becomes a change ticket. Switching paths always means ending the old ticket and starting a new one. Nothing is relabeled or re-parented, so no skill ever has to handle an issue that started life as another kind; relabeling a quickfix ticket would also leave its implementation PRs naming a change ticket directly.

---

## 6. Lifecycle

These diagrams illustrate §5 and §7; where they differ, those sections govern.

```mermaid
flowchart TD
    Idea(["An issue, filed by anyone<br/>or written with **capture**"]) --> Spec["`**spec**<br/>interview, then spec.md:<br/>intent, specification, acceptance<br/><i>makes the issue the change ticket,<br/>after confirmation</i>`"]
    Spec --> SpecReview[/"Human reviews &amp;<br/>merges spec PR"/]
    SpecReview --> Design["`**design**<br/>technical interview, then design.md:<br/>design, test seams, slices<br/><i>ADRs via **adr** and glossary terms,<br/>same PR</i>`"]
    Design --> DesignReview[/"Human reviews &amp;<br/>merges design PR<br/><i>including the slice breakdown</i>"/]
    DesignReview --> Tickets["`**tickets**<br/>one sub-issue per slice,<br/>blocked-by edges from design.md`"]
    Tickets --> TicketsConfirm[/"Human confirms the<br/>issues before they're written"/]
    TicketsConfirm --> Implement["`**implement**, per unblocked slice ticket<br/>approved plan, then tests at the agreed seams<br/>check the slice's acceptance<br/><i>PR carries 'ADP-Ticket: #num' —<br/>never a closing keyword</i>`"]
    Implement --> ImplReview[/"Human reviews &amp;<br/>merges the slice's PR(s)"/]
    ImplReview -.->|not yet built| Verify["`future **verify** gh-aw review<br/><i>advisory only, never auto-merge</i>`"]
    ImplReview --> Closeout["`**closeout**<br/>for each ticket: a PR merged,<br/>none open, not Blocked?`"]
    Closeout -->|not ready| Report["Reports why, left alone —<br/>safe to run again later"]
    Closeout -->|ready to close| ConfirmDone[/"Human deselects any ticket<br/>that isn't complete,<br/>then confirms once"/]
    ConfirmDone -->|deselected| Report
    ConfirmDone -->|confirmed| CloseIt["Closes the confirmed tickets<br/><i>their dependents are now unblocked</i>"]
    CloseIt -->|once every slice<br/>is finished| AcceptConfirm[/"Human confirms the spec's<br/>acceptance criteria"/]
    AcceptConfirm -->|not met| Report
    AcceptConfirm -->|met| CloseChange["`Same **closeout** pass closes<br/>the change ticket as <i>completed</i>,<br/>with a closing comment<br/><i>if nothing remains,<br/>points to abandon instead</i>`"]
    CloseChange --> Done(["Done"])
```

### Fast path — small, single-ticket work

```mermaid
flowchart TD
    Change(["An issue, filed by anyone<br/>or written with **capture**:<br/>small, single-ticket work, or<br/>one decision with no code"]) --> Quickfix["`**quickfix**<br/>checks the fit and plans the work;<br/>one approval covers the ticket and the plan`"]
    Quickfix --> Implementation["`**quickfix** builds it, with tests<br/><i>however many PRs it actually takes —<br/>an outcome, not chosen up front</i>`"]
    Quickfix -->|--adr| Adr["`**quickfix** follows the ADR procedure:<br/>interview, then one PR with the ADR<br/>and any supersession updates`"]
    Adr --> Review
    Implementation --> Review[/"`Human reviews &amp; merges each PR<br/>— none carry a closing keyword; every<br/>PR's description records 'ADP-Ticket: #num'.<br/>Also confirms: one ticket's worth, and either<br/>no ADR-worthy decision or only that decision —<br/>otherwise, bounce to the full flow`"/]
    Review --> Closeout["`**closeout**<br/>a PR merged,<br/>none open, not Blocked?`"]
    Closeout -->|not ready| Report["Reports why, stops —<br/>safe to run again later"]
    Closeout -->|ready to close| Confirm[/"Human confirms the work<br/>is complete"/]
    Confirm -->|not complete| Report
    Confirm -->|complete| CloseDirect["Closes the ticket"]
    CloseDirect --> Done(["Done"])
```

### Abandoning work — a whole change, one slice ticket, or a quickfix

```mermaid
flowchart TD
    Drop(["Work that won't be finished:<br/>a change ticket, one<br/>slice ticket, or a quickfix"]) --> Abandon["`**abandon**<br/>any open PR naming<br/>the target or, for a change,<br/>one of its tickets?`"]
    Abandon -->|yes| Stop["Lists them and stops —<br/>human merges, closes or salvages<br/>them, then re-runs"]
    Abandon -->|no| List["Lists the merged PRs and,<br/>for a change or quickfix, its ADRs;<br/>for a change, its tickets"]
    List --> Confirm[/"Human confirms the plan:<br/>each issue's closing,<br/>with any warnings"/]
    Confirm --> Close["Closes issues directly as<br/><i>not planned</i>"]
    Close --> Done(["Done"])
```

---

## 7. Skill set

### Full lifecycle

| Skill | Input | Output | Human checkpoint |
|---|---|---|---|
| `spec` | An issue; the change's project, chosen by the developer (§4) | Normal with an open issue outside ADP, or an open change ticket that is Specifying (§5, Issue kinds and Status); for that change ticket, warns if an open PR already names it, as `design` does. Won't adopt any other ADP ticket, since that issue is already carrying work — usually a quickfix being moved to the full flow (§5, Switching paths and Needs attention). Interviews to fill gaps (below), then writes `<docs>/changes/<change>-<slug>/spec.md` — intent, specification, scenarios if any, acceptance criteria — plus glossary updates, in one PR. Adopts the issue as the change ticket, and never creates one. | Confirmation before adopting the change ticket, which also covers its label (§5, Issue kinds); PR merge |
| `design` | A change whose spec is merged | Normal when the change ticket is open and Designing (§5, Status); a later design amendment is a normal PR instead. Warns if an open PR already names the change ticket, such as an earlier design PR, and asks whether to continue; like `implement`'s warnings, this isn't a finding (§5, Tickets). Interviews on the technical approach (below), then writes `.../design.md` — design, test seams, slices with ids and dependencies — plus an ADR for each decision that passes the ADR tests (Interviewing, below), recorded by following the ADR procedure (Packaging, below), and glossary updates, in one PR. May amend `spec.md` in the same PR | PR merge |
| `tickets` | A change whose design is merged | Normal when the change ticket is open and has a status other than Specifying or Designing (§5, Status). For each slice not marked `Dropped:`, adopts the change ticket's sub-issue with that `ADP-Slice:` id, or creates one with the body in §5, Tickets (Principle 9). Re-runnable after a design amendment. Procedure: §5, Keeping the tracker in sync | In-session confirmation of the whole set of issue creations, before it creates any |

### Fast path

| Skill | Input | Output | Human checkpoint |
|---|---|---|---|
| `quickfix` | An issue for small, single-ticket work; with `--adr`, for a decision to record | Normal with an open issue outside ADP, or an open quickfix ticket with a status (§5, Status) — with `--adr`, only one that no PR names yet, such as one an interrupted earlier run created. Checks the work is one ticket's worth and, without `--adr`, has no ADR-worthy decision, or, with `--adr`, is one decision with no code, using the ADR tests (Interviewing, below); if not, suggests `spec`, and the developer decides. Never creates an issue. With `--adr`, it confirms the ticket, then follows the ADR procedure (Packaging, below) with the ticket; otherwise it presents an implementation plan and stops until it's approved (Implementation, below), then adopts the issue, adds the current user as an assignee, builds the work and opens a PR naming the ticket, with more PRs if review splits the work. Given an open quickfix ticket, it resumes the work, with `implement`'s warnings (§5, Tickets). `closeout` (below) is what actually closes the ticket | One approval before any write or code, covering the ticket, its label (§5, Issue kinds), the self-assignment and the implementation plan, or, with `--adr`, the ticket and its label; PR review confirms eligibility (§8) |

### Shared

| Skill | Input | Output | Human checkpoint |
|---|---|---|---|
| `adr` | A decision to record, with the open change ticket it belongs to (§5, Issue kinds). Its procedure, the ADR procedure (Packaging, below), is also followed by `design` with the change ticket, and by `quickfix --adr` with the open quickfix ticket it adopts, which no PR names yet | Drafts only; never creates a ticket. Interviews to fill gaps (below); if the decision seems not to pass the ADR tests (Interviewing, below), says so, and the human decides. Proposes the ADR's project (§4), writes `<docs>/adr/<ticket>-<slug>.md` from the template (§4), and scans every `<docs>/adr/` for ADRs this one supersedes, setting their `status` and `superseded_by` in the same PR. Followed by `design`, the procedure adds these to the design PR; otherwise it opens one PR naming the ticket (§5, PRs) | PR merge |
| `implement` | A slice ticket | Normal when the ticket is open, with a status other than Blocked (§5, Status); warns if it's assigned to someone else or already has an open PR (§5, Tickets). Reads the spec and design from its change's folder, found through the sub-issue link (§5, Issue kinds), and the slice by its `ADP-Slice:` id; it also reads the relevant glossaries and ADRs, and whatever `CLAUDE.md`/`AGENTS.md` covers the touched code. It then presents an implementation plan and stops until it's approved (§7, Implementation). Once the plan is approved, adds the current user as an assignee — never removing anyone — then builds it, with tests at the design's seams checking what it must deliver, and opens a PR naming the ticket (§5, PRs). More PRs if review splits the work. Ends by reminding the developer to run `closeout` on the ticket's change once they believe its work is complete | The plan, reviewed in-session before any code is written — its approval also covers the self-assignment; PR merge |
| `closeout` | A change ticket or a quickfix ticket, by number — never a slice ticket | Normal when the target is open. Closes the tickets that are Ready to close, then the change once it is Ready to close, each as *completed* after a human confirms. Procedure: §5, Closing | One confirmation per run of which Ready to close tickets are complete, before closing any; confirmation of the acceptance criteria before closing the change ticket |
| `abandon` | A change ticket (drop the whole change), a slice ticket (drop one slice while the change continues), or a quickfix ticket, by number | Normal when the target is open and, for a change, every sub-issue of the change ticket is a slice ticket (§5, Issue kinds). It decides from kinds and PRs, not status, so a finding that takes away a ticket's status, such as an open dropped slice or an unknown slice, doesn't stop it. Lists what merged, never reverting it, then closes each issue as *not planned*. Procedure: §5, Abandoning | One confirmation of the whole plan before closing any issue |
| `pr` | Work on a branch, for a PR that no other skill opens: an amendment to a merged spec or design, an implementation done by hand, or work outside ADP (§5, PRs); optionally, an issue | Opens one PR for the work, never writing the work itself. The PR names the open ADP ticket it's given, or the one the work points to, checking that its kind fits what the PR does (§5, PRs); for an issue outside ADP, or no ticket, the field is `none`; writes the title and description with no closing-keyword phrase (§5, Closing keywords), and opens the PR with `adp pr` | PR merge |

### Utility

| Skill | Input | Output | Human checkpoint |
|---|---|---|---|
| `list` | Nothing, `--changes`, `--adrs` with an optional project path, or one issue number | With a number: that issue's kind and ADP status, with the evidence — blockers, PRs, slices (§5, Status); for a change ticket, one line per slice, and for a slice ticket, its change's status too. With nothing: every open change ticket, with its folder and its slices' statuses; every open quickfix ticket (§5, Issue kinds); and everything that needs attention among what it reads — every open labeled issue, every change folder on the default branch with its change ticket and that ticket's sub-issues, and every open PR with a line that starts with `ADP-Ticket:`. With `--changes`: only the open change tickets, each with its folder and status. With `--adrs`: every ADR in any `<docs>/adr/` on the default branch, with its name, project path, `status` and `superseded_by`; given a project path, only the ADRs in that project's own `<docs>/adr/`. Its main use is supplying the ticket numbers the other skills take as input | None — read-only |
| `capture` | The conversation, such as a brainstorm, an observation or a failure; or `--text` | An issue outside ADP (§5, Issue kinds), with a body in the shared shape (§5, Tickets, *Issue bodies*), filed with no label through `adp capture` (Packaging, below), whether its work starts now or later; or, with `--text`, the draft as text to file by hand, with nothing filed. The only skill that writes an issue from a conversation. Warns when the default branch has an issue template, which an issue filed this way doesn't use. Adopting the issue later, with `quickfix` or `spec`, is what makes it ADP work | Confirmation before filing the issue |

### Interviewing (`spec`, `design` and `adr`)

`spec`, `design` and `adr` all start with an interview, and all follow the same discipline, written once in the bundle's `references/` (Packaging, below):

- **Ask until the open questions are resolved, one decision at a time**, preferring questions the codebase can't answer. Skip anything the conversation has already settled — when the discussion happened before the skill was invoked, the interview only fills gaps, and may be empty.
- **Hold terms to the glossaries.** When someone uses a term that conflicts with a glossary definition, say so at once ("the glossary defines *cancellation* as X, but you seem to mean Y — which is it?"). When a term is settled, add or update it in the right glossary (§4) in the same PR. A glossary holds definitions, what to call a thing and what to avoid calling it, and relationships between terms — never implementation detail.
- **Record decisions as they're made.** In `design`, a decision that passes the ADR tests becomes an ADR in that PR, not in a later cleanup.
- **The ADR tests.** A decision deserves an ADR when it's hard to reverse, surprising without context, and the result of a real trade-off. They're guidance for `spec`'s and `design`'s interviews, `quickfix`'s eligibility check, `implement`'s plan and the review guide; `adr` uses them only to advise, never as a gate.

`spec`'s interview is about the problem and the behavior: who it's for, what they can do afterward, what's out of scope, how anyone will know it's done. It also checks early whether the work fits the fast path (`quickfix`, above). If so, it suggests `quickfix` instead (Principle 10), and the developer decides. `design`'s is about the approach: alternatives, the seams to test at, what each slice delivers, and what blocks what. `adr`'s is about one decision: the forces behind it, the alternatives, and what would justify revisiting it.

### Slicing (`design`)

`design` writes the slice breakdown, and the design PR is where it's reviewed — the granularity, what each slice delivers, and the dependency edges. The rules, also in the bundle's `references/`:

- **Vertical by default.** Each slice is a narrow but complete path through every layer the change touches, and is demoable or verifiable on its own.
- **One agent session per slice.** A slice that won't fit in one fresh context window is split.
- **Foundation first.** The first slice is usually a walking skeleton — the thinnest end-to-end path — or a foundation every other slice needs; the rest widen it.
- **Wide refactors are the exception.** A mechanical change whose blast radius spans the codebase is sequenced expand → migrate (in batches, each its own slice) → contract, not forced into vertical slices.
- **Real dependencies only.** A slice is blocked only by slices that genuinely gate it, so independent slices can run in parallel.
- **Titles that stand alone.** A slice's title becomes its ticket's title, which is read in issue lists and boards away from the design. It says what the slice delivers, in a few words, not a one-word topic.

The slice breakdown is part of the design, not an afterthought on the tracker: it's reviewed line by line in the PR, and `tickets` only maps it onto issues.

### Implementation (`implement`)

A slice is sized so that one agent session can implement it, so its detailed plan doesn't need to outlive that session. `implement` presents the plan and stops until a human approves it, before any code is written or any write is made, using the harness's plan mode where there is one. It's the same checkpoint a persisted plan file would have given, at the moment it's actually useful. What persists is what matters later: the slice definition in `design.md` (the what and how of the slice, approved before implementation), the PR and its description (what was actually done), and ADRs for any decision significant enough to outlive the change. If implementation shows that a slice is wrong — too big, missing a dependency, or a new slice is needed — or that the spec or a founding document doesn't hold for the work, `implement` proposes a spec or design amendment as its own small PR, opened first, rather than silently diverging (§3, Founding documents); after it merges, `tickets` picks up any new slice. If it shows a decision that passes the ADR tests (Interviewing, above) and that the design doesn't cover, `implement` proposes recording it with `adr` on the change ticket, in its own PR.

On the fast path, `quickfix` builds the same way, following the same procedure (Packaging, below), with the ticket's description in place of a spec and design. The plan comes before the issue is adopted, so work that turns out to need a decision or a spec goes to `spec` with nothing to abandon; an existing quickfix ticket switches paths (§5, Switching paths). A founding-document gap goes in an amendment PR on the quickfix ticket, opened first (§3). A small edit may equally be made outside ADP, by hand or by an agent asked directly, and its PR opened with `pr`, whether or not an issue describes it.

### Packaging

ADP ships as releases of the `adp` command-line tool, each carrying the bundle of skills at the same version, and `adp install` writes the whole bundle into a repository, which commits it. Installing an individual skill on its own isn't supported, because the skills depend on each other's artifacts: the tracker skills rely on the slice format `design` writes and on the `ADP-` lines other skills write (§4, §5), and `spec`, `design` and `adr` share one interviewing discipline.

```text
skills/
  adp-spec/SKILL.md
  adp-closeout/SKILL.md
  ...                     one directory per skill in this section
references/               instructions shared by several skills
```

**Skills are named `adp-<name>`,** in the source and in every harness, so they don't clash with other skills in a flat skill directory; this document, the glossary and the CLI's hints use the short names (`closeout` is the skill `adp-closeout`). The source is one tree written to the Agent Skills spec, naming no harness. A build copies the whole shared `references/`, and ADP's vocabulary from the glossary, into every skill's own `references/`, so each built skill is self-contained however a harness installs it; the copies are build output, never committed. Each skill stays focused on its own flow and reads shared material from its `references/` rather than repeating it. What's shared:

- **`references/`** — procedures and rules more than one skill follows, written once. Each skill follows them in its own session, and no skill loads or invokes another. For example: the interviewing discipline and glossary format; the slicing rules and slice format; the ADR procedure — the interview, the ADR template, naming and the supersession scan — which `adr`, `design` and `quickfix --adr` each follow; and the ADR tests.
- **The `adp` CLI** — the mechanical GitHub and git queries behind those procedures, as tested code rather than prose an agent must reproduce correctly each time: an issue's kind, a ticket's PRs, a design's slices, the normal statuses of tickets and changes, the needs-attention findings (§5, Status and Needs attention), and the list of ADRs. It is the single place ADP status is worked out, so anything else that needs it later, such as a GitHub Projects workflow (§9), calls it rather than reimplementing it. Its spec and tests are also where the exact grammar of the slice format (§4) and the metadata lines (§5) is defined. It also makes every GitHub write a skill makes, as commands named for ADP's actions (`adp spec`, `adp tickets`, `adp quickfix`, `adp capture`, `adp implement`, `adp closeout`, `adp abandon`): each prints its write plan, read-only, and, given the writes a human confirmed, works the write plan out again and makes them only if they still hold. One more write command belongs to no skill: `adp pass-old-prs`, which a repository's owner runs once when adopting ADP, so that PRs opened before then aren't left waiting for `adp-check`; its rules are #301's spec, `docs/changes/301-adopt-adp-without-updating-every-open-pr/spec.md`. `adp pr` opens a skill's PRs with a valid `ADP-Ticket:` line. Each skill's input decision is tested code too: every skill but `list` and `pr` has a command named for it, and the two whose skills make no tracker writes, `adp design` and `adp adr`, only ever print a write plan with no writes. So the writes, like the queries, are tested code, and the skills keep the interviews, the confirmations and `implement`'s implementation plan (Principle 4). Its `--json` output describes each of its own fields, so a skill reads the meaning of a result from the result, and the findings' hints reach a skill there. It uses the developer's existing `gh` login, and is released and versioned together with the bundle; each skill declares it as a requirement.
- **`adp check`** — the CLI's one command for CI: read-only, run on every PR as a required status check (§8). It reuses the CLI's parsers and fails when the PR's description has an `ADP-Ticket:` line that isn't valid, more than one such line, or a line that names a number that isn't an issue in this repository, or when the PR changes the `design.md` of a change folder (§5, Issue kinds) and the new version's slices don't parse (§4). It also fails a PR with an `ADP-Ticket:` line whose title or description has a closing-keyword phrase (§5, Closing keywords), a check real use asked for, and one that adds an ADR whose name doesn't fit the ticket the PR names or whose slug clashes with another ADR named for that ticket, or that adds or changes an ADR whose frontmatter doesn't parse or whose `superseded_by` names no ADR (§4). Whatever a PR changes, it fails when the repository's committed ADP skills and install script aren't exactly what the running `adp` would install (Installing, below). A PR with no `ADP-Ticket:` line passes the field, phrase and ADR checks, so bot PRs are unaffected by them. It was added before real use asked for it (Principle 1), because the failure it prevents — a merged PR with an invalid field, which names no ticket (§5, PRs) — can't be detected afterward. Its ADR checks are a second such exception: an ADR is frozen once it merges (§4, Frontmatter), so a mistake in one can't be corrected afterward without editing the record.

**Which source wins.** Where they differ, the CLI's specs govern the mechanics, the bundle's `references/` govern procedure, and this document holds the rationale.

**Installing is per repository, from a release.** Every repository that uses ADP, including the one ADP lives in, installs a release, so the ADP version belongs to the repository, not to each developer: cloning it gives every developer, whatever harness each uses, the same skills, and an upgrade is one reviewed PR. Because every built skill is self-contained and named `adp-<name>`, the same files work in each harness that reads `.agents/skills/`, and `adp install` can also link each skill into `.claude/skills/`. The committed skills are the pin: they name the one `adp` version that developers, agents and CI need. ADP ships an install script, which `adp install` also writes to `.adp/install.sh`, and a GitHub Actions setup action. Each reads that version and installs the matching, verified `adp`. A repository can instead pin `adp` in a tool manager of its choice, at the skills' version. The owner's documentation, `docs/install.md`, says how to adopt and upgrade ADP either way. The release process, `adp install`, and how `adp check` holds the committed skills to the running version are #3's spec, `docs/changes/3-adp-release-and-installation/spec.md`; the script and the action are #288's, `docs/changes/288-let-the-committed-skills-pin-adp-with-an-optional/spec.md`.

The skills and the `adp` CLI require the GitHub CLI (`gh`) at a version that supports sub-issues and dependencies (§5); the setup checklist (§8) confirms it.

---

## 8. Supporting documents (human-run, not skills)

Not everything in this protocol is a skill. These are documents a human works through directly, because what they cover either needs admin permissions no skill should hold (Principle 4) or needs judgment no automated mechanism can enforce.

### Setup checklist

Provisioning a repository or organization for this protocol needs admin-level actions — configuring branch protection, Actions permissions for a future `verify` workflow — that shouldn't be delegated to an agent regardless of convenience. A living document (e.g. `docs/adp-setup.md`), not a one-time note, since it's also what a human checks against when standing up a *new* repo under the same organization:

- Confirm GitHub as the tracker (already decided for this repository).
- Install ADP from a release: run `adp install`, commit its output, and have developers, agents and CI get the matching `adp`, from the install script and setup action or from a tool manager, as `docs/install.md` describes (§7, Packaging). Confirm the GitHub CLI (`gh`) is installed at a version that supports sub-issues and dependencies.
- Confirm the repository's projects (§4) and that each one has a `docs/` directory, including the root project, whose `docs/` also holds repo-wide work.
- Configure branch protection / required reviews on the default branch, consistent with Principle 4 (no self-merge).
- Give agents least-privilege GitHub access. An agent runs with the developer's own `gh` credentials or a dedicated token. Either way, that identity needs write access to issues, PRs and branches, and nothing more. It has no admin rights, and it isn't on any branch-protection bypass list — otherwise branch protection doesn't stop an agent merging its own PR.
- Have CI run `adp check` on every PR, as `docs/install.md` describes, with its example workflow. Then run `adp pass-old-prs` for the PRs that were already open, and make `adp-check` a required status check (§7, Packaging).
- Create the labels `adp:change` and `adp:quickfix` (§5, Issue kinds), and never rename or delete them.
- When adopting ADP in a repository that already has history:
    - Existing ADRs stay where they are, under their existing names, and are referred to by those names. New ADRs follow ADP's naming (§4). An existing ADR whose name starts with a bare number, such as `104-use-x.md`, isn't covered by ADP's naming guarantees, and `abandon` may list it among the ADRs of change or quickfix 104; that list is only a warning. When a new ADR supersedes an old one, the old file gets `status` and `superseded_by` frontmatter if it doesn't already have it.
    - An existing folder under a `<docs>/changes/` whose name starts with a number with no leading zero, such as `2024-q1-release/`, gets one (`02024-q1-release/`), or moves out of `changes/`, since ADP would otherwise read it as a change folder and report its issue (§5, Issue kinds); links to it are updated in the same PR.
    - Existing glossaries, or glossary-like files such as `CONTEXT.md`, move to `<docs>/glossary.md` for their project (§4).
    - Work already in flight finishes the way it started. Anything that needs tracking from here on starts from an issue, with `spec` or `quickfix` (§5, Tickets).
- Confirm `CLAUDE.md`/`AGENTS.md` coverage per project (or at the root), since `implement` sessions draw on it for context — and make sure it tells every agent to read the root `docs/glossary.md` and the glossary of each project that encloses the code it works in (Principle 11). Without that instruction, a new agent or LLM starts without the vocabulary.
- (Later, optional) Install a `verify` `gh-aw` workflow once one exists — needs Actions permissions.

### Recovering lost labels

A lost label usually shows up as a finding (§5, Needs attention), and whoever sees it re-adds the label by hand; no skill does. If many labels are lost at once, such as after one was deleted, a human runs these steps in order:

1. **Change tickets, from git.** For every change folder on the default branch (§5, Issue kinds), add `adp:change` to the issue its number names, skipping any folder that isn't a real change, such as a test fixture.
2. **Change tickets, from open spec PRs.** Add `adp:change` to every open issue named by an open PR that adds its change folder.
3. **Quickfix tickets, from PRs.** Add `adp:quickfix` to every open issue that an open or merged PR names (§5, PRs), except change tickets from steps 1 and 2 and slice tickets. This scans every merged PR, which is acceptable for a rare run. Closed tickets need no label.

Two kinds of ticket can't be recovered this way: a change ticket with no spec PR yet, and a quickfix ticket that no PR names yet. Both are short-lived, and whoever is working on the issue re-adds its label.

### Review guide

A checklist consulted during PR review, alongside whatever else a reviewer already checks.

- **Spec PRs.** The intent is captured, the behavior is described from the user's side in the glossary's terms, and the acceptance criteria would let anyone tell the change is done. No implementation decisions — those belong in the design.
- **Design PRs — slices.** Each slice is vertical (or a justified foundation or wide-refactor step), demoable or verifiable on its own, and small enough for one agent session. The first slice is a walking skeleton or foundation. Each `Blocked by:` is a real prerequisite, so independent slices can run in parallel. Slice ids are unique and permanent, and no slice has been deleted (§4).
- **Glossary.** New or changed terms are in the right glossary (§4) and follow the glossary discipline (§7, Interviewing).
- **Founding documents.** A PR that amends a founding document follows §3, Founding documents: only a spec or design PR, or a quickfix's amendment PR, only where its work requires, with each change named in its description.
- **ADRs.** The decision passes the ADR tests (§7, Interviewing). Its "Revisit if" names conditions someone could actually observe. It sits in the project the decision governs (§4); if not, move the file.
- **ADR supersession.** Check the updates `adr` proposes to the ADRs a new one supersedes, in any `<docs>/adr/`, and look for any it missed (§4, Frontmatter).
- **`ADP-Ticket:` field.** `adp check` covers the field's format; the reviewer checks that every PR names the right open issue for what it does, or `none` for untracked work, and targets the default branch (§5, PRs). No PR carries a closing keyword (§5, Closing keywords). If `none` is covering work that needs a spec, a design or an ADR, don't merge it: ask for it to go through ADP.
- **`quickfix` eligibility.** Confirm the work fits the fast path (§7, `quickfix`). If it doesn't, don't merge it; the developer switches to the full flow (§5, Switching paths).

---

## 9. Open questions / deferred

- **GitHub Stacked PRs for slice dependency chains.** Deferred — the default is sequential (a blocked slice waits for its blocker to close), and every ADP PR targets the default branch (§5). Revisit only if that wait becomes a real bottleneck in practice, not preemptively. A scratch-repository test (2026-11) showed that adding them later is a small change with no migration, because status is worked out rather than stored and no ADP artifact's format would change. Two rules would change. First, a PR would also count when it belongs to a stack whose base is the default branch (§5, PRs): a PR merged together with the PRs below it keeps its parent's branch as its recorded base, often already deleted, even though its commits land on the default branch, and the PR's `stack` field in GitHub's REST API gives the stack's base. Second, `implement` would start a slice whose blockers each have an open PR to stack on (§5, Status). The merge queue and auto-merge for stacks weren't tested.
- **`verify` automation.** The hook (spec and design stay at a live, resolvable path, since change folders never move) exists now; the actual `gh-aw` workflow, or similar mechanism, is deferred.
- **`superseded_by` linking between specs for the same project.** Deferred — changes are ordered by change ticket number, which is sufficient until there's a specific need to make a replacement relationship explicit.
- **Fully unattended `closeout`** (no human present to confirm at all — e.g., a scheduled run). The default always asks a human to confirm the work is complete before closing a ticket, and the spec's acceptance criteria before closing a change; skipping that entirely is a different, lower-stakes-tolerant scenario that is deferred.
- **How a change ended lives only in the tracker.** It's the change ticket's close reason and closing comment, not anything in git (Principle 3), so a repository moved to another tracker loses it. Revisit if ADP ever supports another tracker, or if it turns out to be needed where only the repository is available.
- **GitHub Projects integration.** Deferred. Every ADP ticket status can be worked out from GitHub's own data (§5, Status), so a future Action can drive a Projects board's Status field from the same `adp` CLI `list` uses. ADP's labels give only an issue's kind; add status labels or custom fields only if a Projects workflow turns out to need a signal that can't be worked out that way.
- **Cross-change dependencies, ADP version markers, branch naming.** Deferred until real use needs them. Slice `Blocked by:` names only slices in the same change, and ADP never reads native dependencies, so a dependency on another change's work isn't expressed in ADP yet; one added by hand as a native GitHub dependency shows in GitHub's views but blocks nothing in ADP. Artifacts carry no ADP version, so a later format change will need a migration note rather than detection. Branch names are left to team convention.
- **Repository configuration.** Deferred. A root `.adp.yaml`, read by the `adp` CLI from the default branch, once real use needs one; the first expected setting is paths the CLI ignores when finding change folders, and configurable label names (§5, Issue kinds) wait for it too. It may narrow where ADP looks, but never changes what the rules mean, so every repository shares one normal case.
- **Multi-tracker adapters, formal verification-evidence schema, living/delta specs.** Explicitly out of scope until ADP has been run on real work and a concrete need appears.

---

## Appendix A: Inspirations and attributions

ADP synthesizes specific mechanics from several existing SDD/SDLC efforts examined during design, rather than inventing a methodology from scratch (§1). Noted here for acknowledgement and credit, not as a citation apparatus — ADP wasn't developed in a vacuum. This section is expected to grow as design continues.

- **Matt Pocock's skills** (`mattpocock/skills`) — the largest single influence on ADP's content: tracer-bullet vertical slices sized to one context window, with the wide-refactor expand/migrate/contract exception (`to-tickets`); blocking edges as native tracker links; the interview-first approach of `grill-with-docs`; the glossary discipline of `CONTEXT.md` and `domain-modeling` — definitions only, terms to avoid, conflicts called out on the spot, per-context files beside per-context ADRs; the three tests for whether a decision deserves an ADR, and the idea that an ADR can be a few sentences; and agreeing test seams, as high and as few as possible, before implementation.
- **Addy Osmani's agent-skills** (`addyosmani/agent-skills`) — vertical slicing as the default task breakdown (`planning-and-task-breakdown`), and incremental implementation; the Context, Decision, Alternatives and Consequences sections of ADP's ADR template (`documentation-and-adrs`).
- **GitHub Spec Kit** — independently testable, prioritized user stories as slices of a spec; `taskstoissues` as a precedent for pushing a task breakdown into GitHub issues; the `spec → plan → tasks` naming lineage.
- **OpenSpec** — the capability-scoped directory pattern that informed ADP's per-project `docs/` layout; the propose/apply/archive lifecycle framing.
- **AWS's AI-DLC** — the walking skeleton as the first unit of delivery; its workflow-profile spectrum (Classic, Express, Feature, Bugfix, Refactor, and others) also helped shape ADP's split between the full lifecycle and its lighter paths.
- **Anthropic's AI-Native SDLC Playbook** — the intent template behind the Intent section of `spec.md` (§4), adapted from `intent.md`; the "linkage as the minimum bar" framing for artifacts with an external counterpart (Principle 9); and `CLAUDE.md` as durable, versioned context for agent sessions (§8).
- **"Decision records were written for people who remember"** ([StartupStash blog](https://blog.startupstash.com/decision-records-were-written-for-people-who-remember-e740e7192288)) — the ADR template's "Revisit if" section: a decision record should say what would justify reopening it.
- **Earlier practice** — the ideas behind vertical slicing long predate these tools: tracer bullets (Hunt and Thomas, *The Pragmatic Programmer*), the walking skeleton and "elephant carpaccio" (Alistair Cockburn), and agile story splitting; Michael Nygard's original ADR format.
