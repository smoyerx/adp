# Design: Let the committed skills pin adp, with an optional CI setup action

One POSIX shell script, `install.sh` at the root of ADP's repository, does all the installing. The same bytes are a file of each release, are embedded in `adp`, which writes them to `.adp/install.sh`, and are run by the setup action. Nothing is generated or stamped, so the copies can't differ by accident. The script leaves downloading and attestation checks to `gh`, which ADP already needs. `adp install` and `adp check` treat the script as one more installed file beside the skills. Two releases are cut along the way: one to prove the script and the action against GitHub, and one to prove an upgrade.

## Design

### The install script

- **`install.sh`** runs under any POSIX `sh`, including `dash` and macOS's. Everything runs from a `main` function called on the last line, so a download cut short runs nothing.
- **It names its repository in one line,** `REPOSITORY=smoyerx/adp`, commented as its only configuration. A fork changes that line. `adp-release.yml` fails before building anything when the line isn't the repository it runs in, so a fork can't release a script that installs another repository's `adp`. No environment variable overrides it: the attestation is checked against the repository the script names, so an override would let a stray setting install another repository's build with every check passing.
- **Where it reads the skills:** when the script is in a directory named `.adp`, that directory's parent; otherwise the current directory. It reads `adp-version` in the frontmatter of each `.agents/skills/adp-*/SKILL.md`. A relative `--dir` is relative to the current directory.
- **Release versions only.** A version is `X.Y.Z` or `X.Y.Z-rc.N`, checked first for any character outside that form, so that a value with a newline can't pass a line-based match. A bad version in a skill is reported by the file's path, never by printing the value.

It works in this order:

1. **Choose the version:** the argument; `latest`, which is the tag of the release GitHub calls latest, never a prerelease; or the committed skills'. No skills, or skills at more than one version, fails (S7, S8). `latest` needs step 4's checks first.
2. **Look for the version already in place.** With `--dir`, that's `<dir>/adp`. Without it, it's the `adp` that PATH finds. If its `--version` matches, the script says so and exits 0, with no network and no need for `gh`. So a shell hook that runs it on every entry is quick, and works offline.
3. **Without `--dir`, stop at another tool's `adp`.** If the `adp` on PATH isn't in `~/.local/bin`, it installs nothing, gives the message S14 asks for, and exits 1. Directories are compared with symbolic links resolved.
4. **Check the platform and tools:** Linux or macOS, amd64 or arm64, counting an x64 shell on an Apple Silicon Mac as arm64; `tar`; `sha256sum` or `shasum`; and `gh`. It tests `gh` for the command it needs, `gh release verify-asset`, rather than comparing `gh` versions, and for a login or token with `gh auth token`.
5. **Download** the archive and `checksums.txt` with `gh release download`, into a temporary directory inside the install directory.
6. **Verify** the archive's SHA-256 against `checksums.txt`, then its attestation with `gh release verify-asset v<version> <archive>`. Nothing is unpacked before both pass.
7. **Put it in place:** unpack `adp`, check that it runs and gives the version asked for, and rename it over the old one. The temporary directory is removed on any exit, so a failure leaves the earlier `adp` as it was.
8. **Say what to do next:** the line to add when the directory isn't on PATH (S13), or a warning naming the `adp` that comes first (S15).

`gh release verify-asset` was tried while designing this. It accepts a file of an immutable release, and rejects an altered file and `v0.1.0-rc.5`, which has no attestation. The script's message for a missing attestation says that the first prereleases can't be installed this way.

### Releases

- **Immutable releases are already on** for ADP's repository. GitHub creates the attestation when the gate publishes the draft, so nothing about the gate changes.
- **`.goreleaser.yaml`** attaches `install.sh` to the release as an extra file. The release's attestation covers it, so an adopter can check it with `gh release verify-asset` before running it.
- **The gate can't run the script on the release it's testing,** since a draft has no attestation. Until the first release with the script, nothing published can be installed with it, so its first real install is row S17, just after that release. That's why the first release comes before the documentation.
- **After that, a change to the script is tested on its PR:** `adp-setup.yml` runs the PR's own script against the published release this repository uses. What can still show only after publishing is a fault in the new release itself, such as a missing attestation. The script then fails and changes nothing, this repository's upgrade PR shows it, and the next release corrects it.
- **`CLAUDE.md`, Cutting a release,** says that a published release can't be changed and that its file names and archive layout are a promise, and what a fork changes in `install.sh`.

