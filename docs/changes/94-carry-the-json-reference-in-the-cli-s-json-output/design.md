# Design: Carry the JSON reference in the CLI's --json output

Change ticket: #94. This design covers *how* the `adp` CLI carries a reference section in its `--json` output, how warnings gain a hint, and how the skills and the bundle stop using `references/adp-json/`, as `spec.md` specifies. It extends the designs of changes #1, #32 and #54 (`tools/adp/docs/changes/`), here called *#1's*, *#32's* and *#54's design*, rather than restating them. Terms are defined in `tools/adp/docs/glossary.md`.

## Design

The CLI's JSON output describes its own fields (ADR-94-json-output-describes-its-fields). The descriptions are written once, in YAML in the CLI's source, keyed by command and path. They're embedded in the binary, and every `--json` document gets a `reference` object built from the fields it actually holds.

### Layout

```text
tools/adp/
  internal/
    reference/          new: the JSON reference document, embedded, and the reference section
      common.yaml       moved from references/adp-json/, without its catalogues
      <command>.yaml    moved, one result tree per command, forms merged
      reference.go      Load, Section
      reference_test.go the loader's rules, moved from internal/cli
    cli/                cli.go: the envelope gains reference; warnings gain hint
    plan/               catalogue.go: Warnings gives a hint per code, no description
  references/           loses adp-json/
  skills/               every SKILL.md drops its adp-json/ reads
  CLAUDE.md             points to internal/reference/ for the CLI's JSON contract
```

Nothing changes outside `tools/adp/`. No new dependency: `go.yaml.in/yaml/v3` is already a direct dependency, used today by the tests, and now by `internal/reference` at run time.

### The JSON reference document

It moves from `references/adp-json/` to `internal/reference/`, so it leaves the bundle by leaving the bundle's source tree. `bundle.go` embeds `references` as before, and needs no exclusion rule. `internal/reference` embeds `*.yaml` with `//go:embed`. The files stay what an agent writing or changing a skill reads, and the package's doc comment and `CLAUDE.md` say so.

**One result tree per command.** A form, such as `list <N>` or `spec --apply`, is no longer a unit of the document. Each `<command>.yaml` has:

- `command`: the envelope's `command` value, which is the file's name;
- `description`: the command's prose, for skill writers. It covers every form, and is never printed;
- `result`: one tree, the union of its forms' result fields.

A field's description is the same in every form of its command, as the amended spec §2.1 and J10 require. A field that appears in only some forms says when it's present, such as "present in an apply run". Three fields differ between `list`'s forms today, and are rewritten to cover each form: `result.adrs`, `result.changes[].status` and `result.findings`. The same path in two commands is two fields, each with its own description, such as `result.writes` in `design` ("always empty") and in `closeout` (the closes, in order). `common.yaml` keeps `envelope` and `shapes`, and a shape's fields have one description wherever the shape is used.

`type`, `nullable` and `always` stay. The tests check the output against them, and a skill writer reads them. Only `description` reaches the reference section.

**The catalogues are deleted.** `findings`, `hints`, `warnings` and `refusals` leave `common.yaml`, and `TestCatalogue` goes with them. `rules.Catalogue`, `rules.Refusals` and `plan.Hints` are the only copies. `plan.Warnings` becomes a hint per code, as `plan.Hints` is (Warnings, below).

**Each description stands alone.** It may use glossary terms, but it doesn't point to anything the output doesn't carry: a catalogue ("one of those in hints below"), another command's output ("as `list <N>` gives them"), a form's prose ("see the description above"), or a spec section ("spec §2.5"). Every description that does is reworded to say what it means. For example, `finding.issues` becomes "The issues the finding concerns, in number order", and `report.code` becomes "The report's code: a stable name for the state, which its hint goes with". A description that today relies on another command's wording, such as `target.status`'s "as `list <N>`'s status", drops the pointer, since the shape's own fields carry their descriptions into the same output. A test fails any description that contains `§`, the word *below* or *above*, or a quoted command form such as `"list <N>"`. It's a lint, so the review still judges whether a description stands alone.

