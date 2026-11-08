# ADP bootstrap notes

*Temporary.* State, decisions and notes for ADP's bootstrap that don't yet have a home in git. Delete each section once its content does (the change ticket, the bootstrap change's `spec.md` and `design.md`, its ADRs), and delete this file when it's empty.

## State

- `tools/adp/docs/adp.md` was last changed by `d0037d5` **Move issue kinds to labels and simplify ADP** (2026-10-02). It applies `tools/adp/docs/changes/labels-update.md` (committed in `6eb3e39`), which records the reasons for each item. Read the commit message and that spec first. A full review then fixed what it found in `af25d9a` **Fix lost-label and abandon gaps from review** (2026-10-03; see Next steps 1). In short, the labels update:
    - **Labels.** Issue kinds come from the `adp:change` and `adp:quickfix` labels, and slice tickets carry none (§5 Issue kinds).
        - The change folder is now a consistency check, not what decides a kind.
        - The two accepted gaps and the paragraph on how kinds change are gone.
        - "Who writes labels" is stated once, in §5 Issue kinds: `spec`, `quickfix` and `implement`, each under its existing checkpoint.
        - Open change tickets have a new first status, Specifying: no change folder yet.
        - There are four new label findings in §5 Needs attention.
        - §8 creates the labels and adds a procedure for recovering lost labels.
    - **PRs.** GitHub data may find candidate PRs, but only the parsed `ADP-Ticket:` field decides whether a PR names a ticket (§5 PRs).
    - **`abandon` never reverts.** It lists what merged, warns, and closes everything after one confirmation. Removing merged code is a quickfix.
    - **Blockers** come only from `design.md`. `tickets` writes native edges only for the tickets it creates, and ADP never reads them.
    - **Removed:**
        - `ensure-ticket`, now part of `tickets`;
        - the `Task` issue type, and with it the requirement that the repository be owned by an organization.
    - **`closeout`** asks for one confirmation per run, in which the human deselects any ticket that isn't complete.
    - **`spec`** adopts an issue outside ADP, or its own change ticket while it's Specifying. Any other ADP ticket gets one finding. The ticket it replaces appears only as a `Replaces #N` line.
    - **`list --adrs`** no longer gives acceptance order.
    - **`adp check`** is a read-only CLI command, run on every PR as a required status check (§7 Packaging, §8).
- **Three changes the spec didn't ask for.** Each fixes a contradiction the spec would otherwise have created; check them in the review:
    - `spec` takes its own Specifying change ticket, so §5 Status's "re-run `spec`" after a spec PR closes unmerged works. It warns on an open PR naming the ticket, as `design` does.
    - `design` and `tickets` each have a Specifying row, and `tickets` is normal only past Designing.
    - `abandon`'s hint for an issue outside ADP first suggests a lost label.
- **Earlier structure still holds** (`ed33277`). Each rule lives in one place, and other sections point to it:
    - §5 holds the ticket, PR, status, closing and abandoning rules;
    - §4 holds the formats, naming and scope;
    - §7 holds each skill's inputs and normal case.

  §6's diagrams are illustrations: where they differ, §5 and §7 govern.
- **History, briefly.**
    - Three gap analyses of the original model each found about 15 gaps. `838a16f` rebuilt it around an exact normal case, in which everything else goes to a human with a hint (Principle 2).
    - Five gap passes over the rebuild didn't bring the count down. `9875597` simplified the model instead.
    - `ed33277` put each rule in one place.
    - Three adversarial reviews after that found only hint problems.
    - The labels update then gave each kind a second signal, so a wrong kind becomes a finding instead of looking normal. It also removed the machinery that cost more than it was worth: reverts, native blockers, `ensure-ticket`, the `Task` type, per-ticket confirmations and ADR ordering.
- **Archive was considered and rejected** (2026-10-01). Moving closed change folders would break the links in slice tickets and cost a PR per move. `list --changes` gives the same view without moving anything.
- **Working practices** (auto-memory `adp-impact-list-before-edits` and `adp-review-stopping-rule`):
    - Before any `adp.md` edit, list every place the rule is stated or relied on, and what each becomes.
    - A review acts only on findings that make a skill take a wrong action or get stuck, and on true contradictions. Grammar goes to the CLI spec. Wording nits are noted or dropped.
- **Decisions git records only partly:**
    - **Unknown slices** made by hand before a design merges aren't a normal case. The finding plus its hint (remove the sub-issue link, re-link later) is the whole answer.
    - **ADP never reads PR file paths to work out kinds or status.** Labels removed the last reason to, which was telling apart a quickfix's cases in `adr`. Two places do read them, outside status: `adp check` (a PR's changed `design.md`) and §8's bulk recovery step 2 (open PRs that add a change folder), which a human runs.
    - **Scope nesting** uses nearest-wins, and only for glossaries. Each change folder and each ADR lives in exactly one scope.
    - **`.adp.yaml`**, if it's ever added, may narrow *where* ADP looks, such as paths to ignore, or rename the labels. It never changes *what* the rules mean.
    - **Label names are fixed** until `.adp.yaml` exists.
