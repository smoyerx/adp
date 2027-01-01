# Spec: Build quickfixes with adp-quickfix, and only slices with adp-implement

## 1. Intent

**Problem.** A developer adopting ADP can't form a simple picture of which skill starts work and which one builds it:

- `adp-quickfix` creates or adopts a ticket and stops. `adp-spec`, which starts the other path, carries on to a PR.
- Three skills write an issue from a conversation: `adp-capture`, `adp-quickfix` and `adp-spec`. So `adp-capture` and `adp-quickfix` both have to ask whether a request is for now or for later.
- `adp-implement` builds a slice or a quickfix, and also takes an issue outside ADP as a quickfix. That makes it a third way to start work, and the only one that doesn't check that the work fits its path.
- `adp-pr` has to ask whenever it can't tell which ticket a PR names.

**Outcome.** Each skill has one role that a guide can state in a sentence: write work down with `adp-capture`, start it with `adp-quickfix <N>` or `adp-spec <N>`, and use `adp-pr` for work done outside ADP.

| Skill | Role |
|---|---|
| `adp-capture` | Writes an issue from the conversation, outside ADP |
| `adp-quickfix` | Starts a quickfix from an issue and carries it to its PR |
| `adp-spec` | Starts a change from an issue and carries it to its spec PR |
| `adp-implement` | Builds a slice, and nothing else |
| `adp-pr` | Opens a PR for work that's already done, in ADP or outside it |

`adp-tickets` still creates a change's slice tickets from its merged design.

**Who it affects.** Developers who use ADP, and the agents that choose between its skills. The `adp quickfix`, `adp spec` and `adp implement` commands change with their skills.

**Constraints.**

- No issue is written or changed, and no code is written, before the developer confirms.
- No skill invokes another (ADR-54-share-procedures-through-references), so the procedure for building a ticket is written once and followed by both skills that build.
- A quickfix ticket stays one kind, with one label. Nothing new is recorded on it.

**Open questions.** None. §2.7 lists what's left to the design.

## 2. Specification

### 2.1 Starting work

**ADP work always starts from an issue.** Only `adp-quickfix` and `adp-spec` start it, and each takes an open issue outside ADP, whoever filed it, and adopts it by adding its label. Neither creates an issue. Each checks that the work fits its path before anything is written, and suggests the other if it doesn't. The issue is still outside ADP then, so the other skill can take it as it is.

Each also takes its own ticket, to resume an interrupted run: `adp-spec` a change ticket that is Specifying, as today, and `adp-quickfix` an open quickfix ticket.

**Given no issue,** each says that the work needs one, and that `adp-capture` writes it from the conversation, and stops. If the conversation already names the issue, the skill uses it.

This costs new work a second skill and a second confirmation: the issue's text, then the plan or the change ticket. In return, one skill writes issues, each skill has one input, and the text is settled before the work is planned. Small work that isn't worth tracking needs neither (§2.5).

**`adp-capture`** files an issue for any work, whether it starts now or later. It no longer asks which, and no longer suggests `adp-quickfix` instead. Its hand-off names `adp-quickfix <N>` and `adp-spec <N>`, as today. An issue whose work never starts stays outside ADP, for a person to close.

**`adp-spec`** loses what it did to create a ticket: settling a title, drafting a body, and adding a pointer to the change folder. The folder's name comes from the issue's title, as it does today for an issue it adopts, and the skill still shows it before the developer confirms, since it's permanent. A title that needs changing is changed on GitHub first.

### 2.2 `adp-quickfix`

Without `--adr`, the skill carries a quickfix from its issue to its PR:

1. **Checks the fit,** with the eligibility check it has today: one ticket's worth, with no decision that passes the ADR tests.
2. **Works out the implementation plan,** as detailed as the work needs, and shows it with the writes.
3. **Asks for one approval,** which covers the writes and the plan. If the developer declines, nothing has changed.
4. **Makes the writes:** adds `adp:quickfix` to the issue, and assigns the developer.
5. **Builds it, and opens its PR,** which names the ticket. It reminds the developer to run `adp-closeout`.

**If planning shows that the work doesn't fit,** the skill suggests `adp-spec` and stops, with nothing written, so there's no ticket to abandon. On an existing quickfix ticket, it proposes `adp-abandon`, then `adp-spec`, as `adp-implement` does today.

**Given an open quickfix ticket,** the skill resumes it. It plans the work that's left, and assigns the developer if they aren't already. It warns if the ticket is assigned to someone else or an open PR names it, and asks whether to continue.

**A gap in a founding document** goes in an amendment PR of its own that names the quickfix ticket, opened first, as `adp-implement` does today for a quickfix.

