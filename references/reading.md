# Reading the repository

Every ADP skill that reads the repository before it writes follows this file: `adp-spec`, `adp-design`, `adp-adr`, `adp-quickfix` and `adp-implement`. Its input is the write plan's `commit`.

## 1. Read at `commit`

Read every file at `commit`, with `git show <commit>:<path>`, and list files with `git ls-tree -r --name-only <commit>`. Never read from the working tree, which may hold other work.

If `git` can't find `commit`, run `git fetch` and try again.

A file already read at `commit` in this session isn't read again, such as when a skill follows this file and then a reference that also follows it.

## 2. What every skill reads

- **The glossaries:** the root `devdocs/glossary.md`, and `<devdocs>/glossary.md` for each project that encloses the code the work touches. For a change, `<devdocs>` is its change folder without its last two parts, `changes/<name>/`. Skip a glossary that doesn't exist.
- **The ADRs:** `adp list --adrs --json --skill-version {{adp-version}}`, following [Calling the CLI](cli.md#calling-the-cli), lists them. Read those that cover the code the work touches.
- **`CLAUDE.md` and `AGENTS.md`** files that cover that code, and the code itself, enough to answer what the codebase can.

## 3. Each skill's own reads

Each skill names only the reads that are its own, such as the spec, the design, or the issue's title and body, and reads them by section 1 too.
