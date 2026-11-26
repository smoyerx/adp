# Design: Separate ADP's tests into local and remote tiers

Change ticket: #51. This design covers *how* the local and remote tiers are built, as `spec.md` specifies. It extends #1's design, `tools/adp/docs/changes/1-adp-cli-read-only-status-queries/design.md`, rather than restating it. Terms are defined in `tools/adp/docs/glossary.md`.

Two ADRs record its decisions: `ADR-51-short-lived-app-tokens-for-remote-tests`, on the credentials, and `ADR-51-remote-runs-in-a-runner-repository`, on where runs execute and what starts them.

## Design

### The shape

```text
home repository                         test organization
---------------                         -----------------
adp-remote.yml  --workflow_dispatch-->  runner repository: adp-runner.yml
  PRs, schedules, on demand               checks out the commit under test
  creates the checks, queued              go run ./cmd/adp-remote run ...
  check_run job: opens the alert            creates adp-run-<id>, sets it up,
                                            fills it, runs the suites,
       <--------- completes the checks --   deletes it
```

**Two Apps** (`ADR-51-short-lived-app-tokens-for-remote-tests`):

- **The dispatch App.** Repository permissions: Actions read and write, Checks read and write, Contents read, Metadata read. It is installed on the home repository only, and on the runner repository only. The home repository holds its key, to dispatch the runner and create checks. The runner repository holds it too, to check out the commit under test, which a private home repository needs, and to complete the checks, which only the App that created a check can do.
- **The runner App.** Repository permissions: Administration, Contents, Issues, Pull requests and Workflows, all read and write; Actions read; Metadata read. It is installed on all of the test organization's repositories, and its key is held only by the runner repository. `adp-remote` mints every token for the test organization from it, narrowed when it's minted (below).

**A machine user,** a member of the test organization with no credentials, and **a second human member,** such as the organization's owner, are the two assignable users. The organization's base permission is Read, so both can be assigned in every throwaway repository. The human member filters the assignment emails, through GitHub's custom routing for the organization or a mail filter on its name, as the setup document says.

### The home repository's workflow

`.github/workflows/adp-remote.yml` (`ADR-51-remote-runs-in-a-runner-repository`) has these triggers:

| Trigger | Suites |
|---|---|
| `pull_request`, for a PR whose head is in the home repository | `live` if the PR changes `tools/adp/**` or the home workflows that run ADP's tests (`adp-test.yml`, `adp-remote.yml`); `contract` if it changes `tools/adp/internal/contract/**` |
| `schedule`, weekly | `contract`, on the default branch's head |
| `schedule`, daily | the sweep |
| `workflow_dispatch`, with inputs `commit` and `suites` | the suites given, for the commit given |
| `check_run`, `completed` | the alert job (below) |

The dispatch job mints a dispatch App token with `actions/create-github-app-token`, pinned by SHA as the other workflows pin their actions. For each suite of a PR, it either creates the check on the PR's head commit as queued, or creates it as passed, titled "Not needed", with a summary naming the paths that would have started the run. Every check a ruleset may require is then always posted (spec §2.8). It then dispatches `adp-runner.yml` with `commit`, `suites` and the check-run ids, or with `sweep`. The checks are named `adp-live` and `adp-contract`.

The changed paths come from the PR's files, through `gh pr diff --name-only`, rather than `on.pull_request.paths`, which can't post a check when it doesn't trigger. PRs from forks get no dispatch and no checks (spec §2.12): the job's condition compares the head repository with the base.

**The alert job** runs on `check_run` `completed`, with the workflow's own `github.token` and `issues: write`. When the completed check is `adp-contract`, its conclusion is `failure`, and its commit is the default branch's head, it opens an issue in the home repository titled "Scheduled contract run failed", linking the check. If such an issue is already open, it comments on it instead. The dispatch App gets no access to issues.

**Location independence.** The workflow files ADP has outside its subtree become `adp-check.yml`, `adp-test.yml` and `adp-remote.yml`. `adp-live.yml` goes. This list replaces the one in Location independence of #1's design, and `tools/adp/CLAUDE.md` points here for it. The paths in `adp-remote.yml` are updated with the others if the subtree moves.

