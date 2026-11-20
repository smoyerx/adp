# GitHub contract suite

The contract suite checks, against live GitHub, the GitHub and `gh` behaviors ADP relies on (spec §2.11 of `tools/adp/docs/changes/1-adp-cli-read-only-status-queries/spec.md`). It creates each state with `gh` and reads it back through the CLI's own GitHub reader, so it tests GitHub's behavior and the reader's queries together. It runs by hand, against a scratch repository, never in CI. The tests for the behaviors the CLI's writes rely on (#32's spec §2.11) make each write through the CLI's own GitHub writer, opening PRs included, and read it back through the reader and `gh`, so they test the mutations too. #54's spec §2.11 adds three: a sub-issue created with its parent in one request, a blocked-by dependency that shows on both issues, and the heading anchors of GitHub's render of a `design.md`, which the render test commits to a branch of its own and reads through the CLI's own request, deleting the branch afterwards. #123's design adds one: a PR's head repository, and the list of files at its head from the trees API, which `adp check` reads for ADR files. #86's spec §2.10 adds one: an issue created with a title, a body and no label, in a repository with issue templates, has exactly that body and no labels.

## Setup

Done once, by a person with admin rights on the scratch repository. The suite checks each step before any test runs, and stops with a message naming the step that's missing. It never changes the repository's settings itself.

Below, `R` is the scratch repository, such as `smoyerx/adp-scratch`. Use a repository that holds nothing of value: the suite creates issues in it on every run.

1. **Make it public,** so rulesets apply on GitHub Free:

    ```bash
    gh repo edit "$R" --visibility public --accept-visibility-change-consequences
    ```

2. **Create ADP's labels:**

    ```bash
    gh label create adp:change -R "$R" -c 5319e7 -d "ADP change ticket (full lifecycle)"
    gh label create adp:quickfix -R "$R" -c 0e8a16 -d "ADP quickfix ticket (fast path)"
    ```

3. **Add the stub `adp-check` workflow** on the default branch, as `.github/workflows/adp-check.yml`. It passes a PR whose description has exactly one valid `ADP-Ticket:` line, and fails otherwise:

    ```yaml
    name: adp-check
    on:
      pull_request:
        types: [opened, edited, synchronize, reopened]
    jobs:
      adp-check:
        runs-on: ubuntu-latest
        steps:
          - name: Check ADP-Ticket field
            env:
              BODY: ${{ github.event.pull_request.body }}
            run: |
              n=$(printf '%s\n' "$BODY" | grep -ciE '^ADP-Ticket:' || true)
              ok=$(printf '%s\n' "$BODY" | grep -ciE '^ADP-Ticket: *(#[1-9][0-9]*|none) *$' || true)
              if [ "$n" = 1 ] && [ "$ok" = 1 ]; then echo PASS; else echo "FAIL: lines=$n valid=$ok"; exit 1; fi
    ```

4. **Add a ruleset requiring `adp-check`** on the default branch, with no bypass actors:

    ```bash
    gh api -X POST "repos/$R/rulesets" --input - <<'EOF'
    {
      "name": "require adp-check",
      "target": "branch",
      "enforcement": "active",
      "conditions": {"ref_name": {"include": ["~DEFAULT_BRANCH"], "exclude": []}},
      "bypass_actors": [],
      "rules": [{"type": "required_status_checks",
        "parameters": {"strict_required_status_checks_policy": false,
          "required_status_checks": [{"context": "adp-check"}]}}]
    }
    EOF
    ```

5. **Create the suite's token:** a fine-grained personal access token with access to the scratch repository only, and these repository permissions:

    | Permission | Access | Why |
    |---|---|---|
    | Issues | Read and write | create, edit, link and close issues |
    | Contents | Read and write | read the stub workflow; create and delete the PR tests' and the render test's branches and files, read the render, and merge the PR tests' PRs |
    | Pull requests | Read and write | open, edit, merge and close the PR tests' PRs |
    | Actions | Read | list the stub `adp-check`'s runs |
    | Administration | Read | read the ruleset's bypass actors |
    | Metadata | Read | required by GitHub |

    It's separate from the CLI's own token, which only reads. Later tests that need more permissions add them to this table.

6. **Add a second assignable user,** so the assign tests can check that assigning keeps the issue's other assignees. Invite a second GitHub account as a collaborator with at least Triage access, then accept the invitation from that account:

    ```bash
    gh api -X PUT "repos/$R/collaborators/<login>" -f permission=triage
    ```

    The token needs no new permission: Issues (read and write) covers assignments, and reading the token's own login needs none.

7. **Add issue templates** on the default branch, so the capture test can check that an issue created through the API ignores them. Merge, by a PR whose description is the one line `ADP-Ticket: none`, these three files in `.github/ISSUE_TEMPLATE/`:

    `bug.yml`, an issue form whose `labels` names a label step 2 created:

    ```yaml
    name: Bug
    description: Report a bug
    labels: ["adp:quickfix"]
    body:
      - type: textarea
        id: what
        attributes:
          label: What happened
        validations:
          required: true
    ```

    `feature.md`, a Markdown template:

    ```markdown
    ---
    name: Feature
    about: Suggest a feature
    labels: adp:change
    ---

    Describe the feature.
    ```

    `config.yml`, which turns off blank issues in GitHub's web form:

    ```yaml
    blank_issues_enabled: false
    ```

    This step is done by hand, once, like the others: the ruleset from step 4 stops the suite from pushing to the default branch, and the suite never changes the repository's settings. Automating it is a gap, which #51 covers.

## Running

Needs `gh` 2.103.3 or later and Go. From `tools/adp`:

```bash
ADP_SCRATCH_REPO=smoyerx/adp-scratch ADP_SCRATCH_TOKEN=<the token> \
  go test -count=1 -timeout 15m -tags contract -v ./internal/contract/...
```

A run takes about 9 minutes, most of it in the PR tests, which wait for the stub `adp-check` to run after each edit, and to pass before merging, for GitHub to record each cross-reference, and for it to close the issues a merged PR's closing-keyword phrases name. The stub workflow, not the real `adp check`, is what runs in the scratch repository: these tests check GitHub's behavior, which the real workflow relies on.

`ADP_SCRATCH_REPO` is `owner/name`, or `host/owner/name` for a host other than github.com. The suite gives `gh` the token through `GH_TOKEN`, so your own `gh` login isn't used.

A failing test logs the raw GraphQL responses it got beside the facts it expected, so a reader bug and a change in GitHub's behavior can be told apart.

## Hygiene

- Each test makes its own issues, captures their numbers from `gh`'s output, and never assumes them.
- Every issue a test creates is closed as *not planned* when the test ends, pass or fail. GitHub doesn't let a token delete issues, so they stay, closed.
- Every PR a test opens is closed when the test ends if it's still open, and its branch is deleted. Merged PRs stay, with their one-line files under `contract/` on the default branch.
- Each run's titles start with `adp-contract <unix time>:`, so leftovers from an interrupted run can be found and closed by hand.
