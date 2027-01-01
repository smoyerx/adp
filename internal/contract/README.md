# GitHub contract suite

The contract suite checks, against live GitHub, the GitHub and `gh` behaviors ADP relies on (spec §2.11 of `devdocs/changes/1-adp-cli-read-only-status-queries/spec.md`). It creates each state with `gh` and reads it back through the CLI's own GitHub reader, so it tests GitHub's behavior and the reader's queries together. It runs in the remote tier, in a throwaway repository that a remote run creates and sets up for it, and deletes afterwards. The tests for the behaviors the CLI's writes rely on (#32's spec §2.11) make each write through the CLI's own GitHub writer, opening PRs included, and read it back through the reader and `gh`, so they test the mutations too. #54's spec §2.11 adds three: a sub-issue created with its parent in one request, a blocked-by dependency that shows on both issues, and the heading anchors of GitHub's render of a `design.md`, which the render test commits to a branch of its own and reads through the CLI's own request, deleting the branch afterwards. #123's design adds one: a PR's head repository, and the list of files at its head from the trees API, which `adp check` reads for ADR files. #86's spec §2.10 adds one: an issue created with a title, a body and no label, in a repository with issue templates, has exactly that body and no labels. #301's spec §3.3 adds two: a successful `adp-check` commit status, posted through the CLI's writer, makes a PR with no result mergeable, and a failed `adp-check` run on the same commit still blocks it. #301's design adds one: the reads `adp pass-old-prs` decides from, which are a PR's merge base, the installed entries at its head and its merge base, and the results named `adp-check` on its head, a check run and a commit status. #321 adds one: a merge queue takes no PR whose required `adp-check` failed, and merges one that passed, though the check's job is skipped on the queue's `merge_group` event. It needs a public throwaway repository, and is skipped in a private one.

## How a run sets it up

A remote run creates the throwaway repository and sets it up as the suite needs, with no step by hand: ADP's labels, the stub `adp-check` workflow, a ruleset requiring `adp-check` with no bypass actors, and the issue templates. Two members of the test organization are assignable in it: the machine user and the human member, whose logins `ADP_ASSIGNEES` gives. [adp-remote's README](../../cmd/adp-remote/README.md) has the steps, in What a run sets up, and the one-time setup of the test organization.

The suite checks the setup before any test runs, in `setup.go`, and stops with a message naming what's missing. A run reports that as an infrastructure failure, not a test failure.

## Running

It runs in remote runs, started from `adp-remote.yml`: weekly on the default branch, with an alert issue when that fails, on PRs that change this directory, and on demand. [adp-remote's README](../../cmd/adp-remote/README.md) has the details, in When it runs. On demand, from the home repository, for any of its commits:

```bash
gh workflow run adp-remote.yml -f commit=<full sha> -f suites=contract
```

The result is the check `adp-contract` on that commit. A run takes about 7 minutes on the runner, most of it in the PR tests, which wait for the stub `adp-check` to run after each edit, and to pass before merging, for GitHub to record each cross-reference, and for it to close the issues a merged PR's closing-keyword phrases name. The stub workflow, not the real `adp check`, is what runs in the throwaway repository: these tests check GitHub's behavior, which the real workflow relies on.

The suite reads its repository and token from its environment, which the run sets: `ADP_TEST_REPO` (`owner/name`, or `host/owner/name` for a host other than github.com), `ADP_TEST_TOKEN`, `ADP_ASSIGNEES` (the machine user's login, then the human member's) and `ADP_THROWAWAY_VISIBILITY`. It gives `gh` the token through `GH_TOKEN`. It needs `gh` 2.103.3 or later and Go. Each `gh` invocation and each request of its own clients backs off and retries when GitHub rate-limits it, as `cmd/adp-remote/README.md`'s Rate limits says.

A failing test logs the raw GraphQL responses it got beside the facts it expected, so a reader bug and a change in GitHub's behavior can be told apart.

## Hygiene

- Each test makes its own issues, PRs and branches, captures their numbers from `gh`'s output, and never assumes them.
- What a test creates stays when it ends: the run deletes the repository.
- No test cleans up: each reads only what it created, so nothing a test leaves changes a later one. A test that came to rely on a fresh state would clean up only what a later test in the same run would see.
