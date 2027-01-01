# Glossary: ADP

Terms for this repository's root project: ADP's skills, references, CLI and docs. Each term is defined once here.

A term is ADP's vocabulary when what ships uses it: a skill, a shared reference, or the `adp` CLI's output, its reference section, messages and hints included. Every other term is for developing ADP only. Only the first section below ships, as each skill's `references/glossary.md`. Whoever adds a term puts it in the section this rule gives, in alphabetical order.

## ADP's vocabulary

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

## For developing ADP

**ADP's vocabulary** — The glossary's terms that what ships uses: the skills, the shared references and the `adp` CLI's output. The bundle carries only these, as each skill's `references/glossary.md`; every other term is for developing ADP only. *Avoid:* project glossary, which is a project's whole glossary.

**Boundary line** — A sentence in an adp-* skill's description that sends a request near its edge to another skill, such as "For work that has no issue yet, use adp-capture first". The only text in a description aimed at near-misses. *Avoid:* redirect, which a skill's body does at run time.

**Bundle** — ADP's skills and the shared `references/` they use, built from one source tree into self-contained skills, each named `adp-<name>`, at the same version as the `adp` CLI, which carries it and writes it into a repository with `adp install`. *Avoid:* plugin, which is one harness's packaging.

**GitHub contract suite** — The tests that check, against live GitHub, every GitHub and `gh` behavior ADP relies on. They run in the remote tier, and write only to a throwaway repository. Contrast *scenario table*.

**Home repository** — The repository ADP lives in, whose PRs run ADP's tests and receive the remote tier's results, and where its releases are published. It is configuration, never named in ADP's code. Contrast *throwaway repository*.

**JSON reference document** — The YAML files in the `adp` CLI's source that describe each field of its `--json` output: the single, tested source of the reference section's descriptions, read by whoever writes or changes a skill. Not in the bundle; no skill reads it at run time.

**Local tier** — The tests that use only fixtures they create and ADP's own source tree, never GitHub or the repository around them, and write nothing. They run on a laptop and in the home repository's PR checks. *Avoid:* offline tests, which says how they're run, not what they may touch. Contrast *remote tier*.

**Prerelease** — A release whose tag has a suffix, such as `v0.5.0-rc.1`, marked as a prerelease on GitHub. ADP's own repository pins prereleases to use them on real work before a stable release.

**Release** — A published version of ADP: the `adp` binaries for each supported platform, built from a release tag, each carrying the bundle at the tag's version. Published only through the release gate. *Avoid:* build, which may be a test build. Contrast *test build*.

**Release gate** — The local tier and the remote tier's live suite run against a release's exact artifacts, from its draft, and the contract suite's latest result on the default branch must have passed, with no open alert for it; the release is published only if all of these hold.

**Remote tier** — The tests that reach GitHub. Each run creates a throwaway repository in the test organization, sets it up, runs its suites there and deletes it. Contrast *local tier*.

**Routing benchmark** — Realistic prompts in three groups, must fire, near-miss and must stay quiet, each run once or more by an agent in a fixture where only reads execute, scored by the skill it picks first. It compares routing before and after a change to the adp-* skills' descriptions, as rates on one harness version, model and set of competing skills, and the developer runs it by hand. Never a test or a gate. *Avoid:* routing test, eval suite. Contrast *local tier*.

**Run budget** — The time and API calls a kind of remote-tier run is designed to stay within, such as a PR's live run. A design target, never a gate: a run over budget passes or fails on its tests alone, and on the default branch it raises an alert. *Avoid:* limit and quota, which are GitHub's.

**Runner repository** — The repository in the test organization where every remote-tier run executes, holding the tier's write credentials. It is never marked, and never deleted by the tier. It is configuration, never named in ADP's code. Contrast *home repository* and *throwaway repository*.

**Scenario table** — The `adp` CLI's test cases: rows of a starting state, a command and its result, run offline against fixtures. Also the regression suite for later changes to adp.md. Contrast *GitHub contract suite*.

**Setup action** — The GitHub Action ADP ships, which runs its own copy of the install script to put the `adp` a repository's installed skills need on a job's PATH. It doesn't run `adp check`. *Avoid:* ADP action, check action.

**Skill command** — The `adp` command named for a skill, which makes that skill's input decision and prints its write plan: `adp spec`, `adp design`, `adp adr`, `adp tickets`, `adp quickfix`, `adp capture`, `adp implement`, `adp closeout` and `adp abandon`. Read-only without `--apply`; `adp design` and `adp adr` never write. Contrast *write command*, the ones that can. *Avoid:* check, which is `adp check`'s.

**Test build** — A build of ADP from a commit that isn't a release tag, such as a PR's head, with a version derived from git that no release can have. The tiers test test builds; a test build never becomes a GitHub release. *Avoid:* candidate and release candidate; a release candidate is a prerelease. Contrast *release*.

**Test organization** — The GitHub organization the remote tier creates its throwaway repositories in. A dedicated one is recommended. It is configuration, never named in ADP's code.

**Throwaway repository** — A repository the remote tier creates for one run, marks as its own and deletes when the run ends. Only a repository with that mark is ever deleted. *Avoid:* scratch repository, which persists.
