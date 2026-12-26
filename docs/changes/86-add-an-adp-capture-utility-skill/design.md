# Design: Add an adp-capture utility skill

Change ticket: #86. This design covers *how* `adp capture`, the shared body shape and the `adp-capture` skill are built, as `spec.md` specifies. It extends the designs of changes #32, #54, #94 and #123 (`tools/adp/docs/changes/`), here called *#32's*, *#54's*, *#94's* and *#123's design*, rather than restating them. Terms are defined in `tools/adp/docs/glossary.md`.

The change has no ADR. Every GitHub write goes through the CLI, as ADR-32-writes-in-the-cli already decides. None of the decisions below is hard to reverse: the body shape is one shared reference, and the template check is one function.

## Design

### `adp capture`

A new command, `newCapture(src, w, asJSON)` in `internal/cli/capture.go`, is added to the root alongside `adp quickfix`, which it follows.

**Usage.** `adp capture [--apply --create --title <title> --body-file <file>]`. It takes no arguments: `adp capture 30` is a usage error, "adp capture takes no issue number", with exit status 1 (CP8). Without `--apply`, `--create`, `--title` and `--body-file` are usage errors, as they are for `adp quickfix`. `--apply` needs `--create`, and `--create` needs a non-blank `--title` and a `--body-file`. `-` reads the body from standard input, through `readBody`.

**What it reads.** `src.RequireClone`, `src.Repo`, and `src.Tree` for the default branch's head commit, into `model.Facts{Repo, Paths}`. It reads no issue. Every read works with a token that can only read (CP9, as #32's spec W1).

**The write plan.** `plan.Capture(f *model.Facts) WritePlan` gives:

- `Commit`: `f.Repo.HeadOID`.
- `Writes`: one `Write{Op: OpCreate}`, with no label and no parent.
- `Warnings`: one `issue-templates` warning when `plan.IssueTemplates(f.Paths)` isn't empty. Its message is `the default branch has issue templates: <path>, <path>`, in path order. Its hint is in the `Warnings` catalogue:

    > Issues created this way don't use the project's issue templates: not their body, labels, assignees or type. To use a template, file the issue by hand with the text from `capture --text`.

    The warning's `assignees` and `prs` are empty. The template paths are in its message, so the warning shape doesn't change.
- `Reports` and `Findings`: always empty. `Target`: nil.

**Where GitHub offers a template.** `plan.IssueTemplates(paths []string) []string` gives each path that is one of these, compared without case:

- a file directly in `.github/ISSUE_TEMPLATE/` whose extension is `.md`, `.yml` or `.yaml`, except `config.yml` and `config.yaml`. These are Markdown templates and issue forms. A file in a subdirectory isn't offered.
- `issue_template.md` at the root, in `docs/` or in `.github/`: GitHub's older single template.

A `config.yml` alone gives no warning (CP4). The paths come from the default branch's head commit only, so a template in the working tree or on another branch gives none (CP5). Organization-level templates aren't read (spec §2.4).

**The apply run.** `--apply --create --title T --body-file F` works the write plan out again, then checks the named write with `plan.CheckCapture`. A create always holds, as in `plan.CheckQuickfix`, so the apply run never refuses (CP7). It makes the write through `plan.Apply`, which calls `Writer.CreateIssue` with an empty `Label` and no `Parent`. The writer already creates an issue with no label in one request. A failed write gives `write-failed`, as for every write command.

**Output.** `Write.String` for a create with no label and no slice reads `create an issue with no label`, or `create #<n>, with no label` once it's made. `writeJSONValue` already leaves out `label` when there's none.

- **The write plan's JSON** is `planJSON`'s, with `warnings` from `warningsJSON`: `target`, which is null, `commit`, `writes`, `reports`, `findings` and `warnings`.
- **The apply run's JSON** is `madeJSON`'s `made`, plus `url`: the new issue's URL, `https://<host>/<owner>/<name>/issues/<n>`, from the `Repo` the run read. The skill gives it at hand-off (spec §2.1).
- **The text output** is `planText`'s and `madeText`'s, with a `url:` line after an apply run.

`internal/reference/capture.yaml` describes every field, in `quickfix.yaml`'s wording, adjusted for no `<N>`. It says that `reports` and `findings` are always empty, and that `warnings` gives `issue-templates`. In `common.yaml`, the `write.op` description's `create` gains "or, for adp capture, with no label". The command's `Long` help says what it reads and writes, and the root's command list gains `capture`.