- **Earlier decisions still in force:**
    - **Strict metadata lines.** An invalid line, or more than one line with the same key, needs attention.
    - **PR template.** Its comment line is separate from the `ADP-Ticket:` line. An unfilled template needs attention, and a PR with no `ADP-Ticket:` line is outside ADP.
    - **PR field findings** apply only to open PRs. A merged PR with an invalid field names nothing. `adp check` now keeps such PRs from merging.
    - **PRs count only** when open or merged into the default branch.
    - **Sub-issues of a change ticket.** Every one must be an unlabeled slice ticket with a valid, unique `ADP-Slice:` line.
    - **Slice format.** A design with no slices, a stray `###` under `## Slices`, or a `Blocked by:` cycle needs attention. A dropped slice counts as finished.
- **Not gaps, but noted:**
    - Renaming the default branch probably drops earlier merged PRs from ADP, since merged PRs keep their old base name.
    - **Measure these in real use** (labels-update.md §7):
        - tickets closed by hand, or auto-closed by a `Fixes #N` in a squash commit, which still count as finished;
        - skipped quickfix `closeout` runs;
        - how long blocked slices wait for a `closeout` run on their blocker;
        - how often a change has no status because one finding took it away, such as a bad PR field or a stacked PR to another branch. If that's common, the rule's blast radius is too big;
        - drift in the checks only people enforce: quickfix eligibility, one agent session per slice, acceptance-criteria confirmation, and `ADP-Ticket: none` used to avoid tracking;
        - lost or wrong labels. Labels made this failure loud, not rare.