### The reference section

`internal/reference` exports:

```go
// Load parses the embedded document once, expanding every shape.
func Load() (*Doc, error)

// Section returns the reference section for one document: a key for each
// path present, with its description. command is the envelope's command.
func (d *Doc) Section(command string, document any) (map[string]string, error)

// Field looks up a path's documentation, for tests: type, nullable, always
// and description.
func (d *Doc) Field(command string, path string) (Field, bool)
```

`Section` walks the document as JSON values, after a marshal and unmarshal of the envelope without `reference`, so what it describes is exactly what is printed. Paths follow spec §2.1: names joined by `.`, `[]` after an array, and one key for a field that any element of an array holds. A null object, an empty array, or an absent field adds no key below it. A path starting with `result.` is looked up in the command's tree, and any other path in `envelope`. An error document from a parse failure, whose `command` is `adp`, has only envelope paths.

**`writeJSON`'s callers don't change.** `writeJSON` takes the envelope, computes `reference` from its `command` and the rest, and prints `version`, `command`, `result` or `error`, then `reference`. The keys are in sorted order, so the same document always gives the same bytes (J8). Text output never reaches this code (J9).

**A path with no description is a bug, not a guess.** `Section` returns an error naming the path. The CLI then prints an error document, exit status 1, whose message names the path and says it's a bug in `adp`. That error document has its own reference section, made only of envelope paths, which are always documented. The scenario tests make every path any scenario emits documented, so this is a guard, not a normal case.

The document is loaded once per run. It's about 100 KB of YAML before the catalogues go, and parsing it is well under the time of one GitHub call.

### Warnings

`plan.Warning` gains no field. `plan.Warnings` becomes `[]HintSpec`, a hint per code, and `Warning.Hint()` reads it, as `Report.Hint()` does. `warningsJSON` adds `"hint": w.Hint()`, and `warning.hint` is documented in the `warning` shape. What each description said about *when* a warning is given moves to the descriptions of the `result.warnings` fields that give it, most of which already say it. The text output is unchanged.

The hints, each fixed for its code, and drafted here for review:

| Code | Hint |
|---|---|
| `assigned-to-other` | Check with them before starting: continuing adds you as an assignee and keeps them. |
| `open-pr` | If it holds earlier work for this ticket, such as an earlier spec or design PR, continue on it instead; otherwise the ticket gets a second open PR. |
| `unblocks-dependents` | Each slice it blocks will look ready to start. If one can't be built without this slice, drop it too, or amend the design. |
| `spec-may-overpromise` | Amend the spec and the design by a normal PR naming the change ticket, so they promise only what will be delivered. |
| `docs-missing` | The spec PR creates the directory. Check that the change's scope is right before continuing. |
| `plain-design-links` | Each ticket still names its slice, and its link opens `design.md` at the top. Continue, or re-run later, once GitHub's render can be read. |

### The skills and the bundle

The skills change only in what they read and report:

- **`references/cli.md`, Calling the CLI:** the rule becomes spec §2.4's. Decide only from fields the output's `reference` describes, and read a field's description there before acting on it. Look up a term a description uses in `glossary.md` (SK52). The paragraph naming `adp-json/` files goes.
- **`references/cli.md`, Reporting:** a warning is given with its message, its hint, and its assignees or PRs, then the skill asks whether to continue (SK50).
- **`writes.md`, `pull-requests.md`, `slicing.md`, `adr.md` and every SKILL.md:** each "Read `adp-json/…`" sentence goes. A step that took a fact from a form's prose description states that fact itself (SK51). For example, `adp-design`'s list of the reports `adp design` gives stays in its SKILL.md, as it already is.
- **The bundle:** with `adp-json/` gone from `references/`, `adp-bundle` copies everything else as before (ADR-32-copy-references-into-each-skill). Its link validation fails any skill or reference that still links into `adp-json/`.
- **`--json`'s help text** says the output describes its own fields, instead of naming `references/adp-json/`. `CLAUDE.md` names `internal/reference/` as the CLI's JSON contract.

