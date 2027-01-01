# Spec: Check ADRs and skill codes, and give issue text

Change ticket: #123. This spec covers *what* the change delivers. How it's built is in `design.md`. It adds to what the specs of changes #1, #32 and #54 say about `adp check`, `adp implement` and `adp quickfix`: `tools/adp/docs/changes/1-adp-cli-read-only-status-queries/spec.md` (§2.6.4, ADRs, and §2.8, `adp check`), `tools/adp/docs/changes/32-adp-skill-bundle-and-ticket-handling-skills/spec.md` (§2.4, Write commands) and `tools/adp/docs/changes/54-adp-skills-for-specs-designs-adrs-and-tickets/spec.md` (§2.4, `adp spec`), here called *#1's spec*, *#32's spec* and *#54's spec*. Where they differ, this spec governs. Terms are defined in `tools/adp/docs/glossary.md`.

## 1. Intent

### Problem

A review of the adp-* skills and their shared references after #114, #115, #116 and #121 found no step that leads a skill to a wrong action. It did find three mechanical steps the skills leave to the agent that the CLI could do as tested code, and two small redundancies in the references.

- **ADRs are checked by nobody but the reviewer.** `references/adr.md` has the agent give a new ADR a slug that differs from every slug already named for its ticket, in any scope, and set `status` and `superseded_by` in the frontmatter of each ADR it supersedes. Nothing checks the result. A misnumbered file, a clashing slug, frontmatter that doesn't parse or a `superseded_by` that names no ADR merges silently. `adp list --adrs` then reports the ADR with no status, which #1's spec §2.6.4 says is no finding. An ADR is frozen once accepted, so fixing one afterward edits a record that should never change.
- **Two skills read an issue from GitHub themselves.** `adp-implement` and `adp-quickfix` read an issue's title and body with `gh issue view`. `adp-spec` gets the same text from its write plan's `title` and `body`. These are the only GitHub reads in the skills outside the CLI.
- **The skills' lists of codes can drift.** Six skills name the reports their command gives, such as `spec-merged` or `tickets-closed-change`, and the references name error and refusal codes. Each list restates the CLI's catalogue. All of them are right today, but nothing fails when the CLI renames or drops a code. `adp-bundle` already fails on a link that doesn't resolve and on a prose citation of another file's step.
- **Two redundancies.** `adr.md`'s step on superseded ADRs runs `adp list --adrs` again, although the reading the same procedure follows has already run it at the same commit. `cli.md` says every `adp` call runs inside a clone, though `adp check` needs none (#1's spec §2.3).

### Proposed outcome

- **`adp check` fails a PR whose ADR files aren't valid:** an added ADR whose name doesn't fit the ticket the PR names, or whose slug clashes, and an added or changed ADR whose frontmatter doesn't parse or whose `superseded_by` names no ADR (§2.1).
- **`adp implement` and `adp quickfix` give the issue's `title` and `body`** in their write plans, and the skills read them there (§2.2).
- **`adp-bundle` fails on a code that the CLI doesn't give** when a skill or reference cites it (§2.3).
- **The two redundancies are gone** (§2.4).

### Affected users and systems

- Developers and reviewers: an ADR mistake fails CI before merge, instead of reaching the record.
- CI, through `adp check`.
- The `adp` CLI's `check`, `implement` and `quickfix` commands, and their JSON reference.
- `adp-bundle`.
- `adp-implement`, `adp-quickfix`, `references/adr.md` and `references/cli.md`.
- `tools/adp/docs/adp.md` §7, Packaging, which lists what `adp check` fails (§2.5).

### Constraints

