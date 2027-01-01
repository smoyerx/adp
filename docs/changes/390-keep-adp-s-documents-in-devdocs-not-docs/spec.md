# Spec: Keep ADP's documents in `devdocs/`, not `docs/`

## 1. Intent

### Problem

ADP keeps each project's change folders, ADRs and glossary in `docs/`, one of the most common directory names, and a repository can't choose another. Sharing it is a problem when `docs/` is:

- a published site's source, so that specs and ADRs could be published, or fail the site's build;
- a build's output, or gitignored, so that ADP's files could be deleted or never committed;
- owned by another team through CODEOWNERS, so that every spec PR needs that team's review.

The `adp` CLI finds these files by their exact paths, so an adopter has no workaround. The name is cheap to change now. After the stable release, changing it would break every repository that uses ADP.

### Proposed outcome

ADP keeps its documents in `devdocs/`, a name that says what the directory holds and that few repositories use for anything else. `docs/` is left to the repository.

### Affected users and systems

- **Repositories that adopt ADP** get `devdocs/` in each project, and nothing of ADP's in `docs/`.
- **This repository** is the only one with ADP installed. Its own documents move.
- **The `adp` CLI, the skills, the shared references, ADP's vocabulary** and the documentation for repository owners all name the new directory.

### Constraints

- It's in `v0.1.0-rc.11`, and so before the stable release.
- This repository uses ADP from a release, and its installed `adp`, 0.1.0-rc.10, finds documents only in `docs/`. So its documents can't move until it upgrades to a release that reads `devdocs/`.

### Open questions

None.

## 2. Specification

### 2.1 Where ADP's documents are

- **Each project's ADP documents are in its `devdocs/`:** `<project-path>/devdocs/`, or `devdocs/` for the root project. It holds `changes/<N>-<slug>/`, `adr/<N>-<slug>.md` and `glossary.md`. Their names and formats don't change.
- **A project** is a directory whose work is documented in its own `devdocs/`.
- **ADP finds change folders, ADRs and glossaries only there.** It reads nothing in a `docs/` as its own, and gives no finding or warning about what it holds, even when it looks like a change folder or an ADR.
- **`docs/` keeps its meaning to GitHub.** `adp capture` still warns about an issue template in `docs/`, one of the places GitHub offers a template from.
- **The name is fixed,** with no setting. The CLI defines it in one place, so that a setting could be added later.

### 2.2 The words for it

`<docs>`, ADP's shorthand for the directory, becomes `<devdocs>`, since a repository's `docs/` is now something else. The names that carry it change too, in the output of `adp spec`:

| Now | Becomes |
|---|---|
| `result.docs` | `result.devdocs` |
| `docs-missing` | `devdocs-missing` |

The CLI's help, messages, hints and JSON field descriptions, the skills, the shared references, the glossary, `docs/adp.md`, `docs/install.md` and the example `AGENTS.md` section all use the new name.

### 2.3 Repositories with existing documents

`docs/install.md` tells an adopter what ADP does with documents the repository already has:

- Existing decision records stay where they are. The skills look for ADRs only in `devdocs/adr/`, so a team that wants agents to read the existing ones names their directory in `AGENTS.md`.
- A glossary moves to `devdocs/glossary.md` in its project, where the skills look for it.
- A repository that already has a `devdocs/` can share it with ADP. The advice on folders in `changes/` whose names start with a number applies to `devdocs/changes/`.

### 2.4 This repository's documents

- **They move in the PR that upgrades this repository to `v0.1.0-rc.11`,** so that the installed `adp` and the documents agree on every commit of the default branch.
- **What moves:** `docs/changes/`, `docs/adr/`, `docs/glossary.md` and `docs/adp.md`, to the same places in `devdocs/`. `docs/install.md` stays. In this repository, `docs/` is for people who use ADP, and `devdocs/` is for people who develop it.
- **This change's own folder** starts in `docs/changes/`, and moves with the rest.
- **Merged specs, designs and ADRs aren't edited.** Where one names a path in `docs/`, it stays as it was written. Relative links between the files that move keep working.
- **Everything else that names a moved file** is updated in the same PR, such as `AGENTS.md`, the workflows' path filters, the README files and the code that reads the glossary.
- **The routing benchmark** can still build the skills of a version from before the move.
- **Links from GitHub break,** such as those in existing tickets and PRs, which point at the default branch. They are for people, and ADP never reads them. They aren't updated.

`ADR-1-change-folders-never-move` still holds: a change folder doesn't move when its change ends, or at any other time. This one move, with the directory's name, is recorded in an ADR for this change.

### 2.5 Out of scope

- **A setting for the name,** such as in `.adp/config.yaml`. It waits until an adopter needs one.
- **Help with moving for other repositories,** in the CLI or in the documentation, since no other repository has ADP installed. The release notes only say that the location changed.
- **#182, Document how to split or merge a repository that uses ADP,** which proposes an archive directory in `docs/`. It takes the new name when it's done.

## 3. Scenarios

**Base state:** a repository with ADP installed and an open change ticket #10, labeled `adp:change`, with no slice tickets and no open PRs. The default branch has `devdocs/changes/10-pay/spec.md`, `devdocs/adr/10-use-go.md` and no `docs/`. Issue #30, "Refund flow", is open and outside ADP.

Each row is an automated test, named by its id.

| Id | Starting state | Action | Expected |
|---|---|---|---|
| D1 | The base state | `adp list 10` | Designing, with the folder `devdocs/changes/10-pay/` |
| D2 | The spec is in `docs/changes/10-pay/` instead | `adp list 10` | Specifying, with no finding |
| D3 | The spec is in `libs/x/devdocs/changes/10-pay/` instead | `adp list 10` | Designing, with the folder `libs/x/devdocs/changes/10-pay/` |
| D4 | `docs/changes/10-old/notes.md` and `docs/changes/2024-q1-release/plan.md` also exist | `adp list` | The same result as in the base state, with no finding |
| D5 | `docs/adr/0001-use-postgres.md` also exists | `adp list --adrs` | Only `ADR-10-use-go` |
| D6 | The base state | `adp spec 30` | `devdocs` is `devdocs/`, and `folder` is `devdocs/changes/30-refund-flow/` |
| D7 | `libs/x/` exists, with no `devdocs/` | `adp spec 30 --project-path libs/x` | `folder` is `libs/x/devdocs/changes/30-refund-flow/`, with the warning `devdocs-missing` |
| D8 | `libs/x/docs/guide.md` exists, and `libs/x/` has no `devdocs/` | `adp spec 30 --project-path libs/x` | The same as D7 |
| D9 | `docs/issue_template.md` also exists | `adp capture` | The warning `issue-templates`, naming `docs/issue_template.md` |

## 4. Acceptance criteria

1. Every row in Scenarios is a passing test, named by its id.
2. `v0.1.0-rc.11` or a later release has the change, and its notes say that ADP's documents are now in `devdocs/`.
3. Nothing that ships, and nothing in `docs/install.md` or `examples/`, says that ADP's documents are in `docs/`.
4. The CLI defines the directory's name in one place.
5. This repository uses that release, and its `docs/` holds no change folder, ADR, glossary or `adp.md`. `adp list` gives no finding caused by the move, and `adp list --adrs` lists every ADR it listed before.
6. Outside merged specs, designs and ADRs, no file in this repository points to a moved file's old path, except where the routing benchmark reads versions from before the move.
7. An accepted ADR for this change records the choice of `devdocs/` and the one-time move.
