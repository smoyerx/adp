# Spec: Ship only ADP's vocabulary, and read it only when needed

Change ticket: #209. This spec covers *what* the change delivers. How it's built is in `design.md`. It changes what #32's spec says the build copies into each skill (`tools/adp/docs/changes/32-adp-skill-bundle-and-ticket-handling-skills/spec.md`, §2.1, Build), here called *#32's spec*. Where they differ, this spec governs. Terms are defined in `tools/adp/docs/glossary.md`.

## 1. Intent

### Problem

`tools/adp/docs/glossary.md` serves two purposes. It is the `tools/adp` scope's glossary, for developing ADP, and it is ADP's vocabulary, which the build copies into every skill as `references/glossary.md`. In any other repository these would be separate. Here they coincide, because ADP is built with ADP. So terms that matter only to people developing ADP ship to every user of ADP: Remote tier, Local tier, Runner repository, Test organization, Throwaway repository, Home repository, Release gate, Run budget, GitHub contract suite and Scenario table. Each entry also ends with a citation, such as "(Packaging; #32's spec §2.3)". In a user's repository it points nowhere: `adp.md` and ADP's specs don't ship, and #32 there is some other issue.

The skills also read the whole glossary whether they need a term or not. Two lines ask for it, both meant as lookups: `adp-list` step 2 ("Look up terms in `references/glossary.md`") and `cli.md`'s Calling the CLI ("Look up any term a description uses that you can't interpret"), which every skill that calls the CLI follows.

This is one of the separate changes #82, Bring adp-list and adp-closeout run time close to the CLI's, is worked as ("fewer or smaller glossary reads").

**Evidence.** #82's comments of 2026-11-18 measured `adp-list` with headless runs on a fresh context, 3 runs each of `/adp-list 1`, `/adp-list 94` and `/adp-list`, on a repository with no open work. In 8 of 9 runs after #94, and in all 9 runs measured for #103, the agent read all of `glossary.md` (11.7 KB, about 4.5K tokens) before calling the CLI. That's a third to a half of the context `adp-list` adds; the one run that skipped it added 9.9K tokens instead of 14.6K.

### Proposed outcome

- **One glossary still,** `tools/adp/docs/glossary.md`, holding every term, so people developing ADP read one scope glossary, as ADP's own reading rule already says. Each term is marked as ADP's vocabulary or not.
- **The bundle ships only ADP's vocabulary,** as each skill's `references/glossary.md`.
- **No entry carries a citation,** in the source or the shipped copy.
- **A skill reads ADP's vocabulary only to look up a term it needs.** A run that needs no term, such as an `adp-list` run on a repository with no open work, reads none of it.

### Affected users and systems

- Developers and their agents, who run the skills: a smaller glossary, read less often.
- People developing ADP, who mark each term they add.
- The build (`adp-bundle` and `adp install`), which ships only the vocabulary.
- `tools/adp/docs/glossary.md`, `references/cli.md`, `adp-list`'s SKILL.md, `adp.md`'s Packaging, `tools/adp/CLAUDE.md`, and ADR `32-copy-references-into-each-skill`.

### Constraints

- **As #54's spec §1 Constraints:** agents draft and humans decide, nothing ties ADP to this repository, Claude Code only for now, simplicity first, and every test automated where it reasonably can be.
- **Skills keep their paths.** A skill still finds the vocabulary at `references/glossary.md`, inside its own directory (ADR `32-copy-references-into-each-skill`).
- **ADP's rules for every repository don't change.** `reading.md` and `interviewing.md` name no ADP-specific file; a repository's scope glossaries work as before.

### Open questions

None. The interview settled: one glossary with marked terms, filtered by the build, rather than two files (§2.1, §2.2); which terms are vocabulary (§2.1); dropping citations everywhere rather than only from the shipped copy (§2.3); and that no after-run may read the glossary (§4). What's left to the design is in §2.7.

## 2. Specification

### 2.1 One glossary, two kinds of term

- **`tools/adp/docs/glossary.md` holds every term** for the `tools/adp` scope, as now, and stays its scope glossary.
- **Each term is either ADP's vocabulary or for developing ADP only,** and the glossary marks which.
- **A term is ADP's vocabulary when what ships uses it:** a skill, a shared reference, or the `adp` CLI's output, its reference section, messages and hints included. Every other term is for developing ADP only.
- **The glossary's opening says so:** how terms are marked, the rule above, and that only the vocabulary ships. Whoever adds a term marks it by that rule.

### 2.2 What the bundle ships

- **Each built skill's `references/glossary.md` holds exactly ADP's vocabulary:** every term marked as vocabulary, each entry as written in the source, and no other term.
- **Its opening names it as ADP's vocabulary,** for someone using ADP in their own repository. It names no `tools/adp` path and no ADP issue.
- **No shipped entry names a term for developing ADP only,** such as in a *Contrast* or *Avoid*, since that term isn't there to look up.
- **The build fails** on a glossary entry it can't place as one kind or the other.

