# adp-remote: the remote tier

`adp-remote` runs ADP's remote tier: the tests that reach GitHub (#51's spec and design, `devdocs/changes/51-separate-adp-s-tests-into-local-and-remote-tiers/`). Each run installs the test build of the commit under test, which the home repository built, creates a throwaway repository of its own in a test organization with the build's skills, sets it up, runs the suites, completes each suite's check on that commit in the home repository, and deletes the repository, pass or fail.

```text
home repository                         test organization
---------------                         -----------------
adp-remote.yml  --workflow_dispatch-->  runner repository: adp-runner.yml
  PRs, schedule, on demand,               checks out the commit under test
  the release gate
  builds the test build: adp-dist         go run ./cmd/adp-remote run ...
  creates the checks, queued                downloads adp-dist, installs it,
  check_run jobs: opens the alerts,         creates adp-run-<id>, sets it up,
    publishes or deletes a draft
       <--------- completes the checks --   runs the suites, deletes it
```

Nothing in ADP names a test organization, App, user or home repository. They're all configuration, set once per home in the one-time setup below.

## When it runs

`adp-remote.yml` runs the live tests (`internal/live/README.md`) and the contract suite (`internal/contract/README.md`):

| Run | Suites | Gates |
|---|---|---|
| A PR that changes ADP | Live | Merging: `adp-live` is meant to be required |
| A PR that changes the contract suite | Contract, too, after the live suite | Nothing: `adp-contract` is informational |
| Weekly, on Mondays, on the default branch's head | Live and contract | Nothing; a failed contract run, a failed dispatch job, or a run over budget, alerts (below) |
| A release tag | Live, on the draft's artifacts | The release (below) |
| On demand | As asked | Nothing |

- **A PR changes ADP** when it changes what reaches the build or the live tests: the root `*.go`, `go.mod`, `go.sum`, `cmd/`, `internal/`, `skills/`, `references/`, `devdocs/glossary.md`, which the build embeds, `install.sh`, and `.goreleaser.yaml`; the workflows that run its tests, `.github/workflows/adp-test.yml` and `.github/workflows/adp-remote.yml`; or `mise.toml`, which pins the GoReleaser that builds it. Its other docs, `AGENTS.md`, `CLAUDE.md` and `benchmarks/` reach neither. The run is for the PR's head commit. The home repository's ruleset may require `adp-live`, and should. On every other PR, `adp-live` is posted as passed, titled "Not needed".
- **A PR changes the contract suite** when it changes `internal/contract/**`. On every other PR, `adp-contract` is posted as passed, titled "Not needed".
- **The weekly run** is the default branch's regular check of both suites, and of their run budgets.
- **On demand,** as below.

A PR that needs both gets one run, with the live tests first. PRs from forks get no run and no check.

