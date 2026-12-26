# Design: ADP's remote tests are too slow and run out of GitHub API quota

Change ticket: #204. This is the *how* of `spec.md` in this folder. It builds on #51's design, `docs/changes/51-separate-adp-s-tests-into-local-and-remote-tiers/design.md`, and #3's, `docs/changes/3-adp-release-and-installation/design.md`. Paths are relative to `tools/adp/` unless they start with `.github/`.

## Design

### Where the time and API calls go, before the change (Q3)

Measured from the runner repository's logs and the home repository's runs of 2026-11-30 and 2026-12-01, at `a5f29c2`.

**A PR's live run** (#208's, 4 min 14 s from the home run's start to `adp-live`'s completion):

| Step | Time |
|---|---|
| Home: job start, setup-go (downloads Go; its cache never hits) and mise | 22 s |
| Home: `goreleaser release --snapshot`, four targets, cold module and build caches | 94 s |
| Home: upload `adp-dist`, create the check, dispatch | 5 s |
| Runner: job start, checkout, setup-go, compiling `adp-remote` | 20 s |
| Runner: fetch and install the build, create the repository, set it up with the fixtures | 18 s |
| `TestLive`: about 40 `adp` commands, one after another, about 2.3 s each | 90 s |
| Delete the repository, complete the check | 5 s |

The setup-go cache never hits a PR's first push: a PR can read only its own caches and the default branch's, and no run on the default branch saves one with the build's key.

**A live run's API calls** are almost all GraphQL. GitHub charges a query by the most nodes its page sizes could return, not by what it returns, so a query's cost doesn't depend on the repository. Each query the live suite's commands send was dry-run with `rateLimit(dryRun: true)`:

| Commands | GraphQL points |
|---|---|
| `adp list` and `adp list --changes`: each reads open issues by label twice, at 81 points a page (40 issues × 100 sub-issues, each with its labels and assignees), and the rest at about 4 | about 332 |
| The 27 commands that read tickets by number: each about 7 | about 189 |
| The rest: `--adrs`, `check`, the commands with no issue, the refused apply run, `adp pr` | about 30 |
| **A live run** | **about 550, 11% of the installation's 5,000 an hour** |

`adp-remote`'s own setup sends about 30 REST requests. Three or four PR runs and a release run in one hour exhaust the GraphQL quota, as they did to `v0.1.0-rc.1`'s gate.

**A contract run** takes about 6 minutes of tests, run one after another, and about 6.5 minutes on the runner. Most of it waits on GitHub: `TestCheckRerunsOnEdited` (88 s) and `TestRulesetGatesOnLatestRun` (63 s) wait for the stub `adp-check` after each edit; the cross-reference and closing-keyword tests wait 15 to 35 s each for the timeline. When GitHub rate-limits it, a single test has taken 461 s and 675 s, retrying each minute. Its API calls were never recorded until S1's PR measured them, in an on-demand run of both suites on its head, `c6c7d37`, before any cut, on 2026-12-01: the contract suite took 8 min 0 s on the runner, with 123 REST requests (2.5% of 5,000) and 151 GraphQL points (3.0%), its calls the suite's alone.

### Measuring a run against its budget

`internal/remote` gains the budgets of the spec's §2.2, as a table in code, and measures each suite of a run:

