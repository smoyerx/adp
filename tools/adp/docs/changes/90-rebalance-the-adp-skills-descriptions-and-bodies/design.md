# Design: Rebalance the adp-* skills' descriptions and bodies

Every adp-\* skill's `description` is rewritten to the spec's three parts. Its "when to use it" part uses casual verbs and situations, never quoted example requests, so that no description is fitted to the routing benchmark's prompts. Seven rules in the bodies gain a short reason, restated from `docs/adp.md` or an ADR. `tools/adp/CLAUDE.md` gets the description convention. The routing benchmark runs on the unchanged prompt set, after only if the harness still matches #252's run. Two independent slices: the descriptions with the convention and the benchmark, and the reasons.

## Design

### Descriptions

Each `tools/adp/skills/adp-*/SKILL.md` gets the `description` below. Each follows spec §2.1: what the skill produces, then when to use it, then its boundary lines.

- **Verbs and situations, not quoted requests.** The "when to use it" part names the casual verbs and situations people use, such as "wrap up" or "the PRs have merged". It quotes no example request. A quoted example can repeat or paraphrase a prompt in `benchmarks/routing/prompts.json`, and then the benchmark measures a description fitted to its own prompts, not whether routing held.
- **"Even when `gh` … looks simpler"** goes on the skills an agent is likely to skip for `gh` alone: adp-abandon, adp-capture, adp-closeout, adp-list, adp-pr and adp-tickets.
- **Every boundary line stays,** word for word: adp-adr's two, adp-capture's, adp-quickfix's and adp-pr's. adp-spec's and adp-design's "Also use it when someone asks to change a spec/design that has merged" stays too, as part of when to use it.
- **YAML.** A description containing a colon followed by a space is double-quoted, as adp-spec's and adp-design's are today. `adp-bundle` fails a description over 1,024 characters. Each below is well under that.

The wording:

- **adp-abandon:** Closes ADP work that won't be finished, as not planned, after one confirmation; what merged stays merged. Use it when someone wants to abandon, drop, cancel, shelve or give up on a change, one slice of a change, or a quickfix, even when closing the issue with gh looks simpler, or to move a quickfix's work to the full flow.
- **adp-adr:** Records one decision as an ADR (architecture decision record) for an ADP change ticket, in one PR. Use it when someone wants to record, write up, document or supersede a decision made for a change, such as a choice of tool or approach. For a decision with no ticket yet, or on a quickfix ticket, use adp-quickfix with --adr. During a design, adp-design records its decisions itself.
- **adp-capture:** Files an issue for later, with no ADP label and no ADP work started, after one confirmation; with --text, it gives the draft as text to file by hand. Use it when someone wants to file, log, note, capture or write down a bug, idea, observation or incident for later, even when gh issue create looks simpler. To track small work as ADP work now, use adp-quickfix; when a request could be either, it asks.
- **adp-closeout:** Closes finished ADP work after the developer confirms it: a quickfix ticket, or a change's slice tickets and then the change once its acceptance criteria are met. Use it when someone wants to close out, finish, wrap up or mark done a change, a quickfix or the slices of a change, or says the PRs for one have merged, even when closing the issues with gh looks simpler.
- **adp-design:** Writes an ADP change's design.md, with its slices and an ADR for each decision that deserves one, and opens the design PR. Use it when someone wants to design a change whose spec has merged, plan its technical approach, or break it into slices. Also use it when someone asks to change a design that has merged: it says how to amend it.
- **adp-implement:** Builds one ADP ticket, a slice of a change or a quickfix, with tests, from an implementation plan the developer approves, and opens its PR. Use it when someone wants to implement, build, start or work on a slice ticket or a quickfix ticket, or to take an existing issue as a quickfix and build it.
- **adp-list:** Shows ADP status, read-only: the open work and what needs attention, one issue's kind and status with its evidence, the open changes with their folders, or the ADRs. Use it when someone asks what's in progress, where a ticket or change stands, what's ready to start or close, what needs attention, or which ADRs exist, even when gh issue list looks enough.
- **adp-pr:** Opens a pull request that names its ADP ticket, for work no other adp-\* skill is opening a PR for, such as a spec or design amendment, a quickfix or slice built by hand, or a chore. Use it when someone wants to open, create or make a PR or pull request, or to push their work and open one, even when gh pr create looks simpler. adp-spec, adp-design, adp-adr, adp-implement and adp-quickfix --adr open their own PRs; during one of their runs, that skill's own step opens it.
- **adp-quickfix:** Starts small, single-ticket ADP work on the fast path: a quickfix ticket, created or adopted from an existing issue after one confirmation; with --adr, also one decision with no code, recorded as an ADR. Use it when someone wants to track a small fix, chore or improvement as ADP work, turn an existing issue into a quickfix, or record a decision that has no ticket yet. To write an issue down for later without ADP tracking it, use adp-capture; when a request could be either, it asks.
- **adp-spec:** Starts an ADP change: its change ticket, created or adopted after one confirmation, and spec.md in the spec PR. Use it when someone wants to start a change or a new feature on the full flow, write or draft a spec, or move an issue or a quickfix's work to the full flow. Also use it when someone asks to change a spec that has merged: it says how to amend it.
- **adp-tickets:** Files an ADP change's slice tickets from its merged design, as sub-issues with their blocked-by dependencies, after one confirmation. Use it when someone wants to create, file or generate a change's slice tickets, turn a merged design into tickets, or bring the tickets in line after a design amendment adds a slice, even when gh issue create looks simpler.

