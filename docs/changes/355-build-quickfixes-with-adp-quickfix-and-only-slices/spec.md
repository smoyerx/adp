# Spec: Build quickfixes with adp-quickfix, and only slices with adp-implement

## 1. Intent

**Problem.** A developer adopting ADP can't form a simple picture of which skill starts work and which one builds it:

- `adp-quickfix` creates or adopts a ticket and stops. `adp-spec`, which starts the other path, carries on to a PR.
- `adp-implement` builds a slice or a quickfix, and also takes an issue outside ADP as a quickfix. That makes it a third way to start work, and the only one that doesn't check that the work fits its path.
- `adp-pr` has to ask whenever it can't tell which ticket a PR names.

**Outcome.** Each skill has one role that a guide can state in a sentence: start with `adp-quickfix` or `adp-spec`, and use `adp-pr` for edits you made yourself.

| Skill | Role |
|---|---|
| `adp-capture` | Writes an issue down for later, outside ADP. Unchanged |
| `adp-quickfix` | Starts a quickfix and carries it to its PR |
| `adp-spec` | Starts a change and carries it to its spec PR. Unchanged |
| `adp-implement` | Builds a slice, and nothing else |
| `adp-pr` | Opens a PR for work that's already done |

**Who it affects.** Developers who use ADP, and the agents that choose between its skills. The `adp quickfix` and `adp implement` commands change with their skills.

**Constraints.**

- Nothing is written to GitHub, and no code is written, before the developer's one confirmation.
- No skill invokes another (ADR-54-share-procedures-through-references), so the procedure for building a ticket is written once and followed by both skills that build.
- A quickfix ticket stays one kind, with one label. Nothing new is recorded on it.

**Open questions.** None. §2.7 lists what's left to the design.

## 2. Specification

### 2.1 Starting work

Only `adp-quickfix` and `adp-spec` start ADP work. Each takes no issue, for new work, or an open issue outside ADP, which it adopts. Each checks that the work fits its path before anything is written, and suggests the other if it doesn't.

Each also takes its own ticket, to resume an interrupted run: `adp-spec` a change ticket that is Specifying, as today, and `adp-quickfix` an open quickfix ticket.

### 2.2 `adp-quickfix`

Without `--adr`, the skill carries a quickfix from the request to its PR:

1. **Checks the fit,** with the eligibility check it has today: one ticket's worth, with no decision that passes the ADR tests.
2. **Works out the implementation plan,** as detailed as the work needs. It shows the plan with the writes and, for new work, the ticket's title and body.
3. **Asks for one approval,** which covers the writes and the plan. If the developer declines, nothing has changed.
4. **Makes the writes:** creates the ticket or adds `adp:quickfix` to the issue, and assigns the developer.
5. **Builds it, and opens its PR,** which names the ticket. It reminds the developer to run `adp-closeout`.

**If planning shows that the work doesn't fit,** the skill suggests `adp-spec` and stops, with nothing written, so there's no ticket to abandon. On an existing quickfix ticket, it proposes `adp-abandon`, then `adp-spec`, as `adp-implement` does today.

**Given an open quickfix ticket,** the skill resumes it. It plans the work that's left, and assigns the developer if they aren't already. It warns if the ticket is assigned to someone else or an open PR names it, and asks whether to continue.

**A gap in a founding document** goes in an amendment PR of its own that names the quickfix ticket, opened first, as `adp-implement` does today for a quickfix.

**With `--adr`,** the skill works as it does today: it confirms the ticket, then records the decision in one PR. It makes no assignment and shows no implementation plan. One check is added, for a run that was interrupted: given a quickfix ticket without `--adr`, if the ticket asks for one decision with no code, the skill asks whether the developer meant `--adr`.

### 2.3 `adp-implement`

The skill builds an open slice ticket that isn't Blocked, as it does today. Given anything else, it writes nothing, says what the issue is and what to do, and stops:

