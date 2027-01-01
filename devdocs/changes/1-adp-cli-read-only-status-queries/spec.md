# Spec: `adp` CLI, read-only status queries

Change ticket: #1. This spec covers *what* the `adp` CLI does. How it does it is in `design.md`. The rules the CLI applies are in `tools/adp/docs/adp.md`; this spec points to them rather than restating them, and defines what adp.md leaves to "the CLI's spec": the exact grammar of the slice format and the metadata lines, how the CLI finds a ticket's PRs, and the findings and hints the CLI reports. Terms are defined in `tools/adp/docs/glossary.md`.

## 1. Intent

### Problem

ADP's tracker skills (`list`, `closeout`, `abandon`, `tickets`, `implement`, `spec`, `adr`) all need the same mechanical facts: what kind of ADP issue a number is, which PRs name a ticket, what slices a `design.md` defines, what normal state a ticket or change is in, and what needs attention. adp.md §7 Packaging puts that logic in the `adp` CLI, as tested code, so no agent re-derives it from prose on each run. None of that code exists yet, so none of the tracker skills can be built.

### Proposed outcome

One command-line tool, `adp`, that every ADP skill and any developer can call to answer ADP's read-only questions:

- an issue's kind;
- a ticket's PRs;
- a design's slices, with any format problems;
- a ticket's or change's status;
- an overview of all open work, with everything that needs attention, each finding with its hint;
- every ADR, with its scope, status and `superseded_by`;
- `adp check`, the CI check of a PR's `ADP-Ticket:` field and any `design.md` it changes.

It is the single place ADP status is worked out (adp.md §5 Status, §5 Needs attention), and the single place its findings and hints are written.

It comes with a GitHub contract test suite that checks, against live GitHub, every GitHub and `gh` behavior the tool relies on. In this change the suite is run by hand; running it on a schedule, with alerts, comes before ADP's first release.

This change covers read-only queries only. Creating, labeling and closing issues, and the confirmations `closeout` and `abandon` ask for, are later changes built on it.

### Affected users and systems

- ADP skills, which call the tool and read its machine-readable output.
- Developers, who can run it directly to see where work stands.
- CI, which runs `adp check` on every PR.
- GitHub Issues and PRs, and the repository's default branch, which it reads but never writes.
- A dedicated scratch repository, the only place the contract tests write to.

### Constraints

- Uses the developer's existing `gh` login and host; no separate credentials.
- Does not depend on the name or location of the repository it's developed in. ADP will move from this experimental repo to the team monorepo or a tools repo.
- Read-only: never writes to GitHub, and never changes the working tree, the index, or any ref (§2.9).
- Works on GitHub.com on any plan, private repositories included, and on GitHub Enterprise Server versions that have sub-issues and issue dependencies. A missing feature is reported as an unmet requirement; the tool doesn't probe for features.
- Versioned together with the ADP skill bundle, from one version value. How the CLI is released and installed is a later change, decided once ADP's home repository is settled; until then it is built from source.
- Runs on Linux and macOS. Windows is not required.

### Open questions

None that block the design. Deferred items, and when each comes back, are in §2.12.

## 2. Specification

### 2.1 Commands

| Command | Answers |
|---|---|
| `adp list` | The overview: every open change ticket, with its folder and its slices' statuses; every open quickfix ticket, with its status; and every finding among what it reads (§2.4). |
| `adp list <N>` | One issue: its kind, its status with the evidence (blockers, PRs, slices), and every finding about it or its change. For a change ticket, one line per slice in `design.md`, including dropped slices and slices with no ticket. For a slice ticket, its change's status too. For a change or quickfix ticket, the ADRs named for it (§2.7). |
| `adp list --changes` | Only the open change tickets, each with its folder and status, or its findings in place of a status. |
| `adp list --adrs [<scope>]` | Every ADR on the default branch, or, given a scope, only those in that scope's own `<docs>/adr/` (§2.7). |
| `adp check [<PR>]` | Whether a PR passes the CI check (§2.8). |
| `adp --version` | The CLI's version. |
| `adp --help`, `adp <command> --help` | Usage: the commands, or one command's arguments and options. For people; its text isn't a contract. |

These are the forms of the `list` skill's input (adp.md §7), plus `check`, `--version` and `--help`. There are no separate commands for an issue's kind, its PRs or a design's slices: `adp list <N>` reports them all.

`--changes` takes no scope on purpose. A change's scope decides only where its folder lives; its slices cross scopes freely (adp.md §4, Principle 6). Filtering changes by scope would leave out a change filed under one scope that does most of its work in another, and would look like a complete answer when it isn't. An ADR, by contrast, sits in the scope it governs, so filtering ADRs by scope means what it says.

`<N>` is an issue number, with or without a leading `#`. A number that is a PR, or isn't an issue in the repository, is an error (§2.10).

### 2.2 Output

- **Two forms.** Without `--json`, every command prints readable text for people; its layout isn't a contract. With `--json`, it prints one JSON document on stdout, including when it reports an error.
- **What each report contains** is listed in §2.1, §2.4 and §2.8. Every finding carries a stable code, the issues, PRs, slices and folders it concerns, a message, and its hint (§2.5). Every JSON document carries the CLI's version.
- **The JSON is documented field by field** in a reference document delivered with the CLI, well enough to write a skill against without reading the CLI's source. Tests validate the CLI's real output against it.
- **Versions match exactly.** Each skill requires the CLI version it was released with: it checks `adp --version` before relying on any output and, on a mismatch, stops with a hint to install the matching version. So no skill ever reads output it wasn't written for, and the JSON needs no compatibility rules between versions.

### 2.3 Where facts come from

**Git facts come from one snapshot of the default branch.** On every run, `adp list` asks GitHub for the default branch's current head commit, fetches that commit into the local clone if it isn't there already, and reads every change folder, `spec.md`, `design.md` and ADR from that commit, at any depth. It never reads the working tree, the checked-out branch, or a local or remote-tracking branch, so a stale `main`, a feature branch with an unmerged `design.md`, or another worktree's state can't change its answer.

**`adp list` runs inside a clone of the repository.** The repository is the one `gh` would use from that directory: `GH_REPO`, then `gh repo set-default`, then the clone's remotes. There is no `--repo` flag, since a clone of another repository couldn't supply its git facts.

**`adp check` needs no clone.** It reads the PR's description, changed files and the head version of each changed `design.md` from GitHub (§2.8), so CI needs no checkout.

