# Agentic Development Protocol

This repository develops the Agentic Development Protocol (ADP), a workflow in which agents do development work through GitHub issues and PRs, and humans approve each step. ADP is a set of Agent Skills, named `adp-*`, and the `adp` CLI they run. This repository uses ADP for its own work.

In ADP's terms, `devdocs/adp.md` is this repository's founding document.

## Prior art

`.prior-art/` is gitignored, and not every developer has it. It may hold local clones of other Spec-Driven Development (SDD) toolkits, for reference. Committed documents never cite a path in it: cite an outside source by its URL at a commit instead.

## Vocabulary

Before working on ADP, read `devdocs/glossary.md`, and use its terms.

## Conventions in this repository

These are this repository's conventions, not ADP's: ADP doesn't ship them to the repositories that use it.

- Commit titles say what the commit changes, in 50 characters or fewer, with no trailing period and no Conventional Commits prefix. Keep process context, such as review passes, in the body.
- Refer to work by its issue number and title, such as "#3, ADP release and installation", not by informal labels.
- **`AGENTS.md` holds only what most sessions need.** Put a rule for an occasional task in the file that task uses, and leave a line here saying when to read it. The `CLAUDE.md` beside each `AGENTS.md` imports it, and otherwise holds only what is specific to Claude Code.

## Where things are

- `docs/` is for people who use ADP, and `devdocs/` is for people who develop it.
- `devdocs/adp.md`: ADP's founding document, with its principles and current rules. `devdocs/glossary.md`: its terms, ADP's vocabulary, which ships, apart from the terms for developing ADP only. `docs/install.md`: the repository owner's documentation.
- `devdocs/adr/`: accepted decisions. `devdocs/changes/<n>-<slug>/`: each change's `spec.md` and `design.md`, which are snapshots taken when they merged, not living documents.
- `skills/<name>/SKILL.md` and `references/`: the source for the skills. `adp-bundle` copies the shared `references/`, and ADP's vocabulary from the glossary, into each skill (ADR `209-copy-references-and-vocabulary-into-each-skill`).
- `internal/reference/`: the YAML that describes each field of the CLI's `--json` output, its contract with the skills. Read it when writing or changing a skill.
- `cmd/adp`: the CLI. `internal/bundle` builds a version's skills and installs them, for `adp install` and `cmd/adp-bundle`, which checks the source.
- `install.sh`: the install script, a file of each release. `adp` embeds it, and `adp install` writes it to a repository's `.adp/install.sh`.
- `setup/action.yml`: the setup action, which installs `adp` in GitHub Actions.
- `examples/`: files for a reader to copy. `docs/install.md` has its own copies of them, so change both together. Read [examples/AGENTS.md](examples/AGENTS.md) before changing one.
- `internal/`: `cli` (commands and output), `rules` (kinds, statuses, findings) and `plan` (write plans) are pure functions of `model.Facts`. `github` and `gitsnap` read those facts, and `github`'s Writer makes the only writes. `grammar` parses ADP's formats.
- `benchmarks/<name>/`: benchmarks, run by hand and never shipped or run in a test tier.

## Build, test, install

```bash
go vet ./... && go test ./...                        # offline; adp-test.yml also vets with -tags contract and -tags live
shellcheck install.sh .github/scripts/*.sh           # adp-test.yml runs this too
# adp-lint.yml runs this; it also runs shellcheck on the workflows' scripts
actionlint .github/workflows/*.yml examples/ci/*/*.yml cmd/adp-remote/adp-runner.yml internal/remote/assets/.github/workflows/*.yml
```

