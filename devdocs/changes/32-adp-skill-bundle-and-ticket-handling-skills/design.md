# Design: ADP skill bundle and ticket-handling skills

Change ticket: #32. This design covers *how* the skill bundle, the five skills and the CLI's write commands do what `spec.md` specifies. Rules come from `tools/adp/docs/adp.md`, and exact behavior from `spec.md` and from change #1's spec and design (`tools/adp/docs/changes/1-adp-cli-read-only-status-queries/`, here called *#1's spec* and *#1's design*), which this document extends rather than restates. Terms are defined in `tools/adp/docs/glossary.md`.

## Design

### Layout

The change adds to `tools/adp/`, which stays one Go module and the bundle's root (#1's design, Language, module and layout):

```text
tools/adp/
  bundle.go             package adp: embeds skills/, references/ and docs/glossary.md
  cmd/
    adp/                the CLI, as before
    adp-bundle/         the bundle build
  internal/
    plan/               write plans and apply checks: pure functions of the facts
    grammar/            adds closing-keyword phrases and spec.md's Acceptance criteria section
    github/             adds the writer (writer.go) beside the reader
    gitsnap/            adds the current branch and its head commit, for `adp pr`
    cli/                adds the write commands and `adp pr`
  skills/
    adp-list/SKILL.md
    adp-quickfix/SKILL.md
    adp-implement/SKILL.md
    adp-closeout/SKILL.md
    adp-abandon/SKILL.md
  references/
    adp-json/           the JSON reference document: common.yaml and one file per command
    cli.md              read by every skill
    writes.md           read by the four writing skills
    pull-requests.md    read by every skill that opens a PR
```