**Finding PRs** (adp.md §5 PRs: "How the CLI finds candidates is in its spec"). GitHub data finds candidate PRs; only the strictly parsed `ADP-Ticket:` field (§2.6.1) decides whether a PR names a ticket.

- Open PRs come from one paged query of every open PR in the repository, whatever its base. Each one's description is parsed.
- Merged PRs that name issue `#N` come from the cross-reference events on `#N`'s timeline. Each candidate counts only if it is merged, its base is the current default branch, and its *current* description's field names `#N`.
- GitHub records a cross-reference when the field is added or corrected by editing a PR's description, before or after merge, and keeps the old cross-reference on the issue the field used to name. So re-parsing each candidate's current field is required, not a precaution. Both behaviors are covered by the contract suite (§2.11).
- A PR closed without merging is ignored, as is a merged PR whose base isn't the default branch (adp.md §5 PRs). Renaming the default branch probably drops earlier merged PRs from ADP, since they keep their old base name; that is accepted.

Sub-issues, their parents, labels, states, close reasons and bodies come from GitHub's GraphQL API. ADP never reads native `blocked-by` dependencies or `subIssuesSummary` (adp.md §5 Tickets).

### 2.4 What `adp list` reads

Findings are reported "among what it reads" (adp.md §7, `list`). With no arguments, `adp list` reads:

- every open issue with an ADP label;
- every change folder on the default branch, the issue its number names (open or closed), and, if that issue is a change ticket, its sub-issues;
- the sub-issues of every open change ticket;
- every open PR with a line that starts with `ADP-Ticket:` (§2.6.1), and the issue each one names;
- the merged PRs that name each of those tickets (§2.3).

So an open, unlabeled issue that no change folder, change ticket or open PR reaches, such as a detached slice ticket, isn't in the overview. `adp list <N>` on that issue reports it.

`adp list <N>` reads issue `#N`, its parent and sub-issues, the change folder its number names, the PRs that name it, and, for a ticket in a change, everything the overview would read for that change.

### 2.5 Findings

