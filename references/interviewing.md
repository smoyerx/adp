# Interviewing

Every ADP skill that interviews follows this file: `adp-spec`, `adp-design` and `adp-adr`, and `adp-quickfix` for its eligibility check. The discipline is the same in each. Section 5 says what each one's interview covers, and which of sections 1 to 4 it follows.

## 1. The discipline

- **One decision at a time.** Ask until the open questions are resolved, one question per decision, and wait for the answer before the next.
- **Ask only what the codebase can't answer.** First read what [`reading.md`](reading.md) lists, at the write plan's `commit`. Don't ask the developer something you can look up.
- **Skip what's settled.** When the work was discussed before the skill was invoked, the interview only fills the gaps, and it may be empty. Don't ask again what the conversation already settled.
- **Explain the problem before the options.** Say plainly what has to be decided and why it matters, then give the options, each with its trade-off, and say which you recommend.
- **The developer decides.** Give your recommendation, never a decision made for them.

## 2. Terms and the glossaries

- **Hold terms to the glossaries.** A project's glossary is `<devdocs>/glossary.md`. The root project's, `devdocs/glossary.md`, also holds the repo-wide terms. When someone uses a term in a way that conflicts with a glossary definition, say so at once: "The glossary defines *cancellation* as X, but you seem to mean Y. Which is it?"
- **Add or update a term once it's settled,** in the glossary of the project it belongs to, in the same PR as the work that settled it.
- **A glossary entry** holds a definition, what to call the thing and what to avoid calling it, and its relationships to other terms. It never holds implementation detail, such as a type, a table or a function name. Follow the glossary's own format. For example:

    ```markdown
    **Refund** — Money returned to a customer for a captured payment, in full or in part. A payment can have several refunds. *Avoid:* chargeback, which the card network starts, not the merchant. (Payments)
    ```

## 3. Recording decisions

Record a decision as soon as it's made, not in a later cleanup. In `design`, a decision that passes the ADR tests (section 4) becomes an ADR in the design PR, through [`adr.md`](adr.md), while the interview goes on.

## 4. The ADR tests

A decision deserves an ADR when it is:

1. **hard to reverse,**
2. **surprising without context,** and
3. **the result of a real trade-off.**

All three apply. A decision that is easy to undo, obvious to a reader, or forced, with no real alternative, doesn't need one.

These tests guide `spec`'s and `design`'s interviews, `quickfix`'s eligibility check and code review. They are never a gate. `adr` uses them only to advise: if a decision seems not to pass them, say which test it fails and why, and let the developer decide.

## 5. What each interview covers

### `spec`

Follows sections 1 to 3.

The problem and the behavior: who it's for, what they can do afterward, what's out of scope, and how anyone will know it's done.

- **Check the fast path first.** If the work is one ticket's worth with no decision that passes the ADR tests, suggest `adp-quickfix` instead. The developer decides.
- **Scenarios that share a starting state.** When a scenario changes the shared state, check that the changed state is still valid for everything else the spec says. Have that scenario say what else changes.
- **Concrete expected values.** When the behavior computes values, such as totals, conversions or ordering, suggest a Scenario row with concrete expected values, so that a human checks them before a test can confirm a wrong one. Scenarios stay optional.
- **What happens when something goes wrong.** When the behavior can fail, such as on invalid input, a dependency that fails or an action repeated, settle what the system does in each case that applies, or record the case as out of scope. A settled case can be a Scenario row. Scenarios stay optional.

### `design`

Follows sections 1 to 4.

The approach: the alternatives, the seams to test at, what each slice delivers, and what blocks what. Each decision that passes the ADR tests is recorded through [`adr.md`](adr.md) as it's made (section 3).

### `adr`

Follows sections 1 and 2.

One decision: the forces behind it, the alternatives and why each lost, and what would justify revisiting it. Skip any of these the caller's interview already settled.

### `quickfix`

Uses the ADR tests, section 4.

The eligibility check, which is short:

- **One ticket's worth?** Small work that one quickfix ticket can track, in one PR or a few. It has no spec, no design and no slices.
- **Without `--adr`:** no decision in the work passes the ADR tests.
- **With `--adr`:** the work is exactly one decision, with no code. The decision itself may pass the ADR tests. That's why it's recorded.

If the work doesn't fit, say why, and suggest the full flow, a change. The developer decides.
