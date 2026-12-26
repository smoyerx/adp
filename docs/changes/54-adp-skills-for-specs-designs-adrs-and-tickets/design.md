# Design: ADP skills for specs, designs, ADRs and tickets

Change ticket: #54. This design covers *how* the four skills, their skill commands and the three new references do what `spec.md` specifies. Rules come from `tools/adp/docs/adp.md`, and exact behavior from `spec.md` and from the specs and designs of changes #1 and #32 (`tools/adp/docs/changes/1-adp-cli-read-only-status-queries/` and `tools/adp/docs/changes/32-adp-skill-bundle-and-ticket-handling-skills/`, here called *#1's design* and *#32's design*), which this document extends rather than restates. Terms are defined in `tools/adp/docs/glossary.md`.

## Design

### Layout

The change adds to `tools/adp/`, in the layout #32's design gives:

```text
tools/adp/
  internal/
    model/              Issue gains Title; Facts gains the design's render; NewIssue; Writer.AddBlockedBy
    grammar/            slug.go: change folder slugs; each slice's heading position
    plan/               spec.go, design.go, adr.go, tickets.go: one write plan function each, and their checks
    github/             render.go: heading anchors from GitHub's render; the writer's sub-issue create and edges
    cli/                spec.go, design.go, adr.go, tickets.go
  skills/
    adp-spec/SKILL.md
    adp-design/SKILL.md
    adp-adr/SKILL.md
    adp-tickets/SKILL.md
  references/
    interviewing.md     read by adp-spec, adp-design, adp-adr, adp-quickfix
    slicing.md          read by adp-design
    adr.md              read by adp-adr, adp-design, adp-quickfix
    adp-json/           gains spec.yaml, design.yaml, adr.yaml, tickets.yaml
```

Nothing changes outside `tools/adp/`.

**One new direct dependency:** `golang.org/x/text`, for `unicode/norm` (Slugs, below). It's already in `go.sum` as an indirect dependency of go-gh, and it's maintained by the Go team. #1's design allows no other third-party module without a design that names it; this one does.

### Skills and references

Each SKILL.md follows #32's design, Skills and references: the Agent Skills spec's frontmatter, no harness names, the version check first, and shared material read from `references/`. Each skill's flow is spec §2.2's.

**How one skill uses another.** No skill loads or invokes another. A procedure that more than one skill follows is written once in `references/`, and each skill follows it in its own session (ADR-54-share-procedures-through-references). Each SKILL.md says when to follow a reference and what to do with the result. `adp-design` adds each ADR to the design branch, and `adp-quickfix --adr` opens the ADR's PR naming its quickfix ticket.

| File | Read by | Holds |
|---|---|---|
| `interviewing.md` | `adp-spec`, `adp-design`, `adp-adr`, `adp-quickfix` | The interviewing discipline (adp.md §7 Interviewing): one decision at a time, questions the codebase can't answer, skipping what's settled. Holding terms to the glossaries, and the glossary's format: definitions, terms to avoid, relationships, never implementation detail. Recording decisions as they're made. **The ADR tests,** written here once: `adr.md` and the skills point to this section. One section per skill, saying what its interview covers (adp.md §7 Interviewing). `spec`'s section adds spec §2.1's note on scenarios that share a starting state. |
| `slicing.md` | `adp-design` | The slicing rules (adp.md §7 Slicing), the slice format (adp.md §4) with what the CLI parses and what's prose, and spec §2.1's two notes: a slice's Acceptance names only what that slice can fully meet, and an interface later slices consume is reviewed against their needs in the first slice that drafts it. Ends with `adp check`, which the skill runs on the PR. |
| `adr.md` | `adp-adr`, `adp-design`, `adp-quickfix` | The ADR procedure (spec §2.1), in order: run `adp adr <N>`, and stop on a hint or finding as the caller's flow says; interview on the one decision, following `interviewing.md`; the ADR tests as advice, never a gate (SK45); propose the scope (adp.md §4 Scope), saying so in the PR description when it isn't the change's; pick a slug unique among the write plan's ADRs for the ticket; scan every `<docs>/adr/` with `adp list --adrs` for ADRs this one supersedes, and set their `status` and `superseded_by` in the same branch; write the file from the template (adp.md §4), with `status: accepted`; and the drafting rules, with an example of each. |
| `writes.md` | adds `adp-spec`, `adp-tickets` | As #32's. `adp tickets` shows each write's title and body, from the write plan. |
| `pull-requests.md` | adds `adp-spec`, `adp-design`, `adp-adr`, and `adp-quickfix` with `--adr` | As #32's. |

