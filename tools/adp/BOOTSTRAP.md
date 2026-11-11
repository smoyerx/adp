# ADP bootstrap notes

*Temporary.* State, decisions and notes for ADP's bootstrap that don't yet have a home in git. Delete each section once its content does (the bootstrap change's `spec.md` and `design.md`, its ADRs, the skills, the usage guide), and delete this file when it's empty.

## State

- **Progress** (2026-11-11):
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
    - Whether ADP's skills should set `disable-model-invocation` was recorded on #3 as a decision for that change (2026-11-11).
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
    - lost or wrong labels. Labels made this failure loud, not rare.
- **Notes for change B's writes** (creating slice tickets and sub-issue links):
    - **`gh` silently re-parents a sub-issue.** `gh issue edit <parent> --add-sub-issue <n>` moves an issue that already has a parent without a warning, though the API allows one parent and GraphQL `addSubIssue` fails unless `replaceParent` is set. `tickets` must use `addSubIssue` with `replaceParent: false`, or check `parent` first, so it can never take a slice ticket from another change. The contract suite covers this (spec §2.11).
- **Notes for writing the skills:**
    - **`spec`'s order of work.** Write the ticket only after the fast-path check, so a quickfix-sized idea never creates a change ticket that then has to be abandoned. `adp.md` implies this (§5 Switching paths: "`spec`'s interview suggests `quickfix` before any change ticket exists"); the SKILL.md states it as phases:
        1. Check the input: the issue's kind, its status, any open PR naming it, and the ticket it replaces.
        2. Interview, starting with the fast-path check; if the work fits, suggest `quickfix` and let the developer decide.
        3. Confirm, then create or adopt the change ticket with its label, and write any `Replaces` line.
        4. Write `spec.md` and any glossary terms.
        5. Open the PR naming the change ticket.

      `spec` isn't overloaded: its judgment work is the interview and the spec, like other SDD tools' specify step; the ticket part is mechanical and has to come first, since the change folder's name needs the ticket number. If adoption rules crowd out the interview in practice, move more of them into the CLI rather than adding a skill.
    - **How `adr` drafts an ADR** (2026-11-09, from the review of change #1's ADRs, which set the style for later ones). Write these into `adr`'s instructions or `references/`:
        - **Context holds only the forces** that made a decision necessary. Each rejected design is described once, in full, in its Alternatives entry, never in Context with a pointer back to it.
        - **Earlier drafts are alternatives, not versions.** An idea from an earlier draft of a design is "a design considered while … was written", never "ADP's earlier X" or "the original model".
        - **Self-contained for the decision and its reasons.** An ADR is frozen once accepted, while adp.md will be trimmed and renumbered, so the ADR must read on its own. A principle used as a reason is named in words, not by number alone. References to adp.md are "see adp.md, <section name>" pointers to the current rule, by name, not section number. Whole rules aren't restated, since each rule lives in one place. Historical evidence is cited by commit. Temporary files, such as this one, are never cited.
    - **`tickets` takes titles and anchors from the merged design** (2026-11-09). Each ticket's title is the text after the slice heading's first colon. Take each link's anchor from GitHub's own render of `design.md` (the contents API with `Accept: application/vnd.github.html`, ids prefixed `user-content-`), not a hand-written slug: backticks, `<N>` and `--` in titles give anchors such as `s6-adp-list-and---changes-overview-of-open-work`. Create in slice order, reading back each new number for later `--blocked-by` values. Prefixing titles with the change's title was rejected: titles overflow, and GitHub Projects groups sub-issues by parent.
    - **A slice's Acceptance names only rows it can fully pass** (2026-11-09, from implementing S1 of #1). Write this into `design`'s slicing rules. S1's Acceptance listed C6–C8, which expect Specifying, though statuses arrive in S4, and E10, whose `adp check --help` needs S8's `adp check`; so S1 could meet those rows only in part, and its PR had to say so. A row that needs a later slice goes in that slice's Acceptance, or the earlier slice names the part of the row it covers.
    - **`spec` checks each scenario row's starting state against the finding catalogue** (2026-11-10, from planning S5 of #1). Change #1's base state gave `#10` open slice tickets, so rows that removed its design (C2, C3, C6–C8, C13, C15, S15) or closed it (C16, S14) would have reported a finding instead of the status they expected; #24 fixed the rows. When a row changes the base state, `spec` asks whether the result is still a normal shape under every finding, and if it isn't, the row says what else changes.
    - **Review the skill rows against the JSON reference when it is first drafted** (2026-11-10, from S9 of #1). Write this into `design`'s slicing rules. Change #1 left the review of spec §3.10's skill rows to its last slice, S9, which found that `abandon`, `adr` and `quickfix` decide from an issue's state and PRs whatever its findings, while `adp list <N>` gave both only inside a status that a finding takes away. S9 added `state`, `prs` and `tickets`. Had the review come in S1, with the reference document's first draft, the fields would have grown with each slice. A skill row that decides "whatever the findings" needs the fact reported outside the status.
    - **Check the glossary covers the JSON reference's vocabulary** while writing the first skill (2026-11-10). Skills read `adp-json/common.yaml` and their commands' files, and consult the glossary for terms in them (#32's spec §2.1). The status values other than Specifying, "slice" and "blocker" have no entries of their own, though the Status entry may cover them; add any term that turns out to be read two ways.
    - **`spec`'s interview offers to file deferred work** (2026-11-09). When the interview defers something, `spec` offers to file a plain, unlabeled issue for it that mentions the change ticket, after confirmation, since it writes to the tracker (Principle 4). Unlabeled, because a labeled change ticket with no folder would show as Specifying. Later work adopts the issue through `spec` or `quickfix` (Principle 9). The spec's out-of-scope list still records what was deferred and why. Change #1's deferrals were filed this way by hand: #3 (release and installation) and #4 (scheduled contract-suite runs). Whether to offer it or leave it to engineers is for real use to show; `design` and `adr` interviews may want the same.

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
4. **Build #32's slices,** one session each. S1 (#35), S2 (#36) and S3 (#37) are done; S4 (#38) and S5 (#39) are ready to start, and can be built in either order. Until S4 merges, slices are built by hand, as `implement` would; after it, with `adp-implement`. Until S5 merges, slice tickets are closed by hand, as `closeout` would; after it, with `adp-closeout` (design, Slices). `adp list 32` shows where the change stands.
