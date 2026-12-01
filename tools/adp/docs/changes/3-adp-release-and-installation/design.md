# Design: ADP release and installation

Change ticket: #3. This design covers *how* the change delivers `spec.md`. Terms are defined in `tools/adp/docs/glossary.md`. It answers the questions the spec leaves to the design, in its Open questions and Left to `design.md`.

## Design

### Versions

- **`tools/adp/VERSION` goes.** `version.go` holds an unexported `version` string, which a release build sets with `-ldflags "-X adp.version=<v>"`. `adp.Version()` returns it when it's set.
- **Any other build derives its version from git,** from the commit Go records at build time (`runtime/debug.ReadBuildInfo`, `vcs.revision` and `vcs.modified`): `0.0.0-dev+<the commit's first 12 hex digits>`, with `.dirty` appended when the tree had uncommitted changes, or `0.0.0-dev` when the build has no git information, as in `go test`. No release tag can produce it (Releases, below). GoReleaser's `--snapshot` leaves the flag empty, so a PR's test build and a local `go build` follow the same rule.
- **`0.0.0-dev` sorts below every release.** `adp install` of a test build into a repository whose skills came from a release is refused as a downgrade, so an unreleased skill is tried in a fresh directory, as `tools/adp/CLAUDE.md` will say.
- **A small `internal/semver` package** parses a version and compares two by semantic-version precedence, prereleases included. Build metadata, such as `+<commit>`, is ignored, as semantic versioning says. `adp install` uses it, and its table test holds row V3.
- **The skills' `{{adp-version}}`** is stamped with `adp.Version()`, as now, so the binary and the skills it installs carry one version, and `--skill-version` still compares the two strings exactly.

### The bundle and `adp install`

- **The binary carries the skills' source,** which it already embeds (`adp.Source`: `skills/`, `references/` and `docs/glossary.md`). The build in `cmd/adp-bundle` (assemble, validate and stamp) moves to a new `internal/bundle` package, which gives a version's skills as files in memory, by path, each skill's `SKILL.md` and its copies of the shared references (ADR `32-copy-references-into-each-skill`). `adp install` and `adp check` both use it, so what one writes and what the other expects can't drift.
- **`cmd/adp-bundle` stays** as the source's checker and a builder into a given directory, on top of `internal/bundle`: its checks of links, citations and codes are unchanged, and read only `adp.Source`.
- **`adp install [<dir>] [--claude]`** writes into `<dir>`, or the current directory, and needs no clone, network or GitHub. With `--json` it prints the envelope, with the version, the skills written and removed, and whether links were written, described in a new `internal/reference/install.yaml`. In order:
    1. It reads the installed version: `metadata.adp-version` in each `.agents/skills/adp-*/SKILL.md`. If any that parses is greater than its own, it refuses, writes nothing, names both versions, and exits 1 with the error code `install-downgrade`. One that doesn't parse doesn't stop it: the install overwrites it.
    2. It writes links when `--claude` is given, or when `.claude/skills/` already has an `adp-*` entry (spec §2.3, Links on a later install).
    3. It writes each skill as `adp-bundle` does now: to a temporary directory inside `.agents/skills/`, renamed into place. It removes each `adp-*` directory the version doesn't have.
    4. With links, it makes each `.claude/skills/adp-<name>` a relative symbolic link, `../../.agents/skills/adp-<name>`, replacing any `adp-*` entry there, and removes the `adp-*` entries for skills the version doesn't have. Entries not named `adp-*` are never touched.
- **No harness-specific frontmatter** and no manifest are written (spec §2.4, §2.10).

### `adp check` and the installed skills