The CLI reports findings with the codes and hints below. The hints are adp.md §5's, split per finding where one §5 row covers several; *new* marks text §5 doesn't have. This table is authoritative for what the CLI reports, as its initial catalogue; once the CLI ships, the JSON reference document (§2.2) is the living copy, kept in step with the CLI by test. Skill-specific reports (adp.md §5's rows for a named skill, such as `closeout` finding a ticket In progress) aren't CLI findings: they depend on which skill was given which input, and the skill works them out from the kind and status the CLI reports.

**Which change a finding belongs to.** Each finding concerns one or more subjects: issues, PRs, folders and slices. A change ticket, its change folder, its `design.md` and its slices, and every sub-issue of the change ticket, belong to that change. A quickfix ticket belongs to its quickfix. A PR belongs to the change or quickfix of the ticket its field names, if any. A finding belongs to every change and quickfix any of its subjects belongs to, and takes away the status of each (adp.md §5 Status). A finding that belongs to none, such as one about an open PR that names no ticket, or names an issue outside ADP, appears only in the overview and in `adp list <N>` for the issue concerned, and blocks nothing.

| Code | Found when | Hint |
|---|---|---|
| `both-labels` | An issue has both ADP labels. It has no kind. | Remove the label that's wrong. |
| `not-a-slice-ticket` | A sub-issue of a change ticket is labeled, or doesn't have exactly one valid `ADP-Slice:` line. The detail says which. | Remove the sub-issue's wrong label, add its `ADP-Slice:` line by hand (*new:* or correct it), or remove its sub-issue link. |
| `duplicate-slice-id` | Two or more sub-issues of a change ticket have the same `ADP-Slice:` id. | Remove the extra ticket's sub-issue link and its `ADP-Slice:` line, and close it. |
| `stray-slice-line` | An issue with no label that isn't a slice ticket has a line that starts with `ADP-Slice:`. | If its change ticket lost `adp:change`, re-add it (§8). If it was detached to wait for its slice, re-link it once a merged design defines the slice. Otherwise remove the line. |
| `open-slice-under-closed-change` | An open slice ticket's change ticket is closed. | If the change ticket was closed by mistake, reopen it (Status). Otherwise run `abandon` on the slice ticket. |
| `open-dropped-slice` | A slice marked `Dropped:` has an open ticket. | Run `abandon` on the ticket. |
| `unknown-slice` | A slice ticket's `ADP-Slice:` id isn't in the merged `design.md`, or its change has no `design.md` yet. | Fix the ticket's `ADP-Slice:` line, or remove its sub-issue link (it can be re-linked once a merged design defines its slice, before running `tickets`, and until then a skill given it reports it); if its work won't be done and the ticket is open, run `abandon` on it. |
| `folder-without-spec` | A change folder has no `spec.md`. | Add the missing `spec.md` by a normal PR. |
| `folder-number-reused` | More than one change folder starts with the same number. | Rename the folder that doesn't belong to the ticket, or give its number a leading zero (§8). |
| `folder-number-not-issue` | A change folder's number isn't an issue in the repository. | Rename the folder, or give its number a leading zero (§8). |
| `folder-issue-not-change` | A change folder's issue doesn't have `adp:change`, including one labeled `adp:quickfix`. | Add `adp:change` if the folder belongs to that ticket. Otherwise, rename the folder that doesn't belong, or give its number a leading zero (§8). |
| `design-invalid` | A change folder's `design.md` doesn't fit the slice format (§2.6.2). The detail lists every problem, with its line. | *New:* Fix `design.md` by a design amendment PR naming the change ticket; `adp check` on that PR shows whether the fix parses. |
| `pr-field-invalid` | An open PR's `ADP-Ticket:` line isn't valid, including a template left unfilled, or it has more than one such line. The detail says which. | Correct the line to the key's form (Metadata lines); set `ADP-Ticket:` to the right issue, or `none` if the work is outside ADP. *New, for more than one line:* keep exactly one `ADP-Ticket:` line. |
| `pr-names-non-issue` | An open PR's field names a number that isn't an issue in the repository, such as a PR's. | Set `ADP-Ticket:` to the right issue, or `none` if the work is outside ADP. |
| `pr-off-branch` | An open PR whose field names an issue targets a branch other than the default branch. | Retarget it to the default branch, or set its `ADP-Ticket:` to `none` if it's outside ADP. |
| `pr-names-closed` | An open PR names a closed ticket. | If it's a change ticket closed by mistake while its work continues, reopen it (Status). Otherwise set its `ADP-Ticket:` to the right open ticket; a closed ticket stays closed, so new work gets a quickfix. |
| `pr-names-outside-adp` | An open PR names an issue with no label that isn't a slice ticket. | Add the label for the issue's kind; otherwise, set the PR's `ADP-Ticket:` to the right ticket, or `none`. |

Section names in the hints (Status, Metadata lines, §8) refer to adp.md. Field findings apply only to open PRs (adp.md §5 PRs): a merged PR whose field isn't valid, or names a number that isn't an issue, names no ticket and is otherwise ignored. A finding is an answer, not an error: `adp list` still exits 0 (§2.10).

### 2.6 Grammar

adp.md §4 and §5 define the formats; this section defines their exact grammar.

#### 2.6.1 Metadata lines

Applies to a PR's description (`ADP-Ticket:`) and an issue's body (`ADP-Slice:`). Each key is read only where adp.md §5's Metadata lines table puts it.

1. **Lines.** The body is split on `\n`; a trailing `\r` is removed, then leading and trailing spaces and tabs.
2. **Starts with a key.** A line starts with a key when it begins with `ADP-Ticket:` or `ADP-Slice:`, compared case-insensitively. Nothing may come before the key, so `- ADP-Ticket: #5` and `` `ADP-Ticket:` `` don't start with it, and neither does the PR template's comment line. Markdown structure is ignored: a line inside a code block or an HTML comment that starts with a key counts like any other.
3. **Value.** Everything after the colon, with leading and trailing spaces and tabs removed; so the space after the colon is optional.
    - `ADP-Ticket:` is valid only as `#` followed by a positive integer with no leading zeros (`#[1-9][0-9]*`), or `none` in any case.
    - `ADP-Slice:` is valid only as `S` or `s` followed by a positive integer with no leading zeros. Ids compare as `S<n>`, so `s2` is `S2`.
    - Anything else is invalid: `# 5`, `#5.`, `#05`, `#5 6`, `none for now`, `S02`, `S1 S2`, an empty value, and the template's `#<num>`.
4. **More than one line** with the same key in one body is a finding (§2.5), even when the lines agree.
5. **Values are compared whole,** as numbers and ids, so `#10` never matches `#107`.
6. **Other `ADP-` lines aren't read.** ADP has only two keys (adp.md §5), so a typo such as `ADP-Tikcet: #5` leaves a PR with no field: it is outside ADP, and `adp check` passes. This is a known risk; the review guide's check of the field (adp.md §8) is what catches it.

#### 2.6.2 The slice format

`design.md` is parsed as CommonMark with no extensions, and only top-level blocks count: nothing inside a code block, block quote, list or HTML block is a heading.

1. **The Slices section** begins at the level-2 heading whose plain text is `Slices`, compared case-insensitively after trimming. A design has exactly one. The section ends at the next level-1 or level-2 heading, or at the end of the file. Heading style doesn't matter, ATX (`## Slices`) or setext (a line underlined with `---` or `===`), since CommonMark treats both as headings; so a stray `---` under a line of text makes that line a heading and can end the section. ADP's templates and skills write ATX headings.
2. **Plain text** is a heading's or paragraph's inline content with markup removed and runs of whitespace collapsed to one space: `### **S1**: Walking skeleton` reads as `S1: Walking skeleton`.
3. **Slices** are the level-3 headings in the section; there is at least one. In each, the text before the first colon, trimmed, is the id, and the rest, trimmed, is the title. The id is `S` or `s` followed by a positive integer with no leading zeros, unique within the design. The title isn't empty and may contain colons. A heading of level 4 or deeper is part of the slice it's in.
4. **A slice's blocks** are the top-level blocks from its heading to the next heading of level 3 or less.
5. **Fields** are the items of any list, bullet or ordered, among a slice's blocks; nested items are prose. An item is read from the plain text of its first paragraph only. Its key is the text before the first colon, compared case-insensitively, so `- **Blocked  by:** S1` and `1. blocked by: S1` are both `Blocked by:` items. Items with any other key, including `Delivers:` and `Acceptance:`, and items with no colon, are prose. Text outside a list item is prose, even if it reads `Blocked by: S1`.
6. **`Blocked by:`.** Each slice has exactly one. Its value, trimmed, is `none` in any case, or a list of ids separated by commas, with spaces allowed around each comma. Invalid: an empty entry (`S1,`, `S1,,S2`), an entry that isn't an id (`S1 S2`), `none` combined with ids, an id not defined in this design, the same id twice, and the slice's own id. Across the design, the edges form no cycle. An edge to a dropped slice is valid; a dropped slice is finished (adp.md §4).
7. **`Dropped:`.** A slice has at most one, and its reason, trimmed, isn't empty.
8. **Everything else is prose,** including any text between the `## Slices` heading and the first slice.

Any departure from 1–7 is a problem in the `design-invalid` finding and in `adp check`'s failure (§2.8), reported with its line.

#### 2.6.3 Change folders

1. A change folder is a directory at `<scope>/docs/changes/<N>-<slug>/` or `docs/changes/<N>-<slug>/` on the default branch, where `<scope>` is any directory path. Path components compare case-sensitively, as git's do.
2. `<N>` is a positive integer with no leading zeros, and `<slug>` is any non-empty name. A directory under `changes/` whose name doesn't match, such as `0104-x`, `104-`, `104` or `notes`, isn't a change folder and is ignored.
3. `spec.md` and `design.md` are files directly in the folder, named exactly that. A `Design.md` isn't a design, so its change reads as Designing.

#### 2.6.4 ADRs

1. An ADR is a `*.md` file directly in a `<scope>/docs/adr/` or `docs/adr/` directory on the default branch, other than `README.md`. Its scope is the path above `docs/`, or none for the root `docs/adr/`.
2. A file named `<N>-<slug>.md`, with `<N>` as in §2.6.3, is reported as `ADR-<N>-<slug>`. Any other file, such as an ADR from before ADP was adopted, is reported by its file name without `.md` (adp.md §8).
3. `status` and `superseded_by` come from the file's YAML frontmatter. A file with no frontmatter, frontmatter that doesn't parse, or a `status` other than `accepted` or `superseded` is reported with no status. None of these is a finding: adp.md defines no ADR findings, and none of them leads a skill to a wrong action.

### 2.7 ADR listing

- `adp list --adrs` lists every ADR (§2.6.4), ordered by path, each with its name, scope, `status` and `superseded_by`.
- `adp list --adrs <scope>` lists only the ADRs directly in `<scope>/docs/adr/`, not those of scopes nested inside it. `.` selects the root `docs/adr/`. A scope that isn't a directory on the default branch is an error (§2.10); one that has no `docs/adr/` gives an empty list.
- **The ADRs named for a ticket** `#N`, which `adp list <N>` reports for a change or quickfix ticket and `abandon` lists (adp.md §5 Abandoning), are the files `<N>-*.md` in any `docs/adr/`. That can include a pre-ADP ADR whose name starts with the same bare number; adp.md §8 accepts that, since the list is only a warning.

### 2.8 `adp check`

`adp check` is the CLI's one command for CI (adp.md §7 Packaging), run on every PR. It reuses the CLI's parsers.

- **Input.** Given a PR number, it checks that PR. Given none, it checks the PR of the GitHub Actions `pull_request` event it runs in, and fails with an error outside one.
- **It fails** when the PR's description has:
    - an `ADP-Ticket:` line that isn't valid (§2.6.1);
    - more than one `ADP-Ticket:` line;
    - a line that names a number that isn't an issue in the repository;

  or when the PR adds or changes a change folder's `design.md` (§2.6.3, by the path at the PR's head) and the head version doesn't fit the slice format (§2.6.2). Each failure is listed, with the line for design problems.
