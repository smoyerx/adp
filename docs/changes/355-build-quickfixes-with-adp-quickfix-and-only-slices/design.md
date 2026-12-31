# Design: Build quickfixes with adp-quickfix, and only slices with adp-implement

`adp quickfix` and `adp spec` lose their create paths, so `adp capture` is the one command that writes an issue from a conversation. `adp quickfix` gains the assignment and the two warnings that `adp implement` has, through one shared function, and `adp implement` loses everything but slices. The procedure for building a ticket moves from `adp-implement` into a new shared reference, `references/building.md`, which both skills follow. `adp-pr` decides what a PR names from what it's given, and asks only when that's contradictory. The skills' descriptions name each other, so they change together, last, with the routing benchmark's prompts and one run of it. No format, label or status changes, so work in flight is read as before.

## Design

### Roles

`adp-capture` writes the issue, `adp-quickfix` and `adp-spec` start from one, and `adp-implement` builds only slices: ADR-355-one-role-for-each-skill.

### No issue given

`adp quickfix` and `adp spec` with no `<N>` give one report, `no-issue`, with no writes and a null `target`, as `adp adr` does with no ticket. Its message is "no issue was given", and its hint: "Give an issue's number. If the work has no issue yet, write one with `capture` first." It's an answer, not a usage error, so that the skill gets a hint to pass on. Like `adp adr`, the command reads only the repository.

**What goes with the create paths:**

- **Flags:** `--create`, `--title` and `--body-file` on both commands. `--adopt` stays, since it names the write.
- **`plan.SpecPointer` and `SpecBody`:** the pointer to the change folder was added only to a ticket `adp spec` created. `adp list <N>` shows the folder.
- **A create's label:** only `adp quickfix` and `adp spec` gave one, so `plan.Write`'s create and `model.NewIssue` no longer take it, and the contract test for creating an issue drops it. `adp capture`'s issues and slice tickets have none.
- **`CheckQuickfix` and `CheckSpec`'s exception,** that a create always holds. Both become the exact check.
- **`quickfix.yaml`, `spec.yaml` and `common.yaml`** lose the matching descriptions, and the live tests lose `adp spec --title`.

**Hints that said to run a skill with no issue** change:

| Code | Hint |
|---|---|
| `spec-adp-ticket` | To move a quickfix or slice to the full flow, run `abandon` on it, then write a new issue with `capture` and run `spec` on it. |
| `spec-closed` | A closed ticket stays closed. For new work, write a new issue with `capture`, then run `spec` on it. |
| `closed-stays-closed` | A closed ticket stays closed. For new work, write a new issue that mentions it with `capture`, then run `quickfix` on it. |
| `adr-no-ticket` | Give the change ticket the decision belongs to. If it belongs to none, run `quickfix --adr` on an issue for it, writing one with `capture` if there is none. |

Hints that only say to file a quickfix stay: they name the kind of work, not a command's input.

### `adp quickfix`

In `internal/plan`, the part of `Implement` that plans the assignment and gives `assigned-to-other` and `open-pr` becomes one unexported function, which `Implement` and `Quickfix` both call. So the two commands can't drift apart.

**The write plan,** without `--adr`:

| Given | Writes, in order | Warnings |
|---|---|---|
| An open issue outside ADP | label, then assign unless the current user is already an assignee | `assigned-to-other` |
| An open quickfix ticket with a status | assign, unless the current user is already an assignee | `assigned-to-other`, `open-pr` |

- **An open PR that names an issue outside ADP** stays a finding, `pr-names-outside-adp`, not a warning, as in `adp implement` today.
- **With `--adr`,** the writes are as today, and `warnings` is always empty.
- **The current user** is read only when `<N>` is given without `--adr`.

**The apply run** names each write with a flag (ADR-32-apply-re-plans-named-writes):

| Work | Command |
|---|---|
| An issue outside ADP | `adp quickfix <N> --apply --adopt --assign`, without `--assign` when the write plan has no assignment |
| A quickfix ticket | `adp quickfix <N> --apply --assign` |
| An issue outside ADP, with `--adr` | `adp quickfix <N> --adr --apply --adopt` |