### Evidence

Acceptance criterion 6 is a measurement, not a test. The last slice measures the spec's Evidence rows again with the built CLI, against the reads they replace, and gives the table in its PR description. It's a one-time check of the spec's claim, not a regression test, so it isn't a gap under the rule that every test is automated.

## Test seams

One seam carries almost everything: the scenario tables in `internal/cli`, which run `cli.Run` offline against fixtures, as #1's, #32's and #54's designs set up.

- **Every JSON row** checks its document against `internal/reference`, as `ref.check` does today, now keyed by command, not form. It also checks J1: the `reference` keys are exactly the paths the test computes from the document, each with a non-empty description. The test computes paths with its own walk, not `Section`'s. `checkAllSeen` keeps J13's other half: every documented field is emitted by some row.
- **J2–J8 and J11** are rows in that table, named by their ids, with the givens the spec names. **J9** compares a row's text output before and after: the existing text rows already pin it. **J10** follows from one description per command and path, and a row pair checks it for `list`'s merged fields.
- **J12 and J13's catalogue half** are unit tests: every code in `plan.Warnings` has a non-empty hint, and the reference document's loader rejects a catalogue section.
- **`internal/reference`'s own tests** cover the loader's rules, moved from `internal/cli/reference_test.go` and changed for one tree per command, the description lint, and `Section` on small handmade documents: a null object, an empty array, an array of mixed elements, and a missing description.
- **B7** extends `cmd/adp-bundle`'s build test: no built skill holds `adp-json/`, and each holds every other shared reference and the glossary.
- **SK49–SK52** are reviewed, as acceptance criterion 5 says.

## Slices

### S1: Skills read field meanings from the CLI's reference section

- **Delivers:** the walking skeleton, end to end. The JSON reference document moves to `internal/reference/`, with one result tree per command and `list`'s three differing fields reworded. Every `--json` document carries `reference`, for results and errors. The skills and shared references drop every `adp-json/` read and follow `cli.md`'s new rule, and the bundle carries no `adp-json/`. The catalogues and their pointers stay for now, so some descriptions still point to them: S2 removes both.
- **Acceptance:** J1–J10 pass as scenario rows; `checkAllSeen` passes with the merged trees; B7 passes; `go vet ./... && go test ./...` passes; no SKILL.md or shared reference names `adp-json/`; `adp list --json` on this repository prints a `reference` section.
- **Blocked by:** none

### S2: Warnings carry a hint, and every description stands alone

- **Delivers:** each warning has a `hint` in the JSON output, from `plan.Warnings`. The catalogue sections leave `common.yaml`, with `TestCatalogue`. Every description that points to a catalogue, another command, a form's prose or a spec section is reworded, and the description lint guards it. `cli.md`'s Reporting gives a warning with its hint.
- **Acceptance:** J11, J12 and J13 pass; the description lint passes; SK50 holds on review of `cli.md` and the skills that report warnings.
- **Blocked by:** S1

### S3: Every skill works from its own steps and the output's reference

- **Delivers:** a review of each SKILL.md and shared reference against the commands' prose descriptions, which no longer reach a skill. Each fact a step needs from them is stated in the skill or a shared reference. It also includes the Evidence measurement.
- **Acceptance:** SK49–SK52 hold on review of each of the nine skills, as acceptance criterion 5 says; the PR description gives the spec's Evidence rows measured again with the built CLI, each reference section smaller than the reads it replaces; the bundle builds the nine skills, and Claude Code loads them from `.claude/skills/`.
- **Blocked by:** S2