- **It passes** otherwise, including a PR with no `ADP-Ticket:` line (bot PRs), `ADP-Ticket: none`, a PR naming a closed issue or an issue outside ADP, a PR that deletes a `design.md`, and a `design.md` outside a change folder. Whether a PR names the *right* ticket is the reviewer's check (adp.md §8).
- **The workflow** runs it on `pull_request` events of types `opened`, `edited`, `synchronize` and `reopened`, so editing a PR's description re-runs it. It builds the CLI from source, needs only read access, and reports as the status check `adp-check`. This change delivers the workflow and runs it on this repository's PRs. Making it a required check is a setup step for a repository admin (adp.md §8). That needs a public repository or a plan with rulesets for private ones (GitHub Pro, Team or Enterprise). Without one the check is advisory: ADP is less strict, but no skill acts wrongly, since a merged PR with an invalid field names nothing and its description can be corrected after merge.

### 2.9 Read-only

- **GitHub.** The CLI sends no mutation and no write request to GitHub.
- **Local git.** The CLI never changes the working tree, the index, any ref (local branches, remote-tracking branches, tags, `HEAD`, `FETCH_HEAD`) or git configuration. The only local change it may make is adding the objects of the default branch's head commit when it fetches it (§2.3).
- **Every command works with a token that can only read,** which shows the CLI never writes to GitHub.

### 2.10 Authentication, errors and exit status

- **Authentication.** The CLI uses whatever host and login `gh` uses, including GitHub Enterprise Server, and `GH_TOKEN` or `GITHUB_TOKEN` when set, as in CI. If there is no login, it says to run `gh auth login` and reports nothing else.
- **It never reports a guess.** When it can't answer, it says what it couldn't do and why, reports nothing else, and exits 1. That includes: no login; not inside a clone, for `adp list`; the repository not found; a failed GitHub request, including a rate limit; a failed fetch; an argument that isn't what the command takes (an issue for `adp list <N>`, a PR for `adp check`, a directory for `--adrs`); and a missing GitHub feature. It never prints a partial report.
- **A missing feature is an unmet requirement.** A GraphQL "field doesn't exist" or "feature not available" error is reported as a requirement the host doesn't meet, naming the feature, e.g. "this GitHub host doesn't support sub-issues". The CLI never probes the plan, the host's version or the repository's visibility.
- **Exit status.** 0 when it answered, including an `adp list` report with findings, and when `adp check` passes. 1 when it couldn't answer, or `adp check` fails; the message, and the JSON with `--json`, says which.

### 2.11 Prerequisites and the GitHub contract suite

**Prerequisites.**

- GitHub.com on any plan, private repositories included; or GitHub Enterprise Server at a version with sub-issues and issue dependencies. No GHES version has been tested, so that requirement is stated, not tested.
- `gh` 2.103.3 or later, logged in, for developers and skills. CI needs only a token.
- `git` on the PATH, for `adp list`.

**The GitHub contract suite** checks, against live GitHub, every GitHub and `gh` behavior ADP relies on, so a change in one is noticed. ADP is built on behavior GitHub documents but doesn't promise. The suite covers each of these:

- editing a PR's description to add `ADP-Ticket: #N`, or to correct it from another issue, records a cross-reference on `#N`'s timeline at the edit; the old one stays on the issue the field used to name; and both report the PR's current state and description;
- merged PRs report `MERGED`, and a plain `ADP-Ticket:` line closes nothing;
- editing a merged PR's description records a cross-reference on the newly named issue, and the PR reports `MERGED` with its edited description;
- a `pull_request` workflow re-runs on `edited`, including a title-only edit and an edit to a merged PR, and each run's result follows the description at that time;
- a ruleset-required check gates on its latest run: earlier failed runs don't block once the latest passes, and a later failing run blocks a PR that passed before;
- `gh issue create --parent` and `--blocked-by`, and `gh issue edit`'s sub-issue and blocked-by options, work, and their JSON fields `subIssues`, `parent` and `blockedBy` come back as `{nodes, totalCount}`;
- one GraphQL query returns the open `adp:change` issues with each sub-issue's state, `stateReason`, body, labels, `parent` and `blockedBy`;
- closed sub-issues stay listed under their parent, and `blockedBy` keeps a closed blocker with state `CLOSED`;
- a sub-issue has at most one parent: `addSubIssue` fails without `replaceParent`, and `gh issue edit --add-sub-issue` silently moves an issue that already has a parent. The CLI doesn't rely on the second; the later write-side change does, and the test is here so that change starts from it.

Each later GitHub or `gh` behavior the CLI or a skill comes to rely on gets a contract test when it's added. Every assumption the CLI's recorded fixtures make traces to a contract test.

- **Separate from the scenario table** (§3). The scenario tests check ADP's logic against recorded fixtures, with no network. The contract suite checks that GitHub still behaves the way the fixtures assume.
- **Where it runs.** Against a dedicated public scratch repository, named by a setting, not in the code: smoyerx/adp-scratch for now. Public, so rulesets work on GitHub Free.
- **Setup is a human step.** The scratch repository's visibility, its ruleset requiring `adp-check` with no bypass actors, and its `adp-check` workflow are set up once by a person with admin rights, following written steps. The suite checks the setup is in place and fails with a clear message if it isn't. It never changes repository settings.
- **Credentials.** It writes, so its token is separate from the CLI's read-only one, limited to the scratch repository, and given only the permissions its tests need.
- **Hygiene.** Tests capture the numbers of the issues and PRs they create and never assume them, and close what they opened when they finish.
- **When it runs.** In this change, by hand, as one command, during development and whenever a GitHub or `gh` behavior is in doubt.

