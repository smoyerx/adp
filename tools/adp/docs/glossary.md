# Glossary: ADP

Terms for the `tools/adp` scope: ADP's skills, references, CLI and docs. Each term is defined once here; the rules behind it are in `tools/adp/docs/adp.md`, at the section given.

**`<docs>`** — A scope's `<scope>/docs/` directory, or the root `docs/` for work with no home scope. Where a change's folder, its ADRs and its glossary live. (adp.md §4 Scope)

**ADP label** — `adp:change` or `adp:quickfix`, the only labels ADP reads. An issue's ADP label gives its kind. The names are fixed. (§5 Issue kinds)

**ADR tests** — The three tests for whether a decision deserves an ADR: it's hard to reverse, surprising without context, and the result of a real trade-off. Guidance for interviews, `quickfix`'s eligibility check and review; never a gate. (§7 Interviewing)

**Change** — Work that takes the full lifecycle: a change ticket, a change folder holding its `spec.md` and `design.md`, and one slice ticket per slice. Current while its change ticket is open. Contrast *quickfix*. *Avoid:* feature, epic, project. (§3)

**Change folder** — The folder `<docs>/changes/<N>-<slug>/` on the default branch that holds a change's `spec.md` and `design.md`, named for its change ticket's number. It never moves. *Avoid:* spec folder, change directory. (§4 Layout, §5 Issue kinds)

**Change ticket** — An issue with the `adp:change` label. It holds a change's intent and work state, and its slice tickets are its sub-issues. Its number names the change's folder and ADRs. (§5 Issue kinds)

**Dropped** — Of a slice: marked with a `Dropped:` field in `design.md`, so it won't be built. A dropped slice stays in the design with its id, and is finished. *Avoid:* deleted, removed; slices are never deleted. (§4 Document structure)

**Finding** — One shape that needs attention, as reported by the `adp` CLI or a skill: what was found, the issues, PRs, slices or folders it concerns, and a hint. A finding takes away the status of everything in the change or quickfix it belongs to. *Avoid:* error; a finding is an answer, not a failure to give one. (§5 Status, §5 Needs attention)

**Finished** — Of a slice: its ticket is closed, for any reason, or it is dropped. A slice blocks others until it's finished. (§4 Document structure)

**GitHub contract suite** — The tests that check, against live GitHub, every GitHub and `gh` behavior ADP relies on. They write only to a scratch repository. Contrast *scenario table*. (CLI spec §2.11)

**Hint** — The suggested resolution a finding carries. It helps, but is never a complete list of fixes. (§5 Needs attention)

**Kind** — Which ADP issue an issue is: change ticket, slice ticket, quickfix ticket, or outside ADP. Given by ADP labels and, for a slice ticket, its sub-issue link and `ADP-Slice:` line; never by a change folder or ADR name. (§5 Issue kinds)

**Metadata line** — A line on GitHub that ADP reads: `ADP-Ticket:` in a PR's description, or `ADP-Slice:` in a slice ticket's body. One line per fact, read strictly. Everything else ADP writes on GitHub is for people and is never read. (§5 Metadata lines)

**Needs attention** — The state of any shape that isn't a normal state. A skill that meets one changes nothing, reports the finding, and suggests a fix. (Principle 2, §5 Needs attention)

**Normal state** — A shape ADP defines exactly, with a status, and that skills act on. Everything else needs attention. (Principle 2, §5 Status)

**Outside ADP** — An issue that isn't a change, slice or quickfix ticket, and doesn't have a shape that needs attention; or a PR with no `ADP-Ticket:` line, or `ADP-Ticket: none`. Some skills take an issue outside ADP as input (§7). (§5 Issue kinds, §5 PRs)

**Quickfix ticket** — An issue with the `adp:quickfix` label: small, single-ticket work on the fast path, with no spec, design or slices, or the recording of one decision with no code. *Avoid:* bug, bugfix; a quickfix needn't fix a bug. (§5 Issue kinds, Principle 10)

**Scenario table** — The `adp` CLI's test cases: rows of a starting state, a command and its result, run offline against fixtures. Also the regression suite for later changes to adp.md. Contrast *GitHub contract suite*. (CLI spec §3)

**Scope** — The directory path of a software artifact developed with ADP, such as `products/app1`. At any depth, and one scope may sit inside another. A change's scope decides only where its folder lives; its slices cross scopes freely. (§4 Scope)

**Slice ticket** — An unlabeled issue that is a sub-issue of a change ticket and has a valid `ADP-Slice:` line whose id no other sub-issue of that change ticket has. One per slice that isn't dropped. *Avoid:* task, sub-task. (§5 Issue kinds, §5 Tickets)

**Specifying** — The first status of an open change ticket: no change folder on the default branch yet. (§5 Status)

**Status** — The ADP state of a ticket or change in a normal shape, such as Blocked or Ready to close, worked out each time from GitHub and git. Never stored. A shape that needs attention has no status. (§5 Status)
