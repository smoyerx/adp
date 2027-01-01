---
status: accepted
superseded_by: null
---
# Keep ADP's documents in `devdocs/`, and move this repository's once

## Context

ADP keeps each project's change folders, ADRs and glossary in one directory, which the `adp` CLI finds by its exact name. Until now that was `docs/`, one of the most common directory names. In many repositories `docs/` is already a published site's source, a build's output, or a directory another team owns, and an adopter has no way around the clash.

The name is cheap to change only before ADP's first stable release. Today this repository is the only one with ADP installed. After that release, a new name breaks every repository that uses ADP.

## Decision

ADP keeps a project's documents in `devdocs/`, and reads nothing in `docs/` as its own. The name is fixed, with no setting, and the CLI defines it in one place.

This repository's own documents move from `docs/` to `devdocs/` once, in the PR that upgrades it to the first release that reads `devdocs/`. `docs/` keeps only what is for people who use ADP.

## Consequences

- An adopter's `docs/` stays entirely theirs. A repository that already has a `devdocs/` shares it with ADP.
- The name doesn't mention ADP, so a newcomer learns what the directory holds from the repository's `AGENTS.md`, not from the name.
- Every repository that uses ADP has the same layout, so skills, documentation and examples can name paths directly.
- Links to this repository's old paths, in existing issues and PRs, break. They are for people, and ADP never reads them. Merged specs, designs and ADRs keep the old paths in their text.
- ADR-1-change-folders-never-move is not superseded: change folders still never move when a change ends, or at any other time. This move comes from the directory's new name, and happens once.

## Alternatives considered

- **Keep `docs/`.** It's familiar and needs no work, but the clashes it causes have no workaround, and they'd appear only once other teams adopt ADP.
- **A setting for the name,** such as in `.adp/config.yaml`. Every command, skill and CI check would have to read it, and for the commands that read only GitHub, from the right commit. An uncommon default removes most of the need. Since the CLI defines the name in one place, a setting can still be added without breaking anyone.
- **A name with ADP in it,** such as `adp/` or `adpdocs/`. It's the least likely to clash, but the specs and decisions in it belong to the project and outlive the tool that wrote them.
- **`specs/`, `design/` and similar single words.** Each names only part of what the directory holds, and is more likely to be taken already: spec-kit, for one, uses `specs/`.
- **`dev-docs/`.** The same name with a hyphen. The form without one reads as a single word, as Go's `testdata` does.

## Revisit if

An adopter reports that `devdocs/` clashes with a directory it can't rename or share, or that a policy of its own fixes where such documents go. Either would justify the setting, with `devdocs/` as its default.
