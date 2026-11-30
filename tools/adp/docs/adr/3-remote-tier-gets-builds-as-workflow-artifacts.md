---
status: accepted
superseded_by: null
---
# Hand the remote tier its builds as workflow artifacts

## Context

A release is published only after the remote tier has installed and tested the exact archives its draft holds, and a PR's test build is built and installed the same way. The remote tier runs in the runner repository, in the test organization, with a fixed workflow that has Go and nothing else, and its only access to the home repository is through the dispatch App. GitHub shows a draft release only to a token with push access to its repository. GoReleaser builds ADP's archives, and the home repository pins its version.

## Decision

- **The home repository's workflows build,** with GoReleaser: the release workflow builds the draft's archives and checksums file, and `adp-remote.yml` builds a PR's test build with `--snapshot`. Each uploads GoReleaser's output as a short-lived Actions artifact of its own run, and passes that run's id to the runner.
- **The remote tier downloads that artifact** from the home repository with a dispatch App token narrowed to Actions: read, checks the archive for its own platform against the checksums file, unpacks `adp`, and runs `adp install` from it into the throwaway repository.
- For a release, the artifact holds the same files GoReleaser attached to the draft, so the gate tests the draft's bytes without reading the draft.

## Consequences

- The dispatch App keeps the permissions it has: it already has Actions: read and write, installed on the home repository, to dispatch the runner. No key the runner holds can write to the home repository's contents.
- GoReleaser runs only in the home repository, at the version it pins. The runner needs no build tool beyond Go, which runs the suites.
- The runner's workflow gains an input, the run that holds the build, so its one-time setup is redone once.
- A PR run that changes ADP now builds four archives before it dispatches, which costs home-repository Actions minutes on every such PR.
- An artifact expires: a run started after its retention ends has nothing to install, and fails as an infrastructure failure.

## Alternatives considered

- **The runner downloads from the draft,** with the dispatch App given Contents: write on the home repository. It's the most direct path to the draft's bytes, but a leaked runner secret could then push code to the home repository, and a PR's test build, which is never a draft, would still need another path.
- **The runner rebuilds the archives reproducibly** and compares them with the draft's checksums file. It needs the same Go and GoReleaser versions on both sides to stay byte-identical, and it tests a second build, not the draft's.

## Revisit if

GitHub lets a read-only token read draft releases, the runner comes to run in the home repository, or artifact downloads across repositories start failing or costing more than the runs they serve.
