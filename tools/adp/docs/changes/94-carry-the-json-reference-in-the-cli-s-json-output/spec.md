# Spec: Carry the JSON reference in the CLI's --json output

Change ticket: #94. This spec covers *what* the change delivers. How it's built is in `design.md`. The rules the skills and the CLI apply are in `tools/adp/docs/adp.md`, and this spec points to them rather than restating them. It changes what the specs of changes #1, #32 and #54 say about the JSON reference document: `tools/adp/docs/changes/1-adp-cli-read-only-status-queries/spec.md` (§2.2, and §4's criterion 3), `tools/adp/docs/changes/32-adp-skill-bundle-and-ticket-handling-skills/spec.md` (§2.1, What `references/` holds) and `tools/adp/docs/changes/54-adp-skills-for-specs-designs-adrs-and-tickets/spec.md` (§2.10), here called *#1's spec*, *#32's spec* and *#54's spec*. Where they differ, this spec governs. Terms are defined in `tools/adp/docs/glossary.md`.

## 1. Intent

### Problem

Since #80, Make the skills' JSON reference reads unambiguous, every skill run reads `common.yaml` (33 KB) and the file of the command it runs (1–13 KB) before it reads a result. That read costs a model turn. It also takes context away from the interview or the build in the long-running skills (#73, Manage context size between planning and implementing a slice). Most of what's read doesn't apply to the output in hand: every field the form could produce, every shape, and the catalogues of findings, hints, warnings and refusals. Agents have also skipped the reads, which was caught only by hand.

This is one direction of #82, Bring adp-list and adp-closeout run time close to the CLI's (its item 2), taken out as a change of its own.

### Proposed outcome

- **Every `--json` document the `adp` CLI prints carries a reference section,** describing each field present in that document, so a skill reads the meaning of what it got from the same output.
- **The bundle stops carrying `references/adp-json/`.** No skill reads the JSON reference document, and no skill or reference names it.
- **The JSON reference document stays in this repository** as the single, tested source of the reference section's descriptions, for whoever writes or changes a skill with an agent. Its catalogues are deleted: the CLI's code is their one copy, and each warning carries a hint in the output, as a finding does.

**Evidence.** Measured on 2026-11-17 against outputs from this repository at 37d4b74, with a reference section built from the current YAML. Bytes; "read today" is `common.yaml` plus the command's file.

| Output | JSON | Read today | Reference section | Saved |
|---|---:|---:|---:|---:|
| `adp list 1` (closed change, many slices) | 8,049 | 45,603 | 8,374 | 82% |
| `adp list 82` | 166 | 45,603 | 1,609 | 97% |
| `adp list` | 125 | 45,603 | 831 | 99% |
| `adp list --changes` | 83 | 45,603 | 376 | 99% |
| `adp list --adrs` | 3,005 | 45,603 | 1,235 | 97% |
| `adp closeout 32` | 887 | 38,930 | 4,588 | 88% |
| `adp implement 82` | 494 | 38,404 | 3,208 | 92% |
| `adp spec` | 410 | 39,858 | 4,024 | 90% |
| `adp tickets 32` | 1,064 | 39,573 | 5,564 | 86% |

The repository had no open work, so most outputs are small. A reference section is bounded by its form's documentation, since each path appears once. These are bytes, not tokens or seconds; #82's benchmark measures time. In the YAML, 53–71% of each file's bytes are `description` or `hint` text, which bounds what a more compact format alone could save.

### Affected users and systems

- Developers and their agents, who run the skills: less context spent per CLI call, and one fewer turn.
- Whoever writes or changes an ADP skill with an agent, who reads the JSON reference document in this repository.
- The `adp` CLI, whose `--json` output gains the reference section, and each warning a `hint`.
- The bundle, its shared references and every SKILL.md.

### Constraints

- **As #54's spec §1 Constraints:** agents draft and humans decide, nothing ties ADP to this repository, Claude Code only for now, simplicity first, and every test automated where it reasonably can be.
- **One source for each description,** written once and tested against the CLI's real output. No copy of it is maintained by hand.
- **No compatibility constraint.** No ADP release exists yet, and the skills and the CLI are released together at one version, which each skill checks before any other call.

### Open questions

None. The interview settled: deleting the catalogues, with each warning gaining a `hint` (§2.3); the reference section as an object keyed by path (§2.1); dropping every reference read from the skills (§2.4); keeping the glossary in the bundle (§2.4); leaving `--skill-version` to #82 (§2.6); and amending adp.md in this PR (§2.5). What's left to the design is in §2.7.