- **Every PR is checked,** whatever it changes, since moving the pin alone changes what the skills must be. The check reads two directories at the PR's head, never the whole tree, so a monorepo whose tree GitHub truncates is still checked: `.agents/skills/` and `.claude/skills/`, each with the trees API (resolving the directory's tree, then listing it recursively), giving each entry's path, mode and blob hash.
- **It compares hashes, not contents.** For each file of each skill `internal/bundle` gives at `adp.Version()`, it computes git's blob hash and compares it with the head's. A link is a tree entry of mode `120000` whose blob is its target, so its hash is compared with the hash of `../../.agents/skills/adp-<name>`. Only when a skill differs does it read that skill's `SKILL.md` at the head, through the existing `HeadContents`, to name the installed version.
- **The failures,** each a new code with its hint in `internal/rules` and the reference document:
    - `skills-not-installed`: `.agents/skills/` has no `adp-*` directory. The hint says to run `adp install` and commit the result. A repository that runs `adp check` has adopted ADP, so this is a failure, not a pass.
    - `skills-version`: an installed skill's `metadata.adp-version` isn't the running version. The message names both, and the hint says to run `adp install` from the pinned version, or to fix the pin. A version difference is reported once, not as every stamped file.
    - `skills-differ`: at the running version, a skill is missing or extra, or one of its files is edited, missing or extra, named by skill and file. The hint says to run `adp install` again.
    - Links are inferred from presence: when `.claude/skills/` has any `adp-*` entry, each skill must have exactly its link, and an `adp-*` entry that isn't one, or names no skill, is `skills-differ`. With no `adp-*` entry there, links aren't expected.
- **Bootstrapping this repository:** `adp-check.yml` builds `adp` from the default branch until S7, and this repository has no installed skills until then, so every PR here fails `skills-not-installed` from S4's merge until S7's. That's expected, and shows the check working. Merge S4 last before S7 to keep the window short.

### Releases

- **`tools/adp/.goreleaser.yaml`** builds `./cmd/adp` for `linux` and `darwin`, `amd64` and `arm64`, with `CGO_ENABLED=0` and the version flag set only when it isn't a snapshot, into `adp_<version>_<os>_<arch>.tar.gz` archives and a checksums file. The release is a draft, `prerelease: auto` marks a tag with a suffix, and its notes are the annotated tag's message, so a Y bump's notes on what changed are written when the maintainer tags. It names no repository: GoReleaser publishes to the repository it runs in. `tools/adp/dist/` is ignored by a `tools/adp/.gitignore`.
- **A root `mise.toml` pins GoReleaser,** for the workflows and maintainers, from S3, and `adp` too from S7 (spec §2.7). It's this repository's configuration, not ADP's. Workflows set it up with `mise-action`.
- **The release workflow,** `.github/workflows/adp-release.yml`, runs on a pushed tag `v*`:
    1. It refuses a tag that doesn't match `^v[0-9]+\.[0-9]+\.[0-9]+(-rc\.[1-9][0-9]*)?$`, before building anything.
    2. It runs the local tier on the tagged commit, by calling `adp-test.yml`, which gains a `workflow_call` trigger, so the local tier has one definition.
    3. It builds the draft with `goreleaser release --clean`, from the tagged source and never with the pinned `adp`, and uploads GoReleaser's `dist/` as the run's Actions artifact `adp-dist`, kept for a day.
    4. It starts a remote run of the live suite on the tagged commit, from the build in its own run, with the check named `adp-release-live`, by calling `adp-remote.yml`'s dispatch, which gains a `workflow_call` trigger. Then it ends (ADR `3-gate-checks-publish-the-release`).
    5. If a step fails after the draft exists, a final job deletes the draft.
- **`adp-remote.yml` publishes or deletes the draft,** in a job started by `check_run: completed` for a check named `adp-release-*`. When `adp-release-live` on the commit has completed, it publishes each draft whose tag points at that commit if it passed, and deletes it otherwise. It never deletes or moves a tag.
- **Until #204, the gate runs the live suite only** (spec §2.2). The release gate first ran both suites, with a second check, `adp-release-contract`, and published only when both passed, as ADR `3-gate-checks-publish-the-release` records. The contract suite failed `v0.1.0-rc.1`'s gate twice on GitHub's write limits, not on anything a release changes, so it was dropped from the gate. The ADR's mechanism is unchanged: the release workflow dispatches and ends, and the release check's completion publishes or deletes the draft. #204 decides which suites gate a release, and supersedes the ADR if it changes.
- **A failed tag:** the workflow deletes only the draft. A version whose release was never published may be re-tagged on the fixed commit, or the maintainer tags the next version; `install.md` says so.
- **Merging a PR cuts nothing:** only a tag push starts `adp-release.yml`.

