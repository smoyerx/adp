# Glossary: ADP

Terms for the `tools/adp` scope: ADP's skills, references, CLI and docs. Each term is defined once here; the rules behind it are in `tools/adp/docs/adp.md`, in the section named; a principle is named by its words.

**`<docs>`** — A scope's `<scope>/docs/` directory, or the root `docs/` for work with no home scope. Where a change's folder, its ADRs and its glossary live. (Scope)

**ADP label** — `adp:change` or `adp:quickfix`, the only labels ADP reads. An issue's ADP label gives its kind. The names are fixed. (Issue kinds)

**ADP's vocabulary** — The glossary's terms that what ships uses: the skills, the shared references and the `adp` CLI's output. The bundle carries only these, as each skill's `references/glossary.md`; every other term is for developing ADP only. *Avoid:* project glossary, which is the whole scope glossary.

**ADR** — An architecture decision record: one decision, why it was made and what would change it, in a file `<docs>/adr/<N>-<slug>.md`, referred to as `ADR-<N>-<slug>`. It is *named for* ticket `<N>`, the change ticket it belongs to or the quickfix ticket that recorded it, and its slug is unique among the ADRs named for that ticket, in any scope. Its status is `accepted` from the moment it merges, or `superseded`, with `superseded_by` naming the ADR that replaced it; an accepted ADR is otherwise never edited. (Naming, ADR template, Frontmatter)

**ADR tests** — The three tests for whether a decision deserves an ADR: it's hard to reverse, surprising without context, and the result of a real trade-off. Guidance for interviews, `quickfix`'s eligibility check, `implement`'s plan and review; never a gate. (Interviewing)

**Amendment** — A normal PR that changes a merged `spec.md` or `design.md`, naming the change ticket. `spec` and `design` act only before their file merges, and point to an amendment after. `implement` opens one first when its plan finds a gap in the spec, the design or a founding document. A design amendment that adds slices is followed by a `tickets` run. (PRs and the `ADP-Ticket:` field, Document structure; #54's spec §2.2)

**Apply run** — A write command run with `--apply`, naming the writes a human confirmed. It works the write plan out again from current state and makes the named writes only if they all still hold; otherwise it refuses and writes nothing. *Avoid:* execute, commit; commit is git's. (Packaging; #32's spec §2.3)

**Blocked-by dependency** — GitHub's native link saying one issue is blocked by another. `tickets` writes one for each blocker of a slice it creates a ticket for, so GitHub's own views show the order, and never refreshes or removes it. ADP never reads it: a slice's blockers come from `Blocked by:` in `design.md`. *Avoid:* blocker, which is a slice. (Tickets)

**Bundle** — ADP's skills and the shared `references/` they use, built from one source tree into self-contained skills, each named `adp-<name>`, at the same version as the `adp` CLI, which carries it and writes it into a repository with `adp install`. *Avoid:* plugin, which is one harness's packaging. (Packaging)

**Change** — Work that takes the full lifecycle: a change ticket, a change folder holding its `spec.md` and `design.md`, and one slice ticket per slice. Current while its change ticket is open. Contrast *quickfix*. *Avoid:* feature, epic, project. (Artifact model)

**Change folder** — The folder `<docs>/changes/<N>-<slug>/` on the default branch that holds a change's `spec.md` and `design.md`, named for its change ticket's number. It never moves. *Avoid:* spec folder, change directory. (Layout, Issue kinds)

**Change ticket** — An issue with the `adp:change` label. It holds a change's intent and work state, and its slice tickets are its sub-issues. Its number names the change's folder and ADRs. (Issue kinds)

**Closing comment** — The comment the `adp` CLI posts on a change ticket it closes: which command closed it, each slice with its ticket and how it finished, and the change's ADRs. For people; no skill reads it. (Status; #32's spec §2.4)

**Closing-keyword phrase** — A form of close, fix or resolve directly before an issue reference, anywhere in a PR's title or description. GitHub closes the issue when such a PR merges, so no ADP PR has one: `adp pr` refuses one, and `adp check` fails one. ADP matches more broadly than GitHub does. (Closing keywords; #32's spec §2.6)

**Designing** — The status of an open change ticket whose change folder is on the default branch with no `design.md` yet: its spec has merged, and its next step is `design`. Contrast *Specifying*, before it. (Status)

**Dropped** — Of a slice: marked with a `Dropped:` field in `design.md`, so it won't be built. A dropped slice stays in the design with its id, and is finished. *Avoid:* deleted, removed; slices are never deleted. (Document structure)

**Finding** — One shape that needs attention, as reported by the `adp` CLI or a skill: what was found, the issues, PRs, slices or folders it concerns, and a hint. A finding takes away the status of everything in the change or quickfix it belongs to. *Avoid:* error; a finding is an answer, not a failure to give one. (Status, Needs attention)

