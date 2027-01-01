# Spec: ADP's remote tests are too slow and run out of GitHub API quota

Change ticket: #204. This spec covers *what* the change delivers. How it's built is in `design.md`. It builds on the specs of changes #51 and #3, `tools/adp/docs/changes/51-separate-adp-s-tests-into-local-and-remote-tiers/spec.md` and `tools/adp/docs/changes/3-adp-release-and-installation/spec.md`, here called *#51's spec* and *#3's spec*. Terms are defined in `tools/adp/docs/glossary.md`.

## 1. Intent

### Problem

The remote tier (#51) is slow for a small, simple repository, and it can run out of the runner App's GitHub API quota. Slow, unreliable test infrastructure will greatly hinder ADP's development.

The runner repository's history from 2026-11-25 to 2026-12-01 shows where the problem lies:

- **The live suite is moderate.** `TestLive` takes about 100 seconds, and the runner's job about 2.5 minutes. A PR's `adp-live` check completes about 5 minutes after its push, most of it spent on building the test build, dispatching, and creating, setting up and deleting the throwaway repository, not on the tests.
- **The contract suite is slow and unreliable.** A run with both suites takes 6 to 9 minutes normally, and 16 to 19 minutes when it meets GitHub's limits. Then a single test can take over 7 minutes, as `TestClosingPhrasesCloseIssues` (461 s) and `TestRulesetGatesOnLatestRun` (675 s) each did once, against 39 s and 67 s normally.
- **Two runs in one hour can exhaust the quota.** On 2026-12-01 the release gate for `v0.1.0-rc.1` failed: `adp-release-live` passed, but `adp-release-contract` failed in `TestReaderTellsIssuesAndPRsApart` with `GraphQL: API rate limit exceeded`, and every retry got HTTP 429 for about six minutes. Another remote run had started about 13 minutes before. The gate deleted the draft, and the release was cut again.

So #3 dropped the contract suite from the release gate until this change decides which suites gate a release (#3's spec §2.2).

### Proposed outcome

- **We know why the remote runs take as long as they do, and make as many API calls as they do,** and they are shortened accordingly.
- **Everyday PRs get a short check.** A PR that changes ADP still runs the whole live suite, which still gates merging, but within a time and API-call budget.
- **The fuller tests run weekly, on the default branch:** the live suite and the contract suite.
- **Every kind of remote run has a budget** of time and API calls: a design target, never a reason for a run to fail. Creep beyond it is caught automatically, by an alert issue, as a failed scheduled contract run is.
- **A run never fails for want of quota it could wait for.** It waits for the quota to reset instead.
- **The release gate runs the live suite on the draft,** and relies on the contract suite's latest result on the default branch, rather than running it.

### Affected users and systems

- ADP's maintainers, who wait on PR checks, cut releases and act on alerts.
- The remote tier: `cmd/adp-remote`, the live suite, the contract suite, and the home repository's `adp-remote.yml` and `adp-release.yml`.
- The release gate (#3's spec §2.2) and ADR `3-gate-checks-publish-the-release`, which has the gate run both suites.
- `cmd/adp-remote/README.md`, the suites' READMEs, `tools/adp/CLAUDE.md` and the glossary.

### Constraints

- **As #51's spec §1 Constraints:** nothing ties ADP to this repository, simplicity first, every test automated, and the tiers don't depend on where ADP lives.
- **GitHub's quotas are per App installation, per hour,** one for REST and one for GraphQL points, and every run in the test organization shares them. Secondary limits also cap how fast content, such as issues, PRs and comments, can be created.
- **Some contract tests wait on GitHub itself,** such as a workflow run or a timeline event, so a contract run has a floor its tests can't go below.
- **A remote run's job has a timeout of 60 minutes,** which the sweep's age limit relies on (`cmd/adp-remote/README.md`).

### Open questions

The interview settled the PR check, the weekly run, the budgets and their alert, waiting for quota, and the release gate (§2). Left to the design are the following:

- **Where the time and the API calls go,** in each suite and in a run's setup and cleanup, measured, and what is cut.
- **Which contract tests are kept, cut or merged,** and how the slow ones that wait on GitHub are made cheaper.
- **How a run measures its time and API calls,** and how it tells, before starting, whether the quota left covers its budget.
- **Whether the budgets' numbers hold** once measured (§2.2). The design confirms them, or says why a number changes.
- **Whether ADR `3-gate-checks-publish-the-release` is superseded,** and how the release run reads the contract suite's latest result.

## 2. Specification

### 2.1 Which runs run what

| Run | Suites | Gates |
|---|---|---|
| A PR that changes ADP, as `cmd/adp-remote/README.md` defines it | Live | Merging: `adp-live` is meant to be required (#51's spec §2.8) |
| A PR that changes the contract suite | Contract, too, after the live suite | Nothing: `adp-contract` is informational |
| Weekly, on the default branch's head | Live and contract | Nothing; a failure alerts (§2.3) |
| A release tag | Live, on the draft's artifacts | The release (§2.5) |
| On demand | As asked | Nothing |

- **The weekly run** now covers both suites, where before this change it ran only the contract suite. It is the default branch's regular check of both suites' budgets.
- **The live suite on a PR is the everyday check.** It runs every check it runs today: none is moved to the weekly run to save time.

### 2.2 Budgets

Every kind of run has a budget, a design target of time and of API calls:

| Run | Time | API calls, of each hourly quota |
|---|---|---|
| A PR's live run, and a release run | at most 3 minutes, from the home workflow's start to the `adp-live` check's completion, or from the `adp-release-live` check's creation to its completion | at most 5% |
| A contract run | at most 10 minutes, on the runner | at most 25% |

- **The API-call shares** are of the runner App installation's hourly quota, REST and GraphQL each. So about 20 PR runs fit in an hour alongside a contract run, and a contract run is rare: weekly, on a PR that changes the suite, or on demand.
- **Time spent waiting for quota** (§2.4) doesn't count against a time budget.
- **A run with both suites** has both budgets, one for each suite.
- **The design measures the current runs and confirms these numbers,** or says why one changes. Once the change merges, the numbers are stated in one place, `cmd/adp-remote/README.md`.

### 2.3 Reporting against the budget, and the over-budget alert

- **Every check's summary gives the suite's time and API calls against its budget.**
- **Going over budget never fails a run.** A check passes or fails on its tests alone, or is an infrastructure failure (#51's spec §2.3), as before.
- **A PR run notes any overrun in its check's summary,** and raises no alert: a PR's branch, or GitHub's latency that day, may be the cause.
- **A run for the default branch's head, or a release run,** that goes over a budget raises the over-budget alert: it opens an issue in the home repository, named for the overrun, that gives the run, the suite, the measured time and API calls and the budget. If that issue is already open, it comments on it instead. A maintainer closes it once the creep is dealt with, or the budget is changed.
- **The over-budget issue is separate from the scheduled contract failure's issue,** "Scheduled contract run failed" (`cmd/adp-remote/README.md`), and never blocks a release.

### 2.4 Waiting for quota

- **Before it starts its suites, a run checks the quota left,** REST and GraphQL. If that doesn't cover its budget, it waits until the quota resets, and its check's summary says it is waiting for quota and until when.
- **During a run,** a rate-limit response is still met by backing off and retrying, honoring `retry-after` and the reset headers (#51's spec §2.9). If the quota still runs out, the result is an infrastructure failure, as before.
- **The cap on concurrent remote runs stays** (#51's spec §2.9).

### 2.5 The release gate

This settles what #3's spec §2.2 left to #204. A draft is published only when all of these hold:

1. **The local tier passes** on the tagged commit, as before.
2. **The live suite passes** in a remote run on the draft's artifacts, as the check `adp-release-live`.
3. **The contract suite's latest result on the default branch passed:** the most recent completed contract run for a commit that was then the default branch's head, scheduled or on demand. A failed scheduled run can be answered with a fix and an on-demand run on the new head, without waiting a week.
4. **No "Scheduled contract run failed" issue is open** in the home repository.

The release run never runs the contract suite. If 3 or 4 doesn't hold, the gate fails, the draft is deleted as for any failed gate, and the release check's summary says which condition failed and why.

### 2.6 Docs and glossary

- **`cmd/adp-remote/README.md`** gives the table in §2.1, the budgets, the over-budget alert, waiting for quota and the release gate's conditions. The suites' READMEs and `tools/adp/CLAUDE.md`'s Cutting a release drop "until #204".
- **Glossary:** *Run budget* is added in this spec PR. *Release gate*'s definition, which says both tiers run against the draft's artifacts, is amended by the PR that changes the gate.

### 2.7 Out of scope

- **Suites for areas no suite covers yet,** which are #152's, Extend ADP's tests into areas no suite covers yet.
- **Running the local tier on macOS:** #170, Run ADP's local tests on macOS again.
- **Remote runs on PRs from forks** (#51's spec §2.12).
- **A second runner App for the contract suite,** so its quota is its own. If the over-budget alert shows the suites contending for quota, that's a later change.
- **Which checks the home repository's ruleset requires** (#51's spec §2.8).

### 2.8 Left to `design.md`

The questions in §1 Open questions; the over-budget issue's title and how it's found when already open; how the summary reports a wait and an overrun; the slices and test seams; and any ADR the design records.

## 3. Scenarios

**Base state:** the remote tier is set up as #51's spec §3 says. The default branch's head has a contract run that passed, and the home repository has no open "Scheduled contract run failed" issue and no open over-budget issue. The quota left is well above every budget.

**How each row is checked:**

- **Test** rows are automated tests named by their ids, in the local tier, against fixtures.
- **Run** rows are checked by the remote tier's own runs: once in the PR that delivers them, and every run after that.
- **Review** rows are checked by review of the PR that delivers them.

### 3.1 PR runs

| Id | Given | Action | Expect | Checked by |
|---|---|---|---|---|
| P1 | Base; a PR that changes ADP | Opening the PR | One live run, with every live check run; `adp-live` completes within 3 minutes of the home workflow's start, using at most 5% of each quota; its summary gives the time and API calls against the budget | Run |
| P2 | A PR run whose live suite passes, but over its time or API budget | The run ends | `adp-live` passes; its summary notes the overrun; no issue is opened or commented on | Test |
| P3 | A PR that changes the contract suite | Opening the PR | The live suite, then the contract suite, in one run; `adp-contract` within 10 minutes on the runner, using at most 25% of each quota; it remains informational | Run |

### 3.2 Default-branch runs and the alert

| Id | Given | Action | Expect | Checked by |
|---|---|---|---|---|
| W1 | Base | The weekly run | Both suites run on the default branch's head, each within its budget, each with its summary against its budget | Run |
| W2 | No open over-budget issue | A run for the default branch's head goes over a budget | An over-budget issue is opened, giving the run, the suite, the measures and the budget; the run's checks pass or fail on their tests alone | Test |
| W3 | An open over-budget issue | Another default-branch run goes over a budget | A comment on that issue; no second issue | Test |
| W4 | A run for a commit that's no longer the default branch's head, or a PR run | It goes over a budget | No issue is opened or commented on | Test |

### 3.3 Quota

| Id | Given | Action | Expect | Checked by |
|---|---|---|---|---|
| Q1 | The quota left is below the run's budget | A run starts | It waits until the quota resets, then runs its suites; its check's summary says it waited for quota, and until when; the wait doesn't count against its time budget | Test |
| Q2 | GitHub answers with a rate-limit response during a run | The run continues | As #51's spec R6: it backs off and retries, and if the quota runs out, the result is an infrastructure failure | Test |
| Q3 | The current runs measured | The design | A record, in `design.md`, of where each suite's and each run's setup's time and API calls go, and what the change cuts | Review |

### 3.4 The release gate

| Id | Given | Action | Expect | Checked by |
|---|---|---|---|---|
| G1 | Base | Pushing a release tag on the default branch | The live suite runs on the draft's artifacts as `adp-release-live`, with no contract run; when it passes, the draft is published | Run |
| G2 | The latest contract run on the default branch failed | Pushing a release tag | The draft is deleted; the release check's summary says the contract suite's latest result failed | Test |
| G3 | A "Scheduled contract run failed" issue is open | Pushing a release tag | The draft is deleted; the release check's summary names the open issue | Test |
| G4 | The latest scheduled contract run failed, and a later on-demand contract run on the then head passed | Pushing a release tag, with the alert issue closed | The gate's contract condition holds | Test |
| G5 | An over-budget issue is open | Pushing a release tag, otherwise as G1 | The draft is published | Test |

## 4. Acceptance criteria

1. Every Test row in §3 is an automated test, named by its id, that passes in the local tier.
2. Every Run row in §3 has been seen to hold in the remote tier's runs, from the PR that delivers it.
3. `design.md` records where the remote runs' time and API calls went before the change, and what it cut (Q3).
4. The budgets in §2.2, or those the design confirmed in their place, are met by the runs that deliver the change, and are stated in `cmd/adp-remote/README.md`.
5. The weekly run covers both suites, and a default-branch run over budget raises the over-budget alert.
6. A release is gated as §2.5 says, and "until #204" is gone from the workflows, `tools/adp/CLAUDE.md` and the READMEs.
