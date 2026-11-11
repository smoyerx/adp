# Opening a pull request

Every ADP skill that opens a PR follows this file. The skill never opens a PR itself, with `gh pr create` or any other way. It runs `adp pr`, which writes the PR's `ADP-Ticket:` field and refuses a PR that would break ADP's rules. A PR is a draft that a human reviews and merges, so opening one needs no confirmation of its own.

Follow [`cli.md`](cli.md) for every call: run the version check first, always pass `--json`, and read [`adp-json/common.yaml`](adp-json/common.yaml) and [`adp-json/pr.yaml`](adp-json/pr.yaml).

## 1. Which ticket the PR names

A PR names exactly one ticket in its `ADP-Ticket:` field, chosen by what the PR does:

| PR | `--ticket` |
|---|---|
| Implementation | Its slice or quickfix ticket |
| ADR recorded on the fast path | Its quickfix ticket |
| Spec, design, any later amendment to the spec or design, including one `implement` proposes, and an ADR for the change | The change ticket |
| Work outside ADP, such as dependency bumps, CI tweaks and other chores nobody needs to track | `none` |

Work that spans two slices is split into one PR per slice. Anything that needs tracking gets a ticket, never `none`.

## 2. Write the title and the body

- **The title** stands on its own and says what the PR does.
- **The body** is the PR's description, for reviewers. Don't write a `## Metadata` section or an `ADP-Ticket:` line: `adp pr` adds both from `--ticket`.
- **No closing-keyword phrase,** in the title or the body. A closing-keyword phrase is a form of close, fix or resolve, then an optional colon, then only spaces, newlines, `` ` ``, `*` or `_`, then an issue reference such as `#10`, `owner/repo#10` or an issue's URL. GitHub closes the issue when a PR with one merges, wherever it appears: in prose, in backticks, in a code block or in an HTML comment. ADP tickets are closed only by `closeout` or `abandon`, so ADP never uses one. Reword instead:

    | Instead of | Write |
    |---|---|
    | `` `closeout` can close #10 `` | `` `closeout` closes ticket 10 once its work is complete `` |
    | `Fixes #12` | `Part of the work on #12`, or name it in `--ticket` |
    | `Resolves the bug in #7` | `Addresses the bug reported in #7` |

    `adp pr` matches more broadly than GitHub does, on purpose. If it refuses a phrase that GitHub wouldn't act on, reword it anyway.

## 3. Push, then open the PR

`adp pr` opens the PR from the current branch, and never pushes. Push the branch first, then open the PR, passing the body on standard input:

```bash
git push -u origin <branch>
adp pr --ticket <N|none> --title "<title>" --body-file - --json <<'EOF'
<body>
EOF
```

Add `--draft` for a draft PR. On exit 0, the `result` gives the PR's `number` and `url`. Report both.

## 4. When `adp pr` refuses

An `error` with `code` `pr-refused` means **no PR was opened**. `error.reasons` lists every reason found, each with a `code`, a `message` and a `hint`. Fix each one, then run `adp pr` again:

- **`closing-keyword`:** reword the phrase in the title or the body, as in step 2. The message says which phrase and where it is.
- **`adp-ticket-line`:** remove the `ADP-Ticket:` line from the body.
- **`pr-names-non-issue`, `pr-names-closed`, `pr-names-outside-adp`:** the ticket given is wrong. Check it against step 1. If the right ticket is unclear, ask the developer.
- **`not-pushed`:** push the branch, then run `adp pr` again.
- **`default-branch`** or **`detached-head`:** the work isn't on a branch of its own. Tell the developer, and ask before creating or switching branches.

Never open the PR another way to get around a refusal, and never ask the developer to. Any other `error` has only a `message`: follow cli.md's [Errors](cli.md#errors).
