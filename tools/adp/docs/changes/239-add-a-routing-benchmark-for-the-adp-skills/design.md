# Design: Add a routing benchmark for the adp-* skills

The routing benchmark is a Go program in its own directory, `tools/adp/benchmarks/routing`, with its prompt set beside it as `prompts.json`. For each version of the skills, it reads the source at a git ref or the working tree and builds the skills with `internal/bundle` into a throwaway fixture. It then runs `claude -p` once per prompt and run, in that fixture. The same program serves as the run's `PreToolUse` hook, which lets reads through, and logs and blocks every other call. The run is scored from the hook's log. A comparison prints Markdown, ready to paste into a PR. Its logic is tested in the local tier against recorded runs.

## Design

### Where it lives

- **`tools/adp/benchmarks/`** holds benchmarks, one directory each. Nothing under it ships: the bundle embeds only `skills/`, `references/` and `docs/glossary.md` (`bundle.go`), and a release builds only `./cmd/adp` (`.goreleaser.yaml`). No workflow runs it. `go test ./...` runs its tests with the rest of the local tier.
- **`benchmarks/routing/`** is one `package main`, run from `tools/adp` as `go run ./benchmarks/routing`. It holds the runner and its tests, `prompts.json`, `README.md` and `testdata/`. Code a later benchmark shares moves to `internal/` then, not now.
- **`README.md`** says how to run a comparison, what each flag does, how to read the output and judge it (spec §2.5's rule), the prompt set's format and how to write prompts, and, from S3, the competing-set file's format.

### The prompt set

`prompts.json` is a JSON array. Each entry extends skill-creator's eval-set format, `{"query", "should_trigger"}`:

```json
[
  {"query": "#57 merged, wrap it up", "should_trigger": true, "group": "must-fire", "expected": "adp-closeout"},
  {"query": "jot this flaky test down so we don't lose it", "should_trigger": true, "group": "near-miss",
   "expected": "adp-capture", "among": ["adp-capture", "adp-quickfix", "adp-spec"]},
  {"query": "why does git say my branch has diverged?", "should_trigger": false, "group": "must-stay-quiet", "expected": null}
]
```

- **`group`** is `must-fire`, `near-miss` or `must-stay-quiet`. `should_trigger` is `false` exactly for `must-stay-quiet`.
- **`expected`** is an adp-* skill in `skills/`, or `null` exactly for `must-stay-quiet`.
- **`among`** is only on a near-miss: the skills of its overlap in spec §1, two or more, including `expected`.
- **A local-tier test checks the format,** and that every adp-* skill in `skills/` has must-fire prompts, so a new skill without prompts fails `go test` until it has some. Results are never checked: that stays the reviewer's.

The full set (S2) has 3 must-fire prompts per skill, at least one of them a request that `gh` alone could do, where the skill's work allows one: `adp-pr`, `adp-closeout`, `adp-capture`, `adp-abandon` and `adp-tickets`. It also has 4 near-miss prompts per overlap in spec §1 and 8 must-stay-quiet prompts, 53 in all. The prompts follow skill-creator's guidance: realistic, detailed and casual, with near-misses that are genuinely tricky.

### A comparison

```text
go run ./benchmarks/routing --before <ref> [--after <ref>] [--all] [--runs 1] [--max-turns 4] [--jobs 4] [--model <m>] [--out <dir>]
```

- **The versions.** `--before` is a git ref, such as `origin/main`. `--after` is a ref, or the working tree when omitted. For a ref, the runner extracts that commit's `skills/`, `references/` and `docs/glossary.md` with `git archive`, under the directory's own prefix from `git rev-parse --show-prefix`, so nothing names `tools/adp`. It then builds them in process with the current `bundle.Build`. For the working tree, it reads them from disk. Both versions are built with the same placeholder version, so only the source differs. A source that today's bundle code can't build stops the comparison with the build's error.
- **The affected skills.** A skill is edited when its frontmatter `description` (`bundle.Frontmatter`) differs between the two built versions, and added when it isn't in "before". The affected skills are those, plus every `adp-*` name in an edited or added skill's description, in either version. A body-only change affects nothing. If nothing is affected, the runner says so, suggests `--all`, and runs nothing.
- **The prompts run.** With `--all`, every prompt. Otherwise, each prompt whose `expected` is affected, each near-miss with any skill in `among` affected, and the whole must-stay-quiet group.
- **The order.** Each prompt runs `--runs` times in each version, and the two versions' runs alternate, so drift during a comparison falls on both alike. `--jobs` runs go at once.

### A run

- **The fixture** is a new temporary directory per run: `git init`, a one-line `README.md` committed, and the version's built skills in `.claude/skills/<name>/`. It has no remote. Every run of a comparison gets the same fixture, except for its skills.
- **The command:**

    ```text
    claude -p <query> --output-format stream-json --verbose --max-turns <n> --no-session-persistence
           --settings <run>/settings.json --setting-sources project --strict-mcp-config [--model <m>]
    ```

    It runs in the fixture, with the stream saved as `<run>/stream.jsonl` under `--out`, a temporary directory by default.
- **The hook.** `<run>/settings.json` sets one `PreToolUse` hook, matching every tool, whose command is the runner's own executable (`os.Executable`, valid for the life of a `go run`) as `<exe> hook --log <run>/calls.jsonl`. In hook mode, it reads the call from stdin and appends `{"tool_name", "tool_input"}` to the log. For Read, Glob and Grep, it answers allow. For anything else, it answers deny with `"continue": false`, so the call never executes and the agent stops at once. A hook's deny holds whatever the developer's own settings allow, so `gh` and `adp` never run.
- **Scoring.** The run's choice is its first logged call that isn't Read, Glob or Grep. For a Skill call, the choice is the skill named in its input. For any other call, the choice is no skill, and the output shows the call. With no such call, the choice is no skill, and the stream's `result` event says why: an answer in prose, or the turn limit (`error_max_turns`). A run is correct when the choice equals `expected`. For must-stay-quiet, it's correct when the choice isn't an adp-* skill.
- **The usage limit.** A run whose stream has a `rate_limit_event` whose `status` is `rejected` hit the harness's usage limit, and its answer is the limit's message, not the agent's. The comparison stops at the first such run: it starts no more runs, waits for those under way, and says on stderr how many runs finished, with nothing on stdout, and exits non-zero. Its run logs stay under `--out`.
- **What it ran on.** The harness's version comes from `claude --version`. The model and the number of skills loaded come from each run's `init` event in the stream. S1 confirms which field gives the skills. A comparison whose runs report different models or harness versions stops and says so.

### The output

The runner prints Markdown to stdout. The run logs stay under `--out` for anyone who wants to look closer.

```markdown
### Routing benchmark

| Group | Before | After |
|---|---|---|
| Must fire | 8/9 | 9/9 |
| Near-miss | 10/12 | 11/12 |
| Must stay quiet | 24/24 | 24/24 |

#### Misrouted runs

| Version | Group | Prompt | Expected | Chose |
|---|---|---|---|---|
| Before | Must fire | #57 merged, wrap it up | adp-closeout | Bash: `gh issue close 57` |
| Before | Near-miss | jot this flaky test down so we don't lose it | adp-capture | adp-quickfix |
| After | Near-miss | … | adp-adr | no call: answered in prose |

#### Ran on

- **Harness:** Claude Code 2.1.4
- **Model:** claude-opus-5-5
- **Competing set:** default, `--setting-sources project` and `--strict-mcp-config`; 31 skills loaded before, 31 after
- **Versions:** before `origin/main` (9d37a37543dd), after the working tree (00bb88d9f29c, with uncommitted changes)
- **Prompts:** the affected skills adp-capture, adp-quickfix and adp-spec, and the whole must-stay-quiet group: 23 of 53
- **Runs per prompt:** 1; turn limit 4
```

The misrouted runs are sorted by version, group and prompt, one row per run. The must-stay-quiet "Expected" column reads "no adp-* skill". The runner flags nothing.

### Other competing sets

- **`--own-setup`** drops `--setting-sources project` and `--strict-mcp-config`, so the developer's own skills, plugins and connectors load. The hook still applies, through `--settings`. "Ran on" names it as the developer's own setup, comparable only with their own runs.
- **`--competitors <file>`** adds a pinned set:

    ```json
    {"name": "<set>", "sources": [{"repo": "<git URL>", "commit": "<40 hex digits>", "skills": ["<path to a skill directory>"]}]}
    ```

    The runner fetches each source's commit once into a cache under the user's cache directory (`git fetch --depth 1 <repo> <commit>`), then copies each listed skill directory into every fixture's `.claude/skills/`, next to the adp-\* skills. A competitor whose directory name equals an adp-\* skill's stops the comparison. "Ran on" names the set, each source's repository and commit, and the skills loaded. Fetching is setup: the fixture still has no remote. This change commits no set: whoever needs one adds its file.

### The reminder

A bullet under "Conventions for changing ADP" in `tools/adp/CLAUDE.md`:

> - **Run the routing benchmark when a description changes.** When a PR changes the `description` of an adp-\* skill, or adds an adp-\* skill, run the routing benchmark with Claude Code, as `benchmarks/routing/README.md` says, and give its output in the PR's body. If it isn't run, such as when you use another harness, say so in the PR's body, so that a maintainer with Claude Code can run it before the PR merges.

How to run it and the reviewer's rule live in the README only.

### Size

A full comparison of the 53 prompts at the default of one run, in two versions, is 106 runs. A comparison for one changed skill and its neighbors, with the must-stay-quiet group, is typically 20 prompts, about 40 runs. What a comparison takes from the developer's usage limits grows with its runs: in the first full comparison, every run that finished took 2 turns and about 18,500 input tokens, almost all of it the system prompt and the loaded skills' descriptions. So the defaults are one run per prompt, with more on request, and a turn limit of 4, since a run still only reading after 4 turns has misrouted anyway.

## Test seams

Every row in spec §3 is a `go test` in `benchmarks/routing`, named by its id. They need no harness, network or GitHub.

- **The comparison, with a recorded agent** (RB1–RB10, RB13–RB15). The runner reaches the harness only through one interface, which runs one prompt in one version and returns the run's stream and hook log. The tests give it a recorded agent that replays `testdata/` streams and hook logs. They go through the same parsing the real agent uses, and the tests check the scored choice, the rates and the Markdown output. RB14 checks the "Ran on" lines from the recorded `init` events.
- **The hook's entry point** (RB11, RB12). The tests run hook mode with a call on stdin and a log path, and check the answer on stdout and the line logged.
- **The prompt set's format** (above), and from S3, the competing-set file and its fetch, against a local git repository as the source, through a `file://` URL.

The real `claude` path is exercised only by running a comparison by hand, which is the benchmark itself, not a test.

## Slices

### S1: The routing runner compares two skill versions

- **Delivers:** `go run ./benchmarks/routing` runs a comparison on the default competing set and prints its Markdown output. It covers the versions from refs or the working tree, the affected-skill selection, `--all`, `--runs`, `--max-turns`, `--jobs`, `--model` and `--out`, the fixture, the hook, scoring and the output. Also a seed `prompts.json` with a few prompts in each group, the format test, and `README.md`. The interfaces S2 and S3 use, the prompt format and the fixture's skill list, are settled here.
- **Acceptance:** rows RB1–RB14 pass as `go test` in the local tier. A comparison of the seed set, before `origin/main` against the working tree, run by hand with Claude Code, prints the output above. Nothing under `benchmarks/` is in the bundle or a release.
- **Blocked by:** none

### S2: The full routing prompt set, and the reminder to run it

- **Delivers:** the full prompt set, as the prompt set's section above says. Also the reminder in `tools/adp/CLAUDE.md`, and a line for `benchmarks/` in its "Where things are". Also the runner's defaults, `--runs 1` and `--max-turns 4`, and its stop at the usage limit, as Size and Scoring say, in the runner and `README.md`.
- **Acceptance:** row RB15 passes as `go test` in the local tier. The format test passes with every adp-* skill covered. The set meets spec acceptance criterion 2. The PR's body has the output of a full comparison (`--all`) of the default branch's skills against themselves, on the default competing set (criterion 3). `tools/adp/CLAUDE.md` has the reminder (criterion 4).
- **Blocked by:** S1

### S3: Pinned competing sets and the developer's own setup

- **Delivers:** `--competitors <file>` and `--own-setup`, as Other competing sets says, with the file's format in `README.md`.
- **Acceptance:** local-tier tests parse a competing-set file, fetch a source from a local `file://` repository at its commit, copy its skills into a fixture, and refuse a name that clashes with an adp-* skill. A comparison's "Ran on" names the set and its sources, or the developer's own setup.
- **Blocked by:** S1