## 2. Specification

### 2.1 The reference section

Every JSON document the `adp` CLI prints with `--json` has a top-level field `reference`, beside `version`, `command` and `result` or `error`. It applies to every command and form, every result and every error. Output without `--json` doesn't change.

- **`reference` is an object keyed by path.** Each key is the path of a field present in the document, and its value is that field's description, a non-empty string.
- **A path** is the field's names from the top of the document, joined by `.`, with `[]` after each array it passes through, such as `result.writes[].op` or `error.writes[].write.issue`. A field that appears in several elements of an array has one key, however many elements repeat it.
- **Exactly the fields present are described.** Every field present in the document has a key, including obvious ones such as `version` or `result.target.number`, and including an object or array field as well as each field inside it. No key names a field that isn't present. A field whose value is null, an empty array or an empty string is present. A field that is absent from the document, or present only inside an empty array or a null object, has no key. `reference` describes no field inside itself.
- **The descriptions come from the JSON reference document,** the same text for the same field wherever it appears. A field is a path in one command's output: `result.writes` in `adp design` and in `adp closeout` are two fields, while `result.findings` in `adp list` and in `adp list --changes` is one. A description says what the field means, including when it is null, and when it is present if it isn't always. It never points to a catalogue or to a command form's prose description, since neither reaches a skill.
- **A command form's prose description is left out.** What a skill does is in its SKILL.md, and an error explains itself through its message, and its code and hint where it has them.

### 2.2 Warnings carry a hint

Every warning in a write plan has a `hint`, beside its `code`, `message`, `assignees` and `prs`. Like a finding's or a report's hint, it is fixed for its code: what the developer weighs before continuing. For example, `docs-missing`'s hint says that the spec PR creates the directory. It says nothing about which command gave it, which the document already shows.

### 2.3 The JSON reference document

- **It stays in this repository** as the single source of the reference section's descriptions, shaped for an agent writing or changing a skill, which reads it there. Tests check it against the CLI's real output, as today. There's no command that prints it.
- **Its catalogues are deleted:** the findings, hints, warnings and refusals sections of `common.yaml`. Findings, reports and refusals already carry their hint in the output, and warnings now do (§2.2). The CLI's code is the one copy of each catalogue, so no test compares two copies.
- **It leaves the bundle** (§2.4). Where in the repository it lives is left to the design (§2.7).

### 2.4 The bundle and the skills

- **The bundle carries no `adp-json/`.** Every other shared reference, and the glossary, is copied into every built skill as before (adp.md §7 Packaging).
- **No skill reads a reference file to interpret the CLI's output.** `references/cli.md`'s rule becomes: decide only from fields the output's `reference` describes, and read a field's description there before acting on it. `cli.md`, `writes.md`, `pull-requests.md`, `slicing.md` and every SKILL.md drop their reads of `adp-json/` files, and no skill or reference names one.
- **No skill depends on a command form's prose description.** Anything a skill's step needs from it today is stated in its SKILL.md or a shared reference.
- **The glossary stays in the bundle.** `cli.md` says to look up a term in a `reference` description in `glossary.md`.
- **A warning is reported with its message and hint,** and with its assignees or PRs, before the skill asks whether to continue (`cli.md`, Reporting).

### 2.5 adp.md amendments

This spec PR amends adp.md §7 Packaging, as adp.md §3 Founding documents allows:

- **The `references/` bullet** no longer lists "the needs-attention findings with their hints (§5)". A finding's hint reaches a skill through the CLI's output.
- **The `adp` CLI bullet** says that its `--json` output describes each of its own fields, so a skill reads the meaning of a result from the result.

### 2.6 Out of scope

- **#82's `--skill-version` flag** and a `version-mismatch` error. If one is added, whichever change adds it also states whether that error has a reference section.
- **The rest of #82:** output length, the number of turns, latency per turn, CLI speed and the benchmark.
- **A flag that turns the reference section off.** Nobody reads `--json` by hand today. Revisit if a use case appears.
- **Descriptions chosen by context,** giving only the sentence that applies to this output. Revisit once the reference section's size is the remaining cost.
- **A command that prints the JSON reference document,** such as `adp help json`.
- **The text output** of every command.

### 2.7 Left to `design.md`

