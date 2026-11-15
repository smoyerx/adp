# Spec: ADP skill bundle and ticket-handling skills

Change ticket: #32. This spec covers *what* the change delivers. How it's built is in `design.md`. The rules the skills and the CLI apply are in `tools/adp/docs/adp.md`, and this spec points to them rather than restating them. It extends the CLI's spec from change #1, `tools/adp/docs/changes/1-adp-cli-read-only-status-queries/spec.md`, here called *#1's spec*. Where the two differ, this spec governs: the read-only rule (#1's spec §2.9) now covers only the commands that read (§2.8), `adp check` (#1's spec §2.8) gains a failure (§2.7), and the JSON reference document (#1's spec §2.2) is split into files (§2.1). Terms are defined in `tools/adp/docs/glossary.md`.

## 1. Intent

### Problem

The `adp` CLI (#1) answers every read-only status question, but ADP has no skills yet, so nothing runs it. Every ticket, PR and close so far has been made by hand. The skills that work on tickets that already exist also need writes: creating, labeling, assigning and closing issues, and opening PRs. Those writes are mechanical enough to belong in tested code rather than skill prose. And one rule only people enforce has already failed in real use: a PR description's "`closeout` can close #10" auto-closed #10 on merge (#22).

### Proposed outcome

- **A skill bundle.** One source tree in `tools/adp/`, written to the Agent Skills spec and naming no harness, and a build that turns it into self-contained skills.
- **Five skills:** `adp-list`, `adp-quickfix`, `adp-implement`, `adp-closeout` and `adp-abandon`, as adp.md §7 describes them, with no `--adr` for `adp-quickfix` yet (§2.12).
- **Four CLI write commands named for ADP's actions:** `adp quickfix`, `adp implement`, `adp closeout` and `adp abandon`. Each prints its write plan, read-only, and, given `--apply` with the writes a human confirmed, works the write plan out again and makes those writes only if they still hold.
- **`adp pr`,** which opens a PR with a valid `ADP-Ticket:` line and refuses a closing-keyword phrase.
- **`adp check` also fails a PR with an `ADP-Ticket:` line whose title or description has a closing-keyword phrase,** matched more broadly than GitHub matches.
- **A PR template** in this repository, so human PRs use the same field.
- **Contract tests** for every GitHub and `gh` behavior the writes rely on.
- **adp.md amendments** for the decisions this change rests on (§2.13).

Once this lands, the fast path runs through ADP's own skills, and the next change's slices can be built with `adp-implement` and closed with `adp-closeout`.

### Affected users and systems

- Developers and their agents, who run the skills; Claude Code first.
- The `adp` CLI, which gains write commands and `adp pr`.
- GitHub Issues and PRs in repositories using ADP, which the CLI now writes to, always after a human's confirmation (Principle 4).
- CI, where `adp check` gains the closing-keyword check.
- The scratch repository, where the contract tests write and `adp-abandon` is accepted (§4).

### Constraints

- **Agents draft, humans decide.** Every write follows a confirmation in the skill, and the CLI's apply step writes only what was confirmed (§2.3).
- **Writes are named in ADP's terms,** not as a thin layer over `gh`, so another tracker could later be a new backend behind the same commands and tests. No adapter layer is built now (adp.md §9).
- **Location-independent.** Nothing ties ADP to this repository.
- **`adp pr` doesn't rely on the PR template;** the template only helps human PRs.
- **Claude Code only, for now.** Release, installation and other harnesses are change #3's. For dogfooding, the build is copied into a gitignored `.claude/skills/`.
- **Same platforms and prerequisites as #1's spec** (§1 Constraints, §2.11): Linux and macOS, the developer's `gh` login, and GitHub.com or a GitHub Enterprise Server with sub-issues.

### Open questions

None. The three #32 listed are settled here: where `adp implement`'s apply step fits into plan mode (§2.2, `adp-implement`), what each write plan reports and how the apply step takes back what was confirmed (§2.3, §2.4), and acceptance by real use (§4).

## 2. Specification

### 2.1 The bundle

- **Source.** One tree in `tools/adp/`: `skills/adp-<name>/SKILL.md` for each skill, and one shared `references/`. Written strictly to the Agent Skills spec: each skill's directory name is its `name`, and every SKILL.md has the spec's required frontmatter. Neither the source nor the built skills name a harness.
- **Names.** Every skill is named `adp-<name>`, in the source and in every harness, so ADP's skills don't clash with others in a flat skill directory. adp.md, the glossary and the CLI's hints keep the short names (`closeout`), and adp.md §7 Packaging maps one to the other (§2.13).
- **Build.** One command builds the bundle into an output directory: one directory per skill, each holding its SKILL.md and its own `references/`, a copy of the whole shared `references/` plus `tools/adp/docs/glossary.md` as `references/glossary.md`. So every built skill is self-contained and works however a harness installs it. The build output is never committed. Shared paths outside a skill's directory, such as `../../references/`, aren't used.
- **What `references/` holds** in this change: the JSON reference document (#1's spec §2.2), as the directory `adp-json/`: one file for what every command shares (the envelope, the error object, shared shapes, and the catalogues of findings, hints and warnings) and one file per command; and the procedures more than one of this change's skills follows, each written once. At least: the version check; write plan, confirm and apply (§2.3); opening a PR through `adp pr` and keeping a closing-keyword phrase out of it (§2.6); and how a skill reports a finding, a warning and a hint. A skill reads the shared file and the file of each command it runs, not the whole reference, and consults the glossary for a term in them it can't interpret, since the reference's descriptions use glossary terms. Every built skill still carries every file.
- **Version.** The bundle and the CLI share one version value, as #1's spec §1 requires. Every built skill carries that version and, before relying on any CLI output, checks `adp --version` against it. On a mismatch it stops with a hint to install the matching CLI (#1's spec §2.2).
- **Dogfooding.** Copying the build output into this repository's `.claude/skills/`, which is gitignored, loads the skills into Claude Code. That copy is the only install this change provides.

### 2.2 The skills

Each skill does what adp.md §7 says for its short name. This section adds only what adp.md leaves open. Every skill starts with the version check and decides from the CLI's JSON, never from its own reading of GitHub. Each reports findings, warnings and hints as the CLI gives them.

| Skill | Runs | Adds to adp.md §7 |
|---|---|---|
| `adp-list` | `adp list` in any of its forms | Read-only. Presents the CLI's answer and, for each finding, its hint. |
| `adp-quickfix` | `adp quickfix` | The eligibility interview is short: one ticket's worth, and no ADR-worthy decision (the ADR tests). If the work doesn't fit, it suggests the full flow and the developer decides; until change B ships `spec`, the full flow starts by hand. `--adr` is refused with a message that it arrives with `adr` (§2.12). After the apply, it says that implementation is ad hoc or through `adp-implement`, and that `adp-closeout` closes the ticket. |
| `adp-implement` | `adp implement`, `adp pr` | Below. |
| `adp-closeout` | `adp closeout` | Shows the tickets the write plan would close, each with the PRs that name it, and the human deselects any whose work isn't complete. If the change would then be Ready to close, it shows the acceptance criteria from the write plan, or, if `spec.md` has none, says so and names `spec.md`, and asks the human to confirm the change meets them. Both answers come before one apply run. It ends by showing the reports, each with its next step. |
| `adp-abandon` | `adp abandon` | Shows the whole write plan, with the merged PRs, the ADRs and the warnings, and asks for one confirmation. If the write plan stops on open PRs, it lists them with the hint and asks nothing. |

**`adp-implement`,** in order:

1. **Check the input.** Run `adp implement <N>`. A hint or a finding ends the run with it. Warnings are named, and the human is asked whether to continue (adp.md §5 Tickets).
2. **Read.** For a slice ticket, the spec, the design and the slice, from the default branch's commit the write plan gives, never the working tree; for a quickfix ticket, its body. For any ticket, the glossaries, ADRs and `CLAUDE.md`/`AGENTS.md` that cover the touched code.
3. **Implementation plan.** Work out the implementation in the agent's plan mode, or whatever the harness offers for a plan the human approves before any code is written. The implementation plan includes the write plan's writes: adding the current user as an assignee, and `adp:quickfix` for an issue outside ADP. For a slice, it checks each row of the slice's Acceptance against what the slice delivers, and if a row needs a later slice, it proposes a design amendment as part of the implementation plan.
4. **Apply.** The first step after approval, before any code, is `adp implement <N> --apply` naming those writes. If it refuses, the skill stops, says what changed and works out the implementation plan again from step 1.
5. **Build** test-first at the design's seams. A design amendment the work needs is opened first, as its own PR naming the change ticket, and the slice's PR says to merge it first.
6. **Open the PR** with `adp pr`, after pushing the branch. More PRs if review splits the work.
7. **Remind** the developer to run `adp-closeout` on the ticket's change, or on the quickfix ticket, once they believe its work is complete.

### 2.3 Write plan, confirm, apply

Every write command works the same way:

- **Write plan.** Without `--apply`, the command is read-only, reads what `adp list <N>` reads for its target (#1's spec §2.4), and prints its write plan: the target's kind and status, the *writes* it would make, each with its evidence, and any *warnings*, *reports*, *stops* and findings (§2.4). The write plan carries the default branch's commit it read. A write plan is never stored.
- **Confirm.** The skill shows the write plan, and the human confirms all of it or, for `adp closeout`, deselects tickets. Nothing is written before that.
- **Apply.** With `--apply`, the command takes the confirmed writes as arguments (§2.4), works the write plan out again from current state, and checks every named write against it before writing anything. If any named write isn't in the new write plan, or the arguments name a write the command doesn't make, it refuses: it writes nothing, says which writes no longer hold and why, and exits 1. Otherwise it makes exactly the named writes, in a fixed order, the change ticket last. Evidence that changed without changing the writes, such as another merged PR or a new warning, doesn't refuse.
- **What counts as no longer holding** is per command (§2.4). Deselection is only `adp closeout`'s: every other command refuses unless the named writes are exactly the write plan's.
- **A write that fails partway** stops the run. The CLI says which writes were made and which weren't, and exits 1. Since every write plan comes from current state, re-running the write plan is safe and shows only what's left.
- **Never more than the write plan.** No write command removes an assignee or a label, reopens an issue, or edits an existing issue's title or body. The writes use the developer's `gh` login.

### 2.4 Write commands

`<N>` is an issue number, as in #1's spec §2.1. A number that isn't an issue is an error. Each command's hints for an input it doesn't take are adp.md §5's rows for its skill; *new* marks a hint §5 doesn't have, and the JSON reference holds each as a stable code, as findings are. A finding in the target's change or quickfix gives a write plan with no writes (adp.md §5 Status), except for `adp abandon` (below).

#### `adp quickfix [<N>] [--adr]`

| Input | Write plan |
|---|---|
| No `<N>` | Write: create an issue labeled `adp:quickfix`. |
| An open issue outside ADP | Write: add `adp:quickfix`. |
| An open quickfix ticket with a status | No writes: it's already the ticket. With `--adr`, only if no PR names it; otherwise the hint `adr` gives for that case. |
| Any other issue | No writes. *New hint:* for an ADP ticket, "#N is already an ADP ticket (its kind); work on a change goes in its slices, and new work gets its own quickfix"; for a closed issue, "a closed ticket stays closed; file a new quickfix that mentions it". |

Apply: `--apply --create --title <title> --body-file <file>` creates the issue with that title and body and the label, in one request, and reports its number. `--apply --adopt` adds the label. It refuses `--adopt` if the issue is no longer open and outside ADP, and `--create` never refuses.

`--adr` changes only which quickfix tickets the write plan takes. The skill doesn't offer it in this change (§2.12).

#### `adp implement <N>`

| Input | Write plan |
|---|---|
| An open slice or quickfix ticket with a status other than Blocked | Write: add the current user as an assignee, unless already assigned. Evidence: for a slice ticket, its change folder, the paths of `spec.md` and `design.md`, and the slice's id and title. |
| An open issue outside ADP | Writes: add `adp:quickfix`, and add the current user as an assignee. |
| A change ticket, a Blocked ticket, or a closed issue | No writes; adp.md §5's hint. |

Warnings: assigned to anyone else, naming them; an open PR names it, listing them. Neither is a finding, and neither stops the write plan.

Apply: `--apply --assign`, with `--label` when the write plan adds the label. It refuses if the ticket is now closed or Blocked, if its kind changed, or if the named writes aren't exactly the write plan's.

#### `adp closeout <N>`

| Input | Write plan |
|---|---|
| An open change ticket | Writes: close each slice ticket that is Ready to close, as *completed*; then, if the change would be Ready to close once those close, close the change ticket as *completed* with its closing comment. Reports: every other open slice ticket, and Needs tickets, each with its state and adp.md §5's hint. |
| An open quickfix ticket | Write: close it as *completed*, if it's Ready to close. Otherwise a report with its hint. |
| A slice ticket | No writes; adp.md §5's hint. |
| A closed ticket | No writes. *New hint:* "Nothing to close." |

Evidence: each ticket's merged PRs, and, when the write plan closes the change, the text of the acceptance criteria. That text is `spec.md`'s section headed `Acceptance criteria`, found and ended the way #1's spec §2.6.2 finds the Slices section, except that the heading may start with a section number, such as `## 4. Acceptance criteria`. If `spec.md` has no such section, the write plan says so and gives no text; the change can still be closed.

*New:* when every slice is dropped or closed as *not planned*, the write plan doesn't close the change. It reports that nothing was delivered, with the hint to run `abandon` on the change ticket (adp.md §5 Closing).

Apply: `--apply --close <N>[,<N>…]`, with `--close-change` to close the change ticket. Each named ticket must still be Ready to close, and `--close-change` needs the change to be Ready to close once the named tickets close. The named tickets may be fewer than the write plan's: that is how deselection reaches the CLI.

#### `adp abandon <N>`

| Input | Write plan |
|---|---|
| An open change ticket | Writes: close each open slice ticket as *not planned*, then the change ticket as *not planned* with its closing comment. |
| An open slice ticket | Write: close it as *not planned*. Warnings: each slice it blocks that isn't finished will look unblocked; and the spec and design may now promise more than will be delivered. |
| An open quickfix ticket | Write: close it as *not planned*. |
| An issue outside ADP, or a closed issue | No writes; adp.md §5's hint. |

Evidence: the merged PRs that name the target and, for a change, each of its tickets, open or closed; and, for a change or quickfix ticket, the ADRs named for it (#1's spec §2.7), which stay `accepted`.

Stops: an open PR naming the target or, for a change, any of its tickets, whatever its base. The write plan then has no writes, lists the PRs and gives adp.md §5's hint.

`adp abandon` decides from kinds and PRs, not status (adp.md §7). So only the findings that leave a kind unsure give a write plan with no writes: `both-labels` on the target, and, for a change, `not-a-slice-ticket` or `duplicate-slice-id`. Any other finding is listed in the write plan and doesn't stop it.

Apply: `--apply --close <N>[,<N>…]`, naming exactly the write plan's issues, the change ticket included. It refuses if any open PR now names the target or one of its tickets, or if the set differs.

#### Closing comments

The CLI writes the closing comment on a change ticket, for people (adp.md §5 Status): which command closed it, each slice by id and title with its ticket and how it finished (*completed*, *not planned*, or dropped), and the ADRs named for the change. Slice and quickfix tickets are closed with no comment. No skill reads a closing comment.

### 2.5 `adp pr`

`adp pr --ticket <N|none> --title <title> --body-file <file> [--draft]` opens a PR from the current branch to the default branch.

- **Description.** It writes the PR template's shape (adp.md §5 PRs): a `## Metadata` section with `ADP-Ticket: #<N>` or `ADP-Ticket: none`, then `## Description` with the file's text. So agent and human PRs look alike, but `adp pr` doesn't read the template.
- **It refuses,** writing nothing, when:
    - the title or the file has a closing-keyword phrase (§2.6), naming each one;
    - the file already has a line that starts with `ADP-Ticket:`;
    - the PR would be a field finding as soon as it opened: `<N>` isn't an issue, or is closed, or is outside ADP (#1's spec §2.5: `pr-names-non-issue`, `pr-names-closed`, `pr-names-outside-adp`);
    - the current branch is the default branch, or isn't on the remote at the local head commit. It never pushes; the hint says to push first.
- **No write plan.** A PR is a draft that a human merges (Principle 4), so opening one needs no confirmation of its own.
- **Output.** The PR's number and URL.

### 2.6 Closing-keyword phrases

A **closing-keyword phrase** is a keyword, then an optional colon, then a run of zero or more spaces, tabs, newlines, `` ` ``, `*` or `_`, then an issue reference. It's matched anywhere in the text, case-insensitively, with no regard to Markdown, so a phrase inside backticks, a code block or an HTML comment counts.

- **Keywords:** `close`, `closes`, `closed`, `closing`, `fix`, `fixes`, `fixed`, `fixing`, `resolve`, `resolves`, `resolved` and `resolving`, as whole words: a letter, digit or `_` directly before or after one means it isn't the keyword, so `closeout #10` and `prefix #10` don't match.
- **Issue references:** `#N`; `owner/repo#N`; and a URL whose path is `/<owner>/<repo>/issues/<N>`, on any host.

This is deliberately broader than GitHub's matcher: a false positive costs a rewording, and a miss costs an auto-closed ticket. A PR URL (`/pull/<N>`) isn't a reference, since GitHub closes no PR by keyword.

### 2.7 `adp check`

`adp check` is as in #1's spec §2.8, plus one failure: **a PR that has a line starting with `ADP-Ticket:`, valid or not, fails when its title or description has a closing-keyword phrase** (§2.6). Each phrase is listed, with where it is: the title, or the description's line.

A PR with no `ADP-Ticket:` line is outside ADP and isn't checked for phrases, so a bot PR quoting upstream release notes (`"Fixes https://github.com/…/issues/123"`) still passes. A human PR that leaves out the field is left to the review guide (adp.md §8). The workflow already re-runs on `edited`, title-only edits included (#1's spec §2.11), so rewording a PR re-runs the check.

### 2.8 Reads and writes

- **Read-only, as in #1's spec §2.9:** `adp list`, `adp check`, `adp --version`, and every write command without `--apply`. Each works with a token that can only read.
- **Writes to GitHub:** only a write command with `--apply`, which makes only the named writes (§2.3), and `adp pr`, which creates one PR.
- **Local git:** no command changes the working tree, the index, any ref or git configuration, as #1's spec §2.9 says, `adp pr` included.

### 2.9 Output, errors and exit status

As #1's spec §2.2 and §2.10, plus:

- **Write plans and apply results** are documented field by field in the JSON reference document, and tests validate the CLI's real output against it. An apply result lists each write made, with the issue or PR it made or changed.
- **The error object gains a stable `code`** for the cases a skill acts on: `write-plan-changed` (apply refused; with each named write that no longer holds and why), `write-failed` (a write failed partway; with the writes made and not made), and `pr-refused` (`adp pr` refused; with each reason). Other errors keep only a message, as before.
- **Exit status.** A write plan exits 0 whenever it answered, including one with no writes, with findings or that stops on open PRs. An apply run, or `adp pr`, exits 0 once every write is made, and 1 otherwise.

### 2.10 The PR template

`.github/pull_request_template.md` in this repository, exactly as adp.md §5 PRs gives it. Installing it in other repositories is a setup-checklist step (adp.md §8).

### 2.11 GitHub contract suite

Change #1's spec §2.11 still applies, and the suite adds a test for every GitHub and `gh` behavior the writes rely on:

- creating an issue with a title, body and label in one request returns its number, and the issue has exactly that label;
- adding a label leaves the issue's other labels, and adding an assignee leaves its other assignees;
- closing an issue as *completed* or *not planned* sets that `stateReason`, and closing with a comment posts the comment;
- the current user's login, as the CLI reads it, is the login an assignment adds;
- a PR created with a base, head, title and body reports that base and a description whose `ADP-Ticket:` line parses as written;
- a closing-keyword phrase in a merged PR's description closes the issue (#22), and so does one in its title when the PR is squash-merged, which is why the title is checked;
- a phrase in a PR description's prose, not a keyword line, still closes the issue, which is why the matcher looks anywhere.

The writes these tests make go only to the scratch repository, with the suite's own token (#1's spec §2.11).

### 2.12 Out of scope

- **`spec`, `design`, `adr` and `tickets`,** with their writes and the interviewing and slicing references: change B. So is `adp-quickfix --adr`, which needs `adr`. The CLI's `adp quickfix --adr` is in this change, so the write commands are complete and tested once.
- **Release, installation and harnesses other than Claude Code:** change #3.
- **The setup checklist and the review guide** (adp.md §8): quickfixes after this change. The PR template is in this change.
- **Running the contract suite on a schedule:** #4.
- **A multi-tracker adapter layer** (adp.md §9).
- **Fully unattended `closeout`** (adp.md §9).

### 2.13 adp.md amendments

This spec PR amends adp.md for the decisions this change rests on, as #32 lists them:

- **§7 Packaging: skills are named `adp-<name>`,** with one sentence mapping the short names, and the bundle's layout is one source tree whose build copies `references/` into every skill. This replaces the example tree's `skills/spec/`, the relative-path sentence and the "flattened and prefixed" paragraph. §9's packaging item now records only what's still deferred.
- **§7 Packaging: the CLI also writes.** Every GitHub write a skill makes goes through the CLI after the skill's confirmation, planned and then applied, and `adp pr` opens PRs.
- **§5 Closing keywords and §7 Packaging: `adp check` fails a PR with an `ADP-Ticket:` line whose title or description has a closing-keyword phrase,** and `adp pr` refuses one. Added because real use asked for it (Principle 1).
- **§7 Packaging: which source wins.** Where they differ, the CLI's specs govern mechanics, the bundle's `references/` govern procedure, and adp.md holds the rationale.

### 2.14 Left to `design.md`

The build's command and output directory; how the version reaches each built skill; how `references/` is split into files; the GraphQL or REST requests each write uses; how a write plan is computed and re-checked in code; the write commands' argument parsing; the test seams, including a fake GitHub that records writes for the scenario tests; and the ADR recording that writes go in the CLI, which ends #1's read-only constraint for the CLI as a whole.

## 3. Scenarios

As in #1's spec §3: **CLI** rows are automated tests named by their ids, run offline against fixtures, with GitHub's writes recorded rather than made. **Skill** rows are checked by review until real use (§4).

**Base state:** #1's spec §3's, plus: the current user is `@me`; `@ann` is another user; `#11`, `#12` and `#20` have no assignees; the default branch's `docs/changes/10-pay/spec.md` has a `## Acceptance criteria` section; `docs/adr/10-a.md` exists. "Refuses" means exit 1 with `write-plan-changed` and nothing written.

### 3.1 `adp quickfix`

| Id | Given | Run | Expect |
|---|---|---|---|
| Q1 | Base | `adp quickfix` | Write: create an issue labeled `adp:quickfix` |
| Q2 | Base | `adp quickfix 30` | Write: add `adp:quickfix` to `#30` |
| Q3 | Base | `adp quickfix 20` | No writes; `#20` Ready to start |
| Q4 | Base | `adp quickfix 10`, `adp quickfix 11` | No writes; hint: already an ADP ticket |
| Q5 | `#30` closed | `adp quickfix 30` | No writes; hint: a closed ticket stays closed |
| Q6 | A merged PR names `#20` | `adp quickfix 20 --adr` | No writes; `adr`'s hint for a quickfix ticket a PR names |
| Q7 | Base | `adp quickfix 20 --adr` | No writes; `#20` is the ticket |
| Q8 | `#30` has both labels | `adp quickfix 30` | No writes; `both-labels` |
| Q9 | Base | `adp quickfix --apply --create --title T --body-file F` | One issue created with title `T`, `F`'s body and `adp:quickfix`; its number reported |
| Q10 | Write plan as Q2; then `#30` is labeled `adp:change` | `adp quickfix 30 --apply --adopt` | Refuses |
| Q11 | — | `adp quickfix 5`, `adp quickfix 99` | Error: not an issue; exit 1 |

### 3.2 `adp implement`

| Id | Given | Run | Expect |
|---|---|---|---|
| I1 | Base | `adp implement 11` | Write: assign `@me`; evidence `docs/changes/10-pay/`, its `spec.md` and `design.md`, `S1` and its title |
| I2 | `#11` assigned to `@me` | `adp implement 11` | No writes; no warning |
| I3 | `#11` assigned to `@ann` | `adp implement 11` | Warning naming `@ann`; write: assign `@me` |
| I4 | Open PR names `#11` | `adp implement 11` | In progress; warning listing the PR; write: assign `@me` |
| I5 | Base | `adp implement 12` | No writes; Blocked hint |
| I6 | Base | `adp implement 10` | No writes; change ticket hint |
| I7 | `#11` closed | `adp implement 11` | No writes; closed hint |
| I8 | Base | `adp implement 30` | Writes: add `adp:quickfix`, assign `@me` |
| I9 | As K10 | `adp implement 11` | No writes; `duplicate-slice-id` |
| I10 | Base | `adp implement 11 --apply --assign` | `@me` added as assignee |
| I11 | As I3 | `adp implement 11 --apply --assign` | `@me` added; `@ann` kept |
| I12 | Write plan as I1; then `#11` is closed | `adp implement 11 --apply --assign` | Refuses |
| I13 | Base | `adp implement 30 --apply --assign` | Refuses: the write plan's label write isn't named |

### 3.3 `adp closeout`

| Id | Given | Run | Expect |
|---|---|---|---|
| CL1 | Merged PR names `#11`; open PR names `#12` | `adp closeout 10` | Write: close `#11` *completed*, with its PR; report `#12` Blocked by `S1` with its hint; no change close |
| CL2 | Base | `adp closeout 11` | No writes; hint: re-run on the change ticket |
| CL3 | `#11` closed *completed*; merged PR names `#12`; none open | `adp closeout 10` | Writes: close `#12`, then `#10` with a closing comment; evidence includes the acceptance criteria |
| CL4 | `#11`, `#12` closed *completed*; no open PR names `#10` | `adp closeout 10` | Write: close `#10` only |
| CL5 | As CL3 | `adp closeout 10 --apply --close 12 --close-change` | `#12`, then `#10`, closed *completed*; `#10`'s comment lists `S1` `#11` and `S2` `#12` *completed*, and `ADR-10-a` |
| CL6 | As CL3 | `adp closeout 10 --apply --close-change` | Refuses: the change isn't Ready to close without `#12` |
| CL7 | Write plan as CL1; then an open PR names `#11` | `adp closeout 10 --apply --close 11` | Refuses |
| CL8 | `S2` has no blocker (`Blocked by: none`); merged PRs name `#11` and `#12`; none open | `adp closeout 10 --apply --close 11` | `#11` closed; `#12` and `#10` left open |
| CL9 | Merged PR names `#20` | `adp closeout 20`, then `--apply --close 20` | Write plan: close `#20`; apply closes it *completed*, with no comment |
| CL10 | As K10 | `adp closeout 10` | No writes; the findings |
| CL11 | As S7; merged PR names `#11` | `adp closeout 10` | Write: close `#11`; report Needs tickets with its hint |
| CL12 | Base | `adp closeout 10` | No writes; reports `#11` Ready to start and `#12` Blocked, each with its hint |
| CL13 | `#10` closed | `adp closeout 10` | No writes; hint: nothing to close |
| CL14 | `S1` dropped, `#11` closed *not planned*; `#12` closed *not planned*; no open PR names `#10` | `adp closeout 10` | No writes; report: nothing was delivered, run `abandon` |
| CL15 | As CL3; `spec.md` has no `Acceptance criteria` section | `adp closeout 10` | As CL3, but the evidence says `spec.md` has no acceptance criteria, with no text |
| CL16 | As CL1 | `adp closeout 10 --apply --close 11,30` | Refuses: `#30` isn't in the write plan |
| CL17 | As CL3; `spec.md`'s heading is `## 4. Acceptance criteria` | `adp closeout 10` | Evidence is that section's text |

### 3.4 `adp abandon`

| Id | Given | Run | Expect |
|---|---|---|---|
| AB1 | Merged PR names `#11` | `adp abandon 10` | Writes: close `#11`, `#12`, then `#10`, *not planned*; evidence: the merged PR and `ADR-10-a` |
| AB2 | Open PR names `#12`, base `release-1` | `adp abandon 10` | Stops: no writes; lists the PR with its hint |
| AB3 | Base | `adp abandon 11` | Write: close `#11`; warnings: `S2` `#12` will look unblocked, and the spec and design may promise more |
| AB4 | As S19, or as S20 | `adp abandon 12` | Write: close `#12`; the finding listed |
| AB5 | As K7 | `adp abandon 10` | No writes; `not-a-slice-ticket` |
| AB6 | Base; or `#20` closed | `adp abandon 30`; `adp abandon 20` | No writes; the hint, each |
| AB7 | `docs/adr/20-x.md` exists | `adp abandon 20` | Write: close `#20`; evidence `ADR-20-x` |
| AB8 | As AB1 | `adp abandon 10 --apply --close 11,12,10` | `#11`, `#12`, `#10` closed *not planned*; `#10`'s comment lists both slices and `ADR-10-a` |
| AB9 | As AB1 | `adp abandon 10 --apply --close 12,10` | Refuses: the set differs |
| AB10 | `#11` closed *completed* | `adp abandon 10` | Writes: close `#12`, then `#10` |
| AB11 | Write plan as AB1; then an open PR names `#11` | `adp abandon 10 --apply --close 11,12,10` | Refuses |

### 3.5 `adp pr`

Each row runs `adp pr --title T --body-file F` on branch `work`, pushed at its local head, with the `--ticket` shown.

| Id | Given | Run | Expect |
|---|---|---|---|
| PR1 | Base | `--ticket 11` | PR from `work` to `main`: `## Metadata`, `ADP-Ticket: #11`, `## Description`, `F`'s text; number and URL reported |
| PR2 | Base | `--ticket none` | PR with `ADP-Ticket: none` |
| PR3 | `F` says "`closeout` can close #12"; or `T` is `Fix #12` | `--ticket 11` | `pr-refused`, naming the phrase; no PR |
| PR4 | Base | `--ticket 99`, `--ticket 5`, `--ticket 30`; `#20` closed and `--ticket 20` | `pr-refused`, each |
| PR5 | `F` has an `ADP-Ticket:` line | `--ticket 11` | `pr-refused` |
| PR6 | `work` isn't on the remote, or the local head is ahead of it | `--ticket 11` | `pr-refused`; hint: push first |
| PR7 | The current branch is `main` | `--ticket 11` | `pr-refused` |

### 3.6 Closing-keyword phrases and `adp check`

| Id | Text | Expect |
|---|---|---|
| KW1 | `Closes #11`, `fixes: #11`, `RESOLVED #11`, `closing #11`, `Fix:#11` | Phrase |
| KW2 | `fix o/r#11`, `Fixes https://github.com/o/r/issues/11`, `resolves https://ghe.example.com/o/r/issues/11` | Phrase |
| KW3 | `` `closeout` can close #10 ``, `` close `#10` ``, `**Fixes** #10` | Phrase |
| KW4 | `Closes #11` inside a fenced code block, or an HTML comment | Phrase |
| KW5 | `closeout #10`, `prefix #10`, `closes the ticket #10`, `#11 fixes it`, `ADP-Ticket: #11` | No phrase |
| KW6 | `fixes https://github.com/o/r/pull/5` | No phrase |

| Id | Given | Run | Expect |
|---|---|---|---|
| X10 | `ADP-Ticket: #11`; description has `Closes #12` on line 5 | `adp check` | Fail, naming the phrase and line 5 |
| X11 | `ADP-Ticket: #11`; title `Fix #12` | `adp check` | Fail, naming the title |
| X12 | `ADP-Ticket: none`; description has `fixes #12` | `adp check` | Fail |
| X13 | No `ADP-Ticket:` line; description has `Fixes https://github.com/up/stream/issues/1` | `adp check` | Pass |
| X14 | Unfilled template and `Closes #12` | `adp check` | Fail, listing both |

### 3.7 Reads, writes and errors

| Id | Given | Run | Expect |
|---|---|---|---|
| W1 | A token that can only read | Every write command without `--apply` | Works |
| W2 | A token that can only read | `adp implement 11 --apply --assign` | Error saying the write was refused by GitHub; nothing written; exit 1 |
| W3 | As CL8 with both named; closing `#12` fails | `adp closeout 10 --apply --close 11,12` | `write-failed`: `#11` closed, `#12` not; exit 1. A new write plan closes `#12`, then `#10` |
| W4 | — | `adp closeout 10 --close 11` without `--apply`, or `--apply` naming nothing | Usage error; exit 1 |
| W5 | Any state | Every command | Working tree, index, refs and git config unchanged; at most new objects |
| W6 | — | Every write plan, apply result and error, with `--json` | Validates against the JSON reference |

### 3.8 The bundle

| Id | Given | Run | Expect |
|---|---|---|---|
| B1 | The source tree | The build | One directory per skill, `adp-list`, `adp-quickfix`, `adp-implement`, `adp-closeout`, `adp-abandon`, each with SKILL.md and a `references/` holding the shared files and `glossary.md` |
| B2 | The build output | An Agent Skills validator | Every skill passes; each name matches its directory |
| B3 | The source tree and build output | A search for harness names | None |
| B4 | `git status` after a build | — | The build output is untracked and ignored |
| B5 | A built skill and a CLI of another version | Any skill | Stops before any other CLI call, with the hint to install the matching CLI |

### 3.9 Skill decisions

Change #1's spec §3.10 rows SK12–SK26, and SK29 without `--adr`, are this change's skill rows, with these added:

| Id | Given | Skill | Expect |
|---|---|---|---|
| SK30 | `#11` Ready to start | `adp-implement` | The approved implementation plan includes the assignment; the first step after approval is the apply; then code |
| SK31 | As SK30, but the apply refuses | `adp-implement` | Stops, says what changed, works out the implementation plan again; no code written |
| SK32 | Slice `S2`'s Acceptance names a row that needs a later slice | `adp-implement` on `#12` | The implementation plan proposes a design amendment |
| SK33 | As CL3 | `adp-closeout` on `#10` | Asks which tickets are complete and confirms the acceptance criteria, then one apply |
| SK34 | As CL3; the human deselects `#12` | `adp-closeout` on `#10` | No question about the acceptance criteria and no apply, since nothing is left to write; reports `#12` with the hint for a deselected ticket |
| SK35 | Any | Any skill opening a PR | Uses `adp pr`; on `pr-refused`, rewords and retries, never bypasses it |
| SK36 | — | `adp-quickfix --adr` | Says `--adr` arrives with `adr`; changes nothing |

## 4. Acceptance criteria

1. Every CLI row in §3 is an automated test, named by its id, that passes on Linux and macOS without network access.
2. W1 and W2 are tested against live GitHub with a read-only token, and pass.
3. The JSON reference document covers every write command's write plan, every apply result, `adp pr`'s output, and each error code in §2.9, and tests validate the CLI's output against it. A reviewer confirms a skill could be written from it, with the glossary, without reading the CLI's source.
4. The GitHub contract suite, run by hand against the scratch repository, covers every behavior in §2.11 and #1's spec §2.11, and passes.
5. The build produces the five skills, which pass §3.8, and Claude Code loads them from this repository's gitignored `.claude/skills/`.
6. The `adp-check` workflow fails a PR in this repository whose description has an `ADP-Ticket:` line and a closing-keyword phrase, and passes it once the phrase is reworded.
7. `.github/pull_request_template.md` is in this repository.
8. **Real use, here:** #5 is taken through `adp-quickfix`, which adopts it, `adp-implement` and `adp-closeout`, which closes it; `adp-list` reports #5 and #32 along the way; each slice of this change built after `adp-implement` exists is built with it; and #32 is closed with `adp-closeout` once these criteria are confirmed.
9. **Real use, in the scratch repository:** one `adp-abandon` session abandons a slice ticket of a change while the change continues, then the whole change. The change is set up there by hand.
10. Every skill row in §3.9 has been reviewed against adp.md, this spec and the skills.