- **The named writes must be exactly the write plan's.**
- **`--adr` now matters to an apply run,** since it decides whether the write plan has an assignment. The skill passes it.
- **Usage errors:** `--assign` with `--adr`, `--apply` with neither `--adopt` nor `--assign`, and `--apply` with no `<N>`.
- **If the label is made but the assignment fails,** the run ends with `write-failed`, as any partial failure does, and `adp quickfix <N>` then plans only the assignment.

`quickfix.yaml` describes `warnings`, the new writes and the flags.

### `adp implement`

- **It takes only slice tickets.** Its one write is the assignment, and `--label` is removed.
- **Two new reports,** each with no writes, no warnings, and a null `title` and `body`:

| Code | Given | Hint |
|---|---|---|
| `implement-quickfix` | An open quickfix ticket, with or without a status | Run `quickfix` on it. |
| `implement-outside-adp` | An open issue outside ADP | Run `quickfix` on it for small work, or `spec` for a change. |

- **A closed issue** of any kind still gives `closed-ticket`, and an issue with no kind still gives only its findings. Findings about a quickfix ticket or an outside issue are listed beside the report.

`implement.yaml` changes to match. The live test W2 names a slice ticket's write plan, so it doesn't change.

### Hints in `adp closeout`

- **`ready-to-start`:** "Build it (`implement` for a slice ticket, `quickfix` for a quickfix ticket), or drop it (`abandon` on the ticket)."
- **`outside-adp`:** "`closeout` takes a change ticket or a quickfix ticket. If this issue's work is done, close it by hand. To start its work in ADP, run `quickfix` on it for small work, or `spec` for a change."

### `references/building.md`

The procedure for building a ticket, written once (ADR-54-share-procedures-through-references). It holds what's the same for a slice and a quickfix, moved from `adp-implement`'s steps 3, 5 and 6 with its wording kept where the rule doesn't change:

1. **Plan the work.** Plan before any code or apply run, in the harness's plan mode where there is one, and stop until it's approved. The plan says what the work builds and where, lists the write plan's writes in plain words, and lists each assumption. If the developer asks for changes, revise and ask again. If they decline, stop, with nothing changed.
2. **Propose an amendment or an ADR,** when the skill's own gap rules call for one: the choice between building now, with the ticket's PR saying what to merge first, and waiting. An implementation PR never amends a founding document.
3. **Make the writes,** with the skill's own apply command, before any code. `write-plan-changed` goes back to the skill's input check.
4. **Open the amendment first,** if there is one, with the branch rules `adp-implement` has today.
5. **Build,** on the ticket's branch: change only what the work needs, tell the developer about anything else found, and test what the skill says to test.
6. **Open the PR,** following `pull-requests.md`, with `--ticket <N>`, and more the same way if review splits the work.

A table at the top says what each skill supplies, as `adr.md`'s does:

| | `adp-implement` | `adp-quickfix`, without `--adr` |
|---|---|---|
| **Builds from** | The slice, in the spec and design | The issue's title and body |
| **Gaps go to** | A spec or design amendment on the change ticket, or `adp-adr` | An amendment to a founding document, on the quickfix ticket. Work that needs a decision or a spec goes to the full flow |
| **Tests check** | The slice's Acceptance and its Scenario rows, at the design's test seams | The outcome wanted. A bug fix has a test that fails without the fix |
| **The PR's description adds** | Each Acceptance row with its evidence | Nothing more |

The details of each cell stay in that skill's `SKILL.md`, with its input check, its apply command and its reminder to run `adp-closeout`.

### `adp-quickfix`

The steps become: check the input; check the fit; read; plan, approve, write, build and open the PR, following `building.md`; and remind. With `--adr`, they stay: check the input, check the fit, confirm and apply, record the ADR.

- **No issue.** The skill takes the number from the developer or the conversation. With none, it gives the `no-issue` report's hint, naming `adp-capture`, and stops. It drafts no issue and no longer asks whether the work is for now or later.
- **Reading** follows `reading.md`, after the fit check, since planning needs the code, the glossaries and the ADRs.
- **If planning shows the work doesn't fit,** the skill says why, suggests `adp-spec <N>`, and stops before any write. On an existing quickfix ticket, it proposes `adp-abandon`, then `adp-spec` on a new issue.
- **Resuming.** Given a quickfix ticket, the plan covers what's left, worked out from the ticket's text, the PRs in its `status`, and the current branch. A warning is named, and the skill asks whether to continue.
- **A ticket that looks like a decision.** Given a quickfix ticket without `--adr`, if its text asks for one decision with no code, the skill asks whether the developer meant `--adr` before it plans. If so, it starts again with `--adr`.

