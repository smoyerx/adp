# Spec: Separate ADP's tests into local and remote tiers

Change ticket: #51. This spec covers *what* the change delivers. How it's built is in `design.md`. It builds on the specs of changes #1, #32 and #54, `tools/adp/docs/changes/1-adp-cli-read-only-status-queries/spec.md`, `tools/adp/docs/changes/32-adp-skill-bundle-and-ticket-handling-skills/spec.md` and `tools/adp/docs/changes/54-adp-skills-for-specs-designs-adrs-and-tickets/spec.md`, here called *#1's spec*, *#32's spec* and *#54's spec*. Terms are defined in `tools/adp/docs/glossary.md`. The decisions it starts from are in #51's comment of 2026-11-23 (<https://github.com/smoyerx/adp/issues/51#issuecomment-7110238928>), here called *the tiers comment*.

## 1. Intent

### Problem

ADP's existing suites aren't separated by whether they change state, and two of them depend on particular repositories:

- **The GitHub contract suite** runs by hand against one persistent scratch repository, named by `ADP_SCRATCH_REPO`. Its setup has seven steps done by hand, once, by an admin. Its leftovers build up there, and issue and PR numbers keep rising. It runs on no schedule, so a change in GitHub's behavior goes unnoticed until someone runs it (#4, adp contract suite: scheduled runs and alerts).
- **The live tests** read whichever repository the clone they run in belongs to. Their coverage depends on what that repository holds. `adp list <N>` runs only on the open ADP tickets they find, W2 only if some open issue has an `adp implement` write plan, and `adp check` only if a PR exists. In a quiet repository they pass while covering much less, and only log lines say so. They're also tied to ADP's home, through `.github/workflows/adp-live.yml`.
- **Nothing checks that the offline tests stay offline.** A unit test that reached GitHub, or read the surrounding repository, would still pass on a laptop with a `gh` login.

Change #3, ADP release and installation, publishes a release only after a remote tier has tested its artifacts. That tier doesn't exist yet.

### Proposed outcome

- **Two tiers, each with a fixed rule.**
    - **The local tier** uses only fixtures it creates, plus ADP's own source under `tools/adp/`. It never reaches GitHub, to read or to write, and writes nothing. It runs on a laptop and in the home repository's PR checks, and CI enforces its rule.
    - **The remote tier** covers every test that reaches GitHub. Each run creates a throwaway repository of its own in a test organization, sets it up as the tests need, runs them, and deletes it.
- **The contract tests and the live tests move to the remote tier.** The contract suite's by-hand setup and the persistent scratch repository go. The live tests' fixtures are created by the run's setup, so their coverage is guaranteed. `adp-live.yml` leaves the home repository.
- **A GitHub App starts remote runs from the home repository and posts their results back,** so the home repository holds no secret that can write to the test organization.
- **The contract tests run on a schedule, with an alert,** before each release, and on PRs that change them. That delivers #4's outcome.
- **Nothing names a particular organization, App or home repository.** They are configuration, so ADP stays location-independent.

### Affected users and systems

- ADP's maintainers, who run the tests, set up the test organization and App once, and review PRs with the remote tier's results.
- The home repository: its PR checks, its workflows and the secrets it holds.
- The test organization and the GitHub App.
- #3, ADP release and installation, whose release gate runs the remote tier, and whose `adp install` later becomes a step of the remote tier's setup.
- The contract suite's and the live tests' READMEs, `tools/adp/CLAUDE.md`, and the glossary.

### Constraints

