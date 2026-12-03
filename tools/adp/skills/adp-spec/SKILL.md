---
name: adp-spec
description: "Starts an ADP change. It checks the input through the adp CLI, interviews on the problem and the behavior, starting with whether the work fits the fast path, then, after the developer confirms, creates the change ticket or adopts an existing issue by labeling it adp:change. It writes spec.md in the change folder the CLI gives, and opens the spec PR through adp pr. Use it when someone wants to start a change, write or draft a spec, or move an issue or a quickfix's work to the full flow. Also use it when someone asks to change a spec that has merged: it says how to amend it."
metadata:
  adp-version: "{{adp-version}}"
---

# adp-spec

Starts a change on ADP's full flow: a change ticket labeled `adp:change`, then `spec.md` in its change folder, in one PR naming the ticket. The skill takes no issue, an open issue outside ADP, or an open change ticket that is still Specifying. It writes to GitHub only through `adp spec --apply`, after the developer confirms the write, and opens the PR only through `adp pr`.

Nothing is written to the tracker before step 3's confirmation. So work that turns out to fit the fast path never leaves a change ticket behind to abandon.

This skill requires the `adp` CLI at version **{{adp-version}}**.

## 1. Check the input

Run `adp spec --json --skill-version {{adp-version}}` for new work, or `adp spec <N> --json --skill-version {{adp-version}}` for an existing issue (`<N>` may have a leading `#`), following [Calling the CLI](references/cli.md#calling-the-cli).

- **An `error`:** follow [Errors](references/cli.md#errors).
- **`reports`:** give each report's message and hint, following [Reporting](references/cli.md#reporting), and stop. Nothing has changed. These are:
    - a change whose spec has merged (`spec-merged`), which is how a merged spec is amended: by a normal PR naming the change ticket, opened with `adp-pr`, not by this skill;
    - a quickfix or slice ticket (`spec-adp-ticket`);
    - a closed issue (`spec-closed`).
- **With `<N>`, a null `folder` and no report:** the input isn't taken. Report each finding with its hint, and stop.
- **`warnings`:** name each one, following [Reporting](references/cli.md#reporting), and ask the developer whether to continue. If they don't, stop. Nothing has changed.
- **Otherwise, continue.** Keep the write plan's `writes`, the issue's `title` and `body`, and the `commit`. If the write plan also has findings, such as an open PR that names the issue, report them too. Adopting the issue is still the write.

## 2. Interview

Follow [the `spec` interview](references/interviewing.md#spec) in `interviewing.md`.

1. **Check the fast path first.** If the work is one ticket's worth with no decision that passes the ADR tests, suggest `adp-quickfix` instead, and say why. The developer decides. If they take it, stop: nothing has been written.
2. **Interview on the problem and the behavior:** who it's for, what they can do afterward, what's out of scope, and how anyone will know it's done. For an existing issue, start from its `title` and `body` in the write plan. Ask only what they and the codebase don't answer.
3. **With no issue,** settle the change ticket's title before step 3. It must stand on its own, and it names the change folder for good.

The scope can wait until step 4. The ticket doesn't need one.

## 3. Confirm, then apply

Follow [`references/writes.md`](references/writes.md).

- **Creating the ticket (no issue):** run `adp spec --title "<title>" --json --skill-version {{adp-version}}`. The change folder's name is `<new number>-<slug>`, with `slug` from the result. Draft the ticket's body following [`issue-bodies.md`](references/issue-bodies.md). The Intent itself goes in `spec.md`. Show the write, the title, the body and the folder's name. Say that the slug is permanent even if the title is edited later, so the title is confirmed with the ticket. Once the developer confirms, run:

    ```bash
    adp spec --apply --create --title "<title>" --body-file - --json --skill-version {{adp-version}} <<'EOF'
    <body>
    EOF
    ```

    The CLI appends a pointer to the change folder to the body. Don't write one.

- **Adopting #N (an issue outside ADP):** show the write, "add adp:change to #N", and the change folder's name, the last part of `folder`. Ask the developer to confirm it. Once they confirm, run `adp spec <N> --apply --adopt --json --skill-version {{adp-version}}`. The issue's title and body stay as they are.
- **A change ticket that is Specifying:** there's no write. It's already the ticket, so skip to step 4.

On exit 0, report the write made, with the ticket's number and the result's `folder_name`. On `write-plan-changed` or `write-failed`, follow [writes.md](references/writes.md#4-when-the-apply-run-doesnt-write).

## 4. Write `spec.md`

With the change ticket's number, `<N>`:

1. **Settle the scope** once the interview shows where the bulk of the work lands. The scope is a directory path, such as `libs/payments`, or none for repository-wide work. The developer decides.
2. **Find the folder.** Run `adp spec <N> --scope <scope> --json --skill-version {{adp-version}}`, or with no `--scope` for none. It writes nothing for a ticket that is now Specifying. The change folder is its `folder`. If it gives `docs-missing`, say that this PR creates `<docs>`. If it gives a report or an error, give it and stop.
3. **Start a branch.** Follow [`references/branches.md`](references/branches.md), with the write plan's `commit` and the kind `spec`.
4. **Write `<folder>spec.md`,** in that folder and nowhere else. It's the *what*, for whoever owns the problem, with no frontmatter. It opens with the title `# Spec: <title>`, with the change ticket's title, followed directly by Intent, with no opening paragraph. Then three sections, and a fourth, Scenarios, when it has one:
    - **Intent:** the problem, the proposed outcome, the affected users and systems, the constraints, and the open questions. For an adopted issue or an existing change ticket, start from the issue's `body`, and refine it with the interview.
    - **Specification:** the externally visible behavior, as user stories or scenarios, in the glossary's terms.
    - **Scenarios,** optional: the behavior as test cases, for a change whose behavior can be checked case by case. Leave it out when there's nothing to check that way.
        - **Rows,** in tables, each with an id, a starting state, an action and the expected result, such as `| P3 | A cart with one item | Pay with the test card | 200, and the order is paid |`.
        - **A base state,** stated once at the top of the section, that rows start from or change. Follow `interviewing.md`'s note on scenarios that share a starting state.
        - **How each row is checked,** stated at the top of the section or for each table: an automated test named by the row's id, or by review.
        - **Ids are permanent** once the spec merges. A later spec builds on an earlier spec's rows, or replaces one, by its id.

        The acceptance criteria can point to the rows rather than restate them, such as "every automated row in Scenarios is a passing test, named by its id".
    - **Acceptance criteria:** how anyone can tell the change as a whole is done. Give this section a level-2 heading named `Acceptance criteria`, optionally numbered, such as `## 4. Acceptance criteria`. `adp-closeout` reads that section and asks a human to confirm it before closing the change.
5. **Add the glossary terms** the interview settled, following [Terms and the glossaries](references/interviewing.md#2-terms-and-the-glossaries), in the same branch.

Until the spec PR merges, moving the folder to another scope is an ordinary edit to the PR: run *Find the folder* again with the new scope. Once it merges, the folder never moves.

## 5. Open the PR

Commit `spec.md` and the glossary changes. Follow [`references/pull-requests.md`](references/pull-requests.md), with `--ticket <N>`. The description summarizes the change and names its scope.

## 6. Hand off

Give the change ticket's number and the PR's number and URL. Then say:

- The spec is approved when the PR merges. A reviewer can ask for the folder to move to another scope before then.
- Once it merges, the change is Designing, and its next step is `adp-design` on the change ticket.
- To change the spec after it merges, open a normal PR naming the change ticket, with `adp-pr`.
