# Design: Keep ADP's documents in `devdocs/`, not `docs/`

The directory's name becomes one constant in `internal/grammar`, and everything ADP ships changes with it in one PR. This repository's own documents can't move yet, since its installed `adp`, 0.1.0-rc.10, reads only `docs/`. They move in a second PR, which also upgrades the repository to `v0.1.0-rc.11`. So there are two slices, with a release between them. `docs/adp.md`, the founding document, changes in this design's PR, since an implementation PR can't amend it.

## Design

### The name

ADP's documents go in `devdocs/`, with no setting, and this repository's move once: ADR-390-keep-documents-in-devdocs.

`internal/grammar` gets an exported constant, `Devdocs = "devdocs"`. These use it, and no other shipped code that finds or builds a path holds the name:

- **`grammar.ChangeFolders` and `grammar.ADRs`,** which match a path's parts against it. Nothing else decides what is a change folder or an ADR, so `adp` ignores `docs/` with no further change, and `adp check` does too.
- **`plan.ProjectDocs`,** renamed `plan.ProjectDevdocs`, which builds the directory's path for a project.

Help text, messages and the JSON field descriptions are prose, and name `devdocs/` directly. So do tests and the remote tier's fixtures, which state the paths they expect.

`plan.IssueTemplates` keeps its `docs/`: that is where GitHub looks for an issue template, not ADP's directory.

### The output of `adp spec`

| Now | Becomes |
|---|---|
| `result.docs` | `result.devdocs` |
| The warning `docs-missing` | `devdocs-missing` |
| `plan.SpecEvidence.Docs`, `plan.WarningDocsMissing` | `Devdocs`, `WarningDevdocsMissing` |

The warning's hint doesn't change. No alias is kept for an old name: a skill calls only the `adp` of its own version.

### The words

`<docs>` becomes `<devdocs>`, and a path in ADP's directory starts with `devdocs/`, in:

- **The CLI:** the help in `cli.go`, `adr.go` and `spec.go`, and the field descriptions in `internal/reference/*.yaml`.
- **The skills:** `skills/adp-spec/SKILL.md`, and the shared references `adr.md`, `interviewing.md` and `reading.md`.
- **The glossary:** the entries for `<docs>`, ADR, Change folder and Project.
- **For repository owners:** `docs/install.md`, and `examples/agents/AGENTS-section.md` with its copy in `docs/install.md`.

`docs/install.md`, Repositories with existing documents or work, also says what the spec's §2.3 settles: existing decision records stay where they are, and a team that wants agents to read them names their directory in `AGENTS.md`; a glossary moves to `devdocs/glossary.md`; and a repository's own `devdocs/` can be shared, with the advice on numbered folders applying to `devdocs/changes/`.

No skill's `description` changes, so the routing benchmark doesn't need to run.

### `docs/adp.md`

This design's PR changes its text to the new name. It also replaces the paths to itself and to three specs with plain references, such as "#301's spec", so that the file can move in S2 with no edit. `docs/install.md` stays where it is, so the references to it don't change.

Until S2 merges, `docs/adp.md` describes `devdocs/` while this repository still uses `docs/`. That's the usual gap between a rule and the release that brings it. Work in this repository follows the installed skills, which take every path from the CLI.

### The source's glossary

S1 changes the glossary's text but not its place, `docs/glossary.md`, which is a path in ADP's source and not one the CLI looks for. S2 moves it with the rest, and changes what reads it there:

- the `go:embed` line in `bundle.go`, `bundle.Assemble`, and `checkCodes` in `cmd/adp-bundle`, with their tests;
- the path filters in `adp-test.yml` and `adp-remote.yml`, and the list of paths in `adp-remote.yml`'s message;
- `sourcePaths` in `benchmarks/routing/versions.go`.

**The routing benchmark builds old versions with today's bundle code,** which will look for `devdocs/glossary.md`. Every version up to and including `v0.1.0-rc.11` has it in `docs/`. So `sourceAt` checks whether the commit has `devdocs/glossary.md`. If it doesn't, `sourceAt` reads `docs/glossary.md` and gives it the new path. This works alongside `formerPrefix`, which handles versions from before ADP's tree moved to the repository root.

### This repository's move

S2 is one PR, in this order:

1. **Upgrade** to `v0.1.0-rc.11`, following `docs/install.md`, Upgrading, for mise.
2. **Move** `docs/changes/`, `docs/adr/`, `docs/glossary.md` and `docs/adp.md` to `devdocs/` with `git mv`, in a commit of their own that edits none of them.
3. **Update** what names a moved file: the code and workflows above, `AGENTS.md`, and the READMEs in `cmd/adp-remote`, `internal/contract`, `internal/live` and `benchmarks/routing`. A `grep` for the old paths finds any others.

**Exact renames matter to `adp check`.** It treats a renamed ADR as changed and not as added, and an added ADR must be named for the PR's ticket. Moving the files unedited makes every one an exact rename. Tried on the documents at `1187cea`, git reports all 60 files as exact renames, and the source's check rules, reading `devdocs/`, pass all 16 designs and 25 ADRs.

**Two versions of `adp` are in play while S2 is built.** The session that builds it has rc.10's skills, and the branch pins rc.11:

- The skill's own calls need rc.10: `mise exec github:smoyerx/adp@0.1.0-rc.10 -- adp …`.
- `adp check` has to be rc.11, the version the branch pins, as it is in CI. Run by rc.10, it fails because the installed skills are another version's.
- After the merge, the next step needs `mise install` and a new agent session.

**Other work in progress.** An open PR that adds a file in `docs/changes/` or `docs/adr/` merges before S2, or moves its files after it. Otherwise it leaves documents in `docs/`, where `adp` no longer looks.

### The release between the slices

The maintainer cuts `v0.1.0-rc.11` after S1 merges, in the order #71 gives. Its notes say that ADP's documents are now in `devdocs/`. ADP doesn't track releases, so once S1's ticket closes, S2's ticket shows as Ready to start even if the release isn't out. S2 starts only once it is.

## Test seams

- **The CLI's scenario tests,** in `internal/cli`, are the seam for the behavior. The spec's rows D1 to D9 go in a test function of their own, `TestDevdocs`, since the slice format's rows already use those ids. Their base state is the spec's own, in which #10 has no slice tickets. The existing rows move to `devdocs/` paths and otherwise don't change, so they show that nothing else did.
- **`internal/grammar`'s tests** move to the new paths, with cases in which a path in `docs/` is neither a change folder nor an ADR.
- **`internal/reference`'s tests and `adp-bundle`** check that the JSON reference and the skills name the new field and code.
- **The live and contract suites** run on both PRs, with their fixtures in `devdocs/` from S1.
- **`benchmarks/routing`'s version test** gets a case with the glossary in `docs/`, beside the one for the former prefix.
- **Review** checks that no text still has the old name, with a `grep`. It isn't automated because it's a one-time rename, and `docs/` stays a valid word in ADP's text, such as for `docs/install.md`.

## Slices

### S1: ADP keeps its documents in devdocs/

- **Delivers:** an `adp`, skills and owner's documentation that use `devdocs/`: the constant and what uses it, the renamed field and warning, the help and field descriptions, the skills and references, the glossary's text, `docs/install.md`, the example `AGENTS.md` section, and the tests and fixtures. This repository's own files don't move.
- **Acceptance:** rows D1 to D9 pass in `TestDevdocs`, by id; criterion 4 holds, with the name in one constant; criterion 3 holds: nothing that ships, and nothing in `docs/install.md` or `examples/`, says that ADP's documents are in `docs/`; `docs/install.md` says what the spec's §2.3 settles; `go vet`, `go test`, `adp-bundle`, markdownlint and the remote tier pass.
- **Blocked by:** none

### S2: This repository uses rc.11 and keeps its documents in devdocs/

- **Delivers:** this repository upgraded to `v0.1.0-rc.11`, with its documents in `devdocs/`, everything that names them updated, and a routing benchmark that still builds older versions. It starts only once `v0.1.0-rc.11` is published with S1 in it.
- **Acceptance:** the release's notes say that ADP's documents are now in `devdocs/` (criterion 2); `docs/` holds only `install.md`; the moved files are exact renames; rc.11's `adp check` passes on the PR; a test builds the skills of a version whose glossary is in `docs/`; no file outside merged specs, designs and ADRs has a moved file's old path, except for the benchmark's older versions (criterion 6); once the PR merges, `adp list` gives no finding the move caused, and `adp list --adrs` lists every ADR it listed before (criterion 5); `go vet`, `go test`, `adp-bundle`, markdownlint and the remote tier pass.
- **Blocked by:** S1
