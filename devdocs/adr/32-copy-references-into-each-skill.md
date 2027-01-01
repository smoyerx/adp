---
status: superseded
superseded_by: ADR-209-copy-references-and-vocabulary-into-each-skill
---
# Build self-contained skills by copying the shared references into each

## Context

ADP's skills share material: procedures several of them follow, the JSON reference document that describes the `adp` CLI's output, and the glossary. Under the Agent Skills spec, a skill is one directory, and the files it reads resolve inside it. Harnesses install skills in different ways, and some copy each skill's directory on its own. Every skill must read material at the same version as the CLI it calls, which each skill checks before any other call.

## Decision

The bundle has one source tree: a directory per skill and one shared `references/`. A build copies the whole shared `references/`, and the glossary, into each built skill's own `references/`. Skills refer only to paths inside their own directory. The copies are build output and are never committed (see adp.md, Packaging).

## Consequences

- Every built skill works however a harness installs it, alone or with the rest.
- Each shared file is written once in the source, and the copies can't drift, since nobody edits them.
- A skill always reads material from the build it came from, at the CLI version its version check requires.
- The built bundle holds as many copies of each shared file as there are skills, and every skill carries files it never reads. They're small text files.

## Alternatives considered

- **Shared paths,** such as `../../references/` from each skill. Nothing is copied, but the paths resolve only when the whole tree is installed in its source layout, so installs that copy skills one at a time drop them.
- **The CLI serves the references,** as a command that prints them. There's one copy, but every read is a CLI call, procedure text moves into the binary, and a harness can't show the files as part of the skill. The copies already match the CLI's version through the version check.
- **Copy only the files each skill uses.** The output is smaller, but every skill needs a list to maintain, and a missed file breaks a skill at runtime rather than at build time.

## Revisit if

The Agent Skills spec gains a way for skills to share files, or a harness limits a skill's size in a way the copies exceed.
