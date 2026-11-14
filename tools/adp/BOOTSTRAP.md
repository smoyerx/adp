# ADP bootstrap notes

*Temporary.* State, decisions and notes for ADP's bootstrap that don't yet have a home in git. Delete each section once its content does (the bootstrap change's `spec.md` and `design.md`, its ADRs, the skills, the usage guide), and delete this file when it's empty.

## State

- **Progress** (2026-11-13):
    - The change ticket is smoyerx/adp#1, "adp CLI: read-only status queries", labeled `adp:change`. The labels `adp:change` and `adp:quickfix` were created with it.
    - Its spec, `tools/adp/docs/changes/1-adp-cli-read-only-status-queries/spec.md`, and the `tools/adp` glossary, `tools/adp/docs/glossary.md`, merged in PR #2 (`20a0607`). adp.md wasn't amended.
    - Its design, `design.md` in the same folder, nine ADRs in `tools/adp/docs/adr/`, and three glossary terms merged in PR #6 (`d4f5116`). adp.md and `spec.md` weren't amended.
    - A design amendment, PR #7 (`f105eaf`), gave S1–S9 descriptive titles, since a slice's title becomes its ticket's title, and added the "Titles that stand alone" rule to adp.md §7 Slicing (Decisions not yet recorded in git).
    - The slice tickets were filed by hand, as `tickets` would: #8–#16 for S1–S9, sub-issues of #1, unlabeled, with native blocked-by edges mirroring `Blocked by:`. The tracker is the record of their status; this file doesn't repeat it.
    - All nine slices were implemented, one session each, and closed by hand as `closeout` would. #1 was closed as *completed* on 2026-11-10, after its acceptance criteria were confirmed. The bootstrap change is done.
    - Change A's ticket is #32, "ADP skill bundle and ticket-handling skills", labeled `adp:change`. Its spec, `tools/adp/docs/changes/32-adp-skill-bundle-and-ticket-handling-skills/spec.md`, five glossary terms and the adp.md amendments #32 listed (§5 Closing keywords, §7 Packaging, §9) merged in PR #33 (`09416f8`) on 2026-11-10. The spec extends #1's spec and governs where they differ.
    - #32's design, `design.md` in the same folder, three ADRs (`32-writes-in-the-cli`, `32-apply-re-plans-named-writes`, `32-copy-references-into-each-skill`) and four glossary terms merged in PR #34 (`d564c05`) on 2026-11-10. adp.md and `spec.md` weren't amended.
    - A design amendment, PR #42 (`f50e213`, 2026-11-11), split the JSON reference into `references/adp-json/`, a shared `common.yaml` and one file per command, so a skill reads only what it needs, and amended spec §2.1 to match. S1 splits the existing file. Slice titles didn't change, so #35–#41 weren't edited.
    - The slice tickets were filed by hand, as `tickets` would: #35–#41 for S1–S7, sub-issues of #32, unlabeled, with native blocked-by edges mirroring `Blocked by:`. `gh issue create --parent` was used, which is safe for a new issue since it has no parent to lose.
    - S1 (#35) was built by hand, as `implement` would, and merged in PR #43 (`e02131a`). #35 was closed by hand as *completed* on 2026-11-11, as `closeout` would, after S1's acceptance was confirmed: Claude Code loaded `adp-list` from `.claude/skills/`, and it reported #32. For dogfooding, `go install ./cmd/adp` puts `adp` in `$(go env GOPATH)/bin`, which must be on PATH, or the skills stop at their version check.
    - S2 (#36) was built by hand, as `implement` would, and merged in PR #44 (`7497a05`). The new contract tests (`-run Writer`) passed by hand against smoyerx/adp-scratch, and #36 was closed by hand as *completed* on 2026-11-11, as `closeout` would. PR #44 records how S2 settled what the design left in outline. One of these is for S4: the JSON reference's `warning` shape and each command's `warnings` field arrive with `adp implement`, the first command that gives a warning, since the reference tests reject a shape that nothing uses. The `warnings` catalogue is already in `common.yaml`.
    - S3 (#37) was built by hand, as `implement` would, and merged in PR #45 (`4c6eefe`), the first PR opened by `adp pr`. The new contract tests (`-run 'Writer|ClosingPhrases'`) passed by hand against smoyerx/adp-scratch, so a phrase in a squash-merged PR's title does close its issue. Criterion 6 was shown on test PR #46, closed unmerged: `adp-check` passed, failed once `Fixes #44` was added to the description, and passed once it was reworded. #37 was closed by hand as *completed* on 2026-11-11, as `closeout` would. PR #45 records how S3 settled what the design left in outline, including the `refusals` catalogue in `common.yaml`. `adp check` on every earlier PR here passes except #22, the one whose prose auto-closed a ticket.
    - S4 (#38) was built by hand, as `implement` would, and merged in PR #47 (`96c7aab`). This is the last slice built by hand: later slices are built with `adp-implement`. The new contract tests (`-run 'Writer|FitsNodeLimit'`) passed by hand against smoyerx/adp-scratch, after README step 6 added a second assignable user. #38 was closed by hand as *completed* on 2026-11-11, as `closeout` would. PR #47 records how S4 settled what the design left open, including the write plan's `change` field and the `warning` shape.
    - S5 (#39) was the first slice built with `adp-implement`, and merged in PR #49 (`ac0ebcf`). A design amendment went first, PR #48 (`5c17bfc`): `closeout` finds a numbered `## 4. Acceptance criteria` heading, and a spec with no such section gives no criteria text rather than the whole `spec.md`. While S5 was being built, #48 also corrected CL1, CL8 and W3, which had assumed a slice Blocked by an open, Ready to close slice could close in the same run: Blocked comes first (adp.md §5 Status), so `closeout` closes one link of a chain per run. The new contract tests (`-run Writer`) passed by hand against smoyerx/adp-scratch. #39 was the first ticket closed with `adp-closeout`, as *completed*, on 2026-11-11. PR #49 records how S5 settled what the design left open, including the closing comment as its own `comment` write after the change ticket's close.
    - S6 (#40) was built with `adp-implement` and merged in PR #50 (`ef32e73`). The contract tests (`-run Writer`) and the by-hand real use in smoyerx/adp-scratch passed: one `adp-abandon` session abandoned a slice ticket while its change continued, then the whole change. #40 was closed with `adp-closeout`, as *completed*, on 2026-11-11. PR #50 records how S6 settled what the spec left open, including stops, merged PRs and ADRs as evidence fields of their own. Every slice of #32 has ended with a long acceptance run by hand, which doesn't scale and can't be repeated reliably. By ADP's first release, every test must be automated. #51, a plain issue left undefined on purpose, is for devising that testing strategy.
    - S7 (#41) was built with `adp-implement` and merged in PR #52 (`a31156a`). W1, W2 and W5 went into the existing live tests, which run in CI with the workflow's read-only token, rather than into the contract suite, which stays GitHub-behavior-only (#51). W2's refused apply ran in CI on PR #52. The full contract suite passed by hand, and so did a script that wasn't committed, which ran the successful apply runs and `adp pr` in a fresh clone of smoyerx/adp-scratch for W5. Every skill row (SK12–SK36) and the JSON reference were reviewed, with no changes needed. #5 was the real use: adopted with `adp-quickfix`, built with `adp-implement` (PR #53, `965eab0`), and closed with `adp-closeout` as *completed*. #41 and then #32 were closed with `adp-closeout` as *completed* on 2026-11-12, after #32's acceptance criteria were confirmed, with the closing comment posted. Change A is done.
    - Whether ADP's skills should set `disable-model-invocation` was recorded on #3 as a decision for that change (2026-11-11).
    - Change B's ticket is #54, "ADP skills for specs, designs, ADRs and tickets", labeled `adp:change`, created by hand after the fast-path check, as `spec` would. Its spec, `tools/adp/docs/changes/54-adp-skills-for-specs-designs-adrs-and-tickets/spec.md`, merged in PR #55 (`825c276`) on 2026-11-12. It extends #32's spec and governs where they differ. The PR amended adp.md for two of the spec's own open questions: §7 Packaging's command list adds `adp spec` and `adp tickets` and says every skill but `list` has a skill command; and `spec` no longer takes a closed ticket it replaces, so the `Replaces` line is gone from §7 and §5. The glossary gained *Amendment* and *Skill command*, and *Write command* was narrowed. #54's body was edited by hand once, to the scope-free pointer spec §2.4 gives. The spec records which of the notes below it settled; those notes were removed.
    - #54's design, `design.md` in the same folder, and one ADR (`54-share-procedures-through-references`) merged in PR #56 (`7591f8f`) on 2026-11-12, written by hand as #32's was. It has four slices: S1 (`adp adr`, `adp-adr` and `adp-quickfix --adr`) and S4 (`adp tickets`) are blocked by nothing, and S2 (`adp spec`) and S3 (`adp design`) by S1. There's no final acceptance slice: Claude Code loading all nine skills, and the reviewer's check of the whole JSON reference, are confirmed with #54's acceptance criteria at `closeout`. The PR amended spec §2.8 and added row T18, so a slice ticket's design link uses the anchor from GitHub's render, matched by heading position, and falls back to a plain link naming the slice when the render can't be fetched or matched. It also adds `golang.org/x/text` as a direct dependency. adp.md wasn't amended, and no glossary terms were added. The design settled the note on slice anchors, which was removed.
    - The slice tickets were filed by hand, as `tickets` would: #57 for S1, #58 for S4, #59 for S2 and #60 for S3, created in that order on 2026-11-13 as sub-issues of #54 (`gh issue create --parent 54`), unlabeled, with native blocked-by edges on #57 for #59 and #60 (`--blocked-by`). Each design link's anchor came from GitHub's render of `design.md` at `f6ef725`, whose 23 heading permalinks matched the design's 23 headings by position, so no plain-link fallback was needed. Titles keep the headings' backticks, as #35–#41 did.
    - S1 (#57) was built with `adp-implement` and merged in PR #61 (`ed535ff`) on 2026-11-13. It added:
        - `adp adr`;
        - the shared `references/interviewing.md` and `references/adr.md`;
        - the `adp-adr` skill;
        - `adp-quickfix --adr`.

      Its acceptance was confirmed when #57 was closed:
        - AD1–AD11 run as scenario rows, with W9.
        - W7 and W8 are in the live tests, which passed in CI on PR #61 with the read-only token.
        - B6 passes with `adp-adr`, and Claude Code loaded it.
        - The skill rows SK27, SK28, SK29 with `--adr`, SK44, SK45, SK47 and SK48 were reviewed.

      The contract suite didn't change, since S1 makes no GitHub writes. The glossary note under Notes for writing the skills was applied, which added an **ADR** entry. PR #61 records how S1 settled what the design left open, including two points later slices may follow:
        - `adrs` and `folder` are null when `adp adr` doesn't take its input.
        - The reference test now counts a shaped array item as seen once that shape's items are produced anywhere.

      #57 was closed with `adp-closeout` as *completed* on 2026-11-13, which unblocked S2 (#59) and S3 (#60).
    - S2 (#59) was built with `adp-implement` and merged in PR #62 (`3eb4d14`) on 2026-11-13. It added:
        - issue titles in the facts;
        - `grammar.Slug`, with `golang.org/x/text` as a direct dependency;
        - `adp spec`, with its scope check, folder evidence, the pointer and both applies;
        - the `adp-spec` skill;
        - `adp-quickfix` suggesting `adp-spec` for the full flow, and `adp-abandon` starting it with no issue.

      Its acceptance was confirmed when #59 was closed:
        - SP1–SP18 and SL1–SL7 run as scenario and table rows, with W9.
        - W7 and W8 are in the live tests, which passed in CI on PR #62 with the read-only token, and on Linux and macOS.
        - B6 passes with `adp-spec`, and Claude Code loaded it.
        - The skill rows SK1–SK4, SK37–SK40 and SK41 for `adp-spec` were reviewed. Under #54's spec §2.4, SK4's `#10` Designing gets `spec-merged`.

      The contract suite didn't change, since S2 makes no new kind of GitHub write. S4 hadn't merged, so S2 kept the writer's `CreateIssue` as it was; S4 moves its one call site in `plan.Apply`. The glossary note added a **Slug** entry. PR #62 records how S2 settled what the design left open, including that `adp spec`'s evidence (`title`, `body`, `slug`, `docs` and `folder`) is null when it doesn't take its input, as S1's is.

      #59 was closed with `adp-closeout` as *completed* on 2026-11-13.
    - S3 (#60) was built with `adp-implement` and merged in PR #63 (`580a569`) on 2026-11-13. It added:
        - `adp design`, which never writes;
        - `references/slicing.md`;
        - the `adp-design` skill, which records each ADR through `adr.md` in the design branch and runs `adp check` on its PR.

      Its acceptance was confirmed when #60 was closed:
        - DS1–DS9 run as scenario rows, with W9.
        - W7 and W8 are in the live tests, which passed in CI on PR #63 with the read-only token, and on Linux and macOS (`gh pr checks 63`).
        - B6 passes with `adp-design`, and Claude Code loaded it.
        - The skill rows SK6, SK7, SK41 for `adp-design`, SK42 and SK43 were reviewed.

      The contract suite didn't change, since S3 makes no GitHub writes. The glossary note added a **Designing** entry. PR #63 records how S3 settled what the design left open:
        - `adp design`'s evidence (`folder` and `spec`) is null when it doesn't take its input, as S1's and S2's is.
        - Unlike `spec-merged`, `design-merged` isn't given alongside a finding (DS8).

      #60 was closed with `adp-closeout` as *completed* on 2026-11-13.
    - S4 (#58) was built with `adp-implement` and merged in PR #64 (`29210b9`) on 2026-11-13. It added:
        - the writer's `NewIssue`, which creates a slice ticket as a sub-issue in one request, and `AddBlockedBy`; `plan.Apply`'s one create call site, shared by `adp quickfix` and `adp spec`, moved to it;
        - `plan.Apply` keeping the order it's given, with the older commands calling `plan.Order`;
        - each slice's heading position, and GitHub's render of `design.md` through the CLI's one REST request;
        - `adp tickets`, with its order, partial failures (`by_hand`) and plain-link fallback;
        - the `adp-tickets` skill, and a **Blocked-by dependency** glossary entry, from the glossary note.

      Its acceptance was confirmed when #58 was closed:
        - T1–T18 run as scenario rows, with W9; #32's rows still pass with the new `CreateIssue`.
        - W7 and W8 are in the live tests, which passed in CI on PR #64 with the read-only token, and on Linux and macOS (`gh pr checks 64`). No change here needs tickets, so the live run doesn't reach the render request; the contract test does.
        - B6 passes with all nine skills.
        - The full contract suite, with S4's three new tests (a sub-issue in one request, a blocked-by dependency on both issues, and the render's heading anchors), passed by hand against smoyerx/adp-scratch in 505 seconds.
        - The skill rows SK8–SK11 and SK46 were reviewed.

      PR #64 records how S4 settled what the design left open, following S1–S3's choices:
        - closed comes before the kind hints;
        - `existing` and `dropped` are null when the input isn't taken;
        - ticket titles are a slice's plain-text title, with markup removed, unlike the backticks #35–#41 and #57–#60 kept;
        - creation ties go by numeric slice id;
        - `by_hand` is on every `write-failed` entry.

      #58 was closed with `adp-closeout` as *completed* on 2026-11-13.
    - **#54 was closed** with `adp-closeout` as *completed* on 2026-11-13, in the same run as #58, with its closing comment. Its acceptance criteria were confirmed:
        - Claude Code loaded all nine skills from `.claude/skills/` once the bundle was rebuilt at `29210b9`.
        - The developer did criterion 3's reviewer check: a skill could be written from `references/adp-json/` and the glossary alone.
        - Criteria 1, 2 and 4–6 came from each slice's PR and CI (`gh pr checks` on #61–#64) and the full contract run.
- **`adp.md` is final for the bootstrap,** apart from amendments a spec or design PR makes as Decisions not yet recorded in git allows, as #33 did. Its last large change was `d0037d5` **Move issue kinds to labels and simplify ADP**, which applied the labels spec, `tools/adp/docs/changes/labels-update.md`, removed in PR #6 and kept in git at `6eb3e39`. The reasons behind the current model are now in the ADRs in `tools/adp/docs/adr/`. The review fixes are `af25d9a` and `97a60f3`. A spec or design PR may amend adp.md only as Decisions not yet recorded in git says.
- **Structure.** Each rule lives in one place, and other sections point to it: §5 holds the ticket, PR, status, closing and abandoning rules; §4 the formats, naming and scope; §7 each skill's inputs and normal case. §6's diagrams are illustrations: where they differ, §5 and §7 govern. The CLI's spec holds the exact grammar, the finding catalogue and how PRs are found.
- **History, briefly.** Three gap analyses of the original model each found about 15 gaps, so `838a16f` rebuilt it around an exact normal case, with everything else going to a human with a hint (Principle 2). Gap passes over the rebuild didn't bring the count down, so `9875597` simplified the model instead, and `ed33277` put each rule in one place. The labels update then gave each kind a second signal and removed machinery that cost more than it was worth. The review method used for adp.md's last two passes is in this file's history at `bd0e235`.
- **Working practices** (auto-memory `adp-impact-list-before-edits` and `adp-review-stopping-rule`):
    - Before any `adp.md` edit, list every place the rule is stated or relied on, and what each becomes.
    - A review acts only on findings that make a skill take a wrong action or get stuck, and on true contradictions. Wording nits are noted or dropped.
- **ADP never reads PR file paths to work out kinds or status.** Labels removed the last reason to. Two places do read them, outside status: `adp check` (a PR's changed `design.md`) and §8's bulk recovery step 2 (open PRs that add a change folder), which a human runs.
- **Measure these in real use** (from the labels spec's §7, at `6eb3e39`):
    - tickets closed by hand, or auto-closed by a closing keyword, such as a `Fixes #N` in a squash commit or "can close #10" in a PR description (#22), which still count as finished;
    - skipped quickfix `closeout` runs;
    - how long blocked slices wait for a `closeout` run on their blocker;
    - how often a change has no status because one finding took it away, such as a bad PR field or a stacked PR to another branch. If that's common, the rule's blast radius is too big;
    - open PRs to release or backport branches that name their ticket, which are findings while open, so backports say `none`;
    - drift in the checks only people enforce: quickfix eligibility, one agent session per slice, acceptance-criteria confirmation, and `ADP-Ticket: none` used to avoid tracking;
    - lost or wrong labels. Labels made this failure loud, not rare;
    - amendment PRs that name the wrong ticket, or skip the interview, the ADR tests or the glossary, which would argue for an amend mode (#54's spec §2.12);
    - work moved from an abandoned ticket to a change that people lose track of, since nothing links them (#54's spec §2.13).
- **Notes for writing the skills:**
    - **Check the glossary covers the JSON reference's vocabulary** while writing the first skill (2026-11-10). Skills read `adp-json/common.yaml` and their commands' files, and consult the glossary for terms in them (#32's spec §2.1). The status values other than Specifying, "slice" and "blocker" have no entries of their own, though the Status entry may cover them; add any term that turns out to be read two ways.

## Decisions not yet recorded in git

- **Bootstrap process.** The bootstrap change is done by hand, following ADP: change ticket (labeled `adp:change`), then spec, then design, then slice tickets filed by hand.
- **Amending `adp.md` from a spec or design.** A spec PR may amend `adp.md`, but only to close the spec's own open questions, and the PR description must say so. A design PR may amend it only for a rule the design work itself showed was missing, as PR #7 did with "Titles that stand alone" (2026-11-09), and its description must say so too.
- **ADP says nothing about GitHub's auto-close setting** (2026-11-10). `adp check` covers every PR with an `ADP-Ticket:` line whatever the repository's auto-close setting, and some admins keep auto-close for work outside ADP.
- **The plan after #1** (2026-11-10):

    | Change | Scope | Depends on |
    |---|---|---|
    | A (#32) | The bundle (source layout, build, `references/`), plus `list`, `quickfix`, `implement`, `closeout` and `abandon`, with their CLI writes | — |
    | B | `spec`, `design`, `adr` and `tickets`, with their CLI writes and the interviewing and slicing references | A |
    | C (#3) | Releasing and installing the bundle, including team monorepos with mixed harnesses | A, and ADP's home repository |
    | Quickfixes | #5, #4, and the §8 setup checklist and review guide (the PR template is in A) | A |

    A comes first so that real use starts early: once it lands, quickfixes run through ADP's own skills, and B's slices can be built with `implement` and closed with `closeout`. B's change ticket, spec and design are still written by hand, since `spec` and `design` arrive in B.

    **The sequence:**

    1. **A (#32).** Its acceptance runs #5 through `adp-quickfix`, `adp-implement` and `adp-closeout`, so #5 is done as part of A, not after it.
    2. **B, next after A.** Its change ticket, spec and design are written by hand; its slices are built with `adp-implement` and closed with `adp-closeout`.
    3. **The quickfixes, any time after A, alongside B:** the setup checklist and the review guide, each through `adp-quickfix`.
    4. **C (#3), once ADP's home repository is settled.** It can run alongside B, since nothing in B depends on installation, or after it. Its spec adopts #3 through `spec` if B has landed, or by hand if not.
    5. **#4 (scheduled contract-suite runs), before ADP's first release,** which C's release process makes. It's a quickfix, separate from C, as #3's comment says.
    6. **ADP v1** is done once A, B and C, the quickfixes and #4 have landed. Then come the deferred items: trimming adp.md (auto-memory `adp-md-future-role`) and the skill for defining changes (below).
- **After ADP v1, consider a skill for defining changes** (2026-11-10). Working out changes A–C from adp.md by hand suggested a skill above `spec` that breaks a larger goal into changes. Not proposed yet: wait for real use (Principle 1).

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

1. **Done:** the slices of #1, S1–S9 (PRs #17–#31), and `closeout` on #1, closed as *completed* on 2026-11-10. Before them: two review passes over `adp.md` (`af25d9a`, `97a60f3`), the GitHub behavior tests (2026-11-08), the change ticket (#1), the spec and glossary (PR #2, merged 2026-11-08), the design, ADRs and glossary terms (PR #6, merged 2026-11-09), the slice-title amendment (PR #7, merged 2026-11-09), and the slice tickets #8–#16 (filed 2026-11-09). Notes on #6: the ADRs record the model's main decisions, named for #1 since they were recorded during the bootstrap change; two candidates were dropped (`adp check` as the one early mechanism, which is easy to reverse and explained in adp.md §7 Packaging; and scopes at any depth, which adp.md §4 states and which isn't surprising), and two were merged (kinds from labels, and reading only two labels and two `ADP-` lines).
2. **Done:** change A's spec, by hand (PR #33, merged 2026-11-10).
3. **Done:** change A's design, by hand (PR #34, merged 2026-11-10), and its slice tickets #35–#41, filed by hand.
4. **Done:** #32's slices, S1–S7 (#35–#41, PRs #43–#52), one session each: S1–S4 built by hand, as `implement` would, and S5–S7 with `adp-implement`. `closeout` on #32, with `adp-closeout`, closed it as *completed* on 2026-11-12.
5. **Done: change B (#54):** `spec`, `design`, `adr` and `tickets`, with their skill commands and the interviewing, slicing and ADR references (The plan after #1).
    - Its change ticket, spec (PR #55) and design (PR #56) were written by hand, merged 2026-11-12, and its slice tickets #57–#60 were filed by hand on 2026-11-13.
    - S1 (#57, PR #61, `ed535ff`), S2 (#59, PR #62, `3eb4d14`), S3 (#60, PR #63, `580a569`) and S4 (#58, PR #64, `29210b9`) were each built with `adp-implement` and closed with `adp-closeout`.
    - `closeout` on #54, with `adp-closeout`, closed it as *completed* on 2026-11-13.
    - Every ADP skill now exists.
6. **Next:** the quickfixes, the §8 setup checklist and the review guide, each through `adp-quickfix` (The plan after #1, step 3). Then C (#3), started with `adp-spec` adopting #3 once ADP's home repository is settled, and #4 before ADP's first release. C is the first change taken through the whole lifecycle with ADP's own skills, so its spec, design and slice tickets are the first real use of `adp-spec`, `adp-design`, `adp-adr` and `adp-tickets`.
