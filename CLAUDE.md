# Agentic Development Protocol

This repo is for designing, developing, and documenting the Agentic Development Protocol (ADP).

- ADP is a structured methodology for guiding autonomous agents through complex development tasks.
- ADP uses GitHub Issues and Pull Requests (PRs) for traceability, coordination, collaboration and human oversight.
- ADP is a minimalistic monorepo-native workflow for medium sized development teams.
- ADP is implemented as a collection of Agent Skills.

The high-level specification for the initial version of ADP is documented in tools/adp/docs/adp.md.

## References

`references/` is gitignored. It may hold local clones of other Spec-Driven Development (SDD) toolkits, such as Spec Kit and OpenSpec, kept for reference while developing ADP. Not every developer has them, so committed documents never cite a path in it: cite an outside source by its URL at a commit instead.

## Conventions in this repository

These are this repository's conventions, not ADP's. If ADP moves, it follows the conventions of the repository it moves to.

- Commit titles say what the commit changes, in 50 characters or fewer, with no trailing period and no Conventional Commits prefix. Keep process context, such as review passes, in the body.
- Refer to work by its issue number and title, such as "#3, ADP release and installation", not by informal labels.

Working on ADP itself: see tools/adp/CLAUDE.md.
