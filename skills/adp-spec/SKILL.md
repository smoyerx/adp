---
name: adp-spec
description: "Starts an ADP change from an issue: after one confirmation, it makes the issue the change ticket, and it writes spec.md in the spec PR. Use it when someone wants to start an issue as a change on the full flow, or write or draft its spec. Also use it when someone asks to change a spec that has merged: it says how to amend it. For work that has no issue yet, use adp-capture first."
license: MIT
compatibility: Requires adp CLI.
metadata:
  adp-version: "{{adp-version}}"
---

# adp-spec

Starts a change on ADP's full flow: a change ticket labeled `adp:change`, then `spec.md` in its change folder, in one PR naming the ticket. The skill takes an open issue outside ADP, whoever filed it, or an open change ticket that is still Specifying. It never creates an issue. It writes to GitHub only through `adp spec --apply`, after the developer confirms the write, and opens the PR only through `adp pr`. The apply run works the write plan out again from current state, and writes only if it still holds.

Nothing is written to the tracker before step 3's confirmation. So work that turns out to fit the fast path leaves its issue outside ADP, with no change ticket to abandon.

This skill requires the `adp` CLI at version **{{adp-version}}**.

## 1. Check the input

The work starts from an issue: the number the developer gives, or the issue the conversation already names. Run `adp spec <N> --json --skill-version {{adp-version}}` (`<N>` may have a leading `#`), following [Calling the CLI](references/cli.md#calling-the-cli). With no issue, run it without `<N>`.

- **An `error`:** follow [Errors](references/cli.md#errors).
- **`reports`:** give each report's message and hint, following [Reporting](references/cli.md#reporting), and stop. Nothing has changed. These are:
    - a change whose spec has merged (`spec-merged`), which is how a merged spec is amended: by a normal PR naming the change ticket, opened with `adp-pr`, not by this skill;
    - a quickfix or slice ticket (`spec-adp-ticket`);
    - a closed issue (`spec-closed`);
    - no issue given (`no-issue`). Say that the work needs an issue, and that `adp-capture` writes one from the conversation. Don't draft one here.
- **A null `folder` and no report:** the input isn't taken. Report each finding with its hint, and stop.
- **`warnings`:** name each one, following [Reporting](references/cli.md#reporting), and ask the developer whether to continue. If they don't, stop. Nothing has changed.
- **Otherwise, continue.** Keep the write plan's `writes`, the issue's `title` and `body`, and the `commit`. If the write plan also has findings, such as an open PR that names the issue, report them too. Adopting the issue is still the write.

## 2. Interview

Follow [the `spec` interview](references/interviewing.md#spec) in `interviewing.md`.

1. **Check the fast path first.** If the work is one ticket's worth with no decision that passes the ADR tests, suggest `adp-quickfix <N>` instead, and say why. The developer decides. If they take it, stop: nothing has been written.
2. **Interview on the problem and the behavior:** who it's for, what they can do afterward, what's out of scope, and how anyone will know it's done. Start from the issue's `title` and `body` in the write plan. Ask only what they and the codebase don't answer.

Which project the change belongs to can wait until step 4. The ticket doesn't need one.

## 3. Confirm, then apply

Follow [`references/writes.md`](references/writes.md).

- **Adopting #N (an issue outside ADP):** show the write, "add adp:change to #N", and the change folder's name, the last part of `folder`. Say that the name comes from the issue's title and is permanent, even if the title is edited later. If the title needs changing, the developer changes it on GitHub first: then run step 1's write plan again, and show the new name. Ask the developer to confirm the write. Once they confirm, run `adp spec <N> --apply --adopt --json --skill-version {{adp-version}}`. The issue's title and body stay as they are.
- **A change ticket that is Specifying:** there's no write. It's already the ticket, so skip to step 4.

On exit 0, report the write made, with the ticket's number and the result's `folder_name`. On `write-plan-changed` or `write-failed`, follow [writes.md](references/writes.md#4-when-the-apply-run-doesnt-write).

## 4. Write `spec.md`

With the change ticket's number, `<N>`:

1. **Settle the project** once the interview shows where the bulk of the work lands. A project is a directory with its own `devdocs/`, given by its path relative to the repository root, such as `libs/payments`. Repository-wide work belongs to the root project, `.`, which is often a repository's only one. The developer decides.
2. **Find the folder.** Run `adp spec <N> --project-path <path> --json --skill-version {{adp-version}}`, with `.` for the root project. It writes nothing for a ticket that is now Specifying. The change folder is its `folder`. If it gives `devdocs-missing`, say that this PR creates `<devdocs>`. If it gives a report or an error, give it and stop.
3. **Start a branch.** Follow [`references/branches.md`](references/branches.md), with the write plan's `commit` and the kind `spec`.
4. **Write `<folder>spec.md`,** in that folder and nowhere else. It's the *what*, for whoever owns the problem, with no frontmatter. It opens with the title `# Spec: <title>`, with the change ticket's title, followed directly by Intent, with no opening paragraph. Then three sections, and a fourth, Scenarios, when it has one:
    - **Intent:** the problem, the proposed outcome, the affected users and systems, the constraints, and the open questions. Start from the issue's `body`, and refine it with the interview.
    - **Specification:** the externally visible behavior, as user stories or scenarios, in the glossary's terms.
    - **Scenarios,** optional: the behavior as test cases, for a change whose behavior can be checked case by case. Leave it out when there's nothing to check that way.
        - **Rows,** in tables, each with an id, a starting state, an action and the expected result, such as `| P3 | A cart with one item | Pay with the test card | 200, and the order is paid |`.
        - **A base state,** stated once at the top of the section, that rows start from or change. Follow `interviewing.md`'s note on scenarios that share a starting state.
        - **How each row is checked,** stated at the top of the section or for each table: an automated test named by the row's id, or by review.
        - **Ids are permanent** once the spec merges. A later spec builds on an earlier spec's rows, or replaces one, by its id.

        The acceptance criteria can point to the rows rather than restate them, such as "every automated row in Scenarios is a passing test, named by its id".
    - **Acceptance criteria:** how anyone can tell the change as a whole is done. Give this section a level-2 heading named `Acceptance criteria`, optionally numbered, such as `## 4. Acceptance criteria`. `adp-closeout` reads that section and asks a human to confirm it before closing the change.
5. **Add the glossary terms** the interview settled, following [Terms and the glossaries](references/interviewing.md#2-terms-and-the-glossaries), in the same branch.

Until the spec PR merges, moving the folder to another project is an ordinary edit to the PR: run *Find the folder* again with the new project path. Once it merges, the folder never moves.

## 5. Open the PR

Commit `spec.md` and the glossary changes. Follow [`references/pull-requests.md`](references/pull-requests.md), with `--ticket <N>`. The description summarizes the change and names its project.

## 6. Hand off

Give the change ticket's number and the PR's number and URL. Then say:

- The spec is approved when the PR merges. A reviewer can ask for the folder to move to another project before then.
- Once it merges, the change is Designing, and its next step is `adp-design` on the change ticket.
- To change the spec after it merges, open a normal PR naming the change ticket, with `adp-pr`.
