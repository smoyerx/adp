---
name: adp-capture
description: Files an issue for later, with no ADP label and no ADP work started, after one confirmation; with --text, it gives the draft as text to file by hand. Use it when someone wants to file, log, note, capture or write down a bug, idea, observation or incident for later, even when gh issue create looks simpler. To track small work as ADP work now, use adp-quickfix; when a request could be either, it asks.
license: MIT
compatibility: Requires adp CLI.
metadata:
  adp-version: "{{adp-version}}"
---

# adp-capture

Writes an issue down for later, such as the outcome of a brainstorm, or an observation, an incident or a failure while it's fresh. The issue is outside ADP: it has no ADP label, and no ADP work starts on it. Adopting it later, with `adp-quickfix <N>` or `adp-spec <N>`, is what makes it an ADP ticket. The skill writes to GitHub only through `adp capture --apply`, and only after the developer confirms the write. The apply run works the write plan out again from current state, and writes only if it still holds.

**With `--text`,** the skill gives the draft as text for the developer to file by hand, such as with the project's own issue template, and files nothing. Use `--text` when you're asked for it, or when the developer asks for the draft as text.

This skill requires the `adp` CLI at version **{{adp-version}}**.

## 1. Check what's wanted

- **If the request could be either,** writing the issue down for later or tracking it as ADP work now, such as "file a bug for this", ask the developer which they mean, before drafting.
- **If it's small work to start now,** suggest `adp-quickfix` instead. The developer decides. If they take it, change nothing and stop: `adp-quickfix` takes it from there.

## 2. Draft

Draft a title that stands on its own, and a body following [`issue-bodies.md`](references/issue-bodies.md), from the conversation and from what the codebase answers. Ask only for what's missing, such as how to reproduce a failure. A part the developer doesn't know is recorded as not known, as `issue-bodies.md` says.

## 3. With `--text`

Give the title and the body as text, ready to paste. Say plainly that nothing was filed, and stop. Run no `adp` command.

## 4. Run the write plan

Run `adp capture --json --skill-version {{adp-version}}`, following [Calling the CLI](references/cli.md#calling-the-cli).

- **An `error`:** follow [Errors](references/cli.md#errors).
- **`issue-templates`:** name the warning with its message and hint, following [Reporting](references/cli.md#reporting), and ask whether to continue. If the developer doesn't, give the draft as text, as in step 3, and stop. Nothing was filed.
- **Otherwise,** the write plan has one write, creating an issue with no label. Continue.

## 5. Confirm and apply

Follow [`references/writes.md`](references/writes.md). Show the write, "create an issue with no label", with the title and the body, and ask the developer to confirm them or edit them. Once they confirm, run:

```bash
adp capture --apply --create --title "<title>" --body-file - --json --skill-version {{adp-version}} <<'EOF'
<body>
EOF
```

On `write-failed`, follow [writes.md](references/writes.md#4-when-the-apply-run-doesnt-write).

## 6. Hand off

Give the new issue's number and its `url`. Then say:

- The issue is outside ADP: no ADP work has started on it.
- To start work on it, run `adp-quickfix <N>` for small work, or `adp-spec <N>` for a change.