### `adp install` and `adp check`

- **`bundle.go` embeds `install.sh`** beside the skills' source, and `internal/bundle`'s `Bundle` gains the script's bytes. `Install` writes them to `.adp/install.sh`, mode 755, through a temporary file and a rename. It does so after the downgrade check, so a refused install changes nothing (W3). It touches nothing else in `.adp/`.
- **`Tree` gains the script's entry,** mode `100755`, and `rules.SkillDirs` gains `.adp`, so `adp check` reads the directory at the PR's head as it reads the skills. Only `.adp/install.sh` is compared.
- **A new failure, `script-differs`,** with `path` `.adp/install.sh`, says whether the script is missing, edited or not executable. Its hint says to run `adp install` and commit what it writes. With no skills installed, or skills at another version, `skills-not-installed` or `skills-version` stays the only failure, since the same command fixes the script too.
- **`skills-version`'s hint** says that a tool manager's pin and the skills move together, in one PR (W6). The message already names both versions.
- **The JSON reference** describes the new code, and a new `script` field in `adp install`'s result: the path written.
- **The remote tier** commits what `adp install` writes, keeping modes, so its live test of `adp check` covers the script with no new test.

### The setup action

`setup/action.yml` is a composite action with no inputs (ADR-288-ship-a-setup-action). Its steps:

1. Check out only `.agents/skills`, at the PR's head commit, or `github.sha` when there's no PR, into a directory of its own in the workspace, with `actions/checkout` pinned to a full commit and no credentials kept.
2. From that directory, run the action's own `install.sh`, the one at the root of the commit the workflow pins, with `--dir` a directory under `RUNNER_TEMP` and `GH_TOKEN` the workflow's token. Then add that directory to `GITHUB_PATH`.
3. Remove the checkout, even when a step fails, so later steps find the workspace as they left it.

A PR's author controls the skills, but only the version is read from them, and the script refuses anything but a release version. The `REPOSITORY` line in the action's copy names where releases come from.

### When a skill finds the wrong `adp`

