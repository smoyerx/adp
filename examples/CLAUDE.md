# Examples

Files for a reader to copy, in `<group>/<tool>/`, grouped by what they show. `setup/` has ways a repository gets `adp`, and `ci/` has the `adp-check` workflows.

- Each example stands alone and cites no documentation, and its tests live elsewhere.
- `docs/install.md` has its own copy of each hook in `setup/` and each workflow in `ci/`, so change both together.
- A test compares the workflows' triggers and job condition with the contract suite's stub `adp-check`, and never reads the documentation.
- `setup/mise/` has no test, since this repository pins `adp` the same way, and its version doesn't follow ADP's releases: it shows how to pin `adp`, whichever release it names.
