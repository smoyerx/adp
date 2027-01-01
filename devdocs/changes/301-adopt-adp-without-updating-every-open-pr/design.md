# Design: Adopt ADP without updating every open PR

A new command, `adp pass-old-prs`, reads every open PR, sorts each one into "pass" or "skip, with a reason" by a pure function, and with `--apply` posts a commit status named `adp-check` on each PR to pass. It has its own small result, rather than using the write plans that skills confirm, because it names no writes and carries on after a failure (ADR-301-pass-every-pr-that-qualifies). GitHub's behavior is proven first, in the contract suite, and the adoption steps change only once a release has the command.

## Design

### Which PRs pass

- **`internal/rules` gains one pure function** that takes the facts read about each open PR and gives, for each, a pass or one skip reason. The command calls it with and without `--apply`, so both runs follow the same rule.
- **The first reason that applies is given,** in the order of the table in the spec's §2.2: skills on the branch, a changed file that ADP installs, an `ADP-Ticket:` line, then the result already on the latest commit.
- **"ADP skills" means what `adp check` means by it:** any `adp-*` entry in `.agents/skills/`. The two share the code that decides it.
- **An `ADP-Ticket:` line** is any that `grammar.ParseTicketLine` doesn't report as missing.
- **The skip reasons are a catalogue** of codes and hints, like `CheckFailures`, and `Codes()` includes them:

    | Code | The PR |
    |---|---|
    | `has-skills` | Has ADP skills on its branch |
    | `changes-installed-files` | Changes a file ADP installs |
    | `has-ticket-line` | Has an `ADP-Ticket:` line |
    | `already-passes` | Has a passing `adp-check` on its latest commit |
    | `check-failed` | Has a failed `adp-check` there |
    | `check-running` | Has an `adp-check` still running there |

### A changed file that ADP installs

**The command compares two commits:** the PR's head, and its merge base, the commit where the branch left its base. The ADP entries in `.agents/skills/` and `.claude/skills/`, and `.adp/install.sh`, must be the same in both, by name, mode and hash. A difference is a change.

It doesn't use the PR's list of changed files. For a renamed file, GitHub's GraphQL list gives only the new path. A PR that moved every ADP skill elsewhere would look like one that never had them, and its pass would let it remove them from the default branch. Comparing commits also has no limit on how many files a PR changes. `adp check` has no such gap, since it compares the head with what `adp install` writes.

### What it reads

`model.Source` gains the reads below. All of them ask the repository itself, never a fork: GitHub keeps every PR's head commit there, so a PR whose fork was deleted is read like any other.

1. **The default branch's paths,** with the existing `Tree`. With no ADP skill among them, the command refuses, and says to merge the adoption PR first.
2. **Every open PR,** with the existing paged `OpenPRs`, which gains the title, the head commit and the base commit. Nothing filters by base branch, draft or fork.
3. **The installed entries at each head,** many PRs to a GraphQL query. The entries of the three directories are enough: a skill's directory entry has the hash of everything in it.
4. **For each PR with no ADP skills, its merge base,** from REST's compare endpoint. The request asks for the second page with one commit a page, which leaves out the file list. Then the entries at the merge bases, read as in step 3.
5. **For each PR that would still pass, its results named `adp-check`:** the latest check runs, from REST's check-runs endpoint filtered by that name, and the commit status, from GraphQL.

A failed read ends the command with an error and no list, as in every other command. With `--apply`, every read comes before the first post.

**How results combine.** For each app, only its newest check run counts, as the contract suite already shows for a rerun check. With the commit status, if there is one:

- any that hasn't finished gives `check-running`;
- otherwise, any that didn't pass gives `check-failed`;
- otherwise, any at all gives `already-passes`.

A check run passes with the conclusion success, skipped or neutral, which are what GitHub accepts for a required check.

### Posting a pass

- **`model.Writer` gains `PostStatus`,** which posts a successful commit status with a name and description on a commit. GitHub has no GraphQL mutation for this, so `github.Writer` gains the REST client that the source already has.
- **The commit is the head that was read.** If someone pushes meanwhile, the pass stays on the old commit, and the new one needs its own result.
- **The description** is "Not a run of adp check: this PR is from before ADP was adopted", within GitHub's 140 characters.
- **Passes are posted one at a time, by PR number.** A failure is recorded and the run goes on. Nothing is retried, since running the command again posts only what's missing.
- **On a 403 or 404,** which is how GitHub refuses a login without access, the message adds that posting needs write access to the repository. A rate limit's 403 keeps GitHub's own message.

