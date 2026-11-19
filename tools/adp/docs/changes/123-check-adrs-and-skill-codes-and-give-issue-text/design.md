# Design: Check ADRs and skill codes, and give issue text

Change ticket: #123. This design covers *how* `adp check` checks ADR files, how `adp implement` and `adp quickfix` give the issue's text, and how `adp-bundle` checks the codes the skills cite, as `spec.md` specifies. It extends the designs of changes #1, #32, #54, #94 and #103 (`tools/adp/docs/changes/`), here called *#1's*, *#32's*, *#54's*, *#94's* and *#103's design*, rather than restating them. Terms are defined in `tools/adp/docs/glossary.md`.

The change has no ADR. Spec §2.7 asks whether the Principle 1 exception passes the ADR tests. It doesn't: dropping the ADR checks is one PR, and nothing depends on them, so it isn't hard to reverse. adp.md §7 already records the exception and why, with the spec's PR. None of the decisions below is hard to reverse either.

## Design

### `adp check` and ADR files

**Which files.** `rules.CheckedADRs(pr)` gives the PR's ADR files, by `grammar.ADRs` over the paths of `pr.Files` that aren't `DELETED`, each with whether it's *added* (`ADDED` or `COPIED`) or *changed* (any other change type, `RENAMED` included). It's empty, and nothing more is read, unless the PR has exactly one valid `ADP-Ticket:` line (spec §2.1, Which PRs).

**What's read.** When `CheckedADRs` isn't empty, `newCheck` reads two more facts, after the ones it reads today:

- **The head's tree.** A new `Source` method, `HeadTree(ctx, repo, pr) ([]string, error)`, lists every file path in the PR's head commit. The GitHub reader makes one REST call to the PR's head repository, `GET repos/{owner}/{name}/git/trees/{headOid}?recursive=1`, through the REST client `source` already holds for GitHub's render. It keeps only `type: blob` entries. A response with `truncated: true` is an error: "can't list pull request #N's files at its head: GitHub truncated the tree". It's never a partial answer. `Reader.PR` also reads `headRepository { owner { login } name }`, as a new `model.PR.HeadRepo`, `owner/name`, because a fork's head commit is read from the fork, as `HeadContents` already does. The paths go in a new `model.Facts.HeadPaths`, read only by `adp check`.
- **The ADR files' text,** by `HeadContents` and into `Facts.Files`, as `design.md` is read today.

**The rules.** `rules.Check` adds one failure, with the code `adr-invalid`, for each ADR file with any problem, after the `design-invalid` failures, by path. With `ADP-Ticket: #<N>` and `named := rules.NamedFor(f.HeadPaths, <N>)`, a file's problems are, in this order:

| Rule (spec §2.1) | Applies to | Problem's message |
|---|---|---|
| The PR names a ticket | added, `ADP-Ticket: none` | ``the PR adds an ADR, but its `ADP-Ticket:` is `none`: an ADR is named for its ticket`` |
| The name fits the ticket | added | ``its name isn't `<N>-<slug>.md`, with <N> the ticket the PR names, #<N>`` |
| The slug is unique | added, name fits | ``its slug `<slug>` is also that of <path>, named for #<N>``, once for each other file in `named` with the same slug |
| Frontmatter is there | added | ``it has no frontmatter: an added ADR starts with `status: accepted` and `superseded_by: null` `` |
| Frontmatter parses | added, or changed with frontmatter | `its frontmatter doesn't parse: <the YAML error>` |
| `status` | added | ``its `status` is `<v>`, not `accepted` `` (or "has no `status`") |
| `status` | changed with frontmatter | ``its `status` is `<v>`, not `accepted` or `superseded` `` |
| `superseded_by` | added or changed | ``its `superseded_by`, `<v>`, names no ADR at the PR's head``. A value that is not a string, null or empty gives ``its `superseded_by` isn't an ADR's name`` |

`superseded_by` names an ADR when it equals the `Name` of an entry in `grammar.ADRs(f.HeadPaths)`, such as `ADR-12-use-go` or a pre-ADP ADR's file name without `.md`. With `ADP-Ticket: none`, an added file gets only the first problem and the frontmatter rules, since it has no ticket to name it for.