- **Time.** A PR's, a scheduled or an on-demand live run is timed from its home run's start, the `run_started_at` of `build_run`, which the runner reads with the dispatch App's Actions token, to the completion of its check. A release run is timed from its check's creation: before the gate, `adp-release.yml` runs the local tier and builds the draft, which are the release's, not the remote run's (an amendment to the spec's §2.2). A contract run is timed by its `go test`, on the runner. Time spent waiting for quota or for the cap on concurrent runs is subtracted.
- **API calls.** Before and after each suite, the run reads `GET /rate_limit` with the runner App's installation token, which costs no quota, and takes the difference in `used` for `core` and `graphql`, each as a share of its `limit`. The live suite's span starts before setup, so a run's setup counts against its first suite.
- **When the measure isn't the suite's alone.** If the window reset during the suite, or another `adp-runner` run in the runner repository overlapped it, which the run reads from the runner repository's Actions runs with the dispatch App's token, the API calls are reported as not the suite's alone, and an API overrun raises no alert. A time overrun still counts.

Every check's summary gains a table: the suite's time, REST and GraphQL shares, each against its budget. A check that went over keeps its conclusion and adds ", over budget" to its title, such as "Passed, over budget". On a PR, that's all (P2).

### The over-budget alert

The `alert` job of `adp-remote.yml` gains a second trigger: a completed `adp-live`, `adp-contract` or `adp-release-live` check whose title contains "over budget". The `check_run` event carries the title, so every other completed check skips the job, as today. The job runs `go run ./cmd/adp-remote alert`, with the workflow's own token and the event's payload, which:

- does nothing for a check whose commit isn't the default branch's head when it runs, unless it's a release check (W4);
- otherwise opens the issue titled "`<check>` over its run budget", such as "adp-contract over its run budget", with the run, the suite, the measures and the budget from the check's summary, or comments on it if an issue with exactly that title is open, found as the contract alert's is (W2, W3).

The contract alert, "Scheduled contract run failed", stays as it is.

### Waiting for quota

`waitToStart` keeps the cap on concurrent runs and replaces its fixed 1,500 requests with the run's budget: the sum of its suites' API-call shares, for REST and for GraphQL, of each `limit`. If what's left of either doesn't cover it, the run waits until that resource's `reset`, sets its checks' summaries to "Waiting for quota until \<time\>", and checks again (Q1). It waits at most 70 minutes in all, for quota and for the cap, then is an infrastructure failure naming what it waited for. During the suites, backing off on a rate limit is unchanged (Q2).

So a run can outlast an hour: `adp-runner.yml`'s job timeout goes from 60 to 120 minutes. The sweep's 6-hour age limit still covers it. The runner repository's copy of `adp-runner.yml` is updated by hand, as its one-time setup says, before S2's PR is pushed.

### A PR's live run within its budget

- **The reader's pages of sub-issues shrink from 100 to 20,** in `internal/github/reader.go`'s `subIssuesConn`, which the labeled query and the batch by number use. Reading a page of open issues by label drops from 81 points to 17, and `adp list` from about 166 to about 22; a command that reads tickets by number drops to about 4. A change with more than 20 slices costs one more query per 20, which `followPages` already makes. The node-limit tests in the contract suite still hold, with smaller pages. A live run's estimate: about 180 points, 3.6%.
- **`TestLive` runs its read-only commands eight at a time,** once `adp list` has fetched the head commit: `adp list <n>`, the skill commands on each ticket and with no issue, and the `--help` commands. They read the clone and never fetch, so running them together changes nothing E7 checks. E7's check of the clone, the refused apply run and `adp pr` still run after them, one at a time.
- **The home test build restores the Go caches by prefix.** `adp-remote.yml`'s build turns off setup-go's own cache and uses `actions/cache` for the module and build caches, keyed by the runner's OS, the Go version, `go.sum`'s hash and the commit, restoring the newest whose key starts with the OS and the Go version. A PR's first push reads the cache the weekly run saved on the default branch; later pushes read the PR's own. A miss builds cold, as today. Go's caches are keyed by their inputs, so an old entry is never used wrongly.

Estimated, from the measures above: about 2 minutes from the home run's start to `adp-live`'s completion (P1).

### The contract suite

`TestRulesetGatesOnLatestRun` merges into `TestCheckRerunsOnEdited`, as `TestCheckRerunsAndRulesetGates`: one PR, one sequence of edits, with the ruleset's merge checks at the points where the latest run failed after one passed, and passed after ones that failed. It checks everything both did, and saves about 60 s, a ticket, a PR, about four edits and their workflow runs. Every other test is kept. The suite's README gives the new run time.

### The weekly run

The weekly schedule of `adp-remote.yml` runs `live,contract`, in one run, live first, on the default branch's head (W1). `cmd/adp-remote/README.md`'s When it runs gives the spec's §2.1 table.

### The release gate

As ADR `204-release-gate-reads-contract-result` decides, superseding ADR `3-gate-checks-publish-the-release`:

- **`adp-release.yml` gains a `contract` job,** after `tag` and before `test`. It runs `go run ./cmd/adp-remote gate --commit <tagged commit>` with the workflow's token, with Checks: write, Issues: read and Contents: read. `gate` walks the default branch's first-parent history from its head, newest first, up to 100 commits, and takes the first with a completed `adp-contract` check, the latest of that name on the commit. A PR's runs are on its own head commits, never on that history. It also looks for an open issue titled exactly "Scheduled contract run failed". It posts the check `adp-release-contract` on the tagged commit, completed: passed, or failed with a title and summary naming the condition, the check it read, or the open issue (G2, G3, G4). With no result in 100 commits, it fails, saying to run the contract suite on demand on the head. A failed check fails the job, so nothing is built.
- **The gate runs only the live suite,** as today: `suites: live`.
- **The `release` job publishes when both `adp-release-live` and `adp-release-contract` on the commit have passed,** and deletes the draft when either failed. A check posted with the workflow's token starts no workflow, so the live check's completion is what starts the job, and the contract check is already completed by then. An open over-budget issue plays no part (G5).

"Until #204" goes from both workflows, `tools/adp/CLAUDE.md`'s Cutting a release, and the READMEs; `cmd/adp-remote/README.md` gives the gate's conditions. The glossary's *Release gate* is amended to the live suite on the draft and the contract suite's latest result.

### Location independence

Nothing here names this repository. The new `gate` and `alert` subcommands read the home repository from the workflow's environment, as the workflows already do.

## Test seams

- **`internal/remote`'s package tests, against its fake GitHub (`fake_test.go`),** are the seam for every Test row: the summary and title of a run over budget (P2); the alert's choice to open, comment or do nothing (W2, W3, W4); the wait for quota (Q1); backing off on a rate limit (Q2, the existing `Backoff` and `Retrier` tests, named for the row); and the gate's verdict (G2 to G5). Each is named by its row's id.
- **`internal/github`'s reader tests** cover the smaller pages, with follow-up pages for a change with more than 20 sub-issues.
- **The remote tier's own runs** check the Run rows, P1, P3, W1 and G1, from the PRs that deliver them, and on demand.

## Slices

### S1: Each remote run reports its time and API calls against its budget

- **Delivers:** the budgets in code and in `cmd/adp-remote/README.md`; each suite's time and API calls measured, and given in its check's summary against its budget; ", over budget" in the title of a check that went over, which later slices' alert keys on. The measure's interface, the per-suite time, REST and GraphQL shares, the budget, and whether the API measure was the suite's alone, is what S2 and S5 consume. An on-demand run of both suites on S1's head, before any cut, gives the contract suite's baseline, which S1's PR adds to this design's Q3 record.
- **Acceptance:** P2 passes; S1's own live run's summary gives its measures; the contract baseline is in this design.
- **Blocked by:** none

### S2: A remote run waits for quota before it starts

- **Delivers:** `waitToStart` waits on the run's budget until the quota resets, saying so in the checks' summaries, for at most 70 minutes with the cap; the runner's job timeout of 120 minutes, in `adp-runner.yml` and the runner repository's copy; the README's Rate limits.
- **Acceptance:** Q1 and Q2 pass.
- **Blocked by:** S1

### S3: A PR's live run fits its budget

- **Delivers:** the reader's pages of 20 sub-issues; `TestLive`'s read-only commands eight at a time; the home build's Go caches restored by prefix.
- **Acceptance:** P1 holds on S3's own PR run, within 3 minutes and 5% of each quota, or on a later push to it when its first push is a cache miss; the reader's tests pass.
- **Blocked by:** S1

### S4: Merge the contract suite's two PR-gating tests

- **Delivers:** `TestCheckRerunsAndRulesetGates` in place of the two tests; the suite's README.
- **Acceptance:** P3 holds on S4's own PR run: the live suite, then the contract suite, `adp-contract` within 10 minutes on the runner and 25% of each quota.
- **Blocked by:** S1

### S5: Weekly runs of both suites, and the over-budget alert

- **Delivers:** the weekly run of `live,contract`; `adp-remote alert` and the `alert` job's second trigger; the README's When it runs and the alert.
- **Acceptance:** W2, W3 and W4 pass; W1 holds on an on-demand run of both suites on the default branch's head after S5 merges, and on the next weekly run.
- **Blocked by:** S1

### S6: The release gate reads the contract suite's latest result

- **Delivers:** `adp-remote gate` and `adp-release.yml`'s `contract` job; the `release` job's rule of both checks; "until #204" gone from the workflows, `tools/adp/CLAUDE.md` and the READMEs; the README's gate conditions; the glossary's *Release gate*.
- **Acceptance:** G2 to G5 pass; G1 holds at the next release.
- **Blocked by:** none