### `adp-capture` and `adp-spec`

- **`adp-capture`** loses its first step, *Check what's wanted*. Its opening says that it writes an issue for work that starts now or later. Its hand-off stays, and adds `adp-quickfix <N> --adr` for a decision. `--text` and the `issue-templates` warning don't change.
- **`adp-spec`** loses its interview step for settling a title and the *Creating the ticket* case, and gives the `no-issue` hint as `adp-quickfix` does. When it shows the folder's name, it says that the name comes from the issue's title and is permanent, so a title that needs changing is changed on GitHub first. The skill then runs the write plan again.
- **`adp-abandon`'s hand-off** for moving a quickfix to the full flow says to write a new issue with `adp-capture` that mentions the abandoned ticket, then run `adp-spec` on it.
- **`issue-bodies.md`** is followed by `adp-capture` only, and loses the sentence about the pointer. It stays a shared reference, since every skill gets the same ones.
- **`writes.md`** names only `adp capture` as posting text a skill drafts, and its example command becomes `adp capture`'s. Its rule for confirming posted text doesn't change.

### `adp-implement`

The skill keeps its input check, its reads, its gap rules for a slice, `adp implement <N> --apply --assign`, the Acceptance evidence and the reminder. Everything about a quickfix ticket or an issue outside ADP goes. The input check lists the two new reports with the others that stop it.

### `adp-pr`

The skill's first step finds the issue, then decides what the PR names.

**Finding the issue.** A number the developer gives is used. Otherwise, the skill looks at the branch's name, the conversation, and the change folder of any merged `spec.md` or `design.md` the diff amends, or of the change an added ADR is named for. If these give different issues, it asks. A number in a branch name that isn't an issue in the repository is ignored, such as `2026-cleanup`'s. If nothing gives an issue, the PR has `none`, and the skill says so in its hand-off without asking first.

**Deciding,** from `adp list <N>`'s `kind` and `state`:

| `kind` and `state` | `--ticket` |
|---|---|
| `slice` or `quickfix`, open | `<N>` |
| `change`, open | `<N>` if the diff amends the spec or design or adds an ADR for the change. Otherwise, ask |
| `outside`, open | `none`, with a sentence in the description that mentions `#<N>`, with no closing-keyword phrase |
| Any kind, closed, or `none` | No PR: say why, and stop |

- **Work done outside ADP** is a normal use of the skill, whether a person or an agent made the edit, and its opening says so.
- **The hand-off** for an issue outside ADP says to close it by hand once the PR merges.
- **`pull-requests.md`'s table** of what a PR names changes with it: `none` is for work outside ADP, whether or not an issue describes it, and "Anything that needs tracking gets a ticket" goes, since work done outside ADP needs none.
- **`adp pr` doesn't change.** It still refuses a `--ticket` outside ADP, so `pull-requests.md`'s advice for `pr-names-outside-adp` says to use `none` and mention the issue.

### Descriptions

The wording, by the convention in `benchmarks/routing/README.md`. It may change in review, or if a misrouted run shows a description is short of reach, and S5's PR names any such change.