### 2.12 Out of scope

- **Writing to GitHub:** creating, labeling and closing issues, sub-issue links, and the confirmations of `closeout` and `abandon`. Later changes, built on this one.
- **Release and installation:** prebuilt binaries, a release process, and how another repository's CI gets the CLI. Decided once ADP's home repository is settled.
- **Running the contract suite on a schedule,** with alerts, before each release, and when the minimum `gh` version changes. Comes back before ADP's first release.
- **A tested GHES minimum version.** Until a GHES test server is available.
- **Which source wins** once the rules also live in the skills' `references/`, the SKILL.md files and this spec. Decided before the skills are written; the proposal is that this spec wins for mechanics, `references/` for procedure, and adp.md holds the rationale.
- **A local check of a draft `design.md`** before its PR. `adp check` on the PR catches format problems; add a local command only if real use shows designs often fail it (Principle 1).
- **Windows.**

### 2.13 Left to `design.md`

These CLI-spec notes from the bootstrap are mechanics, so `design.md` covers them: the Go module on `cli/go-gh` and the ADR recording that choice; GraphQL batching and rate limits, since `adp list` reads every open labeled issue, every change folder, their sub-issues and PR timelines; how the fetch by commit and the reads at that commit are done; the fixture format, which never commits a change folder as a real directory (a committed copy would itself be a change-folder finding), using txtar archives or fixtures generated at test time; the test seams for the scenario table and the contract suite; and where the JSON reference document and the shared version value live.

## 3. Scenarios

The scenario table is the CLI's test fixtures and the regression suite for later changes to adp.md. Each row has a starting state, a command or skill run, and what it gives.

- **CLI** rows are tested in this change, each as an automated test named by its id.
- **Skill** rows (§3.10) record what adp.md says a skill does from the CLI's answers. They are checked by review until each skill exists, then become that skill's tests.

**Base state**, unless a row says otherwise. The default branch is `main`, and every PR targets it.

- `#10` is an open issue labeled `adp:change`. Its folder `docs/changes/10-pay/` has `spec.md` and a `design.md` defining `S1` (`Blocked by: none`) and `S2` (`Blocked by: S1`).
- `#11` and `#12` are open, unlabeled sub-issues of `#10`, with bodies `ADP-Slice: S1` and `ADP-Slice: S2`.
- `#20` is an open issue labeled `adp:quickfix`.
- `#30` is an open issue with no label, no parent and no `ADP-` lines.
- `#5` is a PR. No issue `#99` exists.
- No PR names any issue.

Rows give only what differs from the base state. A row in which `#10` has no change folder or no `design.md` also has no sub-issues, unless it says otherwise (S21, S22), since its slice tickets would be `unknown-slice`; and a row in which `#10` is closed (C16, S14) has its slice tickets closed too, unless it says otherwise (S17), since an open one would be `open-slice-under-closed-change`. "No status" means the status is absent and the row's findings are reported in its place.

### 3.1 Kinds

| Id | Given | Run | Expect |
|---|---|---|---|
| K1 | Base | `adp list 10` | Change ticket; folder `docs/changes/10-pay/` |
| K2 | Base | `adp list 11` | Slice ticket `S1` of change `#10` |
| K3 | Base | `adp list 20` | Quickfix ticket |
| K4 | Base | `adp list 30` | Outside ADP; no status, no finding |
| K5 | `#30` has both labels | `adp list 30` | No kind; `both-labels` |
| K6 | `#12` is also labeled `adp:quickfix` | `adp list 10` | `not-a-slice-ticket` (labeled) for `#12`; `#10`, `#11`, `#12` have no status |
| K7 | `#12`'s body has no `ADP-Slice:` line | `adp list 10` | `not-a-slice-ticket` (no line); change has no status |
| K8 | `#12`'s body is `ADP-Slice: S02` | `adp list 10` | `not-a-slice-ticket` (invalid line) |
| K9 | `#12`'s body has `ADP-Slice: S2` twice | `adp list 10` | `not-a-slice-ticket` (more than one line) |
| K10 | `#12`'s body is `ADP-Slice: S1` | `adp list 10` | `duplicate-slice-id` naming `#11` and `#12`; change has no status |
| K11 | `#30`'s body has `ADP-Slice: S3` | `adp list 30` | `stray-slice-line` |
| K12 | `#10` has lost `adp:change` | `adp list 11` | `stray-slice-line`; the hint's first case is a lost change-ticket label |
| K13 | `#10` has lost `adp:change` | `adp list 10` | `folder-issue-not-change` for `docs/changes/10-pay/` |
| K14 | `#20` is a sub-issue of `#10` | `adp list 10` | `not-a-slice-ticket` (labeled); change `#10` and quickfix `#20` have no status |
| K15 | `#10` is a sub-issue of unlabeled `#40` | `adp list 10` | Normal; `#40` isn't read |
| K16 | `#20` is a sub-issue of unlabeled `#40` | `adp list 20` | Normal |
| K17 | `#10` is a sub-issue of change ticket `#50` | `adp list 50` | `not-a-slice-ticket` (labeled) for `#10`, belonging to both changes; neither has a status |

### 3.2 Change folders

| Id | Given | Run | Expect |
|---|---|---|---|
| C1 | `#10`'s folder is `products/app1/docs/changes/10-pay/` | `adp list 10` | Normal, at that folder |
| C2 | No folder for `#10` | `adp list 10` | Specifying |
| C3 | Folder has no `design.md` | `adp list 10` | Designing |
| C4 | Folder has `design.md` but no `spec.md` | `adp list 10` | `folder-without-spec` |
| C5 | Also `libs/x/docs/changes/10-other/` | `adp list 10` | `folder-number-reused` naming both folders |
| C6 | Folder is `docs/changes/010-pay/` instead | `adp list 10` | Specifying; `010-pay` isn't a change folder |
| C7 | Folder is `docs/changes/10-/` or `docs/changes/10/` instead | `adp list 10` | Specifying |
| C8 | Folder is `Docs/changes/10-pay/` instead | `adp list 10` | Specifying |
| C9 | Also `docs/changes/99-x/` with `spec.md` | `adp list` | `folder-number-not-issue`, in no change |
| C10 | Also `docs/changes/5-x/` with `spec.md` | `adp list` | `folder-number-not-issue` (`#5` is a PR) |
| C11 | Also `docs/changes/30-x/` with `spec.md` | `adp list 30` | `folder-issue-not-change`, in no change |
| C12 | Also `docs/changes/20-x/` with `spec.md` | `adp list 20` | `folder-issue-not-change`; quickfix `#20` has no status |
| C13 | Folder exists only on an open spec PR's branch | `adp list 10` | Specifying |
| C14 | The checked-out branch has a `design.md` in a `#10` folder that `main` lacks; local `main` is stale | `adp list 10` | Status from GitHub's current `main` only |
| C15 | Folder has `Design.md`, not `design.md` | `adp list 10` | Designing |
| C16 | `#10` is closed as *completed*; its folder exists | `adp list 10` | Closed, *completed*, with its merged PRs |