- **As #54's spec §1 Constraints:** nothing ties ADP to this repository, simplicity first, and every test automated where it reasonably can be. By ADP v1, no by-hand step remains in any suite's setup or run.
- **The tiers don't depend on where ADP lives.** If ADP moves, for example into a monorepo, neither tier changes. The new home's owners supply their own test organization and App by changing only configuration.
- **A GitHub App's installation token can create repositories in an organization, but not in a personal account.** So the test organization is an organization.
- **Rulesets need a public repository on GitHub Free.** The throwaway repositories are public there. They may be private where the plan supports rulesets on private repositories.
- **The remote tier must stay within GitHub's rate limits.** Primary limits are per token per hour. Secondary limits cover bursts, and are strictest on creating repositories, issues, comments, labels and PRs. Parallel runs in one organization share them.
- **Before #3, there are no release artifacts.** The remote tier builds `adp` directly from the commit under test. #3 changes that step, so that the run builds release artifacts from the commit under test, as a release does, and runs `adp install` from them. Every run then tests what a release ships, including installation.

### Open questions

The interview settled these points: setup builds `adp` from the commit under test (§2.3); the live tests run on PRs that change `tools/adp/` (§2.8); a live-test result is meant to gate merging, and a contract result on a PR doesn't (§2.8); nothing in ADP keeps smoyerx/adp-scratch (§2.7); and CI enforces the local tier's rule (§2.1). Left to the design are the following:

- **The live tests' read-only token.** It's either a read-only token covering all of the test organization's repositories, or a read-only App token minted for each run.
- **How a scheduled failure alerts someone,** such as by opening an issue, and in which repository, given that the App's access to the home repository is limited to starting runs and reporting results (§2.5).
- **The App's exact permissions** on the test organization and the home repository, and whether one App installable by other accounts or one App per account serves both.
- **Where remote runs execute,** such as a workflow in a repository of the test organization, and where its secrets live.
- **The second assignable user** the contract suite's assign tests need, such as a member account of the test organization.

## 2. Specification

### 2.1 The local tier

**The rule.** A local-tier test may use only:

- fixtures it creates itself, such as temp directories, temp git repositories and recorded GitHub responses;
- ADP's own source tree under `tools/adp/`.

It never reaches GitHub, to read or to write. It doesn't use the repository around it, its history, its issues or its PRs. It writes nothing outside its own temp fixtures, and never writes to the committed skills.

**Its suites** are those the tiers comment lists as local:

- the CLI's tests, `go test ./...`, including the scenario tables, whose git tests build their own repositories in `t.TempDir()`;
- `go vet` under every build tag;
- the bundle and validator tests in `cmd/adp-bundle`, which read only `tools/adp/`'s own source.

**Where it runs:** on a laptop, with no setup beyond Go, and in the home repository's PR checks, as `adp-test.yml` runs it today, on Linux. Running it on macOS too is out of scope (§2.12).

**Enforcement.** On at least one OS, the local tier's CI job runs with no GitHub token and no network access, so a test that reaches GitHub, to read or to write, fails there. A test that reads the surrounding repository's git history, outside `tools/adp/`, isn't caught this way. That stays a review question.

### 2.2 The remote tier

**The rule.** The remote tier holds every test that reaches GitHub. Each run takes place in a throwaway repository created for that run, never in the home repository and never in a repository that outlives the run. A run gets complete isolation, issue and PR numbers starting at 1, and safety for parallel runs. Those are why a repository per run was chosen over one persistent scratch repository, or over namespaced runs in a shared one.

**Its suites, after this change:** the GitHub contract suite (§2.6) and the live tests (§2.7). #152, Extend ADP's tests into areas no suite covers yet, adds others.

### 2.3 A run

A run is started for one commit of ADP, the *commit under test*, and for the suites it's asked to run. Its setup does what an adopter would do, with no step done by hand:

1. **Create the throwaway repository** in the test organization: public on GitHub Free, private where the plan supports rulesets on private repositories. Mark it as the tier's own (§2.4).
2. **Set it up** as the suites need, including everything the contract suite's by-hand setup does today: ADP's labels, the stub `adp-check` workflow, a ruleset requiring `adp-check` on the default branch with no bypass actors, the issue templates, and a second assignable user.
3. **Build `adp`** directly from the commit under test. #3 changes this step, so that the run builds release artifacts from the commit under test, as a release does, and runs `adp install` from them (§1 Constraints).
4. **Create the fixtures** the suites need, once per run, shared across the suites that can use them, and kept small.