It runs **the release gate** when a release tag is pushed (#3's design, Releases; ADR `204-release-gate-reads-contract-result`). A draft is published only when all of these hold:

1. **The local tier passes** on the tagged commit.
2. **The live suite passes** on the draft's own archives, as the check `adp-release-live`.
3. **The contract suite's latest result on the default branch passed:** the latest completed `adp-contract` check on the newest commit of the default branch's first-parent history, within 100 commits, that has one. A scheduled or on-demand run of the head posts it; a PR's run never does.
4. **No "Scheduled contract run failed" issue is open** in the home repository.

The release never runs the contract suite. `.github/workflows/adp-release.yml` first runs `adp-remote gate`, which posts conditions 3 and 4 as the check `adp-release-contract` on the tagged commit, with a summary saying which condition failed and why; if it failed, nothing is built. Then it runs the local tier, builds the draft release, uploads its archives and `checksums.txt` as its own run's `adp-dist`, and calls this workflow with the live suite, `release`, and that run as `build_run`, so the gate installs the draft's own files and builds nothing. The release checks have names of their own, so they're never confused with a PR's or a scheduled run's checks on the same commit. When `adp-release-live` completes, this workflow's `release` job publishes each draft whose tag points at the commit if both release checks passed, and deletes it otherwise. It never deletes or moves a tag. An open over-budget issue plays no part. A release check that failed isn't run again with the command in its summary, which posts `adp-live` or `adp-contract` and gates nothing: its draft is already deleted, so the version is tagged again, as [Cutting a release](../../RELEASING.md) says. To clear a failed `adp-release-contract`, fix the cause, run the contract suite on demand on the default branch's head, close the alert issue, then tag again.

It runs **the sweep daily,** from the default branch's head, and on demand. The sweep deletes each repository in the organization that carries the mark (below) and was created more than 6 hours ago: those that a failed or interrupted run left behind. A run never outlasts its job's 120-minute timeout, so the sweep never deletes a running run's repository, and it never deletes a repository without the mark. It posts no check: its log is in the runner repository's Actions.

**The alert.** When `adp-contract` fails on the default branch's head, by a test failure or an infrastructure failure, the workflow opens an issue in the home repository titled "Scheduled contract run failed", linking the check. It does the same, linking the workflow run, when the weekly run's dispatch job fails, since then the contract suite didn't run and there may be no check. If that issue is already open, it comments on it instead. Once the cause is fixed, run the contract suite on demand on the default branch's head, then close the issue. A merge to the default branch while a run is in progress means that run raises no alert, since its commit is no longer the head.

**The over-budget alert.** When a check of a run for the default branch's head, `adp-live` or `adp-contract`, or a release run's `adp-release-live`, completes over its run budget (Run budgets, below), the workflow runs `adp-remote alert`. It opens an issue in the home repository titled "\<check\> over its run budget", such as "adp-contract over its run budget", giving the run, the suite, its measures and the budget. If that issue is already open, it comments on it instead. A PR's run, or any run whose commit is no longer the default branch's head when its check completes, raises no alert: its check's summary notes the overrun, and that's all. A release run alerts whatever the head. Close the issue once the creep is dealt with, or the budget is changed. It's separate from "Scheduled contract run failed", and never blocks a release.

## Running on demand

From the home repository, for any of its commits:

```bash
gh workflow run adp-remote.yml -f commit=<full sha> -f suites=contract
gh workflow run adp-remote.yml -f commit=<full sha> -f suites=live
gh workflow run adp-remote.yml -f commit=<full sha> -f suites=live,contract
gh workflow run adp-remote.yml -f commit=<full sha> -f suites=sweep
```

Each suite's check, `adp-live` or `adp-contract`, appears on the commit as queued, and the run completes it with one of three outcomes:

- **Passed.**
- **Test failure:** a test failed. The run's log, in the runner repository's Actions, has its output.
- **Infrastructure failure: \<what failed\>:** something stopped the run before the tests decided, such as missing configuration or a setup step GitHub refused. Fix what it names, then run it again with the command in the check's summary.

## One-time setup

Done once per home repository, by a person who owns the test organization. It's the tier's only setup by hand: no run needs a step by hand.

1. **Create the test organization.** A free organization is enough. A dedicated one is recommended: it holds only throwaway repositories and the runner repository, so a leaked key or a bug can reach nothing of value (ADR `51-remote-runs-in-a-runner-repository`). Set its **base permission** to **Read** (Settings, Member privileges), so every member can be assigned in every repository.
2. **Create the runner repository** in the organization, public, such as `adp-runner`. Copy this directory's `adp-runner.yml` into it as `.github/workflows/adp-runner.yml`, on its default branch. Copy it again whenever it changes here, before pushing the change: the change's own run may need it, as #3's S3 did when the runner gained its `build_run` input. When the new copy can't serve the default branch's runs, such as when the home repository's layout changes, copy a transitional version that serves both, and the final one once the change merges: #291 ran the runner from `tools/adp` or the root while ADP's tree moved.

    **The agent updates the runner repository itself,** when a change needs its `adp-runner.yml` or its variables changed, after saying what will change and when. It pushes the workflow straight to the runner's default branch with git, with no PR, since a `gh` token without the `workflow` scope can't write workflow files, and sets variables with `gh variable`.
3. **Create the runner App,** owned by the organization, installable only on this account. GitHub requires a homepage URL, which is only a link on the App's page: give the runner repository's, `https://github.com/<organization>/<runner repository>`. Under Webhook, uncheck Active, so no webhook URL is needed. Its repository permissions:

    | Permission | Access | Why |
    |---|---|---|
    | Administration | Read and write | create, set up and delete throwaway repositories; read rulesets' bypass actors |
    | Contents | Read and write | push the first commit and the live tests' fixtures; the contract suite's branches, files and merges |
    | Issues | Read and write | the suites' issues, labels and assignments |
    | Pull requests | Read and write | the contract suite's PRs, and the live tests' fixture PRs |
    | Commit statuses | Read and write | post `adp-check` commit statuses, in the contract suite and in the live tests' `adp pass-old-prs --apply` |
    | Workflows | Read and write | push the stub `adp-check` workflow |
    | Actions | Read | list the stub `adp-check`'s runs |
    | Metadata | Read | required by GitHub |

    Generate a private key, which GitHub asks for before the App can be installed, and set it as the runner repository's `ADP_RUNNER_APP_KEY` (Configuration, below). Then install it on the organization, on **all repositories**.
4. **Create the dispatch App,** owned by the organization too, so both Apps and their keys are managed in one place, and installable on any account, since it's installed on the home repository's account and on the organization. Its page is public, so give the runner repository's URL as its homepage URL too, never a private home repository's. Uncheck Webhook's Active. Its repository permissions:

    | Permission | Access | Why |
    |---|---|---|
    | Actions | Read and write | dispatch `adp-runner.yml` in the runner repository; download the build under test, the home repository's run artifact `adp-dist` |
    | Checks | Read and write | create the checks on the home repository, and complete them |
    | Contents | Read | check out the commit under test, when the home repository is private |
    | Metadata | Read | required by GitHub |

    Generate a private key, which GitHub asks for before the App can be installed, and set it as `ADP_DISPATCH_APP_KEY` in both the home repository and the runner repository (Configuration, below). Then install it on **only the home repository** and on **only the runner repository**.
5. **Add the two assignable users** as members of the organization:
    - **a machine user:** a GitHub account with no credentials stored anywhere. It never signs in after accepting the invitation, and no token or password of it is kept (ADR `51-short-lived-app-tokens-for-remote-tests`);
    - **a human member,** such as the organization's owner.

    The contract suite assigns both, about weekly, so the human member gets an email each run. Filter it: route the organization's notifications to an address of its own, through custom routing in the member's notification settings, or filter mail on the machine user's login.
6. **Set the configuration,** below, in both repositories.

### If a key may have leaked

Generate a new private key for that App, set it in the secrets below, and delete the old key in the App's settings. Until then, suspend the App's installations. Anyone who can push a branch to the home repository can run code that reads the runner repository's keys, which is why PRs from forks get no remote run.

## Configuration

Actions variables and secrets, all of them here:

| Where | Variable or secret | Value |
|---|---|---|
| Home repository | `ADP_REMOTE_RUNNER` (variable) | the runner repository, `owner/name` |
| | `ADP_DISPATCH_APP_CLIENT_ID` (variable) | the dispatch App's client ID, on the App's settings page |
| | `ADP_DISPATCH_APP_KEY` (secret) | the dispatch App's private key |
| Runner repository | `ADP_HOME_REPO` (variable) | the home repository, `owner/name` |
| | `ADP_RUNNER_APP_CLIENT_ID` (variable) | the runner App's client ID, on the App's settings page |
| | `ADP_DISPATCH_APP_CLIENT_ID` (variable) | the dispatch App's client ID, on the App's settings page |
| | `ADP_ASSIGNEES` (variable) | the machine user's login, then the human member's, comma separated |
| | `ADP_THROWAWAY_VISIBILITY` (variable) | `public`, the default, or `private` where the plan supports rulesets on private repositories |
| | `ADP_RUNNER_APP_KEY` (secret) | the runner App's private key |
| | `ADP_DISPATCH_APP_KEY` (secret) | the dispatch App's private key |

The test organization is the runner repository's owner, so it isn't configured separately. The home repository comes from the runner's configuration, never from a dispatch input, so a dispatch can't point a run at another repository.

Before it creates anything, a run checks this configuration: every variable and secret present and well formed, and each App installed where it must be, with the permissions above. A problem is an infrastructure failure naming what's missing.

## What a run sets up

`adp-remote.yml` first builds the commit under test as a test build, with `goreleaser release --snapshot --clean` and the GoReleaser the root `mise.toml` pins, and uploads its archives and `checksums.txt` as its run's artifact `adp-dist`, kept for a day. It passes that run's id to the runner as `build_run` (ADR `3-remote-tier-gets-builds-as-workflow-artifacts`). It restores Go's module and build caches from the newest cache for its OS and Go version, such as the weekly run's on the default branch, so a PR's first push doesn't build cold, and saves its own, keyed by its commit.

`adp-remote run`, in this order:

1. **Fetches the build and installs it,** before it creates anything. It downloads `adp-dist` from the home repository's run `build_run`, with a dispatch App token that can only read Actions, and checks the archive for the runner's platform, `adp_<version>_<os>_<arch>.tar.gz`, against `checksums.txt`. It unpacks `adp`, logs its `--version`, and runs `adp install --claude` into an empty directory. A missing or expired artifact, or a checksum that doesn't match, is an infrastructure failure.
2. **Creates the repository** `adp-run-<run id>-<attempt>` in the organization, with the configured visibility, and gives it the topic `adp-throwaway`. That name and topic are its mark: nothing in `adp-remote` deletes a repository without both.
3. **Creates ADP's labels,** `adp:change` and `adp:quickfix`.
4. **Pushes a first commit on `main`,** with the skills and `.claude/skills/` links the build installed, and the files in `internal/remote/assets/`: the stub `adp-check` workflow, which passes a PR whose description has exactly one valid `ADP-Ticket:` line, and whose job is skipped in a merge queue; three issue templates, an issue form, a Markdown template and a `config.yml`; and a `README.md`.
5. **With the live tests, creates their fixtures:** the issues `#1`, `#2` and `#3`, and a second commit on `main` with #1's change folder and an ADR, from the files in `internal/remote/fixtures/`, as `internal/live/README.md` lists them. A fixture issue with another number is an infrastructure failure.
6. **Creates a ruleset** requiring `adp-check` on the default branch, with no bypass actors.
7. **With the live tests, opens their PRs:** the fixture PR, from a branch with one file, `internal/remote/fixtures/fixture-pr.md`, and the pre-ADP PR, between two branches with a history of their own, from `before-adp.md` and `old-pr.md` there.
8. **Runs each suite** with `go test -tags <suite>`, the live tests first, giving each `ADP_TEST_REPO`. The contract suite gets the Setup token, for that repository only, `ADP_ASSIGNEES`, `ADP_THROWAWAY_VISIBILITY` and `ADP_BIN`, the build's `adp`. The live tests get only the Read-only token, the Status token and `ADP_BIN`. No App key reaches a suite.

Before step 1, it waits until it may start: until what's left of the runner App installation's quota this hour, REST and GraphQL each, covers the run's budget (Run budgets, below), and fewer than 3 runs are in progress, counted as marked repositories younger than 6 hours. A run's budget is the sum of its suites' API-call shares: 5% of each quota for the live suite, 30% with the contract suite too. Short of quota, it says in each check's summary that it's waiting for quota, and until when, and waits until the quota resets; the completed check's summary says it waited. For the cap, it checks every 30 seconds. After 70 minutes in all, the run is an infrastructure failure naming which it waited for. The cap is soft: two runs starting together may both see room.

It completes each suite's check as soon as the suite ends, with its time and API calls against its budget (Run budgets, below), then deletes the repository. The runner job's last step, `adp-remote finish`, always runs: it deletes the run's repository if it's still there and carries the mark, and completes any check the run didn't complete as an infrastructure failure, which covers a timeout and a cancelled run. The run records each check it completes in a file in the job's temp directory, and `finish` skips those, since GitHub's read of a check just completed can still say it's open.

The contract suite checks the result before any test runs (`internal/contract/setup.go`), so a run whose setup went wrong is an infrastructure failure, not a test failure.

Every token a run uses is an installation token, which expires within an hour, narrowed when it's minted: the runner App's, for creating the run's repository, for its setup, fixtures and contract suite (the Setup token), and, with Contents, Issues, Pull requests and Metadata set to Read only, for the live tests (the Read-only token), and the same with Commit statuses set to Read and write, for their one `adp pass-old-prs --apply` (the Status token); and the dispatch App's, for the home repository's checks, and, with Actions set to Read only, for downloading the build.

## Rate limits

A run keeps within GitHub's rate limits (#51's spec §2.9):

