# Write plan, confirm, apply

Every ADP skill that writes to GitHub follows this file. The skill never writes to GitHub itself. It runs one of the `adp` write commands, such as `adp quickfix`, which work in two steps:

1. **The write plan.** Run the command without `--apply`. It writes nothing. It prints the writes it would make, and why it would make them.
2. **The apply run.** Once the developer confirms, run the command again with `--apply`, naming the confirmed writes as flags. It works the write plan out again from current state, and makes the named writes only if they all still hold.

Follow [`cli.md`](cli.md) for every call.

## 1. Show the write plan

A write plan's `result` gives its `target` and the default branch `commit` it read. Depending on the command, it also gives:

- **`writes`**: what an apply run would do, such as "create an issue labeled adp:quickfix" or "add adp:quickfix to #30". Show each write in plain words.
- **`reports`**: normal states the command doesn't act on, such as an issue it doesn't take. Give each report's `message` and `hint`, following [Reporting](cli.md#reporting).
- **`findings`**: shapes that need attention. Give each finding with its hint (cli.md's [Reporting](cli.md#reporting)). Change nothing about them.
- **`warnings`** and **`stops`**: each carries its message and hint. Give a warning following [Reporting](cli.md#reporting), and a stop as the skill says.

An empty `writes` means there is nothing to confirm and nothing to apply. Say why, from the reports and findings. If there are none, the skill's own instructions say what an empty write plan means.

## 2. Confirm

Show the developer every write, along with any text the write will post, such as a new issue's title and body. The skill drafts that text for `adp quickfix`, `adp spec` and `adp capture`; `adp tickets`' write plan gives each new ticket's `title` and `body` itself. The developer must be able to read that text where they confirm it. A question asked as a dialog or prompt can hide what came before it, so put the text in the question itself, such as in a dialog's preview. When it won't fit there, as with several tickets' bodies, show it in plain text and ask the question in plain text after it, with no dialog. Ask for one confirmation of the whole write plan. Nothing is written before the developer confirms. If they decline, nothing has changed, and they can run the skill again whenever they're ready.

Ask only what the skill's instructions say to ask. Don't add writes of your own, and don't drop any. Only `adp closeout` lets the developer deselect writes. Every other command applies its write plan whole.

## 3. Apply

Run the command with `--apply`, naming exactly the confirmed writes with the flags the skill gives. Pass any body text on standard input with `--body-file -`, never through a temporary file. For example:

```bash
adp quickfix --apply --create --title "<title>" --body-file - --json --skill-version {{adp-version}} <<'EOF'
<body>
EOF
```

On exit 0, the `result` gives each write made, with the issue it made or changed. Report each one, with the issue's number.

## 4. When the apply run doesn't write

An `error` with a `code` tells the skill what happened. Each `error.writes` entry gives a `write` and what happened to it.

- **`write-plan-changed`**: GitHub changed between the confirmation and the apply run, so **nothing was written**. For each entry, say which write no longer holds and its `reason`. Then start over from the skill's step that ran the write plan: run the write plan again, show it, and confirm again. Never re-run `--apply` with the old writes, and never apply by any other means.
- **`write-failed`**: a write failed partway through. Each entry has `made` and `by_hand`. Say which writes were made and which weren't, and give `error.message`. If the message says GitHub refused the write, the developer's login or token can't write to this repository. Running the write plan again shows only what's left, so offer to start over from the skill's step that ran the write plan. A write with `by_hand` true won't be made by running it again, so a person makes it: the skill's instructions say how.

Any other `error` has only a `message`: follow cli.md's [Errors](cli.md#errors).