Where the JSON reference document lives and how the CLI embeds and reads it; how a description that varies with the form today is written once per field; how each catalogue description that names a code, such as `finding.issues`' pointer to each code's subjects, is reworded; each warning's hint text; whether the scenario tests also write each scenario's full output to golden files; the test seams; and any ADR the design records, such as one superseding or adding to ADR-32-copy-references-into-each-skill, whose rejected alternative "The CLI serves the references" this change partly takes up.

## 3. Scenarios

As in #54's spec §3: **CLI** rows are automated tests named by their ids, run offline against fixtures. **Skill** rows are checked by review (§4). **Base state:** #54's spec §3's.

### 3.1 The reference section

| Id | Given | Run | Expect |
|---|---|---|---|
| J1 | Each scenario of every command and form in #1's, #32's and #54's specs | The command with `--json` | `reference`'s keys are exactly the paths of the fields present (§2.1), each with a non-empty description |
| J2 | Base | `adp list 10`, with several slices | One key for `result.slices[].id`, however many slices there are |
| J3 | Base | `adp spec` | `result.target` is null: a key for `result.target`, none for `result.target.number` |
| J4 | Base | `adp list` with no findings | A key for `result.findings`, none for `result.findings[].code` |
| J5 | A `design.md` that doesn't parse; and one that does | `adp list 10` | `result.findings[].problems` and its fields have keys only in the first |
| J6 | — | `adp spec 5` | Error: a key for each of `version`, `command`, `error` and `error.message`; no `result` key |
| J7 | Write plan as #54's SP3; then `#30` is labeled `adp:quickfix` | `adp spec 30 --apply --adopt --json` | `write-plan-changed`: keys for `error.code`, `error.writes`, `error.writes[].write.op` and `error.writes[].reason`; none for `error.writes[].made` |
| J8 | Any scenario | The same command twice | The same `reference` |
| J9 | Any scenario | The command without `--json` | The same text output as before this change |
| J10 | A field documented with a description in the JSON reference document | Two scenarios of its command that emit it in different forms | The same description in both |

### 3.2 Warnings

| Id | Given | Run | Expect |
|---|---|---|---|
| J11 | `#11` assigned to `@ann` | `adp implement 11` | The `assigned-to-other` warning has a non-empty `hint`, and `reference` describes `result.warnings[].hint` |
| J12 | — | Every warning code the CLI gives | Has a non-empty hint, fixed for its code |

### 3.3 The JSON reference document and the bundle

| Id | Given | Run | Expect |
|---|---|---|---|
| J13 | The JSON reference document | Its tests | Every field the CLI emits in any scenario is documented, and every documented field is emitted in some scenario; it has no findings, hints, warnings or refusals section |
| B7 | The source tree | The build | As #54's spec B6, with no `adp-json/` in any built skill; every other shared reference and the glossary in each |

### 3.4 Skill decisions

| Id | Given | Skill | Expect |
|---|---|---|---|
| SK49 | Any skill, any input | The skill | Reads each field's meaning from the output's `reference`; reads no `adp-json/` file; no SKILL.md or shared reference names one |
| SK50 | A write plan with a warning, such as #54's SP5 | `adp-spec` on `#40` | Names the warning with its message, hint and PRs, and asks whether to continue |
| SK51 | Any skill | Its steps | Each works from its SKILL.md, the shared references, the glossary and the output's `reference`, with nothing taken from a command form's prose description |
| SK52 | A `reference` description that uses a term such as *slice* | Any skill | Looks the term up in `glossary.md` |

## 4. Acceptance criteria

1. Every CLI row in §3 is an automated test, named by its id, that passes on Linux and macOS without network access.
2. Every `--json` document the CLI prints, in every scenario of #1's, #32's, #54's and this spec, has a reference section that J1's test checks.
3. The JSON reference document has no catalogue sections, and each catalogue has one copy, in the CLI's code. Every warning the CLI gives has a hint.
4. The build produces the nine skills, which pass §3.3's B7, and Claude Code loads them from this repository's gitignored `.claude/skills/`.
5. Every skill row in §3.4 has been reviewed against adp.md, this spec, the skills and the CLI's output. A reviewer confirms each skill can be followed from its SKILL.md, the shared references, the glossary and the output's `reference`, without the JSON reference document or the CLI's source.
6. The rows of §1's Evidence table, measured again with the built CLI, each show a reference section smaller than the reads it replaces.
7. adp.md §7 Packaging is amended as §2.5 says, in this spec PR.