- **It waits to start,** as above, for quota to cover its budget and for the cap on concurrent runs, so it never fails for want of quota it could wait for.
- **It keeps its fixtures small,** and creates them once per run.
- **Every request backs off and retries** when GitHub rate-limits it: `adp-remote`'s own, and each `gh` invocation and client request of the suites. On a 403 or 429 with `retry-after`, it waits that long. With `x-ratelimit-remaining: 0`, it waits until `x-ratelimit-reset`. A 429 with neither waits a minute, and so does a `gh` invocation whose message says it was rate-limited, since `gh` gives no headers. A 403 with neither is a permission error, never retried.
- **Each process waits at most 15 minutes in all:** `adp-remote`, and each suite's `go test`, which can't report its waits back to `adp-remote`. The job's 120-minute timeout bounds the run, which can wait 70 minutes to start. Past that, the failure is an infrastructure failure, not a test failure, even when a test failed because of it: the suite logs `adp-remote: rate limit outlasted the retry budget`, and the run maps that line to an infrastructure failure. Run it again later.

## Run budgets

Every kind of run has a budget of time and API calls (#204's spec §2.2). A budget is a design target, never a gate: a check passes or fails on its tests alone, or is an infrastructure failure, as above, whatever its measures. This table is the one place the numbers are stated:

| Suite | Time | API calls, of each hourly quota |
|---|---|---|
| Live: a PR's, scheduled or on-demand run, and a release run | at most 3 minutes | at most 5% |
| Contract | at most 10 minutes | at most 25% |

A run with both suites has both budgets, one for each suite. Each check's summary gives its suite's measures in a table against the budget, and a check that went over adds ", over budget" to its title, such as "Passed, over budget", which raises the over-budget alert for a run of the default branch's head or a release run (When it runs, above). `internal/remote/budget.go` holds the same numbers in code.

- **Time.** A live suite is timed from its home run's start, which includes building the test build, to the completion of its check. A release run is timed from its check's creation instead, since the release's local tier and draft come before it. A contract suite is timed by its `go test` on the runner. Time spent waiting to start, for quota or for the cap, isn't counted.
- **API calls** are shares of the runner App installation's hourly quotas, REST and GraphQL each. The run reads `GET /rate_limit`, which costs nothing, before and after each suite, and takes the difference in what's used. The first suite's span starts before the run's setup, so the setup counts against it.
- **Not the suite's alone.** When another run in the runner repository overlapped the suite, its API calls weren't its alone, and the summary says so. Then an API overrun doesn't count, though a time overrun still does. When the hourly window reset during the suite, its API calls can't be told, and are given as not measured.
- **A measure that can't be read** is given as not measured. It never fails a run.