The `issue-templates` code reaches `cli.Codes()` through `plan.Warnings`, so a skill can cite it (#123's design).

**adp.md §7 Packaging** gains `adp capture` in its list of write commands, in the PR that ships the command (spec §2.7).

### The shared body shape

A new shared reference, `references/issue-bodies.md`, states the rule once (spec §2.5). The bundle copies it into every skill, as it copies every shared reference (ADR-32-copy-references-into-each-skill). The three skills that draft an issue body follow it:

- `adp-capture`, for every issue it drafts;
- `adp-quickfix`, when it creates a ticket, in place of "a body that describes the work";
- `adp-spec`, when it creates a change ticket, in place of "a short summary of the problem and the outcome".

Its content:

- **Every body** has `## Problem` and `## Outcome`. Together they give the problem and the outcome wanted, with enough context for someone who wasn't in the conversation to act on the issue or adopt it.
- **A body from an observation, an incident or a failure** adds, in this order, `## What happened`, `## Expected`, `## To reproduce` and `## Evidence`, such as an error message, a commit or a PR. When a part isn't known, it says so, such as "Not known yet", rather than leaving the section out. A body from a brainstorm leaves all four out.
- **It stays thin** (adp.md §5, *Tickets are thin*). Each section is a few lines. A change ticket's body is a summary, since its Intent goes in `spec.md`. `adp spec` appends the pointer to the change folder after the body, so the skill writes no pointer.
- **No metadata lines** and no closing-keyword phrases.
- **An example** of each kind: one from a brainstorm, one from a failure.

`adp-quickfix` and `adp-spec` link to it, as [`issue-bodies.md`](../../../references/issue-bodies.md), rather than restating it.

**adp.md §5 Tickets.** The *Recommended change ticket template* bullet becomes one bullet, *Issue bodies*. It says that the issues ADP's skills draft (quickfix tickets, change tickets and captured issues) take one shape, written once in the bundle's `references/issue-bodies.md`, and that slice tickets take the body below. The slice ticket bullet's last sentence, "A quickfix ticket's body is free-form …", is removed. No other place restates the rule (spec §4, criterion 5). The places that state or rely on it today are those two bullets, `adp-quickfix`'s step 3 and `adp-spec`'s step 3.

### The `adp-capture` skill

`skills/adp-capture/SKILL.md`, with no references of its own.

**Description:**

> Writes an issue down for later without starting ADP work on it. It drafts a standalone title and a body in ADP's shared shape from the conversation, such as a brainstorm, an observation or a failure, shows them, and, after the developer confirms, files the issue with no ADP label through the adp CLI. With --text, it gives the draft as text to file by hand instead. Use it when someone wants to file, log, capture or write down an issue, bug, idea or incident for later. To track small work as ADP work now, use adp-quickfix; when a request could be either, it asks.

**Steps:**

1. **Check what's wanted.** If the request could be either, writing it down for later or tracking it as ADP work now, such as "file a bug for this", ask which, before drafting (SK57). If it's small work to start now, suggest `adp-quickfix`, and the developer decides (SK58). If they take it, stop.
2. **Draft.** Draft a title that stands on its own and a body following `issue-bodies.md`, from the conversation and from what the codebase answers. Ask only for what's missing, such as how to reproduce a failure (SK54).
3. **With `--text`:** give the title and body as text, say plainly that nothing was filed, and stop. Run no `adp` command (SK56).
4. **The write plan.** Run `adp capture --json --skill-version <v>`, following [Calling the CLI](../../../references/cli.md#calling-the-cli). On an `error`, follow Errors. On `issue-templates`, name it with its hint and ask whether to continue. If they don't, give the draft as in step 3, and stop (SK55).
5. **Confirm and apply,** following `writes.md`. Show the write, the title and the body, and ask for one confirmation. Then run `adp capture --apply --create --title "<title>" --body-file - --json --skill-version <v>`, with the body on standard input.
6. **Hand off** with the issue's number and `url`. Say that the issue is outside ADP, and that `adp-quickfix <N>` or `adp-spec <N>` starts work on it (SK53).

**`--text`** is passed as the skill's argument, `adp-capture --text`, as `--adr` is passed to `adp-quickfix`. The skill also takes it when the developer asks for the draft as text.

**`adp-quickfix`** gains the other half of the routing. Its description adds: "To write an issue down for later without ADP tracking it, use adp-capture; when a request could be either, it asks." Its step 2 asks the same question as `adp-capture`'s step 1 when a request to file something could be either.

**`references/writes.md`**, in Confirm, names `adp capture` among the commands whose text the skill drafts.

**adp.md §7 Utility** gains a `capture` row: input, the conversation, or `--text`; output, an issue outside ADP in the shared body shape, filed through `adp capture`, or the draft as text; human checkpoint, confirmation before filing.

## Test seams

The seams are the existing ones, as in #123's design: `cli.Run` with the `fake` Source and Writer for CLI rows, offline; `adp-bundle`'s build tests for the build row; and the contract suite for GitHub's own behavior.

- **CP1–CP9:** a scenario table in `internal/cli/capture_test.go`, run by `writeRow` as `quickfix_test.go`'s are. The fake's `Tree` serves the row's paths. For CP5, the template is in neither the default branch's head commit nor the paths the fake serves. CP6 and CP7 check the fake Writer's calls: one create, with the title, the body and no label. CP7 serves a template on the apply run only. CP9 uses the fake's read-only mode, as W1 does.
- **`plan.IssueTemplates`:** a table test in `internal/plan` for the places beyond CP2–CP4: `.yaml`, `issue_template.md` at the root, in `docs/` and in `.github/`, a different case, a subdirectory of `ISSUE_TEMPLATE/`, and `config.yaml`.
- **The contract test:** `internal/contract/capture_contract_test.go` creates an issue through the CLI's own Writer with a title, a body and no label. It reads the issue back through the Reader and `gh`, and checks that the body is exactly the one given, that there are no labels and that the number matches. The scratch repository's default branch must already have issue templates. The README's setup gains step 5: merge `.github/ISSUE_TEMPLATE/` with an issue form whose `labels` names an existing label, a Markdown template, and a `config.yml` with `blank_issues_enabled: false`. `Setup.Problems()` checks for the three files on the default branch, and the suite stops naming step 5 if one is missing. That step is done by hand, once, like steps 1 to 4. It's a gap: the ruleset stops the suite from pushing to the default branch, and the suite never changes the repository's settings. #51 covers it.
- **B8:** `TestB8CaptureBuilt` in `cmd/adp-bundle/build_test.go`, since #123's B8 is `TestB8CitedCodes`. It checks, as #94's B7 does, that the build has `adp-capture` and that every built skill has `references/issue-bodies.md`. `TestB1SkillDirectories`' list gains `adp-capture`.
- **SK53–SK60** are checked by review (spec §4, criterion 8).

## Slices

### S1: adp capture files an issue with no label

- **Delivers:** `adp capture`, with its write plan, the `issue-templates` warning and its hint, `plan.IssueTemplates`, the apply run with `url`, `capture.yaml`, the `write.op` description, the help text, and adp.md §7 Packaging's list; the contract test, with the README's setup step 5 and `Setup.Problems()`'s check. Nothing in the bundle uses it yet.
- **Acceptance:** rows CP1–CP9 and the `IssueTemplates` table test are automated tests, named by their ids, that pass offline on Linux and macOS; the contract test passes against the scratch repository.
- **Blocked by:** none

### S2: Skills draft issue bodies in one shared shape

- **Delivers:** `references/issue-bodies.md`; `adp-quickfix` and `adp-spec` drafting new tickets' bodies by it; and adp.md §5 Tickets' *Issue bodies* bullet, with the free-form sentence removed.
- **Acceptance:** rows SK59 and SK60 have been reviewed against the spec, the skills and adp.md; a grep finds the rule stated only in `issue-bodies.md`; the build passes, every built skill has `references/issue-bodies.md`, and Claude Code loads the skills from `.claude/skills/`.
- **Blocked by:** none

### S3: adp-capture writes an issue down for later

- **Delivers:** `skills/adp-capture/SKILL.md`, with `--text`; `adp-quickfix`'s description and step 2 naming `adp-capture`; `writes.md` naming `adp capture`; adp.md §7's Utility row; and B8.
- **Acceptance:** B8 is an automated test that passes offline on Linux and macOS; rows SK53–SK58 have been reviewed against the spec, the skills and the CLI's output; the build produces the eleven skills, and Claude Code loads them from `.claude/skills/`.
- **Blocked by:** S1, S2
