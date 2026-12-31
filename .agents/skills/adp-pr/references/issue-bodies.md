# Issue bodies

`adp-capture` follows this file for every issue it drafts. They all have one shape, so an issue that `adp-quickfix` or `adp-spec` adopts later already reads like an ADP ticket. A slice ticket's body isn't drafted: `adp tickets` writes it.

## 1. The shape

- **Every body** has `## Problem` and `## Outcome`. Together they give the problem and the outcome wanted, with enough context that someone who wasn't in the conversation can act on the issue or adopt it.
- **A body from an observation, an incident or a failure** also has these sections, in this order, after `## Outcome`:
    - `## What happened`
    - `## Expected`
    - `## To reproduce`
    - `## Evidence`, such as an error message, a commit or a PR

    When a part isn't known, say so, such as "Not known yet", rather than leaving the section out. A body from a brainstorm leaves all four out.
- **It stays thin.** Each section is a few lines, and no spec or design text is copied in. For a change, the body is a summary, since its Intent goes in `spec.md`.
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