**Finished** — Of a slice: its ticket is closed, for any reason, or it is dropped. A slice blocks others until it's finished. (Document structure)

**Founding document** — A document a project starts from, written outside of ADP, such as a PRD or `ARCHITECTURE.md`, and named in the project's `CLAUDE.md`/`AGENTS.md`. ADP's work reads it as guidance, and a spec or design PR may amend it where its work requires, but ADP doesn't produce or track it. *Avoid:* outside ADP, which describes issues and PRs. Contrast *ADR*, which ADP produces. (Founding documents)

**GitHub contract suite** — The tests that check, against live GitHub, every GitHub and `gh` behavior ADP relies on. They run in the remote tier, and write only to a throwaway repository. Contrast *scenario table*. (CLI spec §2.11; #51's spec §2.6)

**Hint** — The suggested next step a finding, report, warning or refusal carries, fixed for its code: for a finding, how to resolve it; for a warning, what to weigh before continuing. It helps, but is never a complete list of fixes. (Needs attention)

**Home repository** — The repository ADP lives in, whose PRs run ADP's tests and receive the remote tier's results, and where its releases are published. It is configuration, never named in ADP's code. Contrast *throwaway repository*. (#51's spec §2.10)

**Implementation plan** — The plan `implement` works out in the agent's plan mode, which a human approves before any code is written. It includes the write plan's writes, so its approval covers them. It lives only in the session. Contrast *write plan*. (Implementation; #32's spec §2.2)

**Installed skills** — The ADP skills `adp install` writes into a repository's `.agents/skills/`, which the repository commits. Their version is the repository's ADP version, and `adp check` fails unless they are exactly what the running `adp` would install. *Avoid:* bundle, which is what ADP releases. (#3's spec §2.3, §2.4)

**JSON reference document** — The YAML files in the `adp` CLI's source that describe each field of its `--json` output: the single, tested source of the reference section's descriptions, read by whoever writes or changes a skill. Not in the bundle; no skill reads it at run time. (Packaging; #94's spec §2.3)

**Kind** — Which ADP issue an issue is: change ticket, slice ticket, quickfix ticket, or outside ADP. Given by ADP labels and, for a slice ticket, its sub-issue link and `ADP-Slice:` line; never by a change folder or ADR name. (Issue kinds)

**Local tier** — The tests that use only fixtures they create and ADP's own source tree, never GitHub or the repository around them, and write nothing. They run on a laptop and in the home repository's PR checks. *Avoid:* offline tests, which says how they're run, not what they may touch. Contrast *remote tier*. (#51's spec §2.1)

**Metadata line** — A line on GitHub that ADP reads: `ADP-Ticket:` in a PR's description, or `ADP-Slice:` in a slice ticket's body. One line per fact, read strictly. Everything else ADP writes on GitHub is for people and is never read. (Metadata lines)

**Needs attention** — The state of any shape that isn't a normal state. A skill that meets one changes nothing, reports the finding, and suggests a fix. (the principle *Exact in the normal case*, Needs attention)

**Normal state** — A shape ADP defines exactly, with a status, and that skills act on. Everything else needs attention. (the principle *Exact in the normal case*, Status)

**Outside ADP** — An issue that isn't a change, slice or quickfix ticket, and doesn't have a shape that needs attention; or a PR with no `ADP-Ticket:` line, or `ADP-Ticket: none`. Some skills take an issue outside ADP as input (Skill set). (Issue kinds, PRs and the `ADP-Ticket:` field)

**Prerelease** — A release whose tag has a suffix, such as `v0.5.0-rc.1`, marked as a prerelease on GitHub. ADP's own repository pins prereleases to use them on real work before a stable release. (#3's spec §2.2)

**Quickfix ticket** — An issue with the `adp:quickfix` label: small, single-ticket work on the fast path, with no spec, design or slices, or the recording of one decision with no code. *Avoid:* bug, bugfix; a quickfix needn't fix a bug. (Issue kinds, the principle *A genuinely lighter path*)

**Reference section** — The `reference` object in every `--json` document the `adp` CLI prints: each field present in that document, by its path, such as `result.writes[].op`, with its description. A skill reads a field's meaning there. *Avoid:* JSON reference document, its source. (Packaging; #94's spec §2.1)

**Release** — A published version of ADP: the `adp` binaries for each supported platform, built from a release tag, each carrying the bundle at the tag's version. Published only through the release gate. *Avoid:* build, which may be a test build. Contrast *test build*. (#3's spec §2.1, §2.2)

**Release gate** — The local tier and the remote tier's live suite run against a release's exact artifacts, from its draft, and the contract suite's latest result on the default branch must have passed, with no open alert for it; the release is published only if all of these hold. (#3's spec §2.2, #204's spec §2.5)

