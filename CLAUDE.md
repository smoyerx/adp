# Agentic Development Protocol

This repository develops the Agentic Development Protocol (ADP), a workflow in which agents do development work through GitHub issues and PRs, and humans approve each step. ADP is a set of Agent Skills, named `adp-*`, and the `adp` CLI they run. This repository uses ADP for its own work.

In ADP's terms, `docs/adp.md` is this repository's founding document.

## Prior art

`.prior-art/` is gitignored. It may hold local clones of other Spec-Driven Development (SDD) toolkits, such as Spec Kit and OpenSpec, kept for reference while developing ADP. Not every developer has them, so committed documents never cite a path in it: cite an outside source by its URL at a commit instead.

## Conventions in this repository

These are this repository's conventions, not ADP's: ADP doesn't ship them to the repositories that use it.

- Commit titles say what the commit changes, in 50 characters or fewer, with no trailing period and no Conventional Commits prefix. Keep process context, such as review passes, in the body.
- Refer to work by its issue number and title, such as "#3, ADP release and installation", not by informal labels.

## Where things are

- `docs/adp.md`: ADP's founding document, with its principles and current rules. `docs/glossary.md` defines its terms, in two sections: ADP's vocabulary, which ships, and the terms for developing ADP only. `docs/install.md` is the repository owner's documentation: getting `adp`, adopting, upgrading and CI.
- `docs/adr/`: accepted decisions. `docs/changes/<n>-<slug>/`: each change's `spec.md` and `design.md`, which are snapshots taken when they merged, not living documents.
- `skills/<name>/SKILL.md` and `references/`: the source for the skills. `adp-bundle` copies the shared `references/`, and ADP's vocabulary from the glossary, into each skill (ADR `209-copy-references-and-vocabulary-into-each-skill`).
- `internal/reference/`: the JSON reference document, the CLI's JSON contract with the skills. Its YAML describes each field of the `--json` output, and the CLI embeds it to print each document's reference section. Read it when writing or changing a skill.
- `cmd/adp`: the CLI. `internal/bundle` builds a version's skills in memory and installs them with the install script, for `adp install` and `cmd/adp-bundle`, which checks the source and builds the skills into a directory.
- `install.sh`: the install script. Each release includes it as a file of its own, and `adp` embeds it, for `adp install` to write to a repository's `.adp/install.sh`.
- `setup/action.yml`: the setup action, which installs `adp` in GitHub Actions with the `install.sh` of its own commit.
- `examples/<group>/<tool>/`: files for a reader to copy, grouped by what they show. `examples/setup/` has ways a repository gets `adp`, and `examples/ci/` has the `adp-check` workflows. Each example stands alone and cites no documentation, and its tests live elsewhere. `docs/install.md` has its own copy of each hook in `examples/setup/` and each workflow in `examples/ci/`, so change both together. A test compares the workflows' triggers and job condition with the contract suite's stub `adp-check`, and never reads the documentation. The example `examples/setup/mise/` has no test, since this repository pins `adp` the same way, and its version doesn't follow ADP's releases: it shows how to pin `adp`, whichever release it names.
- `internal/`: `cli` (commands and output), `rules` (kinds, statuses, findings) and `plan` (write plans) are pure functions of `model.Facts`. `github` and `gitsnap` read those facts, and `github`'s Writer makes the only writes. `grammar` parses ADP's formats.
- `benchmarks/<name>/`: benchmarks, run by hand and never shipped or run in a test tier. `benchmarks/routing/README.md` runs the routing benchmark.

## Build, test, install

```bash
go vet ./... && go test ./...                        # offline; what adp-test.yml runs
shellcheck install.sh .github/scripts/*.sh           # adp-test.yml runs this too
# adp-lint.yml runs this; it also runs shellcheck on the workflows' scripts
actionlint .github/workflows/*.yml examples/ci/*/*.yml cmd/adp-remote/adp-runner.yml internal/remote/assets/.github/workflows/*.yml
```