Then it runs the suites and deletes the repository, whether the run passed or failed.

**A run reports one of three outcomes:** passed; a test failure; or an infrastructure failure, such as a rate limit exhausted, an expired token or missing configuration, which says what failed and that the tests didn't decide the result. A human can re-run an infrastructure failure.

### 2.4 Throwaway repositories and cleanup

- **Every repository the tier creates carries its mark,** such as a name prefix and a custom property or topic, that says the tier made it.
- **The run deletes its own repository** when it ends.
- **A scheduled sweep** deletes any repository that a failed or interrupted run left behind.
- **Nothing in the tier deletes a repository without the mark.** The run and the sweep delete only repositories that carry the mark. The sweep deletes only those past their age limit, so it never deletes a running run's repository. Neither deletes everything in the organization. That keeps the tier safe in an organization shared with other repositories.

**The recommended test organization** is a dedicated one that holds only throwaway repositories, which limits what a leaked token or a bug can delete. A free organization is enough. A shared organization also works, if its owners allow it.

### 2.5 The GitHub App and secrets

- **A GitHub App starts remote runs from the home repository and posts each run's result back** to the commit it tested, as a check on the home repository.
- **The App is installed on both the test organization and the account that owns the home repository.** So it is installable by accounts other than its owner, or there is one App per account.
- **The home repository holds no secret that can write to the test organization.** The tier's write credentials live outside it. Any secret the home repository holds for the remote tier can only start runs and report results.

### 2.6 The GitHub contract suite moves to the remote tier

- **It runs in the run's throwaway repository,** set up by §2.3. The by-hand setup in its README, `ADP_SCRATCH_REPO` and `ADP_SCRATCH_TOKEN` go.
- **It tests what it tests today:** GitHub's and `gh`'s behaviors that ADP relies on, through the CLI's own reader and writer (#1's spec §2.11, and the additions since). Its hygiene rules that existed only because the repository persisted, such as title prefixes for finding leftovers, may go, since the repository is deleted.
- **When it runs:**
    - before each release, as #3's release gate requires;
    - on a schedule, at least weekly, and a scheduled failure alerts someone;
    - on PRs that change the contract suite, including the minimum `gh` version it checks;
    - on demand, for a given commit.
- **Why not on every PR.** It checks GitHub's behavior, not ADP's. A change to ADP's code can't make it fail: it fails when GitHub changes, which the schedule catches, or when the suite itself changes, which the path trigger catches. It's also long, and spends rate-limit budget. A PR that starts relying on GitHub behavior no contract test covers is a review question, since no trigger can catch it.

### 2.7 The live tests move to the remote tier

- **The run's setup creates their fixtures,** with a write token, so every check they make runs in every run. That includes `adp list <N>` on open ADP tickets, W2's refused apply run on an issue with an `adp implement` write plan, and `adp check` on a PR. No check is skipped for lack of fixtures.
- **The tests then run with a read-only token,** exactly as today, so E6, W1, W2 and #54's W7 still check that nothing can write, and E7, W5 and #54's W8 that no command changes the clone (#1's spec §3.9, #32's spec §3.7, #54's spec §3.6).
- **`.github/workflows/adp-live.yml` leaves the home repository.**
- **When they run:** on every home-repository PR that changes `tools/adp/`, or the home repository's workflows that run ADP's tests, and on demand.
- **smoyerx/adp-scratch.** Nothing in ADP names it or needs it after this change. Whether to archive it is the owner's call, outside this change.

### 2.8 Results on home-repository PRs