**Changes to #32's skills.**

- **`adp-quickfix`** loses its `--adr` refusal (S1). With `--adr`, its eligibility check is one decision with no code, using the ADR tests from `interviewing.md`. After the apply, it follows `adr.md` with the ticket, then opens the ADR's PR naming it.
- **`adp-quickfix`'s** "Until the `spec` skill exists, the full flow starts by hand" becomes "suggest `adp-spec`" (S2).

**Descriptions that name the amendment case** (spec §2.2). `adp-spec`'s description ends: "Also use it when someone asks to change a spec that has merged: it says how to amend it." `adp-design`'s ends the same way for a design. Each skill's flow ends at the hint, SK41.

### Skill commands

Each skill command follows #32's design, Write commands: read the facts, work out the write plan in `plan` as a pure function, then render it, or, with `--apply`, apply it. The new functions are `plan.Spec`, `plan.Design`, `plan.ADR` and `plan.Tickets`, with `plan.CheckSpec` and `plan.CheckTickets`. `adp design` and `adp adr` have no `--apply` flag, so cobra rejects it as a usage error (DS9, AD11).

**New facts.**

- **Issue titles.** `model.Issue` gains `Title`, read with every issue. It's `adp spec`'s evidence and the slug's source.
- **The tree.** `adp spec` with no `<N>` reads the tree only when `--scope` is given, to check it.
- **The render.** `adp tickets` reads GitHub's render of `design.md` only when its write plan creates a ticket (GitHub's render of `design.md`, below). `Facts` gains `Render`: the heading anchors in document order, or why they couldn't be read.

#### `adp spec`

- **Scope.** `--scope` is cleaned: no leading or trailing `/`, and `.` means none. It's a directory on the default branch if some path in the tree starts with `<scope>/`. A path that is a file, or that no path starts with, is an error (SP12). If no path starts with `<scope>/docs/`, the write plan has the `docs-missing` warning (SP11).
- **Folder evidence.** The folder name is `<N>-<slug>`, or, with no `<N>`, `<slug>`, which the skill shows as `<new number>-<slug>`. The path is `<docs>/changes/<name>/`, given whenever `<docs>` is known: always with `<N>`, and only with `--scope` when creating (SP1, SP2).
- **Writes.** A create of an issue labeled `adp:change`, or a label write, as #32's `adp quickfix` makes them. `plan.CheckSpec` is `CheckQuickfix`'s rule: a create always holds; an adopt holds only when the named write is exactly the write plan's (SP16, SP17).
- **The body.** `--apply --create` reads the skill's text from `--body-file`, trims trailing whitespace, and appends a blank line and the pointer, spec §2.4's sentence, from one constant in `plan`. The apply result gives the new number and the folder name worked out from `--title`.

#### Slugs

`grammar.Slug(title string) string` implements spec §2.5's steps: `norm.NFKD`, then dropping runes in `unicode.Mn`, then lowercasing, collapsing every run of other runes to one hyphen, and trimming hyphens. Step 4 cuts at the last hyphen in the first 51 bytes, which are ASCII by then, or at 50. Rows SL1–SL7 are table tests in `internal/grammar`, and SP1 and SP3 go through the CLI.

#### `adp design` and `adp adr`

- **`plan.Design`** uses `target` as `adp implement` does, and gives the evidence of spec §2.6, `folder`, `spec` and `commit`, only when the change is Designing. The `open-pr` warning is `adp implement`'s, from the target's status.
- **`plan.ADR`** decides from the target's kind, state and PRs, never its status (spec §2.7). Only `both-labels` on the target stops it; any other finding is listed. Its evidence is the ADRs named for the ticket, found as `adp list <N>` finds them (`namedFor` moves from `cli` to `rules`), the change folder when there is one, and the commit.

