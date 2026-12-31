---
name: adp-capture
description: Files an issue written from the conversation, with no ADP label, after one confirmation; with --text, it gives the draft as text to file by hand. Use it when someone wants to file, log, note, capture, track or write down a bug, idea, observation or incident, or to start ADP work, such as a quickfix, a change or a decision to record, that has no issue yet, even when gh issue create looks simpler. To start work on an issue that exists, use adp-quickfix for small work or adp-spec for a change.
license: MIT
compatibility: Requires adp CLI.
metadata:
  adp-version: "{{adp-version}}"
---

# adp-capture

Writes an issue from the conversation, for work that starts now or later: a small fix, a change, a decision to record, the outcome of a brainstorm, or an observation, an incident or a failure while it's fresh. The issue is outside ADP: it has no ADP label, and no ADP work starts on it. Starting its work, with `adp-quickfix <N>` or `adp-spec <N>`, is what makes it an ADP ticket. The skill writes to GitHub only through `adp capture --apply`, and only after the developer confirms the write. The apply run works the write plan out again from current state, and writes only if it still holds.

**With `--text`,** the skill gives the draft as text for the developer to file by hand, such as with the repository's own issue template, and files nothing. Use `--text` when you're asked for it, or when the developer asks for the draft as text.

This skill requires the `adp` CLI at version **{{adp-version}}**.

## 1. Draft

Draft a title that stands on its own, and a body following [`issue-bodies.md`](references/issue-bodies.md), from the conversation and from what the codebase answers. Ask only for what's missing, such as how to reproduce a failure. A part the developer doesn't know is recorded as not known, as `issue-bodies.md` says.

## 2. With `--text`

Give the title and the body as text, ready to paste. Say plainly that nothing was filed, and stop. Run no `adp` command.

## 3. Run the write plan

Run `adp capture --json --skill-version {{adp-version}}`, following [Calling the CLI](references/cli.md#calling-the-cli).

- **An `error`:** follow [Errors](references/cli.md#errors).
- **`issue-templates`:** name the warning with its message and hint, following [Reporting](references/cli.md#reporting), and ask whether to continue. If the developer doesn't, give the draft as text, as in step 2, and stop. Nothing was filed.
- **Otherwise,** the write plan has one write, creating an issue with no label. Continue.

## 4. Confirm and apply

Follow [`references/writes.md`](references/writes.md). Show the write, "create an issue with no label", with the title and the body, and ask the developer to confirm them or edit them. Once they confirm, run:

```bash
adp capture --apply --create --title "<title>" --body-file - --json --skill-version {{adp-version}} <<'EOF'
<body>
EOF
```

On `write-failed`, follow [writes.md](references/writes.md#4-when-the-apply-run-doesnt-write).

## 5. Hand off

Give the new issue's number and its `url`. Then say:

- The issue is outside ADP: no ADP work has started on it.
- To start work on it, run `adp-quickfix <N>` for small work, `adp-quickfix <N> --adr` to record one decision with no code, or `adp-spec <N>` for a change.