### 3.3 Status

| Id | Given | Run | Expect |
|---|---|---|---|
| S1 | Base | `adp list 10` | `#10` In progress; `S1` `#11` Ready to start; `S2` `#12` Blocked by `S1` |
| S2 | Open PR names `#11` | `adp list 11` | In progress, with the PR |
| S3 | Merged PR names `#11`; none open | `adp list 11` | Ready to close, with the PR |
| S4 | Merged and open PRs name `#11` | `adp list 11` | In progress |
| S5 | `#11` is closed as *completed* | `adp list 12` | Ready to start |
| S6 | `S1` is marked `Dropped:`; `#11` is closed as *not planned* | `adp list 12` | Ready to start |
| S7 | `design.md` adds `S3` (`Blocked by: none`) with no ticket; `S2` is `Blocked by: S1, S3` | `adp list 10` | `#10` Needs tickets; `#12` Blocked by `S1`, `S3`; `S3` shown with no ticket |
| S8 | As S7, but `S3` is marked `Dropped:` | `adp list 10` | `#10` In progress; `#12` Blocked by `S1` |
| S9 | `#11` and `#12` are closed; no open PR names `#10` | `adp list 10` | Ready to close |
| S10 | As S9, and an open PR names `#10` | `adp list 10` | In progress |
| S11 | `#10` has no sub-issues | `adp list 10` | Needs tickets |
| S12 | `#20`: an open PR names it / only merged PRs / none | `adp list 20` | In progress / Ready to close / Ready to start; never Blocked |
| S13 | `#20` is closed as *completed* with a merged PR | `adp list 20` | Closed, *completed*, with the PR |
| S14 | `#10` is closed as *not planned* | `adp list 10` | Closed, *not planned* |
| S15 | No folder; a spec PR naming `#10` was closed without merging | `adp list 10` | Specifying |
| S16 | As K10 | `adp list 20` | `#20` Ready to start: findings in change `#10` don't affect it |
| S17 | `#10` is closed as *completed*; `#11` is open | `adp list 10` | No status; `open-slice-under-closed-change` for `#11` |
| S18 | As S17, then `#10` is reopened | `adp list 10` | In progress |
| S19 | `S2` is marked `Dropped:`; `#12` is open | `adp list 10` | `open-dropped-slice` for `#12` |
| S20 | `#12`'s body is `ADP-Slice: S9` | `adp list 10` | `unknown-slice` for `#12` |
| S21 | Folder has no `design.md` | `adp list 10` | `unknown-slice` for `#11` and `#12` |
| S22 | No folder; `#10`'s only sub-issue is unlabeled `#13`, with no `ADP-Slice:` line | `adp list 10` | `not-a-slice-ticket` (no line) for `#13` |
| S23 | `design.md` has no `Blocked by:` in `S2` | `adp list 10` | `design-invalid`; `#10`, `#11`, `#12` have no status |

### 3.4 PRs

| Id | Given | Run | Expect |
|---|---|---|---|
| P1 | Open PR's description has `ADP-Ticket: #11` | `adp list 11` | The PR names `#11` |
| P2 | Open PR names `#110`, which doesn't exist | `adp list 11` | The PR doesn't name `#11`; `adp list` reports `pr-names-non-issue` |
| P3 | Open PR with no `ADP-Ticket:` line | `adp list` | Ignored; no finding |
| P4 | Open PR with `ADP-Ticket: none` | `adp list` | Ignored; no finding |
| P5 | Open PR with the unfilled template (`ADP-Ticket: #<num>`) | `adp list` | `pr-field-invalid`, in no change; every status unchanged |
| P6 | Open PR with `ADP-Ticket: #11` twice | `adp list` | `pr-field-invalid` (more than one line), in no change |
| P7 | Open PR names `#5` | `adp list` | `pr-names-non-issue`, in no change |
| P8 | Merged PR with an invalid field | `adp list` | Ignored; no finding |
| P9 | Merged PR created naming `#12`, its description later edited to `#11` | `adp list 11`, `adp list 12` | Counts for `#11` only |
| P10 | Merged PR whose field was added by editing after merge | `adp list 11` | Counts for `#11` |
| P11 | Open PR names `#30` | `adp list 30` | `pr-names-outside-adp`, in no change |
| P12 | Open PR names `#11` and targets `release-1` | `adp list 10` | `pr-off-branch`; change `#10` has no status |
| P13 | Open PR names `#30` and targets `release-1` | `adp list` | `pr-off-branch` and `pr-names-outside-adp`, in no change |
| P14 | Merged PR names `#11`, base `release-1` | `adp list 11` | Ignored; Ready to start |
| P15 | PR naming `#11`, closed without merging | `adp list 11` | Ignored; Ready to start |
| P16 | `#20` is closed; open PR names it | `adp list 20` | `pr-names-closed`; no status |
| P17 | Merged PR with `Fixes #11` and no field; GitHub closed `#11` | `adp list 11` | Closed, *completed*, with no PRs |
| P18 | Open PR names `#10` | `adp list 10` | Counts toward `#10`'s In progress |

### 3.5 Metadata-line grammar

Each row is an open PR's description, or `#12`'s body for `ADP-Slice:`.