#### `adp tickets`

**The write plan.** `plan.Tickets` uses `rules.Change` for the status, slices and findings. For each slice that isn't dropped and has no ticket, it makes a `create` write with the slice id, the parent, the title and the body. Straight after it come one `block` write per blocker in `Blocked by:` that isn't dropped. The creates are ordered by a topological sort of the slices to create, with ties in ascending id (T4). `existing` lists the slices with tickets, each with its number, and `dropped` the dropped slice ids. With nothing to create, the write plan has the `every-slice-has-ticket` report (T6).

- **`create`** gains `parent` and `slice`, and, in `adp tickets`' write plan, its `title` and `body`, since the human confirms them there (SK46). `adp quickfix` and `adp spec` still take theirs from the apply flags.
- **`block`** is a new op: the `issue` and `slice` that are blocked, and the `blocker` and `blocker_slice`. A slice that is created in the same run has issue 0 in the write plan.

**The body** is adp.md §5's. The links are `https://<host>/<owner>/<repo>/blob/<default branch>/<folder>spec.md` and `…/design.md#<anchor>`, with the link text `Spec` and `Design, S<n>`. When `Render` gives no anchors, the design link has no `#<anchor>`, and the write plan has the `plain-design-links` warning with the reason (T18).

**Apply.** `--apply --create S<n>[,S<n>…]` names slices. `plan.CheckTickets` refuses unless the named set equals the write plan's set of creates (T16, T17). The edges aren't named: they follow from the slices.

- **Apply order.** `plan.Apply` makes writes in the order it's given, rather than sorting them. The existing commands call `plan.Order` where they build their writes, so their order doesn't change. `adp tickets` gives its write plan's own order.
- **Numbers.** As it applies, `plan.Apply` keeps each created slice's new number, and fills in a `block` write's issue and blocker from it.
- **Partial failure.** The first failure stops the run with `write-failed` (T14, T15). A `block` write that wasn't made, on a ticket that was, can't be made by a re-run, since `tickets` never edits an existing ticket. Its entry in `error.writes` has `by_hand: true`, and the message names the edge, "#13 is blocked by #12", for a person to add.

### Codes

New hints, warnings and reports, each a stable code in `plan`'s tables and in `common.yaml`, checked against each other by the catalogue test. Existing codes are reused where adp.md gives the same hint.

| Code | Kind | Given by | Text, in outline |
|---|---|---|---|
| `spec-merged` | hint | `adp spec` | Amend `spec.md` by a normal PR, opened with `adp pr --ticket`; if the change is Designing, its next step is `design` |
| `spec-adp-ticket` | hint | `adp spec` | Already an ADP ticket: `abandon` it, then run `spec` with no issue |
| `spec-closed` | hint | `adp spec` | A closed ticket stays closed; for new work, run `spec` with no issue |
| `design-not-specified` | hint | `adp design` | Merge the spec PR, then re-run |
| `design-merged` | hint | `adp design` | Amend `design.md` by a normal PR, opened with `adp pr --ticket`; once it merges, re-run `tickets` |
| `design-takes-change` | hint | `adp design` | `design` takes a change ticket; to start a change, run `spec` |
| `adr-no-ticket` | hint | `adp adr` | adp.md §5's: run `quickfix --adr`, or give the change ticket |
| `adr-slice-ticket` | hint | `adp adr` | Give its change ticket: a change's ADRs are named for the change |
| `tickets-not-designed` | hint | `adp tickets` | Merge the spec and design PRs, then re-run |
| `tickets-closed-change` | hint | `adp tickets` | adp.md §5's, for a closed change ticket |
| `tickets-takes-change` | hint | `adp tickets` | `tickets` takes a change ticket |
| `every-slice-has-ticket` | report | `adp tickets` | Nothing to create; after a design amendment adds a slice, re-run |
| `docs-missing` | warning | `adp spec` | `<docs>` doesn't exist on the default branch yet; the spec PR creates it |
| `plain-design-links` | warning | `adp tickets` | The design links have no anchor, and why |

