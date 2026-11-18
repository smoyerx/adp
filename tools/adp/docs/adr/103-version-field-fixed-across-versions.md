---
status: accepted
superseded_by: null
---
# Check the CLI version in every call, by the one field fixed across versions

## Context

Each ADP skill requires the `adp` CLI at the exact version it was released with, and must not act on output from any other version. Checking that with a separate `adp --version` call before the command costs a model turn and a CLI call on every skill run (measured with headless runs of `adp-list` at `b436e14`). Joining the check and the command into one shell call isn't safe, because a write command would run before the check. Between versions, the CLI's JSON output may change in any way, so a skill reading output from a CLI it wasn't written for can rely on nothing in it unless something is fixed.

## Decision

- Every `adp` command takes `--skill-version <v>`, and refuses before reading or writing anything when `<v>` isn't the CLI's own version. The refusal is an ordinary error, with a message that names both versions and no code.
- Every JSON document's top-level `version` field is the CLI's version as a bare string, in this version and every later one. It's the only part of the output fixed across versions.
- A skill passes `--skill-version` and `--json` on every call. Before reading anything else in the output, it stops if the output isn't a JSON document or its `version` isn't the version the skill requires.

## Consequences

- A skill run makes one fewer model turn and one fewer CLI call. The check is tested code in the CLI, run in the same call as the command.
- A refusal, an older CLI, a newer one, and a CLI that rejects the flag as unknown are all recognized the same way, from `version`. With no `adp` command, the output isn't a JSON document, which the skill stops on too.
- The envelope's `version` field can never be renamed, moved or given another type. Every later version of the CLI carries that constraint.
- Versions still match exactly. This decision moves where the check happens, not what it requires.

## Alternatives considered

- **Keep the separate `adp --version` call.** It's simple, and needs nothing fixed in the JSON output, but it costs the turn and the CLI call this decision removes.
- **Recognize a mismatch by a fixed `error.code`,** such as `version-mismatch`. It fixes a code and its meaning across versions on top of the envelope. A CLI too old or too new to give that code would still have to be recognized some other way, which leads back to `version`.
- **Join `adp --version` and the command in one shell call.** It saves the turn, but on a mismatch the command has already run, and the check stays untested prose in every skill.

## Revisit if

- ADP adopts a compatibility range between skill and CLI versions in place of an exact match.
- A harness the skills support can't run the CLI with JSON output.