| Id | Line | Expect |
|---|---|---|
| M1 | `adp-ticket: #11` | Names `#11` |
| M2 | `ADP-Ticket:#11` with two leading and two trailing spaces, and CRLF line endings | Names `#11` |
| M3 | `ADP-Ticket: NONE` | `none` |
| M4 | `ADP-Ticket: # 11`, `#11.`, `#011`, `#11 12`, `none for now`, or an empty value | `pr-field-invalid` |
| M5 | `- ADP-Ticket: #11` | No field: outside ADP |
| M6 | `<!-- ADP-Ticket: an issue number, or none -->` alone | No field: outside ADP |
| M7 | `ADP-Ticket: #11` inside a fenced code block | Names `#11` |
| M8 | `ADP-Tikcet: #11` | No field: outside ADP (known risk, §2.6.1) |
| M9 | `ADP-Ticket: #11` and `ADP-Ticket: #12` | `pr-field-invalid` (more than one line) |
| M10 | `#12`'s body `ADP-Slice: s2` | Slice `S2` |
| M11 | `#12`'s body `ADP-Slice: S2 S3` | `not-a-slice-ticket` (invalid line) |

### 3.6 Slice-format grammar

Each row is the default branch's `docs/changes/10-pay/design.md`, run with `adp list 10`, and also as the head version of a PR changing it, run with `adp check`. "Invalid" means `design-invalid` with that problem and its line, and `adp check` fails.

| Id | `design.md` | Expect |
|---|---|---|
| D1 | adp.md §4's example | `S1`, `S2`, with `S2` blocked by `S1` |
| D2 | `Slices` underlined with `---` (setext) | Same as D1 |
| D3 | `## slices` | Same as D1 |
| D4 | No Slices heading | Invalid: no Slices section |
| D5 | Two `## Slices` headings | Invalid: more than one |
| D6 | `## Slices` inside a fenced code block, and none outside | Invalid: no Slices section |
| D7 | `## Slices` with no `###` | Invalid: no slices |
| D8 | `### S1 Walking skeleton` | Invalid: no colon |
| D9 | `### S01: x`, `### S0: x`, `### Step 1: x` | Invalid id |
| D10 | `### S1:` | Invalid: empty title |
| D11 | `### **S1**: x` and `### s1: x` | Slice `S1` |
| D12 | `### S1: Pay: card only` | `S1`, titled `Pay: card only` |
| D13 | Two `### S1:` headings | Invalid: duplicate id |
| D14 | A `### S3: x` inside a fenced code block or block quote in the section | Not a slice |
| D15 | `#### Notes` inside `S1`, then its `Blocked by:` list | `S1`'s field |
| D16 | `## Rollout` after `S2`, then `### S3: x` | Two slices; `S3` isn't one |
| D17 | A line of text underlined with `---` inside `S2` | Ends the section; any `###` after it isn't a slice |
| D18 | `- Blocked by: S1`, `1. Blocked by: S1`, `* blocked  BY: s1` | Valid `Blocked by:` |
| D19 | `Blocked by: S1` as a nested list item only | Invalid: no `Blocked by:` |
| D20 | `Blocked by:` only in an item's second paragraph | Invalid: no `Blocked by:` |
| D21 | `Blocked by: S1` as a paragraph, not a list item | Invalid: no `Blocked by:` |
| D22 | Two `Blocked by:` items in `S2` | Invalid |
| D23 | `S2` `Blocked by:` `S1,` / `S1,,S3` / `S1 S3` / `none, S1` / `S9` / `S1, S1` / `S2` | Invalid, each |
| D24 | `S1` `Blocked by: S2`, `S2` `Blocked by: S1` | Invalid: cycle |
| D25 | `Blocked by: NONE` | Valid |
| D26 | `- **Dropped:** cut from scope` in `S2` | `S2` dropped |
| D27 | `Dropped:` with an empty reason, or two `Dropped:` items | Invalid |
| D28 | `S2` dropped and `S3` `Blocked by: S2` | Valid; `S3` isn't blocked by `S2` |
| D29 | No `Delivers:` or `Acceptance:` items | Valid |

### 3.7 ADRs

| Id | Given | Run | Expect |
|---|---|---|---|
| A1 | `docs/adr/10-use-go.md`, `status: accepted`, `superseded_by: null` | `adp list --adrs` | `ADR-10-use-go`, no scope, accepted |
| A2 | `products/app1/docs/adr/10-x.md`, `status: superseded`, `superseded_by: ADR-12-y` | `adp list --adrs` | `ADR-10-x`, scope `products/app1`, superseded by `ADR-12-y` |
| A3 | `docs/adr/use-x.md` | `adp list --adrs` | `use-x` |
| A4 | An ADR with no frontmatter, unparseable frontmatter, or `status: proposed` | `adp list --adrs` | Listed with no status; no finding |
| A5 | `docs/adr/README.md` | `adp list --adrs` | Not listed |
| A6 | `docs/adr/old/10-x.md` | `adp list --adrs` | Not listed |
| A7 | ADRs in `products/app1/docs/adr/` and `products/app1/sub/docs/adr/` | `adp list --adrs products/app1` | Only the first directory's |
| A8 | ADRs in `docs/adr/` and `libs/x/docs/adr/` | `adp list --adrs .` | Only `docs/adr/`'s |
| A9 | No directory `no/such` | `adp list --adrs no/such` | Error; exit 1 |
| A10 | `libs/x` exists with no `docs/adr/` | `adp list --adrs libs/x` | Empty list; exit 0 |
| A11 | `docs/adr/10-a.md`, `libs/x/docs/adr/10-b.md`, `docs/adr/100-c.md` | `adp list 10` | ADRs `ADR-10-a`, `ADR-10-b` |

### 3.8 List forms and `adp check`

| Id | Given | Run | Expect |
|---|---|---|---|
| L1 | Base | `adp list` | Change `#10` with its folder, `S1` `#11` Ready to start, `S2` `#12` Blocked; quickfix `#20` Ready to start; no findings; `#30` not listed |
| L2 | As P5 | `adp list` | As L1, plus `pr-field-invalid` in no change |
| L3 | `#30`'s body has `ADP-Slice: S3`; no PR names it | `adp list` | Not reported (not read, §2.4); `adp list 30` reports `stray-slice-line` |
| L4 | Base | `adp list --changes` | `#10`, its folder, In progress; no slices; `#20` not listed |
| L5 | As K10 | `adp list --changes` | `#10` with its findings in place of a status |
| L6 | As S17 | `adp list` | `open-slice-under-closed-change`, reached through the change folder |
| L7 | Base | `adp list 12` | `S2` Blocked by `S1`; change `#10` In progress |
| L8 | `#11` is closed; `design.md` adds `S3`, with no ticket, and `S4`, dropped | `adp list 10` | One line each: `S1` `#11` closed, `S2` `#12` Ready to start, `S3` no ticket, `S4` dropped |
| L9 | — | `adp list 5`, `adp list 99` | Error: not an issue; exit 1 |
| X1 | Description `ADP-Ticket: #11` / `none` / no line | `adp check` | Pass |
| X2 | Unfilled template / two `ADP-Ticket:` lines / `#5` / `#99` | `adp check` | Fail, naming the problem |
| X3 | Names closed `#20`, or `#30` | `adp check` | Pass |
| X4 | Changes `docs/changes/10-pay/design.md`, valid at head | `adp check` | Pass |
| X5 | Changes it to fail any D row | `adp check` | Fail, listing the problems with lines |
| X6 | Changes `docs/design.md`, or `docs/changes/notes/design.md`, to unparseable text | `adp check` | Pass |
| X7 | Deletes `docs/changes/10-pay/design.md` | `adp check` | Pass |
| X8 | Adds `docs/changes/40-new/design.md`, invalid, with `spec.md` | `adp check` | Fail |
| X9 | No PR number, outside an Actions `pull_request` event | `adp check` | Error; exit 1 |

