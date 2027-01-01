---
status: accepted
superseded_by: null
---
# Have the CLI's JSON output describe its own fields

## Context

ADP's skills decide only from the `adp` CLI's `--json` output, and a field's meaning must be read, not guessed: which PRs a list counts, when a value is null. That meaning was documented in YAML files copied into every skill, and every skill read the shared file and its command's file before each result. The reads cost a model turn and tens of kilobytes of context per call, mostly fields, shapes and catalogue entries the output in hand didn't contain. Agents also skipped them, which only a human caught. The skills and the CLI ship at one version, which each skill checks before any other call.

## Decision

Every JSON document the CLI prints carries a `reference` object: each field present in that document, by its path, with its description. The descriptions are written once, in YAML in the CLI's source, keyed by command and path, and embedded in the binary. The skills carry no copy and read a field's meaning from the output. The catalogues of findings, hints, warnings and refusals live only in the CLI's code, and each finding, report, warning and refusal carries its hint in the output.

This takes up, for field descriptions only, the alternative "The CLI serves the references" that ADR-32-copy-references-into-each-skill rejected. That ADR's decision stands for everything else the skills share.

## Consequences

- A skill reads exactly the descriptions that apply, in the same call and the same turn, and can't skip them.
- Measured at `37d4b74`, a reference section was 82–99% smaller than the reads it replaces.
- Every `--json` document grows by its reference section, including the smallest ones.
- A description must stand on its own: it can't point to a catalogue, to another command's output or to a document the skills don't carry.
- A command's forms share one description per path, so a field that means different things in two forms of one command needs one description that covers both.
- Whoever writes a skill reads the YAML in the CLI's source, not in the bundle.

## Alternatives considered

- **Keep copying the YAML into each skill, and make the reads smaller or mandatory.** No change to the CLI, but every read still costs a turn, still carries fields that aren't in the output, and is still only an instruction that an agent can skip.
- **A command that prints the reference,** such as `adp help json`. One copy and no bundle files, but a skill still makes a separate call, and gets the whole reference rather than what applies.
- **Descriptions chosen by context,** giving only the sentence that applies to this output. Smaller still, but each description becomes code with branches to test, for savings that matter only once the reference section is the remaining cost.

## Revisit if

The reference section becomes a measurable share of a skill run's context or time, as #82's benchmark measures it, or a consumer of `--json` other than ADP's skills needs the output without it.
