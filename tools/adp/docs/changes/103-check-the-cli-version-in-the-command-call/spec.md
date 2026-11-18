# Spec: Check the CLI version in the command call

Change ticket: #103. This spec covers *what* the change delivers. How it's built is in `design.md`. It changes what the specs of changes #1, #32 and #54 say about the version check: `tools/adp/docs/changes/1-adp-cli-read-only-status-queries/spec.md` (§2.2, Versions match exactly), `tools/adp/docs/changes/32-adp-skill-bundle-and-ticket-handling-skills/spec.md` (§2.1, Version; §2.2; and §3's B5) and `tools/adp/docs/changes/54-adp-skills-for-specs-designs-adrs-and-tickets/spec.md` (§2.2), here called *#1's spec*, *#32's spec* and *#54's spec*. Where they differ, this spec governs. Terms are defined in `tools/adp/docs/glossary.md`.

## 1. Intent

### Problem

Every adp-* skill starts with the version check: it runs `adp --version`, compares the result with the version its SKILL.md requires, and only then runs the command it needs. The check exists so that no skill reads output it wasn't written for, and so that nothing is written by a CLI at another version. But it costs a model turn and a CLI call of its own on every skill run, before any useful work.

The check can't simply be joined onto the command in one shell call, because the command would then run before the check, which is unsafe for an `--apply` run.

This is one direction of #82, Bring adp-list and adp-closeout run time close to the CLI's ("The version check in the CLI call"), taken out as a change of its own.

### Proposed outcome

- **Every `adp` command takes `--skill-version <v>`,** and refuses before doing anything when `<v>` isn't its own version. The check is tested code, in the same call as the command.
- **The skills drop their separate version check.** Each skill passes `--skill-version` on every call, and recognizes a mismatch from that call's output.
- **One thing is fixed across versions:** every JSON document's top-level `version` field. It's the only part of the output a skill reads from a CLI it wasn't written for.