| Given | Hint |
|---|---|
| An open quickfix ticket | Run `adp-quickfix` on it |
| An open issue outside ADP | Run `adp-quickfix` on it for small work, or `adp-spec` for a change |
| A change ticket, a Blocked slice ticket or a closed issue | As today |

### 2.4 `adp-pr`

The skill opens a PR for work that's already on a branch, and still never writes the work. The ticket is optional, and what it's given decides what the PR names:

| Given | The PR |
|---|---|
| An open slice or quickfix ticket | Names it |
| An open change ticket | Names it, when the PR amends the spec or design or records an ADR for the change. For anything else, the skill asks |
| An open issue outside ADP | Has `ADP-Ticket: none`, and its description mentions the issue |
| A closed issue, or one with no kind | Isn't opened. The skill says why, and stops |
| Nothing | Names the ticket that the branch's name, the conversation or an amended change folder gives. With none of those, it has `ADP-Ticket: none`, and the skill says so when it reports the PR |

An issue outside ADP isn't closed by the PR or by `adp-closeout`. The skill says to close it by hand once the PR merges.

### 2.5 Small edits made by hand

A developer who makes a small edit themselves needs no quickfix ticket: they make the edit, then run `adp-pr`, with the issue's number if there is one. So `ADP-Ticket: none` means that the work is outside ADP, whether or not an issue describes it.

No skill creates a quickfix ticket and then leaves the work to the developer. Work to do later is written down with `adp-capture`. A quickfix ticket that exists can still be finished by hand, with `adp-pr`, such as when a developer takes over from the agent. An issue that someone labels `adp:quickfix` by hand is still a quickfix ticket.

### 2.6 The CLI

- **`adp quickfix`** without `--adr` also plans the assignment, and gives the warnings `assigned-to-other` and `open-pr`, with the meanings `adp implement` gives them today. With `--adr`, its write plan is unchanged.
- **`adp implement`** takes only slice tickets, so its only write is the assignment, and `--label` is removed. It gives a report for a quickfix ticket and for an issue outside ADP, with the hints in §2.3.
- **`adp pr`** is unchanged. It still refuses a `--ticket` that is outside ADP.
- **Hints** that name `implement` for a quickfix ticket name `quickfix` instead. The hint for `adp closeout` on an issue outside ADP also says to close it by hand if its work is done.

### 2.7 Out of scope, and left to the design

Out of scope:

- **The usage guide** (#66), which teaches this model once it's built.
- **A skill that only labels an issue.** Work gets its label when it starts, and `adp-capture` covers the rest.
- **Closing an issue outside ADP.** ADP closes only its own tickets.

Left to the design: how the shared build procedure is split from `adp-implement`; the apply run's flags, and what happens when a ticket is created but its assignment fails; the skills' descriptions and the routing benchmark's prompts; and which decisions get an ADR.

### 2.8 Founding document

This PR amends `docs/adp.md` to match: who writes labels, the skill table's `quickfix`, `implement` and `pr` rows, Implementation, the fast path's diagram, tickets created after the work, what `none` means, and the hints and references that named `implement` for a quickfix. The glossary's *Amendment*, *Implementation plan* and *ADR tests* entries change with it.

## 3. Scenarios

**Base state:** that of #32's spec, §3. In short, `#10` is a change ticket with slice tickets `#11`, Ready to start, and `#12`, Blocked. `#20` is an open quickfix ticket. `#30` is an open issue outside ADP. No PR names any of them, and none is assigned. The current user is `@me`, and `@ann` is someone else.

**How rows are checked:** each `BQ` row is an automated test, named by its id. Each `BS` row is checked by review of the skill.

### 3.1 The CLI

| Id | Given | Run | Expect |
|---|---|---|---|
| BQ1 | Base | `adp quickfix` | Writes: create an issue labeled `adp:quickfix`, assign `@me` |
| BQ2 | Base | `adp quickfix 30` | Writes: add `adp:quickfix` to `#30`, assign `@me` |
| BQ3 | Base | `adp quickfix 20` | Write: assign `@me` to `#20` |
| BQ4 | `#20` assigned to `@me` | `adp quickfix 20` | No writes, no warnings |
| BQ5 | `#20` assigned to `@ann` | `adp quickfix 20` | Warning `assigned-to-other` naming `@ann`; write: assign `@me` |
| BQ6 | An open PR names `#20` | `adp quickfix 20` | Warning `open-pr` listing the PR; write: assign `@me` |
| BQ7 | Base | `adp quickfix --adr`, `adp quickfix 30 --adr`, `adp quickfix 20 --adr` | As today: create, label, and no writes; never an assignment |
| BQ8 | Base | `adp implement 20` | No writes; a report whose hint names `quickfix` |
| BQ9 | Base | `adp implement 30` | No writes; a report whose hint names `quickfix` and `spec` |
| BQ10 | Base | `adp implement 11` | Write: assign `@me`, as today |
| BQ11 | Base | `adp implement 11 --apply --assign --label` | A usage error: no such flag; nothing written |
| BQ12 | The write plan as BQ2; then `#30` is closed | The apply run | Refuses with `write-plan-changed`; nothing written |

These replace rows Q1 to Q3, I8 and I13 of #32's spec, and the `#20` and `#30` cases of row I14 of #123's spec.

### 3.2 The skills

| Id | Given | Skill | Expect |
|---|---|---|---|
| BS1 | New small work | `adp-quickfix` | Checks the fit, then shows the ticket's title and body, the writes and the plan; one approval; then the writes, the build and a PR naming the new ticket |
| BS2 | `#30`, small | `adp-quickfix 30` | As BS1, adopting `#30`; its title and body are unchanged |
| BS3 | As BS1, and the developer declines | `adp-quickfix` | Nothing written; no code |
| BS4 | `#30`, and planning turns up a decision that passes the ADR tests | `adp-quickfix 30` | Suggests `adp-spec 30`, and stops; nothing written |
| BS5 | `#20`, from an interrupted run | `adp-quickfix 20` | Plans what's left; after approval, builds it and opens the PR |
| BS6 | `#20` asks for one decision with no code | `adp-quickfix 20` | Asks whether the developer meant `--adr`, before planning |
| BS7 | One decision with no code | `adp-quickfix --adr` | As today |
| BS8 | `#20` or `#30` | `adp-implement` | Gives the report's hint, and stops |
| BS9 | `#11` built by hand | `adp-pr 11` | The PR names `#11` |
| BS10 | A fix made by hand for `#30` | `adp-pr 30` | The PR has `ADP-Ticket: none` and mentions `#30`; the skill says to close `#30` by hand once it merges |
| BS11 | An edit on a branch that names no ticket, and none in the conversation | `adp-pr` | Doesn't ask for a ticket; the PR has `ADP-Ticket: none`, and the skill says so |
| BS12 | An edit on the branch `20-help-text` | `adp-pr` | The PR names `#20` |
| BS13 | An amendment to `#10`'s merged spec | `adp-pr 10` | The PR names `#10` |
| BS14 | Code for slice `S1` | `adp-pr 10` | Asks, since a change ticket isn't named by an implementation |

BS2 and BS8 replace row SK14 of #1's spec. BS5 replaces the quickfix case of row SK57 of #123's spec, and `adp-quickfix` reads the ticket's text from the write plan the same way.

## 4. Acceptance criteria

1. Every `BQ` row in §3.1 is a passing test, named by its id.
2. Every `BS` row in §3.2 has been reviewed against the skills.
3. The procedure for building a ticket is written in one place, which `adp-quickfix` and `adp-implement` both follow.
4. No skill, reference, CLI message or JSON field description says that `adp-implement` takes a quickfix ticket or an issue outside ADP, or that `adp-quickfix` without `--adr` stops at the ticket.
5. The routing benchmark's prompts match the new roles, and it has been run on the new descriptions, or the developer has deferred it as its README allows.
6. **Real use:** with a release that has this change, one issue outside ADP is taken from `adp-quickfix <N>` to a merged PR and closed with `adp-closeout`, and one edit made by hand gets its PR from `adp-pr`.
