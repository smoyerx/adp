# ADP bootstrap notes

*Temporary.* State, decisions and notes for ADP's bootstrap that don't yet have a home in git. Delete each section once its content does (the bootstrap change's `spec.md` and `design.md`, its ADRs, the skills, the usage guide), and delete this file when it's empty.

## State

- **Progress** (2026-11-08):
    - The change ticket is smoyerx/adp#1, "adp CLI: read-only status queries", labeled `adp:change`. The labels `adp:change` and `adp:quickfix` were created with it.
    - Its spec, `tools/adp/docs/changes/1-adp-cli-read-only-status-queries/spec.md`, and the `tools/adp` glossary are in PR #2. adp.md wasn't amended.
    - Next is review and merge of PR #2, then `design.md` (Next steps).
- **`adp.md` is final for the bootstrap.** Its last large change was `d0037d5` **Move issue kinds to labels and simplify ADP**, which applies `tools/adp/docs/changes/labels-update.md`; read both for the reasons behind the current model. The review fixes are `af25d9a` and `97a60f3`. A spec PR may amend adp.md only to close the spec's own open questions (Decisions not yet recorded in git).
- **Structure.** Each rule lives in one place, and other sections point to it: §5 holds the ticket, PR, status, closing and abandoning rules; §4 the formats, naming and scope; §7 each skill's inputs and normal case. §6's diagrams are illustrations: where they differ, §5 and §7 govern. The CLI's spec holds the exact grammar, the finding catalogue and how PRs are found.
- **History, briefly.** Three gap analyses of the original model each found about 15 gaps, so `838a16f` rebuilt it around an exact normal case, with everything else going to a human with a hint (Principle 2). Gap passes over the rebuild didn't bring the count down, so `9875597` simplified the model instead, and `ed33277` put each rule in one place. The labels update then gave each kind a second signal and removed machinery that cost more than it was worth. The review method used for adp.md's last two passes is in this file's history at `bd0e235`.
- **Working practices** (auto-memory `adp-impact-list-before-edits` and `adp-review-stopping-rule`):
    - Before any `adp.md` edit, list every place the rule is stated or relied on, and what each becomes.
    - A review acts only on findings that make a skill take a wrong action or get stuck, and on true contradictions. Wording nits are noted or dropped.
- **ADP never reads PR file paths to work out kinds or status.** Labels removed the last reason to. Two places do read them, outside status: `adp check` (a PR's changed `design.md`) and §8's bulk recovery step 2 (open PRs that add a change folder), which a human runs.
- **Measure these in real use** (labels-update.md §7):
    - tickets closed by hand, or auto-closed by a `Fixes #N` in a squash commit, which still count as finished;
    - skipped quickfix `closeout` runs;
    - how long blocked slices wait for a `closeout` run on their blocker;
    - how often a change has no status because one finding took it away, such as a bad PR field or a stacked PR to another branch. If that's common, the rule's blast radius is too big;
    - open PRs to release or backport branches that name their ticket, which are findings while open, so backports say `none`;
    - drift in the checks only people enforce: quickfix eligibility, one agent session per slice, acceptance-criteria confirmation, and `ADP-Ticket: none` used to avoid tracking;
    - lost or wrong labels. Labels made this failure loud, not rare.
- **Notes for the write-side change** (creating, labeling and closing issues):
    - **`gh` silently re-parents a sub-issue.** `gh issue edit <parent> --add-sub-issue <n>` moves an issue that already has a parent without a warning, though the API allows one parent and GraphQL `addSubIssue` fails unless `replaceParent` is set. `tickets` must use `addSubIssue` with `replaceParent: false`, or check `parent` first, so it can never take a slice ticket from another change. The contract suite covers this (spec §2.11).
- **Notes for writing the skills:**
    - **`spec`'s order of work.** Write the ticket only after the fast-path check, so a quickfix-sized idea never creates a change ticket that then has to be abandoned. `adp.md` implies this (§5 Switching paths: "`spec`'s interview suggests `quickfix` before any change ticket exists"); the SKILL.md states it as phases:
        1. Check the input: the issue's kind, its status, any open PR naming it, and the ticket it replaces.
        2. Interview, starting with the fast-path check; if the work fits, suggest `quickfix` and let the developer decide.
        3. Confirm, then create or adopt the change ticket with its label, and write any `Replaces` line.
        4. Write `spec.md` and any glossary terms.
        5. Open the PR naming the change ticket.

      `spec` isn't overloaded: its judgment work is the interview and the spec, like other SDD tools' specify step; the ticket part is mechanical and has to come first, since the change folder's name needs the ticket number. If adoption rules crowd out the interview in practice, move more of them into the CLI rather than adding a skill.
    - **Each skill checks `adp --version`** against the version it was released with, and stops on a mismatch (spec §2.2).

## Decisions not yet recorded in git

- **The `adp` CLI.** ADP's shared logic ships as a standalone `adp` CLI, written in Go on GitHub's `cli/go-gh`, which reuses the `gh` login and host config and gives GraphQL access.
    - Not a `gh` extension, which must live in its own repo named `gh-<name>`.
    - Not bundle-relative scripts: the Agent Skills format can't share executables between skills.
    - Rust was considered.
    - `adp.md` §7 names the CLI; the Go choice and the rejected alternatives belong in an ADR.
- **Location.** Everything ADP lives under `tools/adp/` (skills, references, CLI, docs), so moving repos is one subtree move.
- **Bootstrap process.** The bootstrap change is done by hand, following ADP: change ticket (labeled `adp:change`), then spec, then design, then slice tickets filed by hand.
- **Amending `adp.md` from a spec.** A spec PR may amend `adp.md`, but only to close the spec's own open questions, and the PR description must say so.
- **Candidate ADRs.** Write these with `adp.md`'s ADR template (§4) in the bootstrap change's `design.md`, named for #1:
    - The normal case is exact, and everything else goes to a human with a hint.
    - Issue kinds come from two labels, checked against change folders and PR fields, so a wrong kind becomes a finding.
    - Change folders never move (the user accepted this reluctantly), and how a change ended lives in the tracker. An archive was considered and rejected (2026-10-01): moving closed change folders would break the links in slice tickets and cost a PR per move, and `list --changes` gives the same view without moving anything.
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

1. **Done:** two review passes over `adp.md` (`af25d9a`, `97a60f3`), the GitHub behavior tests (2026-11-08), the change ticket (#1), and the spec and glossary (PR #2, 2026-11-08).
2. **Review and merge PR #2.** Check in particular:
    - which change a finding belongs to (spec §2.5), which generalizes adp.md §5's rule to every subject of a finding;
    - the three hints marked *new* in spec §2.5;
    - the skill rows (spec §3.10), which are reviewed rather than tested until the skills exist.
3. **Then `design.md`,** covering spec §2.13: the candidate ADRs above, test seams, and slices. A candidate walking skeleton is `adp list` with no arguments against a throwaway GitHub repo. It would:
    - find change tickets by label and check them against the change folders on the default branch;
    - list their slice tickets with their normal statuses;
    - list open quickfix tickets and the issues that open PRs name.
