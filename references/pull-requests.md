# Opening a pull request

Every ADP skill that opens a PR follows this file. The skill never opens a PR itself, with `gh pr create` or any other way. It runs `adp pr`, which writes the PR's `ADP-Ticket:` field and refuses a PR that would break ADP's rules. A PR is a draft that a human reviews and merges, so opening one needs no confirmation of its own.

Follow [`cli.md`](cli.md) for every call.

## 1. Which ticket the PR names

A PR names exactly one ticket in its `ADP-Ticket:` field, chosen by what the PR does:

| PR | `--ticket` |
|---|---|
| Implementation | Its slice or quickfix ticket |
| ADR recorded on the fast path, or a quickfix's founding-document amendment | Its quickfix ticket |
| Spec, design, any later amendment to the spec or design, including one `implement` proposes, and an ADR for the change | The change ticket |
| Work outside ADP, such as dependency bumps, CI tweaks and small edits made without an ADP skill, whether or not an issue outside ADP describes it | `none` |

Work that spans two slices is split into one PR per slice. If an issue outside ADP describes the work, the PR's description mentions the issue, and a person closes it by hand.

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

- **Commit messages** on the branch have no closing-keyword phrase, and no `ADP-Ticket:` line or other ADP metadata line. Merging can bring the messages to the default branch, where GitHub closes an issue that a phrase names, and neither `adp pr` nor `adp check` reads them. The PR's description holds the `ADP-Ticket:` field, and ADP reads it only there. Before pushing, read the messages of the branch's commits that aren't on the default branch, and reword any unpushed commit that breaks a rule, with `git commit --amend` or `git rebase`. Never force-push to reword one that's already on GitHub: tell the developer which commit it is, and what it has.

## 3. Push, then open the PR

`adp pr` opens the PR from the current branch, and never pushes. Push the branch first, then open the PR, passing the body on standard input:

```bash
git push -u origin <branch>
adp pr --ticket <N|none> --title "<title>" --body-file - --json --skill-version {{adp-version}} <<'EOF'
<body>
EOF
```

Add `--draft` for a draft PR. On exit 0, the `result` gives the PR's `number` and `url`. Report both.

## 4. When `adp pr` refuses

An `error` with `code` `pr-refused` means **no PR was opened**. `error.reasons` lists every reason found, each with a `code`, a `message` and a `hint`. Fix each one, then run `adp pr` again:

- **`closing-keyword`:** reword the phrase in the title or the body, as in step 2. The message says which phrase and where it is.
- **`adp-ticket-line`:** remove the `ADP-Ticket:` line from the body.
- **`pr-names-non-issue`, `pr-names-closed`:** the ticket given is wrong. Check it against step 1. If the right ticket is unclear, ask the developer.
- **`pr-names-outside-adp`:** the issue given is outside ADP. If the work was done outside ADP, use `none`, and mention the issue in the description. Otherwise ask the developer, since the ticket may have lost its label.
- **`not-pushed`:** push the branch, then run `adp pr` again.
- **`default-branch`** or **`detached-head`:** the work isn't on a branch of its own. Tell the developer, and ask before creating or switching branches. A new branch starts at `HEAD`, so it carries the commits, and is named following [Name a new branch](branches.md#2-name-a-new-branch).

Never open the PR another way to get around a refusal, and never ask the developer to. Any other `error` has only a `message`: follow cli.md's [Errors](cli.md#errors).

## 5. Check the PR

Every ADP PR runs the `adp check` CI check. It fails a PR whose `ADP-Ticket:` field isn't valid, whose title or description has a closing-keyword phrase, whose `design.md` doesn't fit the slice format, or whose ADR files aren't valid: an added ADR named for a ticket other than the one the PR names, or with a slug another ADR named for that ticket has, and an ADR whose frontmatter doesn't parse or whose `superseded_by` names no ADR. On every PR, it also fails when the repository's committed ADP skills and install script aren't exactly what the running `adp` would install. `adp pr` guards the field and the phrases when it opens a PR, but a later `gh pr edit` skips that guard. So run the same check yourself, following [Calling the CLI](cli.md#calling-the-cli):

- once a PR that changes a `design.md`, or adds or changes an ADR, is open, and after each later push that changes one;
- after any `gh pr edit` of a PR's title or description.

```bash
adp check <PR> --json --skill-version {{adp-version}}
```

It reads the PR's head on GitHub, so push first. It exits 1 when the check fails, with the result still printed.

- **`passed` is true:** done.
- **`passed` is false:** fix each entry in `failures`, by a commit and a push or by editing the title or description, and run it again. For `design-invalid`, follow [When `adp check` fails `design.md`](slicing.md#4-when-adp-check-fails-designmd). For any other code, follow its hint.
- **An `error`:** follow [Errors](cli.md#errors).

Never open another PR, or change the PR's `ADP-Ticket:` field by hand, to get around a failure.
