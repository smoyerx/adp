# Examples

Files for a reader to copy, grouped by what they show. `setup/<tool>/` has ways a repository gets `adp`, `ci/<tool>/` has the `adp-check` workflows, and `agents/` has the section a repository adds to its `AGENTS.md`.

- Each example stands alone and cites no documentation, and its tests live elsewhere.
- `docs/install.md` has its own copy of each hook in `setup/`, of each workflow in `ci/`, and of the section in `agents/`, so change both together.
- `agents/AGENTS-section.md` isn't named `AGENTS.md`, so that agents working here don't load it as their own instructions.
- A test compares the workflows' triggers and job condition with the contract suite's stub `adp-check`, and never reads the documentation.
- `setup/mise/` has no test, since this repository pins `adp` the same way, and its version doesn't follow ADP's releases: it shows how to pin `adp`, whichever release it names.