Outside `tools/adp/`, the change adds two files at the repository root, which Location independence (#1's design) now lists beside the three workflows: `.github/pull_request_template.md` (spec §2.10), and one line in `.gitignore`, `/.claude/skills/adp-*/`, for dogfooding. A repository that adopts ADP gets the template from the setup checklist (adp.md §8), and the ignore line exists only where ADP is developed.

### The bundle build

The build is a second program in the module: `go run ./cmd/adp-bundle --out <dir>`, run in `tools/adp`. It needs nothing but Go, so it runs the same on Linux and macOS, and its tests are ordinary `go test` tests in `adp-test.yml`.

- **Source.** The root package `adp` embeds `skills/`, `references/` and `docs/glossary.md` with `//go:embed` in `bundle.go`, as `version.go` embeds `VERSION`, so the build reads one consistent source whatever directory it runs from. The CLI doesn't use the embedded tree.
- **Output.** `--out` is required. For each `skills/<name>/`, the build writes `<out>/<name>/`: the skill's own files, plus `references/`, which holds every file in the shared `references/` and the glossary as `references/glossary.md`. A file in a skill's own directory with the same path as a shared one is a build error. Copying, not shared paths, is ADR-32-copy-references-into-each-skill.
- **Version.** The build replaces every `{{adp-version}}` in a SKILL.md with `VERSION`'s value, and sets the frontmatter's `metadata.adp-version` to it. The Agent Skills spec offers `metadata` for this, so tools can read it, and the placeholder puts the version in the body, so the model sees it whether or not a harness shows it the frontmatter. Any other `{{…}}` left in a built SKILL.md is a build error.
- **Writes only its own skills.** Each skill is built in a temporary directory inside `--out` and renamed over `<out>/<name>/`. The build never touches any other entry in `--out`, so it can target a directory that holds other skills. It lists what it wrote, with the version.
- **Checks before writing.** Each source SKILL.md must pass the validator (Test seams, Bundle seam). A failure writes nothing.

### Skills and references

Each SKILL.md has the Agent Skills spec's required frontmatter, `name` equal to its directory and a `description` saying when to use it, and nothing harness-specific: no `allowed-tools`, no harness names (B3). The body is the skill's own flow, as spec §2.2 gives it, and points to `references/` for anything shared. Every skill's first step is the version check, with its `{{adp-version}}`.

| File | Read by | Holds |
|---|---|---|
| `cli.md` | Every skill | **Version:** run `adp --version` before any other CLI call; on a mismatch, or no `adp`, stop with #1's spec §2.2 hint to install the matching CLI. **Calling the CLI:** always `--json`; read `adp-json/common.yaml` and the file of each command the skill runs, never the whole directory; consult `glossary.md` for a term it can't interpret; decide only from the JSON. **Errors:** the envelope's `error`, and what to do for each `code`. **Reporting:** how to present a finding with its hint, a warning with its question, and a report with its next step, in the CLI's words. |
| `writes.md` | `adp-quickfix`, `adp-implement`, `adp-closeout`, `adp-abandon` | Write plan, confirm, apply (spec §2.3): show the write plan's writes, warnings, reports, stops and findings; ask for confirmation; map what was confirmed to the apply flags; on `write-plan-changed`, say which writes no longer hold and why, and start over from the write plan; on `write-failed`, say what was and wasn't made, and that a new write plan shows what's left. |
| `pull-requests.md` | `adp-implement` (later `spec`, `design`, `adr`) | Opening a PR only through `adp pr`, after pushing the branch; which ticket a PR names (adp.md §5 PRs); closing-keyword phrases and how to reword one; on `pr-refused`, fix each reason and retry, never open the PR another way (SK35). |
| `adp-json/` | Every skill, `common.yaml` and its commands' files | The JSON reference document, split by command (below). |
| `glossary.md` | Every skill | `tools/adp/docs/glossary.md`, copied by the build. |

**Bodies the CLI needs from a skill** go through stdin: `--body-file -` reads the body from standard input, so no skill writes a temporary file (`adp quickfix --apply --create`, `adp pr`).

**Each skill's flow** is spec §2.2's. Two details the spec leaves to the skill text:

- **`adp-implement`** reads the spec, design and slice with `git show <commit>:<path>`, using the commit its write plan gives, never the working tree (spec §2.2, step 2). Its evidence gives the paths.
- **`adp-closeout`** shows the closing comment from the write plan with the acceptance criteria, so the human sees what will be posted.

### Write commands

Each write command follows #1's design's three steps, with a plan step in place of the report:

1. **Read.** The command reads its target's facts, as `adp list <N>` does (#1's spec §2.4), through `Source`. Two facts are new: each issue's assignees' logins, and the viewer's login (`viewer { login }`). `adp closeout` also reads the change's `spec.md`, for its acceptance criteria.
2. **Plan.** `internal/plan` works out a `WritePlan` from `model.Facts` alone, as pure functions, one per command: `plan.Quickfix`, `plan.Implement`, `plan.Closeout` and `plan.Abandon`. They use `rules` for kinds, statuses and findings, and add nothing to them. A `WritePlan` holds the target's kind and status, the default branch's commit, and typed values: `Write` (create, label, assign or close, each with its issue, label or close reason, its evidence and, for a change ticket's close, the closing comment's text), `Warning`, `Report` and `Stop`, plus the findings.
3. **Write.** Without `--apply`, `cli` renders the write plan as text or JSON and exits 0. With `--apply`, it applies (below).

**Apply.** `cli` parses the apply flags into the *named* writes, reads the facts again, and works the write plan out again. A per-command check, `plan.Check<Command>(p WritePlan, named []Write) []Refusal`, compares them by operation and issue, never by evidence:

| Command | Holds when |
|---|---|
| `adp quickfix --create` | Always (spec §2.4) |
| `adp quickfix --adopt`, `adp implement`, `adp abandon` | The named writes are exactly the new write plan's |
| `adp closeout` | Each `--close` ticket has a close in the new write plan; with `--close-change`, the change would be Ready to close once the named tickets close |

