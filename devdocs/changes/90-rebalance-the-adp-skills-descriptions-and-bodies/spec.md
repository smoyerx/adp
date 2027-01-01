# Spec: Rebalance the adp-* skills' descriptions and bodies

## 1. Intent

### Problem

A review of the adp-\* skills against Anthropic's skill-creator guidance found two gaps in their text. Their structure holds up: short `SKILL.md` files, detail in references read when needed, exact work in the CLI, and explicit stop conditions.

- **Descriptions say how a skill works more than when to use it.** A description is the only text an agent has in context on every turn, and it's what the agent uses to pick a skill. About 60% of each one says how the skill works, such as "It checks the input through the adp CLI … and opens the spec PR through adp pr". That text is much the same in every skill, so it doesn't help an agent tell them apart. The part that says when to use the skill is short and formal, but people type "let's build #42" or "#57 merged, wrap it up" as often as "implement a slice ticket". Size isn't the problem. The eleven descriptions have a median of 539 characters, within the range of other toolkits (medians of 125 to 462).
- **Bodies give few reasons.** Most bodies don't explain their rules. An agent follows a rule more reliably, and applies it better to cases the rule didn't foresee, when it knows why the rule exists. For example, adp-list's "Don't add statuses, findings or fixes of your own" has a reason, settled in #82: the answer would no longer be the CLI's. But the reason isn't in the skill. Reasons like this exist in `docs/adp.md` and the ADRs, which the skills don't load.

Nothing kept descriptions in this shape, either. No convention says what a description holds, so the next edit or new skill can drift back.

### Proposed outcome

- **Rebalanced descriptions:** each adp-\* description says what the skill produces in one clause, then when to use it, in the words people use, then its boundary lines. It may come out shorter or longer. Its length is a side effect.
- **Reasons where they pay:** a short reason on each rule an agent is likely to bend, not on every rule.
- **A lasting convention** for descriptions, in `tools/adp/CLAUDE.md`.
- **Evidence that routing held:** the routing benchmark's rates after the change, in the PR that changes the descriptions, compared with the known rates before it.

### Affected users and systems

- Agents that pick and run the adp-\* skills, in any harness, and the developers who use them.
- ADP's developers, who write and change the skills.
- `tools/adp/skills/*/SKILL.md`, with their descriptions and bodies, and `tools/adp/CLAUDE.md`. The skills reach repositories, this one included, with the next release.

### Constraints

- **Harness neutrality.** skill-creator's guidance is written for Claude, but the text must work in any harness. ADP takes the guidance's description shape as its own convention. It doesn't ask developers to review descriptions against skill-creator, since that works only for a developer using Claude.
- **Skills stay model-invoked,** as decided in #85, Evaluate an adp-pr utility skill. So the descriptions keep their trigger role.
- **Each rule lives in one place.** A reason in a skill briefly restates the rationale in `docs/adp.md` or an ADR, and adds nothing to it. It doesn't point to them: they don't ship with a release, so an agent in another repository can't read them.
- **Outcomes, not process.** Where a rule an agent would bend is a step of process, the fix is to state the outcome it's for, which carries its own reason, rather than to justify the step.
- **Simplicity.** Reasons only where they pay. A description stays within the 1,024 characters that `adp-bundle` allows.

### Open questions

None. The interview settled: the full flow, not a quickfix; the spec gives the test for which rules get reasons, and the design picks them (§2.2); and a description convention in `tools/adp/CLAUDE.md`, with no review step against skill-creator (§2.3).

## 2. Specification

### 2.1 Descriptions

Every adp-\* skill's `description` has three parts, in this order:

- **What it produces,** in one clause, such as "writes spec.md and opens the spec PR". It keeps only the details that help an agent pick the skill, such as "read-only" or "one confirmation". How the skill checks its input, and which `adp` commands it runs, are left out.
- **When to use it:** the requests as people phrase them, casual as well as formal, and that the skill applies even when the task looks easy to do with `gh` alone, where that's a likely misroute.
- **Its boundary lines:** each "To X, use Y" line that sends a near-miss to another skill. Each existing boundary line stays, reworded only where the rebalance needs it.

A skill's behavior doesn't change because of its description. Each description still names exactly what the skill does.

### 2.2 Reasons in the bodies

A rule gets a reason when an agent is likely to bend it and its reason isn't obvious from the rule itself. The design lists the rules that pass this test.

- **The reason is short,** a clause or a sentence beside the rule.
- **It stands in the skill.** It restates its rationale from `docs/adp.md` or an ADR, briefly, and says nothing the rationale doesn't. It never points to anything that doesn't ship with a release, such as `docs/adp.md` or an ADR.
- **A process rule becomes an outcome** instead of gaining a reason, where the outcome says the same with less.

Rules that don't pass the test stay as they are. A body isn't rewritten for style.

### 2.3 The convention

`tools/adp/CLAUDE.md`'s conventions for changing ADP say what an adp-\* description holds, as §2.1 does, briefly, and give skill-creator's description guidance as its source. They ask for no review against skill-creator. The existing routing benchmark reminder stays as it is.

### 2.4 The routing benchmark

The PR that changes the descriptions runs the routing benchmark with Claude Code, as `tools/adp/benchmarks/routing/README.md` says, and gives its output in its body. It isn't deferred, since checking the rebalance is part of this change.

The before rates are known: a recent run of the default branch's skills had every run correct, in every group. So the comparison runs with `--after-only`, on the same harness version, model and competing set as that run, as the README requires for comparing with an earlier run's before rates. If any of these has changed, the before version runs again too.

It's judged by the README's rule: the must-fire and near-miss rates don't drop, and every must-stay-quiet run stays correct. With every before run correct, that means every after run is correct, or the reviewer judges each misrouted run not a real drop.

### 2.5 Glossary

A term for developing ADP, *Boundary line*, added in this spec PR.

### 2.6 Out of scope

- **A review step against skill-creator,** for this change or later ones.
- **A runner for any harness but Claude Code,** and any change to the benchmark's runner.
- **New skills,** merged skills, or changes to what a skill does, other than a process rule restated as its outcome (§2.2).
- **The CLI,** its JSON reference and the shared `references/`.

### 2.7 Left to `design.md`

The rules that get reasons, and each reason's wording; each description's wording; whether the prompt set changes, and if so how the comparison stays fair; the benchmark's other options, such as `--all` and `--runs`; the convention's wording; and the slices.

## 3. Acceptance criteria

1. Every adp-\* skill's description has the three parts of §2.1, in order, and keeps each boundary line, checked by review.
2. Each rule the design lists has its reason or its outcome, as §2.2 says, and no reason says anything its source doesn't, checked by review.
3. The body of the PR that changes the descriptions has a routing benchmark run with Claude Code and `--after-only`, compared with the known before rates, as §2.4 says. Every run is correct, or the reviewer has judged each misrouted run not a real drop.
4. `tools/adp/CLAUDE.md` has the convention, as §2.3 says.
5. The glossary has *Boundary line*, as §2.5 says.