- **This repository uses ADP from a release, like any other** (#3's spec §2.7). The skills in the root `.agents/skills/adp-*/`, with their links in `.claude/skills/`, and `.adp/install.sh` are what `adp install` of that release wrote, and the `adp` on PATH is the version the root `mise.toml` pins. Never build `adp` onto PATH, and never edit the installed skills or script: `adp-check` fails a PR whose copies differ from the release's. Edit `skills/`, `references/` and the root `install.sh`; the change reaches the installed copies with the next release, as an upgrade PR (`docs/install.md`, Upgrading).
- **To try an unreleased skill,** run the remote tier on the PR, which installs its test build in a throwaway repository, or install a local build into a scratch repository that has no installed skills, never this one: `go run -buildvcs=true ./cmd/adp install --claude <dir>`, with an `adp` built from the same commit on PATH only in that repository's shell. A local build's version sorts below every release, so `adp install` refuses it wherever a release's skills are installed, including a clone of this repository.
- A build that isn't from a release tag carries a version derived from git, `0.0.0-dev+<commit>`, with `.dirty` when the tree has uncommitted changes. Each skill's `--skill-version` must equal `adp`'s exactly, so build both from the same commit. `go run` records no git information without `-buildvcs=true`.
- **Before using a new tool here,** pin it in the root `mise.toml`, or say there why it isn't pinned, as its comment describes. `mise install` installs the pinned tools.
- `goreleaser release --snapshot --clean` builds a test build's archives into `dist/`, which is gitignored.
- **After changing a dependency or a release platform,** run `go run ./cmd/adp-notices` and commit `THIRD_PARTY_NOTICES`, the license notices each release archive holds. A test fails when it's out of date.
- `adp-setup.yml` tests the setup action on every PR: it runs the PR's own `setup/action.yml` and `install.sh` against the published release that the committed skills name.
- `adp-shells.yml` tests the Nix and devbox examples, on PRs that change what it tests, and weekly with the latest of each tool. It isn't a required check. `.github/scripts/test-shell-setup.sh <nix|devbox>` runs the same test on a machine that has the tool.
- The remote tier's suites run only in a remote run, which `cmd/adp-remote` makes in a throwaway repository, started from `adp-remote.yml`: `-tags contract` (`internal/contract`), the GitHub contract suite, and `-tags live` (`internal/live`), the live tests, read-only against the run's fixtures. Each has a README, and `cmd/adp-remote/README.md` has the one-time setup and the on-demand commands.
- **The agent updates the runner repository itself,** when a change needs its `adp-runner.yml` or its variables changed, after saying what will change and when. It pushes the workflow straight to the runner's default branch with git, with no PR, since a `gh` token without the `workflow` scope can't write workflow files, and sets variables with `gh variable`. When to copy it is in the README's [One-time setup](cmd/adp-remote/README.md#one-time-setup), step 2.

## Cutting a release

A maintainer cuts a release by pushing a release tag, `vX.Y.Z` or `vX.Y.Z-rc.N`, choosing its version by the rules below. Merging a PR cuts nothing.

```bash
git tag -a v0.1.0-rc.1 -m "<release notes>" <commit on the default branch>
git push origin v0.1.0-rc.1
```

- **The version says what an upgrade costs a repository.** The maintainer who tags the release chooses it, and nothing computes it. While the major version is 0:
    - **Y goes up** when the new version reads some existing artifact or GitHub state differently from the version before it, such as a changed format or rule that can give in-flight work a finding.
    - **Z goes up** for everything else, such as fixes, guidance and wording in the skills, and new commands.
    - **N counts from 1** for each target version, and goes up with each prerelease of it.
- **The tag is annotated,** and its message is the release's notes. For a Y bump, they say what changed and what a repository does about it.
- **A published release can't change.** Releases are immutable, so neither its files nor its tag can be replaced: a fault is corrected by the next release.
- **Release file names and the archive layout are a promise:** `adp_<version>_<os>_<arch>.tar.gz` with `adp` at its top level, `checksums.txt`, `install.sh`, and the tag `v<version>`. Copies of `install.sh` in other repositories depend on them. If one has to change, the release notes say what adopters update first.
- **A fork changes the `REPOSITORY` line in `install.sh`** to its own `owner/name` before its first release. `adp-release.yml` builds nothing while the line names another repository.
- **Run any deferred routing benchmark first.** If a PR merged since the last release deferred the routing benchmark, run it before tagging, with `--before <last release tag>`. One run covers every deferred PR. Judge it as [Reading the output](benchmarks/routing/README.md#reading-the-output) says.
- **After about two months without commits, renew the contract result first.** GitHub turns off a public repository's scheduled workflows after 60 days without activity, which stops the weekly contract run, and the gate accepts the latest contract result however old it is. Run `gh workflow enable adp-remote.yml`, then run the contract suite on the default branch's head, as [Running on demand](cmd/adp-remote/README.md#running-on-demand) says, and tag once it passes.
- **`adp-release.yml` runs the gate:** the check `adp-release-contract`, which passes only if the contract suite's latest result on the default branch passed and no "Scheduled contract run failed" issue is open; then the local tier on the tagged commit, a draft built by GoReleaser, and the remote tier's live suite on the draft's archives, as the check `adp-release-live`. When both checks pass, `adp-remote.yml` publishes the draft, as a prerelease for a tag with a suffix. `cmd/adp-remote/README.md` has the details.
- **A failed gate deletes any draft and leaves the tag.** The version was never published, so tag it again on the fixed commit, after deleting the old tag (`git push origin :refs/tags/<tag>`, and `git tag -d <tag>`), or tag the next version.

## ADP is built with ADP

- Work goes through the adp-* skills: spec, design, tickets, implement, closeout. Open a PR that no `adp-*` skill opens with `/adp-pr`. After any `gh pr edit` on an ADP PR, check it again, following [Check the PR](references/pull-requests.md#5-check-the-pr).

## Conventions for changing ADP

- **Each rule lives in one place.** Other places point to a rule rather than restating it. Before editing `docs/adp.md`, a skill or a reference, grep for every place that states the rule or relies on its meaning, and say what each place becomes. A line can change meaning without its wording changing.
- **Normal case exact, everything else to a human.** Specify the normal shapes exactly. Anything else is "needs attention", with a hint. Don't add rules for individual edge cases or new machinery when a hint will do.
- **A review acts only on what matters.** When reviewing ADP's documents, skills or references, act only on findings that would make a skill take a wrong action or get stuck, and on true contradictions between rules. Note or drop wording nits, and never start another review pass for them.
- **Cite another file's step or section by a heading link,** such as [Check the PR](references/pull-requests.md#5-check-the-pr), never by its number in prose. Within one file, numbers are fine. Where callers would cite a range of steps or splice a step of their own into a shared procedure, the shared file says what each caller follows instead, as `references/adr.md`'s table does. `adp-bundle` fails on a link or fragment that doesn't resolve, on a prose citation, and on a code the CLI doesn't give.
- **What a release shows stands on its own.** The CLI's messages, hints, help and JSON field descriptions, `install.sh`, `setup/action.yml` and the skills with their references never cite ADP's own documents, specs, designs, ADRs, issues or sections, since an adopter doesn't have them. A message says what to do itself, with the exact command where there is one. The test `TestM2NoCitations` fails on such a citation, except a section named only by its title, such as "(Status)", which review looks for.
- **Until ADP v1, mechanics go in the CLI's code and specs,** not `docs/adp.md`.
- **Lint Markdown.** After adding or editing Markdown files, run `markdownlint-cli2 --fix <files>` from the repository root, which uses the repository's config and corrects what it can, and fix what it still reports. `adp-lint.yml` lints every Markdown file on a PR that changes one.
- **What a description holds.** An adp-\* skill's `description` is the text an agent picks the skill by, so it says three things, in this order: what the skill produces, in one clause, keeping only details that help pick it, such as "read-only" or "one confirmation"; when to use it, in the verbs and situations people use, casual as well as formal, and that it applies even when `gh` alone looks simpler, where that's a likely misroute; and its boundary lines. It leaves out how the skill checks its input and which `adp` commands it runs. It quotes no example request, which could fit it to the routing benchmark's prompts. Its length is a side effect, within the 1,024 characters `adp-bundle` allows. The shape is from [skill-creator's description guidance](https://github.com/anthropics/skills/blob/b0cbd3df1533b396d281a6886d5132f623393a9c/skills/skill-creator/SKILL.md).
- **Routing benchmark when a description changes.** When a PR changes the `description` of an adp-\* skill, or adds an adp-\* skill, the routing benchmark should run with Claude Code, as `benchmarks/routing/README.md` says, and the PR's body gives its output. A run uses a lot of the developer's usage limits ([Running a comparison](benchmarks/routing/README.md#running-a-comparison) gives its number of runs), so ask the developer before running it. They may defer it, such as when another planned change will run it soon, or when they use another harness. The PR's body then says it was deferred and why. A deferred benchmark runs before the next release, as [Cutting a release](#cutting-a-release) says.
- **Tests.** The contract suite covers GitHub's own behavior only, not ADP commands. By v1 every test is automated, so name any by-hand step as a gap and say why. The long-term strategy is #51.
