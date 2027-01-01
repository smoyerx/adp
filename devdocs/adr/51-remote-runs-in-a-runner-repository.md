---
status: accepted
superseded_by: null
---
# Run the remote tier in a runner repository in the test organization

## Context

A GitHub Actions workflow can use a repository's secrets only when it runs in that repository. The remote tier's write credential, the runner App's key, must never be in the home repository, so its runs have to execute somewhere else, and something has to start them there. The tier's logic, its setup, fixtures, cleanup and sweep, changes with ADP, and the PR that changes it has to be seen working (#51's spec, Scenarios). GitHub turns off scheduled workflows in a public repository that has had no commits for 60 days. A check that a ruleset requires and that is never posted leaves a PR blocked. A job that runs code from a branch can read every secret its job can, including from the runner's process memory, as the 2025 compromise of the `tj-actions/changed-files` action showed.

## Decision

- **A runner repository** in the test organization holds the runner App's key and the dispatch App's key. It has one small, fixed workflow, started only by `workflow_dispatch`. It checks out the commit under test from the home repository and runs a Go program from that commit, which does everything else: it creates and sets up the throwaway repository, creates the fixtures, runs the suites, reports the result and deletes the repository. Everything runs in one job.
- **Every trigger lives in the home repository,** in a workflow that dispatches the runner with the dispatch App's token: PRs, by the paths they change; the schedules, of the contract runs and the sweep; and runs on demand. It creates each run's check on the home commit as queued, and the run completes it. When a PR changes nothing a suite covers, it posts that suite's check as passed, saying no run was needed.
- **The test organization holds nothing but throwaway repositories and the runner repository,** as the setup docs say, so the code a run executes, which can read both keys, can reach nothing of value.

## Consequences

- The tier's logic is versioned and reviewed with ADP, and a PR that changes it runs with its own changes.
- Changing the runner's workflow means copying it into the runner repository by hand, so it holds nothing that changes often.
- Anyone who can push a branch to the home repository can run code that reads the runner App's key, and so can write to the test organization. That's GitHub's own trust model for branches in a repository, and is why PRs from forks get no remote runs.
- A key that may have leaked is dealt with by rotating it or suspending its App, which the setup docs describe.
- Every check a home ruleset may require is always posted, so requiring one never blocks a PR that doesn't need its run.

## Alternatives considered

- **Schedules in the runner repository's own workflow.** One less dispatch, but GitHub would turn them off after 60 days without commits there, and changing one would mean copying the file by hand.
- **The home repository's job waits for the run,** so its own status is the check, with no Checks API. It ties up a home runner for the whole run, and cancelling it doesn't cancel the run.
- **Two jobs: a trusted job and a test job.** The trusted job creates, sets up and deletes the repository, with code from the home repository's default branch, and the test job runs the suites from the commit under test holding only that run's short-lived token. The keys never reach code from a branch. It was rejected for now because a token has to be passed between jobs, which Actions makes awkward, and because a PR that changes the setup would be tested with the old setup until it merged.

## Revisit if

The home repository gives push access to people who aren't trusted with write access to the test organization, the test organization comes to hold anything but throwaway repositories and the runner repository, or a key is found to have leaked. Each of these points to the two-job split.