Reused: `slice-ticket` (`adp design` and `adp tickets` on a slice ticket), `closed-ticket` (`adp design` and `adp adr` on a closed issue), `quickfix-named-by-pr` (`adp adr`), and the `open-pr` warning (`adp spec` and `adp design`).

### The GitHub writer

`model.Writer` changes, in ADP's terms as before:

```go
type NewIssue struct {
    Title, Body string
    Label       string // "" for none
    Parent      int    // 0 for none
}

CreateIssue(ctx context.Context, repo Repo, issue NewIssue) (int, error)
AddBlockedBy(ctx context.Context, repo Repo, issue, blocker int) error
```

| Write | Request |
|---|---|
| Create a ticket, with its label or its parent | `createIssue(repositoryId, title, body, labelIds, parentIssueId)`, one request, returning its number |
| A blocked-by edge | `addBlockedBy(issueId, blockingIssueId)` |

The id lookup reads the label's id and the parent's, in the one query it already makes before a create. Every other rule is #32's design, The GitHub writer: no retries, and GitHub's refusal is said as such.

### GitHub's render of `design.md`

GraphQL has no field for a file's rendered HTML, so this is the CLI's one REST request. It's read-only and made through go-gh's REST client, with the same host and login:

```text
GET /repos/<owner>/<repo>/contents/<folder>design.md?ref=<commit>
Accept: application/vnd.github.html
```

- **The anchors.** `github.HeadingAnchors(html)` returns, in document order, the `href` fragment of every heading permalink: an `<a>` whose class includes `anchor` and whose `href` starts with `#`. The fragment is the anchor a link needs. The heading's own id is the same anchor with GitHub's `user-content-` prefix, and the contract test checks they agree.
- **Matching by position.** `grammar.ParseDesign` records each slice's `Heading`, its position among every heading in the document, and the design's heading count. When the render's anchor count equals the design's heading count, slice S's anchor is anchor number `Heading`. Otherwise, or when the request fails, there are no anchors, and `Render` says why. Matching by heading text was rejected because it depends on GitHub's rendering of code spans and entities matching goldmark's, and matching by an `s<n>-` prefix can pick the wrong heading.
- **At the write plan's commit,** so the anchors come from the same `design.md` the slices were read from.

### The JSON reference document

`spec.yaml`, `design.yaml`, `adr.yaml` and `tickets.yaml` hold each command's write plan and, for `spec` and `tickets`, its apply result, as #32's files do. In `common.yaml`, the `write` shape gains `parent`, `slice`, `title`, `body`, the `block` op, `blocker` and `blocker_slice`. The error object's `writes` entries gain `by_hand`. The `hints`, `warnings` and `reports` catalogues gain the codes above. Each slice adds its own command's file and codes, and reviews its skill rows against them.

## Test seams

Change #32's four seams, extended. Every test is automated. The skills are checked by review against their rows, since how ADP tests skills against a harness is #51's.

### Scenario seam

Spec §3's CLI rows run offline through `cli.Run`, each under its id, with their JSON checked against the reference (W9).

- **The fake `Source`** gains issue titles, and the render as a list of anchors or an error. T11 gives the anchor the fake's render has for `S3`'s heading, and T18 a render that fails or is short.
- **The fake writer** records `CreateIssue` with its parent and `AddBlockedBy`, applies them to its facts, and fails the nth call, as it does now (T14, T15).
- **Scope rows** (SP10–SP13) put `libs/x/docs/…` and `libs/y/…` paths in the fake's tree.
- **Table tests** in `internal/grammar` carry SL1–SL7 and each slice's heading position. Tests in `internal/github` carry `HeadingAnchors` on a recorded render of a design with tricky slice titles, committed in `testdata/`, and on HTML with no permalinks.

### Bundle seam

`cmd/adp-bundle`'s test lists the skills built so far, and each slice adds its own, so B6 tests all nine once every slice has merged.

### GitHub seam

