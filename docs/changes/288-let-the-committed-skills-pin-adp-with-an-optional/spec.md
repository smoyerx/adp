# Spec: Let the committed skills pin adp, with an optional CI setup action

## 1. Intent

### Problem

A repository that adopts ADP must supply the `adp` binary itself, to developers, agents and CI, at exactly the version of its committed skills. `docs/install.md` is tool-neutral, but in practice only mise makes this easy: it installs `adp` straight from a GitHub release. With anything else, the owner writes a download step or a package, updates it at every release, and gets it working in CI and in agents' shells.

Upgrades are worse. After one person's upgrade merges, everyone else pulls new skills that refuse their old `adp`. The skill says to install the new version, but not how.

People who hit version problems while trying ADP will drop it. This change comes before ADP is offered to other repositories (#71, ADP's first release).

### Proposed outcome

- **The committed skills are the pin.** Nothing else has to name the version, unless the repository chooses a tool manager that does.
- **ADP ships an install script.** The skills are committed, but the `adp` binary isn't, so a new clone, a CI job, or a developer who has just pulled an upgrade has skills without the matching `adp`. The script reads the version from the skills, then downloads, verifies and installs that `adp`. A new adopter, who has no skills yet, names a version or `latest` instead. `adp install` writes the script to `.adp/install.sh`, so every clone has it.
- **ADP ships a setup action** that does the same in GitHub Actions.
- **A new adopter starts with one line,** and a developer whose `adp` is out of date gets an offer to update it, not a dead end.
- **`docs/install.md` gives exact steps** for adopting and upgrading, with the script alone or with a tool manager.

### Affected users and systems

- **Repository owners,** who adopt and upgrade ADP and set up its CI.
- **Developers and their agents,** who need the right `adp` after cloning, and after each upgrade.
- **The `adp` CLI:** `adp install` and `adp check`.
- **The skills,** through the version check in `references/cli.md`.
- **ADP's releases,** which become immutable and gain the script, and ADP's repository, which gains the action.

### Constraints

- **No version gotchas.** Where two designs are otherwise equal, the one less likely to leave a user with the wrong `adp` wins. Every version problem a user can meet gives a message that names the versions or paths involved and what to run.
- **Versions still match exactly** (ADR `103-version-field-fixed-across-versions`). A range would save some updates, but it would make ADP judge compatibility at every release, and a wrong judgment would show up as an agent misreading output. A range can be adopted later without breaking adopters; going back to an exact match can't. Reopen this if adopters report that upgrades still interrupt them with this change in place.
- **ADP still takes no position on tool managers.** The script is for repositories without one, and for tools that can't fetch a GitHub release themselves.
- **Nothing names a particular repository** in ADP's code, outside configuration. A fork's script and action install the fork's releases.
- **ADP's repository is public.** The script, the action and `docs/install.md` assume so, and nothing is added to support installing from a private one.

### Open questions

None.

## 2. Specification

### 2.1 Immutable releases

- **Every release is immutable from the first one after this change starts,** by GitHub's repository setting. Its files and tag can't change once it's published, and GitHub attests it.
- **Each release also includes the install script,** as a file of its own, covered by the same attestation.
- **Release file names and archive layout are a promise.** Old copies of the script and the action depend on them. If one ever has to change, the release notes say what adopters update first.
- **`v0.1.0-rc.1` to `v0.1.0-rc.5` can't be installed by the script,** since they have no attestation.

### 2.2 The install script

The script runs on Linux and macOS, on amd64 and arm64, and never prompts.

**Which version it installs:**

- **With no argument,** the version of the repository's committed ADP skills.
- **With a version,** such as `0.2.0`, that version, whatever the committed skills say. This is how an upgrade starts.
- **With `latest`,** the newest stable release, never a prerelease. If there is none, it fails and says to name a version.
- **Anything that isn't a release version is refused** before any download, whether it comes from the argument or the skills. In CI, a PR's author controls the skills.

**What it does:**

1. Checks that what it needs is there, including `gh`, at a version that can verify a release, and logged in or given a token.
2. Downloads the release's archive for the platform.
3. Verifies the archive's checksum, and the release's attestation for it.
4. Puts `adp` in the install directory: `~/.local/bin`, or the one given with `--dir <path>`.

**What it guarantees:**

- **Nothing unverified is installed.** There's no option to skip a check.
- **A failure changes nothing.** Any `adp` already there still works.
- **Running it again is harmless.** When the right version is already in place, it says so and downloads nothing.
- **It never edits a shell profile.** When the install directory isn't on PATH, it prints the line to add.
- **It doesn't compete with a tool manager.** With no `--dir`, when the `adp` on PATH is somewhere other than `~/.local/bin`, it installs nothing. It names that path, and says to update `adp` with the tool that put it there and start a new session. With `--dir`, it installs, and warns when another `adp` comes first on PATH.

### 2.3 `.adp/install.sh`

- **`adp install` writes the script to `.adp/install.sh`,** executable, beside the skills, and the repository commits it. An upgrade replaces it. This changes #3's spec §2.3, "It writes only skills".
- **`adp check` holds it to the running version,** as it does the skills: a missing or edited script fails the PR, and the hint says what to run.
- **ADP owns only that file in `.adp/`.** `adp install` and `adp check` leave anything else there alone, so the directory can hold ADP's configuration if it ever has any.

### 2.4 The setup action

- **It installs `adp` and puts it on PATH** for the job's later steps. By default the version is the one in the committed skills at the PR's head, or at the commit the workflow runs on when there's no PR. The workflow needs no checkout step of its own.
- **It runs its own copy of the script,** never the one in the PR.
- **It does nothing else.** The workflow runs `adp check` as its own step, as with any other setup. The adopter's workflow keeps the triggers, permissions and check name.
- **Its version is independent of `adp`'s.** Any version of the action installs any `adp` release that §2.1 allows, so upgrading ADP never requires moving the action's pin, nor the reverse. Adopters pin the action to a commit, and Dependabot can move it.

This reverses #3's spec §2.5, "ships no GitHub Action". Its reason was that a `version:` input would be a second pin. Reading the version from the skills removes that. The design records this decision as an ADR.

### 2.5 When a skill finds the wrong `adp`

The rule stays that a skill acts on no output from another version. What follows it changes, in `references/cli.md` only:

1. The skill says which version it needs and which it found, and offers to run `.adp/install.sh`.
2. If the developer agrees, it runs the script, then the same `adp` command again.
3. If the version is still wrong, it passes on what the script said, says to start a new agent session, and stops.

Step 3 is the usual end with a tool manager. A session keeps the PATH it started with, so it can go on finding the old `adp` after the tool has installed the new one. If a repository has no `.adp/install.sh`, the skill goes straight to step 3.

### 2.6 Setups in `docs/install.md`

`docs/install.md` gives the exact commands to adopt and to upgrade, for each setup:

- **The script alone.** The skills are the pin. Developers and other CI systems run `.adp/install.sh`, and GitHub Actions uses the action.
- **A tool that installs from GitHub releases,** such as mise. The tool pins `adp`, and CI uses the same pin. `adp check` fails an upgrade PR that moves only the pin or only the skills, naming both versions. It says that developers with an open agent session start a new one after pulling an upgrade.
- **A tool that sets up a shell,** such as Nix or devbox. Its startup hook runs `.adp/install.sh --dir` with a gitignored directory in the repository, and puts that directory first on PATH. The skills are the pin, and each repository has its own `adp`.

The adoption steps come in this order, with the exact commands and settings:

1. **Choose a setup,** since it decides how the owner gets their first `adp`. With a tool that installs from GitHub releases, they never run the script.
2. **Create the labels** `adp:change` and `adp:quickfix`. Nothing uses them until a skill runs, so creating them first leaves no gap.
3. **Get `adp`,** by the setup chosen.
4. **Run `adp install`.**
5. **Add the CI workflow.**
6. **Merge it all as one PR.**
7. **Make `adp-check` a required check.** It comes after the merge, since GitHub needs a recent run of the check, and requiring it sooner would block PRs that don't have the workflow.
8. **Update the PRs that were already open,** by merging the default branch into each one before it merges. This is needed once, even for PRs outside ADP. `adp-check` gives them no result until they're edited or pushed to, and then it fails, since their branches have no skills.

`docs/install.md` also covers:

- **Adopting in one line:** download the script from the latest release and run it with `latest`, then run `adp install` and commit what it writes. Beside it, how to download and verify the script before running it.
- **Upgrading with the script:** `.adp/install.sh <version>`, then `adp install`, in one PR.
- **Working in repositories on different versions:** rerun the script on switching, or use a tool manager, which switches by itself.
- **Why to add the check.** Running `adp check` on every PR, as a required check, is strongly recommended. ADP works without it, but then nothing stops a PR opened or edited by hand from merging with a problem, and some of those go unreported afterward:
    - a closing keyword closes a ticket early, so work that depends on it looks ready to start;
    - a merged PR whose `ADP-Ticket:` line isn't valid is ignored, so finished work can still look ready to start;
    - an ADR that isn't valid, or an edited skill or install script, goes unnoticed.

    The check can't tell a forgotten `ADP-Ticket:` line from a PR outside ADP, so reviewers still look for it.

    The risk is lower for a solo developer who opens every PR with the skills, since the skills check their own PRs. The recommendation is the same for them: one edit on GitHub skips those checks, and the workflow is added once. A check that runs but isn't required shows the problems without blocking them.
- **GitHub's auto-close setting,** as an optional safeguard. ADP doesn't depend on it, so a repository that uses auto-close for other work can leave it on. One that doesn't can turn it off, so that merging a PR with a closing keyword doesn't close a ticket early.

### 2.7 Messages stand on their own

Nothing a user or their agent reads from a release cites an artifact that isn't part of it, such as `docs/adp.md`, `docs/install.md`, or ADP's own specs, designs, ADRs, issues and section numbers. An adopter doesn't have them.

- **It covers** the CLI's messages, hints, help and JSON field descriptions, the install script, the setup action, and the installed skills with their references. Files in the adopter's own repository, such as a change's `design.md` or their `docs/glossary.md`, can be named.
- **A message says what to do itself,** with the exact command where there is one. When a label is missing, `adp` names it and gives the `gh label create` command.
- **Today's exceptions are fixed:** the missing-label error, the hints that cite sections such as "(§8)", and `references/issue-bodies.md`.
- **A test enforces it,** and `CLAUDE.md` gains the rule, for whoever changes ADP next.

### 2.8 This repository

This repository stays on mise. It upgrades to the first release with this change, as any repository would, and so gets `.adp/install.sh`. A workflow here also runs the action, so that the action is tested.

### 2.9 `adp.md` and the glossary

This spec PR amends both. `docs/adp.md` §7 (Packaging) and §8 (Setup checklist) say that the skills are the pin, that ADP supplies a script and an action, and that `adp check` covers the script. The glossary gains *Install script* and *Setup action*.

### 2.10 Out of scope

- **A range of compatible versions** in place of the exact match (§1 Constraints).
- **`adp` fetching or switching its own version.**
- **Packages that ADP maintains,** such as a Nix flake or a Homebrew formula.
- **Build provenance attestations,** which would also prove which workflow built a release.
- **ADP configuration** in `.adp/`.
- **Windows.**
- **Adopting without updating every open PR** (§2.6, step 8), which matters to teams with many of them. It's #301, Adopt ADP without updating every open PR.
- **The rest of the setup checklist,** which is #68, Write the ADP setup checklist.
- **Installing a workflow** or making `adp-check` a required check for the adopter.

## 3. Scenarios

**Base state:** a repository whose committed skills are at `0.2.0`, with the matching `.adp/install.sh`. `gh` is logged in, `~/.local/bin` is on PATH, and no `adp` is installed. Releases `0.2.0` and `0.3.0` are published, immutable and stable, and `0.4.0-rc.1` is a prerelease.

**How each row is checked:** *Test* rows are automated tests in the local tier, named by their ids, with a stand-in for GitHub. *Run* rows are seen to hold once, in a real run, by the PR or release that delivers them. *Review* rows are checked by review.

### 3.1 The install script

| Id | Given | Action | Expect | Checked by |
|---|---|---|---|---|
| S1 | Base | `.adp/install.sh` | `adp` 0.2.0 in `~/.local/bin` | Test |
| S2 | Base, with 0.2.0 already installed | `.adp/install.sh` | Says so; downloads nothing | Test |
| S3 | `adp` 0.2.0 in `~/.local/bin`; skills now at 0.3.0 | `.adp/install.sh` | `adp` 0.3.0 replaces it | Test |
| S4 | Base | `.adp/install.sh 0.3.0` | `adp` 0.3.0 installed | Test |
| S5 | No committed skills | The script with `latest` | `adp` 0.3.0 installed, not 0.4.0-rc.1 | Test |
| S6 | Only prereleases are published | The script with `latest` | Fails; says to name a version | Test |
| S7 | No committed skills | The script with no argument | Fails; says to name a version or `latest`, or run it from the repository | Test |
| S8 | Skills at both 0.2.0 and 0.3.0 | `.adp/install.sh` | Fails; names both versions and how to restore the skills | Test |
| S9 | A skill's version is `../x` or `0.2.0; id` | `.adp/install.sh` | Refused before any download | Test |
| S10 | 0.2.0 installed; the 0.3.0 archive doesn't match its checksum | `.adp/install.sh 0.3.0` | Fails; `adp` is still 0.2.0 | Test |
| S11 | 0.2.0 installed; 0.3.0 has no valid attestation | `.adp/install.sh 0.3.0` | Fails; `adp` is still 0.2.0 | Test |
| S12 | `gh` is missing, too old, or has no login or token | `.adp/install.sh` | Fails before any download; says what to do | Test |
| S13 | `~/.local/bin` isn't on PATH | `.adp/install.sh` | Installed; prints the line to add; edits no file | Test |
| S14 | `adp` 0.1.0 on PATH, in a tool manager's directory | `.adp/install.sh` | Installs nothing; names that path; says to update it there and start a new session | Test |
| S15 | As S14 | `.adp/install.sh --dir .tools/bin` | `adp` 0.2.0 in `.tools/bin`; warns that the other one comes first on PATH | Test |
| S16 | An unsupported platform, or a version with no release | The script | Fails; names the platform or the version | Test |
| S17 | The first release with the script | The script, against GitHub | Installs it, with both checks passing | Run |

### 3.2 `adp install` and `adp check`

| Id | Given | Action | Expect | Checked by |
|---|---|---|---|---|
| W1 | No `.adp/` | `adp install` | `.adp/install.sh` written, executable, and the same as the release's script | Test |
| W2 | `.adp/` holds another file, and an edited `install.sh` | `adp install` | `install.sh` restored; the other file untouched | Test |
| W3 | Skills newer than the running `adp` | `adp install` | Refused, and `.adp/install.sh` isn't changed either | Test |
| W4 | A PR whose head has the script missing, edited or not executable | `adp check` | Fails; says to run `adp install` | Test |
| W5 | A PR whose head has another file in `.adp/` | `adp check` | No failure for that file | Test |
| W6 | A PR that moves only a tool manager's pin, or only the skills | `adp check`, at the pinned version | Fails; names both versions, and says that the pin and the skills move together | Test |

### 3.3 Messages

| Id | Given | Action | Expect | Checked by |
|---|---|---|---|---|
| M1 | A repository without the label `adp:change` | `adp spec --apply --create` | Fails; names the label and gives the command that creates it; no issue is created | Test |
| M2 | Everything §2.7 covers | Search it for citations of ADP's own documents, issues and sections | None | Test |

### 3.4 The action, the skills and the recipes

| Id | Given | Action | Expect | Checked by |
|---|---|---|---|---|
| A1 | A workflow that runs the action, with no checkout step | A PR | `adp` on PATH, at the version of the head's skills; `adp check` runs as the next step | Run |
| A2 | An upgrade PR, with the action's pin unchanged | The same workflow | The new `adp` is installed | Run |
| A3 | A PR that edits `.adp/install.sh` | The same workflow | The action runs its own script; `adp check` fails the PR | Run |
| A4 | The script alone; `adp` older than the skills | Run a skill, and agree to the offer | The script runs, and the skill carries on | Run, by hand |
| A5 | mise; a session started before the upgrade was pulled | Run a skill, and agree to the offer | Nothing installed; told to start a new session, where the skill works | Run, by hand |
| A6 | The shell-hook recipe, in a repository with no `adp` | Enter the shell | The skills' version runs from the repository's own directory | Run, by hand |
| A7 | `docs/install.md` | Follow each setup's adopt and upgrade steps | Each is complete, with exact commands, and cites nothing internal to ADP. The page strongly recommends the check, and says what skipping it risks | Review |
| A8 | A separate repository that has never used ADP, and a published release | Follow `docs/install.md`'s script setup, naming the release's version | The script verifies the checksum and the attestation; `adp install` writes the skills and the script | Run |
| A9 | A8's repository, with the workflow from `docs/install.md` | A PR | The action installs `adp` with only that workflow's own token; `adp check` passes | Run |

A4 and A5 depend on an agent, and A6 on a tool this repository doesn't use, so they're checked by hand. That's a gap to close by ADP v1.

## 4. Acceptance criteria

1. Every Test row in §3 is an automated test, named by its id, that passes in the local tier.
2. Every Run row in §3 has been seen to hold, and the PR or release that delivers it says so.
3. A release with this change is published, immutable and attested, and includes the script.
4. This repository has upgraded to that release, still on mise, and has `.adp/install.sh`.
5. `docs/install.md` covers §2.6, and an ADR records that ADP ships an action.
6. What needs a stable release is listed on #298, Update references to ADP's repository being private, and isn't needed to finish this change.