**Remote tier** — The tests that reach GitHub. Each run creates a throwaway repository in the test organization, sets it up, runs its suites there and deletes it. Contrast *local tier*. (#51's spec §2.2)

**Report** — A normal state that a skill or write plan doesn't act on, given with its next step, such as a slice ticket In progress during `closeout`. Not a finding: it takes away no status. (Needs attention; #32's spec §2.3)

**Run budget** — The time and API calls a kind of remote-tier run is designed to stay within, such as a PR's live run. A design target, never a gate: a run over budget passes or fails on its tests alone, and on the default branch it raises an alert. *Avoid:* limit and quota, which are GitHub's. (#204's spec §2.2)

**Runner repository** — The repository in the test organization where every remote-tier run executes, holding the tier's write credentials. It is never marked, and never deleted by the tier. It is configuration, never named in ADP's code. Contrast *home repository* and *throwaway repository*. (#51's design)

**Scenario table** — The `adp` CLI's test cases: rows of a starting state, a command and its result, run offline against fixtures. Also the regression suite for later changes to adp.md. Contrast *GitHub contract suite*. (CLI spec §3)

**Scope** — The directory path of a software artifact developed with ADP, such as `products/app1`. At any depth, and one scope may sit inside another. A change's scope decides only where its folder lives; its slices cross scopes freely. (Scope)

**Skill command** — The `adp` command named for a skill, which makes that skill's input decision and prints its write plan: `adp spec`, `adp design`, `adp adr`, `adp tickets`, `adp quickfix`, `adp capture`, `adp implement`, `adp closeout` and `adp abandon`. Read-only without `--apply`; `adp design` and `adp adr` never write. Contrast *write command*, the ones that can. *Avoid:* check, which is `adp check`'s. (Packaging; #54's spec §2.3; #86's spec §2.3)

**Slug** — The words after the number in a change folder's or an ADR's name, such as `card-refunds` in `31-card-refunds`. A change folder's slug is worked out from its change ticket's title when `spec` creates or adopts the ticket, and never changes, even when the title is edited. An ADR's slug is chosen when it's written, unique among the ADRs named for its ticket. (Naming; #54's spec §2.5)

**Slice** — One `### S<n>: <title>` section of a change's `design.md`: a unit of the change's work, with a `Blocked by:` field, built under its own slice ticket. Its *blockers* are the slices in its `Blocked by:` that aren't finished. Contrast *slice ticket*, the issue that tracks it. (Document structure, Slicing)

**Slice ticket** — An unlabeled issue that is a sub-issue of a change ticket and has a valid `ADP-Slice:` line whose id no other sub-issue of that change ticket has. One per slice that isn't dropped. *Avoid:* task, sub-task. (Issue kinds, Tickets)

**Specifying** — The first status of an open change ticket: no change folder on the default branch yet. (Status)

**Status** — The ADP state of a ticket or change in a normal shape, such as Blocked or Ready to close, worked out each time from GitHub and git. Never stored. A shape that needs attention has no status. (Status)

**Test build** — A build of ADP from a commit that isn't a release tag, such as a PR's head, with a version derived from git that no release can have. The tiers test test builds; a test build never becomes a GitHub release. *Avoid:* candidate and release candidate; a release candidate is a prerelease. Contrast *release*. (#3's spec §2.2)

**Test organization** — The GitHub organization the remote tier creates its throwaway repositories in. A dedicated one is recommended. It is configuration, never named in ADP's code. (#51's spec §2.4)

**Throwaway repository** — A repository the remote tier creates for one run, marks as its own and deletes when the run ends. Only a repository with that mark is ever deleted. *Avoid:* scratch repository, which persists. (#51's spec §2.4)

**Warning** — Something a skill names, with its hint, asking whether to continue, such as a ticket assigned to someone else. Not a finding: it takes away no status and blocks nothing. (Tickets)

**Write command** — A skill command that can write to GitHub, given `--apply`: `adp spec`, `adp tickets`, `adp quickfix`, `adp capture`, `adp implement`, `adp closeout` or `adp abandon`. Each prints a write plan, and writes only when applied. *Avoid:* describing them as `gh` wrappers; they're ADP's actions. (#32's spec §2.3, §2.4; #54's spec §2.3; #86's spec §2.3)

**Write plan** — What a skill command reports without `--apply`: the writes it would make, each with its evidence, and any warnings, reports, stops and findings. Read-only and never stored. A human confirms it, and the apply run makes only the confirmed writes, and only if they still hold. *Avoid:* plan alone, which could be read as the spec, the design, or `implement`'s implementation plan. (Packaging; #32's spec §2.3)