- **Notes for the CLI spec** (grammar and mechanics live there, not in `adp.md`):
    - **Kept from the pre-rebuild draft spec** (deleted 2026-10-03; everything else in it was obsolete):
        - **Version.** The CLI reports its version, and its machine-readable output changes only in step with it, so a skill checks the version before relying on the output.
        - **Authentication.** It uses whatever host `gh` is logged into, including GitHub Enterprise Server. If `gh` isn't logged in, it says to run `gh auth login` and reports nothing else.
        - **Output.** Every report comes in two forms: readable text for people, and a documented machine-readable form, documented well enough to write a skill against without reading the CLI's source.
        - **Errors.** It never reports a guess. When it can't answer, it says what it couldn't do and why, and exits with a failure status.
        - **Read-only acceptance test.** Every report works with a token that can only read, which shows the CLI never writes.
        - **Where git facts come from.** The draft read them from the default branch on GitHub, since a local checkout may be stale. Finding change folders (below) uses a local `git ls-tree`, since GitHub's recursive tree API truncates. Both concerns hold; the likely answer is a local `git ls-tree` of a freshly fetched default branch.
    - **The hint table is where the remaining fragility lives.** All four findings of the final review were hints or `adp check` conditions, and one rule (reopening) touched three hint rows. Make the spec's scenario table the source of truth for findings and hints, tested in the CLI, rather than keeping §5's table in sync by hand.
    - **GitHub assumptions, tested 2026-11-08** in the private scratch repo `smoyerx/adp-scratch` with `gh` 2.103.3. Scripts were run by hand; nothing is in git.
        - **Timeline cross-references: confirmed.** Editing a PR's description to add `ADP-Ticket: #N`, or to correct it from another issue to `#N`, records a cross-reference on `#N`, timestamped at the edit. The old cross-reference stays on the issue the field used to name, and it reports the PR's current state and body. Only re-parsing each candidate's current field rules it out, so that step is required, not a precaution. Merged PRs report `MERGED`. A plain `ADP-Ticket:` line closes nothing.
        - **`edited` re-runs the check: confirmed.** Each description edit started a new `pull_request` run on the same head SHA, and its result followed the edited body: invalid, then valid, then a duplicate line. A title-only edit also re-runs. `statusCheckRollup` lists every run for the SHA, not de-duplicated and not in time order. The CLI never reads check results, so this matters only to GitHub's merge gate.
        - **A required check gates on its latest run: confirmed** (repo made public; a ruleset requires `adp-check` on the default branch, with no bypass actors). Earlier failed runs on the same SHA don't block once the latest run passes (`CLEAN`). A passing run doesn't let an invalid field through once a later edit fails (`BLOCKED`, and `gh pr merge` is refused by "the base branch policy"). `gh` still offers `--admin`, so the repo admin can probably override the ruleset. That wasn't tested; it's a human choice, as with any required check.
        - **Editing a merged PR's description: confirmed.** It records a cross-reference on the newly named issue, and the PR reports `MERGED` with its edited body. The `edited` event also re-ran `adp check` on the merged PR. So a merged PR with an invalid or missing field can be fixed afterward by editing its description.
        - **Sub-issues and dependencies: supported.**
            - `gh issue create` takes `--parent` and `--blocked-by`. `gh issue edit` takes `--add-sub-issue`, `--parent`, `--add-blocked-by` and their removals. Its JSON fields `subIssues`, `parent` and `blockedBy` come back as `{nodes, totalCount}`.
            - One GraphQL query returns the open `adp:change` issues with each sub-issue's state, `stateReason`, body, labels, `parent` and `blockedBy`, which is enough to batch `list`.
            - Closed sub-issues stay listed under their parent, and `blockedBy` keeps a closed blocker with state `CLOSED`.
            - `subIssuesSummary.completed` read 0 right after a sub-issue was closed. ADP doesn't read the summary, and shouldn't.
        - **`gh` silently re-parents a sub-issue.** The API allows one parent. GraphQL `addSubIssue` fails with "Sub issue may only have one parent", and REST returns 422, unless `replaceParent` is set. But `gh issue edit <parent> --add-sub-issue <n>` moved an issue that already had a parent to the new one without a warning. For the write-side change: `tickets` must use `addSubIssue` with `replaceParent: false`, or check `parent` first, so it can never take a slice ticket from another change.
    - **Scale.** `list` reads every open labeled issue, every change folder, their sub-issues and PR timelines. Design for GraphQL batching and rate limits.
    - **Grammar moved out of `adp.md`:**
        - CommonMark with no extensions, top-level blocks only;
        - setext headings end sections;
        - ids, keys and `none` are case-insensitive;
        - the first colon separates a slice's id from its title;
        - a list item is read from its first paragraph.
    - **Finding PRs** (labels-update.md §3.5):
        - open PRs come from one paged query;
        - merged PRs for a ticket come from the cross-reference events on that issue's timeline, batched in GraphQL;
        - each candidate's current field is then checked.

      GitHub records a timeline cross-reference when the field is added or corrected by *editing* a PR's description (tested 2026-11-08, above), so this works as written.
    - **GitHub contract tests.** ADP needs a test suite that checks, against live GitHub, every GitHub API and `gh` behavior it depends on, so we hear when one changes. ADP is built on documented-but-unpromised behavior: timeline cross-references on edits, stale cross-references that persist, `edited` re-runs, required checks gating on the latest run, sub-issue shapes, and `gh`'s silent re-parenting.
        - **Scope:** every behavior listed under "GitHub assumptions, tested 2026-11-08" above, plus each later one that the CLI or a skill relies on. A new dependency on GitHub gets a contract test when it's added.
        - **Separate from the scenario table.** The scenario table tests ADP's logic against recorded fixtures. The contract tests check that the fixtures still match what GitHub does. Each fixture assumption should trace to a contract test.
        - **When it runs:** on a schedule (weekly is probably enough), before each release, and when the minimum `gh` version changes. A failure alerts the maintainers; it doesn't block developers' PRs.
        - **Where:** a dedicated public scratch repo, which the suite needs for rulesets on GitHub Free. Tests capture the issue and PR numbers they create and never assume them. The suite writes, so its token is separate from the CLI's read-only one and limited to that repo.
        - **Not covered:** GHES versions, unless a test server is available. The stated minimum GHES version is then a claim, not a tested fact.
        - **Prototypes:** the 2026-11-08 test scripts are in `tools/adp/bootstrap-prototypes/github-contract/`, with a README. They're inputs for their procedures and queries, not code to keep. The design's test seams define the real suite, in the same form as the CLI's other tests. Delete the prototypes once the suite covers them.
    - **`adp check`** reuses the CLI's parsers. It needs a GitHub Actions workflow, which §8 installs.
    - **Prerequisites, not feature detection.** The spec states what ADP needs: GitHub.com on any plan, or GHES at or above the version that has sub-issues and dependencies, plus a minimum `gh` version. Everything the CLI reads is available on every plan, private repos included. The CLI never probes the plan or the repo's visibility: reading rulesets itself needs admin rights or a paid plan, and a list of plan features would go stale. Under the existing error rule, it reports a GraphQL "field doesn't exist" or "feature not available" error as an unmet requirement, naming the feature (e.g. "this GitHub host doesn't support sub-issues").
    - **Enforcing `adp check`** as a required check needs a public repo or a plan with rulesets (GitHub Pro, Team or Enterprise for private repos). §8 or the usage guide says so. Without one, the check is advisory. That makes ADP less strict but never makes a skill act wrongly: a merged PR with an invalid field names nothing, so its work looks unfinished until someone corrects the PR's description, which works after merge (tested 2026-11-08, above).
    - **Finding change folders** at any depth: use a local `git ls-tree -r` on the default branch, not GitHub's recursive tree API, which truncates on large repos.
    - **Open PRs naming no ticket.** A finding about an open PR that names no ticket, or names an issue outside ADP, belongs to no change. It appears only in `list` and blocks nothing.
    - **Off-branch PRs.** An open PR that targets another branch but names an ADP ticket belongs to that ticket's change or quickfix. Otherwise a stacked PR's slice could look closeable while its work is still open.
    - **Change-folder lookalikes.** A committed copy of a change folder, such as a test fixture, is now a finding (a change folder whose issue lacks `adp:change`), not a silent kind change. Still, never commit CLI test fixtures as real directories: use txtar archives, or generate them at test time. Put this in `design.md`'s test seams.
    - **`adp check` must re-run when a PR's description is edited** (the `pull_request` `edited` event), or an invalid field can be edited in after it passes. Its workflow lists `types: [opened, edited, synchronize, reopened]`, which was tested 2026-11-08 (above).
    - **Release and backport branches.** An open PR to a release branch that names its ticket is a finding while open, so backports say `none`. Measure in real use.
    - **Which source wins once skills exist** (labels-update.md §7). The rules will also live in `references/`, the SKILL.md files and the CLI spec. Decide before writing the skills; the proposal is that the CLI spec wins for mechanics, `references/` for procedure, and `adp.md` holds the rationale.
