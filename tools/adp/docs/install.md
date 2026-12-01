# Installing ADP in a repository

This is for a repository's owner: how to adopt ADP, keep it at one version, upgrade it, and have CI hold pull requests to it. The rules behind it are #3's spec, [ADP release and installation](changes/3-adp-release-and-installation/spec.md). Terms are defined in [`glossary.md`](glossary.md).

A repository that uses ADP has two things at one version:

- **The installed skills,** which `adp install` writes into `.agents/skills/adp-<name>/` and the repository commits. Cloning the repository is how every developer and agent gets them.
- **The `adp` binary,** at the same version, on the PATH of every developer, agent and CI job that works in the repository. The repository pins it, with whatever tool it uses for its other developer tools.

The two always match exactly: each skill runs `adp` with `--skill-version`, and `adp` refuses any other version.

## Getting `adp`

Each release of ADP is a GitHub release of its home repository, tagged `vX.Y.Z`, or `vX.Y.Z-rc.N` for a prerelease. Its assets are:

- `adp_<version>_<os>_<arch>.tar.gz`, one archive for each of `linux` and `darwin`, on `amd64` and `arm64`, holding the `adp` binary. `<version>` is the tag without its `v`, such as `adp_0.1.0-rc.1_linux_amd64.tar.gz`.
- `checksums.txt`, each archive's SHA-256 in `sha256sum`'s format.

By hand, with the GitHub CLI:

```bash
gh release download v0.1.0-rc.1 --repo <home repository> \
  --pattern 'adp_0.1.0-rc.1_linux_amd64.tar.gz' --pattern checksums.txt
sha256sum --check --ignore-missing checksums.txt
tar -xzf adp_0.1.0-rc.1_linux_amd64.tar.gz adp
./adp --version
```

- **Supplying the version the repository pins is the owner's job,** to developers, agents and CI alike, by whatever tool suits the repository: mise, devbox, Nix, a dev container, or a script. ADP takes no position on which.
- **An agent's non-interactive shell must find the pinned `adp` too,** not only the developer's interactive shell, so set it up where both look.
- **A private home repository's release assets need a GitHub token** to download, on developers' machines and in CI.
- **`adp` and the skills also need the GitHub CLI (`gh`),** at a version that supports sub-issues and dependencies, with the developer's login.

## Adopting

From the repository's root, with the `adp` the repository will pin:

```bash
adp install --claude
```

- **It writes each skill** to `.agents/skills/adp-<name>/`, from the binary itself, with no network or GitHub access. It takes the repository's directory as an argument when run from elsewhere. It writes only skills: no workflow, no PR template, no labels.
- **`--claude` also links each skill** as `.claude/skills/adp-<name>`, a relative symbolic link to its directory in `.agents/skills/`, for harnesses that read `.claude/skills/`, such as Claude Code. Leave it out when no harness the repository uses needs it.
- **Other skills are left alone,** in both directories. Only `adp-*` entries are ADP's.

Commit what it writes, pin `adp` at the same version, and set up CI as below, in one PR.

## Upgrading

An upgrade is one PR: run `adp install` from the new version, and move the pin to it.

- **Read the release notes first.** While the major version is 0, a new minor version (the Y of `X.Y.Z`) reads some existing artifact or GitHub state differently, and its notes say what changed and what a repository does about it. A new patch version (Z) changes nothing a repository has to act on. #3's spec, [Versions and tags](changes/3-adp-release-and-installation/spec.md#21-versions-and-tags), has the rules.
- **Links are kept.** When `.claude/skills/` already has an `adp-*` link, `adp install` writes the links without `--claude`.
- **It replaces every ADP skill,** removing any the new version doesn't have, with its link. A local edit to an ADP skill is overwritten, and the PR's diff shows it.
- **It refuses to move a repository to an older version.** When an installed skill's version is newer than the running `adp`, it writes nothing and exits with the error `install-downgrade`, naming both versions. Reinstalling the same version is allowed, and restores the release's files.

## CI

A repository's CI must:

- **run `adp check` on every pull request,** under the check name `adp-check`, and the repository makes `adp-check` a required status check;
- **have `adp` on PATH,** at the version the repository pins;
- **give the job a token** that can read the repository's contents, pull requests and issues, through `GH_TOKEN`.

`adp check` reads the pull request and its head from GitHub, and needs no clone. Besides the checks on the PR's `ADP-Ticket:` field, its design and its ADRs, it fails every PR whose committed ADP skills aren't exactly what `adp install` of the running version would write, with `skills-not-installed`, `skills-version` or `skills-differ`; its hint says what to run.

**The check runs the `adp` the PR's head pins.** So an upgrade PR, which moves the pin and reinstalls the skills, passes in one step. It also means a PR can change its own checker: review a change to the pin like any other change to the repository's tools. ADP installs no workflow and ships no GitHub Action.

An example workflow, `.github/workflows/adp-check.yml`. It's an example, not part of ADP: the toolchain setup is the repository's own.

```yaml
name: adp-check

on:
  pull_request:
    # edited: the check reads the PR's description, so run it again when that changes.
    types: [opened, edited, synchronize, reopened]

permissions:
  contents: read
  pull-requests: read
  issues: read

jobs:
  # The job's name is the check's name.
  adp-check:
    runs-on: ubuntu-latest
    steps:
      # The repository's own toolchain setup goes here: put the adp it pins
      # on PATH, such as by checking out the PR and running its tool manager.
      # With a private home repository, the download needs a token that can
      # read its releases.
      - run: adp check
        env:
          GH_TOKEN: ${{ github.token }}
```

## A release that fails its gate

For the maintainers of ADP's home repository. A release is published only if the local and remote tiers pass on its draft's exact artifacts. When they don't, the draft is deleted and the tag is left. That version was never published, so either tag it again on the fixed commit, after deleting the old tag (`git push origin :refs/tags/<tag>`, and `git tag -d <tag>`), or tag the next version.

## Harnesses: a known gap

What `adp install` writes is tested: the skills in `.agents/skills/` and, with `--claude`, one link per skill in `.claude/skills/`. How a harness loads them isn't. The expectation is that Claude Code loads each `adp-*` skill once, through its link, and that a harness reading `.agents/skills/`, such as Codex, loads each once from there. This is checked by hand, not automated, because automating it means running each harness, with a model API key and a cost per run, to test the harness's behavior rather than ADP's.