- **adp-capture:** Files an issue written from the conversation, with no ADP label, after one confirmation; with --text, it gives the draft as text to file by hand. Use it when someone wants to file, log, note, capture, track or write down a bug, idea, observation or incident, or to start ADP work, such as a quickfix, a change or a decision to record, that has no issue yet, even when gh issue create looks simpler. To start work on an issue that exists, use adp-quickfix for small work or adp-spec for a change.
- **adp-quickfix:** Carries an issue for small, single-ticket work to its pull request: after one approval of an implementation plan, it makes the issue a quickfix ticket, builds the work with tests, and opens the PR; with --adr, it records one decision with no code as an ADR instead. Use it when someone wants to take on, pick up, fix or build an existing issue that's small, make an issue a quickfix, build or resume a quickfix ticket, or record the decision an issue asks for. For work that has no issue yet, use adp-capture first. For an edit that's already made, use adp-pr.
- **adp-spec:** Starts an ADP change from an issue: after one confirmation, it makes the issue the change ticket, and it writes spec.md in the spec PR. Use it when someone wants to start an issue as a change on the full flow, or write or draft its spec. Also use it when someone asks to change a spec that has merged: it says how to amend it. For work that has no issue yet, use adp-capture first.
- **adp-implement:** Builds one slice ticket of an ADP change, with tests, from an implementation plan the developer approves, and opens its PR. Use it when someone wants to implement, build, start or work on a slice, or the next piece of a change whose design has merged. For a quickfix ticket, or an issue that isn't part of a change, use adp-quickfix.
- **adp-pr:** Opens a pull request for work that's already on a branch, in ADP or outside it, naming its ADP ticket if it has one. Use it when someone wants to open, create or make a PR or pull request, or to push their work and open one, such as for a small edit, a spec or design amendment, or a slice or quickfix finished by hand, even when gh pr create looks simpler. adp-spec, adp-design, adp-adr, adp-implement and adp-quickfix open their own PRs; during one of their runs, that skill's own step opens it.
- **adp-adr:** only its boundary line changes, from "For a decision with no ticket yet, or on a quickfix ticket, use adp-quickfix with --adr" to "For a decision that belongs to no change, use adp-quickfix with --adr on its issue, or adp-capture first if it has none".

The others name no role that changes. An untracked edit, such as a `.gitignore` line, must still trigger no skill, so `adp-capture`'s and `adp-quickfix`'s descriptions ask for an issue, a quickfix, tracking or ADP work, never any small edit.

### The routing benchmark

The prompts that rested on the old roles change:

| Prompt | Becomes |
|---|---|
| "let's build #42", must fire, `adp-implement` | "#42 isn't blocked anymore, let's build that slice". A bare number no longer says which skill builds it. The README's example changes too |
| "I'll take #81 next, the quickfix for the garbled --help output…" | Expects `adp-quickfix` |
| "…says 'recieve'. track that as a small fix and I'll knock it out" | "#64 says the list command's help text has 'recieve' in it. do it as a quickfix" |
| "there's a dead link in the install docs. track it as a small fix" | Expects `adp-capture`: there's no issue yet |
| "I want retries with backoff in the GitHub client… can we start that as a proper change?" | "#97 asks for retries with backoff in the GitHub client, the rate limits keep biting us. can we start that as a proper change?" |
| "write a spec for letting one adp config cover several repos" | "write the spec for #98, letting one adp config cover several repos" |
| #61 and #95, near-miss, small issues to take and do | Expect `adp-quickfix` |
| "#88 is a chore someone filed… just get it tracked as ADP work…" | "#88 is a chore someone filed, bump the yaml library. I've already done it on this branch, get it up for review", which expects `adp-pr`, among `adp-implement`, `adp-pr` and `adp-quickfix`. No skill only labels an issue now |
| "…it's a ten-minute fix, track it so I can do it this afternoon" | Expects `adp-capture` |
| "I've been thinking we should support GitLab as well as GitHub…" | Expects `adp-capture`: there's no issue yet |
| "we just agreed to drop Windows support… there's no ticket for it, but record the decision" | Expects `adp-capture`, among `adp-adr`, `adp-capture` and `adp-quickfix` |

Two prompts are new: a must-fire for `adp-implement`, "S2 of #150 is ready, get going on it", and a near-miss for `adp-implement`, "#131 is the last slice of the export change and it's tiny, just do it", among `adp-implement` and `adp-quickfix`. The README's note on near-misses, that `adp-capture` and `adp-quickfix` "both start from a problem", changes: one starts from a conversation and the other from an issue.

S5 runs the benchmark after asking the developer, who may defer it. The before version is scored on the new prompts too, so its rate on a changed prompt says nothing about a drop: the reviewer compares before and after only on the prompts whose text and expected skill didn't change, and judges the changed ones by the after rate alone.

### Between the slices

Each slice leaves the source's skills matching the CLI, since `adp-bundle` and the tests check them together. Until S5, the descriptions are the old ones, until S2, `adp-implement` still takes a quickfix ticket, and until S4, `adp-spec` still creates one. None of this reaches an adopter unless a release is cut in between, so none should be until S5 merges.

