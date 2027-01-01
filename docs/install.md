# Installing ADP in a repository

This is for a repository's owner: how to adopt ADP, upgrade it, and have CI hold pull requests to it.

A repository that uses ADP needs two things at one version:

- **The skills,** which `adp install` writes and the repository commits. Cloning the repository is how every developer and agent gets them.
- **The `adp` command-line tool,** which the skills run. It isn't committed, so each developer, agent and CI job installs it.

The two always match exactly: a skill refuses to work with any other version of `adp`. **The committed skills are the pin.** They name the version, and ADP's install script and GitHub action read it from them, so nothing else has to.

`adp` runs on Linux and macOS, on amd64 and arm64. It needs the [GitHub CLI](https://cli.github.com), `gh`, logged in with `gh auth login`. Use a recent `gh`: the skills need its support for sub-issues and issue dependencies, and the install script needs `gh release verify-asset`.

**In the examples,** `0.1.0-rc.8` is the version a repository adopts, and `0.2.0` stands for a later one it upgrades to. Use the versions you want from [ADP's releases](https://github.com/smoyerx/adp/releases). Run every command from the repository's root.

## Adopting

### 1. Choose a setup

The setup decides how everyone gets `adp`:

| Setup | Choose it when | What names the version |
|---|---|---|
| **The script alone** | The repository has no tool manager, or has one that can't do either of the below | The skills |
| **A tool that installs from GitHub releases,** such as mise | The repository already uses one | The tool's pin, which moves together with the skills |
| **A tool that sets up a shell,** such as Nix or devbox | The repository already uses one | The skills |

### 2. Create the labels

```bash
gh label create adp:change
gh label create adp:quickfix
```

ADP finds its issues by these labels, so never rename or delete them.

### 3. Get `adp`

Follow the part for your setup, then check that `adp --version` gives the version you chose. Check it in your agent too, by asking it to run the same command: an agent's shell may not read the profile that yours does.

#### With the script alone

One line downloads the script from the newest stable release and runs it:

```bash
curl -fsSL https://github.com/smoyerx/adp/releases/latest/download/install.sh | sh -s -- latest
```

`latest` is never a prerelease, so this works only once ADP has a stable release. Until then, or to choose a version, name it in both places:

```bash
curl -fsSL https://github.com/smoyerx/adp/releases/download/v0.1.0-rc.8/install.sh | sh -s -- 0.1.0-rc.8
```

The script checks that `adp` is exactly what ADP released before installing it. It puts `adp` in `~/.local/bin`, and if that directory isn't on your PATH, it prints the line to add to your shell's profile.

That's all you need. **Optionally,** if you or your organization prefer to verify and read a script before running it, use these commands instead of the one line:

```bash
dir=$(mktemp -d)
gh release download v0.1.0-rc.8 --repo smoyerx/adp --pattern install.sh --dir "$dir"
gh release verify-asset v0.1.0-rc.8 "$dir/install.sh" --repo smoyerx/adp
less "$dir/install.sh"
sh "$dir/install.sh" 0.1.0-rc.8
```

#### With a tool that installs from GitHub releases

With mise:

```bash
mise use github:smoyerx/adp@0.1.0-rc.8
```

This adds the pin to the repository's `mise.toml`. Name an exact version, never `latest`. With another tool, pin the release `v0.1.0-rc.8` of `smoyerx/adp`. Its archives are named `adp_<version>_<os>_<arch>.tar.gz`, such as `adp_0.1.0-rc.8_linux_amd64.tar.gz`, with `adp` at the top level, and `checksums.txt` has their SHA-256 checksums.

#### With a tool that sets up a shell

The shell's startup hook runs the script, which keeps an `adp` for this repository in a directory of its own, `.tools/bin`. For the first one, ignore that directory in git and run the script from the release:

```bash
echo '/.tools/' >> .gitignore
export PATH="$PWD/.tools/bin:$PATH"
curl -fsSL https://github.com/smoyerx/adp/releases/download/v0.1.0-rc.8/install.sh | sh -s -- 0.1.0-rc.8 --dir .tools/bin
```

The optional commands in [the script alone](#with-the-script-alone) work here too, with `--dir .tools/bin` added to the last one.

Then add the hook. With Nix, in the `mkShell` of the repository's `flake.nix` or `shell.nix`:

```nix
packages = [ pkgs.gh ];
shellHook = ''
  root=$(git rev-parse --show-toplevel)
  export PATH="$root/.tools/bin:$PATH"
  "$root/.adp/install.sh" --dir "$root/.tools/bin"
'';
```

With devbox, in `devbox.json`:

```json
{
  "packages": ["gh@latest"],
  "shell": {
    "init_hook": [
      "export PATH=\"$DEVBOX_PROJECT_ROOT/.tools/bin:$PATH\"",
      "\"$DEVBOX_PROJECT_ROOT/.adp/install.sh\" --dir \"$DEVBOX_PROJECT_ROOT/.tools/bin\""
    ]
  }
}
```

The hook runs `.adp/install.sh`, which the next step writes. When the right `adp` is already there, it downloads nothing and works offline. Start agents from inside this shell, so that they find the same `adp`.

**If the install fails,** such as when `gh` isn't logged in, the script says why and the shell still opens. It has no `adp`, or still has the older one, which the skills refuse to work with. Fix what the script names, then enter the shell again. Running a single command differs: `nix develop -c` runs it anyway, while `devbox run` stops with an error.

### 4. Run `adp install`

```bash
adp install --claude
```

- **It writes each skill** to `.agents/skills/adp-<name>/`, and the install script to `.adp/install.sh`. It writes nothing else, and leaves other skills and any other file in `.adp/` alone.
- **`--claude` also links each skill** into `.claude/skills/`, for agents that read that directory, such as Claude Code. Leave it out if the repository uses no such agent. See [Agents that read both skill directories](#agents-that-read-both-skill-directories).

### 5. Tell agents about ADP

**Add this section to the `AGENTS.md` or `CLAUDE.md` at the repository's root,** whichever your agents read. The skills carry their own instructions, but an agent sees those only while it runs one. This covers the rest of its work:

```markdown
## Agentic Development Protocol (ADP)

This repository uses ADP: development work goes through GitHub issues and pull requests, with the `adp-*` skills.

- Before working on code, read the root `devdocs/glossary.md`, and the `devdocs/glossary.md` of each project directory that encloses the code. Skip any that don't exist. Use their terms.
- Open every pull request with the `adp-pr` skill, unless another `adp-*` skill opens it. Never use `gh pr create`.
- After editing a pull request's title or description, such as with `gh pr edit`, run `adp check <PR number>` and fix what it reports.
```

If some agents read only `CLAUDE.md`, put the section in `AGENTS.md`, and a line with `@AGENTS.md` in `CLAUDE.md`, which Claude Code reads as an import.

**Let agents run `adp` without approving each call.** The skills already ask the developer before they write to a ticket, and an agent that also asks about each command, or judges it for itself, can block a write the developer has just confirmed. With Claude Code, add this rule to the `.claude/settings.json` that the repository commits:

```json
{
  "permissions": {
    "allow": ["Bash(adp *)"]
  }
}
```

### 6. Add the CI workflow

Add the workflow for your setup from [CI](#ci), as `.github/workflows/adp-check.yml`. [Why to require the check](#why-to-require-the-check) says what you risk without it. If you don't use GitHub Actions, see [Running the check without GitHub Actions](#running-the-check-without-github-actions) instead.

### 7. Merge it all as one PR

```bash
git switch -c adopt-adp
git add .agents/skills .adp/install.sh .github/workflows/adp-check.yml
```

Also add what your setup and options changed: `.claude/skills` if you used `--claude`, `mise.toml` with mise, or `.gitignore` and the file with the hook. Add the files from step 5 too, such as `AGENTS.md` and `.claude/settings.json`.

If the repository already has decision records, glossaries or a `changes/` folder, make the changes in [Repositories with existing documents or work](#repositories-with-existing-documents-or-work) in this PR. Then:

```bash
git commit -m "Adopt ADP"
git push -u origin adopt-adp
gh pr create --title "Adopt ADP" --body "Adds ADP's skills, its install script and the adp-check workflow."
```

`adp-check` runs on this PR. Merge the PR once the check passes.

### 8. Pass the PRs that were already open

**Skip this step if no PRs were open before step 7,** or if there are so few that you'd rather update each one's branch, with `gh pr update-branch <number>`.

A PR that was open before step 7 has no `adp-check` result, so requiring the check would block it, even if it has nothing to do with ADP. `adp pass-old-prs` posts a passing result on each of these PRs, so nobody has to update them. Run it after the adoption PR merges and before the next step. It needs write access to the repository.

First, see which PRs it would pass, and which it skips and why. This writes nothing:

```bash
adp pass-old-prs
```

Then post the passes:

```bash
adp pass-old-prs --apply
```

This works the list out again, and passes every PR that qualifies at that moment. Running it again is always safe: it posts only what's missing.

It passes a PR whose branch has no ADP skills, that changes none of the files `adp install` writes, and that has no `ADP-Ticket:` line in its description. For each PR it skips, it says what to do, if anything.

**You can wait before the next step.** Nothing is blocked until the check is required. A team with many open PRs can announce a date, so that more of them merge first, then run the command again just before requiring the check.

**A PR that gets more work needs one update.** A pass belongs to one commit, so after a new push the check runs, and fails because the branch has no ADP skills. Editing the PR's title or description can also start the check, with the same result. Merge the default branch into the PR, once:

```bash
gh pr update-branch <number>
```

If the PR has conflicts, its author merges the default branch by hand. From then on it's like any other PR.

The failure looks different in each setup, but the answer is the same:

- **With the setup action,** the job fails before `adp check` runs, saying that it "has no ADP skills to read the version from".
- **With mise, or another tool that pins `adp`,** the job fails because the branch has no pin for `adp`.

### 9. Make `adp-check` a required check

Do this only after the adoption PR merges. GitHub needs a recent run of the check, and requiring it sooner would block every PR that doesn't have the workflow.

In the repository's settings on GitHub, add `adp-check` as a required status check on the default branch, in a branch ruleset or a branch protection rule. A new ruleset must be active to have any effect.

**Choose which source the check is accepted from.** When `adp-check` runs in GitHub Actions, GitHub sets the source to GitHub Actions by default:

- **If you posted passes in step 8,** change the source to any source. The passes don't come from GitHub Actions, so otherwise they don't count, and those PRs stay blocked. You can change it back once those PRs have merged or closed.
- **If you didn't,** keep GitHub Actions as the source.

If the check runs elsewhere, see [Running the check without GitHub Actions](#running-the-check-without-github-actions).

**If the branch has a merge queue,** or you plan to turn one on, check that the workflow handles it first: see [Merge queues](#merge-queues).

In a private repository, required checks need a paid GitHub plan. Without one, the check still runs and shows its result, but doesn't block a merge.

### 10. Protect the default branch

ADP relies on a human merging every PR. The skills never merge one, but only GitHub can stop an agent that tries.

**Require a review.** In the same ruleset or branch protection rule, require a pull request before merging, with at least one approval, and let nobody bypass it. As with required checks, a private repository needs a paid GitHub plan for this.

**Limit the agent's GitHub access.** An agent uses the developer's own `gh` login, or a token or account of its own. Either way, that identity should:

- be able to write to the repository's contents, issues and pull requests, and nothing more. An agent that edits GitHub Actions workflows also needs permission to change those;
- have no admin rights, since an admin can change the protection;
- not be on any bypass list.

If a developer is an admin, give their agent a limited token, and make sure that both `gh` and `git` use it.

**If you work alone,** GitHub doesn't let you approve a PR that your own login opened, even when your agent opened it with a limited token. Choose one:

- **Give the agent its own GitHub account or app.** It opens the PRs, and you approve them.
- **Require a pull request with no approvals.** This is simpler, but then nothing on GitHub stops the agent from merging a PR whose checks pass.

## After adopting

Every developer needs `gh`, logged in, and `adp` at the skills' version:

- **The script alone:** run `.adp/install.sh`. With no version named, it installs the one the skills need. A skill that finds the wrong `adp`, or none, offers to run it.
- **mise:** run `mise install`.
- **Nix or devbox:** enter the shell.

**Working in repositories on different versions.** With the script alone, there's one `adp` for all of them, so run `.adp/install.sh` when you switch to another repository. A tool manager, or a shell with its own `.tools/bin`, switches by itself.

## Projects

A project is a directory whose work is documented in its own `devdocs/`, such as `products/app1`, with its documents in `products/app1/devdocs/`. The repository's root is always a project, and its `devdocs/` also holds work that concerns the whole repository. Most repositories that hold one product need only the root.

In a monorepo, decide which directories are projects, so that developers put each change's documents in the same places. A project can be at any depth, and one can sit inside another. There's nothing to configure or create: the skills ask which project a change belongs to, and create its `devdocs/` with its first document.

## Repositories with existing documents or work

- **Decision records (ADRs)** stay where they are, under their own names. The skills look for ADRs only in `devdocs/adr/`, so name the existing directory in `AGENTS.md` if agents should read it too. New ones go in a project's `devdocs/adr/`, named for their ticket, such as `104-use-postgres.md`. When a new ADR replaces an existing one, mark the old one as superseded yourself.
- **Glossaries,** and files that serve as one, such as `CONTEXT.md`, move to `devdocs/glossary.md` in their project, where the skills look for them. Any Markdown format works, and the skills add new terms in the same format. If the file holds more than terms, such as notes on the architecture, move only the terms. Before you move a file, check whether another tool reads it at its old path.
- **Work already in flight** finishes the way it started. New work starts from an issue, with `adp-spec` or `adp-quickfix`.
- **If the repository had a `devdocs/` before it adopted ADP,** which is rare, ADP can share it. ADP uses only `changes/`, `adr/` and `glossary.md` in it. Check `devdocs/changes/` for folders whose names start with a number, such as `2024-q1-release/`: they look like ADP's own, and ADP would report them as problems. Put a zero in front, as in `02024-q1-release/`, or move them out of `changes/`, and update the links to them.

## Upgrading

An upgrade is one PR that moves everything to the new version. **Read the release notes first.** While the major version is 0, a new minor version (the Y of `X.Y.Z`) reads some existing files or GitHub state differently, and its notes say what a repository does about it. A new patch version (Z) needs nothing beyond the upgrade itself. A prerelease, such as `0.2.0-rc.1`, comes before the version it leads to, `0.2.0`.

Start a branch:

```bash
git switch -c upgrade-adp
```

Then follow the part for your setup.

### Upgrade with the script alone

```bash
.adp/install.sh 0.2.0
adp install
git add .agents/skills .adp/install.sh
```

### Upgrade with a tool that installs from GitHub releases

With mise:

```bash
mise use github:smoyerx/adp@0.2.0
mise exec -- adp install
git add .agents/skills .adp/install.sh mise.toml
```

The pin and the skills move together. If a PR moves only one of them, `adp-check` fails and names both versions.

### Upgrade with a tool that sets up a shell

Inside the shell:

```bash
.adp/install.sh 0.2.0 --dir .tools/bin
adp install
git add .agents/skills .adp/install.sh
```

The hook needs no change. Run both commands in the same shell: entering a new one before `adp install` puts the old version back, since the skills still name it.

### Open the upgrade PR

If the repository has ADP's links in `.claude/skills`, run `git add .claude/skills` too: `adp install` updates them without `--claude`. Then:

```bash
git commit -m "Upgrade ADP to 0.2.0"
git push -u origin upgrade-adp
gh pr create --title "Upgrade ADP to 0.2.0" --body "Moves ADP's skills and install script to 0.2.0."
```

The workflow needs no change, and `adp-check` runs the new version on this PR.

- **`adp install` replaces every ADP skill,** and removes any that the new version doesn't have. A local edit to one is overwritten, and the PR's diff shows it.
- **It refuses to move a repository to an older version.** It writes nothing, and names both versions. Running it again at the same version is fine, and restores the release's files.

### After the upgrade merges

Each developer pulls it, then gets the new `adp` as in [After adopting](#after-adopting): with `.adp/install.sh`, with `mise install`, or by leaving the shell and entering it again.

**Then start a new agent session.** A session that was open before the pull can go on using the old skills and finding the old `adp`.

## CI

### Why to require the check

Run `adp check` on every PR, as a required check. This is strongly recommended. It checks the PR's `ADP-Ticket:` line, which names the PR's ticket, and any design and decision records (ADRs) the PR changes. It also checks that the committed skills and `.adp/install.sh` are exactly the release's.

ADP works without it, but then nothing stops a PR that was opened or edited by hand from merging with a problem, and some problems go unreported afterward:

- A closing keyword, such as "fixes" before an issue's number, closes a ticket early, so work that depends on it looks ready to start.
- A merged PR whose `ADP-Ticket:` line isn't valid is ignored, so finished work can still look ready to start.
- An ADR that isn't valid, or an edited skill or install script, goes unnoticed.

The check can't tell a forgotten `ADP-Ticket:` line from a PR that isn't ADP work, so reviewers still look for one.

If you work alone and open every PR with the skills, the risk is lower, since the skills check their own PRs. The recommendation is the same: one edit on GitHub skips those checks, and you add the workflow only once. A check that runs but isn't required shows problems without blocking them.

### Workflow with the setup action

For the script alone, and for a tool that sets up a shell:

```yaml
name: adp-check

on:
  pull_request:
    # edited: the check reads the PR's description, so it runs again when that changes.
    types: [opened, edited, synchronize, reopened]
  # For a merge queue. In a repository without one, this never runs.
  merge_group:

permissions:
  contents: read
  pull-requests: read
  issues: read

jobs:
  # The job's name is the check's name.
  adp-check:
    # In a merge queue the job is skipped, which GitHub counts as a pass.
    if: github.event_name == 'pull_request'
    runs-on: ubuntu-latest
    steps:
      - uses: smoyerx/adp/setup@0d0e4dd13434504aa3d3d090bac4261f0a22466f # v0.1.0-rc.8
      - run: adp check
        env:
          GH_TOKEN: ${{ github.token }}
```

The action installs the `adp` that the PR's own skills need, and puts it on PATH. It needs no checkout step.

**Pin the action to the full commit of a release's tag, never to a branch.** This command gives the commit:

```bash
gh api repos/smoyerx/adp/commits/v0.1.0-rc.8 --jq .sha
```

The action's version is independent of `adp`'s: upgrading one never requires moving the other. Dependabot can keep the pin current, with its `github-actions` ecosystem.

### Workflow with mise

CI uses the same pin as developers:

```yaml
name: adp-check

on:
  pull_request:
    # edited: the check reads the PR's description, so it runs again when that changes.
    types: [opened, edited, synchronize, reopened]
  # For a merge queue. In a repository without one, this never runs.
  merge_group:

permissions:
  contents: read
  pull-requests: read
  issues: read
  # mise looks for the release's attestations.
  attestations: read

jobs:
  # The job's name is the check's name.
  adp-check:
    # In a merge queue the job is skipped, which GitHub counts as a pass.
    if: github.event_name == 'pull_request'
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1
        with:
          ref: ${{ github.event.pull_request.head.sha }}
          sparse-checkout: mise.toml
          sparse-checkout-cone-mode: false
          persist-credentials: false
      - uses: jdx/mise-action@3277a0f272901982804abc53abd93520db809be4 # v5.4.0
        with:
          install_args: github:smoyerx/adp
      - run: adp check
        env:
          GH_TOKEN: ${{ github.token }}
```

With another tool that pins `adp`, replace the two `uses:` steps with that tool's own.

### Merge queues

The workflows above work with and without a GitHub merge queue. A PR has to pass `adp-check` before it can enter the queue. The queue then asks for each required check again, on the `merge_group` event. The job is skipped there, which GitHub counts as a pass, because `adp check` reads the PR itself and not the queue's merged result.

**If your workflow is from before it handled merge queues,** add two things to `.github/workflows/adp-check.yml`, and merge that before you turn on the queue. Otherwise the queue waits for a result that never comes, and no PR merges:

- `merge_group:` under `on:`, beside `pull_request:`.
- `if: github.event_name == 'pull_request'` in the `adp-check` job.

**Don't edit a PR's title or description while it's in the queue.** The queue doesn't run the check again, so it can merge a PR whose edit would fail it. Take the PR out of the queue first, then add it again once the check passes.

### Running the check without GitHub Actions

ADP provides and tests only the GitHub Actions workflows above. But `adp check` is an ordinary command that reads the PR from GitHub, so another CI system can run it.

**Run it when a PR is opened, on every push to it, and when its title or description is edited.** The check reads both. If your system runs only on pushes, an edit can leave an old pass in place, so start the check again by hand after one.

In a job with the PR's head checked out and `gh` installed, set `GH_TOKEN` to a token that can only read the repository's contents, pull requests and issues. Then run:

```bash
.adp/install.sh --dir "$HOME/adp-bin"
"$HOME/adp-bin/adp" check <PR number>
```

It exits 1 when the check fails. Report the result to GitHub under the name `adp-check`. This runs the PR's own copy of the script, which the PR can edit, so give the job no other credentials.

**With a merge queue,** also report `adp-check` as passed, without running it, on the head commit of each branch the queue pushes. Their names start with `gh-readonly-queue/`.

Two of the steps for adopting differ:

- **[Pass the PRs that were already open](#8-pass-the-prs-that-were-already-open):** when one of these PRs gets a new push, the job fails because the branch has no `.adp/install.sh`. If the system reads its configuration from the PR's branch, it may not run at all, and the PR waits for a result. The answer is the same: update the branch once.
- **[Make `adp-check` a required check](#9-make-adp-check-a-required-check):** the default source may not be GitHub Actions, but the choice is the same. Accept any source if you posted passes, and otherwise keep the default.

### What a PR can change

The check runs the `adp` that the PR's own files name, so an upgrade PR passes in one step. It also means that a PR can change which version checks it, and can edit the workflow. Review a change to the skills' version, a tool's pin or the workflow as you would any change to the repository's tools.

## GitHub's auto-close setting

By default, GitHub closes an issue when a PR with a closing keyword for it merges. Turning that off is an optional safeguard against closing a ticket early. In **Settings**, under **General**, in the **Issues** section, clear **Auto-close issues with merged linked pull requests**.

ADP doesn't depend on this setting, so leave it on if the repository uses auto-close for other work.

## Install only published releases

A release is published only after ADP's own tests pass on its exact files, and can't change afterward. A tag with no published release isn't a release, so don't install or pin it. The install script can't install `0.1.0-rc.1` to `0.1.0-rc.5`, which have no attestation to verify.

## Agents that read both skill directories

With `--claude`, each skill can be found in two places: in `.agents/skills/`, and through its link in `.claude/skills/`. An agent that reads both directories might load each skill twice. Whether it does depends on the agent and its version, so check the ones the repository uses before adding the links, and again after upgrading one.
