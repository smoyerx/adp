---
status: accepted
superseded_by: null
---
# Ship a GitHub Action that installs the `adp` the committed skills need

## Context

A repository that uses ADP commits its skills, but not the `adp` binary. Every CI job that runs `adp check` needs that binary, at exactly the skills' version. ADP has shipped no GitHub Action, because an action's `version:` input would be a second pin beside the repository's own, and the two could disagree.

The committed skills now serve as the pin: each one's metadata names its version, and an install script reads it, then downloads and verifies that `adp`. The repository commits a copy of the script beside the skills. In a pull request, its author controls every committed file, including that copy and the version the skills name.

## Decision

ADP ships a setup action, in `setup/` of ADP's own repository, which a workflow uses as `<owner>/<repo>/setup@<commit>`.

- It reads the skills at the pull request's head, or at the commit the workflow runs on when there's no pull request, installs the `adp` version they name, and puts it on the job's PATH. It takes no inputs.
- It runs the install script from its own commit, never the copy in the pull request.
- It doesn't run `adp check`. The workflow does, in a step of its own, and keeps its triggers, permissions and check name.
- Adopters pin it to the full commit of a release's tag. Any version of the action installs any release that has the attestation the script checks, so its pin and the skills' version move independently.

## Consequences

- A repository with no tool manager adds one line to its workflow, and an upgrade changes nothing there.
- ADP maintains a public interface: the action's path, and the release file names and archive layout that old copies of it depend on. Changing either breaks workflows in other repositories.
- `adp`'s archive is verified against the release's attestation, but nothing verifies an attestation for the action's own code. A full commit pin, and the reader's trust in ADP's repository, protect that.
- A fork's action installs the fork's releases, since it runs the fork's script.
- Repositories that pin `adp` in a tool manager don't need the action, and CI elsewhere than GitHub Actions uses the script.

## Alternatives considered

- **An example workflow with the steps written out,** which checks out the skills and runs the committed script. There's no action to maintain, but every adopter keeps a copy of the steps that goes stale, and a pull request that edits the script runs its edited copy before `adp check` can fail it.
- **An action with a `version:` input.** It needs no access to the repository's files, but it's a second pin, which an upgrade can leave behind.
- **An action that also runs `adp check`.** It saves the workflow a step, but it hides the check inside the setup, and a repository that uses a tool manager would run the check a different way.
- **The action at the repository's root.** The reference is shorter, and GitHub Marketplace lists only actions there, but the name reads as running ADP rather than setting it up, and it leaves no clear place for a second action.

## Revisit if

GitHub gives workflows a built-in way to install a verified release binary; `adp` and the skills stop having to match exactly, so CI could use one version for many repositories; or adopters ask for a Marketplace listing.
