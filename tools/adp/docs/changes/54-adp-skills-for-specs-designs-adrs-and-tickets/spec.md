# Spec: ADP skills for specs, designs, ADRs and tickets

Change ticket: #54. This spec covers *what* the change delivers. How it's built is in `design.md`. The rules the skills and the CLI apply are in `tools/adp/docs/adp.md`, and this spec points to them rather than restating them. It extends #32's spec, `tools/adp/docs/changes/32-adp-skill-bundle-and-ticket-handling-skills/spec.md`, and through it change #1's, `tools/adp/docs/changes/1-adp-cli-read-only-status-queries/spec.md`, here called *#32's spec* and *#1's spec*. Where they differ, this spec governs: `adp-quickfix --adr` now works (#32's spec §2.12, SK36), and #1's SK5 is replaced (§3.6). Terms are defined in `tools/adp/docs/glossary.md`.

## 1. Intent

### Problem

ADP's fast path and the ticket-handling half of the full lifecycle run through ADP's own skills since #32. The half that starts a change doesn't: every change ticket, spec, design, ADR and slice ticket so far has been written by hand, following adp.md. Its mechanical parts are where hand work goes wrong: the change folder's name, which every other skill finds the change by; slice tickets' bodies, sub-issue links and dependencies; and an ADR's name, which must be unique across every `<docs>/adr/`. The judgment parts, the interviews and the slice breakdown, follow a discipline adp.md describes but no skill carries.

### Proposed outcome

- **Four skills:** `adp-spec`, `adp-design`, `adp-adr` and `adp-tickets`, as adp.md §7 describes them, plus `adp-quickfix --adr`, which records a decision on the fast path.
- **Four skill commands in the `adp` CLI,** each making its skill's input decision in tested code: `adp spec` and `adp tickets`, which write, and `adp design` and `adp adr`, which are read-only.
- **References:** the interviewing discipline, the slicing rules and the ADR procedure, each written once in the bundle's `references/`, with the notes learned from changes #1 and #32.
- **Contract tests** for every GitHub behavior the new writes rely on.
- **adp.md amendments** for the decisions this change rests on (§2.13).

Once this lands, every ADP skill exists, and the next change is the first taken through the whole lifecycle with them.

### Affected users and systems

- Developers and their agents, who run the skills; Claude Code first.
- The reviewers of spec, design and ADR PRs, who see drafts made by one discipline.
- The `adp` CLI, which gains four skill commands.
- GitHub Issues in repositories using ADP, where `adp spec` and `adp tickets` now write, always after a human's confirmation (the principle *Agents draft, humans decide*).

### Constraints

- **As #32's spec §1 Constraints:** agents draft and humans decide, writes are named in ADP's terms, nothing ties ADP to this repository, Claude Code only for now, and the same platforms and prerequisites.
- **Simplicity first.** No mode, flag or write goes in before real use asks for it (the principle *Simple and effective*). Amendments, deferred-work issues and links to replaced tickets were each considered and left out (§2.12).
- **Every test is automated where it reasonably can be.** Acceptance has no long run by hand (§4). How ADP tests skills against a harness is #51's, and isn't settled here.

### Open questions

None. The interview for this spec settled: which skills get a CLI command (all four, §2.3); how `design` and `quickfix --adr` use `adr` (§2.1); how amendments are reached (§2.2); the change folder's path and slug (§2.4, §2.5); the change ticket's body (§2.4); what happens when `adp tickets` fails partway (§2.8); how a change that replaces a closed ticket is started (§2.13); which notes become references, and how (§2.1); and acceptance (§4).

## 2. Specification

### 2.1 The bundle

As #32's spec §2.1, with four more skills and three more references:

- **Skills:** `skills/adp-spec/`, `skills/adp-design/`, `skills/adp-adr/` and `skills/adp-tickets/`, beside #32's five.
- **`references/interviewing.md`,** read by `adp-spec`, `adp-design`, `adp-adr` and `adp-quickfix`: the interviewing discipline (adp.md §7 Interviewing), the glossary's format (definitions, terms to avoid, relationships, never implementation detail), and the ADR tests. For `spec`, it adds:
    - **Scenarios that share a starting state.** When a row changes the shared state, check the changed state is still valid for everything else the spec says, and have the row say what else changes.