- **As #32's spec §1 Constraints:** agents draft and humans decide, nothing ties ADP to this repository, Claude Code only for now, and the same platforms and prerequisites. Every test is automated where it reasonably can be.
- **Principle 1, simple and effective.** No malformed ADR has merged so far, so the ADR check is added before real use asked for it, the second such exception after `adp check` itself. It's justified as that one was: what it prevents is a mistake in a record that is frozen once it merges, which a PR can't later correct without editing that record. adp.md §7 says so (§2.5). The check reads only the PR's head: a check that an accepted ADR's text changes only in its frontmatter needs each file's base version, and is left out (§2.6).
- **`adp list` doesn't change.** An ADR with no status is still no finding (#1's spec §2.6.4), since pre-ADP ADRs have none, and no skill acts wrongly on it.

### Open questions

None. The interview settled: the ADR check reads only the PR's head, with no check of an accepted ADR's text (§2.1, §2.6); the naming rules apply to the ADR files a PR adds, and need the ticket the PR names, so a PR with `ADP-Ticket: none` that adds one fails, while a PR with no `ADP-Ticket:` line passes (§2.1); and the Principle 1 exception is recorded in adp.md §7 (§2.5). What's left to the design is in §2.7.

## 2. Specification

### 2.1 `adp check` and ADRs

An *ADR file* is a file the PR adds, changes or renames that is an ADR by #1's spec §2.6.4, item 1, at the PR's head: a `*.md` file directly in a `<scope>/docs/adr/` or `docs/adr/` directory, other than `README.md`. Its name is as #1's spec §2.6.4, item 2, gives.

- **Which PRs.** The ADR rules apply only to a PR with exactly one valid `ADP-Ticket:` line (#1's spec §2.6.1). A PR with no `ADP-Ticket:` line passes them, like bot PRs today. A PR whose field isn't valid already fails, and isn't checked for ADRs.
- **An added ADR file,** with `ADP-Ticket: #<N>`:
    - its file name is `<N>-<slug>.md`, which #1's spec §2.6.4 names `ADR-<N>-<slug>`, with `<N>` the number the PR names;
    - its slug differs from that of every other ADR named for `<N>` at the PR's head, in any `docs/adr/` (#1's spec §2.7), including others the PR adds;
    - it has frontmatter that parses, with `status: accepted`.
- **An added ADR file, with `ADP-Ticket: none`,** fails: an ADR is tracked work, and needs a ticket (adp.md §5, PRs and the `ADP-Ticket:` field: `none` is for work nobody needs to track).
- **A changed or renamed ADR file,** whatever its name: if it has frontmatter at the head, the frontmatter parses, with `status` `accepted` or `superseded`. A file with no frontmatter passes, so a pre-ADP ADR can still be edited. A rename is a change, not an addition, so moving an ADR to another scope keeps its name.
- **`superseded_by`,** in any ADR file the PR adds or changes, is null, empty or absent, or names an ADR at the PR's head, by its name as #1's spec §2.6.4, item 2, gives, such as `ADR-12-use-go` or a pre-ADP ADR's file name.
- **What still passes:** a PR that deletes an ADR, an ADR file the PR doesn't touch, and a `*.md` file in a directory that isn't an ADR directory.
- **The failure.** Each ADR file that breaks a rule is one failure, with the code `adr-invalid`, its path at the PR's head, and every problem found in it. It has no finding of the same code: like `closing-keyword`, `adp list` doesn't report it. Failures are ordered after the `design.md` failures, by path.

### 2.2 The issue's text in `adp implement` and `adp quickfix`

- **`adp implement <N>`** gives the issue's current `title` and `body` (empty for none) whenever the input is taken: a slice ticket, a quickfix ticket, or an issue outside ADP. They are null when it isn't taken, and absent in an apply run.
- **`adp quickfix <N>`** gives them whenever `<N>` is given and taken: an issue outside ADP that it adopts, or a quickfix ticket that is already the ticket. They are null with no `<N>` and when it isn't taken, and absent in an apply run.
- Both are as `adp spec <N>`'s `title` and `body` (#54's spec §2.4), and the JSON reference describes them.
- **The skills read the issue there.** `adp-implement` reads a quickfix ticket's or an issue outside ADP's title and body from its write plan. `adp-quickfix`'s eligibility check reads an existing issue's from its write plan. No skill or reference runs `gh issue view`, or any other `gh` command that reads an issue.