- **Notes for writing the skills:**
    - **`spec`'s order of work.** Write the ticket only after the fast-path check, so a quickfix-sized idea never creates a change ticket that then has to be abandoned. `adp.md` implies this (§5 Switching paths: "`spec`'s interview suggests `quickfix` before any change ticket exists"); the SKILL.md states it as phases:
        1. Check the input: the issue's kind, its status, any open PR naming it, and the ticket it replaces.
        2. Interview, starting with the fast-path check; if the work fits, suggest `quickfix` and let the developer decide.
        3. Confirm, then create or adopt the change ticket with its label, and write any `Replaces` line.
        4. Write `spec.md` and any glossary terms.
        5. Open the PR naming the change ticket.

      `spec` isn't overloaded: its judgment work is the interview and the spec, like other SDD tools' specify step; the ticket part is mechanical and has to come first, since the change folder's name needs the ticket number. If adoption rules crowd out the interview in practice, move more of them into the CLI rather than adding a skill.
- **The change-ticket draft** at the end of this file fits the current model. It hasn't been filed yet.

## Decisions not yet recorded in git

- **The `adp` CLI.** ADP's shared logic ships as a standalone `adp` CLI, written in Go on GitHub's `cli/go-gh`, which reuses the `gh` login and host config and gives GraphQL access.
    - Not a `gh` extension, which must live in its own repo named `gh-<name>`.
    - Not bundle-relative scripts: the Agent Skills format can't share executables between skills.
    - Rust was considered.
    - `adp.md` §7 names the CLI; the Go choice and the rejected alternatives belong in an ADR.