### The remote tier installs the build

- **The build comes from the home repository as a workflow artifact** (ADR `3-remote-tier-gets-builds-as-workflow-artifacts`). `adp-remote.yml`'s dispatch, for every run but the sweep, first builds the commit under test with `goreleaser release --snapshot --clean`, giving a test build with a derived version, uploads `dist/` as `adp-dist`, and passes its run's id to the runner. A release passes its own run's id instead, so the gate installs the draft's own files.
- **`adp-runner.yml` gains the input `build_run`,** and mints its home-repository token with Actions: read beside Contents: read. The dispatch App already has both. `cmd/adp-remote/README.md`'s one-time setup says to copy the runner workflow again.
- **`adp-remote run`'s step 5 changes:** in place of `go build`, it downloads `adp-dist` from the home repository's run `build_run`, checks the archive for the runner's platform against the checksums file, and unpacks `adp`. It finds the archive by its name, `adp_<version>_<os>_<arch>.tar.gz`, and reads the checksums file in `sha256sum`'s format, never a release tool's own metadata, so the release tool can change without changing the tier. It then runs `adp install --claude` into the throwaway repository's first commit, with the issue templates and stub workflow, so every run's repository has its skills at the build's version. `Push` learns to commit symbolic links. A missing or expired artifact, or a checksum that doesn't match, is an infrastructure failure. The suites get the unpacked `adp` as `ADP_BIN`, as now.
- **The live tests gain one,** that `adp check` passes the fixture PR with no skills failure, so each run shows the installed skills are what that `adp` expects.
- **The contract suite gains one,** in the existing PR-head tests, that GitHub's tree entries give a file's blob hash as git computes it, and a symbolic link as mode `120000` whose blob is its target: the behavior `adp check` relies on.

### Harnesses

How harnesses load the installed skills is a gap, named here and in `install.md`, and checked by hand in S7: a Claude Code session in this repository lists each `adp-*` skill once, loaded through its link, and a Codex session, which reads `.agents/skills/`, lists each once. The result goes in S7's PR. It isn't automated because that would mean running a harness in the remote tier, with a model API key and a cost per run, to test harness behavior rather than ADP's: what ADP writes is tested by rows I2 and I7.

### Owner documentation and this repository

- **`tools/adp/docs/install.md`** is the repository owner's documentation (spec §2.6): the release assets and their names; supplying the pinned `adp` to developers, agents and CI by any tool, with the one line about agents' non-interactive shells, and the token for a private home repository; adopting with `adp install` and `--claude`; upgrading in one PR, and the refused downgrade; the CI requirement of spec §2.5 with an example workflow, labeled as an example, that marks where the repository's own toolchain setup goes; re-tagging an unpublished version; and the harness gap. `docs/adp.md`'s setup checklist already points to the owner documentation, and S6 makes that point to `install.md`.
- **S7 makes this repository a consumer** as spec §2.7 says. `tools/adp/CLAUDE.md` loses `go install ./cmd/adp` and the `adp-bundle` install line, and says to try an unreleased skill in the remote tier, or with `go run ./cmd/adp install --claude <a scratch checkout>`. The `.gitignore` line goes, the root `.markdownlint-cli2` configuration ignores `.agents/skills/`, and `adp-check.yml` runs the `adp` that `mise.toml` pins, set up by `mise-action` with a token that can read the release.

## Test seams

- **The local tier, through the CLI's existing command tests** with a fake source: `adp install` against a temporary directory (rows I1–I7, V1), and `adp check` against fake head trees and contents (K1–K3, and the new failures). `internal/semver`'s table test (V3), and `version.go`'s derivation from given build information (V2). Every test is named by its row id.
- **The remote tier, through the existing live suite and contract suite,** on a throwaway repository set up with `adp install` from the build under test (R3, and `adp check` on installed skills).
- **Run rows,** seen once: R3 on S3's PR, R2 and V5 in S5, R1 and R4 with `v0.1.0-rc.1` in S7, H2 on S7's PR. K4 is seen at this repository's first upgrade after this change, to the next release.

