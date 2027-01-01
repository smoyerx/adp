# Spec: Add an adp-capture utility skill

Change ticket: #86. This spec covers *what* the change delivers. How it's built is in `design.md`. The rules the skills and the CLI apply are in `tools/adp/docs/adp.md`, and this spec points to them rather than restating them. It builds on the specs of changes #32 and #54, `tools/adp/docs/changes/32-adp-skill-bundle-and-ticket-handling-skills/spec.md` and `tools/adp/docs/changes/54-adp-skills-for-specs-designs-adrs-and-tickets/spec.md`, here called *#32's spec* and *#54's spec*. Terms are defined in `tools/adp/docs/glossary.md`.

## 1. Intent

### Problem

A developer often wants an issue written down without starting ADP work on it. Two uses come up most:

- **After a chat or a brainstorm,** to record a problem and the outcome wanted, for whoever takes it up later.
- **For an observation, an incident or a failure,** to record what happened while it's fresh, with the agent's help for convenience.

ADP has no skill for this. `adp-quickfix` and `adp-spec` create ADP tickets, which start work. An agent asked to "file an issue" otherwise calls `gh issue create` from prose. That's the untested, unconfirmed write that ADR-32-writes-in-the-cli exists to prevent, and the issue's shape depends on the run. ADP may adopt such an issue later, through `adp-quickfix <N>` or `adp-spec <N>`, and both start from its body. So a thin issue costs the adopter a rewrite, and an issue whose shape differs from the tickets ADP creates makes the tracker read inconsistently.

The skills that draft ticket bodies today don't agree, either. `adp-spec` drafts "a short summary of the problem and the outcome", `adp-quickfix` "a body that describes the work", and adp.md §5 calls a quickfix ticket's body free-form.

### Proposed outcome

- **A utility skill, `adp-capture`,** that drafts an issue from the conversation, shows it, and, once the developer confirms, files it outside ADP through a new write command, `adp capture`. The issue has no ADP label: adopting it later is what adds one (Principle 9).
- **`adp-capture --text`,** which gives the same draft as text for the developer to file by hand, such as with the project's own issue template.
- **One body shape** for every issue an ADP skill drafts, captured issues, quickfix tickets and change tickets, written once in a shared reference, so an issue adopted later already reads like a ticket ADP created.

### Affected users and systems

- Developers and their agents, who capture issues, and who later adopt them.
- Whoever reads the tracker, who sees one body shape across the issues ADP's skills draft.
- The `adp` CLI, which gains `adp capture`.
- The bundle: the new skill, a new shared reference, and `adp-quickfix` and `adp-spec`, which draft by it.
- adp.md §5 and §7, and the glossary.

### Constraints

- **As #54's spec §1 Constraints:** agents draft and humans decide, nothing ties ADP to this repository, Claude Code only for now, simplicity first, and every test automated where it reasonably can be.
- **Every GitHub write a skill makes goes through the CLI** (ADR-32-writes-in-the-cli), after a human confirms its write plan. `adp capture` is named for ADP's action, as `adp pr` is, not shaped like `gh`.
- **The skill never selects or fills a project's issue template.** None of the reference projects does: Spec Kit's `taskstoissues` and Matt Pocock's skills file in their own shape and ignore the project's templates, and OpenSpec mirrors only its own form. Choosing a template and answering a form's fields is judgment the developer has and the agent doesn't (Principle 2).
- **Skills stay model-invoked.** Misrouting between `adp-capture` and `adp-quickfix` is guarded by their descriptions and by asking, not by making either user-invoked.

### Open questions

None. The interview settled: the name `adp-capture`, over `adp-issue`, `adp-log`, `adp-record`, `adp-backlog`, `adp-file` and a separate `adputil-` prefix (§2.1); a write command over a draft filed by hand (§2.3); ADP's own shape with a warning over following the project's templates (§2.4); `--text` (§2.2); and one shared body shape across the drafting skills, in this change (§2.5). What's left to the design is in §2.9.

## 2. Specification

### 2.1 The skill

`adp-capture` is a utility skill, listed with `list` in adp.md §7's Utility table. It changes no ADP state: the issue it files is outside ADP (Issue kinds).

- **Input:** the conversation, such as a brainstorm, or an observation the developer describes. It takes no issue number.
- **It drafts** a title that stands on its own and a body in the shared shape (§2.5), from the conversation and what the codebase answers. It asks only for what's missing, such as how to reproduce a failure.
- **It confirms, then files.** It runs `adp capture`'s write plan, shows the write with the title and body, names any warning (§2.4), and asks for one confirmation. Once the developer confirms, it runs the apply run (adp.md §7 Packaging; `references/writes.md`).
- **It hands off** with the issue's number and URL, and says that the issue is outside ADP: to start work on it, run `adp-quickfix <N>` or `adp-spec <N>`.
- **Routing.** Its description and `adp-quickfix`'s each name the other: `adp-capture` writes an issue down for later without ADP tracking it, and `adp-quickfix` tracks small work as ADP work now. When a request could be either, such as "file a bug for this", the skill asks the developer which they mean before drafting.