"Would be Ready to close once these close" is worked out by copying the facts, marking the named tickets closed as *completed*, and running `rules`' change status on the copy. The same function decides whether `plan.Closeout`'s own write plan closes the change, so there is one definition of Ready to close. The closing comment is rendered from the same copy, so it describes the change as it will be.

Any refusal: nothing is written, and the error is `write-plan-changed`, listing each named write that doesn't hold and why ("#11 is now In progress: open PR #40"), or each write named that the command doesn't make. Otherwise the writes go to the `Writer` (below) one at a time, in a fixed order: creates, labels, then assignments, then closes of slice and quickfix tickets in ascending number, then the change ticket. Labeling before assigning means a failure between them leaves a labeled, unassigned ticket, which `adp implement` plans again. The first failed write stops the run with `write-failed`, listing the writes made and not made. No write is retried. The reasons for naming writes and planning again, rather than storing a write plan, are ADR-32-apply-re-plans-named-writes.

**Flags.** As spec §2.4 gives them, through cobra. `--close` is an int slice, so `--close 11,12` and `--close 11 --close 12` are the same. A flag that belongs only with `--apply`, given without it, or `--apply` with no write named, is a usage error (W4).

**Closing comments.** `plan` renders the comment as Markdown, for people (spec §2.4, Closing comments):

```markdown
Closed as *completed* by `adp closeout`.

| Slice | Ticket | Finished |
|---|---|---|
| S1: Walking skeleton … | #11 | completed |
| S2: Declined cards show an error | #12 | not planned |
| S3: Cash payments | — | dropped |

ADRs: ADR-10-a
```

Its text isn't a contract and isn't in the JSON reference beyond being a string; CL5 and AB8 check its rows. The comment is in the write plan, so the human confirms it with the close.

**Hints and warnings.** Every hint a write plan gives, adp.md §5's and the spec's *new* ones (`already-adp-ticket`, `closed-stays-closed`, `nothing-to-close`, `nothing-delivered`), and every warning (`assigned-to-other`, `open-pr`, `unblocks-dependents`, `spec-may-overpromise`), has a stable code. They are Go tables in `plan`, as the finding catalogue is in `rules`, and a catalogue test compares them with the JSON reference.

### The GitHub writer

`model.Writer` is a second interface beside `Source`, with one method per ADP write, taking issue numbers and ADP's terms, not GitHub's ids:

```go
type Writer interface {
    CreateIssue(ctx context.Context, repo Repo, title, body, label string) (int, error)
    AddLabel(ctx context.Context, repo Repo, issue int, label string) error
    Assign(ctx context.Context, repo Repo, issue int) error // the viewer
    Close(ctx context.Context, repo Repo, issue int, reason CloseReason) error
    Comment(ctx context.Context, repo Repo, issue int, body string) error
    CreatePR(ctx context.Context, repo Repo, pr NewPR) (PRRef, error)
}
```

`cli.Run(ctx, args, env, Source, Writer)` takes both, and only an apply run or `adp pr` calls the `Writer`. Keeping the commands in ADP's terms is what lets another tracker be a new backend later (ADR-32-writes-in-the-cli).