The wording may change in review, or in S1 if a misrouted run shows a description is short of reach. Any such change keeps the three parts, the verbs-and-situations rule and every boundary line, and S1's PR names it.

### Reasons in the bodies

The rules that pass spec §2.2's test: an agent is likely to bend each one, and its reason isn't obvious from the rule. Each reason is a clause or a sentence beside its rule, worded as below or more briefly, and restates only its source. No rule here is a process rule better stated as its outcome.

| | Skill and rule | Reason | Source |
|---|---|---|---|
| R1 | adp-list, Present it: "Don't add statuses, findings or fixes of your own." | The CLI is the one place ADP status is worked out, and the other skills act on its answer, so a status of your own could disagree with what they do. | `docs/adp.md`, Packaging, the `adp` CLI |
| R2 | adp-quickfix, Hand off: each PR "has no closing-keyword phrase". | GitHub would close the ticket when that PR merges, and no PR can know it's the last one. | `docs/adp.md`, Closing keywords |
| R3 | adp-quickfix, Check that the work fits the fast path: "Decide its kind and status only from the CLI's JSON." | The CLI checks labels against change folders and PRs, and reports a disagreement as a finding that the label alone would hide. | ADR-1-kinds-from-labels |
| R4 | adp-tickets, Confirm: "The developer can't deselect a ticket here. To leave a slice out, it's marked `Dropped:` in a design amendment PR first." | Every slice the merged design doesn't drop needs a ticket, so a slice left out here leaves the change Needs tickets. | ADR-1-blockers-only-from-design; `docs/adp.md`, Status |
| R5 | adp-implement, Plan the implementation: "Write no code and run no apply before then." | Agents draft, and the developer decides before anything is built or written. | `docs/adp.md`, the principle "Agents draft, humans decide" |
| R6 | adp-implement, Plan the implementation: "The slice's PR never amends a founding document." | Each change to a founding document is reviewed on its own, in a spec or design PR that names it. | `docs/adp.md`, Founding documents |
| R7 | The opening paragraph of each skill that writes through an apply run, adp-spec, adp-tickets, adp-quickfix, adp-capture, adp-implement, adp-closeout and adp-abandon: "writes to GitHub only through `adp <command> --apply`". | The apply run works the write plan out again from current state, and writes only if it still holds. | ADR-32-writes-in-the-cli; ADR-32-apply-re-plans-named-writes |

- **R7 is one clause in seven places.** Each skill stands alone, and the write path is the rule an agent most often bends, by reaching for `gh` when an apply refuses. The shared `references/writes.md` states the same rule, and is out of scope (spec §2.6).
- **Considered and left out:** adp-quickfix's "Work that has code as well as a decision belongs in the full flow", whose source adds little a clause could carry; adp-spec's and adp-design's "in that folder and nowhere else", which agents rarely bend; and adp-implement's "Don't add writes, and don't drop any", which `references/writes.md` states.
- **Rules that already carry a reason** stay as they are, such as adp-closeout's "no PR can know it's the last one", adp-abandon's "so the removal is a PR a person reviews" and adp-spec's permanent slug.
- **No reason points** to `docs/adp.md`, an ADR or an issue, since none of them ships with a release.

### The convention