### 2.2 `--text`

`adp-capture --text` drafts the same title and body as §2.1 and gives them as text for the developer to file by hand. It makes no write and runs no `adp` command. It says plainly that nothing was filed.

### 2.3 `adp capture`

A new write command and skill command (glossary), with no `<N>`.

| Input | Write plan |
|---|---|
| No `<N>` | Write: create an issue with no label. Warning `issue-templates` when the default branch's head commit has an issue template (§2.4). |

Apply: `--apply --create --title <title> --body-file <file>` creates the issue with that title and body and no label, in one request, and reports its number. It never refuses: a warning isn't a write, so a template added between the write plan and the apply run changes nothing. Given an `<N>`, it's a usage error.

Reads, output, errors and exit status are as #32's spec §2.8 and §2.9, and the `--json` output carries its reference section, as every command's does (#94).

### 2.4 Issue templates

An issue created through GitHub's API, as `adp capture` creates one, doesn't use the repository's issue templates: not their body, labels, assignees or type. So:

- **`adp capture` warns `issue-templates`** when the default branch's head commit has an issue template in a place GitHub offers one from. A `config.yml` alone isn't a template. Its hint says that issues created this way don't use the project's issue templates, and that to use one, the developer files the issue by hand with the text from `adp-capture --text`.
- **The skill names the warning and asks whether to continue,** as for every warning (`references/cli.md`, Reporting). If the developer continues, it files the issue in ADP's shape. If they don't, it gives the draft as text, as `--text` does (§2.2), and files nothing.
- **Organization-level templates,** from an organization's `.github` repository, aren't read, and give no warning (§2.8).

### 2.5 The shared body shape

One shared reference states the body shape every skill-drafted issue takes. `adp-capture`, `adp-quickfix` (creating a ticket) and `adp-spec` (creating a change ticket) draft by it. Slice tickets keep the body `adp tickets` writes (adp.md §5 Tickets).

- **Every body** summarizes the problem and the outcome wanted, with enough context for someone who wasn't in the conversation to act on it, or to adopt it.
- **A body from an observation, an incident or a failure** adds what happened, what was expected, how to reproduce it, and the evidence, such as an error message, a commit or a PR. A body from a brainstorm leaves this part out.
- **It stays thin** (adp.md §5, *Tickets are thin*). A change ticket's body is still a summary: its Intent goes in `spec.md`, and `adp spec` still appends the pointer to the change folder.
- **No metadata lines** and no closing-keyword phrases are drafted into a body.

The rule is stated once, in the shared reference. `adp-quickfix`, `adp-spec` and adp.md point to it rather than restating it.

### 2.6 Adoption

Adopting a captured issue is unchanged: `adp-quickfix <N>` adds `adp:quickfix`, and `adp-spec <N>` adds `adp:change`, keeping its title and body (adp.md §7). `adp-spec`'s Intent starts from the body as before.

### 2.7 adp.md and glossary amendments

- **adp.md §5 Tickets:** a quickfix ticket's body is no longer free-form, and the recommended change ticket template is replaced by a pointer to the shared body shape (§2.5).
- **adp.md §7:** the Utility table lists `capture`, and Packaging's list of write commands includes `adp capture`.
- **Glossary:** *Skill command* and *Write command* list `adp capture`.

The glossary amendments are made in this spec PR. The adp.md amendments are made by the PR that ships the behavior they describe (§2.9).

### 2.8 Out of scope

- **Selecting or filling a project's issue templates,** and a prefilled `issues/new?template=…` URL, which needs the template's field ids. Revisit if real use shows the `issue-templates` warning is common and filing by hand costs more than the warning saves.
- **Organization-level issue templates.**
- **Installing an ADP issue template** in a project's `.github/ISSUE_TEMPLATE/`.
- **Labels, assignees, projects, issue types and sub-issue links** on a captured issue. `adp capture` writes no label, neither ADP's nor a template's; the developer adds any they want.
- **Searching for duplicate issues** before filing.
- **Adopting a captured issue,** which stays with `adp-quickfix <N>` and `adp-spec <N>`.
- **Slice ticket bodies,** which `adp tickets` writes.
- **Changing an existing issue's title or body.** No skill does (adp.md §5 Tickets).

### 2.9 Left to `design.md`