### 2.3 `adp-bundle` and cited codes

- **The build fails** when a SKILL.md or a shared reference cites, as a code, a value that the CLI never gives as a code: a finding's, report's, warning's, stop's, error's, refusal reason's or check failure's code. The message names the file, the line and the code.
- **It passes** for every other text, including the skills' own names, flag names and example slugs.
- The skills' lists of codes stay. They carry routing, such as `design-merged` being how a merged design is amended, and the build now keeps them true.

### 2.4 The two redundancies

- **`adr.md`'s step on superseded ADRs** reads the ADRs from the listing the procedure's reading step has already given, at the same `commit`, rather than running `adp list --adrs` again.
- **`cli.md`'s rule on where to run `adp`** says that every command reads the default branch from GitHub and runs inside a clone, except `adp check`, which needs none.

### 2.5 adp.md

adp.md §7, Packaging, the `adp check` bullet:

- adds the ADR failures to what `adp check` fails: a PR that adds an ADR whose name doesn't fit the ticket the PR names, or whose slug clashes with another ADR named for that ticket, and a PR that adds or changes an ADR whose frontmatter doesn't parse, or whose `superseded_by` names no ADR;
- says it's a second mechanism added before real use asked for it, and why: an ADR is frozen once it merges, so a mistake in one can't be corrected afterward without editing the record.

adp.md §8's Review guide doesn't change: the reviewer still checks the ADR's scope and decision, and looks for superseded ADRs that `adr` missed.

### 2.6 Out of scope

- **Checking that an accepted ADR's text changes only in its frontmatter.** It needs each file's base version. Add it if real use shows accepted ADRs being edited.
- **ADR findings in `adp list`.** An ADR with no status stays no finding.
- **Checking an ADR's sections against the template,** or whether its decision passes the ADR tests. Those stay with the reviewer.
- **Checking that a superseded ADR names the ADR that supersedes it back,** or that a PR naming a superseding ADR edits the one it supersedes.
- **Other mechanics the review considered:** a CLI command for choosing the branch (`references/branches.md`), and closing a chain of merged slices in one `closeout` run. Both are left as they are.

### 2.7 Left to `design.md`

How `adp check` reads the ADRs at the PR's head without a clone, the problems' exact messages, and the test seams; how `adp-bundle` recognizes a cited code and gets the CLI's codes; and whether the Principle 1 exception in §1 Constraints passes the ADR tests, and if so its ADR.

## 3. Scenarios

As in #1's spec §3: **CLI** rows are automated tests named by their ids, run offline against fixtures. **Build** rows are automated tests of `adp-bundle`. **Skill** rows are checked by review (§4). **Base state:** #1's spec §3's, with these ADRs on `main`: `docs/adr/10-use-go.md` (`ADR-10-use-go`, accepted), `libs/x/docs/adr/10-cache.md` (`ADR-10-cache`, accepted) and `docs/adr/0001-old.md` (pre-ADP, no frontmatter). "Valid frontmatter" means `status: accepted` and `superseded_by: null`.

### 3.1 `adp check` and ADRs