The real `Writer`, in `internal/github/writer.go`, sends GraphQL mutations through the same go-gh client as the reader, with the same host, login and tokens (#1's design, The GitHub reader):

| Write | Request |
|---|---|
| Create a quickfix ticket | `createIssue(repositoryId, title, body, labelIds)`, one request, returning its number |
| Add a label | `addLabelsToLabelable(labelableId, labelIds)` |
| Assign the current user | `addAssigneesToAssignable(assignableId, assigneeIds: [viewer.id])` |
| Close | `closeIssue(issueId, stateReason: COMPLETED or NOT_PLANNED)` |
| Closing comment | `addComment(subjectId, body)`, **after** the close |
| Open a PR | `createPullRequest(repositoryId, baseRefName, headRefName, title, body, draft)` |

- **Ids.** The writer looks up the node ids it needs, those of the repository, the issues, a label (`repository { label(name:) }`) and the viewer, in one query before its first mutation. A missing ADP label is an error naming it, with the hint to create it (adp.md §8, setup checklist).
- **Close, then comment.** The closing comment is for people, and no skill reads it, while the close and its reason are what ADP reads. So the close goes first. If the comment then fails, the ticket is correctly closed, and `write-failed` carries the comment's text for a person to post. Commenting first would leave an open ticket saying it was closed, and a re-run would post the comment twice.
- **Errors.** As the reader's: no retries, and an error names what failed. A `FORBIDDEN` error, or HTTP 403, is "GitHub refused the write" (W2). A rate limit is a failed write like any other, and re-running finishes the rest.

### `adp pr`

`adp pr` (spec §2.5) reads before it writes, and refuses with every reason found, not just the first:

- **Branch.** `gitsnap` gives the current branch (`git symbolic-ref --short HEAD`; a detached head is refused) and its head commit (`git rev-parse HEAD`). `Source.BranchHead` reads the branch's head on GitHub with `repository { ref(qualifiedName: "refs/heads/<branch>") { target { oid } } }`. A missing ref, or a different commit, is refused with the hint to push. GitHub's own view is used, not a remote-tracking ref, which can be stale, and not `git ls-remote`, which would need git credentials as well as the `gh` login. The head branch is in the repository `gh` resolves. Forks aren't supported.
- **Ticket.** `--ticket <N>` is read through `Source.Issues` and `rules`' kinds: not an issue, closed, or outside ADP is refused with the matching finding's code (spec §2.5).
- **Text.** The title and the body are checked for closing-keyword phrases (below), and the body for a line starting with `ADP-Ticket:`.
- **Description.** `## Metadata`, the `ADP-Ticket:` line, a blank line, `## Description`, a blank line, then the body. It renders exactly as the template does, without the template's HTML comment, which only guides people editing it.

The error object for a refusal is `pr-refused`, with a `reasons` list, each a code (`closing-keyword`, `adp-ticket-line`, `pr-names-non-issue`, `pr-names-closed`, `pr-names-outside-adp`, `default-branch`, `not-pushed`, `detached-head`) and its detail.

### Closing-keyword phrases and `adp check`

`grammar.ClosingPhrases(text string) []Phrase` returns each phrase with its text and line number (spec §2.6). It scans the text as plain text, with no Markdown parsing. At each keyword match, case-insensitive, it checks that the rune before and the rune after aren't a letter, digit or `_`. It then takes an optional `:`, a run of spaces, tabs, newlines, `` ` ``, `*` or `_`, and an issue reference: `#N`, `owner/repo#N`, or `http(s)://<host>/<owner>/<repo>/issues/<N>`. The whole-word rule comes first, so `fix_#10` isn't a phrase, but `fix _#10` is. Table tests in `internal/grammar` carry the KW rows and the matcher's edges.

`adp check` reads the PR's title, which `model.PR` gains, and, when the description has any line starting with `ADP-Ticket:`, adds a failure per phrase: in the title, or on the description's line N (X10–X14). The `adp-check` workflow needs no change: it builds `adp check` from the default branch, so the new check applies to every PR once S3 merges.

### The JSON reference document

The JSON reference document is the directory `references/adp-json/`, maintained as separate files in the source, which the build copies like any other reference. A skill reads only what it needs, and each slice edits only its command's file.

```text
references/adp-json/
  common.yaml      envelope; error object and its codes; shapes; findings, hints and warnings
  list.yaml        adp list, every form
  check.yaml       adp check
  quickfix.yaml    adp quickfix: write plan and apply result
  implement.yaml
  closeout.yaml
  abandon.yaml
  pr.yaml          adp pr
```

- **Shapes.** A value that appears in several commands' output, a status, slice, finding or ADR now, and a write, warning or report from S2, is written once under `common.yaml`'s `shapes`, and a field refers to it by name with `shape: "<name>"`. That replaces the YAML aliases `adp-json.yaml` uses, which can't cross files. A skill already has `common.yaml` in hand, so the reference costs no extra read.
- **One home per entry.** Each command file holds only `commands` entries for its own command's forms. The header comment that explains the format is in `common.yaml`.
- **The CLI's `--json` help** names the directory.

Change #1's spec and design name `adp-json.yaml`; #32's spec governs where they differ. S1 splits the existing file, so no slice adds to it first.

The write-command files hold each command's write plan and apply result, `pr.yaml` holds `adp pr`'s output, and `common.yaml` gains the `hints` and `warnings` catalogues beside `findings` and the error object's `code` with each code's fields (spec §2.9). A write plan's result, in outline:

```json
{"target": {"number": 10, "kind": "change", "status": "in-progress"},
 "commit": "<oid>",
 "writes": [{"write": "close", "issue": 11, "reason": "completed",
             "evidence": {"merged_prs": [40]}}],
 "warnings": [], "reports": [{"issue": 12, "status": "in-progress", "hint": "…"}],
 "stops": [], "findings": []}
```

The field-by-field shapes are written in S2 and grown by each slice that adds a command. Each slice reviews its skill rows against the document as it adds them, so a fact a skill decides from is in the JSON from the start.

### Dogfooding

In this repository:

```bash
cd tools/adp
go install ./cmd/adp                            # adp on PATH, at VERSION
go run ./cmd/adp-bundle --out ../../.claude/skills
```

Claude Code loads the skills from `.claude/skills/`, whose `adp-*` directories are gitignored. `VERSION` stays `0.1.0` through this change. Release and installation (#3) decide when it changes.

## Test seams

Change #1's three seams, extended, and one new seam for the bundle.

### Scenario seam

Spec §3's CLI rows run offline through `cli.Run`, as in #1's design, with a fake `Writer` beside the fake `Source`:

- **The fake writer records** each call in order, with its arguments. A row's expected writes are compared with that list, so "nothing written" and the order of writes are both checked.
- **It applies each write to the fake's facts:** a close sets the state and reason, a label is added. A row can then run the write plan again, as W3 does.
- **It can fail the nth call** with a given error (W2's shape offline, W3).
- **Changes between plan and apply.** Rows such as Q10, I12, CL7 and AB11 build the write plan's state, change the fixture, then run the apply.
- **JSON.** The field and catalogue tests read every file in `references/adp-json/` as one document: each is decoded strictly, a command form defined in two files or outside its command's file fails, and every `shape` reference must resolve. Every output is then checked field by field, as before (W6), every documented field must appear in some row, and the `hints` and `warnings` catalogues are compared with `plan`'s tables.
- **`adp pr`** rows use a fake for the git facts too: `Source` gains the current branch and head, and the real implementation is `gitsnap`'s.

### Bundle seam

Tests in `cmd/adp-bundle` build the embedded source into a temporary directory:

- **B1:** one directory per skill, each with SKILL.md and `references/` holding every shared file and `glossary.md`, byte for byte.
- **B2:** a validator in Go of the Agent Skills spec's rules, run on every source and built SKILL.md. `name` is 1–64 lowercase letters, digits and single hyphens, with none leading or trailing, and equal to its directory. `description` is 1–1024 characters. Only the spec's frontmatter fields appear, and `metadata` values are strings. Every relative link in SKILL.md resolves inside the skill. The reference validator, `skills-ref`, is run once by hand in S1 as a cross-check, and isn't a CI dependency.
- **B3:** no harness names in the source tree or the output, from a fixed list (Claude Code, Codex, Cursor, Pi, and others).
- **The version:** each built SKILL.md has `VERSION`'s value in its body and `metadata.adp-version`, and no placeholder left.
- **Only its own skills:** a file and a non-`adp-` directory in `--out` before the build are untouched after it.
- **B4** is checked by hand in S1: `git status` after a dogfooding build. B5 is a skill row, checked by hand with a CLI built at another version.

### Git seam

`gitsnap`'s new reads, the current branch and its head, get the same before-and-after read-only checks as #1's (W5's local half), and a detached head.

### GitHub seam

- **The contract suite** adds a test for each behavior in spec §2.11, each in the slice that first relies on it. Each test makes its writes **through the CLI's own `Writer`** where the CLI makes that write, and reads them back through the reader, so the mutations and GitHub's behavior are tested together. The auto-close tests (§2.11's last two) merge PRs in the scratch repository, with one squash merge, and check each issue's state afterwards.
- **The live tests** add W1 (every write command without `--apply`, with the read-only workflow token), W2 (an `adp implement` apply run on an open issue of this repository, naming its write plan's writes, which GitHub refuses, with nothing written), and W5 for every new command, with E7's before-and-after checks.

### Acceptance criteria

| Spec §4 | Met by |
|---|---|
| 1. Every CLI row an automated test, offline, on Linux and macOS | The scenario, bundle and git seams; each slice adds its rows, run by `adp-test.yml` |
| 2. W1 and W2 live with a read-only token | The live tests, run by `adp-live.yml` (S7) |
| 3. The JSON reference covers the write commands, `adp pr` and the error codes; a reviewer confirms a skill could be written from it | Field and catalogue tests in each slice; the reviewer's check in S7 |
| 4. The contract suite covers §2.11 and #1's §2.11, and passes | Tests added in S2–S5, a full run in S7 |
| 5. The build produces the five skills, which pass §3.8; Claude Code loads them | The bundle seam; loaded from `.claude/skills/` in S1 and, all five, in S7 |
| 6. `adp-check` fails a PR with a phrase, and passes it reworded | A test PR in this repository after S3 merges |
| 7. The PR template is in this repository | S3 |
| 8. Real use here: #5, #32's later slices, #32 itself | S4 onward builds with `adp-implement`, S5 onward closes with `adp-closeout`; #5 in S7; #32 closed after S7 |
| 9. Real use in the scratch repository: `adp-abandon` | S6 |
| 10. Every skill row reviewed | Each skill's slice reviews its rows; the whole set in S7 |

## Slices

Each slice adds its commands' `--json` output and their files in `references/adp-json/`, its scenario rows, each tested under its id, and its skill, with its skill rows reviewed against adp.md, the spec and the JSON reference. A GitHub behavior gets its contract test in the slice that first relies on it. A slice's Acceptance names only rows it can fully pass.

### S1: Walking skeleton: the bundle builds and `adp-list` runs in Claude Code

- **Delivers:** `cmd/adp-bundle` and `bundle.go`, building the embedded source with its version and copied references; the validator; `references/adp-json.yaml` split into `references/adp-json/` (`common.yaml`, `list.yaml`, `check.yaml`), with the shared shapes moved to `common.yaml`, and the field and catalogue tests reading the directory; `references/cli.md`; the `adp-list` skill; the `.gitignore` line. In this repository, `adp-list` loads from `.claude/skills/` and reports #32 through the CLI.
- **Acceptance:** #1's scenario rows pass unchanged against the split reference; B2–B4 pass, and B1 passes for `adp-list` (the other skills arrive in later slices); the version, placeholder and only-its-own-skills tests pass; `skills-ref` accepts the built `adp-list`; B5 checked by hand with a CLI built at another version; Claude Code loads `adp-list` and it reports #32's status.
- **Blocked by:** none

### S2: `adp quickfix` and `adp-quickfix` create or adopt a quickfix ticket

- **Delivers:** `model.Writer`, its GraphQL implementation with id lookup, and the fake writer; `internal/plan` with the apply check and the `write-plan-changed` and `write-failed` errors; the write-plan, apply-result, hint and warning entries in the JSON reference; `adp quickfix`, `--adr` included; `references/writes.md`; the `adp-quickfix` skill, refusing `--adr`. Contract tests for creating an issue with a label in one request, and for adding a label keeping the others (spec §2.11, the first behavior and the label half of the second).
- **Acceptance:** rows Q1–Q11 pass, with their JSON validated (W6); the new contract tests pass; SK29 without `--adr`, and SK36, are reviewed.
- **Blocked by:** S1

### S3: `adp pr` opens PRs, and `adp check` fails closing-keyword phrases

- **Delivers:** `grammar.ClosingPhrases`; `adp check`'s new failure, with PR titles read; `adp pr`, with `gitsnap`'s branch reads, `Source.BranchHead` and `Writer.CreatePR`, and `pr-refused`; `references/pull-requests.md`; `.github/pull_request_template.md`. Contract tests for creating a PR, and for a closing-keyword phrase closing an issue from a merged PR's description, from a squash-merged PR's title, and from prose (spec §2.11, the last three behaviors).
- **Acceptance:** rows KW1–KW6, X10–X14 and PR1–PR7 pass, with their JSON validated; the git seam's checks pass for the branch reads; the new contract tests pass; the template is in the repository (spec §4, criterion 7); once merged, a test PR in this repository with an `ADP-Ticket:` line and a phrase fails `adp-check`, and passes once reworded (criterion 6).
- **Blocked by:** S1

### S4: `adp implement` and `adp-implement` start work on a ticket

- **Delivers:** issues' assignees and the viewer's login in the facts; `Writer.Assign`; `adp implement`; the `adp-implement` skill. Contract tests for adding an assignee keeping the others, and for the viewer's login being the one an assignment adds (spec §2.11, the assignee half of the second behavior and the fourth). From here on, this change's slices are built with `adp-implement`.
- **Acceptance:** rows I1–I13 pass, with their JSON validated; the new contract tests pass; SK12–SK15, SK30–SK32 and SK35 are reviewed.
- **Blocked by:** S2, S3

### S5: `adp closeout` and `adp-closeout` close finished tickets and changes

- **Delivers:** `Writer.Close` and `Writer.Comment`; the Acceptance criteria section reader; "would be Ready to close" on copied facts; closing comments; `adp closeout`; the `adp-closeout` skill. Contract tests for closing as *completed* and *not planned*, and for posting a closing comment (spec §2.11, the third behavior). From here on, this change's slice tickets are closed with `adp-closeout`.
- **Acceptance:** rows CL1–CL17, W3 and W4 pass, with their JSON validated; the new contract tests pass; SK16–SK20, SK33 and SK34 are reviewed.
- **Blocked by:** S2

### S6: `adp abandon` and `adp-abandon` close work that won't be finished

- **Delivers:** `adp abandon`, with its stops and its findings that don't stop it; the `adp-abandon` skill.
- **Acceptance:** rows AB1–AB11 pass, with their JSON validated; SK21–SK26 are reviewed; in the scratch repository, one `adp-abandon` session abandons a slice ticket of a change set up by hand while the change continues, then the whole change (spec §4, criterion 9).
- **Blocked by:** S5

### S7: Live acceptance and real use of the skills on #5

- **Delivers:** the live tests for W1, W2 and W5; a full contract-suite run; the bundle with all five skills loaded in Claude Code; the review of the JSON reference and of every skill row; #5 taken through `adp-quickfix`, `adp-implement` and `adp-closeout`, with `adp-list` reporting #5 and #32 along the way.
- **Acceptance:** spec §4's criteria 2, 4, 5, 8 (apart from closing #32, which follows this slice) and 10 are met, B1 passes in full, and a reviewer confirms a skill could be written from `references/adp-json/` and the glossary alone (criterion 3).
- **Blocked by:** S4, S6
