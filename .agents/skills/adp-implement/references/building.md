# Building a ticket

The procedure for building a ticket, written once. `adp-implement` and `adp-quickfix` follow it, from an implementation plan to a PR. No skill loads another: each follows this file in its own session.

Its inputs are the ticket's number `<N>`, the write plan's `commit` and `writes`, and what the skill has already read. Each skill supplies the rest, and its SKILL.md gives the details:

| | `adp-implement` | `adp-quickfix`, without `--adr` |
|---|---|---|
| **Builds from** | The slice, in the spec and design | The issue's title and body |
| **Gaps go to** | A spec or design amendment on the change ticket, or `adp-adr` | An amendment to a founding document, on the quickfix ticket. Work that needs a decision or a spec goes to the full flow |
| **Tests check** | The slice's Acceptance and its Scenario rows, at the design's test seams | The outcome wanted. A bug fix has a test that fails without the fix |
| **The PR's description adds** | Each Acceptance row with its evidence | Nothing more |

## 1. Plan the work

Work out the implementation plan, show it to the developer, and stop until they approve it. Write no code and run no apply before then: agents draft, and the developer decides before anything is built or written. If the harness has a plan mode, use it. Otherwise show the plan in the conversation and wait for the developer's answer. The plan says what the work builds, and where.

- **The writes.** The plan lists the write plan's writes in plain words, such as "add adp:quickfix to #N" and "assign you to #N". Approving the plan confirms these writes. Don't add writes, and don't drop any.
- **Assumptions.** Where what the skill builds from doesn't say how something should work, the plan lists each assumption it makes, so the developer approves or corrects it with the plan. Where it says something the work can't follow, that's a gap, not an assumption.
- **Gaps.** Follow the skill's own rules for a gap, and step 2 for an amendment or an ADR they call for.

If the developer asks for changes, revise the plan and ask again. If they decline, stop. Nothing has changed.

## 2. Propose an amendment or an ADR

Only when the skill's rules for gaps call for one. An amendment is part of the plan, and gets a PR of its own, which carries any change to a founding document. The ticket's implementation PR never amends a founding document, so that each change to one is reviewed on its own, in a PR that names it.

- **An amendment that changes what the ticket builds.** Let the developer choose: build now, with the ticket's PR saying to merge the amendment first; or open the amendment, stop until it merges, and run the skill again.
- **An ADR that changes what the ticket builds.** Let the developer choose the same way: build now, with the ticket's PR saying to merge the ADR's PR first; or stop here, before the apply, and run the skill again once the ADR's PR merges.

## 3. Make the writes

Once the plan is approved, the first step, before any code, is the apply run, with the command the skill gives, following [`writes.md`](writes.md). Skip it when there are no writes.

- **`write-plan-changed`:** stop. Say which writes no longer hold, and why, from each entry's `reason`. Write no code. Start again from the skill's input check, and work the implementation plan out again.
- **`write-failed`:** follow [When the apply run doesn't write](writes.md#4-when-the-apply-run-doesnt-write).

On exit 0, report each write made.

## 4. Open the amendment first

Only when the plan includes an amendment. Open it before the ticket's branch, as its own PR, following [`pull-requests.md`](pull-requests.md), with the ticket the skill says it names. Its description names each change to a founding document, and why. Its branch and the ticket's don't follow [Use the current branch, or start one](branches.md#1-use-the-current-branch-or-start-one):

- **Before the amendment,** note the current branch. If the working tree isn't clean, tell the developer what you found and ask what to do, and switch nothing until they answer.
- **The amendment** always starts a new branch at `commit`, `git switch -c <name> <commit>`, named following [Name a new branch](branches.md#2-name-a-new-branch), with the ticket the amendment names and the kind `spec` or `design`, or `founding` for a quickfix's amendment to a founding document.
- **The ticket's branch,** once the amendment's PR is open, is the branch you noted, `git switch <branch>`, if it was a branch other than the default branch. Otherwise start one at `commit`, named following [Name a new branch](branches.md#2-name-a-new-branch).

If the developer chose to wait for the amendment, stop once its PR is open: tell them to run the skill again once it merges, after `adp-tickets` if it adds a slice. Otherwise the ticket's PR says to merge the amendment first.

## 5. Build

Start the ticket's branch: follow [`branches.md`](branches.md), or step 4 when the plan includes an amendment, with `commit` and a kind that sums up the work in a word or two, such as `skill-version`. Then build on it, in whatever order suits the work. Change only what the work needs. If you find something else worth changing, such as a nearby bug or code you'd refactor, leave it and tell the developer, who may write an issue for it with `adp-capture`. When it's done, tests check what the skill says to check.

## 6. Open the PR

Follow [`pull-requests.md`](pull-requests.md): push the branch, then run `adp pr --ticket <N>`, with what the skill adds to the description. If review splits the work, open more PRs the same way, each naming `#N`.