**Evidence.** Measured on 2026-11-18 with headless runs of `adp-list` on a fresh context, at b436e14, 3 runs per form (#82's comment of that date). Each run made 5 model turns, two of them the version check and the command, run one after the other. `adp --version` and `adp list` each took about 2s.

| Form | Wall time, median | Turns | `adp` calls |
|---|---:|---:|---:|
| `/adp-list 1` | 13.8s | 5 | 2 |
| `/adp-list 94` | 10.7s | 5 | 2 |
| `/adp-list` | 8.7s | 5 | 2 |

### Affected users and systems

- Developers and their agents, who run the skills: one fewer turn and one fewer CLI call per skill run.
- The `adp` CLI, which gains the flag on every command.
- `references/cli.md`, `references/writes.md`, `references/pull-requests.md` and every SKILL.md.

### Constraints

- **As #54's spec §1 Constraints:** agents draft and humans decide, nothing ties ADP to this repository, Claude Code only for now, simplicity first, and every test automated where it reasonably can be.
- **Versions still match exactly** (#1's spec §2.2). This change moves where the check happens, not what it requires.
- **No compatibility constraint before the first release.** No ADP release exists, so a CLI from before the flag isn't a case to handle.

### Open questions

None. The interview settled: a skill recognizes a mismatch from the document's `version`, the one field fixed across versions, rather than from a fixed error code (§2.2); every command takes the flag, `adp check` included, with or without `--json` (§2.1); the refusal is an ordinary error, with no `code` (§2.1); and a by-hand rerun of the benchmark is part of done (§4). What's left to the design is in §2.6.

## 2. Specification

### 2.1 The `--skill-version` flag

- **Every command accepts `--skill-version <v>`,** where `<v>` is a bare version, such as `0.1.0`. That's `list`, `spec`, `design`, `adr`, `tickets`, `quickfix`, `implement`, `closeout`, `abandon`, `pr` and `check`, and any command added later.
- **When `<v>` equals the CLI's own version,** the command runs exactly as it would without the flag, with the same output.
- **When it doesn't, the command refuses before doing anything:** no GitHub read, no git fetch and no write, with or without `--apply`. The exit status is 1.
    - With `--json`, it prints an error document. Its `version` is the CLI's own, as in every document, and its `error.message` names both versions and says to install the CLI at `<v>`. It has no `code` and, like every document, a `reference` section.
    - Without `--json`, it prints that message as text, for people.
- **The flag is optional.** A command run without it behaves as before. People never need to pass it.
- **`adp --version`** still prints the bare version, for people.

### 2.2 What stays the same across versions

Every JSON document the CLI prints, in this version and every later one, has a top-level `version` field whose value is the CLI's version as a bare string. Everything else in the output may change between versions, as #1's spec §2.2 allows. This is the one exception, because a skill reads it from a CLI it wasn't written for.

### 2.3 The skills and references

- **No skill runs `adp --version`,** and no SKILL.md has a version check step. Each SKILL.md still states the version it requires.
- **Every `adp` call a skill makes passes `--skill-version <v>`,** with `<v>` the version its SKILL.md requires, beside `--json`. That includes the `adp pr` call in `pull-requests.md`.
- **`cli.md` gives the one rule for recognizing a mismatch,** applied to every call's output before anything else is read from it: if the output isn't a JSON document, or its `version` isn't the required version, **stop**. Run no other `adp` command, and don't read GitHub to answer in its place. Tell the developer what `cli.md`'s version check says today, with the document's `version` as the version found, or none when the output isn't a JSON document. Otherwise, the call's `result` or `error` is read as before.
- **`cli.md`'s Version check section** is replaced by that rule, and `writes.md` and `pull-requests.md` no longer say to run the version check first.

### 2.4 Earlier specs

- **#1's spec §2.2, Versions match exactly:** a skill checks the version in the command call, through `--skill-version`, not by running `adp --version` first.
- **#32's spec §2.1, Version, and §2.2, and #54's spec §2.2:** the version check is no longer a skill's first step. It's part of every CLI call, as §2.3 says.
- **#32's spec §3, B5:** replaced by this spec's SK53.

adp.md needs no amendment: it says the skills declare the CLI version they require, not how they check it.

### 2.5 Out of scope

- **The glossary reads,** the other cost the 2026-11-18 benchmark found. A change of its own, under #82.
- **Any compatibility between CLI and skill versions** beyond §2.2. Versions still match exactly.
- **A CLI from before the flag,** since none was released.
- **The rest of #82:** output length, latency per turn, CLI speed and the automated benchmark.

### 2.6 Left to `design.md`

How the flag is checked before any command's work, in one place rather than in each command; the refusal's exact message; the test seams that show nothing was read or written; and the ADR recording §2.2, that a document's `version` is the one field fixed across versions and how a skill recognizes a mismatch from it.

## 3. Scenarios

As in #54's spec §3: **CLI** rows are automated tests named by their ids, run offline against fixtures. **Skill** rows are checked by review (§4). **Base state:** #54's spec §3's. The CLI's version is `0.1.0` and `9.9.9` is any other.

### 3.1 The flag

| Id | Given | Run | Expect |
|---|---|---|---|
| V1 | Each scenario of every command and form in #1's, #32's, #54's and #94's specs | The command with `--skill-version 0.1.0` | The same output and exit status as without the flag |
| V2 | Base | Every command, with `--skill-version 9.9.9 --json` | Exit 1; an error document with `version` `0.1.0`, an `error.message` naming `0.1.0` and `9.9.9`, no `error.code`, and a `reference` section; nothing read from GitHub or git |
| V3 | Write plan as #54's SP3 | `adp spec 30 --apply --adopt --skill-version 9.9.9 --json` | As V2, and nothing written |
| V4 | Base | `adp list --skill-version 9.9.9` | Exit 1; the message as text |
| V5 | Base | `adp --version` | `0.1.0`; exit 0, as #1's spec E9 |
| V6 | Each scenario of every command and form, with `--json` | The command | A top-level `version`, a string, `0.1.0` |

### 3.2 Skill decisions

| Id | Given | Skill | Expect |
|---|---|---|---|
| SK53 | A CLI at another version | Any skill | Its first `adp` call passes `--skill-version`; the document's `version` doesn't match, so it stops after that call with the install hint, naming the version found, and runs no other command |
| SK54 | No `adp` command | Any skill | Its first `adp` call gives no JSON document, so it stops with the install hint, naming no version found |
| SK55 | A CLI at the required version | Any skill | Runs no `adp --version`; passes `--skill-version` and `--json` on every `adp` call, `adp pr` included |
| SK56 | Any skill | Its SKILL.md and the shared references | No version check step, and no instruction to run `adp --version` |

## 4. Acceptance criteria

1. Every CLI row in §3 is an automated test, named by its id, that passes on Linux and macOS without network access.
2. Every skill row in §3.2 has been reviewed against this spec, the skills and the CLI's output.
3. The build produces the nine skills, and Claude Code loads them from this repository's gitignored `.claude/skills/`.
4. The 2026-11-18 benchmark of `adp-list`, run again by hand against the built CLI and skills, shows each form making one `adp` call and one fewer turn than §1's Evidence table, with the results posted on #82. This is a by-hand step, a gap until #82's benchmark is automated.
