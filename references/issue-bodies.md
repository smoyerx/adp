# Issue bodies

Every ADP skill that drafts an issue's body follows this file: `adp-capture` for every issue it drafts, `adp-quickfix` when it creates a quickfix ticket, and `adp-spec` when it creates a change ticket. They all use one shape, so an issue written down now and adopted later already reads like a ticket ADP created. A slice ticket's body isn't drafted: `adp tickets` writes it.

## 1. The shape

- **Every body** has `## Problem` and `## Outcome`. Together they give the problem and the outcome wanted, with enough context that someone who wasn't in the conversation can act on the issue or adopt it.
- **A body from an observation, an incident or a failure** also has these sections, in this order, after `## Outcome`:
    - `## What happened`
    - `## Expected`
    - `## To reproduce`
    - `## Evidence`, such as an error message, a commit or a PR

    When a part isn't known, say so, such as "Not known yet", rather than leaving the section out. A body from a brainstorm leaves all four out.
- **It stays thin.** Each section is a few lines, and no spec or design text is copied in (adp.md §5, *Tickets are thin*). A change ticket's body is a summary, since its Intent goes in `spec.md`. `adp spec` appends a pointer to the change folder after the body, so don't write one.
- **No metadata lines,** such as `ADP-Ticket:` or `ADP-Slice:`, and no closing-keyword phrase, as [Write the title and the body](pull-requests.md#2-write-the-title-and-the-body) defines it.

## 2. Examples

From a brainstorm:

```markdown
## Problem

Reports export only as CSV. Finance re-keys them into spreadsheets every month, which is slow and error-prone.

## Outcome

A report can be exported as a spreadsheet file, with the same columns and number formats as on screen.
```

From a failure:

```markdown
## Problem

Saving a profile with a non-ASCII display name fails, so those users can't change their profile.

## Outcome

Any valid Unicode display name saves, and is shown as entered.

## What happened

Saving the name "Zoë" shows "Something went wrong", and the profile is unchanged.

## Expected

The profile saves with the name "Zoë".

## To reproduce

1. Open the profile page.
2. Set the display name to "Zoë" and save.

## Evidence

The server log shows `invalid byte sequence for encoding "LATIN1"` at each save. First seen after the database move on 2026-11-02.
```