[Version check](../../../references/cli.md#version-check) in `references/cli.md` gets the three steps of the spec's §2.5, and is the only file that states them. It covers an `adp` that isn't found, as well as one at another version. The CLI's refusal of another `--skill-version` names `.adp/install.sh` too, for someone who sees it outside a skill.

### Messages stand on their own

- **One test, M2,** beside `adp-bundle`'s other checks of the source, reads everything a release shows a user: the built skills; every string literal in the non-test Go code compiled into `adp`, which holds its messages, hints and help; the descriptions in the JSON reference's YAML; and all of `install.sh` and `setup/action.yml`, comments included.
- **It fails on a citation of ADP's own artifacts:** `adp.md`, `docs/install.md`, a section sign, "#N's spec" or "#N's design", and the name of any ADR or change folder in this repository. Generic examples, such as `ADR-212-idempotency-via-request-hash` and `#10`, don't match. Comments in Go and YAML source aren't shown to users, so they aren't read.
- **What it finds is reworded,** each to say what to do itself: the missing-label error gives the `gh label create` command with the label's name (M1), the hints lose their section numbers, and `references/issue-bodies.md` and the YAML's command descriptions lose their citations.
- **The JSON envelope's `command`** for a call that names no command is `adp` again. The source gives the Go module's path there, which names a repository. No release has this.
- **`CLAUDE.md`** gains the rule, under Conventions for changing ADP.

### Documentation

`docs/install.md` is rewritten around the spec's §2.6: the numbered adoption steps, then adopting and upgrading for each of the three setups. Exact commands need a real repository, so it names ADP's, and a fork changes it there. The workflow example pins the action to the commit of a release's tag, with the version in a comment, gives the command that finds that commit, and says never to use a branch.

### This repository

It stays on mise, and `adp-check.yml` keeps using it. A new workflow, `adp-setup.yml`, runs `./setup` on every PR and then `adp --version`, so the action is tested from the PR's own source. It needs a checkout step first, only because it uses the action by a local path. It can pass only once this repository's skills are at a release with an attestation, so it arrives with the first upgrade.

## Test seams

- **The script, by running it.** A Go test in the local tier runs `install.sh` with `sh` in a temporary home and repository. PATH holds a stand-in `gh` that serves releases from a directory and records each call. Rows S1 to S16 are its table. One case reads the skills that `internal/bundle` builds, so a change to the frontmatter can't break the script unnoticed. `adp-test.yml` also runs `shellcheck`.
- **`adp install` and `adp check`, through the CLI's existing command tests,** with their fake source: rows W1 to W6. M1 uses the existing tests of the write commands.
- **The action** has a small local test: every action it uses is pinned to a full commit, and it runs its own script. Its behavior is seen in real runs, first in `adp-setup.yml`.
- **The path lists** that decide when `adp-test.yml` and the remote tier's live suite run gain `install.sh`, and `adp-test.yml`'s gains `setup/`.
- **Run rows** need published releases. S17 and A5 are seen here. The rest are seen in a temporary public repository that the maintainer creates under their own account, and deletes afterward. The PR that delivers them records each result in words, since links into that repository stop working.
- **By-hand gaps:** A4, A5 and A6, as the spec says. The script is tested on Linux only until #298, Update references to ADP's repository being private, adds macOS.

## Slices

### S1: The install script installs a verified adp

- **Delivers:** `install.sh`, with its tests and `shellcheck` in `adp-test.yml`; the script attached to each release; the release workflow's check of the `REPOSITORY` line; the path lists; `CLAUDE.md`'s notes on releases. S2 embeds the script and S3 runs it from a checkout of only the skills, so its way of finding the skills, `--dir` and its exit statuses are reviewed against both here.
- **Acceptance:** rows S1 to S16; `goreleaser release --snapshot --clean` still builds; the release workflow's check fails for a repository the line doesn't name.
- **Blocked by:** none

### S2: Repositories carry the install script, and skills offer to run it

- **Delivers:** `adp install` writes `.adp/install.sh`, and `adp check` holds it to the running version, with `script-differs`, the `skills-version` hint and the JSON reference; the new version check in `references/cli.md`, and the CLI's refusal message.
- **Acceptance:** rows W1 to W6; the live suite's `adp check` passes on a repository that `adp install` set up; review of the version check against the spec's §2.5.
- **Blocked by:** S1

### S3: A setup action installs adp in GitHub Actions

- **Delivers:** `setup/action.yml` and its local test.
- **Acceptance:** the local test passes. A temporary workflow on the slice's PR runs the action: it reads the version of this repository's skills, `0.1.0-rc.5`, and stops because that release has no attestation. The workflow is removed before merging.
- **Blocked by:** S1

### S4: This repository installs the first release with the script

- **Delivers:** a prerelease, cut by the maintainer; the upgrade PR, which moves mise's pin and runs `adp install`, and so adds `.adp/install.sh`; `adp-setup.yml`. A fault in the script or the action found here is corrected first, with another prerelease if the script changes.
- **Acceptance:** acceptance criteria 3 and 4; row S17; row A5, by hand, in a session started before the upgrade; `adp-setup.yml` passes on the upgrade PR.
- **Blocked by:** S2, S3

### S5: Everything a release shows stands on its own

- **Delivers:** the test of citations, every message, hint and reference it finds reworded, the envelope's `command`, and `CLAUDE.md`'s rule.
- **Acceptance:** rows M1 and M2.
- **Blocked by:** S2, S3

### S6: Owners have exact steps to adopt and upgrade

- **Delivers:** `docs/install.md`, rewritten around the three setups, with the example workflow that uses the action.
- **Acceptance:** row A7, and acceptance criterion 5's part on `docs/install.md`.
- **Blocked by:** S2, S3

### S7: A separate repository adopts and upgrades ADP

- **Delivers:** a temporary public repository that adopts S4's release by following `docs/install.md`, then upgrades to a second prerelease, which carries S5; what following the steps shows is wrong in `docs/install.md`, corrected; the results of every Run row, in the PR.
- **Acceptance:** rows A1 to A4, A6, A8 and A9; acceptance criterion 2. A2 is the upgrade PR between the two releases, with the action's pin unchanged.
- **Blocked by:** S4, S5, S6
