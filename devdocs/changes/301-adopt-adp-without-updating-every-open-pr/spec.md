# Spec: Adopt ADP without updating every open PR

## 1. Intent

### Problem

When a repository adopts ADP and makes `adp-check` a required check, every PR that was already open needs its branch updated before it can merge, even one that has nothing to do with ADP. #288's spec gives this as an adoption step (§2.6, step 8).

There are two causes:

- **An untouched PR has no result.** The check runs only when a PR is opened, edited or pushed to. A PR that nobody has touched since adoption has no `adp-check` result, so a required check leaves it waiting.
- **Its branch has no ADP skills.** Once something does start the check, it fails, because the branch was made before the skills were committed.

A solo developer or a very small team can update every PR. A medium or large team with many PRs in progress won't, and that would keep them from adopting ADP.

### Proposed outcome

- **A PR that nobody touches after adoption needs no update.** The owner runs one command, once, and those PRs can merge.
- **A pre-ADP PR that gets more work needs one update.** Whoever is working on it merges the default branch into it, once, and the check's failure says so.
- **The check still protects the default branch.** A PR that would leave it with skills that don't match the pinned `adp` still fails.

This is narrower than #301's outcome, which says that nobody updates any of those PRs' branches. Updating the ones still being worked on avoids a fallback for every CI system and tool (§2.6).

### Affected users and systems

- **Repository owners,** who adopt ADP and make the check required.
- **Authors of PRs that were open at adoption.**
- **The `adp` CLI:** a new command, and one message of `adp check`.
- **`docs/install.md`,** the adoption steps.

### Constraints

