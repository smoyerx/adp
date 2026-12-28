# Calling the `adp` CLI

Every ADP skill follows this file whenever it runs `adp`. The CLI does the mechanical work, such as kinds, statuses and findings, as tested code. The skill decides what to run, shows the answer, and talks to the developer.

## Version check

Every `adp` call passes `--skill-version <v>`, with `<v>` the version the skill's SKILL.md requires. A CLI at any other version refuses before doing anything. Every JSON document has a top-level `version`, the CLI's version as a bare string, such as `0.1.0`: the one field that stays the same across versions.

Check each call's output before reading anything else from it. If it's a JSON document whose `version` is exactly the required version, read its `result` or `error` as below.

Otherwise, including when `adp` isn't found, act on nothing in the output. Run no other `adp` command, and don't read GitHub to answer in its place. Then:

1. **Offer the install script.** Tell the developer: "This skill needs the `adp` CLI at version <required>, but found <the document's `version`, or none>." If the repository has `.adp/install.sh`, offer to run it, and wait for their answer: it installs the `adp` the committed skills need. If it has none, go to step 3.
2. **If they agree,** run `.adp/install.sh` from the repository's root, with no arguments, then the same `adp` command again, and check its output the same way. If the version is now right, carry on with the skill.
3. **If the version is still wrong, or they decline,** stop. Pass on what the script said, if it ran. Tell the developer to get `adp` <required>, if the script didn't install it, and then to start a new agent session and run the skill again: a session keeps the PATH it started with, so this one can go on finding the old `adp`.

## Calling the CLI

- **Always pass `--json --skill-version <v>`,** with `<v>` the version the skill's SKILL.md requires, as every call in the skills writes it. The text output is for people, and its layout isn't a contract.
- **Check the output's `version` first,** following [Version check](#version-check), before reading anything else from it.
- **Run it inside a clone of the repository.** Every command reads the default branch's head commit from GitHub, and runs inside a clone, except `adp check`, which needs none. `adp` never reads the working tree or the checked-out branch.
- **Read a field's description before acting on it.** Every document carries a `reference` object: each field present in that document, by its path, such as `result.writes[].op`, with its description. Read the description of each field you act on there, even when the JSON looks clear: only it says what the field means, such as which PRs `merged_prs` counts.
- **Only when a description uses a term you can't interpret,** such as slice, finding or status, look it up in [`glossary.md`](glossary.md) by searching for its entry. Don't read the file otherwise.
- **Decide only from fields the `reference` describes.** Never decide from your own reading of GitHub, git or the working tree. If the JSON doesn't answer the question, say so rather than guess.

Every document is an envelope with `version`, `command`, either `result` or `error`, and `reference`.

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
- **A warning** is something to know before acting, such as a ticket assigned to someone else. Give its code, message and hint, and its assignees or PRs, then ask the developer whether to continue. It takes away no status.
- **A report** is a normal state the skill doesn't act on, such as a ticket In progress. Give it with its next step. It isn't a finding.