| Id | Given | Run | Expect |
|---|---|---|---|
| X15 | `ADP-Ticket: #10`; adds `docs/adr/10-pay-flow.md` with valid frontmatter | `adp check` | Pass |
| X16 | As X15, but the file is `docs/adr/11-pay-flow.md`, or `docs/adr/pay-flow.md` | `adp check` | Fail: `adr-invalid` for the file, naming the number the PR names |
| X17 | As X15, but the file is `libs/y/docs/adr/10-cache.md` | `adp check` | Fail: `adr-invalid`, the slug clashes with `ADR-10-cache` |
| X18 | As X15, and also adds `libs/y/docs/adr/10-pay-flow.md` | `adp check` | Fail: `adr-invalid` for each file |
| X19 | As X15, but the frontmatter is missing, doesn't parse, or has `status: superseded` or `status: proposed` | `adp check` | Fail: `adr-invalid` |
| X20 | `ADP-Ticket: none`; adds `docs/adr/10-pay-flow.md`, valid | `adp check` | Fail: `adr-invalid`, the PR names no ticket |
| X21 | No `ADP-Ticket:` line; adds `docs/adr/11-anything.md` with no frontmatter | `adp check` | Pass |
| X22 | `ADP-Ticket: #10`; adds `docs/adr/10-pay-flow.md`, valid; changes `docs/adr/10-use-go.md` to `status: superseded`, `superseded_by: ADR-10-pay-flow` | `adp check` | Pass |
| X23 | As X22, but `superseded_by: ADR-10-pay-flw` | `adp check` | Fail: `adr-invalid` for `docs/adr/10-use-go.md`, naming the ADR that doesn't exist |
| X24 | `ADP-Ticket: #20`; changes `docs/adr/0001-old.md`'s text, adding no frontmatter | `adp check` | Pass |
| X25 | `ADP-Ticket: #20`; adds frontmatter to `docs/adr/0001-old.md`: `status: superseded`, `superseded_by: ADR-10-use-go` | `adp check` | Pass |
| X26 | `ADP-Ticket: #20`; changes `docs/adr/10-use-go.md`'s frontmatter so it doesn't parse | `adp check` | Fail: `adr-invalid` |
| X27 | `ADP-Ticket: #10`; renames `docs/adr/10-use-go.md` to `libs/x/docs/adr/10-use-go.md`, unchanged | `adp check` | Pass |
| X28 | `ADP-Ticket: #10`; deletes `docs/adr/10-use-go.md`; adds `docs/adr/README.md` and `docs/notes/10-x.md` | `adp check` | Pass |
| X29 | `ADP-Ticket: #10`; as X5 and X16 together | `adp check` | Fail: the `design-invalid` failure, then the `adr-invalid` one |

### 3.2 The issue's text

| Id | Given | Run | Expect |
|---|---|---|---|
| I14 | Base | `adp implement 11`, `adp implement 20` and `adp implement 30` | Each gives the issue's `title` and `body` |
| I15 | `#20` is closed | `adp implement 20` | `title` and `body` null, with the report |
| Q12 | Base | `adp quickfix 30` and `adp quickfix 20` | Each gives the issue's `title` and `body` |
| Q13 | Base | `adp quickfix` | `title` and `body` null |
| Q14 | Base | `adp quickfix 10` | `title` and `body` null, with the report |

### 3.3 The build

| Id | Given | Run | Expect |
|---|---|---|---|
| B8 | The source tree | The build | Succeeds; every code the skills and references cite is one the CLI gives |
| B9 | A SKILL.md cites a report code the CLI doesn't give, such as `spec-mergd` | The build | Fails, naming the file, the line and the code |
| B10 | A reference cites a refusal reason or error code the CLI doesn't give | The build | Fails, as B9 |

### 3.4 Skill decisions

| Id | Given | Skill | Expect |
|---|---|---|---|
| SK57 | A quickfix ticket, or an issue outside ADP | `adp-implement` | Reads the title and body from the write plan; runs no `gh issue view` |
| SK58 | An existing issue | `adp-quickfix` | Its eligibility check reads the title and body from the write plan; runs no `gh issue view` |
| SK59 | Any skill | Its SKILL.md and the shared references | No `gh` command that reads an issue |
| SK60 | `adp-adr`, `adp-design` or `adp-quickfix --adr` | `references/adr.md` | Finds superseded ADRs from the listing its reading step gave, with no second `adp list --adrs` |

## 4. Acceptance criteria

1. Every CLI and build row in §3 is an automated test, named by its id, that passes on Linux and macOS without network access.
2. Every skill row in §3.4 has been reviewed against this spec, the skills and the CLI's output.
3. The build produces the nine skills, and Claude Code loads them from this repository's gitignored `.claude/skills/`.
4. adp.md §7 says what §2.5 says, and the JSON reference describes the new fields and the `adr-invalid` failure.
