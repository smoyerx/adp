---
status: superseded
superseded_by: ADR-204-release-gate-reads-contract-result
---
# Publish a release when its gate checks complete

## Context

A release is built once, as a draft, and published only if the remote tier passes on its exact artifacts; a failed run's draft is deleted. The remote tier runs in the runner repository, and reports each suite as a check run on the home repository's commit, which it always completes, even after a timeout or a cancel. A job that waits on another workflow holds a runner for the whole wait, which is billed while the repository is private, and counts against the account's concurrent jobs either way. The same commit can carry other remote-tier checks, from a PR or a scheduled run.

## Decision

- **The release workflow builds and dispatches, then ends.** On a release tag it runs the local tier, builds the draft, and dispatches a remote run of both suites whose checks are named `adp-release-live` and `adp-release-contract`. If anything fails before the dispatch, it deletes the draft itself.
- **`adp-remote.yml` publishes or deletes,** in a job started by `check_run: completed` for a check named `adp-release-*`. When both release checks on that commit have completed, it publishes the draft whose tag points at the commit if both passed, and deletes it otherwise. While one is still running, it does nothing.

## Consequences

- No home-repository job waits on the remote tier, as no other home workflow does.
- A release's steps are split between two workflows, so reading how a release happens means reading both.
- The release checks have names of their own, so they're never confused with a PR's or a scheduled run's checks on the same commit.
- A release whose checks never complete stays a draft; the runner's always-run finish step makes that a failure of the tier itself, not of the gate.

## Alternatives considered

- **The release workflow polls the two checks** until they complete, then publishes or deletes. Everything is in one file, but a job holds a runner for the whole run, and cancelling it leaves the run going: the reasons ADR `51-remote-runs-in-a-runner-repository` rejected waiting for PR runs.

## Revisit if

The remote tier moves into the home repository, so the release could wait on a job of its own run.