- **Rely only on GitHub behavior that's documented and stable.** Nothing depends on when GitHub refreshes a PR's test merge with its base, which GitHub does less often [since February 2026](https://github.blog/changelog/2026-02-19-changes-to-test-merge-commit-generation-for-pull-requests/).
- **One rule for every setup:** any CI system, and any tool that pins `adp`.
- **Leave nothing behind.** Adopting adds no configuration file, extra workflow or exemption that a repository keeps.

### Open questions

None.

## 2. Specification

### 2.1 Which PRs qualify

A **pre-ADP PR** is an open PR whose branch, at its latest commit, has no ADP skills in `.agents/skills/`. The command's name says "old PRs" for short.

A pre-ADP PR **qualifies** for a pass when both of these also hold:

- **It changes none of the files ADP installs:** the ADP skills in `.agents/skills/`, their links in `.claude/skills/`, and `.adp/install.sh`. Adding or deleting one is a change. Merging a PR that changes none of them leaves the default branch's copies as they were.
- **Its description has no `ADP-Ticket:` line,** valid or not. A PR with one is ADP work, which the check exists for.

Drafts count, and so do PRs from forks and PRs that target any branch. A stacked PR can be retargeted to the default branch with nobody touching it, and its pass still counts then, because a pass belongs to a commit.

### 2.2 `adp pass-old-prs`

The owner runs it from a clone of the repository, once the adoption PR has merged. No skill runs it, and CI doesn't.

**Without `--apply`,** it writes nothing. It lists the PRs it would post a pass on, and every other open PR with the reason it's skipped.

**With `--apply`,** it works the list out again from current state, and posts a pass on each PR that qualifies at that moment. It then reports each pass posted and each PR skipped, with the reason. It doesn't refuse because a PR changed since the first run. The owner confirms the rule in §2.1, not each PR, so this is an exception to ADR-32-apply-re-plans-named-writes, which the design records.

**A pass** is a successful commit status named `adp-check` on the PR's latest commit. Its description says that the PR is from before ADP was adopted, so that nobody mistakes it for a run of the check.

**It skips a PR that:**

| Reason | What it says to do |
|---|---|
| Has ADP skills on its branch | Nothing: the check runs on it as on any PR |
| Changes a file ADP installs | Update its branch, so that the check can run |
| Has an `ADP-Ticket:` line | Update its branch, so that the check can run |
| Already has a passing `adp-check` on its latest commit | Nothing |
| Has a failed `adp-check` on its latest commit | Update its branch. GitHub requires every result with that name to pass, so a pass wouldn't help |
| Has an `adp-check` still running on its latest commit | Run the command again once it finishes |

**When something goes wrong:**

- **The default branch has no ADP skills:** it refuses, and says to merge the adoption PR first.
- **Posting fails on one PR:** it carries on with the rest, reports each one that failed and why, and exits 1.
- **The login can't post statuses:** it says so, and that posting needs write access to the repository.
- **Running it again** is always safe. It posts only what's missing.

### 2.3 After a pass is posted

A pass belongs to one commit:

- **A new push** needs a new result. The check runs, and fails until the branch is updated.
- **An edit to the title or description** can also start the check on the same commit. It fails, and since both results must pass, the PR is blocked until its branch is updated.

Updating the branch once brings in the skills. From then on it's like any other PR.

### 2.4 `adp check` on a branch with no skills

The check still fails such a PR. Its hint covers both reasons for having no skills: on a pre-ADP PR, merge the default branch into it; if the repository hasn't adopted ADP yet, or the PR removed the skills, run `adp install` and commit what it writes.

What the check passes and fails doesn't change, and neither does the setup action.

### 2.5 `docs/install.md`

The adoption steps after the adoption PR merges become:

1. **Pass the PRs that were already open:** run `adp pass-old-prs`, read the list, then run it with `--apply`. `adp-check` isn't required yet, so nothing is blocked meanwhile.
2. **Make `adp-check` a required check, accepting it from any source.** If the rule accepts it only from GitHub Actions, the posted passes don't count. The step says what GitHub selects by default and what to select. It also says that an owner who wants only GitHub Actions accepted can change it once the pre-ADP PRs have merged or closed.

This replaces #288's spec §2.6, steps 7 and 8. The page also says:

- **A team can wait between merging and requiring the check,** and announce the date, so that more pre-ADP PRs merge first. It then runs the command just before requiring the check.
- **A pre-ADP PR that gets more work** needs the default branch merged into it, once, with the command to do it.
- **What that failure looks like in each setup.** The job can fail before `adp check` runs, such as when the setup action finds no skills or a tool finds no pin for `adp`. A CI system that reads its configuration from the PR's branch may not run at all. The answer is the same in each case.

### 2.6 Out of scope

- **A fallback for a branch with no skills,** such as using the default branch's `adp` version. Each CI setup and each pinning tool would need its own, and a CI system that reads its configuration from the PR's branch would never reach it.
- **Checking GitHub's test merge of a PR,** which depends on when GitHub refreshes it.
- **Merge queues,** which is #321, Required `adp-check` can block repositories with a merge queue.
- **Making `adp-check` required for the owner,** or running the command for them.
- **A check with another name.** The name is `adp-check`, as in `docs/install.md`.

### 2.7 `adp.md` and the glossary

This spec PR amends both. `docs/adp.md` §7 (Packaging) names the command as the one write that no skill makes, and §8 (Setup checklist) puts running it before requiring the check. The glossary gains *Pre-ADP PR*, and its *Write command* and *Apply run* entries cover the command.

## 3. Scenarios

**Base state:** a repository whose default branch has the ADP skills and `.adp/install.sh`, with `adp-check` not yet required. PR #10 was opened before adoption, targets the default branch, changes only `src/a.txt`, has no `ADP-Ticket:` line, and has no `adp-check` result.

**How each row is checked:** *Test* rows are automated tests in the local tier, named by their ids, with a stand-in for GitHub. *Contract* rows are tests in the GitHub contract suite, named by their ids. *Run* rows are seen to hold once, in a real run, by the PR that delivers them. *Review* rows are checked by review.

### 3.1 Which PRs qualify

Each row runs `adp pass-old-prs`.

| Id | Given | Expect | Checked by |
|---|---|---|---|
| P1 | Base | #10 is listed to pass; nothing is written | Test |
| P2 | #10 is a draft | Listed to pass | Test |
| P3 | #10 targets another open PR's branch, which has no ADP skills | Listed to pass | Test |
| P4 | #10 comes from a fork | Listed to pass | Test |
| P5 | #10's branch has ADP skills | Skipped: the check runs on it | Test |
| P6 | #10 adds `.adp/install.sh`, or a link `.claude/skills/adp-list` | Skipped: it changes a file ADP installs | Test |
| P7 | #10 had the skills, and deletes them all | Skipped: it changes files ADP installs | Test |
| P8 | #10 adds `.agents/skills/other/SKILL.md`, which isn't an ADP skill | Listed to pass | Test |
| P9 | #10 has an `ADP-Ticket:` line: `#5`, `none` or one that isn't valid | Skipped: it has an `ADP-Ticket:` line | Test |
| P10 | #10's latest commit has a passing `adp-check`, from a check run or a commit status | Skipped: it already passes | Test |
| P11 | #10's latest commit has a failed `adp-check` | Skipped; says to update its branch | Test |
| P12 | #10's latest commit has an `adp-check` still running | Skipped; says to run the command again | Test |
| P13 | An earlier commit of #10 has a passing `adp-check`; its latest has none | Listed to pass | Test |
| P14 | The default branch has no ADP skills | Refuses; says to merge the adoption PR first | Test |
| P15 | No open PR qualifies | Says so; exits 0 | Test |

### 3.2 Posting

Each row runs `adp pass-old-prs --apply`.

| Id | Given | Expect | Checked by |
|---|---|---|---|
| Q1 | Base | One successful status named `adp-check` on #10's latest commit; its description says the PR is from before ADP was adopted | Test |
| Q2 | Q1, then run it again | Nothing posted; #10 already passes | Test |
| Q3 | Since the first run, #10 gained an `ADP-Ticket:` line, and #11, which also qualifies, was retitled | Passes #11; skips #10 with its reason; exits 0 | Test |
| Q4 | #10 and #11 qualify, and GitHub refuses the status on #10 | Passes #11; reports #10's failure; exits 1 | Test |
| Q5 | More open PRs than GitHub returns in one page | Every one is passed or skipped with a reason | Test |

### 3.3 `adp check` and GitHub

| Id | Given | Action | Expect | Checked by |
|---|---|---|---|---|
| G1 | A PR whose branch has no ADP skills | `adp check` | Fails, as today; the hint says to merge the default branch into a pre-ADP PR | Test |
| G2 | `adp-check` is required from any source; an untouched PR has no result | Post a successful `adp-check` status on its latest commit | The PR goes from blocked to mergeable | Contract |
| G3 | As G2, with the status posted | A failed `adp-check` check run on the same commit | The PR is blocked | Contract |
| G4 | A separate repository with an open PR, before it adopts ADP | Follow `docs/install.md`'s steps from adopting to requiring the check, leaving the PR untouched | The PR can merge | Run |
| G5 | G4, with another untouched pre-ADP PR that has a posted pass | Push a commit to it, then update its branch | The check fails after the push, and passes after the update | Run |
| G6 | `docs/install.md` | Read the adoption steps | They cover §2.5, with exact commands, and cite nothing internal to ADP | Review |

G4 and G5 use a published release and an owner's settings, so they're run by hand. That's a gap to close by ADP v1.

## 4. Acceptance criteria

1. Every Test and Contract row in §3 is a passing automated test, named by its id.
2. Every Run row in §3 has been seen to hold with a published release that has the command, and a PR for this change says so.
3. `docs/install.md` covers §2.5.
4. An ADR records why `--apply` posts on every PR that qualifies, rather than on PRs the owner names.
