---
status: accepted
superseded_by: null
---
# Parse `design.md` as CommonMark and `ADP-` lines strictly

## Context

The `adp` CLI reads two formats people write: the slice format in `design.md`, and the `ADP-Ticket:` and `ADP-Slice:` lines on GitHub. `design.md` is Markdown, with code blocks, block quotes, setext headings and emphasis, and GitHub renders it as CommonMark. The `ADP-` lines are plain text in PR descriptions and issue bodies, written by hand. Whatever ADP reads must be read the same way every time, without guessing what an author meant (adp.md's principle "Exact in the normal case; a human for everything else").

## Decision

- `design.md` is parsed as CommonMark with no extensions. Only top-level blocks count: slices are the level-3 headings under the design's one `## Slices` heading, and fields are list items in a slice. Emphasis is for readers only.
- `ADP-` lines are read line by line, as plain text, and strictly: a line is valid only if its whole value has the key's form, values are compared whole, and more than one line with the same key is a finding.
- Anything that doesn't fit needs attention. adp.md defines the formats (see adp.md, Document structure and Metadata lines), and the CLI's spec defines the exact grammar (see change #1's `spec.md`, Grammar), which the scenario table tests.

## Consequences

- What ADP reads matches what GitHub renders for `design.md`: nothing in a code block counts, and authors can use emphasis freely.
- CommonMark's corners apply: a stray `---` under a line of text makes a setext heading, which can end the Slices section.
- Typos in a field or a slice are findings, and `adp check` catches them on the PR before they merge.
- A misspelled key such as `ADP-Tikcet:` isn't read at all, so the PR is outside ADP; review is what catches it.

## Alternatives considered

- **Line patterns for `design.md`.** Simpler, but they count code blocks and quoted examples, so they disagree with what GitHub shows.
- **A structured block for slices, such as YAML.** Exact, but less readable in review, and a second representation beside the prose.
- **Lenient values,** accepting near misses such as `#12 34` or `none for now`. They guess what an author meant, which ADP never does.

## Revisit if

`design-invalid` findings or `adp check` failures are common in real use, or the CommonMark corners trip people up more than lenient parsing would.