## Slices

### S1: Versions come from release tags

- **Delivers:** `adp`'s version comes from a release build's flag or is derived from git; `tools/adp/VERSION` is gone; `internal/semver` compares versions; `tools/adp/.goreleaser.yaml` builds the four archives and checksums file with `--snapshot`. The skills are stamped with the derived version, so this repository's HEAD build keeps working until S7. `internal/semver` is what S2's downgrade check and S4 need.
- **Acceptance:** rows V2, V3 and V4; V1's `adp --version` and `--json` with a version set by the flag; `goreleaser release --snapshot --clean` in `tools/adp` gives four archives whose `adp --version` is a `0.0.0-dev+` version.
- **Blocked by:** none

### S2: adp install writes a release's skills into a repository

- **Delivers:** `internal/bundle`, used by `cmd/adp-bundle` and `adp install`; `adp install [<dir>] [--claude]` with its downgrade refusal, its links on a later install, `--json` and its reference. `internal/bundle`'s files by path are what S4's check compares, so its interface is reviewed against S4's needs here.
- **Acceptance:** rows I1–I7, and V1's installed skills.
- **Blocked by:** S1

### S3: The remote tier installs the test build it tests

- **Delivers:** a root `mise.toml` pinning GoReleaser; `adp-remote.yml` builds the commit under test and passes the build's run; the runner workflow's `build_run` input and token; `adp-remote run` downloads, verifies and installs the build, and pushes the skills and links in the throwaway repository's first commit; the README's setup.
- **Acceptance:** row R3, on this slice's PR: its remote run installs the test build, the throwaway repository's first commit has the skills and links, and the live and contract suites pass.
- **Blocked by:** S2

### S4: adp check holds a repository to its installed skills

- **Delivers:** `adp check`'s reading of `.agents/skills/` and `.claude/skills/` at the PR's head, the hash comparison, and `skills-not-installed`, `skills-version` and `skills-differ` with their hints and reference; the contract test of tree entries' hashes and links; the live test that `adp check` passes on installed skills. From its merge, this repository's PRs fail `skills-not-installed` until S7, so merge it last before S7.
- **Acceptance:** rows K1–K3, and tests of no skills and of links missing, extra and wrong; the new contract and live tests pass in this slice's remote run.
- **Blocked by:** S2, S3

### S5: Releases are cut from tags through the gate

- **Delivers:** `adp-release.yml`; `adp-test.yml` and `adp-remote.yml`'s dispatch callable from it; the `adp-release-*` checks and the job in `adp-remote.yml` that publishes or deletes the draft; release notes from the tag's message.
- **Acceptance:** row R2, shown with a tag whose remote run is made to fail: no release is published and the draft is deleted, and the tag is then deleted, never having been published; V5 on this slice's own merge; a tag that doesn't match the pattern builds nothing.
- **Blocked by:** S3

### S6: Repository owners can adopt and upgrade ADP

- **Delivers:** `tools/adp/docs/install.md`, with the example workflow, the re-tag rule and the harness gap; `docs/adp.md`'s setup checklist pointing to it.
- **Acceptance:** acceptance criterion 5's documentation part: everything spec §2.6 lists is in `install.md`, and its example workflow runs `adp check` under the check name `adp-check` with the permissions it needs.
- **Blocked by:** S2, S4

### S7: This repository installs v0.1.0-rc.1

- **Delivers:** the gate on the live suite only, until #204 (Releases); `v0.1.0-rc.1` tagged and published through the gate; this repository installs it with `--claude` and commits the skills, pins `adp` in `mise.toml`, runs the pinned `adp` in `adp-check.yml`, and drops the `.gitignore` line and `tools/adp/CLAUDE.md`'s HEAD build; Markdown linting skips `.agents/skills/`; the by-hand harness check, recorded in the PR.
- **Acceptance:** rows R1 and R4 on the release, H1–H4, and H2 on this slice's own PR; acceptance criteria 3 and 4.
- **Blocked by:** S4, S5, S6
