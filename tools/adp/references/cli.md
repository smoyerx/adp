# Calling the `adp` CLI

Every ADP skill follows this file whenever it runs `adp`. The CLI does the mechanical work, such as kinds, statuses and findings, as tested code. The skill decides what to run, shows the answer, and talks to the developer.

## Version check

Before any other `adp` call, run `adp --version`. It prints a bare version, such as `0.1.0`.

- It must equal the version the skill's SKILL.md requires, exactly. The skill was written for that version's output, and the JSON has no compatibility rules between versions.
- On a mismatch, or if there's no `adp` command, **stop**. Don't run any other `adp` command, and don't read GitHub to answer in its place. Tell the developer: "This skill needs the `adp` CLI at version <required>, but found <found, or none>. Install `adp` <required>, then run the skill again."

## Calling the CLI

- **Always pass `--json`.** The text output is for people, and its layout isn't a contract.
- **Run it inside a clone of the repository.** `adp` reads the default branch's head commit from GitHub. It never reads the working tree or the checked-out branch.
- **Read the JSON reference before reading a result.** For every command you run, read [`adp-json/common.yaml`](adp-json/common.yaml), which holds the format, the envelope, the shared shapes and the catalogues of findings, hints, warnings and refusals, and the command's own file, such as [`adp-json/list.yaml`](adp-json/list.yaml). Both are required, even when the JSON looks clear: only they say what each field means, such as which PRs `merged_prs` counts. Don't read the rest of the directory. A skill that doesn't need one of them says so in its own steps.
- **Look up any term** in the JSON reference that you can't interpret, such as slice, finding or status, in [`glossary.md`](glossary.md).
- **Decide only from the JSON.** Never decide from your own reading of GitHub, git or the working tree. If the JSON doesn't answer the question, say so rather than guess.

Every document is an envelope with `version`, `command`, and either `result` or `error`.

## Errors

A document with `error` instead of `result` means the command couldn't answer (exit status 1). Nothing else is reported: there is never a partial result.

- If `error.code` is `write-plan-changed` or `write-failed`, an apply run didn't write everything it was given. Follow [`writes.md`](writes.md#4-when-the-apply-run-doesnt-write).
- If `error.code` is `pr-refused`, `adp pr` opened no PR. Follow [`pull-requests.md`](pull-requests.md#4-when-adp-pr-refuses).
- Otherwise, report `error.message` in the CLI's words, and stop.
- Don't retry with other commands, or read GitHub yourself, to fill the gap.
- If the message says to run `gh auth login`, tell the developer to run it, then the skill again.

## Reporting

Report in the CLI's words: its statuses, codes, messages and hints, not a paraphrase that changes what they say. Show a status by its name, such as "Ready to start" for `ready_to_start`.

- **A finding** is a shape that needs attention. It's an answer, not an error. Give its code and message, the issues, PRs, slices and folders it concerns, and its hint. A finding takes away the status of everything in its change or quickfix, so say that's why a status is missing. Change nothing about it: the hint is a suggestion that helps, never a complete list of fixes, and the developer decides.
- **A warning** is something to know before acting, such as a ticket assigned to someone else. Name it, and ask the developer whether to continue. It takes away no status.
- **A report** is a normal state the skill doesn't act on, such as a ticket In progress. Give it with its next step. It isn't a finding.
