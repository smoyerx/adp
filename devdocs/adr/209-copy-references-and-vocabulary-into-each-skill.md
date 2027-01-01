---
status: accepted
superseded_by: null
---
# Build self-contained skills by copying the shared references, and only ADP's vocabulary, into each

## Context

ADP's skills share material: procedures several of them follow, and the terms those procedures and the `adp` CLI's output use. Under the Agent Skills spec, a skill is one directory, and the files it reads resolve inside it. Harnesses install skills in different ways, and some copy each skill's directory on its own. Every skill must read material at the same version as the CLI it calls, which each skill checks before any other call.

ADP is built with ADP, so its scope glossary, `tools/adp/docs/glossary.md`, is both the glossary people developing ADP read and the source of the terms the skills look up. Some of its terms matter only to people developing ADP, such as the test tiers and the release gate, and mean nothing in a repository that uses ADP. A skill reads its terms in an agent's context, where every term it carries costs tokens.

## Decision

The bundle has one source tree: a directory per skill and one shared `references/`. A build copies the whole shared `references/` into each built skill's own `references/`. Skills refer only to paths inside their own directory. The copies are build output and are never committed (see adp.md, Packaging).

The scope glossary stays one file, in two sections: ADP's vocabulary, the terms that what ships uses, and the terms for developing ADP only. The build copies only the vocabulary section, its introduction and its entries unchanged, into each built skill as `references/glossary.md`, under a heading of its own. It fails on an entry that is in neither section.

## Consequences

- Every built skill works however a harness installs it, alone or with the rest.
- Each shared file is written once in the source, and the copies can't drift, since nobody edits them.
- A skill always reads material from the build it came from, at the CLI version its version check requires.
- People developing ADP read one glossary for the scope, as every repository's do. Whoever adds a term puts it in the right section, and the build can't tell whether they chose it correctly: that is for review.
- A shipped entry can't name a term for developing ADP only, since that term isn't there to look up.
- The built bundle holds as many copies of each shared file as there are skills, and every skill carries files it never reads. They're small text files.

## Alternatives considered

- **Shared paths,** such as `../../references/` from each skill. Nothing is copied, but the paths resolve only when the whole tree is installed in its source layout, so installs that copy skills one at a time drop them.
- **The CLI serves the references,** as a command that prints them. There's one copy, but every read is a CLI call, procedure text moves into the binary, and a harness can't show the files as part of the skill. The copies already match the CLI's version through the version check.
- **Copy only the files each skill uses.** The output is smaller, but every skill needs a list to maintain, and a missed file breaks a skill at runtime rather than at build time.
- **Copy the whole glossary,** as the build did when this ADR was written. Nothing is selected, but every user of ADP carries the terms for developing it, and entries that point at documents and issues of ADP's own repository.
- **Two glossary files,** one for ADP's vocabulary and one for developing ADP. The build copies one file whole, but people developing ADP read two glossaries for one scope, where every other repository has one.
- **A mark on each entry** saying which kind it is. One alphabetical list stays, but the build must strip the mark to ship the entry, and the shipped file's opening must be written somewhere other than the glossary.

## Revisit if

The Agent Skills spec gains a way for skills to share files; a harness limits a skill's size in a way the copies exceed; or ADP's vocabulary is needed outside the skills, such as in a published document, where a file of its own would serve better than a section.