**With `--adr`,** the skill also starts from an issue. Then it works as it does today: it confirms adopting the issue, then records the decision in one PR. It makes no assignment and shows no implementation plan. One check is added, for a run that was interrupted: given a quickfix ticket without `--adr`, if the ticket asks for one decision with no code, the skill asks whether the developer meant `--adr`.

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

### 2.5 Work done outside ADP

ADP is useful for work that isn't ADP work, too. A developer makes an edit, by hand or by asking an agent for it directly, then runs `adp-pr`, which writes and opens the PR. It needs no quickfix ticket, and no issue:

| Work | Route | The PR |
|---|---|---|
| Not worth tracking | Make the edit, then `adp-pr` | `ADP-Ticket: none` |
| Worth tracking, built outside ADP | `adp-capture`, or an issue anyone filed; make the edit; then `adp-pr <N>` | `ADP-Ticket: none`, and mentions the issue |
| Worth tracking, built with ADP | The same issue, then `adp-quickfix <N>` | Names the quickfix ticket |

So `ADP-Ticket: none` means that the work is outside ADP, whether or not an issue describes it. What this work goes without is ADP's fit check, its approved plan, and a ticket that `adp-closeout` closes.

No skill creates a quickfix ticket and then leaves the work to the developer. A quickfix ticket that exists can still be finished by hand, with `adp-pr`, such as when a developer takes over from the agent. An issue that someone labels `adp:quickfix` by hand is still a quickfix ticket.

### 2.6 The CLI

- **`adp quickfix` and `adp spec`** need an issue. Without one, each gives a report whose hint names `capture`, with no writes. Neither creates an issue any more, so the flags for it, `--create`, `--title` and `--body-file`, are removed from both.
- **`adp quickfix`** without `--adr` also plans the assignment, and gives the warnings `assigned-to-other` and `open-pr`, with the meanings `adp implement` gives them today. With `--adr`, its write plan for an issue is unchanged.
- **`adp implement`** takes only slice tickets, so its only write is the assignment, and `--label` is removed. It gives a report for a quickfix ticket and for an issue outside ADP, with the hints in §2.3.
- **`adp pr`** is unchanged. It still refuses a `--ticket` that is outside ADP.
- **Hints** that name `implement` for a quickfix ticket name `quickfix` instead, and hints that say to run `spec` or `quickfix` with no issue say to write a new issue with `capture` first. The hint for `adp closeout` on an issue outside ADP also says to close it by hand if its work is done.

### 2.7 Out of scope, and left to the design

Out of scope:

- **The usage guide** (#66), which teaches this model once it's built.
- **A skill that only labels an issue.** Work gets its label when it starts, and until then its issue is outside ADP.
- **One skill running another,** such as `adp-quickfix` starting `adp-capture` when there's no issue. If real use shows the extra step is a burden for quickfixes, letting `adp-quickfix` write an issue can be added later.
- **Closing an issue outside ADP.** ADP closes only its own tickets.

Left to the design: how the shared build procedure is split from `adp-implement`; the apply run's flags; the skills' descriptions and the routing benchmark's prompts; and which decisions get an ADR.

### 2.8 Founding document

The spec PR, and the design PR's amendment to this spec, change `docs/adp.md` to match: that `spec` and `quickfix` start from an issue, who writes labels, the skill table's rows for these skills, Implementation, the fast path's diagram, tickets created after the work, what `none` means, and the hints and references that named `implement` for a quickfix. The glossary's *Amendment*, *Implementation plan*, *ADR tests*, *Slug* and *Boundary line* entries change with it.

## 3. Scenarios

**Base state:** that of #32's spec, §3. In short, `#10` is a change ticket with slice tickets `#11`, Ready to start, and `#12`, Blocked. `#20` is an open quickfix ticket. `#30` is an open issue outside ADP. No PR names any of them, and none is assigned. The current user is `@me`, and `@ann` is someone else.

**How rows are checked:** each `BQ` row is an automated test, named by its id. Each `BS` row is checked by review of the skill.

### 3.1 The CLI

| Id | Given | Run | Expect |
|---|---|---|---|
| BQ1 | Base | `adp quickfix` | No writes; a report whose hint names `capture` |
| BQ2 | Base | `adp quickfix 30` | Writes: add `adp:quickfix` to `#30`, assign `@me` |
| BQ3 | Base | `adp quickfix 20` | Write: assign `@me` to `#20` |
| BQ4 | `#20` assigned to `@me` | `adp quickfix 20` | No writes, no warnings |
| BQ5 | `#20` assigned to `@ann` | `adp quickfix 20` | Warning `assigned-to-other` naming `@ann`; write: assign `@me` |
| BQ6 | An open PR names `#20` | `adp quickfix 20` | Warning `open-pr` listing the PR; write: assign `@me` |
| BQ7 | Base | `adp quickfix --adr`, `adp quickfix 30 --adr`, `adp quickfix 20 --adr` | As BQ1; add `adp:quickfix` to `#30`; no writes. Never an assignment |
| BQ8 | Base | `adp implement 20` | No writes; a report whose hint names `quickfix` |
| BQ9 | Base | `adp implement 30` | No writes; a report whose hint names `quickfix` and `spec` |
| BQ10 | Base | `adp implement 11` | Write: assign `@me`, as today |
| BQ11 | Base | `adp implement 11 --apply --assign --label` | A usage error: no such flag; nothing written |
| BQ12 | The write plan as BQ2; then `#30` is closed | The apply run | Refuses with `write-plan-changed`; nothing written |
| BQ13 | Base | `adp spec` | No writes; a report whose hint names `capture` |
| BQ14 | Base | `adp quickfix --apply --create`, `adp spec --apply --create`, `adp spec --title T` | A usage error: no such flag; nothing written |

These replace rows Q1 to Q3, Q9, I8 and I13 of #32's spec, rows SP1, SP2 and SP14 of #54's spec, and the `#20` and `#30` cases of row I14 of #123's spec.

### 3.2 The skills

| Id | Given | Skill | Expect |
|---|---|---|---|
| BS1 | New small work, with no issue | `adp-quickfix` | Says the work needs an issue, and that `adp-capture` writes one; stops, with nothing written |
| BS2 | `#30`, small | `adp-quickfix 30` | Checks the fit, then shows the writes and the plan; one approval; then the writes, the build and a PR naming `#30`, whose title and body are unchanged |
| BS3 | As BS2, and the developer declines | `adp-quickfix 30` | Nothing written; no code; `#30` is still outside ADP |
| BS4 | `#30`, and planning turns up a decision that passes the ADR tests | `adp-quickfix 30` | Suggests `adp-spec 30`, and stops; nothing written |
| BS5 | `#20`, from an interrupted run | `adp-quickfix 20` | Plans what's left; after approval, builds it and opens the PR |
| BS6 | `#20` asks for one decision with no code | `adp-quickfix 20` | Asks whether the developer meant `--adr`, before planning |
| BS7 | `#30` asks for one decision with no code | `adp-quickfix 30 --adr` | As today |
| BS8 | `#20` or `#30` | `adp-implement` | Gives the report's hint, and stops |
| BS9 | `#11` built by hand | `adp-pr 11` | The PR names `#11` |
| BS10 | A fix for `#30` made outside ADP, by hand or by an agent asked directly | `adp-pr 30` | The PR has `ADP-Ticket: none` and mentions `#30`; the skill says to close `#30` by hand once it merges |
| BS11 | An edit on a branch that names no ticket, and none in the conversation | `adp-pr` | Doesn't ask for a ticket; the PR has `ADP-Ticket: none`, and the skill says so |
| BS12 | An edit on the branch `20-help-text` | `adp-pr` | The PR names `#20` |
| BS13 | An amendment to `#10`'s merged spec | `adp-pr 10` | The PR names `#10` |
| BS14 | Code for slice `S1` | `adp-pr 10` | Asks, since a change ticket isn't named by an implementation |
| BS15 | A new change, with no issue | `adp-spec` | As BS1 |
| BS16 | `#30` | `adp-spec 30` | As today: interviews, shows the label and the folder's name, and adopts `#30` once confirmed |
| BS17 | "File a bug for this" | `adp-capture` | Drafts the issue without asking whether the work is for now or later; the hand-off names `adp-quickfix <N>` and `adp-spec <N>` |

BS2 and BS8 replace row SK14 of #1's spec. BS17 replaces rows SK57 and SK58 of #86's spec, and its SK59 no longer applies, since only `adp-capture` drafts a body. BS5 replaces the quickfix case of row SK57 of #123's spec, and `adp-quickfix` reads the ticket's text from the write plan the same way.

## 4. Acceptance criteria

1. Every `BQ` row in §3.1 is a passing test, named by its id.
2. Every `BS` row in §3.2 has been reviewed against the skills.
3. The procedure for building a ticket is written in one place, which `adp-quickfix` and `adp-implement` both follow.
4. No skill, reference, CLI message or JSON field description says that `adp-implement` takes a quickfix ticket or an issue outside ADP, that `adp-quickfix` without `--adr` stops at the ticket, or that `adp-quickfix` or `adp-spec` creates an issue.
5. The routing benchmark's prompts match the new roles, and it has been run on the new descriptions, or the developer has deferred it as its README allows.
6. **Real use:** with a release that has this change, one issue written with `adp-capture` is taken from `adp-quickfix <N>` to a merged PR and closed with `adp-closeout`, and one edit made outside ADP gets its PR from `adp-pr`.
