# ADP's vocabulary

The terms ADP's skills and the `adp` CLI use. Look up a term here when an instruction or the CLI's output uses one you can't interpret.

**`<devdocs>`** — A project's `devdocs/` directory: `<project-path>/devdocs/`, or `devdocs/` for the root project. Where a change's folder, its ADRs and its glossary live.

**ADP label** — `adp:change` or `adp:quickfix`, the only labels ADP reads. An issue's ADP label gives its kind. The names are fixed.

**ADR** — An architecture decision record: one decision, why it was made and what would change it, in a file `<devdocs>/adr/<N>-<slug>.md`, referred to as `ADR-<N>-<slug>`. It is *named for* ticket `<N>`, the change ticket it belongs to or the quickfix ticket that recorded it, and its slug is unique among the ADRs named for that ticket, in any project. Its status is `accepted` from the moment it merges, or `superseded`, with `superseded_by` naming the ADR that replaced it; an accepted ADR is otherwise never edited.

**ADR tests** — The three tests for whether a decision deserves an ADR: it's hard to reverse, surprising without context, and the result of a real trade-off. Guidance for interviews, `quickfix`'s eligibility check, the implementation plan and review; never a gate.

**Amendment** — A normal PR that changes a merged `spec.md` or `design.md`, naming the change ticket, or that changes a founding document for a quickfix, naming the quickfix ticket. `spec` and `design` act only before their file merges, and point to an amendment after. `implement`, or `quickfix` for a founding document, opens one first when its plan finds a gap. A design amendment that adds slices is followed by a `tickets` run.

**Apply run** — A write command run with `--apply`, naming the writes a human confirmed. It works the write plan out again from current state and makes the named writes only if they all still hold; otherwise it refuses and writes nothing. `adp pass-old-prs` alone names no writes: its apply run makes every write its rule gives at that moment. *Avoid:* execute, commit; commit is git's.

**Blocked-by dependency** — GitHub's native link saying one issue is blocked by another. `tickets` writes one for each blocker of a slice it creates a ticket for, so GitHub's own views show the order, and never refreshes or removes it. ADP never reads it: a slice's blockers come from `Blocked by:` in `design.md`. *Avoid:* blocker, which is a slice.

**Change** — Work that takes the full lifecycle: a change ticket, a change folder holding its `spec.md` and `design.md`, and one slice ticket per slice. Current while its change ticket is open. Contrast *quickfix*. *Avoid:* feature, epic, project.

**Change folder** — The folder `<devdocs>/changes/<N>-<slug>/` on the default branch that holds a change's `spec.md` and `design.md`, named for its change ticket's number. It never moves. *Avoid:* spec folder, change directory.

**Change ticket** — An issue with the `adp:change` label. It holds a change's intent and work state, and its slice tickets are its sub-issues. Its number names the change's folder and ADRs.

**Closing comment** — The comment the `adp` CLI posts on a change ticket it closes: which command closed it, each slice with its ticket and how it finished, and the change's ADRs. For people; no skill reads it.

**Closing-keyword phrase** — A form of close, fix or resolve directly before an issue reference, anywhere in a PR's title or description. GitHub closes the issue when such a PR merges, so no ADP PR has one: `adp pr` refuses one, and `adp check` fails one. ADP's skills write none in a commit's message either, since merging can bring the message to the default branch, where GitHub acts on it too. ADP matches more broadly than GitHub does.

**Designing** — The status of an open change ticket whose change folder is on the default branch with no `design.md` yet: its spec has merged, and its next step is `design`. Contrast *Specifying*, before it.

**Dropped** — Of a slice: marked with a `Dropped:` field in `design.md`, so it won't be built. A dropped slice stays in the design with its id, and is finished. *Avoid:* deleted, removed; slices are never deleted.

**Finding** — One shape that needs attention, as reported by the `adp` CLI or a skill: what was found, the issues, PRs, slices or folders it concerns, and a hint. A finding takes away the status of everything in the change or quickfix it belongs to. *Avoid:* error; a finding is an answer, not a failure to give one.

**Finished** — Of a slice: its ticket is closed, for any reason, or it is dropped. A slice blocks others until it's finished.

**Founding document** — A document a project starts from, written outside of ADP, such as a PRD or `ARCHITECTURE.md`, and named in the project's `CLAUDE.md`/`AGENTS.md`. ADP's work reads it as guidance, and a spec, design or amendment PR may amend it where its work requires, but ADP doesn't produce or track it. *Avoid:* outside ADP, which describes issues and PRs. Contrast *ADR*, which ADP produces.

**Hint** — The suggested next step a finding, report, warning or refusal carries, fixed for its code: for a finding, how to resolve it; for a warning, what to weigh before continuing. It helps, but is never a complete list of fixes.

**Implementation plan** — The plan `implement` or `quickfix` works out, in the agent's plan mode where there is one, which a human approves before any code is written. It includes the write plan's writes, so its approval covers them. It lives only in the session. Contrast *write plan*.

