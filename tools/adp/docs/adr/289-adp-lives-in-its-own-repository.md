---
status: accepted
superseded_by: null
---
# Keep ADP in a repository of its own, public and MIT-licensed

## Context

ADP was organized to move into a monorepo one day. Everything it has lives in one subtree, `tools/adp/`, and a convention keeps it location-independent so that moving it stays a subtree move. Only a few files that GitHub or the tools require may sit outside the subtree. ADP is to become public, with a small website to promote and document it. Organizations that want ADP in their own monorepo, or want a variant of it, need a way to get it that doesn't depend on where it lives.

## Decision

ADP stays in a repository of its own, made public when it's ready, under the MIT license, with a small website. An organization that wants a variant of ADP, or wants it in its monorepo, forks it and changes what it wishes.

The location-independence convention is retired. ADP's files are laid out as a standalone repository's are, at the repository root, with its own docs in the root `docs/`.

Using ADP within a monorepo stays a key design point and isn't changed by this decision. Scopes, each scope's `docs/`, and changes and ADRs in any scope stay as `adp.md` describes them (see adp.md, Directory layout).

## Consequences

- ADP no longer has to keep every file in one subtree, list the exceptions, or configure where its subtree is. Its workflows, docs and paths get simpler.
- Moving ADP's files to the repository root moves every change folder once, so links to their old paths in closed issues and PRs break. No change is open, so no current ticket's links break. ADR-1-change-folders-never-move is not superseded: change folders still never move when a change ends.
- A fork carries ADP's history, specs, designs and ADRs. Keeping a variant current is the fork's own work, through ordinary merges from this repository.
- The MIT license lets anyone use, change and redistribute ADP, including in closed-source work, as long as they keep the copyright notice.
- ADR-1-standalone-go-cli named this move as a reason to revisit a `gh` extension. The repository is named `adp`, not `gh-<name>` as an extension requires, so the standalone CLI stands.

## Alternatives considered

- **Keep ADP ready to move into a monorepo,** as a subtree with the location-independence convention. It keeps costs in the layout, the workflows and the docs for a move that is no longer planned, and an organization that wants ADP in its monorepo can still copy a fork's tree into it.
- **A BSD license.** The two-clause BSD license grants almost the same rights as MIT. MIT is the more widely used and recognized license for developer tools.

## Revisit if

Organizations that adopt ADP report that forking doesn't work for bringing it into their monorepo, such as keeping a vendored copy current costing them more than this repository can reduce, or ADP gets a maintaining organization of its own that needs it in a shared repository.