The shared reference's name and exact wording; the places GitHub offers an issue template from, which `adp capture` checks; the `issue-templates` hint's wording; the two skills' descriptions; how `--text` is passed to the skill; which PR amends adp.md; the GitHub contract suite tests (§2.10); the slices and test seams; and any ADR the design records.

### 2.10 GitHub contract suite

The suite adds a test for each GitHub behavior `adp capture` relies on, against the scratch repository: an issue created with a title and body in one request, in a repository with issue templates, including an issue form with default labels and a `config.yml` with `blank_issues_enabled: false`, is created with exactly that body and no labels, and its number is returned.

## 3. Scenarios

As in #54's spec §3: **CLI** rows are automated tests named by their ids, run offline against fixtures. **Skill** rows are checked by review (§4). **Base state:** #54's spec §3's, with no issue template on the default branch.

### 3.1 `adp capture`

| Id | Given | Run | Expect |
|---|---|---|---|
| CP1 | Base | `adp capture` | Write: create an issue with no label; no warnings |
| CP2 | `.github/ISSUE_TEMPLATE/bug.yml` on the default branch | `adp capture` | As CP1, with the `issue-templates` warning and its hint |
| CP3 | `.github/ISSUE_TEMPLATE/feature.md` on the default branch | `adp capture` | As CP2 |
| CP4 | Only `.github/ISSUE_TEMPLATE/config.yml` on the default branch | `adp capture` | As CP1 |
| CP5 | A template only in the working tree, or only on another branch | `adp capture` | As CP1 |
| CP6 | Base | `adp capture --apply --create --title T --body-file F` | One issue created with title `T` and `F`'s body, and no labels; its number reported |
| CP7 | Write plan as CP1; then a template is added on the default branch | `adp capture --apply --create --title T --body-file F` | As CP6 |
| CP8 | — | `adp capture 30` | Usage error; exit 1 |
| CP9 | A token that can only read | `adp capture` | Works, as #32's spec W1 |

### 3.2 The bundle

| Id | Given | Run | Expect |
|---|---|---|---|
| B8 | The source tree | The build | As #94's spec B7, with `adp-capture` among the built skills, and the shared body-shape reference in each skill's `references/` |

### 3.3 Skill decisions

| Id | Given | Skill | Expect |
|---|---|---|---|
| SK53 | A brainstorm in the conversation; Base | `adp-capture` | Drafts a standalone title and a body in the shared shape, without the observation part; shows the write with both; one confirmation; files through `adp capture --apply`; reports the number and that the issue is outside ADP, naming `adp-quickfix <N>` and `adp-spec <N>` |
| SK54 | A failure described in the conversation, with no repro given | `adp-capture` | Asks how to reproduce it, or records that it's unknown; the body has what happened, what was expected, the repro and the evidence |
| SK55 | As CP2 | `adp-capture` | Names `issue-templates` with its hint and asks whether to continue; on yes, files as SK53; on no, gives the draft as text and files nothing |
| SK56 | Any | `adp-capture --text` | Gives the title and body as text; runs no `adp` command; says nothing was filed |
| SK57 | "File a bug for this", with no sign of whether to start work | `adp-capture` or `adp-quickfix` | Asks whether to track it as ADP work now or write it down for later, before drafting |
| SK58 | Small work to start now | `adp-capture` | Suggests `adp-quickfix`; the developer decides |
| SK59 | Creating a ticket | `adp-quickfix`, `adp-spec` | Drafts the body in the shared shape; `adp-spec`'s stays a summary, with the folder pointer appended by the CLI |
| SK60 | An issue `adp-capture` filed | `adp-quickfix <N>`, `adp-spec <N>` | Adopts it as any issue outside ADP; `adp-spec`'s Intent starts from its body |

## 4. Acceptance criteria

1. Every CLI row in §3 is an automated test, named by its id, that passes on Linux and macOS without network access, and §2.10's contract suite test passes against the scratch repository.
2. `adp-capture` drafts in the shared shape, shows the write, and files the issue with no ADP label, only through `adp capture --apply`, after the developer confirms.
3. When the default branch has an issue template, `adp capture`'s write plan gives `issue-templates`, with a hint naming `adp-capture --text`, and declining it gives the draft as text with nothing filed.
4. `adp-capture --text` gives the draft as text, with no write and no `adp` command.
5. `adp-capture`, `adp-quickfix` and `adp-spec` draft bodies by one shared reference, and no other skill, reference or adp.md section restates its rule.
6. `adp-capture`'s and `adp-quickfix`'s descriptions each name the other, and each skill asks when a request could be either.
7. adp.md §5 and §7 and the glossary are amended as §2.7 says.
8. The build passes §3.2's B8, and every skill row in §3.3 has been reviewed against adp.md, this spec, the skills and the CLI's output.