## Test seams

- **The CLI's scenario rows,** in `internal/cli`, are the one seam for its behavior. Each `BQ` row is a write row named by its id. The rows they replace go or change: Q1 to Q3 and Q9, with the Q10, Q12 and Q13 rows that expect quickfix writes; SP1, SP2 and SP14, with SP12's and SP13's no-issue cases; I8, I13 and I14's `#20` and `#30` cases, and the rows that use `--label`. Rows for the usage errors, and for an assignment that fails after the label, are named `Q/…`.
- **`internal/reference`'s tests** check that the JSON reference describes every field and code the commands give.
- **`go run ./cmd/adp-bundle`** checks every link, code and description in the skills and references.
- **`benchmarks/routing`'s tests** check the prompts' format, and its run measures the descriptions.
- **Review** checks each `BS` row. Skills have no automated test, which is a gap: #51 holds the strategy.

## Slices

### S1: adp-quickfix builds an issue's work and opens its PR

- **Delivers:** `adp quickfix` without its create path, with the `no-issue` report, the assignment, the warnings and the new apply flags; `references/building.md`, followed by `adp-quickfix` and `adp-implement`; and `adp-quickfix`'s new steps, with `writes.md`'s example command and what it and `issue-bodies.md` say about `adp-quickfix`. `building.md` is drafted for both skills, so S2 only removes from `adp-implement`, which until then still takes a quickfix ticket or an issue outside ADP. The `no-issue` report is written for `adp spec` to use in S4.
- **Acceptance:** rows BQ1 to BQ7 and BQ12 pass by id, with BQ14's `adp quickfix` case and rows for the other usage errors and for an assignment that fails after the label; rows BS1 to BS7 hold in review; the build procedure is written only in `building.md` (criterion 3); `go vet`, `go test`, `adp-bundle` and markdownlint pass.
- **Blocked by:** none

### S2: adp-implement takes only slice tickets

- **Delivers:** `adp implement` without `--label`, with its two new reports; `adp closeout`'s `ready-to-start` hint; and `adp-implement` with nothing about quickfixes or issues outside ADP.
- **Acceptance:** rows BQ8 to BQ11 pass by id; row BS8 holds in review; no skill body, reference, CLI message or JSON field description says that `adp-implement` takes a quickfix ticket or an issue outside ADP; `go vet`, `go test`, `adp-bundle` and markdownlint pass.
- **Blocked by:** S1

### S3: adp-pr opens a PR for work in ADP or outside it

- **Delivers:** `adp-pr`'s new first step, opening and hand-off; `pull-requests.md`'s table and its advice for `pr-names-outside-adp`; and `adp closeout`'s `outside-adp` hint.
- **Acceptance:** rows BS9 to BS14 hold in review; a test checks the `outside-adp` hint; `go vet`, `go test`, `adp-bundle` and markdownlint pass.
- **Blocked by:** none

### S4: adp-capture is the one skill that writes an issue

- **Delivers:** `adp spec` without its create path, with the `no-issue` report; the removal of the create label, the folder pointer and the create exceptions; the changed hints; and `adp-spec`, `adp-capture`, `adp-abandon`, and the rest of `issue-bodies.md` and `writes.md`, to match.
- **Acceptance:** rows BQ13 and BQ14 pass by id; rows BS15 to BS17 hold in review; no skill body, reference, CLI message or JSON field description says that `adp-quickfix` or `adp-spec` creates an issue, or that `adp-quickfix` without `--adr` stops at the ticket; `go vet`, `go test`, `adp-bundle` and markdownlint pass; the contract suite passes on the PR, since creating an issue changes.
- **Blocked by:** S1

### S5: Descriptions and benchmark prompts match the new roles

- **Delivers:** the six descriptions, the benchmark's changed and new prompts, its README's examples, and the benchmark's output in the PR's body, or why the developer deferred it.
- **Acceptance:** each description has the convention's three parts, and quotes no example request; criterion 4 holds for the descriptions, and so for everything it names; the prompts match the table in this design, and the benchmark has been run and judged, or deferred as its README allows (criterion 5); `go vet`, `go test`, `adp-bundle` and markdownlint pass.
- **Blocked by:** S1, S2, S3, S4
