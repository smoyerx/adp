---
status: accepted
superseded_by: null
---
# Ship ADP's shared logic as a standalone `adp` CLI in Go on go-gh

## Context

ADP's tracker skills all need the same mechanical facts: kinds, a ticket's PRs, a design's slices, statuses and findings. Re-deriving them from prose on every run is unreliable, so adp.md puts them in tested code (see adp.md, Packaging). That code must use the developer's existing `gh` login and host, including GitHub Enterprise Server, read GitHub through GraphQL, and be shared by every skill. ADP lives under `tools/adp/` in whatever repository it's in, and will move.

## Decision

The logic ships as one standalone command-line tool, `adp`, written in Go on GitHub's `cli/go-gh` library, which reuses `gh`'s login and host configuration and provides a GraphQL client. It is versioned with the skill bundle, and each skill requires the exact version it was released with. The design of change #1 sets the module's layout and its build.

## Consequences

- One tested implementation of ADP's rules, which skills, people and CI all call.
- Authentication, host selection and GitHub Enterprise Server support come from go-gh rather than ADP code.
- A skill needs the binary installed at a matching version; how it's released and installed is decided once ADP's home repository is settled (#3).
- Contributors to the CLI need Go.

## Alternatives considered

- **A `gh` extension.** An extension must live in its own repository named `gh-<name>`, which conflicts with keeping ADP in one subtree that moves as a whole.
- **Scripts bundled in each skill.** The Agent Skills format can't share executables between skills, so each would carry a copy, and scripts are harder to test as thoroughly.
- **Rust.** It has no equivalent of go-gh, so ADP would reimplement `gh`'s login and host handling. The `gh` ecosystem is Go.

## Revisit if

The Agent Skills format gains a way to share executables between skills, or ADP moves to a repository of its own where a `gh` extension's naming rule fits.
