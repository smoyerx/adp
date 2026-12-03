# Agentic Development Protocol

This repository develops the Agentic Development Protocol (ADP), a workflow in which agents do development work through GitHub issues and PRs, and humans approve each step. ADP is a set of Agent Skills, named `adp-*`, and the `adp` CLI they run. Everything ADP has lives in `tools/adp`, and this repository uses ADP for its own work.

In ADP's terms, `tools/adp/docs/adp.md` is this repository's founding document.

## References

`references/` is gitignored. It may hold local clones of other Spec-Driven Development (SDD) toolkits, such as Spec Kit and OpenSpec, kept for reference while developing ADP. Not every developer has them, so committed documents never cite a path in it: cite an outside source by its URL at a commit instead.

## Conventions in this repository

These are this repository's conventions, not ADP's. If ADP moves, it follows the conventions of the repository it moves to.

- Commit titles say what the commit changes, in 50 characters or fewer, with no trailing period and no Conventional Commits prefix. Keep process context, such as review passes, in the body.
- Refer to work by its issue number and title, such as "#3, ADP release and installation", not by informal labels.

Working on ADP itself: see tools/adp/CLAUDE.md.