This doesn't go through `plan.Write` and `plan.Apply`, which name writes and stop at the first failure.

### Output

- **Text:** the PRs to pass, or passed, each with its number and title; then any that failed, with why; then those skipped, grouped by reason, with the reason's hint once per group. With no PR to pass, it says so.
- **`--json`,** described in a new `internal/reference/pass-old-prs.yaml`:
    - `applied`: whether this was an apply run;
    - `passes`: each PR to pass, or passed, with its number, title and commit;
    - `failed`: each PR whose pass couldn't be posted, with the message; always empty without `--apply`;
    - `skipped`: each PR skipped, with its number, title, code and hint.
- **Exit status:** 1 when any pass failed to post, with the result still printed, as `adp check` does. Skipped PRs don't change it.

### `adp check`

Only the hint of `skills-not-installed` changes. It gives both reasons for having no skills, as the spec's §2.4 says, and stays free of anything about one CI system. What passes and fails is unchanged.

### The runner App

The contract suite posts real statuses, so the runner App needs one more repository permission, **Commit statuses: Read and write**. The organization's owner adds it in the App's settings and accepts it for the test organization **before S1's PR runs the suite**. S1 adds it to `RunnerPermissions` and to the one-time setup in `cmd/adp-remote/README.md`. Runs of other commits aren't affected by the extra permission. The App reaches only the test organization, where it can already write contents.

### `docs/install.md`

The steps after the adoption PR merges become the spec's §2.5: pass the PRs already open, then require the check from any source. S3 checks what GitHub's settings page selects by default when it writes that step, in both rulesets and branch protection rules. The example version moves to the release that has the command.

## Test seams

- **The CLI's command tests, in the local tier,** are the main seam: rows P1 to P15, Q1 to Q5 and G1 run the real command against the existing fake `Source` and `Writer`. The fake gives each PR its entries at the merge base and at the head, and its results, so the rule is tested rather than assumed. A row beyond the spec's covers the rename: a PR that moves every ADP skill elsewhere is skipped as `changes-installed-files`.
- **The GitHub reader's and writer's own tests** cover the requests and paging, including Q5's second page, and the 403 and 404 messages.
- **The contract suite:**
    - G2 commits with `[skip ci]` in the message, so the stub `adp-check` doesn't run and the PR starts blocked with no result. It then posts through the CLI's writer.
    - G3 posts the pass on the branch's commit first, then opens a PR that the stub fails, so the failed run arrives after the pass.
    - S2 adds one test of the new reads: a merge base, the installed entries at two commits, and results from both a check run and a commit status.
- **By-hand gaps:** G4 and G5, as the spec says. The contract suite has no fork, so passing a fork's PR is tested only with the fake. While designing this, a fork PR's head tree and merge base were read from the base repository on GitHub, but no status was posted on one.

## Slices

### S1: A posted pass satisfies a required adp-check

- **Delivers:** `PostStatus` in `model.Writer` and `github.Writer`, and the contract tests that show GitHub accepts its status for a required `adp-check`, and still blocks on a failed run. S2 posts through it, so its inputs are the commit, the name and the description, and its errors say when the login lacks access. Also the runner App's permission in `RunnerPermissions` and the README. The owner grants that permission before this slice's PR runs the suite.
- **Acceptance:** rows G2 and G3 pass in a remote run; the writer's tests cover the request and the 403 and 404 messages.
- **Blocked by:** none

### S2: adp pass-old-prs passes PRs from before adoption

- **Delivers:** the command, without and with `--apply`, in text and `--json`; the reads and the rule behind it; its skip reasons in the catalogue; its reference YAML; and the new hint in `adp check`.
- **Acceptance:** rows P1 to P15, Q1 to Q5 and G1 pass, with the rename row; the contract test of the new reads passes in a remote run.
- **Blocked by:** S1

### S3: The adoption steps pass the PRs already open

- **Delivers:** `docs/install.md` as the spec's §2.5 says, and the Run rows seen in a temporary public repository that the maintainer creates and deletes afterward. **It waits for a published release that has the command,** which the maintainer cuts once S2 has merged. ADP doesn't track that wait, so the ticket shows as Ready to start before the release is out.
- **Acceptance:** rows G4 and G5 are seen to hold with that release, and the PR records each result in words; row G6 holds on review.
- **Blocked by:** S2