### 3.9 Environment and errors

| Id | Given | Run | Expect |
|---|---|---|---|
| E1 | No `gh` login and no token in the environment | Any command | Says to run `gh auth login`; nothing else; exit 1 |
| E2 | Working directory isn't a clone | `adp list` | Error; exit 1 |
| E3 | A GitHub request fails partway, including a rate limit | `adp list` | Error saying what failed; no partial report; exit 1 |
| E4 | The host has no sub-issues field | `adp list` | "This GitHub host doesn't support sub-issues"; exit 1 |
| E5 | The fetch of `main`'s head commit fails | `adp list` | Error; exit 1 |
| E6 | A token that can only read | Every command | Works |
| E7 | Any state | Every command | Working tree, index, refs (including `FETCH_HEAD`) and git config unchanged; at most new objects |
| E8 | Any error | Any command with `--json` | A JSON error document; exit 1 |
| E9 | — | `adp --version`, and any `--json` output | The version built from the shared version value; exit 0 |
| E10 | — | `adp --help`, `adp list --help`, `adp check --help` | Usage text; exit 0 |

### 3.10 Skill decisions

Checked by review until each skill exists; the CLI supplies the kind, status and findings each row decides from. "Hint" means adp.md §5's row for that skill.

| Id | Given | Skill | Expect |
|---|---|---|---|
| SK1 | No issue | `spec` | Fast-path check first; on confirmation, creates the change ticket with `adp:change` |
| SK2 | `#30` | `spec` | Adopts it on confirmation, adding `adp:change` |
| SK3 | `#10` Specifying, with an open PR naming it | `spec` | Warns and asks whether to continue; not a finding |
| SK4 | `#10` Designing, or `#20`, or `#11` | `spec` | Hint: already an ADP ticket |
| SK5 | Replacing closed `#57`, with no issue / adopting `#30` | `spec` | `Replaces #57` in the new ticket's body / in a comment on `#30` |
| SK6 | `#10` Specifying / Designing / past Designing | `design` | Hint / normal / hint |
| SK7 | `#10` Designing, with an open PR naming it | `design` | Warns and asks whether to continue |
| SK8 | `#10` Specifying or Designing | `tickets` | Hint |
| SK9 | As S7 | `tickets` | One confirmation, then creates the `S3` ticket with the §5 body and a sub-issue link; edits nothing else |
| SK10 | As K10 or S19 | `tickets` | Creates nothing; reports the findings |
| SK11 | `#10` closed | `tickets` | Hint |
| SK12 | `#11` Ready to start | `implement` | Plan, self-assignment, test-first build, PR naming `#11`; reminds to run `closeout` |
| SK13 | `#12` Blocked / `#10` / closed `#11` | `implement` | Hint, each |
| SK14 | `#30` | `implement` | Takes it as a quickfix; the plan's approval covers adding `adp:quickfix` |
| SK15 | `#11` assigned to someone else, or with an open PR | `implement` | Warns and asks whether to continue |
| SK16 | `#11` | `closeout` | Hint: re-run on the change ticket |
| SK17 | `#11` Ready to close, `#12` In progress | `closeout` on `#10` | One confirmation; closes `#11` as *completed*; reports `#12` |
| SK18 | `#10` Ready to close | `closeout` on `#10` | Confirms the acceptance criteria, then closes `#10` as *completed* with a closing comment |
| SK19 | Any finding in change `#10` | `closeout` on `#10` | Closes nothing in the change |
| SK20 | `#20` Ready to close | `closeout` on `#20` | One confirmation; closes it as *completed* |
| SK21 | Open PR, on any base, naming `#10` or one of its slice tickets | `abandon` on `#10` | Lists the PRs and stops |
| SK22 | No open PRs; merged PRs name `#11`; `docs/adr/10-a.md` exists | `abandon` on `#10` | Lists the merged PRs and `ADR-10-a`, warns, one confirmation; closes `#11`, `#12`, `#10` as *not planned* |
| SK23 | As SK22 | `abandon` on `#12` | Closes `#12` only; warns about the spec and design |
| SK24 | As S19 or S20 | `abandon` on `#12` | Doesn't stop: decides from kinds and PRs |
| SK25 | As K7 | `abandon` on `#10` | Not normal: a sub-issue isn't a slice ticket |
| SK26 | `#30` / a closed ticket | `abandon` | Hint, each |
| SK27 | `#10` open | `adr` | Normal; ADR named `10-<slug>.md` |
| SK28 | No ticket, `#30`, `#11`, a closed ticket, or `#20` named by a PR | `adr` | Hint, each |
| SK29 | No issue, `#30`, or `#20` | `quickfix` | Normal; with `--adr`, `#20` only if no PR names it |

## 4. Acceptance criteria

1. Every CLI row in §3 is an automated test, named by its id, that passes on Linux and macOS without network access.
2. E6 and E7 are tested against live GitHub with a read-only token, and pass.
3. The JSON reference document covers every command's output and every finding code in §2.5, and tests validate the CLI's output against it. A test checks the reference document's findings section against the CLI's finding catalogue, code by code and hint by hint. A reviewer confirms a skill could be written from it without reading the CLI's source.
4. The GitHub contract suite, run by hand against the scratch repository, covers every behavior listed in §2.11 and passes, and every fixture assumption in the CLI's tests traces to a contract test.
5. The `adp-check` workflow runs on this repository's PRs, passes a PR with a valid field, and fails one whose field is invalid.
6. `adp list 1`, run in a clone of this repository, reports change `#1` with the status adp.md §5 gives it at that time.
7. Every skill row in §3.10 has been reviewed against adp.md and the CLI's output, and the CLI supplies everything each row decides from.
