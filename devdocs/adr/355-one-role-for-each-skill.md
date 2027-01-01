---
status: accepted
superseded_by: null
---
# Give each skill that starts or builds work one role, and start ADP work from an issue

## Context

ADP has two paths, and each has a skill that starts it: `spec` for a change, and `quickfix` for small work with one ticket. Work can come from an issue someone filed or from a conversation, and `capture` writes an issue from a conversation. Small work has no spec, design or slices, so nothing has to be approved between starting it and building it except the plan to build it. Often only planning the work shows that it holds a decision worth an ADR, or is more than one ticket's worth. When that shows matters: an issue outside ADP can still take either path, but once a skill has adopted it as a quickfix ticket, moving it to the full flow means abandoning that ticket and starting again from a new issue, since no path converts into another (see adp.md, Switching paths). Developers and agents choose a skill from its description, so each skill needs a role that can be said in a sentence.

## Decision

- **`capture` writes issues,** for work that starts now or later. No other skill creates an issue from a conversation.
- **`spec` and `quickfix` start ADP work, always from an issue,** which they adopt. Neither creates one.
- **`quickfix` also builds its work.** It checks the fit, plans the work and asks for one approval, before anything is written, then carries the work to its PR.
- **`implement` builds slice tickets,** and nothing else.

`quickfix` and `implement` follow one build procedure, a shared reference, in their own sessions (ADR-54-share-procedures-through-references).

## Consequences

- Each skill has one input and one job, and the kind of ticket decides which skill builds it.
- Work that doesn't fit its path has written nothing: its issue is still outside ADP, and the other skill can take it.
- Work that comes up in conversation takes two skills and two confirmations: the issue's text, then the plan or the change ticket. For a quickfix, that's a real cost.
- An issue whose work never starts stays open, outside ADP, until someone closes it.
- An issue can also be built without ADP, and `pr` still opens its PR, outside ADP. So can an edit that no issue describes.
- The two paths aren't symmetrical: `quickfix` builds, while `spec` ends at its PR, because a change has approvals between the two.
- `implement` refuses a quickfix ticket it could have built, at the cost of running one more command.

## Alternatives considered

- **`quickfix` and `spec` also create an issue from the conversation.** New work then takes one skill, and for a quickfix one confirmation. But three skills write issues, `capture` and `quickfix` each have to ask whether a request is for now or later, and one approval has to cover both an issue's text and an implementation plan. It's also the easier of the two to add later: removing it once people rely on it would break their habits.
- **Only `quickfix` creates an issue.** It keeps small work fast, but the rule that ADP work starts from an issue then has an exception to teach.
- **`implement` builds slices and quickfixes,** and `quickfix` only makes the ticket. One skill then builds everything. But the issue is adopted before the work is planned, so work that doesn't fit leaves a quickfix ticket to abandon, and every quickfix takes two runs.
- **A separate skill that only labels an issue as a quickfix.** It would let someone queue work in ADP, but an issue with no ADP label already does that, and a ticket nobody has started says nothing more.

## Revisit if

Developers often skip ADP for small work they wanted tracked, and give the extra step as the reason; they often want a quickfix ticket that someone else will build later; or agents routinely choose `implement` for quickfix tickets and have to be redirected.
