# Starting a branch

Every ADP skill that starts a branch for its work follows this file. Its inputs are the write plan's `commit`, the ticket `<N>` the PR will name, and the kind the skill gives.

## 1. Use the current branch, or start one

Compare `HEAD` (`git rev-parse HEAD`) with `commit`, and check `git status`:

- **On a branch other than the default branch, `HEAD` equals `commit`, and the working tree is clean:** use the current branch, such as a fresh branch in a worktree made for this work.
- **On the default branch, or detached, with a clean working tree:** start a branch at `commit`, in place: `git switch -c <name> <commit>`.
- **Anything else,** such as uncommitted changes, `HEAD` behind or ahead of `commit`, or a branch with commits of its own: tell the developer what you found, and ask whether to use the current branch or start a new one at `commit`. Switch nothing until they answer.

If `git` can't find `commit`, run `git fetch` and try again.

## 2. Name a new branch

- **The repository's convention,** where a `CLAUDE.md` or `AGENTS.md` that covers the work gives one.
- **Otherwise,** `<N>-<kind>`, with the kind the skill gives, such as `103-spec`, `103-design`, `103-adr-<slug>` or `108-skill-version`.

ADP never reads branch names, so any convention works. Creating and managing worktrees stays with the developer or the harness.