- **The contract suite** gains spec §2.11's three behaviors, all in S4, each through the CLI's own writer or reader. GitHub's views of a dependency aren't something ADP reads, so the blocked-by test reads both sides back with its own GraphQL query. The render test commits a `design.md` with tricky slice titles to a branch of its own in the scratch repository, deleting the branch afterwards. It checks that `HeadingAnchors` matches the headings by position, and that each permalink's fragment is the heading's id without its `user-content-` prefix. The suite stays GitHub behavior only (#51).
- **The live tests** gain each new command for W7 and W8, without `--apply`, in the slice that adds it. They run in CI with the workflow's read-only token.

### Acceptance criteria

| Spec §4 | Met by |
|---|---|
| 1. Every CLI row an automated test, offline, on Linux and macOS | The scenario seam; each slice adds its rows, run by `adp-test.yml` |
| 2. W7 and W8 live with a read-only token, in CI | The live tests, grown by each slice for its commands |
| 3. The JSON reference covers every new command and code; a reviewer confirms a skill could be written from it | Field and catalogue tests in each slice; the reviewer's check when the acceptance criteria are confirmed at `closeout` |
| 4. The contract suite covers §2.11, #1's and #32's, and passes | The three new tests and a full run in S4 |
| 5. The nine skills build, pass B6, and Claude Code loads them | The bundle seam in each slice; loading all nine is checked when the acceptance criteria are confirmed at `closeout` |
| 6. Every skill row reviewed | Each slice reviews its own rows |

## Slices

Each slice adds its command's `--json` output, its file in `references/adp-json/` and its codes, its scenario rows under their ids, its command in the live tests, and its skill in the bundle test, with its skill rows reviewed against adp.md, the spec, the skill and the JSON reference. A slice's Acceptance names only what it can fully meet.

### S1: `adp adr` and `adp-adr` record a decision, also through `adp-quickfix --adr`

- **Delivers:** `adp adr`, with `namedFor` moved to `rules`; `references/interviewing.md` and `references/adr.md`; the `adp-adr` skill; `adp-quickfix --adr`, following `adr.md` after the apply, with the refusal removed. `interviewing.md` is drafted against what `spec`, `design` and `quickfix` need from it, not only `adr`.
- **Acceptance:** rows AD1–AD11 pass, with W7, W8 and W9 for `adp adr`; B6 passes with `adp-adr`; SK27, SK28, SK29 with `--adr`, SK44, SK45, SK47 and SK48 are reviewed.
- **Blocked by:** none

### S2: `adp spec` and `adp-spec` start a change

- **Delivers:** issue titles in the facts; `grammar.Slug`, with `golang.org/x/text`; `adp spec`, with its scope check, folder evidence, the pointer and both applies; the `adp-spec` skill; `adp-quickfix` suggesting `adp-spec` for the full flow.
- **Acceptance:** rows SP1–SP18 and SL1–SL7 pass, with W7, W8 and W9 for `adp spec`; B6 passes with `adp-spec`; SK1–SK4, SK37–SK40, and SK41 for `adp-spec`, are reviewed.
- **Blocked by:** S1

### S3: `adp design` and `adp-design` write a design with its slices and ADRs

- **Delivers:** `adp design`; `references/slicing.md`; the `adp-design` skill, which follows `adr.md` for each decision and runs `adp check` on its PR.
- **Acceptance:** rows DS1–DS9 pass, with W7, W8 and W9 for `adp design`; B6 passes with `adp-design`; SK6, SK7, SK41 for `adp-design`, SK42 and SK43 are reviewed.
- **Blocked by:** S1

### S4: `adp tickets` and `adp-tickets` file a change's slice tickets

- **Delivers:** `NewIssue` and the writer's sub-issue create and `AddBlockedBy`; `plan.Apply` keeping the order it's given; each slice's heading position; GitHub's render and `HeadingAnchors`; `adp tickets`, with its order, partial failures and plain-link fallback; the `adp-tickets` skill. Contract tests for creating a sub-issue in one request, for a blocked-by edge on both issues, and for the render's anchors (spec §2.11).
- **Acceptance:** rows T1–T18 pass, with W7, W8 and W9 for `adp tickets`, and #32's rows still pass with the writer's new `CreateIssue`; B6 passes with `adp-tickets`; the full contract suite passes against the scratch repository; SK8–SK11 and SK46 are reviewed.
- **Blocked by:** none
