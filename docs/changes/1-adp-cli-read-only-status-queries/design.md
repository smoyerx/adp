# Design: `adp` CLI, read-only status queries

Change ticket: #1. This design covers *how* the `adp` CLI does what `spec.md` specifies. Rules come from `tools/adp/docs/adp.md`, exact grammar and behavior from `spec.md`; this document points to them rather than restating them. Terms are defined in `tools/adp/docs/glossary.md`.

## Design

### Language, module and layout

The CLI is a standalone Go program built on GitHub's `cli/go-gh` (ADR-1-standalone-go-cli). Everything lives under `tools/adp/`, which is one Go module and also the ADP bundle's root:

```text
tools/adp/
  go.mod, go.sum        module path `adp`
  VERSION               the one version value for the CLI and the skill bundle
  version.go            package adp: embeds VERSION
  cmd/adp/              main: calls internal/cli
  internal/
    cli/                commands, arguments, text and JSON output, exit status
    model/              the facts a command reads, and the reports it gives
    rules/              kinds, statuses and findings: pure functions of the facts
    grammar/            metadata lines, the slice format, change-folder and ADR paths, ADR frontmatter
    github/             the GitHub reader (GraphQL through go-gh)
    gitsnap/            the default-branch snapshot (git subprocesses)
    contract/           the GitHub contract suite (build tag `contract`)
    live/               the live read-only tests (build tag `live`)
  references/
    adp-json.yaml       the JSON reference document
  docs/                 adp.md, glossary, changes/, adr/
```