Each problem is a `grammar.Problem`. Its `Line` is the line of the frontmatter key it concerns, and 1 for the name, the slug and the frontmatter as a whole. The failure's `message` is ``<path> isn't a valid ADR``.

**The frontmatter parser.** `grammar.ParseADRFrontmatter` keeps its signature and meaning for `adp list` (spec §1 Constraints). A new `grammar.ADRFrontmatterOf(data)` shares its delimiters. It gives whether there is frontmatter, the YAML error if it doesn't parse, and the `status` and `superseded_by` nodes with their lines, for the rules above. `ParseADRFrontmatter` is rewritten on it, so both read the delimiters the same way.

**The hint.** `adr-invalid` is in neither the finding catalogue nor the refusals: `adp list` doesn't report it (spec §2.1, The failure). It goes in a new `rules.CheckFailures` catalogue, which `rules.hint` also searches:

> Fix each problem in this PR. An added ADR is `<N>-<slug>.md`, named for the ticket the PR names, with a slug no other ADR named for it has, and starts with `status: accepted` and `superseded_by: null`. A `superseded_by` names an ADR at the PR's head, such as `ADR-12-use-go` (Naming, Frontmatter).

**The JSON.** `checkJSON` gives `path` and `problems` for `adr-invalid` as it does for `design-invalid`, with `path` the ADR file's path at the head. `internal/reference/check.yaml` describes `adr-invalid` in `failures[].code`, its `path` and `problems`, the order in `failures`, and what `passed` covers. The command's `Long` help says it fails an invalid ADR file, and the root's `check` description gains "ADR files".

**The skills.** [Check the PR](../../../references/pull-requests.md) in `references/pull-requests.md` names what `adp check` fails. It gains ADR files, and says to run the check once a PR that adds or changes an ADR is open, and after each later push that changes one, as it does today for `design.md`. An `adr-invalid` failure is fixed by following its hint, under the existing "any other code" rule.

### The issue's text in `adp implement` and `adp quickfix`

`plan`'s implement and quickfix evidence gain `Title` and `Body`, filled from the `model.Issue` the plan already reads, as `SpecEvidence` is. Both write-plan JSON builders give `title` and `body` whenever the input is taken, null when it isn't, and nothing in an apply run (spec §2.2). `internal/reference/implement.yaml` and `quickfix.yaml` describe them with `spec.yaml`'s wording, adjusted for each command's inputs.

`skills/adp-implement/SKILL.md` and `skills/adp-quickfix/SKILL.md` replace their `gh issue view` calls with "the write plan's `title` and `body`". No other file in `skills/` or `references/` runs a `gh` command that reads an issue (SK59, checked by grep in review).

### The two redundancies

- **`references/adr.md`,** in its step on superseded ADRs, reads the ADRs from the listing [`reading.md`](../../../references/reading.md)'s step already gave at the same `commit`, rather than running `adp list --adrs`.
- **`references/cli.md`,** Calling the CLI: every command reads the default branch from GitHub and runs inside a clone, except `adp check`, which needs none.

### `adp-bundle` and cited codes

**The CLI's codes.** A new `cli.Codes()` gives every code the CLI can print as a code: the finding catalogue, `rules.Refusals`, `rules.CheckFailures`, `plan.Hints` (the reports' and stops' codes), `plan.Warnings`, and the error codes `pr-refused`, `write-plan-changed` and `write-failed`, which become constants in `internal/cli`. `adp-bundle` imports it, since both are in the `adp` module.

**What counts as a cited code.** In every Markdown file of the built bundle, each SKILL.md and each copied reference, the glossary included, `adp-bundle` reads every inline code span with goldmark, as `checkLinks` already parses the files. A span whose whole text matches `^[a-z]+(-[a-z]+)+$` is a cited code unless:

- it is the name of a skill in the bundle, such as `adp-design`; or
- it is in `nonCodes`, a list in `cmd/adp-bundle` of words known not to be codes. Today that's the example slug `idempotency-via-request-hash` and the example branch kind `skill-version`.

Spans in fenced code blocks aren't code spans, and aren't read. A span that starts with a digit, such as `103-spec`, doesn't match.

**The three failures.** Each says which case it is. Each runs over the source tree once, not per built skill, so a shared reference fails once:

