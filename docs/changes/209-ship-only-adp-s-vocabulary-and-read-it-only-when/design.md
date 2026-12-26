# Design: Ship only ADP's vocabulary, and read it only when needed

Change ticket: #209. This design covers *how* the change delivers its spec, `spec.md` in this folder. Terms are defined in `tools/adp/docs/glossary.md`.

## Design

### The glossary's two sections

`tools/adp/docs/glossary.md` stays one file, the `tools/adp` scope's glossary, and gains two `##` sections, in this order. Each one is in alphabetical order:

```markdown
# Glossary: ADP

<the opening, which doesn't ship>

## ADP's vocabulary

<the section's introduction, which ships>

**`<docs>`** — …

## For developing ADP

**GitHub contract suite** — …
```

- **The opening** says the file is the `tools/adp` scope's glossary. It states spec §2.1's rule: a term is ADP's vocabulary when a skill, a shared reference or the `adp` CLI's output uses it, the output's reference section, messages and hints included. It also says that every other term is for developing ADP only, that only the first section ships, as each skill's `references/glossary.md`, and that whoever adds a term puts it in the section the rule gives. It drops the current promise that each entry names the section its rule is in (spec §2.3).
- **The vocabulary section's introduction** is what a user of ADP reads first: "The terms ADP's skills and the `adp` CLI use. Look up a term here when an instruction or the CLI's output uses one you can't interpret." It names no `tools/adp` path and no ADP issue (B14).
- **Citations go,** from every entry: each trailing parenthetical that names where its rule lives, such as "(Packaging; #32's spec §2.3)", and any inside an entry, such as "(Skill set)" in *Outside ADP* (spec §2.3).

**Which section a term goes in** follows the rule, checked against the skills, `references/`, `internal/reference/*.yaml` (the descriptions, not the comments) and the CLI's messages and hints. At `7617224`, these terms are used by nothing that ships, so they go in the second section: Bundle, GitHub contract suite, Home repository, JSON reference document, Local tier, Prerelease, Release, Release gate, Remote tier, Run budget, Runner repository, Scenario table, Skill command, Test build, Test organization and Throwaway repository. Every other term, *ADP's vocabulary* included, is vocabulary, since the shipped file's heading uses it. The slice checks this list again against the source it builds on (SK61).

**Vocabulary entries that name a term for developing ADP only** are reworded so they don't (spec §2.2, B15), changing nothing else in them. At `7617224` these are:

- *ADP's vocabulary*, which names the bundle;
- *Installed skills*, whose *Avoid:* names the bundle and releases;
- *Reference section*, whose *Avoid:* names the JSON reference document;
- *Write command* and *Write plan*, which name a skill command, where "an `adp` command" says the same.

B15 stays a review check, as the spec has it: the names of several development-only terms are everyday words, such as release and bundle, that a word match would flag in ordinary prose.

### The build

The build copies the vocabulary section, not the whole glossary (ADR-209-copy-references-and-vocabulary-into-each-skill, which supersedes ADR-32-copy-references-into-each-skill).

- **`internal/bundle`** gains `Vocabulary(glossary []byte) ([]byte, error)`, in a new `glossary.go`. It reads the file line by line, since the glossary's shape is plain: `##` headings, and entries that are paragraphs starting with `**<term>**`.
    - **It returns** `# ADP's vocabulary`, then every line after `## ADP's vocabulary` up to `## For developing ADP`, unchanged. The introduction and each entry keep their bytes (B11).
    - **It fails, naming the term,** on an entry before the first section, so an entry it can't place (B13). It also fails on a `##` heading other than those two, on either one missing, or on the two out of order, naming the heading.
- **`Assemble`** puts `Vocabulary`'s output at `references/glossary.md`, in place of the whole file, so `Build`, `adp install`, `adp check` and `cmd/adp-bundle` all ship it. Its error reaches `Build`'s caller with `docs/glossary.md:` in front of it.
- **`cmd/adp-bundle`'s `checkCodes`** still reads the whole source glossary: a code span in either section must be a code the CLI gives.
- **The ADR citations** in `bundle.go`'s comments, and `cmd/adp-bundle/main.go`'s package comment, which says the build copies "the glossary", now point to the new ADR and say "ADP's vocabulary from the glossary".

### The lookups

Spec §2.4's two lines:

- **`references/cli.md`, Calling the CLI:** "**Look up any term** a description uses that you can't interpret, such as slice, finding or status, in [`glossary.md`](glossary.md)." becomes "**Only when a description uses a term you can't interpret,** such as slice, finding or status, look it up in [`glossary.md`](glossary.md) by searching for its entry. Don't read the file otherwise."
- **`adp-list`'s step 2** drops "Look up terms in [`references/glossary.md`](references/glossary.md).". The step already follows Calling the CLI, which now holds the rule, so it lives in one place (`tools/adp/CLAUDE.md`, Conventions for changing ADP).

A grep of `skills/` and `references/` for `glossary` at `7617224` finds no other line that sends an agent to `references/glossary.md`. The other mentions are of scope glossaries (`reading.md`, `interviewing.md`, and the `adp-spec`, `adp-design` and `adr.md` steps that add terms), which the spec leaves out of scope (spec §2.6).

### Docs

- **`docs/adp.md`, Packaging:** "A build copies the whole shared `references/`, and the glossary, into every skill's own `references/`" becomes "A build copies the whole shared `references/`, and ADP's vocabulary from the glossary, into every skill's own `references/`".
- **`tools/adp/CLAUDE.md`, Where things are:** "`adp-bundle` copies the shared `references/` and the glossary into each skill (ADR `32-copy-references-into-each-skill`)" becomes "`adp-bundle` copies the shared `references/`, and ADP's vocabulary from the glossary, into each skill (ADR `209-copy-references-and-vocabulary-into-each-skill`)". The `docs/glossary.md` entry in the same list also says the file has two sections, and that only the first ships.

## Test seams

One seam, the build: `build` in `cmd/adp-bundle/build_test.go`, over the embedded source, as #94's B7 tests it. B13 uses a fixture source, an `fstest.MapFS` with one skill and a glossary that has an entry before its first section, given to `bundle.Build`.

- **B11:** `TestB11VocabularyOnly`. It splits the source glossary itself, at the two headings, and checks that each built skill's `references/glossary.md` holds every entry of the first section, byte for byte once stamped, and no entry of the second.
- **B12:** `TestB1SkillDirectories` and `TestB7NoJSONReference`, with `sharedFiles` taking the glossary's built form from `bundle.Vocabulary` instead of the whole file.
- **B13:** `TestB13UnplacedEntry`. The build fails, and its error names the term.
- **B14:** `TestB14VocabularyOpening`. Each built `references/glossary.md` starts with `# ADP's vocabulary`, and has no `tools/adp` and no `#<digits>` before its first entry.
- **B15, SK61–SK63:** review of the PR's diff against the spec, as spec §3 marks them.

Acceptance criterion 3 is by hand, a gap until #106 automates it. The "before" runs use this repository's installed skills at `0.1.0-rc.1`. The "after" runs use a local build of the slices' merged commit, installed into a scratch repository with no open work, as `tools/adp/CLAUDE.md`'s Build, test, install says.

## Slices

### S1: Ship only ADP's vocabulary in the built skills

- **Delivers:** `tools/adp/docs/glossary.md` in its two sections, with every term placed by the rule, the five entries above reworded, and no citations; `bundle.Vocabulary` and the build shipping only the vocabulary section; the doc and comment updates in Docs and The build.
- **Acceptance:** B11–B14 pass, and `TestB1SkillDirectories` and `TestB7NoJSONReference` pass with the vocabulary (B12); `go vet ./... && go test ./...` passes; B15, SK61 and SK62 are reviewed in the PR; `docs/adp.md`'s Packaging and `tools/adp/CLAUDE.md` say what the build copies, as spec §2.5 says (criterion 4, with the ADR in this design).
- **Blocked by:** none

### S2: Skills read the vocabulary only to look up a term

- **Delivers:** the reworded line in `references/cli.md`'s Calling the CLI, and `adp-list`'s step 2 without its glossary line; the by-hand measurement of acceptance criterion 3, before and after the change, posted on #82 and #209.
- **Acceptance:** SK63 is reviewed in the PR; `go test ./cmd/adp-bundle` passes (links and codes); the measurement's 9 after runs, made against a build with both slices, read no `references/glossary.md`, and the results, with the context each run adds, are posted on #82 and #209.
- **Blocked by:** S1