- **A live-test result is meant to gate merging.** The home repository's ruleset may require its check, and ADP's docs recommend that. Which checks the ruleset requires is the home repository's configuration.
- **A contract result on a PR is informational,** and never meant to be required. The contract suite gates releases instead (§2.6).
- **An infrastructure failure is reported as one** (§2.3), so a reviewer can tell it from a test failure and re-run it.

### 2.9 Rate limits

The remote tier's tests stay within GitHub's rate limits:

- each run has a budget of API calls, and keeps its fixtures small;
- fixtures are created once per run and shared across the suites that can use them;
- on a rate-limit response, a run backs off and retries, honoring `retry-after` and the reset headers;
- a rate-limit failure is reported as an infrastructure failure, not a test failure;
- the number of remote runs in progress at once is capped.

### 2.10 Configuration

**Nothing in ADP's code or docs names a particular test organization, App or home repository.** They are configuration, in one documented place. If ADP moves, into a monorepo for example, its new home's owners use their own test organization and App by changing only that configuration.

**The one-time setup** is documented: creating the test organization, creating and installing the App, and setting the configuration. It is the only setup done by hand, and it's done once per home, not once per run.

### 2.11 Docs and glossary

- **`tools/adp/CLAUDE.md`, and the contract suite's and the live tests' READMEs,** describe the two tiers and how to run each, and no longer mention the scratch repository or `adp-live.yml`.
- **Glossary:** *Local tier*, *Remote tier*, *Throwaway repository*, *Test organization* and *Home repository* are added in this spec PR. *GitHub contract suite*'s definition, which says it writes only to a scratch repository, is amended by the PR that moves the suite.

### 2.12 Out of scope

- **Building release artifacts from the commit under test and installing from them** in the run's setup, and the release gate itself, which are #3's.
- **Suites for areas no suite covers yet:** ADP's write tests, skill tests and routing tests, and the inventory of every suite's coverage and gaps. These are #152's.
- **Archiving smoyerx/adp-scratch** (§2.7).
- **Choosing which checks the home repository's ruleset requires** (§2.8).
- **Running the local tier on macOS,** which `adp-test.yml` stopped doing because macOS minutes cost ten times Linux's in a private home repository: #170, Run ADP's local tests on macOS again.
- **Remote runs on PRs from forks.** A remote run executes the PR's code with write credentials to the test organization, so a fork's PR is untrusted code. Remote runs start only for PRs whose branch is in the home repository. Supporting PRs from forks is a later change, if ADP takes outside contributions.

### 2.13 Left to `design.md`

The questions in §1 Open questions; the mark and the age limit; the sweep's schedule; the run's API-call budget and the cap on concurrent runs; where the configuration lives and its format; how the local tier's CI job removes network access; the workflow changes in the home repository, and their place in the location-independence list of #1's design; the slices and test seams; and any ADR the design records.

## 3. Scenarios

**Base state:** the test organization and the App are set up and configured (§2.10). The App is installed on the test organization and on the home repository's account. The organization holds no repository carrying the tier's mark.

**How each row is checked:**

- **Test** rows are automated tests named by their ids, in the local tier, against fixtures.
- **Run** rows are checked by the remote tier's own runs: once in the PR that delivers them, and every run after that, through its setup's and cleanup's checks.
- **Review** rows are checked by review of the PR that delivers them.

### 3.1 The local tier

| Id | Given | Action | Expect | Checked by |
|---|---|---|---|---|
| L1 | A home-repository PR that changes `tools/adp/` | The local tier's CI job | `go vet` under every build tag, `go test ./...` and the bundle tests run, on Linux, with no GitHub token and no network | Run |
| L2 | A local-tier test that calls GitHub, read-only | The local tier's CI job | That test fails in the job with no network | Review: shown once, in the PR that adds the enforcement |
| L3 | A laptop with Go and no `gh` login | `go vet ./... && go test ./...` from `tools/adp` | Passes | Review |

### 3.2 A run

