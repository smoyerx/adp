---
status: accepted
superseded_by: null
---
# Let one apply run post a pass on every PR that qualifies

## Context

When a repository adopts ADP and requires the check `adp-check`, the PRs that were already open have no result for it, so they can't merge. `adp pass-old-prs --apply` posts a passing result on each one whose merge can't change the files ADP installs and that isn't ADP work. A repository can have hundreds of open PRs, and their authors go on pushing to them, editing them and opening more while the owner reads the list. ADP's other write commands take each confirmed write by name, and refuse if one no longer holds (ADR-32-apply-re-plans-named-writes).

## Decision

`adp pass-old-prs --apply` takes no PR numbers. It works the list out again from current state, and posts a pass on every PR that qualifies at that moment. What the owner confirms is the rule for which PRs qualify, not each PR. A PR that changed since the first run is passed or skipped by the same rule, and is never a reason to refuse. A pass that can't be posted doesn't stop the rest. The run reports every pass posted, every PR skipped with the reason, and every failure.

This is an exception for this command alone. Every other write command still follows ADR-32-apply-re-plans-named-writes.

## Consequences

- An owner runs one command, however many PRs are open, and a busy repository can't make it refuse again and again.
- Running it again is always safe, and is the way to finish after a failure.
- It can post a pass on a PR the owner wasn't shown, such as one that was opened from an old branch after the first run. The rule bounds the harm: merging such a PR leaves the default branch's skills and install script as they were, and a new push to it needs a new result.
- The rule has to be strict enough to stand without a person looking at each PR, so any loosening of it reopens this decision.
- "The CLI writes only what a human named" is no longer true of every command, so ADP's documents name the exception.

## Alternatives considered

- **Name each PR, as other write commands do.** The owner would pass a long list of numbers back to the command, and one push or edit to any of them would refuse the whole run.
- **Name each PR, and skip those that no longer hold.** It never posts on a PR the owner wasn't shown, but the list is still long, and an owner facing hundreds of PRs would paste it back unread, so naming them would add no real review.

## Revisit if

A pass posted on a PR its owner hadn't seen lets through a merge that the check should have stopped, or the command comes to write anything besides these passes.