- **Location.** Everything ADP lives under `tools/adp/` (skills, references, CLI, docs), so moving repos is one subtree move.
- **Bootstrap process.** The bootstrap change is done by hand, following ADP: change ticket (labeled `adp:change`), then spec, then design, then slice tickets filed by hand.
- **Amending `adp.md` from a spec.** A spec PR may amend `adp.md`, but only to close the spec's own open questions, and the PR description must say so.
- **Candidate ADRs.** Write these with `adp.md`'s ADR template (§4) once there's a ticket number to name them, most likely in the bootstrap change's `design.md`:
    - The normal case is exact, and everything else goes to a human with a hint.
    - Issue kinds come from two labels, checked against change folders and PR fields, so a wrong kind becomes a finding.
    - Change folders never move (the user accepted this reluctantly), and how a change ended lives in the tracker.
    - The CLI is standalone and written in Go (above).
    - ADP reads only its two labels and two `ADP-` lines as metadata. Everything else it writes is for people and is never checked.
    - Blockers come only from `design.md`. Native dependencies are written once for GitHub's views and never read.
    - `abandon` never reverts. Removing merged code is a quickfix's reviewed PR.
    - A finding takes away the status of everything in its change.
    - A standalone decision is a quickfix with an ADR, not its own ticket kind or path.
    - `design.md` is parsed as CommonMark, with slice headings as structure; GitHub `ADP-` lines are parsed line by line and strictly. `adp.md` defines the formats, and the CLI's spec defines the exact grammar.
    - `adp check` is the one mechanism added before real use asked for it, because a merged PR with an invalid field can't be detected afterward.
    - Scopes are paths at any depth, with nearest-wins for glossaries.

## Why two paths (for the usage guide)

Kept for explaining ADP to developers; move it to the ADP usage guide when there is one. ADP has two distinct paths, a change and a quickfix, rather than one lifecycle with steps that can be skipped, as some other SDD processes do. The core of it: a shortened lifecycle has optional steps, while each ADP path has a fixed shape.