- **`references/slicing.md`,** read by `adp-design`: the slicing rules (adp.md §7 Slicing) and the slice format (adp.md §4), plus:
    - **A slice's Acceptance names only what that slice can fully meet.** A check that needs a later slice goes in that slice's Acceptance, or the earlier slice names the part it covers.
    - **An interface that later slices consume is reviewed against their needs in the first slice that drafts it,** so it grows slice by slice rather than being found short at the end.
- **`references/adr.md`,** read by `adp-adr`, `adp-design` and `adp-quickfix`: the whole ADR procedure, written once. Its interview (one decision: the forces, the alternatives, what would justify revisiting it); the ADR tests as advice, never a gate; the template (adp.md §4); proposing the scope (adp.md §4 Scope); a slug unique among the ADRs already named for the ticket (§2.7's evidence); the supersession scan of every `<docs>/adr/` (`adp list --adrs`), setting `status` and `superseded_by` in the same PR; and the drafting rules:
    - **Context holds only the forces** that made the decision necessary. Each rejected design is described once, in full, in its Alternatives entry.
    - **Earlier drafts are alternatives, not versions:** "a design considered while … was written", never "ADP's earlier X".
    - **Self-contained.** An ADR is frozen once accepted, so it reads on its own. A principle given as a reason is named in words. References to adp.md are "see adp.md, <section name>" pointers, by name, not number, and don't restate the rule. Historical evidence is cited by commit. Temporary files are never cited.
- **`references/pull-requests.md`** and **`references/writes.md`** gain their new readers: every skill that opens a PR, and `adp-spec` and `adp-tickets`.

**How one skill uses another.** adp.md says `design` and `quickfix --adr` call `adr`. In the bundle that means they follow `references/adr.md`, which every built skill carries, in the same session; no skill loads another, since the Agent Skills spec has no way to and harnesses differ. Each runs `adp adr <N>` first, so the input check is the same wherever the procedure runs.

### 2.2 The skills

Each skill does what adp.md §7 says for its short name. This section adds only what adp.md leaves open. As #32's spec §2.2: every skill starts with the version check, decides from the CLI's JSON, never from its own reading of GitHub, and reports findings, warnings and hints as the CLI gives them.

| Skill | Runs | Adds to adp.md §7 |
|---|---|---|
| `adp-spec` | `adp spec`, `adp pr` | Below. |
| `adp-design` | `adp design`, `adp adr`, `adp pr`, `adp check` | Below. |
| `adp-adr` | `adp adr`, `adp list --adrs`, `adp pr` | Follows `references/adr.md` with the ticket, then opens one PR naming it. |
| `adp-tickets` | `adp tickets` | Shows the whole write plan, each ticket with its title, body and blocked-by edges, and the slices that already have tickets; asks for one confirmation; one apply run. Ends by saying that slices are built with `adp-implement`. |
| `adp-quickfix` | `adp quickfix`, then, with `--adr`, `adp adr` and `adp pr` | With `--adr`, the eligibility check is one decision with no code (the ADR tests). After the apply, it follows `references/adr.md` with the ticket in the same session, and the ADR's PR names the quickfix ticket. Without `--adr`, as #32's spec. |

**`adp-spec`,** in order. No ticket is created or labeled before step 3, so a quickfix-sized idea never leaves a change ticket to abandon:

1. **Check the input.** Run `adp spec [<N>]`. A hint or a finding ends the run with it. A warning is named, and the human is asked whether to continue.
2. **Interview,** starting with the fast-path check. If the work fits the fast path, suggest `adp-quickfix`, and the developer decides; choosing it ends the run with nothing written. With no issue, the interview settles the title before step 3.
3. **Confirm, then apply.** Run `adp spec [<N>]`, with `--title` when creating, and show the write plan, with the change folder's name it gives. The slug is permanent, so the title is confirmed with the ticket. Then one apply run. The ticket needs no scope.
4. **Write `spec.md`.** Once the interview settles the scope, which is the developer's judgment of where the bulk of the work lands (adp.md §4 Scope), run `adp spec <N> --scope <scope>`, which makes no writes for the ticket now Specifying, and write `spec.md` in the change folder it gives, and nowhere else, with any glossary terms. For an adopted issue or a Specifying change ticket, the Intent starts from the issue's body, from the write plan's evidence. Until the spec PR merges, moving the folder to another scope is an ordinary edit to the PR; after that, it never moves.
5. **Open the PR** with `adp pr --ticket <N>`.

**`adp-design`,** in order:

1. **Check the input.** Run `adp design <N>`. A hint or a finding ends the run with it. A warning is named, and the human is asked whether to continue.
2. **Read** the merged `spec.md` from the default branch's commit the write plan gives, never the working tree, with the glossaries, ADRs and `CLAUDE.md`/`AGENTS.md` that cover the change's code.
3. **Interview** on the approach (adp.md §7 Interviewing), recording each decision that passes the ADR tests as an ADR through `references/adr.md` as it's made.
4. **Write `design.md`** in the change folder, following `references/slicing.md`, with the ADRs and glossary terms, and any amendment to `spec.md`, in the same branch.
5. **Open the PR** with `adp pr --ticket <N>`, then run `adp check` on it; on a failure, fix the slices and push.

**Amendments are reached through the hints.** A merged `spec.md` or `design.md` is amended by a normal PR naming the change ticket (adp.md §5 PRs), not by these skills. `adp spec` and `adp design`, given a change past that step, say so, and name `adp pr --ticket <N>` (§2.4, §2.6). Each of the two skills' descriptions names this case, so a request to amend a spec or design leads to the skill that gives the hint.

### 2.3 Skill commands

A **skill command** is the `adp` command named for a skill: `adp spec`, `adp design`, `adp adr` and `adp tickets` here, beside #32's `adp quickfix`, `adp implement`, `adp closeout` and `adp abandon`. Each makes its skill's input decision and prints a write plan (#32's spec §2.3). A **write command** is a skill command that can write, given `--apply`.

- **`adp spec` and `adp tickets` are write commands,** and #32's spec §2.3 applies to them as it stands: write plan, confirm, apply, refusals and partial failures.
- **`adp design` and `adp adr` never write.** Their write plans always have no writes, and `--apply` is a usage error. They exist so the decision and its hints are tested code, and so their evidence reaches the skill as JSON.

`<N>` is an issue number, as in #1's spec §2.1, and a number that isn't an issue is an error. A finding in the target's change or quickfix gives a write plan with no writes (adp.md §5 Status), except where a command below says otherwise. *New* marks a hint or warning adp.md §5 doesn't have; the JSON reference holds each as a stable code.

### 2.4 `adp spec [<N>] [--scope <path>] [--title <title>]`

| Input | Write plan |
|---|---|
| No `<N>` | Write: create an issue labeled `adp:change`. Evidence: the change folder's name, `<new number>-<slug>`, when `--title` is given, and its path, `<docs>/changes/<new number>-<slug>/`, when `--scope` is given too. |
| An open issue outside ADP | Write: add `adp:change`. Evidence: its title and body, and its change folder. |
| An open change ticket that is Specifying | No writes: it's already the ticket. Evidence: as for an issue outside ADP. Warning: an open PR names it, listing them. |
| An open change ticket past Specifying | No writes. *New hint:* "#N's spec has merged. To change it, amend `spec.md` by a normal PR, opened with `adp pr --ticket <N>`. If the change is Designing, its next step is `design`." |
| An open quickfix or slice ticket | No writes. adp.md §5's hint, without its sentence for change tickets, which the row above covers. |
| A closed issue | No writes. adp.md §5's hint (§2.13): "#N is closed, and a closed ticket stays closed. For new work, run `spec` with no issue." |

- **`--scope <path>`** is a directory path relative to the repository root, and `<docs>` is `<path>/docs/`. With no `--scope`, or `--scope .`, `<docs>` is the root `docs/`. A path that isn't a directory on the default branch is an error. *New warning:* `<path>/docs/` doesn't exist yet. The spec PR creates it.
- **The change folder** is `<docs>/changes/<N>-<slug>/`, with the slug from the issue's title, or from `--title` when creating (§2.5). A folder for `<N>` that already exists makes the change past Specifying, so the row above gives its hint.

Apply:

- **`--apply --create --title <title> --body-file <file>`** creates the issue with that title, the file's text as its body followed by a pointer, and `adp:change`, in one request. It reports the issue's number and its change folder's name. The pointer is written by the CLI, so it's the same in every change ticket. It names neither the number, which doesn't exist until the issue does, nor the scope, which may be chosen or changed later: "The spec is in this issue's change folder once its PR merges; `adp list` with this issue's number shows where." `adp list <N>` gives a change's folder whether the change is open or closed. The skill's text is a short summary of the problem and the outcome; the Intent itself goes in `spec.md`. It never refuses.
- **`--apply --adopt`** adds the label. It refuses if the issue is no longer open and outside ADP.

### 2.5 Change folder slugs

A slug is worked out from a title by these steps, in order:

1. Decompose the text (Unicode NFKD) and drop combining marks, so `é` becomes `e`.
2. Lowercase it.
3. Turn each run of characters other than `a`–`z` and `0`–`9` into one hyphen, and remove hyphens at either end.
4. If the result is longer than 50 characters, cut it after the last whole word that fits: at the last hyphen in its first 51 characters, or at 50 characters if there's no hyphen there.
5. If nothing is left, the slug is `change`.

The slug is a snapshot: editing the title later never moves the folder (adp.md §4 Layout). It has no override, since the number, not the slug, makes the folder unique.

### 2.6 `adp design <N>`

| Input | Write plan |
|---|---|
| An open change ticket that is Designing | No writes. Evidence: the change folder, the path of `spec.md`, and the default branch's commit. Warning: an open PR names it, listing them. |
| An open change ticket that is Specifying | No writes. adp.md §5's hint. |
| An open change ticket past Designing | No writes. adp.md §5's hint, extended: "Amend `design.md` by a normal PR, opened with `adp pr --ticket <N>`; once it merges, re-run `tickets`." |
| A slice ticket | No writes. *New hint:* "Run it on its change ticket." |
| A quickfix ticket or an issue outside ADP | No writes. *New hint:* "`design` takes a change ticket. To start a change, run `spec`." |
| A closed issue | No writes. *New hint:* as `implement`'s for a closed ticket. |

### 2.7 `adp adr [<N>]`

`adp adr` decides from kinds and PRs, as adp.md §7 gives its input, not from status. So only a finding that leaves the target's kind unsure, `both-labels` on it, gives a write plan with no evidence; any other finding is listed and doesn't stop it.

| Input | Write plan |
|---|---|
| An open change ticket | No writes; normal. Evidence: the ADRs already named for it in any `<docs>/adr/` (#1's spec §2.7), the change folder if there is one, and the default branch's commit. |
| An open quickfix ticket that no PR names, open or merged | No writes; normal. Evidence: as for a change ticket. |
| An open quickfix ticket that a PR names | No writes. adp.md §5's hint. |
| No `<N>`, or an issue outside ADP | No writes. adp.md §5's hint. |
| A slice ticket | No writes. adp.md §5's hint. |
| A closed issue | No writes. adp.md §5's hint. |

### 2.8 `adp tickets <N>`

| Input | Write plan |
|---|---|
| An open change ticket with a status other than Specifying or Designing | Writes: for each slice that isn't dropped and has no slice ticket, create one. Reports: the slices that already have tickets, each with its ticket, and the dropped slices. With nothing to create, no writes, and a *new* report: every slice has a ticket. |
| An open change ticket that is Specifying or Designing | No writes. adp.md §5's hint. |
| A closed change ticket | No writes. adp.md §5's hint. |
| A slice ticket | No writes. The *new* hint `adp design` gives for one. |
| A quickfix ticket or an issue outside ADP | No writes. *New hint:* "`tickets` takes a change ticket." |

A slice's existing ticket is the change ticket's slice ticket with its id (adp.md §5 Issue kinds); `tickets` writes nothing to it. Each created ticket:

- **Is a sub-issue of the change ticket from the start:** created and linked in one request, so a failure can never leave a slice ticket outside its change, where no ADP command would see it and a re-run would create it again.
- **Title:** the slice's title, the text after the slice heading's first colon (#1's spec §2.6.2).
- **Body:** adp.md §5's slice ticket body: `ADP-Slice: S<n>`, a blank line, then links to `spec.md` and to the slice in `design.md`, at the default branch on the repository's host. The slice's anchor is the one GitHub's own render of `design.md` gives its heading, not a slug worked out by hand. If the render can't be fetched, or can't be matched to the design's headings, the link goes to `design.md` with no anchor and still names the slice, and a *new* warning says so: a plain link is never wrong, while a guessed anchor could be.
- **Blocked-by edges:** one native blocked-by dependency for each slice in its `Blocked by:` that isn't dropped, on that slice's ticket, existing or just created.

**Order.** Tickets are created so each slice's blockers come first, ties in ascending id order, and each ticket's edges are written straight after it. A failed write stops the run with `write-failed` (#32's spec §2.3), listing the tickets and edges made and not made. A re-run creates only the tickets still missing; an edge that wasn't made isn't written again, since `tickets` never edits an existing ticket (adp.md §5 Tickets), so the error names each one for a person to add by hand.

Apply: `--apply --create S<n>[,S<n>…]`, naming exactly the write plan's slices. It refuses if the set differs.

### 2.9 Reads and writes

As #32's spec §2.8, plus:

- **Read-only:** `adp design`, `adp adr`, and `adp spec` and `adp tickets` without `--apply`. Each works with a token that can only read.
- **Writes to GitHub:** `adp spec --apply` and `adp tickets --apply`, which make only the named writes.

### 2.10 Output, errors and exit status

As #32's spec §2.9. The JSON reference document gains `spec.yaml`, `design.yaml`, `adr.yaml` and `tickets.yaml` in `references/adp-json/`, and `common.yaml` gains this spec's new hints, warnings and report. A write plan's evidence that a skill reads text from, an issue's title and body, is in the JSON, so no skill reads GitHub itself.

### 2.11 GitHub contract suite

Change #1's and #32's spec §2.11 still apply, and the suite adds a test for each GitHub behavior the new writes rely on, each written through the CLI's own writer:

- creating an issue with a parent in one request makes it a sub-issue of that parent, with the title and body as written;
- a native blocked-by dependency written between two issues shows on both, as blocked by and blocking;
- GitHub's render of a Markdown file gives each heading an id, and the id it gives a slice heading with backticks, `<N>` or `--` in its title is the anchor a link to that heading needs.

### 2.12 Out of scope

- **Release, installation and harnesses other than Claude Code:** change #3. So is `disable-model-invocation` (#3).
- **How ADP tests skills against an agent harness, and the long-term testing strategy:** #51.
- **An amend mode for `spec` or `design`.** Amendments are normal PRs, reached through the hints (§2.2). Revisit if real use shows amendments naming the wrong ticket or skipping the interview, the ADR tests or the glossary.
- **Filing deferred work as issues from an interview.** When it comes, it's a command of its own, so `adp spec`, `adp design` and `adp adr` stay as they are. The name is open, since an unlabeled issue isn't an ADP ticket.
- **Linking a change to a closed ticket it replaces** (§2.13).
- **A skill that breaks a larger goal into changes:** after ADP v1.
- **The setup checklist and the review guide** (adp.md §8): quickfixes.

### 2.13 adp.md amendments

This spec PR amends adp.md to close two of this spec's own open questions:

- **§7 Packaging: the CLI's command list** adds `adp spec` and `adp tickets`, and says that every skill but `list` has a command that makes its input decision, `adp design` and `adp adr` without writes (§2.3).
- **`spec` takes no closed ticket that a change replaces.** The `Replaces #57` line gave a cross-reference that any mention gives, at the cost of a flag, a comment write and a re-run case with no clean answer. §7's `spec` row loses the input and the `Replaces` sentence; §5 Switching paths and §5's `spec` hint say to run `spec` with no issue; and §5 Needs attention gains a `spec` row for a closed issue.

The hints that name `adp pr --ticket <N>` (§2.4, §2.6) extend adp.md §5's wording without amending it: the CLI's spec governs the mechanics (adp.md §7 Packaging, Which source wins).

### 2.14 Left to `design.md`

The GraphQL requests for creating an issue with a parent, writing a blocked-by dependency and fetching GitHub's render of `design.md`; how `adp spec` checks a scope on the default branch; how the slug's Unicode step is implemented; the new codes' names; how each skill's description names the amendment case; how `references/` is split between the new files; the test seams; and any ADR the design records.

## 3. Scenarios

As in #32's spec §3: **CLI** rows are automated tests named by their ids, run offline against fixtures, with GitHub's writes recorded rather than made. **Skill** rows are checked by review (§4).

**Base state:** #32's spec §3's, plus: `#30`'s title is `Refund flow`; `#40` is an open issue labeled `adp:change` with no change folder; `libs/x/docs/` exists on the default branch, and `libs/y/` exists with no `docs/`. "Refuses" means exit 1 with `write-plan-changed` and nothing written. Rows in which `#10` has no `design.md` and no sub-issues are written "#10 Designing".

### 3.1 `adp spec`

| Id | Given | Run | Expect |
|---|---|---|---|
| SP1 | Base | `adp spec --title "Card refunds"` | Write: create an issue labeled `adp:change`; folder name `<new>-card-refunds`; with `--scope libs/x`, folder `libs/x/docs/changes/<new>-card-refunds/` |
| SP2 | Base | `adp spec` | Write: create an issue labeled `adp:change`; no folder |
| SP3 | Base | `adp spec 30` | Write: add `adp:change` to `#30`; evidence its title and body, folder `docs/changes/30-refund-flow/` |
| SP4 | Base | `adp spec 40` | No writes; Specifying; folder `docs/changes/40-<slug>/` |
| SP5 | Open PR names `#40` | `adp spec 40` | As SP4, with a warning listing the PR |
| SP6 | Base; or `#10` Designing | `adp spec 10` | No writes; hint: `spec.md` has merged, amend it with `adp pr --ticket 10`; when Designing, also: run `design` next |
| SP7 | Base | `adp spec 11`, `adp spec 20` | No writes; hint: already an ADP ticket, `abandon` it, then `spec` with no issue |
| SP8 | `#30` closed | `adp spec 30` | No writes; hint: a closed ticket stays closed, run `spec` with no issue |
| SP9 | `#30` has both labels | `adp spec 30` | No writes; `both-labels` |
| SP10 | Base | `adp spec 30 --scope libs/x` | As SP3, folder `libs/x/docs/changes/30-refund-flow/` |
| SP11 | Base | `adp spec 30 --scope libs/y` | As SP3, folder `libs/y/docs/changes/30-refund-flow/`; warning: `libs/y/docs/` doesn't exist |
| SP12 | Base | `adp spec 30 --scope no/such`, `--scope docs/x.md` | Error: not a directory; exit 1 |
| SP13 | Base | `adp spec 30 --scope .` | As SP3 |
| SP14 | Base | `adp spec --apply --create --title "Card refunds" --body-file F` | One issue: title `Card refunds`, body `F`'s text then the pointer, which names no scope or number, label `adp:change`; its number and folder name reported |
| SP15 | Base | `adp spec 30 --apply --adopt` | `adp:change` added to `#30`; its other labels kept |
| SP16 | Write plan as SP3; then `#30` is labeled `adp:quickfix` | `adp spec 30 --apply --adopt` | Refuses |
| SP17 | Base | `adp spec 40 --apply --adopt` | Refuses: the write plan has no writes |
| SP18 | — | `adp spec 5`, `adp spec 99` | Error: not an issue; exit 1 |

### 3.2 Slugs

| Id | Title | Slug |
|---|---|---|
| SL1 | `Card refunds` | `card-refunds` |
| SL2 | `ADP skills for specs, designs, ADRs and tickets` | `adp-skills-for-specs-designs-adrs-and-tickets` |
| SL3 | `--Fix: the "pay" API (v2)!` with two leading and two trailing spaces | `fix-the-pay-api-v2` |
| SL4 | `Retry failed payment webhooks with exponential backoff and jitter` | `retry-failed-payment-webhooks-with-exponential` |
| SL5 | Sixty `x`s | Fifty `x`s |
| SL6 | `Café crème` | `cafe-creme` |
| SL7 | `!!!`, or an empty title | `change` |

### 3.3 `adp design`

| Id | Given | Run | Expect |
|---|---|---|---|
| DS1 | `#10` Designing | `adp design 10` | No writes; normal; evidence `docs/changes/10-pay/`, its `spec.md` and the commit |
| DS2 | As DS1; open PR names `#10` | `adp design 10` | As DS1, with a warning listing the PR |
| DS3 | `#10` has no change folder or sub-issues | `adp design 10` | No writes; hint: merge the spec PR, then re-run |
| DS4 | Base | `adp design 10` | No writes; hint: amend `design.md` with `adp pr --ticket 10`, then re-run `tickets` |
| DS5 | `#10` and its slice tickets closed | `adp design 10` | No writes; closed hint |
| DS6 | Base | `adp design 11` | No writes; hint: run it on its change ticket |
| DS7 | Base | `adp design 20`, `adp design 30` | No writes; hint: `design` takes a change ticket |
| DS8 | As K10 | `adp design 10` | No writes; `duplicate-slice-id` |
| DS9 | — | `adp design 10 --apply` | Usage error; exit 1 |

### 3.4 `adp adr`

| Id | Given | Run | Expect |
|---|---|---|---|
| AD1 | Base | `adp adr 10` | No writes; normal; evidence `ADR-10-a` |
| AD2 | `#10` Designing; or `#10` has no change folder or sub-issues | `adp adr 10` | No writes; normal |
| AD3 | Base | `adp adr 20` | No writes; normal; no ADRs |
| AD4 | An open or a merged PR names `#20` | `adp adr 20` | No writes; hint for a quickfix ticket a PR names |
| AD5 | Base | `adp adr`, `adp adr 30` | No writes; hint: run `quickfix --adr`, or give the change ticket |
| AD6 | Base | `adp adr 11` | No writes; hint: give its change ticket |
| AD7 | `#10` and its slice tickets closed; or `#20` closed | `adp adr 10`; `adp adr 20` | No writes; closed hint |
| AD8 | As K10, or S19 | `adp adr 10` | No writes; normal; the finding listed |
| AD9 | `#30` has both labels | `adp adr 30` | No writes; `both-labels` |
| AD10 | `docs/adr/10-a.md` and `libs/x/docs/adr/10-b.md` | `adp adr 10` | Evidence `ADR-10-a` and `ADR-10-b` |
| AD11 | — | `adp adr 10 --apply` | Usage error; exit 1 |

### 3.5 `adp tickets`

| Id | Given | Run | Expect |
|---|---|---|---|
| T1 | As S7 | `adp tickets 10` | Write: create `S3`'s ticket, a sub-issue of `#10`, titled with `S3`'s title, body `ADP-Slice: S3` and the links; no edges. Reports: `S1` `#11`, `S2` `#12` |
| T2 | As S7, but `S3` is `Blocked by: S1` | `adp tickets 10` | As T1, with an edge: blocked by `#11` |
| T3 | `#10` has no sub-issues | `adp tickets 10` | Writes: create `S1`'s ticket, then `S2`'s, with an edge to `S1`'s new ticket |
| T4 | As T3, but `S1` is `Blocked by: S2` and `S2` `Blocked by: none` | `adp tickets 10` | Writes: create `S2`'s ticket, then `S1`'s, with an edge to `S2`'s |
| T5 | As T3, but `S1` is dropped and `S2` is `Blocked by: S1` | `adp tickets 10` | Write: create `S2`'s ticket, with no edge; report `S1` dropped |
| T6 | Base; or as S8 | `adp tickets 10` | No writes; report: every slice has a ticket |
| T7 | `#10` Designing; or `#10` has no change folder or sub-issues | `adp tickets 10` | No writes; hint: merge the spec and design PRs, then re-run |
| T8 | `#10` and its slice tickets closed | `adp tickets 10` | No writes; closed-change hint |
| T9 | As K10, or S19, or S20 | `adp tickets 10` | No writes; the finding |
| T10 | Base | `adp tickets 11`; `adp tickets 20`, `adp tickets 30` | No writes; hint: run it on its change ticket; hint: `tickets` takes a change ticket |
| T11 | As S7, with `S3`'s heading `` ### S3: `adp list` and --changes `` | `adp tickets 10` | The link's anchor is the one GitHub's render gives that heading |
| T12 | As T1 | `adp tickets 10 --apply --create S3` | One issue created as T1 gives it, as a sub-issue of `#10`, in one request; its number reported; nothing else written |
| T13 | As T3 | `adp tickets 10 --apply --create S1,S2` | `S1`'s ticket, then `S2`'s, then `S2`'s edge to `S1`'s new number |
| T14 | As T3; creating `S2`'s ticket fails | `adp tickets 10 --apply --create S1,S2` | `write-failed`: `S1`'s ticket made, `S2`'s ticket and edge not; exit 1. A new write plan creates `S2`'s ticket, with an edge to `S1`'s |
| T15 | As T3; writing `S2`'s edge fails | `adp tickets 10 --apply --create S1,S2` | `write-failed`: both tickets made, the edge not, named for a person; exit 1. A new write plan has no writes |
| T16 | Write plan as T1; then the design adds `S4`, with no ticket | `adp tickets 10 --apply --create S3` | Refuses: the set differs |
| T17 | As T1 | `adp tickets 10 --apply --create S3,S9` | Refuses: `S9` isn't in the write plan |
| T18 | As T1; GitHub's render of `design.md` can't be fetched, or has fewer heading anchors than the design has headings | `adp tickets 10` | As T1, with the design link naming `S3` and no anchor, and a warning saying why |

### 3.6 Reads, writes and the bundle

| Id | Given | Run | Expect |
|---|---|---|---|
| W7 | A token that can only read | `adp spec`, `adp design`, `adp adr` and `adp tickets` without `--apply` | Works |
| W8 | Any state | Every new command | Working tree, index, refs and git config unchanged; at most new objects |
| W9 | — | Every new write plan, apply result and error, with `--json` | Validates against the JSON reference |
| B6 | The source tree | The build | #32's spec §3.8, with nine skills: `adp-spec`, `adp-design`, `adp-adr` and `adp-tickets` beside #32's five |

### 3.7 Skill decisions

Change #1's spec §3.10 rows SK1–SK4, SK6–SK11, SK27, SK28, and SK29 with `--adr`, are this change's skill rows. #1's SK5 and #32's SK36 no longer hold. These are added:

| Id | Given | Skill | Expect |
|---|---|---|---|
| SK37 | Closed `#57` | `adp-spec` on `#57` | The hint; changes nothing |
| SK38 | An idea that fits the fast path | `adp-spec` | Suggests `adp-quickfix` after the fast-path check, before any write; if the developer takes it, writes nothing |
| SK39 | No issue | `adp-spec` | Writes nothing to the tracker before the confirmation; creates the ticket with no scope chosen; `spec.md` goes in the folder `adp spec <N> --scope` gives once the scope is settled; the PR is opened with `adp pr --ticket <N>` |
| SK40 | `#30` with a body | `adp-spec` on `#30` | The Intent starts from `#30`'s body, from the write plan's evidence |
| SK41 | `#10` past Specifying, or past Designing | `adp-spec`, or `adp-design`, asked to amend the spec or design | Gives the hint naming `adp pr --ticket 10`; changes nothing |
| SK42 | `#10` Designing; the interview settles a decision that passes the ADR tests | `adp-design` on `#10` | The ADR, named `10-<slug>.md`, is in the design PR, drafted through `references/adr.md` |
| SK43 | As SK42; `adp check` fails the design PR | `adp-design` | Fixes the slices and pushes; never opens the PR another way |
| SK44 | `#10` open; `ADR-10-a` exists; a decision that supersedes `ADR-12-y` | `adp-adr` on `#10` | Proposes a scope; a slug other than `a`; sets `ADR-12-y`'s `status` and `superseded_by` in the same PR; one PR naming `#10` |
| SK45 | A decision that seems not to pass the ADR tests | `adp-adr` | Says so; the human decides |
| SK46 | As S7 | `adp-tickets` on `#10` | Shows `S3`'s ticket with its title, body and edges, and the slices with tickets; one confirmation; one apply |
| SK47 | No issue; one decision with no code | `adp-quickfix --adr` | Eligibility, confirmation and apply; then the ADR procedure in the same session; one PR naming the new quickfix ticket |
| SK48 | Work with code and a decision | `adp-quickfix --adr` | Suggests the full flow; the developer decides |

## 4. Acceptance criteria

1. Every CLI row in §3 is an automated test, named by its id, that passes on Linux and macOS without network access.
2. W7 and W8 are tested against live GitHub with a read-only token, in CI, and pass.
3. The JSON reference document covers every new command's write plan and apply result, and each new hint, warning and report, and tests validate the CLI's output against it. A reviewer confirms a skill could be written from it, with the glossary, without reading the CLI's source.
4. The GitHub contract suite, run against the scratch repository, covers every behavior in §2.11 and in #1's and #32's specs §2.11, and passes.
5. The build produces the nine skills, which pass §3.6's B6, and Claude Code loads them from this repository's gitignored `.claude/skills/`.
6. Every skill row in §3.7 has been reviewed against adp.md, this spec, the skills and the JSON reference.

Real use of the new skills isn't a criterion. It comes from the next change, whose spec, design and slice tickets are the first made with them.
