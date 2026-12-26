# Spec: ADP release and installation

Change ticket: #3. This spec covers *what* the change delivers. How it's built is in `design.md`. It builds on the specs of changes #32 and #51, `tools/adp/docs/changes/32-adp-skill-bundle-and-ticket-handling-skills/spec.md` and `tools/adp/docs/changes/51-separate-adp-s-tests-into-local-and-remote-tiers/spec.md`, here called *#32's spec* and *#51's spec*. Terms are defined in `tools/adp/docs/glossary.md`. The decisions it starts from are in #3's comments, here called:

- *the install decisions*: 2026-11-22, on bundling and installation (<https://github.com/smoyerx/adp/issues/3#issuecomment-7087354808>);
- *the self-install item*: 2026-11-23, this repository installs ADP from the first release (<https://github.com/smoyerx/adp/issues/3#issuecomment-7110808544>);
- *the working method*: 2026-11-30, how ADP is developed with ADP once it installs from a release, and the tooling for this repository (<https://github.com/smoyerx/adp/issues/3#issuecomment-7285453990>).

## 1. Intent

### Problem

ADP has no releases. The `adp` CLI is built from source, and its version is the one value in `tools/adp/VERSION`, which the CLI and the bundle share. The skills are built from HEAD into the gitignored `.claude/skills/adp-*/` of whichever clone runs `adp-bundle`. So:

- **No repository but this one can use ADP.** There is nothing to download, and no command that installs the skills into a repository.
- **This repository has no single ADP version.** Each developer's skills are whatever HEAD was at their last rebuild. `adp-check` builds `adp` from the default branch, so local skills match CI's checker only right after a rebuild.
- **A change can alter its own rules partway.** Slice 1 of a change can change the rules that slices 2 and 3 run under.
- **Nothing ties committed skills to a version,** so a repository can't tell which ADP it runs, and CI can't catch a binary and skills that disagree.

### Proposed outcome

- **ADP is released from a tag.** A tag `vX.Y.Z`, or `vX.Y.Z-rc.N` for a prerelease, builds the `adp` binaries for Linux and macOS, amd64 and arm64. The version comes from the tag, and the binary and its skills carry the same version, so the two can't disagree.
- **A release is gated.** It's built once, as a draft, and published only after the local and remote tiers have tested those exact artifacts, including installing them.
- **`adp install` writes a release's skills into a repository.** The repository commits them, so cloning it is how a developer gets them, and they always match the repository's version. An upgrade is one PR: the reinstalled skills plus the repository's own pin of `adp`.
- **`adp check` holds a repository to its version.** It fails when the committed skills aren't exactly what the running `adp` would install. `adp install` refuses to move a repository to an older version.
- **Repository owners get documentation** of how to adopt and upgrade ADP, and what their CI must do, with an example workflow. ADP installs no workflow and ships no GitHub Action.
- **This repository installs from the first release,** `v0.1.0-rc.1`, like any other, and its HEAD build goes away.

### Affected users and systems

- **Repository owners** who adopt ADP: they supply the matching `adp` binary to developers, agents and CI, by whatever tool suits them, and run `adp install`.
- **Developers and their agents** in a repository that uses ADP, who get the skills by cloning it.
- **ADP's maintainers,** who cut releases, and whose own work runs on the pinned release.
- **The `adp` CLI:** its version, a new `install` command, and `adp check`.
- **The remote tier,** whose runs build release artifacts from the commit under test and install from them (#51's spec §1 Constraints), and which gates each release.
- **This repository:** its workflows, a root `mise.toml`, `.gitignore`, `.agents/skills/` and `.claude/skills/`, and `tools/adp/CLAUDE.md`.
- **`tools/adp/docs/adp.md`,** a founding document, and the glossary.

### Constraints

- **As #51's spec §1 Constraints:** nothing ties ADP to this repository, simplicity first, and every test automated where it reasonably can be.
- **Every repository that uses ADP installs it from a release,** including the one ADP lives in. Nothing runs ADP at HEAD except ADP's own tests (the install decisions, 1).
- **ADP takes no position on how a repository supplies `adp`,** whether mise, devbox, Nix, a dev container or anything else (the install decisions, 3). This repository uses mise, but that is its own configuration, not ADP's.
- **Nothing names a particular repository, organization or GitHub App.** The repository releases are published from, the test organization and App that gate a release, and the repository the self-install item installs into are configuration (#3's comment of 2026-11-23 on configurability).
- **The tiers test the test build, never the installed release.** The local tier and `adp-bundle`'s checks never read `.agents/skills/` or `.claude/skills/` (the working method).
- **This repository is private,** so downloading its release assets, locally and in CI, needs a GitHub token.
- **Releases must stay cheap:** push a tag, the gate runs, the draft is published. ADP's own work runs one release behind its code, and that lag is only tolerable if releasing is easy.

### Open questions

The interview settled these points: the first release is `v0.1.0-rc.1`, and how every later version is chosen (§2.1); releases are cut by a maintainer's tag, not by merging PRs (§2.2); this change writes the repository owner's documentation, and #68's setup checklist points to it (§2.6); committed skills must match the running `adp` exactly, with no install manifest (§2.4); this change is done once `v0.1.0-rc.1` is installed here, and the stable `v0.1.0` is tracked on #71 (§4); and a PR's `adp-check` runs the `adp` that the PR itself pins (§2.5). Left to the design are the following:

- **What `adp check` does in a repository with no committed ADP skills,** or with the `.claude/skills/` links missing or pointing elsewhere.
- **How to show that harnesses read the installed skills as intended:** that Claude Code loads skills through the `.claude/skills/` links, and that a harness scanning both `.agents/skills/` and `.claude/skills/` doesn't load a skill twice. By ADP v1 this is automated, or named as a gap.
- **What happens to a tag whose release fails the gate,** given that its draft is deleted (§2.2).

## 2. Specification

### 2.1 Versions and tags

- **A release's version comes from its git tag,** `vX.Y.Z` or `vX.Y.Z-rc.N`, a semantic version. The tag is plain, with no module-path prefix, since nothing outside the repository fetches ADP's Go module.
- **The binary and the skills it installs carry the same version,** taken from the tag, so they can't disagree. `adp --version`, every JSON document's `version` (ADR `103-version-field-fixed-across-versions`), and each installed skill's `metadata.adp-version` and `--skill-version` give it.
- **`tools/adp/VERSION` goes.** A build that isn't from a release tag, such as a PR's test build or a local build, carries a version derived from git that no release can have, so a skill installed from a release never accepts it.
- **Version comparisons use semantic-version precedence, including prereleases,** such as `0.1.0-rc.2 < 0.1.0`.
- **The version says what an upgrade costs a repository, not whether the binary and the skills fit.** They always match exactly (ADR `103-version-field-fixed-across-versions`), so no version range is ever resolved. What an upgrade can break is what earlier versions left in the repository and on GitHub, such as merged specs, designs and ADRs, `ADP-` lines, labels and slice tickets. While the major version is 0:
    - **Y goes up** when the new version reads some existing artifact or GitHub state differently from the version before it, such as a changed format or rule that can give in-flight work a finding. Its release notes say what changed and what a repository does about it.
    - **Z goes up** for everything else, such as fixes, guidance and wording in the skills, and new commands.
    - **N counts from 1** for each target version, `vX.Y.Z-rc.1`, `-rc.2` and so on, and goes up with each prerelease of it.
- **The maintainer who tags a release chooses its version,** by these rules. Nothing computes it.
- **The first release is `v0.1.0-rc.1`.** When ADP reaches 1.0.0 is #71's to decide.

### 2.2 Releases and the release gate

- **A release is cut when a change should be put to use,** typically after a change's closeout, or after a few small ones (the working method). A maintainer cuts it by pushing a release tag. Merging a PR cuts no release, and no prerelease.
- **Pushing a release tag** to the home repository starts the release. It builds, from the tagged source and never with a pinned `adp`, an archive for each of Linux and macOS, on amd64 and arm64, named `adp_<version>_<os>_<arch>.tar.gz`, plus a checksums file, and attaches them to a draft release.
- **The gate tests those exact artifacts.** The local tier runs on the tagged commit. The remote tier runs the live tests and the GitHub contract suite (#51's spec §2.6) in a throwaway repository set up with `adp install` from the draft's artifacts. Until #204, on the remote tests' speed and API use, decides otherwise, the gate runs the live tests only: the contract suite tests GitHub's own behavior, which a release doesn't change, and it failed `v0.1.0-rc.1`'s gate twice on GitHub's write limits. It still runs weekly and on PRs.
- **The draft is published only if both tiers pass.** A failed run's draft is deleted. A tag with a suffix, such as `-rc.1`, is published as a prerelease, which GitHub's "Latest" and dependency-update tools skip by default.
- **A stable release is a new build,** from its own tag, through the gate again, never a prerelease relabeled.
- **A PR's test build is built the same way,** with a derived version (§2.1), and the remote tier installs it with `adp install` as a release run does. A test build never becomes a GitHub release, not even as a draft. It isn't a release candidate: a release candidate is a prerelease (§2.1).

### 2.3 `adp install`

- **`adp install` writes the skills of its own version** into a repository, from the binary itself, with no download and no GitHub access. It runs non-interactively, against the current directory or a directory it's given.
- **Where:** each skill goes to `.agents/skills/adp-<name>/`. With an option, it also writes a symbolic link `.claude/skills/adp-<name>` to each skill's directory in `.agents/skills/`, one link per skill.
- **Links on a later install:** when `.claude/skills/` already has an `adp-*` link, it writes the links without the option, so an upgrade or a reinstall keeps them. The option adds them on any install, including an upgrade or a reinstall of the same version.
- **What it replaces:** it rewrites every `adp-*` directory in `.agents/skills/`, and every `adp-*` link in `.claude/skills/` when it writes links, and removes any `adp-*` skill the new version doesn't have, with its link. It leaves every other skill alone. A local edit to an ADP skill is overwritten; the PR's diff shows it.
- **It refuses to move a repository to an older version.** When the installed skills' version is greater than its own, by §2.1's precedence, it writes nothing, and its message names both versions. Reinstalling the same version is allowed, and restores the release's files.
- **It writes only skills.** No workflow, no PR template, no labels, nothing on GitHub.

### 2.4 The committed skills are the repository's pin

- **The committed skills' version is the repository's ADP version.** Each installed skill carries it, in `metadata.adp-version`.
- **They must be exactly what the running `adp` would install.** `adp check` fails a PR whose committed ADP skills differ in any way from what `adp install` of the running version would write: a different version, an edited, missing or extra file, or a missing or extra skill. Its message says which, naming both versions when they differ.
- **There is no install manifest.** Git and the PR's diff are the record of what changed.

### 2.5 `adp check` in a repository's CI

- **What a repository's CI must do,** which the owner's documentation states (§2.6):
    - run `adp check` on every pull request, under the check name `adp-check`;
    - have `adp` on PATH, at the version the repository pins;
    - give the job the token permissions `adp check` needs.
- **The check runs the `adp` that the PR's head pins.** So an upgrade PR, which changes the pin and reinstalls the skills, passes in one step. A PR can therefore change its own checker. A change to the pin is a review question, like any other change to the repository's tools, and a downgrade by hand shows in the diff.
- **ADP installs no workflow, and ships no GitHub Action,** whose `version:` input would be a second pin beside the repository's own.

### 2.6 Documentation for repository owners

ADP's docs give a repository owner everything needed to adopt and upgrade ADP, in one place that #68's setup checklist points to rather than restates:

- **Getting `adp`:** the release assets and their names, and that supplying the version the repository pins to developers, agents and CI is the owner's job, by any tool. One line states that an agent's non-interactive shell must find the pinned `adp` too, not only the developer's interactive shell. For a private home repository, downloads need a token.
- **Adopting:** run `adp install`, with the `.claude/skills/` option if the repository's harnesses need it, commit the result, and pin `adp`.
- **Upgrading:** one PR, with `adp install` from the new version and the pin bumped. An upgrade to an older version is refused (§2.3).
- **CI:** the requirement in §2.5, and an example workflow, labeled as an example, that marks where the repository's own toolchain setup goes.

### 2.7 This repository installs from the first release

Once `v0.1.0-rc.1` is published, this repository becomes its first consumer, as the self-install item and the working method describe:

- **Skills:** `adp install` for `v0.1.0-rc.1`, with the `.claude/skills/` links, committed. `/.claude/skills/adp-*/` leaves the root `.gitignore`.
- **Pins:** one root `mise.toml` pins `adp`, from the release, and GoReleaser. It belongs to this repository, not to ADP. mise doesn't pin Go, which `tools/adp/go.mod` does, and runs no tasks.
- **CI:** `adp-check.yml` runs the pinned `adp` on PATH (§2.5), set up by mise, rather than building `adp` at the default branch.
- **No HEAD build on PATH.** `tools/adp/CLAUDE.md` loses its HEAD-build and `go install ./cmd/adp` instructions, and says how to try an unreleased skill: in the remote tier, or in a scratch checkout.
- **The tiers keep testing the test build.** The local tier and `adp-bundle`'s checks never read `.agents/skills/` or `.claude/skills/`, and Markdown linting skips `.agents/skills/`.

### 2.8 Configuration

Nothing in ADP's code or docs names this repository, the test organization or the Apps. The release workflow publishes to the repository it runs in, and gates on the remote tier's configuration (#51's spec §2.10). If ADP moves, its new home's owners release from that repository by changing only configuration.

### 2.9 `adp.md` and the glossary

- **`tools/adp/docs/adp.md`** is amended in this spec PR, as a founding document (§3, Founding documents):
    - §7, Packaging: ADP ships as releases of the `adp` CLI, which writes the skills into each repository with `adp install`, in place of "e.g., a Claude Code plugin"; installing no longer depends on the harness, beyond the `.claude/skills/` links.
    - §8, Setup checklist: installing the bundle becomes `adp install` plus the repository's pin, and installing the workflow becomes meeting §2.5's CI requirement, pointing to the owner's documentation.
    - §9: "Releasing and installing per harness" is resolved, and leaves the list.
- **Glossary:** *Release*, *Prerelease*, *Test build*, *Release gate* and *Installed skills* are added, and *Bundle* and *Home repository* amended, in this spec PR.

### 2.10 Out of scope

- **Where ADP lives,** in this repository, the dev monorepo or a tools repository. Releases are published here for now.
- **How a repository keeps developer tools in sync** for its developers, agents and CI, and any dev container (the install decisions, 3).
- **Tagging the stable `v0.1.0`,** an ordinary release once `v0.1.0-rc.1` has carried real work, tracked on #71.
- **#68's setup checklist,** which points to §2.6's documentation, and the other documents #71 lists.
- **Windows binaries,** and package managers such as Homebrew.
- **Signing releases or attesting their provenance,** beyond the checksums file.
- **`disable-model-invocation` or other harness-specific frontmatter.** ADP's skills stay model-invoked.
- **Per-developer, user-level installs** of the skills, plugins and marketplaces.
- **Experiments that need two versions side by side.** A guidance experiment ships both arms in one release (the install decisions, 6).

### 2.11 Left to `design.md`

The questions in §1 Open questions; the derived version's format; how the binary carries its skills; the release workflow, how it starts the remote tier, and how it publishes or deletes the draft; the change to the remote tier's setup; where the owner's documentation lives; the `adp install` option's name and flags; the slices and test seams; and any ADR the design records.

## 3. Scenarios

**Base state:** a git repository with no `.agents/skills/` and no `.claude/skills/`, and `adp` binaries built at the versions each row names.

**How each row is checked:**

- **Test** rows are automated tests named by their ids, in the local tier, against fixtures.
- **Run** rows are checked by a release run or a remote-tier run, once in the PR or release that delivers them.
- **Review** rows are checked by review of the PR that delivers them.

### 3.1 Versions

| Id | Given | Action | Expect | Checked by |
|---|---|---|---|---|
| V1 | `adp` built from tag `v0.1.0-rc.1` | `adp --version`; any command with `--json`; `adp install` | Each gives `0.1.0-rc.1`; every installed skill has `metadata.adp-version` `0.1.0-rc.1` and passes `--skill-version 0.1.0-rc.1` | Test |
| V2 | `adp` built from a commit with no release tag | `adp --version` | A version derived from git, which no release tag can produce | Test |
| V3 | Pairs of versions | Compare them | Semantic-version precedence: `0.1.0-rc.1 < 0.1.0-rc.2 < 0.1.0 < 0.1.1` | Test |
| V4 | The change merged | List `tools/adp/` | No `VERSION` file | Review |
| V5 | A PR merged to the default branch | The merge | No tag, release or draft is created | Run |

### 3.2 `adp install`

| Id | Given | Action | Expect | Checked by |
|---|---|---|---|---|
| I1 | Base | `adp install`, at version X, against the repository's directory from elsewhere, with no network | Every ADP skill at X in `.agents/skills/adp-<name>/`; nothing else written; no prompt | Test |
| I2 | Base; `.claude/skills/` holds a skill `other` | `adp install` at X with the `.claude/skills/` option | One link `.claude/skills/adp-<name>` to each skill's directory in `.agents/skills/`; `other` untouched | Test |
| I3 | Skills at X installed; `.agents/skills/` also holds a skill `other`; X has a skill Y lacks | `adp install` at Y > X | Every ADP skill at Y; the skill Y lacks removed, with its link if any; `other` untouched | Test |
| I4 | Skills at `0.2.0` installed | `adp install` at `0.1.0` | Refused; nothing written; the message names both versions | Test |
| I5 | Skills at `0.1.0-rc.2` installed | `adp install` at `0.1.0` | Upgraded to `0.1.0` | Test |
| I6 | Skills at X installed, one file edited | `adp install` at X | The release's file restored | Test |
| I7 | Skills at X installed with links; skills at X installed without links | `adp install` at Y > X without the option; `adp install` at X with it | The first keeps a link for every skill at Y; the second adds them | Test |

### 3.3 `adp check` and the committed skills

| Id | Given | Action | Expect | Checked by |
|---|---|---|---|---|
| K1 | A PR whose head has the skills `adp install` at X writes | `adp check` at X | No failure for the skills | Test |
| K2 | A PR whose head has skills at Y | `adp check` at X ≠ Y | Fails, naming both versions | Test |
| K3 | A PR whose head has skills at X with one file edited, one missing, or one extra | `adp check` at X | Fails, naming the skill and the file | Test |
| K4 | An upgrade PR: skills reinstalled at Y and the pin moved to Y | The repository's `adp-check`, running the PR's pinned `adp` | Passes | Run, in this repository's first upgrade |

### 3.4 Releases

| Id | Given | Action | Expect | Checked by |
|---|---|---|---|---|
| R1 | A commit that passes both tiers | Push tag `v0.1.0-rc.1` | A draft with four archives, `adp_0.1.0-rc.1_<linux\|darwin>_<amd64\|arm64>.tar.gz`, and a checksums file; the remote tier installs them with `adp install` and runs the live suite (§2.2); then it's published, marked as a prerelease | Run |
| R2 | A tag whose remote-tier run fails | The release run ends | No release published; the draft deleted | Run, shown once |
| R3 | A home-repository PR that changes `tools/adp/` | The remote tier's run | It builds the test build as a release does, with a derived version, installs it with `adp install`, and creates no GitHub release or draft | Run |
| R4 | An archive downloaded from R1 | Check it against the checksums file, unpack it, run `adp --version` | Matches; `0.1.0-rc.1` | Run |

### 3.5 This repository

| Id | Given | Action | Expect | Checked by |
|---|---|---|---|---|
| H1 | The change done | List the repository | `.agents/skills/adp-*` at `0.1.0-rc.1`, committed, with links in `.claude/skills/`; a root `mise.toml` pinning `adp` `0.1.0-rc.1` and GoReleaser; no `/.claude/skills/adp-*/` in `.gitignore` | Review |
| H2 | The change done | Open a PR | `adp-check` runs the pinned `adp`, built by no step of the workflow, and passes | Run |
| H3 | The change done | Read `tools/adp/CLAUDE.md` | No HEAD-build or `go install` instructions; how to try an unreleased skill | Review |
| H4 | The change done | Search ADP's code and docs | No name of this repository, the test organization or an App outside configuration | Review |

## 4. Acceptance criteria

1. Every Test row in §3 is an automated test, named by its id, that passes in the local tier.
2. Every Run row in §3 has been seen to hold, in the release or remote-tier run that delivers it.
3. `v0.1.0-rc.1` is published as a prerelease of the home repository, through the release gate.
4. This repository has installed `v0.1.0-rc.1` as §2.7 says, and its `adp-check` runs the pinned `adp`.
5. The owner's documentation in §2.6 exists, with the example workflow, and `adp.md` and the glossary are amended as §2.9 says.