- **Layout.** `go.mod` at the module root, one directory per binary under `cmd/`, and packages no one else imports under `internal/`, as in Go's [module layout guide](https://go.dev/doc/modules/layout). Directories without `.go` files, such as `docs/` and `references/`, are ignored by Go's tools. A later build step for each agent harness (adp.md §9) leaves the Go files out of the packaged bundle.
- **Module path `adp`.** It names no repository, so moving ADP changes nothing. A path with no dot is valid for a module that is never downloaded, as Go's tutorials' `example/hello` is. Release and installation (#3) set the published path once ADP's home repository is settled.
- **The version value is `tools/adp/VERSION`**, holding a bare semantic version such as `0.1.0`. The root package embeds it with `//go:embed`, so a plain `go build`, as in CI, reports the right version with no build flags. `//go:embed` can't reach a file above its module's root and refuses symlinks, which is why the module root is the bundle root. Go's own versioning comes from git tags, which version only the Go module, carry a subdirectory prefix tied to this repository, and are missing from CI's shallow checkouts; #3 can create tags from `VERSION` at release time. `adp --version` and every JSON document carry this value (spec §2.2).
- **Go version.** `go.mod`'s `go` line is the Go release current when S1 starts; CI reads it with `actions/setup-go`'s `go-version-file`.
- **Dependencies.** `github.com/cli/go-gh/v2` for `gh`'s login, host and repository resolution and its GraphQL client; `github.com/spf13/cobra` for commands, interspersed flags and per-command `--help`; `github.com/yuin/goldmark` with no extensions, a CommonMark parser, for the slice format (ADR-1-strict-artifact-parsing); `go.yaml.in/yaml/v3` for ADR frontmatter and the reference document. No other third-party modules without a design amendment.

### Location independence

Everything ADP has lives under `tools/adp/`, except three workflow files, since GitHub runs workflows only from `.github/workflows/` at the repository root:

- `adp-check.yml`, the `adp-check` check every PR gets (below);
- `adp-test.yml`, ADP's own CI: `go test ./...` in `tools/adp` on Linux and macOS, on PRs that change `tools/adp/**` (spec §4, criterion 1);
- `adp-live.yml`, the live tests (Test seams), run on demand and on PRs that change them.

Moving ADP to another repository is one subtree move plus those three files, whose `tools/adp` paths are updated if the subtree's path changes. A reusable workflow for other repositories comes with release and installation (#3).

### Facts, rules and output

Each command runs in three steps:

1. **Read.** The command reads the facts it needs (spec §2.4) through one interface, `Source`, into a `model.Facts` value: the repository and its default branch's name and head commit; the issues read, each with its number, state, close reason, labels, body, parent and sub-issues; the PRs read, each with its number, state, base, description and, for `adp check`, changed files; and, from the default branch's head commit, the paths of every change folder and ADR with the contents of each `design.md` and ADR. `Source` has a real implementation, the GitHub reader plus the snapshot, and a fake one for tests (Test seams).
2. **Decide.** `rules` works out kinds, statuses and findings from `model.Facts` alone, as pure functions: no I/O, no clock, no environment. Each finding carries its code, its subjects, the changes and quickfixes it belongs to (spec §2.5) and a detail. The finding catalogue, each code with its hint, is one Go table in `rules`.
3. **Write.** `cli` renders the report as text, or with `--json` as one JSON document, and sets the exit status (spec §2.10). The text layout isn't a contract.

**JSON.** Every document is an envelope `{"version", "command", "result"}`, or `{"version", "command", "error"}` when the command couldn't answer. Field names are `snake_case`. Shapes for each command are in `references/adp-json.yaml`.

**The JSON reference document** is `tools/adp/references/adp-json.yaml`. It ships in the bundle at the same version as the skills that read it, and adp.md §7 Packaging already puts the findings and their hints in `references/`. It holds:

- `envelope`: the common fields;
- one entry per command form, giving each field's name, type, whether it is always present, and its description, nested as the JSON nests;
- `findings`: each code with its subjects and its hint, the living copy of spec §2.5.

Comments explain the document to people; every scalar value is quoted, so YAML never reads `#11` as a comment or `none` as anything but text. It has three uses: skills read it at runtime to interpret `--json` output, skill authors write against it, and the CLI's tests check the CLI against it (Test seams).

### The GitHub reader

The reader in `internal/github` sends only GraphQL queries, never a mutation (spec §2.9), through go-gh's client, which uses `gh`'s host and login or `GH_TOKEN`/`GITHUB_TOKEN` (spec §2.10).

- **Repository.** As `gh` resolves it: `GH_REPO`, then the remote `gh repo set-default` marked (git config `remote.<name>.gh-resolved`), then go-gh's remote order. S1 checks whether go-gh's `repository.Current()` honors the second step, and adds it if not. One query gives the default branch's name and head commit.
- **Issues.** Open issues by label, one paged query per ADP label, each issue with its sub-issues inline. Issues by number (change-folder numbers, numbers PRs name, `adp list <N>`) through aliased `issueOrPullRequest(number:)` fields, up to 20 per query (Paging, below), so a number that is a PR or no issue is told apart from an issue (spec §2.10). Each issue is read with its `state`, `stateReason`, `body`, labels, `parent` (with the parent's labels) and `subIssues`, each sub-issue with the same fields. Native `blockedBy` and `subIssuesSummary` are never queried (adp.md §5 Tickets).
- **Open PRs.** One paged query of every open PR, whatever its base, with its number, base and description (spec §2.3).
- **Merged PRs for a ticket.** Aliased `timelineItems(itemTypes: [CROSS_REFERENCED_EVENT])` on each ticket, up to 50 tickets per query. A source counts only if it is a PR in the same repository, `MERGED`, with the current default branch as its base, and its current description's field names the ticket (spec §2.3). A PR is counted once however many events it has.
- **Paging.** Every connection is read 100 nodes at a time, except the lists of open issues by label (below), and followed to its end: sub-issues, labels, timeline items and the issue and PR lists. A batch's leftover pages are fetched by follow-up queries for just those connections. GitHub refuses a query that could return more than 500,000 nodes, counted from the query's page sizes. An issue read by number, with its own and its parent's sub-issues and their labels, could return about 20,000 nodes, and one read by label about 10,000. So issues by number are read 20 to a query, and the lists of open issues by label 40 issues a page; a contract test sends each at its full size.
- **Errors.** No retries. Any failed request, including a primary or secondary rate limit, ends the command with an error naming what failed, and no partial report (spec §2.10, E3). A GraphQL error saying a field doesn't exist, on `subIssues` or `parent`, is reported as "this GitHub host doesn't support sub-issues" (E4); the reader keeps a small map from field to feature, and never probes the host.
- **Scale.** `adp list` costs a fixed number of queries for each 20 tickets plus one page for each 100 open PRs; its cost grows with open work, not with PR history. GraphQL's point budget (5,000 an hour on GitHub.com) is far above what one run needs.

### The default-branch snapshot

`internal/gitsnap` reads git facts from the default branch's head commit, reported by GitHub, never from the working tree, a local branch or a remote-tracking branch (spec §2.3, §2.9). It runs `git` as a subprocess, with `GIT_TERMINAL_PROMPT=0` so a fetch that needs credentials fails rather than prompting.

1. **Inside a clone.** `git rev-parse --git-dir`; failure is "not inside a clone" (E2). A shallow clone (`git rev-parse --is-shallow-repository`) is an error saying `adp list` needs a full clone, since fetching into one would rewrite `.git/shallow`.
2. **The remote.** The remote whose URL names the resolved repository's host, owner and name, compared case-insensitively; none is an error.
3. **Fetch by commit,** only if `git cat-file -e <oid>^{commit}` fails:

    ```bash
    git -c gc.auto=0 -c maintenance.auto=false -c fetch.writeCommitGraph=false \
      fetch --no-write-fetch-head --no-tags --no-recurse-submodules --no-auto-maintenance <remote> <oid>
    ```

    The refspec is a bare commit id with no destination, so no ref is updated, and no configured refspec matches it, so there is no opportunistic remote-tracking update. `--no-write-fetch-head` leaves `FETCH_HEAD` alone, and the `-c` settings stop the fetch running garbage collection or maintenance. The only change is new objects (spec §2.9, E7). Failure is E5. It uses the developer's own git credentials for that remote.
4. **Read.** `git ls-tree -r -z --full-tree <oid>` lists every path once; change folders (spec §2.6.3) and ADRs (§2.6.4) are matched against it in Go. Contents of each `design.md` and ADR come from one `git cat-file --batch` process. Neither touches the index. On a very large tree, `ls-tree` is linear in its size; that is accepted until real use shows it matters.

### `adp check`

`adp check` needs no clone (spec §2.3, §2.8).

- **Which PR.** Given a number, that PR. Otherwise, when `GITHUB_EVENT_NAME` is `pull_request`, the number in the event payload at `GITHUB_EVENT_PATH`, with the repository from `GITHUB_REPOSITORY`; else an error (X9).
- **What it reads.** The PR's *current* description and its changed files (path and change type, paged) through the API, not the event payload, so a run always checks the latest description. For each added, modified or renamed file whose head path is a change folder's `design.md` (spec §2.6.3), the content at the head commit through `headRepository { object(expression: "<oid>:<path>") }`, which also works for PRs from forks. A deleted `design.md` isn't read (X7). The number the field names is checked with `issueOrPullRequest`.
- **What it reports.** The same metadata-line and slice-format parsers as `adp list` (spec §2.6), with every failure listed.

### The `adp-check` workflow

`.github/workflows/adp-check.yml`, run on `pull_request` events of types `opened`, `edited`, `synchronize` and `reopened` (spec §2.8), with `permissions: {contents: read, pull-requests: read, issues: read}`:

1. `actions/checkout` of the **default branch** (`ref: ${{ github.event.repository.default_branch }}`), sparse to `tools/adp`, without persisted credentials.
2. `actions/setup-go` with `go-version-file: tools/adp/go.mod`.
3. `go build ./cmd/adp` in `tools/adp`, then `adp check`, with `GH_TOKEN: ${{ github.token }}`.

The job is named `adp-check`, which is the status check's name. Actions are pinned by commit.

- **Built from the default branch, never from the PR.** Built from the PR's own code, a PR could change the checker that checks it. Building from the default branch also avoids the PR's merge ref, which is gone once the PR has merged, when an `edited` event re-runs the check. The PR's `design.md` is still read at its head commit, through the API.
- **The workflow file itself comes from the PR.** With `pull_request`, GitHub runs the workflow file as it is on the PR, so a PR can weaken its own check by editing it. That is accepted: an edit to the workflow is plainly visible in review, and a repository that wants more can protect the file with a code-owners rule. `pull_request_target`, which runs the default branch's file, was considered; it is untested for ADP's needs (re-runs on `edited` for merged PRs, ruleset gating) and would mean amending spec §2.8 and §2.11.
- **Order of delivery.** The workflow builds `adp check` from the default branch, so it can't merge before the command. S8 delivers them as two PRs: the command, then the workflow.

## Test seams

Three seams, each tested at the highest level it can be.

### Scenario seam

The scenario table (spec §3) runs offline through the real command entry point, `cli.Run(ctx, args, env, Source)`, which returns stdout, stderr and the exit status. Only `Source` is faked.

- **Fixtures are Go builders,** generated at test time: `base()` builds spec §3's base state as `model.Facts`, and each row applies its change to it, such as `withLabel(30, "adp:quickfix")` or `withDesign("docs/changes/10-pay", "D5")`. Each test is named by its row id (`TestScenarios/K1`), so the spec's table and the test list compare directly.
- **No change folder is ever committed as a real directory**, since a committed copy would itself be a change folder, read by `adp list` in this repository. Paths exist only as strings in fixtures. The D rows' `design.md` texts are files in a flat `internal/cli/testdata/designs/`, named by row id (`D5.md`), placed at a change folder's path only inside the fake.
- **Each row checks text and JSON.** The JSON output of every row is checked against `references/adp-json.yaml`: each field path and type it produces must be documented. After all rows run, every documented field must have appeared in some row's output, so the document can't hold stale fields.
- **The catalogue test** decodes `references/adp-json.yaml` strictly, rejecting unknown keys, and compares its `findings` with `rules`' catalogue code by code and hint by hint (acceptance criterion 3).
- **Parsers** also have their own table tests in `internal/grammar`, for detail the scenario rows don't reach, such as line numbers in every problem.

### Git seam

`internal/gitsnap` is tested against temporary local repositories with no network: a bare repository as the remote, a clone of it, and commits made after the clone, so the head commit must be fetched.

- **Read-only.** Before and after each run the test records `git for-each-ref` (including `HEAD`), the presence and bytes of `.git/FETCH_HEAD`, `git config --list --local`, the index file's hash, `git status --porcelain`, and `.git/shallow`; all must match, with at most new objects (the local half of E7).
- **Errors.** Not a clone (E2), a shallow clone, no matching remote, and a fetch from a remote that is gone (E5).

### GitHub seam

- **The GitHub contract suite** (`go test -tags contract ./internal/contract/...`) runs by hand against the scratch repository named by `ADP_SCRATCH_REPO` (smoyerx/adp-scratch for now), with a write token in `ADP_SCRATCH_TOKEN`, separate from the CLI's and limited to that repository (spec §2.11). It creates each state with `gh` and reads it back **through the CLI's own GitHub reader**, so it tests GitHub's behavior and the reader's queries together, and each fixture assumption traces to a test that asserts it. On failure, a test prints the raw GraphQL response beside the facts it expected, so a reader bug and a change in GitHub's behavior can be told apart. It first checks the scratch repository's setup (public, a ruleset requiring `adp-check` with no bypass actors, the stub `adp-check` workflow) and stops with a clear message if anything is missing. The setup steps, written for a person with admin rights, are in `internal/contract/README.md`. Tests capture the numbers of what they create and close what they opened. Procedures come from `tools/adp/bootstrap-prototypes/github-contract/`.
- **The live tests** (`go test -tags live ./internal/live/...`) build the CLI and run every command against this repository with a read-only token in `ADP_READONLY_TOKEN` (E6), in a fresh full clone, with the same before-and-after checks as the git seam (E7). `adp-live.yml` runs them on `workflow_dispatch` and on PRs that change them, with `permissions: {contents: read, issues: read, pull-requests: read}` and the workflow's own token as `ADP_READONLY_TOKEN`, so no personal token is kept for them. Run by hand without `ADP_READONLY_TOKEN`, they use the developer's `gh` login and check E7 only, since a token that can write can't show the CLI never writes.

### Acceptance criteria

| Spec §4 | Met by |
|---|---|
| 1. Every CLI row is an automated test, offline, on Linux and macOS | The scenario seam and the git seam; each slice adds its rows, and `adp-test.yml`, added in S1, runs them on Linux and macOS |
| 2. E6 and E7 against live GitHub with a read-only token | The live tests, run by `adp-live.yml` (S9) |
| 3. The JSON reference covers every command and finding, validated by tests, and a reviewer confirms a skill could be written from it | The field and catalogue tests; the reviewer's check is in S9 |
| 4. The contract suite covers §2.11 and passes; every fixture assumption traces to a contract test | The contract suite, grown in S2, S4 and S8, run by hand in S9 |
| 5. The `adp-check` workflow passes a valid field and fails an invalid one | S8's second PR, shown on test PRs in this repository |
| 6. `adp list 1` reports change #1's status | Run by hand in this repository (S9) |
| 7. Every skill row reviewed; the CLI supplies what each decides from | Review against `adp-json.yaml` (S9) |

## Slices

Each slice adds its own `--json` output, its part of `references/adp-json.yaml`, and its scenario rows, each tested under its id. A GitHub behavior gets its contract test in the slice that first relies on it.

### S1: Walking skeleton: `adp list <N>` shows an issue's kind

- **Delivers:** in a clone, `adp list <N>` prints an issue's kind and, for a change ticket, its folder, read from live GitHub and the default branch's head commit. It lays the whole path: the module and `VERSION`, go-gh login and repository resolution, the snapshot's fetch and reads, change folders, labels and sub-issues, the `ADP-Slice:` grammar, `Source` and its fake, the scenario harness, `--json` with error documents, `--version`, `--help`, the reference document with its field and catalogue tests, and the `adp-test.yml` workflow.
- **Acceptance:** rows K1–K4, K15, K16, C1, C6–C8, C14, M10, E1, E2, E5, E8–E10 and the git half of E7 pass; `adp list 1` in this repository prints a change ticket and its folder.
- **Blocked by:** none

### S2: Contract suite harness with sub-issue and label tests

- **Delivers:** the `contract` suite, run by hand against the scratch repository: its setup check, its hygiene, the written setup steps, and the tests for the sub-issue and label behaviors S1 reads (spec §2.11, the last four behaviors).
- **Acceptance:** the suite passes against smoyerx/adp-scratch, and stops with a clear message when the ruleset is missing.
- **Blocked by:** S1

### S3: `adp list <N>` reads the slices in `design.md`

- **Delivers:** the slice-format parser (spec §2.6.2). `adp list <N>` on a change ticket lists one line per slice in `design.md`, including dropped slices and slices with no ticket, and a design that doesn't fit gives `design-invalid` with every problem and its line.
- **Acceptance:** rows D1–D29 (through `adp list 10`) pass, D28 apart from its status; C3 and C15 show no slices.
- **Blocked by:** S1

### S4: `adp list <N>` works out ticket and change statuses

- **Delivers:** open PRs, merged PRs found through the timeline, and the `ADP-Ticket:` grammar give every normal status of tickets and changes (adp.md §5 Status), with the evidence, and a finding takes away the status of everything in its change. Contract tests for the timeline behaviors (spec §2.11, the first three).
- **Acceptance:** rows S1–S16, S18, P1, P9, P10, P14, P15, P17, P18, M1–M3, M7, C2, C13, C16, L7 and L8 pass, C6–C8 pass in full, as Specifying (S1 checked only that no folder is found), and C3, C15 and D28 pass in full: C3 and C15 as Designing, and D28 with its `S3` not blocked (this design's S3 shows only the slices); the new contract tests pass.
- **Blocked by:** S2, S3

### S5: `adp list` reports every finding with its hint

- **Delivers:** every finding in spec §2.5 that `adp list <N>` can report, with its hint, its subjects and the changes and quickfixes it belongs to. The other three, `folder-number-not-issue`, `pr-field-invalid` and `pr-names-non-issue`, concern no issue, so only the overview reports them (S6).
- **Acceptance:** rows K5–K14, K17, C4, C5, C11, C12, S17, S19–S23, P11, P12, P16, M5, M6, M8 and M11 pass, and P2 passes through `adp list 11` (the PR doesn't name `#11`).
- **Blocked by:** S4

### S6: `adp list` and `--changes` overview of open work

- **Delivers:** `adp list` and `adp list --changes`, reading what spec §2.4 lists, in batched queries, and the findings only the overview reports: `folder-number-not-issue`, `pr-field-invalid` and `pr-names-non-issue`.
- **Acceptance:** rows L1–L6, E3, E4, C9, C10, P3–P7, P13, M4 and M9 pass, and P2 passes in full, with `adp list`'s `pr-names-non-issue` (S5 covered `adp list 11`).
- **Blocked by:** S5

### S7: `adp list --adrs` and a ticket's ADRs

- **Delivers:** `adp list --adrs [<scope>]` (spec §2.7), and the ADRs named for a change or quickfix ticket in `adp list <N>`.
- **Acceptance:** rows A1–A11 pass.
- **Blocked by:** S1

### S8: `adp check` and the `adp-check` workflow

- **Delivers:** in a first PR, `adp check`. In a second PR, once the first has merged, the `adp-check` workflow on this repository, and contract tests for re-running on `edited` and for a ruleset gating on the latest run (spec §2.11, the fourth and fifth behaviors).
- **Acceptance:** rows X1–X9 pass, and E10 passes in full, with `adp check --help` (S1 covered the other two forms); the workflow passes a test PR with a valid field and fails one with an invalid field (spec §4, criterion 5); the new contract tests pass.
- **Blocked by:** S2, S4

### S9: Live acceptance against this repository

- **Delivers:** the `live` tests and `adp-live.yml`, E6 and E7 against this repository with a read-only token; a full contract-suite run; `adp list 1` in this repository; the review of the skill rows (spec §3.10) and of the reference document; and removal of `tools/adp/bootstrap-prototypes/`, once the contract suite covers every case in it.
- **Acceptance:** spec §4's criteria 2, 4, 6 and 7 are met, and a reviewer confirms a skill could be written from `references/adp-json.yaml` alone (criterion 3).
- **Blocked by:** S6, S7, S8
