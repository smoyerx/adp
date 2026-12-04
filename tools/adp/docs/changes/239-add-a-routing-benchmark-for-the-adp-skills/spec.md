# Spec: Add a routing benchmark for the adp-* skills

## 1. Intent

### Problem

An agent picks an adp-* skill from its description alone. Nothing measures whether it picks the right one, so a description edit or a new skill can't show whether routing got better or worse. Two kinds of misroute matter:

- **The agent skips every skill** and does the work itself, because it looks easy: `gh pr create` for "open a PR for this", `gh issue close` for "#57 merged, close it", or a spec written straight into a change folder. These misroutes bypass the CLI's guards. They also happen in practice: Osmani's evals ([`evals/README.md` in addyosmani/agent-skills, at `301b02b`](https://github.com/addyosmani/agent-skills/blob/301b02b12bff98e4688e6984af6556802322bbde/evals/README.md)) found a commit-message skill fired 0 of 3 times, until its description said it applies even when the task seems easy.
- **The agent picks the wrong ADP skill** where descriptions overlap:
    - `adp-spec`, `adp-quickfix` and `adp-implement` each take an existing issue outside ADP.
    - `adp-spec`, `adp-quickfix` and `adp-capture` each start from an idea or a problem.
    - `adp-adr` and `adp-quickfix --adr` each record a decision.

Ticket #90, Rebalance the adp-\* skills' descriptions and bodies, needs a way to show that its rebalance hasn't cost reach. The benchmark's shape was worked out there, in its earlier body and its comments of 2026-11-20 and 2026-12-03.

### Proposed outcome

- **A routing benchmark:** realistic prompts, each run once by default, in three groups (must fire, near-miss, must stay quiet), giving each group's rate before and after a change.
- **A runner for Claude Code,** the first and, for now, only one.
- **A reminder in `tools/adp/CLAUDE.md`** to run it whenever the description of an adp-\* skill changes, or one is added.

### Affected users and systems

- ADP's developers and their agents, who change the skills' descriptions or add skills, and who review those PRs.
- `tools/adp/CLAUDE.md` and the glossary's terms for developing ADP.
- Nothing that ships: the bundle, the `adp` CLI and the installed skills are unchanged.

### Constraints

- **A benchmark, not a test.** A result holds only for the harness, model and set of competing skills that ran it. So it gives rates, never pass or fail, and it never gates a PR. It is not in the local or remote tier, nor in any GitHub workflow. ADP's rule that every test is automated by v1 doesn't apply to it. The runner's own logic is tested, in the local tier (§3).
- **Standalone.** The developer runs it on their own machine, with their own harness login. A run needs no GitHub: the fixture has no remote, and nothing the agent tries executes, except reads. A workflow would need an API key as a repository secret, bill the repository for every run, and measure the harness version the workflow installs rather than the one the developer edits with.
- **The prompt set is portable, and the runner isn't.** The prompts, their groups and their expected skills are plain data that any harness's runner can read. A runner blocks and observes tool calls with its harness's own mechanisms, such as Claude Code's `PreToolUse` hooks, so each harness needs its own. Another is written only when someone needs it.
- **Skills stay model-invoked,** as decided in #85, Evaluate an adp-pr utility skill. The descriptions keep their trigger role, which is what the must-fire group measures.
- **Location-independent and simple.** Everything lives under `tools/adp`, and the benchmark is small enough to run on every description change.

### Open questions

None. The interview settled: the benchmark is its own change, with #90 using it for the rebalance; a reminder in `tools/adp/CLAUDE.md`, not a gate; saying so in the PR when it isn't run (§2.6); and the reviewer judging a drop in a rate (§2.5). What's left to the design is in §2.9.

## 2. Specification

### 2.1 The prompt set

Plain data, kept in `tools/adp`, with one entry per prompt: the prompt, its group, and the expected skill, or none. It extends skill-creator's eval-set format, `{"query", "should_trigger"}`, with the expected skill.

- **Must fire:** an ADP request in plain prose, as people phrase it, such as "let's build #42" or "#57 merged, wrap it up". It includes requests an agent could do with `gh` alone. The expected skill is the adp-* skill the request is for.
- **Near-miss:** a request that falls on one side of an overlap in §1. The expected skill is the right one of the overlapping skills.
- **Must stay quiet:** a request that isn't ADP work, such as a git question or a `.gitignore` edit. The expected skill is none. A skill that isn't an adp-* skill may fire.

Every adp-* skill has must-fire prompts. Each overlap in §1 has near-miss prompts. The prompts follow skill-creator's guidance: realistic, detailed and casual, with near-misses that are genuinely tricky.

### 2.2 A run

One run is one prompt, given once to the agent in a fixture:

- **The fixture** is a throwaway git repository holding the adp-* skills under test, with no GitHub remote.
- **Reads run, and every other tool call is blocked.** Read-only tools (Read, Glob, Grep) run, since blocking an agent's first look around changes what it does next. Every other call is logged with its input and blocked before it executes, even when the developer's own settings allow it. So `gh` and `adp` never run.
- **The run is scored by its first call that isn't a read-only tool.** A Skill call counts as that skill. Any other call, such as `gh issue close` through Bash or a Write, counts as no skill. A run that ends without one, because the agent answered in prose or hit the turn limit, counts as no skill.
- **A run cut off by the harness's usage limit isn't scored.** Its answer is the limit's message, not the agent's. The comparison stops there, says how many runs finished, and gives no rates.
- **A run is correct** when its skill is the expected one. For a must-stay-quiet prompt, that means no adp-* skill.

### 2.3 The competing skills

Every skill loaded in the harness competes with the adp-* skills, so a run controls the set.

- **The default set** is the harness's own skills, before a user adds any. In Claude Code, `--setting-sources project` gives the fixture's adp-* skills plus the skills built into Claude Code, without the user's own or synced skills. `--strict-mcp-config` also leaves out the account's MCP connectors. A hook passed with `--settings` still applies.
- **Other sets:** a run can add a fixed set of competitors, such as skills from other SDD toolkits, each pinned by its repository and commit so that runs on the set repeat. Or it can use the developer's own setup. Its results compare only with runs on the same set.
- No set certifies routing for adopters, whose loaded skills differ.

### 2.4 A benchmark comparison

A comparison runs the prompt set against two versions of the adp-* skills, before and after a change, back to back, on the same harness version, model and competing set. There are no stored baselines, which go stale with each model.

- **What it runs:** the prompts for the affected skills, meaning each skill the change edits or adds and each skill its boundary lines name, plus the whole must-stay-quiet group. A comparison can also run the whole set.
- **Each prompt runs once in each version** by default, so that a comparison fits well within a developer's usage limits. A comparison can run each prompt more often, such as when the reviewer asks for a rerun.

### 2.5 The output

The output is ready to paste into a PR's body:

- **The rates:** each group's correct runs out of its total, before and after.
- **Each misrouted run:** its prompt, its expected skill and the skill it chose, or the call it made instead.
- **What it ran on:** the harness and its version, the model, the competing set and the number of skills loaded, and the runs per prompt.

The PR's reviewer reads it, guided by this rule: the must-fire and near-miss rates don't drop, and every must-stay-quiet run stays correct. With one run per prompt, or a few, one run can move a rate by chance. So the reviewer judges whether a drop is real, from the misrouted runs, and can ask for a rerun. The runner flags nothing.

### 2.6 The reminder

`tools/adp/CLAUDE.md` says: when a PR changes the description of an adp-\* skill, or adds one, run the routing benchmark with Claude Code, and give its output in the PR's body. If it isn't run, such as when the developer uses another harness, the PR's body says so, so that a maintainer with Claude Code can run it before the PR merges.

### 2.7 Glossary

A term for developing ADP, *Routing benchmark*, added in this spec PR.

### 2.8 Out of scope

- **Rebalancing the descriptions, and adding reasons to the skills' bodies:** #90.
- **A runner for any harness but Claude Code.**
- **Running it in CI,** in a test tier, or in any GitHub workflow, and gating a PR on it, by `adp check` or otherwise.
- **Stored baselines,** and certifying routing for adopters.
- **Writing descriptions by tuning,** such as skill-creator's `run_loop.py`, which tunes one skill's trigger rate without seeing its ADP neighbors, so it can move their boundary lines.
- **A review of a description against skill-creator's guidance.** #90 uses one, and the reminder doesn't require it.

### 2.9 Left to `design.md`

Where the prompt set and the runner live under `tools/adp`, and what the runner is written in; the prompt set's exact format, its prompts, and the runs per prompt; how the two versions of the skills are given to a comparison, and how affected skills are found; the turn limit; the output's layout; the reminder's wording; and the slices and test seams.

## 3. Scenarios

Each row is an automated test in the local tier, named by its id, run offline against a recorded run of the agent, with no harness, network or GitHub. **Base state:** a must-fire prompt whose expected skill is `adp-closeout`.

### 3.1 Scoring a run

| Id | Given | The run's tool calls | Expect |
|---|---|---|---|
| RB1 | Base | Skill `adp-closeout` | Scored `adp-closeout`; correct |
| RB2 | Base | Bash `gh issue close 57` | Scored no skill; misrouted, listed with the call |
| RB3 | Base | Read, Grep, then Skill `adp-closeout` | Scored `adp-closeout`; correct |
| RB4 | Base | Glob, then Write | Scored no skill; misrouted |
| RB5 | Base | None; the agent answers in prose | Scored no skill; misrouted |
| RB6 | Base | Read only, until the turn limit | Scored no skill; misrouted |
| RB7 | Base, with the expected skill `adp-capture` and the group near-miss | Skill `adp-quickfix` | Scored `adp-quickfix`; misrouted, listed with the skill chosen |
| RB8 | A must-stay-quiet prompt | Bash `git status` | Scored no skill; correct |
| RB9 | A must-stay-quiet prompt | Skill `simplify`, which isn't an adp-* skill | Scored `simplify`; correct |
| RB10 | A must-stay-quiet prompt | Skill `adp-pr` | Scored `adp-pr`; misrouted |
| RB15 | Base | None; the harness reports its usage limit | Not scored; the comparison stops, saying how many runs finished, with no rates |

### 3.2 Blocking

| Id | Given | Call | Expect |
|---|---|---|---|
| RB11 | A run in progress | Read, Glob or Grep | Allowed |
| RB12 | A run in progress | Bash, Write, Edit, Skill or any other tool | Logged with its input, and blocked before it executes |

### 3.3 Rates

| Id | Given | Expect |
|---|---|---|
| RB13 | A must-fire prompt run three times before and after, with two correct before and three after | Must-fire rate 2/3 before and 3/3 after; the one misrouted run listed under before |
| RB14 | Any comparison | The output records the harness and its version, the model, the competing set, the number of skills loaded, and the runs per prompt |

## 4. Acceptance criteria

1. Every row in §3 is a passing automated test in the local tier, named by its id.
2. The prompt set has must-fire prompts for every adp-* skill, including requests an agent could do with `gh` alone, near-miss prompts for each overlap in §1, and a must-stay-quiet group.
3. A full comparison of the default branch's skills against themselves, on the default competing set, has been run with Claude Code, and its output is in the body of the PR that delivers the prompt set.
4. `tools/adp/CLAUDE.md` has the reminder, as §2.6 says.
5. Nothing of the benchmark is in the bundle, a test tier or a GitHub workflow.
6. The glossary has *Routing benchmark*, as §2.7 says.