1. **Fewer states to get right.** With skippable steps, every skill must handle every mix of present and missing artifacts: a spec but no design, a design with no slices, one slice under a parent ticket. A quickfix has no spec, design or slices, ever. Each kind has one shape and one status table, so the normal case can be exact (Principle 2).
2. **A mistake can't pass as a shortcut.** When steps can be skipped, a deliberately skipped step and a forgotten one look the same. In ADP the kind is declared by a label, so a quickfix with a change folder, or a change with no spec, is a finding rather than a shorter change.
3. **The light path stays light (Principle 10).** A shortened full flow tends to leave leftover ceremony: a stub spec, a one-slice design, a slice ticket under a parent for a one-line fix. That ceremony is what pushes people to skip the process altogether. A quickfix asks only for what small work needs: one ticket, its PRs, `closeout`.
4. **Each merge approves one clear thing.** In a change, merging the spec approves the what, and merging the design approves the how (Principle 5). If steps can be skipped, it's no longer clear what a merge approved. In a quickfix, PR review is the only approval, and the review guide says what it confirms: one ticket's worth, and no ADR-worthy decision, or only that one decision.
5. **The path is chosen once, and switching is explicit.** The choice comes at defined points: `spec`'s interview, `quickfix`'s eligibility check and PR review. Switching means abandoning the old ticket and starting a new one. No ticket is converted, so no skill handles an issue that started as another kind, and the record shows the work was resized.
6. **Each skill does one job.** `spec`, `design` and `tickets` have no light mode. The skills both paths share (`implement`, `closeout`, `abandon`, `adr`) branch on a declared kind, not on which steps happened to run.
7. **The repository stays clean.** `changes/` holds only work that earned a spec and a design. Small fixes leave no folders behind. A decision with no code still gets a full ADR through `quickfix --adr`, without pretending to be a change.
8. **You can see where the line is drawn.** Because kinds are explicit, you can count quickfixes against changes, and switches from one path to the other, and tell whether the boundary is in the right place.

**What it costs:**
- Someone has to judge the size up front, and fixing a wrong call means abandoning and restarting rather than adding a step. That friction is deliberate.
- Quickfix eligibility is enforced only by people, through the interview and PR review, so some full-size work will slip through as quickfixes (on the measure-in-real-use list).
- There are two shapes to learn, rather than one flow with a dial for how much of it to run.

**Naming.** Each path step is named for what it produces: the fast path's single step takes the path's name (`quickfix`), and the full path's steps are named for their artifacts (`spec`, `design`, `tickets`). `spec` was kept over `change` or `change-spec` (2026-10-03): "change" is already a core noun (change, change ticket, change folder) and a common verb, and "spec" is the term developers already use. §3 states which skill starts each path.

## Next steps

1. **Done:** full correctness and consistency review of `adp.md`, committed as `af25d9a`. It fixed:
    - lost-label shapes, which now need attention instead of counting as outside ADP (§5 Issue kinds);
    - `adp check` limited to change folders' `design.md`;
    - `quickfix --adr` accepting its own unnamed quickfix ticket on retry;
    - `abandon` stopping on open PRs whatever their base, and listing a quickfix's ADRs;
    - bulk recovery labeling the tickets of open spec PRs as changes (§8);
    - the `Replaces` line going in a comment on an adopted ticket;
    - reopening a change ticket closed by mistake (§5 Status, the one exception to "a closed ticket stays closed");
    - two new hint rows, and smaller hint fixes.

   Wording-only items were deliberately left: the fast-path diagram's "not Blocked?", "roughly filing order" for ADR listings, "which skill ended the change" in a closed change's close reason, the "(Needs tickets, below)" pointer, `implement`'s "status other than Blocked" for issues outside ADP, §8 restating "no skill re-adds a label", and `list`'s reading of sub-issues of Specifying and Designing changes (CLI spec).