A new bullet in `tools/adp/CLAUDE.md`'s Conventions for changing ADP, before the routing benchmark's, which stays as it is:

> - **What a description holds.** An adp-\* skill's `description` is the text an agent picks the skill by, so it says three things, in this order: what the skill produces, in one clause, keeping only details that help pick it, such as "read-only" or "one confirmation"; when to use it, in the verbs and situations people use, casual as well as formal, and that it applies even when `gh` alone looks simpler, where that's a likely misroute; and its boundary lines. It leaves out how the skill checks its input and which `adp` commands it runs. It quotes no example request, which could fit it to the routing benchmark's prompts. Its length is a side effect, within the 1,024 characters `adp-bundle` allows. The shape is from [skill-creator's description guidance](https://github.com/anthropics/skills/blob/b0cbd3df1533b396d281a6886d5132f623393a9c/skills/skill-creator/SKILL.md).

The bullet uses *boundary line* as the glossary defines it. It asks for no review against skill-creator (spec §2.3).

### The routing benchmark

S1's PR runs the benchmark from `tools/adp`, as `benchmarks/routing/README.md` says, after asking the developer, as `tools/adp/CLAUDE.md` asks.

- **The prompt set doesn't change.** Its 53 prompts already include casual requests, and #252's before rates hold only for them. New prompts, written beside the new descriptions, could fit them.
- **The before rates** are #252's: every run correct, 33/33 must fire, 12/12 near-miss and 8/8 must stay quiet, on Claude Code 2.1.336, `claude-opus-5-5`, the default competing set with 29 skills loaded, every prompt, one run each, turn limit 4.
- **The command,** when `claude --version` gives 2.1.336 and the default model is still `claude-opus-5-5`: `go run ./benchmarks/routing --before origin/main --after-only`, 53 runs. Otherwise the before version runs again too, without `--after-only`, 106 runs, and the comparison is with its own before rates (spec §2.4).
- **Other options stay at their defaults:** `--runs 1` and `--max-turns 4`, as #252 ran, and the default competing set. `--all` isn't needed: every description changes, so every skill is affected and every prompt runs. "Ran on" shows 53 of 53.
- **It measures routing as an adopter gets it.** Each fixture holds only a one-line `README.md` and the skills, with no `CLAUDE.md`, and the default competing set loads no settings but the fixture's. So nothing tells the agent what ADP is but the descriptions, which no longer say "through the adp CLI". A misrouted run that looks like the agent not knowing what ADP is counts as a real drop. The fix is a short description of ADP in the descriptions, not in a glossary, which an agent reads only after a skill triggers.
- **Judging** follows the README's rule, as spec §2.4 says. On a misrouted run, the developer may ask for a rerun with `--runs 3`, or S1 rewords that description within the rules above and runs `--after-only` again. Either way, the PR gives the final output and names any rewording.

## Test seams

No Go code changes, so the seams are the ones that already check the skills' source:

- **`go run ./cmd/adp-bundle`** checks each description's length and every link, and builds the skills. `go vet ./... && go test ./...` covers the bundle and the prompt set's format.
- **The routing benchmark,** for S1: the evidence that routing held (criterion 3).
- **Review,** for the descriptions' three parts and boundary lines (criterion 1), each reason against its source (criterion 2) and the convention (criterion 4).
- **`npx --yes markdownlint-cli2`** on each changed Markdown file.

## Slices

### S1: Rebalance the descriptions and measure routing

- **Delivers:** every adp-\* skill's description in the three parts, as in Descriptions; the convention in `tools/adp/CLAUDE.md`; and the routing benchmark's output in the PR's body, as in The routing benchmark.
- **Acceptance:** each description has its three parts in order and keeps each boundary line, and quotes no example request (criterion 1); `tools/adp/CLAUDE.md` has the convention (criterion 4); the PR's body has the benchmark's output, compared with #252's before rates or with its own, and every run is correct or the reviewer has judged each misrouted run not a real drop (criterion 3); `adp-bundle`, `go test ./...` and markdownlint pass.
- **Blocked by:** none

### S2: Give the bent rules their reasons

- **Delivers:** the reasons R1–R7 in the skills' bodies, as in Reasons in the bodies, with no other change to the bodies.
- **Acceptance:** each of R1–R7 has its reason beside its rule, and no reason says anything its source doesn't or points to anything that doesn't ship (criterion 2); `adp-bundle`, `go test ./...` and markdownlint pass.
- **Blocked by:** none