| Id | Given | Action | Expect | Checked by |
|---|---|---|---|---|
| R1 | Base | A run for commit C | A new repository carrying the mark, public on GitHub Free, with ADP's labels, the stub `adp-check` workflow, a ruleset requiring `adp-check` with no bypass actors, the issue templates and a second assignable user; `adp` built from C; the fixtures created | Run |
| R2 | A run whose tests pass, and one whose tests fail | The run ends | Its repository is deleted in both cases; its result is posted on C in the home repository as passed or as a test failure | Run |
| R3 | A run interrupted before cleanup, so its marked repository remains | The sweep, once the repository is past its age limit | The repository is deleted | Test, for which repositories the sweep selects; Run, for the sweep itself |
| R4 | The organization holds a repository without the mark, and a marked one younger than the age limit | The sweep | Neither is deleted | Test |
| R5 | The configuration is missing, or the App lacks a permission it needs | A run | Nothing is created; an infrastructure failure naming what's missing | Test |
| R6 | GitHub answers with a rate-limit response during a run | The run continues | It backs off, honoring `retry-after` and the reset headers, and retries; if the budget runs out, the result is an infrastructure failure, not a test failure | Test |
| R7 | The cap on concurrent runs is reached | Another run is started | It waits until a run ends, rather than starting | Test or Run, as the design decides |

### 3.3 The suites in the remote tier

| Id | Given | Action | Expect | Checked by |
|---|---|---|---|---|
| C1 | Base | A scheduled contract run | The contract suite runs in a throwaway repository, with no by-hand setup | Run |
| C2 | A scheduled contract run that fails | The run ends | Someone is alerted, as the design decides | Run, shown once |
| C3 | A home-repository PR that changes the contract suite | Opening or pushing to the PR | A contract run; its result is posted on the PR's head commit, as a check meant not to be required | Run |
| C4 | A home-repository PR that changes nothing in the contract suite | Opening the PR | No contract run | Run |
| C5 | Base | A contract run on demand for commit C | The suite runs for C, and its result is posted on C | Run |
| V1 | Base | A live run | Every check runs, none skipped for lack of fixtures: `adp list <N>`, the skill commands, W2's refused apply run and `adp check`, with the read-only token for E6, W1, W2 and W7, and E7, W5 and W8 in a fresh clone | Run |
| V2 | A home-repository PR that changes `tools/adp/` | Opening or pushing to the PR | A live run; its result is posted on the PR's head commit, as a check meant to be required | Run |
| V3 | A home-repository PR that changes nothing under `tools/adp/`, nor the workflows that run ADP's tests | Opening the PR | No live run | Run |

### 3.4 The home repository

| Id | Given | Action | Expect | Checked by |
|---|---|---|---|---|
| H1 | The change merged | List the home repository's workflows and secrets | No `adp-live.yml`; no secret that can write to the test organization | Review |
| H2 | The change merged | Search ADP's code and docs | No name of a particular test organization, App or home repository outside the configuration; no `smoyerx/adp-scratch` or `ADP_SCRATCH_REPO` | Review |

## 4. Acceptance criteria

1. Every Test row in §3 is an automated test, named by its id, that passes in the local tier.
2. Every Run row in §3 has been seen to hold in the remote tier's runs, from the PR that delivers it.
3. The local tier's CI job runs on at least one OS with no GitHub token and no network, and passes.
4. The contract suite and the live tests run only in throwaway repositories, with no by-hand setup step, and `adp-live.yml` is gone from the home repository.
5. The contract suite runs on its schedule, before each release when #3 asks for it, on PRs that change it, and on demand, and a scheduled failure alerts someone.
6. The live tests run on every home-repository PR that changes `tools/adp/`, with every check run, and their result is posted on the PR.
7. The home repository holds no secret that can write to the test organization, and nothing in ADP names a particular test organization, App or home repository outside the configuration.
8. The one-time setup of the test organization and the App is documented, and the docs and glossary are amended as §2.11 says.