- **This repository uses ADP from a release, like any other** (#3's spec §2.7). `adp install` of that release wrote the skills in `.agents/skills/adp-*/`, their links in `.claude/skills/`, and `.adp/install.sh`, and the root `mise.toml` pins the same version of `adp`. Never build `adp` onto PATH, and never edit the installed skills or script: `adp-check` fails the PR. Edit `skills/`, `references/` and the root `install.sh`; the change reaches the installed copies with the next release's upgrade PR (`docs/install.md`, Upgrading).
- **To try an unreleased skill,** run the remote tier on the PR, or install a local build into a scratch repository that has no installed skills, never this one or a clone of it: `go run -buildvcs=true ./cmd/adp install --claude <dir>`, with an `adp` built from the same commit on PATH only in that repository's shell.
- A build that isn't from a release tag carries the version `0.0.0-dev+<commit>`, with `.dirty` when the tree has uncommitted changes, and needs `-buildvcs=true` under `go run`. Each skill's `--skill-version` must equal `adp`'s exactly, so build both from the same commit.
- **Before using a new tool here,** pin it in the root `mise.toml`, or say there why it isn't pinned, as its comment describes. `mise install` installs the pinned tools.
- `goreleaser release --snapshot --clean` builds a test build's archives into `dist/`, which is gitignored.
- **After changing a dependency or a release platform,** run `go run ./cmd/adp-notices` and commit `THIRD_PARTY_NOTICES`, the license notices each release archive holds. A test fails when it's out of date.
- `.github/scripts/test-shell-setup.sh <nix|devbox>` tests the Nix or devbox example on a machine that has the tool, as `adp-shells.yml` does. That workflow isn't a required check.
- **The remote tier's suites run only in a remote run,** which `cmd/adp-remote` makes in a throwaway repository: `-tags contract` (`internal/contract`), the GitHub contract suite, and `-tags live` (`internal/live`), the live tests. `cmd/adp-remote/README.md` has the setup and the on-demand commands.
- **The agent updates the runner repository itself,** with no PR, after saying what will change and when. Before changing `adp-runner.yml` or the runner's variables, read [One-time setup](cmd/adp-remote/README.md#one-time-setup), step 2.

## Cutting a release

A maintainer cuts a release by pushing a release tag. Merging a PR cuts nothing. Before tagging a release, choosing its version or fixing a failed release gate, read [RELEASING.md](RELEASING.md).

**Release file names and the archive layout are a promise** to adopters, whose copies of `install.sh` depend on them. Before changing one, read it there too.

## ADP is built with ADP

- Work goes through the adp-* skills: spec, design, tickets, implement, closeout. Open a PR that no `adp-*` skill opens with `/adp-pr`. After any `gh pr edit` on an ADP PR, check it again, following [Check the PR](references/pull-requests.md#5-check-the-pr).

## Conventions for changing ADP

- **Each rule lives in one place.** Other places point to a rule rather than restating it. Before editing `devdocs/adp.md`, a skill or a reference, grep for every place that states the rule or relies on its meaning, and say what each place becomes. A line can change meaning without its wording changing.
- **Normal case exact, everything else to a human.** Specify the normal shapes exactly. Anything else is "needs attention", with a hint. Don't add rules for individual edge cases or new machinery when a hint will do.
- **A review acts only on what matters.** When reviewing ADP's documents, skills or references, act only on findings that would make a skill take a wrong action or get stuck, and on true contradictions between rules. Note or drop wording nits, and never start another review pass for them.
- **Cite another file's step or section by a heading link,** such as [Check the PR](references/pull-requests.md#5-check-the-pr), never by its number in prose. Within one file, numbers are fine. Where callers would cite a range of steps or splice a step of their own into a shared procedure, the shared file says what each caller follows instead, as `references/adr.md`'s table does. `adp-bundle` fails on a link or fragment that doesn't resolve, on a prose citation, and on a code the CLI doesn't give.
- **What a release shows stands on its own.** The CLI's messages, hints, help and JSON field descriptions, `install.sh`, `setup/action.yml` and the skills with their references never cite ADP's own documents, specs, designs, ADRs, issues or sections, since an adopter doesn't have them. A message says what to do itself, with the exact command where there is one. The test `TestM2NoCitations` fails on such a citation, except a section named only by its title, such as "(Status)", which review looks for.
- **Until ADP v1, mechanics go in the CLI's code and specs,** not `devdocs/adp.md`.
- **Lint Markdown.** After adding or editing Markdown files, run `markdownlint-cli2 --fix <files>` from the repository root, which uses the repository's config and corrects what it can, and fix what it still reports. `adp-lint.yml` lints every Markdown file on a PR that changes one.
- **Before changing an adp-\* skill's `description`, or adding a skill,** read [Changing a skill's description](benchmarks/routing/README.md#changing-a-skills-description). It says what a description holds, and when to run the routing benchmark. Ask the developer before running it, since a run uses a lot of their usage limits.
- **Tests.** The contract suite covers GitHub's own behavior only, not ADP commands. By v1 every test is automated, so name any by-hand step as a gap and say why. The long-term strategy is #51.