Where #32's spec §2.1, Build, said the build copies `tools/adp/docs/glossary.md` whole, it now copies only the vocabulary from it.

### 2.3 Entries carry no citations

- **No entry in `tools/adp/docs/glossary.md` ends with a citation,** such as "(Packaging; #32's spec §2.3)", naming where its rule lives. An entry holds what `interviewing.md`'s Terms and the glossaries says: a definition, what to call the thing and what to avoid calling it, and its relationships to other terms.
- **This change removes the existing citations,** and the opening's promise that each entry names the section its rule is in.

### 2.4 Reading terms only when needed

- **No skill or shared reference tells an agent to read `references/glossary.md`** except to look up a term it needs and can't interpret.
- **`adp-list`'s step 2 and `cli.md`'s Calling the CLI** are reworded to say that, with no change to what a skill does with a term once it has looked it up.

### 2.5 Docs and decisions

- **`adp.md`'s Packaging and `tools/adp/CLAUDE.md`,** which say the build copies "the glossary" into each skill, say it copies ADP's vocabulary from the glossary.
- **ADR `32-copy-references-into-each-skill`,** whose decision copies "the whole shared `references/`, and the glossary", is revisited in the design.

### 2.6 Out of scope

- **Glossary reads in the interviewing skills.** `reading.md` has `spec`, `design`, `adr`, `quickfix` and `implement` read the scope glossaries of the code the work touches. That's ADP's rule for every repository, and unchanged.
- **Rewriting definitions,** beyond removing citations and fixing a shipped entry that names a term for developing ADP only (§2.2).
- **Automating the measurement** of §4, which is #106, Benchmark the skills' run time and context.
- **The rest of #82:** output length, latency per turn and CLI speed.

### 2.7 Left to `design.md`

How terms are marked, such as two sections or a mark on each entry; how the build selects them, and whether it can check §2.2's last two rules itself; the shipped file's opening; the exact rewording of §2.4's two lines; and what becomes of ADR `32-copy-references-into-each-skill`, with an ADR if the decision changes.

## 3. Scenarios

**Base state:** the source tree with this change built, its glossary holding terms of both kinds. **How each row is checked:** a row marked *Test* is an automated test named by its id, run offline; a row marked *Review* is checked by review (§4). Ids continue #32's, #54's and #94's B and SK rows.

### 3.1 The build

| Id | Given | Action | Expect | Checked by |
|---|---|---|---|---|
| B11 | Base | The build | Every skill's `references/glossary.md` holds every vocabulary term and no other, each entry byte for byte as in the source | Test |
| B12 | Base | The build | As #94's spec B7 otherwise: every other shared reference in each skill, and no `adp-json/` | Test |
| B13 | A glossary entry the build can't place as vocabulary or for developing ADP only | The build | Fails, naming the term | Test |
| B14 | Base | Reading a built `references/glossary.md` | Its opening names it as ADP's vocabulary, and names no `tools/adp` path and no ADP issue | Test |
| B15 | Base | Reading the shipped vocabulary | No entry names a term for developing ADP only | Review |

### 3.2 The glossary and the skills

| Id | Given | Action | Expect | Checked by |
|---|---|---|---|---|
| SK61 | `tools/adp/docs/glossary.md` | Reading it | Every term is marked; each term that a skill, a shared reference or the CLI's output uses is marked as vocabulary, and each other term isn't; Remote tier, Local tier, Runner repository, Test organization, Throwaway repository, Home repository, Release gate, Run budget, GitHub contract suite and Scenario table are for developing ADP only | Review |
| SK62 | `tools/adp/docs/glossary.md` | Reading it | No entry ends with a citation; the opening states §2.1's rule and makes no promise of citations | Review |
| SK63 | The skills and shared references | Reading them | Nothing tells an agent to read `references/glossary.md` except to look up a term it needs and can't interpret | Review |

## 4. Acceptance criteria

1. Every *Test* row in §3 is an automated test, named by its id, that passes on Linux and macOS without network access.
2. Every *Review* row in §3 has been reviewed against this spec, the glossary, the skills and the CLI's output.
3. #82's 2026-11-18 measurement of `adp-list` is run again, by hand, before and after this change: headless, on a fresh context, 3 runs each of the same three forms, on a repository with no open work. **None of the 9 after runs reads `references/glossary.md`.** The results, with the context each run adds, are posted on #82 and #209. This is a by-hand step, a gap until #106 automates it.
4. `adp.md`'s Packaging, `tools/adp/CLAUDE.md` and ADR `32-copy-references-into-each-skill` say what the build copies as §2.5 says, or the ADR is superseded by one that does.