2. **Done (`97a60f3`, 2026-10-03):** the final pass found four bar-meeting findings, all applied: `adp check` fails on duplicate `ADP-Ticket:` lines; closed-ticket hints mention the reopen exception; `abandon`'s outside-ADP row points to Issue kinds instead of restating it; the unknown-slice hint says re-link before running `tickets`. Smaller hint and wording fixes were also applied. The original instructions for this step follow.

   **A final correctness and consistency pass over `adp.md`, before implementation starts.** The user runs it in a fresh context, using the method below over the whole document.
    - Give `af25d9a`'s changes extra attention: they're the newest rules and haven't been reviewed since. In particular, the three shapes that need attention in §5 Issue kinds, against every skill that takes an issue outside ADP (`spec`, `quickfix`, `implement`, `abandon`'s hint), and the reopen exception, against everything that decides from a closed change ticket.
    - Report the findings, ranked, with a recommendation for each. Don't edit until the user has reviewed them. For anything that meets the bar, fix it with an impact list per finding.
    - This is the last `adp.md` pass. Anything below the bar goes to the CLI spec or the "measure in real use" notes, not into `adp.md`.
3. **Then write the spec; no further `adp.md` passes after step 2.** Suggested order:
    1. File the change ticket from the draft below, labeled `adp:change`.
    2. Rewrite `spec.md` from the current `adp.md`, in `tools/adp/docs/changes/<N>-adp-cli-read-only-status-queries/`. The spec must define the exact grammar that was moved out of `adp.md`, and cover the CLI-spec notes above.
    3. Make a **scenario table** part of the spec: a starting state, then the skill run or query, then the expected status, finding or action. It's the regression suite for later changes to `adp.md`, and the CLI's test fixtures.
    4. Create `tools/adp/docs/glossary.md` in the same commit. Terms that need one definition each: scope, change, change ticket, slice ticket, quickfix ticket, outside ADP, ADP label, normal state, needs attention, finding, finished (slice), dropped, Specifying, ADR tests, `<docs>`, and metadata line.
4. **Then `design.md`:** the ADRs above, test seams, and slices. A candidate walking skeleton: `adp list` with no arguments against a throwaway GitHub repo. It would:
    - find change tickets by label and check them against the change folders on the default branch;
    - list their slice tickets with their normal statuses;
    - list open quickfix tickets and the issues that open PRs name.

   The GitHub behavior it relies on was tested on 2026-11-08 (CLI-spec notes, above).

## Review method

The review has two halves. Run both over the whole document.

**Correctness.** The question is not "what's missing or unclear?" but "**what state makes a skill do the wrong thing, or get stuck with no way forward?**" Under Principle 2, edge cases fall to "needs attention". So a state that is merely unusual isn't a finding, if the default catches it and the hint leads somewhere.

1. **Attack each skill's normal case (§7).** For each skill, build states that pass its normal case and then lead it to:
    - close or create the wrong thing, or write the wrong label;
    - skip a human confirmation;
    - loop.

   Also build states that fail its normal case and where no hint leads to a fix.
2. **Attack the status tables (§5 Status).** Look for one set of facts that gives two statuses, or a status that contradicts what a skill then does. The facts are what ADP reads:
    - the two labels;
    - the §4 slice format;
    - the `ADP-Ticket:` and `ADP-Slice:` lines;
    - change folders at any depth;
    - sub-issue links;
    - PR state and close state.

   Grammar precision isn't a finding.
3. **Attack the edges between rules.** Look where two rules meet:
    - a label against the change folder or PR field it should agree with, including a label lost or added by hand;
    - Specifying against every skill that decides from a change's status;
    - findings that take away a whole change's status, against each skill that decides from status;
    - nested scopes against change folders and ADR paths;
    - `abandon`, which decides from kinds, against everything that decides from status.
4. **Walk the lifecycles.** For edge cases, check only that the default catches them and does no harm.
    - the full path, including a spec PR closed without merging;
    - a quickfix with code;
    - `quickfix --adr`;
    - `implement` taking an issue outside ADP;
    - `abandon` of a change, a slice and a quickfix, including a quickfix whose ADR merged;
    - a design amendment that adds a slice, drops one and changes a `Blocked by:`;
    - a change in a nested scope;
    - bulk label recovery (§8);
    - a change ticket that loses `adp:change` after its spec merges, with skills given its slice tickets and the change ticket itself;
    - a change ticket closed by mistake while its slices are open, then reopened.

**Consistency.**