- **An unknown code:** ``<file>:<line>: `<span>` isn't a code the CLI gives. Fix it, or if it isn't a code, add it to adp-bundle's non-code list``.
- **An unused exception:** ``adp-bundle's non-code list has `<word>`, which no skill or reference uses. Remove it from the list``.
- **An exception that is a code:** ``adp-bundle's non-code list has `<word>`, which is a code the CLI gives. Remove it from the list``.

`<file>` is the source path, such as `references/cli.md` or `skills/adp-spec/SKILL.md`. `<line>` comes from the span's segment.

**`cli.Codes()` stays complete.** `refDoc.check`, which every JSON row already passes through (#103's design), also checks that each `code` value in a document is in `cli.Codes()`. A code the CLI prints but `Codes()` leaves out then fails a scenario test.

## Test seams

The seams are the existing ones: `cli.Run` with the `fake` Source and Writer for CLI rows, offline, as in #94's and #103's designs; `adp-bundle`'s build tests for build rows; and the contract suite for GitHub's own behavior.

- **X15–X29:** the check runner (`runCheckRow`) with a fake `HeadTree`, which serves the row's head paths, built from #1's base state plus the row's files, and `HeadContents`. The fake's `HeadTree` fails the test if it's called for a PR with no ADR file, so "read only when needed" is checked too.
- **The tree read:** a `github` reader unit test on a recorded response, for `blob` filtering and a `truncated: true` error; and a contract test that reads a scratch PR's head tree with `recursive=1` and finds a nested `docs/adr/` file. That test checks GitHub's behavior only: the call, the `truncated` field, and that a PR's `headRepository` gives the repository to read.
- **I14, I15, Q12–Q14:** the scenario tables' runner, comparing `title` and `body`.
- **B8–B10:** `adp-bundle`'s build tests. B8 builds the source tree. B9 and B10 build a copy with one citation changed. Further tests cover the unused exception and the exception that is a code, each checking its message.
- **`cli.Codes()`:** `refDoc.check`, as above.
- **SK57–SK60** are checked by review (spec §4, criterion 2).

## Slices

### S1: adp check fails invalid ADR files

- **Delivers:** `HeadTree` and `PR.HeadRepo` in the Source and the GitHub reader; `CheckedADRs`, the ADR rules and the `adr-invalid` failure with its hint in `rules.CheckFailures`; `ADRFrontmatterOf`, with `ParseADRFrontmatter` rewritten on it; `adr-invalid`'s `path` and `problems` in `checkJSON`; `check.yaml` and the command's help; and `pull-requests.md`'s Check the PR naming ADR files.
- **Acceptance:** rows X15–X29 are automated tests, named by their ids, that pass offline on Linux and macOS; `adp list --adrs` gives the same output on the base state as before; the tree-read unit test passes, and the contract test passes against the scratch repository.
- **Blocked by:** none

### S2: Skills read the issue's text from the write plan

- **Delivers:** `title` and `body` in `adp implement`'s and `adp quickfix`'s write plans, described in `implement.yaml` and `quickfix.yaml`; `adp-implement` and `adp-quickfix` reading them in place of `gh issue view`; `adr.md` reusing the reading step's listing; and `cli.md`'s rule on where `adp` runs.
- **Acceptance:** rows I14, I15 and Q12–Q14 are automated tests, named by their ids, that pass offline on Linux and macOS; rows SK57–SK60 have been reviewed against the spec, the skills and the CLI's output; the build produces the nine skills, and Claude Code loads them from `.claude/skills/`.
- **Blocked by:** none

### S3: adp-bundle fails on a code the CLI doesn't give

- **Delivers:** `cli.Codes()`, with the error codes as constants; `refDoc.check` checking every printed code against it; and `adp-bundle`'s cited-code check, with `nonCodes` and its three failures. If S1 has merged, `Codes()` includes `adr-invalid`, which `pull-requests.md` then cites. If S1 merges later, it adds `adr-invalid` to `rules.CheckFailures`, which `Codes()` reads.
- **Acceptance:** rows B8–B10, and the tests of the unused exception and of the exception that is a code, are automated tests that pass offline on Linux and macOS; every scenario test passes with `refDoc.check`'s new check; the build produces the nine skills, and Claude Code loads them from `.claude/skills/`.
- **Blocked by:** none