### The runner repository

The runner's workflow is source in ADP, `tools/adp/cmd/adp-remote/adp-runner.yml`, copied once into the runner repository as `.github/workflows/adp-runner.yml` by the one-time setup. It's fixed: its only trigger is `workflow_dispatch`, and its one job, with a 60-minute timeout:

1. mints a dispatch App token for the home repository with `actions/create-github-app-token`, and checks out the home repository, from the configuration, at the input `commit`, with it and `persist-credentials: false`;
2. sets up Go from that commit's `go.mod`;
3. runs `go run ./cmd/adp-remote run` or `sweep` in the subtree, with the inputs as flags, and the configuration and keys in its environment;
4. as a last step that always runs, runs `adp-remote finish`, which completes any of the run's checks still not completed as an infrastructure failure, and deletes the run's repository if it remains. That covers a timeout and a cancelled job.

The home repository comes from the runner's configuration, never from a dispatch input, so a dispatch can't point a run at another repository.

### Configuration

Actions variables and secrets, all listed in one place, the one-time setup document, `tools/adp/cmd/adp-remote/README.md`. Nothing in ADP names an organization, App, user or home repository (spec §2.10).

| Where | Variables | Secrets |
|---|---|---|
| Home repository | `ADP_REMOTE_RUNNER` (`owner/name`), `ADP_DISPATCH_APP_ID` | `ADP_DISPATCH_APP_KEY` |
| Runner repository | `ADP_HOME_REPO` (`owner/name`), `ADP_HOME_PATH` (ADP's subtree, such as `tools/adp`), `ADP_RUNNER_APP_ID`, `ADP_DISPATCH_APP_ID`, `ADP_ASSIGNEES` (the machine user's and the human member's logins), `ADP_THROWAWAY_VISIBILITY` (`public`, the default, or `private`) | `ADP_RUNNER_APP_KEY`, `ADP_DISPATCH_APP_KEY` |

The test organization is the runner repository's owner, so it isn't configured separately.

The setup document covers: creating the organization, with base permission Read; creating the runner repository, public, and copying `adp-runner.yml` into it; creating both Apps with the permissions above, and installing them; inviting the machine user and the human member; routing the human member's emails; setting the table's variables and secrets; and, if a key may have leaked, rotating it or suspending its App (`ADR-51-remote-runs-in-a-runner-repository`).

### `adp-remote`

`cmd/adp-remote` is a Go program in the `adp` module, with three subcommands: `run`, `sweep` and `finish`. Its decisions are pure functions in `internal/remote`, tested in the local tier (Test seams). Its GitHub calls go through `internal/remote`'s client, which mints tokens and retries.

**Tokens.** `internal/remote` signs the App's JWT with RS256, using only the standard library, and mints installation tokens with `POST /app/installations/{id}/access_tokens`, narrowed by `repositories` and `permissions`. Every token is the runner App's, except the Checks token, which is the dispatch App's:

| Token | Repositories | Permissions | Used by |
|---|---|---|---|
| Setup | the run's repository, once created; none before | the runner App's permissions | creating the repository, setup, fixtures, the contract suite, deleting the repository |
| Read-only | the run's repository | Contents, Issues, Pull requests and Metadata, read | the live tests |
| Organization | all | Administration write, Metadata read | creating the repository, the sweep, the cap |
| Checks | the home repository | Checks write | completing the checks |

Each token expires within an hour, and a run never outlasts that (its job's timeout is 60 minutes).

**The mark.** A throwaway repository's name is `adp-run-<run id>-<attempt>`, from the Actions run, and it has the topic `adp-throwaway`. `remote.Marked(repo)` is true only when both hold. Nothing in `adp-remote` deletes a repository for which it's false.

**`run`** takes `--commit`, `--suites` and the check-run ids, and:

1. **Checks the configuration** (`remote.CheckConfig`): every variable and key present and well formed, and each App installed where it must be, with the permissions above, read from `GET /app` and the installation. A problem is an infrastructure failure naming what's missing, before anything is created (R5). Each check is marked in progress.
2. **Checks the budget and the cap** (S4): at least 1,500 requests left on the runner App's installation, and fewer than 3 marked repositories younger than the age limit. Otherwise it waits, as below.
3. **Creates the repository,** with `POST /orgs/{org}/repos`, with the configured visibility, `auto_init: false`, issues on, and the topic `adp-throwaway`.
4. **Sets it up** (spec §2.3), in this order, because the ruleset stops pushes to the default branch:
    1. the labels `adp:change` and `adp:quickfix`, with the colors and descriptions the contract suite's by-hand setup gave them;
    2. a first commit on `main`, pushed over HTTPS with the setup token: the stub `adp-check.yml`, the three issue templates and a `README.md`, embedded in `adp-remote` from the contract suite README's setup steps;
    3. with `live`, the fixtures (below);
    4. the ruleset requiring `adp-check` on `~DEFAULT_BRANCH`, with no bypass actors;
    5. with `live`, the fixture PR (below).

    The two assignable users need no step: they're members.
5. **Builds `adp`** from the commit under test, `go build -o <tmp>/adp ./cmd/adp`. #3 changes this step to building the release artifacts and running `adp install` from them (spec §1 Constraints).
6. **Runs each suite** with `go test -count=1 -tags <suite>` in the subtree, with its environment (below), and maps the result to an outcome. A `go test` exit with test failures is a test failure. Anything that stops the suite before its tests decide, such as a setup check, a minting error or an exhausted retry, is an infrastructure failure.
7. **Completes each check:** `success` and "Passed", or `failure`, titled "Test failure" or "Infrastructure failure: <what failed>". An infrastructure failure's summary says the tests didn't decide the result, and gives the on-demand command that re-runs it.
8. **Deletes the repository,** pass or fail, and logs the requests it used.

**Retries.** One `http.RoundTripper` in `internal/remote` serves `adp-remote`'s clients, and a `ghRetry` helper wraps every `gh` invocation in both suites. On a 403 or 429 with `retry-after`, or with `x-ratelimit-remaining: 0`, it waits as the headers say, then retries: for `gh`, from its exit status and the message GitHub returns. The total wait across a run is at most 15 minutes. After that the failure is an infrastructure failure (R6). `remote.Backoff(headers, now, waitedSoFar)` is the pure decision.

**The cap.** `remote.CapReached(repos, now)` counts marked repositories younger than the age limit. While it's 3 or more, `run` polls every 30 seconds for up to 30 minutes, then fails as an infrastructure failure (R7). The cap is soft: two runs starting together may both see room.

**`sweep`** lists the organization's repositories, and deletes each one for which `remote.SweepSelect(repos, now)` is true: marked, and created more than 6 hours ago (R3, R4).

**`finish`** finds the run's repository by its name and, if `Marked`, deletes it, and completes any of the run's checks not yet completed, as an infrastructure failure.

### The contract suite

The suite's tests don't change what they check (spec §2.6). What changes:

- **Its environment.** `ADP_TEST_REPO` (`owner/name`), `ADP_TEST_TOKEN` (the setup token) and `ADP_ASSIGNEES` replace `ADP_SCRATCH_REPO` and `ADP_SCRATCH_TOKEN`. `TestMain` reads them, and its setup check still runs `Setup.Problems` before any test, so a run whose setup went wrong is an infrastructure failure, not a test failure.
- **`Setup`** loses `Viewer`, since an installation token has no user to read through `GET /user`. Instead it checks that both of `ADP_ASSIGNEES` are among the repository's assignees. Its messages point to the steps of `adp-remote`'s setup, not to a by-hand README step.
- **The assign tests** assign named users (`ADR-51-short-lived-app-tokens-for-remote-tests`). `github.Writer` gains `AssignUser(ctx, n, login)`, which resolves the login's id with `user(login:)`, where `Assign` resolves `viewer`. Both send `addAssigneesToAssignable` through one function, so the tests check the mutation `adp implement` sends. `TestWriterAssignAddsViewer` becomes `TestWriterAssignAddsUser`, assigning the machine user. `TestWriterAssignKeepsOthers` creates the issue assigned to the human member, assigns the machine user, and expects both.
- **Hygiene.** The `adp-contract <unix time>:` title prefix, closing issues as not planned, and deleting branches and closing PRs when a test ends all go, since the repository is deleted. Each test still captures the numbers it creates. Some tests still rely on a fresh state, such as the commit a PR test merges. They keep their cleanup only where a later test in the same run would otherwise see it.
- **Its README** describes what the suite checks and how a run sets it up, and the by-hand setup goes. The one-time setup is `adp-remote`'s README.
- **`internal/github/testdata/tree.json`** and `tree_test.go`'s comment name `smoyerx/adp-scratch`. The repository is replaced by a neutral name, `example/repo`, in the recording (H2).
- **Glossary:** *GitHub contract suite* is amended. It writes only to a throwaway repository, and runs in the remote tier (spec §2.11).

### The live tests

- **Their environment.** `ADP_TEST_REPO`, `ADP_READONLY_TOKEN` (the read-only token, required) and `ADP_BIN` (the `adp` that `run` built). `TestLive` clones `ADP_TEST_REPO` at its default branch head's parent, as today, rather than resolving the repository from the clone it runs in. Without `ADP_READONLY_TOKEN` it fails, rather than skipping E6, W1 and W2 (V1).
- **Their fixtures,** created by `run`'s setup with the setup token, between the first commit and the ruleset. Kept small, and created in this order, so the numbers are known:
    1. `#1`, labeled `adp:change`: the fixture change ticket;
    2. `#2`, a sub-issue of `#1` whose body has the line `ADP-Slice: S1`, unassigned: its slice ticket, Ready to start once step 4 is pushed, so `adp implement 2` plans an assign, for W2;
    3. `#3`, labeled `adp:quickfix`: a quickfix ticket;
    4. a second commit on `main`: `docs/changes/1-fixture-change/spec.md`, a `design.md` with one slice, `S1`, blocked by none, and `docs/adr/1-fixture-decision.md`. The default branch's head then has a parent;
    5. after the ruleset, an open PR from a branch with one file, whose description is `ADP-Ticket: #3`, for `adp check`.
- **What they check doesn't change:** every command, `adp list <N>` on `#1`, `#2` and `#3`, the skill commands, W2's refused apply run on `#2`, `adp check` on the PR, and E7, W5 and W8 in the fresh clone. With fixtures they always exist, so the code that looks for them and logs when they're missing goes, and a missing fixture fails the test.
- **`adp-live.yml` goes,** and the live README describes the tests, their fixtures and the on-demand command: `gh workflow run adp-remote.yml -f commit=<sha> -f suites=live`.

### The local tier

`adp-test.yml` runs on `ubuntu-latest` only (spec §2.12). After `go mod download`, `go vet` under every build tag and `go test ./...` run with no network:

```bash
sudo unshare --net -- sh -c 'ip link set lo up && exec sudo -u "$USER" env PATH="$PATH" HOME="$HOME" GOPROXY=off GOFLAGS=-mod=readonly go test ./...'
```

Only loopback is up, for `httptest`. No token is in the job's environment, and the job's `permissions` stay `contents: read`. A test that reaches GitHub fails (L1, L2). L2 is shown once, in S5's PR, by a temporary test that calls `gh api`, removed before merging.

### Docs

- **`tools/adp/CLAUDE.md`,** Build, test, install: the local tier is `go vet ./... && go test ./...`; the remote tier's suites run only in remote runs, started from `adp-remote.yml`. It points to `adp-remote`'s README for the one-time setup, and here for the workflow list.
- **The READMEs** of the contract suite, the live tests and `adp-remote`, as above. None mentions the scratch repository or `adp-live.yml`.

## Test seams

- **`internal/remote`'s pure functions,** with table tests in the local tier, named by row: `SweepSelect` (R3, R4), `CheckConfig` against a fake GitHub on `httptest` (R5), `Backoff` and the round tripper against `httptest` responses with `retry-after` and the reset headers (R6), `CapReached` (R7), and the mapping from a suite's exit and error to an outcome. This is the main seam: everything the run decides is decided here.
- **The remote run itself,** for every Run row. The first run of each kind is seen in the PR that delivers it, through an on-demand run of the PR's head commit (S1's, through a temporary trigger, as S1's Acceptance says), and every later run checks it again through its setup checks (`Setup.Problems`, and the live tests failing on a missing fixture).
- **The contract suite's `Setup` tests** (`setup_test.go`) stay in the local tier, updated for the assignees.
- **Review,** for the Review rows: L2 once, L3, H1 and H2.

## Slices

### S1: Contract suite runs on demand in a throwaway repository

- **Delivers:** the walking skeleton. `adp-runner.yml`, and the home `adp-remote.yml` with only `workflow_dispatch` and its dispatch job. `adp-remote run` and `finish`: the configuration check, creating the marked repository and setting it up, building `adp`, running the contract suite, completing the `adp-contract` check and deleting the repository. The contract suite on its new environment, with `AssignUser` and the assign tests on named users, its hygiene trimmed, and its README rewritten. `adp-remote`'s README with the one-time setup. The glossary's *GitHub contract suite* amended, and the `tree.json` recording made neutral. The `run` steps S3 needs, the fixtures and the read-only token, are left as clear extension points: S3 fills them.
- **Acceptance:** R5 passes as a Test row. GitHub dispatches `workflow_dispatch` only for a workflow on the default branch, so in this slice's PR the contract run for the PR's head commit comes from a temporary `pull_request` trigger in `adp-remote.yml`, removed before merging. That run creates a marked repository set up as R1 says, with no by-hand step (R1 without the fixtures, which are S3's), completes `adp-contract` on the commit as passed, and deletes the repository. A run whose suite fails, shown once with a temporary failing test, is posted as a test failure and its repository is deleted (R2). C5 holds, shown once this slice merges by an on-demand run for the default branch's head.
- **Blocked by:** none

### S2: Contract runs weekly and on PRs that change the suite, with an alert

- **Delivers:** `adp-remote.yml`'s weekly schedule and `pull_request` trigger for `contract`, the "Not needed" `adp-contract` check for PRs that don't change the suite, and the `check_run` alert job.
- **Acceptance:** C3 and C4 hold on this slice's PR: a push that changes the contract suite shows C3, a contract run, and a push that doesn't shows C4, a "Not needed" `adp-contract` check. A temporary commit makes whichever the PR's own changes don't, and is reverted before merging. GitHub runs `schedule` and `check_run` workflows only from the default branch, so C1 and C2 are shown once this slice merges. C1 is shown by the first weekly run. C2 is shown by two on-demand contract runs of the default branch's head, made to fail by a temporary bad `ADP_THROWAWAY_VISIBILITY` in the runner repository: the first opens the alert issue, and the second comments on it.
- **Blocked by:** S1

### S3: Live tests run in throwaway repositories on every ADP PR

- **Delivers:** the fixtures and the read-only token in `run`, the live tests on their new environment with no skipped checks, `adp-remote.yml`'s `pull_request` trigger and "Not needed" check for `live`, `adp-live.yml` removed, and the live README and `tools/adp/CLAUDE.md` rewritten, with the new workflow list.
- **Acceptance:** V1–V3 hold: on this slice's PR, `adp-live` runs every check against the fixtures with the read-only token, and is posted on the PR's head commit. R1 holds with the fixtures. H1 and H2 hold, by review.
- **Blocked by:** S1

### S4: Throwaway repositories are swept, and runs respect rate limits

- **Delivers:** `adp-remote sweep` and the daily schedule, the retrying round tripper and `ghRetry`, the budget check, and the concurrency cap.
- **Acceptance:** R3's selection, R4, R6 and R7 pass as Test rows. A scheduled sweep, run once on demand after an interrupted run leaves a marked repository, deletes it once it's past the age limit (R3).
- **Blocked by:** S1

### S5: The local tier runs with no network

- **Delivers:** `adp-test.yml` running `go vet` under every build tag and `go test ./...` with no network and no token on Linux, as above.
- **Acceptance:** L1 holds on this slice's PR. L2 is shown once in the PR, by a temporary test that calls `gh api` and fails on Linux, removed before merging. L3, by review.
- **Blocked by:** none