**Install script** — The script that installs the `adp` a repository's installed skills need, or the version it's given, after verifying it. `adp install` writes it to `.adp/install.sh`, which the repository commits, and each release includes it. *Avoid:* installer. Contrast `adp install`, which writes the skills and this script into a repository.

**Installed skills** — The ADP skills `adp install` writes into a repository's `.agents/skills/`, which the repository commits. Their version is the repository's ADP version, and `adp check` fails unless they are exactly what the running `adp` would install.

**Kind** — Which ADP issue an issue is: change ticket, slice ticket, quickfix ticket, or outside ADP. Given by ADP labels and, for a slice ticket, its sub-issue link and `ADP-Slice:` line; never by a change folder or ADR name.

**Metadata line** — A line on GitHub that ADP reads: `ADP-Ticket:` in a PR's description, or `ADP-Slice:` in a slice ticket's body. One line per fact, read strictly. Everything else ADP writes on GitHub is for people and is never read.

**Needs attention** — The state of any shape that isn't a normal state. A skill that meets one changes nothing, reports the finding, and suggests a fix.

**Normal state** — A shape ADP defines exactly, with a status, and that skills act on. Everything else needs attention.

**Outside ADP** — An issue that isn't a change, slice or quickfix ticket, and doesn't have a shape that needs attention; or a PR with no `ADP-Ticket:` line, or `ADP-Ticket: none`. Some skills take an issue outside ADP as input.

**Pre-ADP PR** — An open PR whose branch has no ADP skills, usually because it was opened before the repository adopted ADP. `adp pass-old-prs` posts a passing result for the ADP check on each one that changes none of the files ADP installs and has no `ADP-Ticket:` line. *Avoid:* old PR, except in the command's name; a pre-ADP PR can be recent. Also stale PR, which says nobody is working on it.

**Project** — A directory whose work is documented in its own `devdocs/`, such as `products/app1`. At any depth, and one project may sit inside another. The repository root is always a project, the *root project*, and its `devdocs/` also holds repo-wide work; a repository that isn't a monorepo usually has only that one. Its *project path* is relative to the repository root, `.` for the root project. A change's project decides only where its folder lives; its slices cross projects freely. *Avoid:* scope; also project for the whole repository.

**Quickfix ticket** — An issue with the `adp:quickfix` label: small, single-ticket work on the fast path, with no spec, design or slices, or the recording of one decision with no code. *Avoid:* bug, bugfix; a quickfix needn't fix a bug.

**Reference section** — The `reference` object in every `--json` document the `adp` CLI prints: each field present in that document, by its path, such as `result.writes[].op`, with its description. A skill reads a field's meaning there.

**Report** — A normal state that a skill or write plan doesn't act on, given with its next step, such as a slice ticket In progress during `closeout`. Not a finding: it takes away no status.

**Slug** — The words after the number in a change folder's or an ADR's name, such as `card-refunds` in `31-card-refunds`. A change folder's slug is worked out from its change ticket's title when `spec` adopts the ticket, and never changes, even when the title is edited. An ADR's slug is chosen when it's written, unique among the ADRs named for its ticket.

**Slice** — One `### S<n>: <title>` section of a change's `design.md`: a unit of the change's work, with a `Blocked by:` field, built under its own slice ticket. Its *blockers* are the slices in its `Blocked by:` that aren't finished. Contrast *slice ticket*, the issue that tracks it.

**Slice ticket** — An unlabeled issue that is a sub-issue of a change ticket and has a valid `ADP-Slice:` line whose id no other sub-issue of that change ticket has. One per slice that isn't dropped. *Avoid:* task, sub-task.

**Specifying** — The first status of an open change ticket: no change folder on the default branch yet.

**Status** — The ADP state of a ticket or change in a normal shape, such as Blocked or Ready to close, worked out each time from GitHub and git. Never stored. A shape that needs attention has no status.

**Warning** — Something a skill names, with its hint, asking whether to continue, such as a ticket assigned to someone else. Not a finding: it takes away no status and blocks nothing.

**Write command** — An `adp` command that can write to GitHub, given `--apply`: `adp spec`, `adp tickets`, `adp quickfix`, `adp capture`, `adp implement`, `adp closeout`, `adp abandon` or `adp pass-old-prs`. Each prints a write plan, and writes only when applied. A skill runs each one except `adp pass-old-prs`, which a repository's owner runs when adopting ADP. *Avoid:* describing them as `gh` wrappers; they're ADP's actions.

**Write plan** — What an `adp` command reports without `--apply`: the writes it would make, each with its evidence, and any warnings, reports, stops and findings. Read-only and never stored. A human confirms it, and the apply run makes only the confirmed writes, and only if they still hold. *Avoid:* plan alone, which could be read as the spec, the design, or the implementation plan.