5. **Leftovers from the labels update.** Look for any sentence that still assumes:
    - kinds worked out from use;
    - the accepted gaps;
    - reverts, or keep-or-revert;
    - native blockers;
    - `ensure-ticket`, or the `Task` type;
    - per-ticket `closeout` confirmations;
    - Problem copied from a replaced ticket;
    - ADR acceptance order.

   Lines whose wording didn't change but whose meaning did count too.
6. **Check that pointers resolve.** Check that every pointer (a `§`, or a section name such as "Switching paths, below") reaches a place that actually says what the pointing text relies on.
7. **One rule, one place.** Check that no rule is restated, especially "who writes labels", the Specifying status, and `adp check`'s failure conditions. Where two places say the same thing, check that they agree, and recommend which one keeps it.
8. **The diagrams (§6)** match §5 and §7, since they were edited for `abandon` and `closeout`.

**Stopping rule:**
- Act only on findings that make a skill take a wrong action or get stuck, and on true contradictions, which includes a broken pointer and a stale leftover that contradicts a rule.
- Rank by consequence, and keep wording issues in a separate, clearly marked list.
- If a finding seems to need a new rule, first check whether "needs attention" already covers it.
- If findings that meet the bar suggest the model itself is wrong rather than a rule, say so plainly instead of patching.

Known and intended, so don't report them:
- A change ticket with no spec PR yet, and a quickfix that no PR names yet, can't be recovered by the §8 bulk procedure. Whoever is working on the issue re-adds its label.
- A slice ticket detached from its change ticket to wait for its slice is reported by any skill given it until it's re-linked.
- An open PR to a release or backport branch that names its ticket is a finding while open, so backports say `none`. This is to be measured in real use.

---

## Change ticket draft

Title: adp CLI: read-only status queries

Label: `adp:change`

## Problem

ADP's tracker skills (`list`, `closeout`, `abandon`, `tickets`, `implement`, `spec`, `adr`) all need the same mechanical facts: what kind of ADP issue a number is, which PRs name a ticket, what slices a `design.md` defines, what normal state a ticket or change is in, and what needs attention. The spec (tools/adp/docs/adp.md, §7 Packaging) puts that logic in the `adp` CLI, as tested code, so no agent re-derives it from prose on each run. None of that code exists yet, so none of the tracker skills can be built.

## Proposed outcome

One installable command-line tool, `adp`, that every ADP skill and any developer can call to answer ADP's read-only questions:

- an issue's kind;
- a ticket's PRs;
- a design's slices, with any format problems;
- a ticket's or change's status;
- an overview of all open work, with everything that needs attention;
- every ADR, with its scope, status and `superseded_by`;
- `adp check`, the CI check of a PR's `ADP-Ticket:` field and any `design.md` it changes.

It is the single place ADP status is worked out (§5 Status, §5 Needs attention).

It comes with a GitHub contract test suite, run on a schedule, that alerts when a GitHub or `gh` behavior the tool relies on changes.

This change covers read-only queries only. Creating, labeling and closing issues, and the confirmations `closeout` and `abandon` ask for, are later changes built on it.

## Affected users and systems

- ADP skills, which call the tool and read its machine-readable output.
- Developers, who can run it directly to see where work stands.
- CI, which runs `adp check` on every PR.
- GitHub Issues and PRs, and the repository's default branch, which it reads but never writes.
- A dedicated scratch repository, the only place the contract tests write to.

## Constraints

- Uses the developer's existing `gh` login and host; no separate credentials.
- Does not depend on the name or location of the repository it's developed in. ADP will move from this experimental repo to the team monorepo or a tools repo.
- Read-only: never writes to GitHub, and never changes the working tree, index or local branches.
- Works on GitHub.com on any plan, private repositories included, and on GitHub Enterprise Server versions that have sub-issues and dependencies. A missing feature is reported as an unmet requirement; the tool doesn't probe for features.
- Released and versioned together with the ADP skill bundle.
- Runs on Linux and macOS. Windows is not required.

## Open questions

None.
