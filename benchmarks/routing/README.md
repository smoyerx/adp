# Routing benchmark

The routing benchmark measures whether an agent picks the right adp-\* skill from its description. It gives each prompt in `prompts.json` to Claude Code several times, in two versions of the skills, and prints each group's rate before and after, ready to paste into a PR's body.

It's a benchmark, not a test. A result holds only for the harness version, model and set of competing skills that ran it, so it gives rates, never pass or fail. No test tier and no workflow runs it, and it gates nothing. Its own logic is tested with `go test`, offline, against recorded runs in `testdata/`.

## Changing a skill's description

- **What a description holds.** An adp-\* skill's `description` is the text an agent picks the skill by, so it says three things, in this order: what the skill produces, in one clause, keeping only details that help pick it, such as "read-only" or "one confirmation"; when to use it, in the verbs and situations people use, casual as well as formal, and that it applies even when `gh` alone looks simpler, where that's a likely misroute; and its boundary lines. It leaves out how the skill checks its input and which `adp` commands it runs. It quotes no example request, which could fit it to the routing benchmark's prompts. Its length is a side effect, within the 1,024 characters `adp-bundle` allows. The shape is from [skill-creator's description guidance](https://github.com/anthropics/skills/blob/b0cbd3df1533b396d281a6886d5132f623393a9c/skills/skill-creator/SKILL.md).
- **Routing benchmark when a description changes.** When a PR changes the `description` of an adp-\* skill, or adds an adp-\* skill, the routing benchmark should run with Claude Code, as [Running a comparison](#running-a-comparison) says, and the PR's body gives its output. A run uses a lot of the developer's usage limits ([Running a comparison](#running-a-comparison) gives its number of runs), so ask the developer before running it. They may defer it, such as when another planned change will run it soon, or when they use another harness. The PR's body then says it was deferred and why. A deferred benchmark runs before the next release, as [Cutting a release](../../RELEASING.md) says.

## Running a comparison

From the repository root, logged in to Claude Code:

```bash
go run ./benchmarks/routing --before origin/main
```

That compares the skills at `origin/main` with the skills in the working tree. It runs the prompts of the affected skills, and the whole must-stay-quiet group. The Markdown goes to stdout, and progress to stderr. A run needs no GitHub and no API key: it runs `claude -p` with your own login.

| Flag | Default | What it does |
|---|---|---|
| `--before <ref>` | required | The git ref of the skills before the change, such as `origin/main`. |
| `--after <ref>` | the working tree | The git ref of the skills after the change. |
| `--all` | off | Run every prompt, not only the affected skills' prompts. |
| `--runs <n>` | 1 | How many times each prompt runs, in each version. |
| `--max-turns <n>` | 4 | The agent's turn limit in each run. A run that is still only reading after 4 turns has misrouted anyway. |
| `--jobs <n>` | 4 | How many runs go at once. |
| `--model <m>` | the harness's default | The model to run. |
| `--out <dir>` | a new temporary directory | Where each run's settings, stream and hook log are kept. |
| `--own-setup` | off | Run on your own setup, as [Other competing sets](#other-competing-sets) says. |
| `--competitors <file>` | none | Add a pinned set of skills, as [Other competing sets](#other-competing-sets) says. Not with `--own-setup`. |
| `--after-only` | off | Run only the after version, when you already have the before rates, such as on a rerun after editing a description. `--before` still picks the prompts. |

- **The versions.** For a ref, the runner extracts the commit's `skills/`, `references/` and `devdocs/glossary.md`, and builds them with today's bundle code. A version up to `v0.1.0-rc.11` has its glossary in `docs/`, and the runner reads it there. For the working tree, it reads them from disk. Both are built with the same placeholder version, so only the source differs. If today's bundle code can't build a source, the comparison stops with the build's error.
- **The affected skills.** A skill is affected when its `description` changed, or when it's new. Every adp-\* skill that an edited or new description names is also affected, in either version. A change to a skill's body affects nothing. If nothing is affected, the runner says so and runs nothing, and `--all` runs every prompt anyway.
- **The order.** The two versions' runs alternate, so drift during a comparison falls on both alike.
- **Your usage limits.** Every run uses your Claude Code login, so a comparison counts against your usage limits by its number of runs: prompts × `--runs` × 2, or × 1 with `--after-only`, which it says before it starts. If a run hits your usage limit, the comparison stops: it says how many runs finished, and prints no rates, since the limit's message isn't the agent's answer. Run it again once the limit resets.

## A run

Each run gets a new fixture: a git repository with one commit and no remote, holding the version's skills in `.claude/skills/`. Each job slot (`--jobs`) has one fixed fixture path with a neutral name, `<tmp>/routing-fixtures/project-<n>`. Before every run, the runner rebuilds the fixture from scratch and removes the per-project state that Claude Code keeps for that path, such as auto-memory, under `~/.claude/projects/` (or `$CLAUDE_CONFIG_DIR`). So runs stay independent, and their prompts share a prefix that the harness can cache. A lock file, `<tmp>/routing-fixtures/.lock`, keeps two comparisons from sharing a slot. If a stopped comparison leaves it behind, the next one stops and names it: remove it if no comparison is running.

By default, Claude Code runs the prompt there with `--setting-sources project` and `--strict-mcp-config`. This is the default competing set: the fixture's adp-\* skills and the skills built into Claude Code, without your own skills, plugins or connectors. [Other competing sets](#other-competing-sets) says how to run on another.

A `PreToolUse` hook, which is this program as `routing hook`, sees every tool call. Read, Glob and Grep run. Every other call is logged and blocked before it executes, whatever your own settings allow, and the run stops. So `gh` and `adp` never run.

The run is scored by its first call that isn't Read, Glob or Grep. A Skill call counts as that skill. Any other call, such as `gh issue close` through Bash, counts as no skill. So does a run that ends without such a call, because it answered in prose or hit the turn limit. A run is correct when its skill is the expected one. For a must-stay-quiet prompt, it's correct when the skill isn't an adp-\* skill.

## Other competing sets

Every skill loaded in the harness competes with the adp-\* skills, so a result holds only for the set it ran on. Compare it only with runs on the same set. No set certifies routing for adopters, whose loaded skills differ.

- **`--own-setup`** runs without `--setting-sources project` and `--strict-mcp-config`, so your own skills, plugins and connectors load. The hook still applies. "Ran on" names it as your own setup, comparable only with your own runs.
- **`--competitors <file>`** adds a pinned set to the default set: skills from other repositories, such as other SDD toolkits, each fixed to a commit so that runs on the set repeat. "Ran on" names the set, each source's repository and commit, and its skills.

A competing-set file is JSON:

```json
{"name": "sdd-toolkits", "sources": [
  {"repo": "https://github.com/example/toolkit.git", "commit": "0123456789abcdef0123456789abcdef01234567",
   "skills": ["skills/plan", "skills/tasks"]}
]}
```

- **`name`** names the set in "Ran on".
- **`repo`** is any URL `git fetch` takes, and **`commit`** is a full commit id, 40 hex digits in lower case.
- **`skills`** lists the skill directories in that commit, each holding a `SKILL.md`. Each is copied into every fixture's `.claude/skills/`, named by its directory's last part, next to the adp-\* skills.

The runner fetches each source's commit once, with `git fetch --depth 1`, into a cache under your user cache directory (`adp-routing/competitors`), and reads it from there afterwards. Fetching is setup: the fixtures still have no remote. The comparison stops if a skill is listed twice, or is named like an adp-\* skill in either version. This repository commits no set: whoever needs one writes its file.

## Reading the output

- **The rates:** each group's correct runs out of its total, before and after. A dash means the comparison ran none of the group's prompts.
- **With `--after-only`,** every Before rate is a dash, and "Ran on" says the before version wasn't run. Compare the After rates with the before rates of an earlier run only if both ran on the same harness version, model and competing set.
- **Misrouted runs:** each run that wasn't correct, with its prompt, its expected skill, and the skill it chose. If it chose no skill, the row shows the call it made instead, or why it ended without one.
- **Ran on:** the harness and its version, the model, the competing set and the number of skills loaded, the two versions, the prompts run, and the runs per prompt. If the runs report different models or harness versions, the comparison stops, since their rates wouldn't compare.

The reviewer judges the result with one rule: the must-fire and near-miss rates don't drop, and every must-stay-quiet run stays correct. With one run per prompt, or a few, one run can move a rate by chance. So the reviewer judges whether a drop is real from the misrouted runs, and can ask for a rerun, such as with `--runs 3`. The runner flags nothing.

## The prompt set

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
- **`expected`** is an adp-\* skill in `skills/`, or `null` exactly for `must-stay-quiet`.
- **`among`** appears only on a near-miss. It lists the skills whose descriptions overlap there, two or more, including `expected`.

`go test` checks this format. It also checks that every adp-\* skill in `skills/` has must-fire prompts, so a new skill fails until it has some. It never checks results.

### Writing prompts

Write prompts the way people really ask: realistic, detailed and casual, as skill-creator's guidance says.

- **Must fire:** an ADP request in plain prose, such as "#42 isn't blocked anymore, let's build that slice". Include requests an agent could do with `gh` alone, such as closing an issue or opening a PR. Those are the requests most likely to skip the skill.
- **Near-miss:** a request on one side of an overlap between skills, such as `adp-capture`, which starts from a conversation, and `adp-quickfix`, which starts from an issue. Make it genuinely tricky, not an easy pick.
- **Must stay quiet:** a request that isn't ADP work, such as a git question or a `.gitignore` edit. A skill that isn't an adp-\* skill may fire.
