# Design: Check the CLI version in the command call

Change ticket: #103. This design covers *how* every `adp` command checks `--skill-version`, and how the skills move their version check into the command call, as `spec.md` specifies. It extends the designs of changes #1, #32, #54 and #94 (`tools/adp/docs/changes/`), here called *#1's*, *#32's*, *#54's* and *#94's design*, rather than restating them. Terms are defined in `tools/adp/docs/glossary.md`.

## Design

A skill checks the CLI's version in the call that does its work, and recognizes a mismatch from the one field fixed across versions, the document's top-level `version` (ADR-103-version-field-fixed-across-versions).

### The flag, in one place

`--skill-version` is a persistent flag on the root command in `internal/cli/cli.go`, beside `--json`, so every command inherits it, including any added later. Its help text says it's for skills, and that a command given another version refuses.

The root's `PersistentPreRunE` compares it. Cobra runs that hook once, after it parses the flags and validates the arguments, and before any command's `RunE`. No command defines a `PersistentPreRun` of its own, so the root's always runs. The hook:

- does nothing when the flag wasn't given (`Flags().Changed`), so a run without it behaves as before;
- does nothing when the value equals `adp.Version()`, compared as exact strings;
- otherwise, returns an error, and the command's `RunE` never runs. No Source or Writer method has been called by then, so nothing is read from GitHub or git and nothing is written, with or without `--apply`.

The error is an ordinary error with no code. `cli.Run`'s existing error path prints it: as an error document when `--json` is given, with the CLI's own `version`, the command's name and a `reference` section, and otherwise as `adp: <message>` on standard error. Exit status 1. The message is:

```text
this adp is version 0.1.0, but --skill-version asks for 9.9.9: install adp 9.9.9
```

A bad argument or an unknown flag is reported before the hook runs, as today. That error reads nothing either, and its document's `version` still shows a skill the mismatch, so it needs no special case. `adp --version` is handled by cobra before any hook, and is unchanged.

### The reference document

`internal/reference/common.yaml`'s description of the envelope's `version` says it's the one field fixed across versions: a bare string, the CLI's version, in every document of every version, which a skill compares before reading anything else. `error.code`'s description already covers an error with no code, so the refusal needs no new entry.

### The skills and the references

Every place that states the version check today, and what each becomes:

| Place | Now | Becomes |
|---|---|---|
| `references/cli.md`, Version check | Run `adp --version` before any other call | The rule for recognizing a mismatch, applied to every call's output before anything else is read: not a JSON document, or `version` isn't the required version, means stop, with today's install message |
| `references/cli.md`, Calling the CLI | Always pass `--json` | Always pass `--json --skill-version <v>`, with `<v>` the version the SKILL.md requires, as every call in the skills writes it |
| `references/writes.md`, `references/pull-requests.md` | Run the version check first | Follow `cli.md` for every call |
| Each `skills/*/SKILL.md`, step 1 | Follow Version check | Removed. The steps after it are renumbered, along with every reference to a step number. The line stating the required version stays |
| Every `adp` call in `skills/` and `references/` | `... --json` | `... --json --skill-version {{adp-version}}` |

`cli.md`'s Version check section keeps its name and anchor, since the skills link to it. Its rule is the one in spec §2.3.

### The bundle

`adp-bundle` stamps `{{adp-version}}` in each skill's copy of `references/` as well as in its SKILL.md, and rejects any other placeholder in either, so every call a skill makes is written out in full, with the version filled in. The source `references/` then hold the placeholder. Every skill in a bundle has the same version, so the stamped copies are identical (ADR-32-copy-references-into-each-skill).

### Evidence

The by-hand rerun of the 2026-11-18 benchmark (spec §4, criterion 4) uses #82's method: headless runs of `adp-list` on a fresh context, 3 runs per form, against the built CLI and the installed skills. The results are posted on #82, beside the spec's table.

## Test seams

Every CLI row is tested at `cli.Run` with the `fake` Source and Writer, offline, as in #94's design. There is no new seam.

- **V1:** each row runner (`runJSON`, `runCheckRow`, `runPRRow`, `runWriteRow` and the scenario tables' runner) also runs each row on a fresh fixture with `--skill-version` set to `adp.Version()`. It compares stdout, stderr, the exit status and the Writer's calls with the row's plain run. Every existing row then covers V1.
- **V2, V3:** a Source and Writer whose every method fails the test, so "nothing read and nothing written" is checked directly. V2 runs every command with `--skill-version 9.9.9 --json`, and V3 runs #54's SP3 apply run with it.
- **V4:** `adp list --skill-version 9.9.9`, checking the text on standard error and exit 1.
- **V5:** #1's E9 test, unchanged.
- **V6:** `refDoc.check`, which every JSON row already passes through, also checks that the top-level `version` is a string equal to `adp.Version()`.
- **The bundle:** `adp-bundle`'s build tests check that each skill's `references/` copy is stamped, and that a reference with any other placeholder fails the build.
- **Skill rows SK53–SK56** are checked by review (spec §4, criterion 2). The benchmark rerun is by hand, a gap until #82's benchmark is automated.

## Slices

### S1: The CLI refuses a mismatched --skill-version

- **Delivers:** the `--skill-version` flag on every command, checked in the root's `PersistentPreRunE`; the refusal's message as JSON and as text; and `common.yaml`'s description of `version`. The skills don't use the flag yet, and run as before.
- **Acceptance:** rows V1–V6 are automated tests, named by their ids, that pass offline on Linux and macOS.
- **Blocked by:** none

### S2: Skills check the CLI version in their first call

- **Delivers:** no skill has a version check step or runs `adp --version`; every `adp` call in `skills/` and `references/` passes `--skill-version {{adp-version}}`; `cli.md`'s mismatch rule; and `adp-bundle` stamping `references/`.
- **Acceptance:** rows SK53–SK56 reviewed against the spec, the skills and the CLI's output; the bundle tests pass; the build produces the nine skills, and Claude Code loads them from `.claude/skills/`; the `adp-list` benchmark rerun by hand shows one `adp` call and one fewer turn per form, with the results posted on #82.
- **Blocked by:** S1
