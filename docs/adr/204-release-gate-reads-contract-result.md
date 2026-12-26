---
status: accepted
superseded_by: null
---
# Gate a release on its live run and the contract suite's latest result

## Context

A release is built once, as a draft, and published only if its gate passes; a failed gate's draft is deleted. The remote tier runs in the runner repository and reports each suite as a check run on the home repository's commit, which it always completes, even after a timeout or a cancel. A job that waits on another workflow holds a runner for the whole wait, which is billed while the repository is private. The same commit can carry other remote-tier checks, from a PR or a scheduled run.

The contract suite tests GitHub's own behavior, which a release doesn't change. It takes several minutes, and its API calls share one hourly quota with every other remote run. On 2026-12-01 the gate for `v0.1.0-rc.1` failed when the contract suite ran out of that quota, though the live suite on the draft had passed. The contract suite already runs weekly on the default branch's head, and a failure there opens an alert issue. A failed weekly run can be answered with a fix and an on-demand run, without waiting a week.

## Decision

- **The release's two checks are `adp-release-contract` and `adp-release-live`.** A draft is published only when both passed, after the local tier passed on the tagged commit.
- **`adp-release-contract` is a verdict, not a run.** Before it builds the draft, the release workflow reads the contract suite's latest result on the default branch: the newest completed `adp-contract` check on the default branch's first-parent history, which a scheduled or on-demand run of a head posts, and a PR's run never does. It passes only if that result passed and no "Scheduled contract run failed" issue is open. The workflow posts it, with a summary saying which condition failed and why. If it fails, nothing is built or run.
- **`adp-release-live` is a remote run** of the live suite on the draft's own archives.
- **The release workflow builds and dispatches, then ends.** `adp-remote.yml` publishes or deletes, in a job started by `check_run: completed` for a check named `adp-release-*`. When both release checks on the commit have completed, it publishes the draft whose tag points at the commit if both passed, and deletes it otherwise. While one is still open, it does nothing. If anything fails before the dispatch, the release workflow deletes the draft itself.

## Consequences

- A release never runs the contract suite, so it costs one live run's time and quota, and can't fail for a quota the contract suite used up.
- A release can be blocked by a contract result days old. A maintainer clears it by fixing the cause, running the suite on demand on the new head, and closing the alert issue.
- A failed contract condition is found in seconds, before the draft is built.
- No home-repository job waits on the remote tier. A release's steps are split between two workflows, so reading how a release happens means reading both.
- The release checks have names of their own, so they're never confused with a PR's or a scheduled run's checks on the same commit.

## Alternatives considered

- **The release runs both suites,** as the gate did before this change. It tests GitHub's behavior on the day of the release, but it doubles the release's time and quota, and a quota shortage fails a release whose code is sound.
- **The release job checks the contract result at publish time,** after the live run. It needs no second check, but a failed condition is found only after a build and a remote run, and no check's summary can say why, since the runner writes the live check's.
- **The release workflow polls the checks** until they complete, then publishes or deletes. Everything is in one file, but a job holds a runner for the whole run, and cancelling it leaves the run going.

## Revisit if

A release changes GitHub behavior the contract suite tests, such as by shipping a workflow that GitHub runs; the weekly contract run stops being reliable enough that its result is often stale or missing; or the remote tier moves into the home repository, so the release could wait on a job of its own run.
