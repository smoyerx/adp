# Design: Build quickfixes with adp-quickfix, and only slices with adp-implement

`adp quickfix` gains the assignment and the two warnings that `adp implement` has, through one shared function, and `adp implement` loses everything but slices. The procedure for building a ticket moves from `adp-implement` into a new shared reference, `references/building.md`, which both skills follow. `adp-pr` decides what a PR names from what it's given, and asks only when that's contradictory. The skills' descriptions name each other, so they change together, last, with the routing benchmark's prompts and one run of it. No format, label or status changes, so work in flight is read as before.

## Design

### Roles

`adp-quickfix` starts and builds small work, and `adp-implement` builds only slices: ADR-355-quickfix-builds-its-own-work.

### `adp quickfix`

In `internal/plan`, the part of `Implement` that plans the assignment and gives `assigned-to-other` and `open-pr` becomes one unexported function, which `Implement` and `Quickfix` both call. So the two commands can't drift apart.

**The write plan,** without `--adr`:

| Given | Writes, in order | Warnings |
|---|---|---|
| No `<N>` | create, assign | none |
| An open issue outside ADP | label, then assign unless the current user is already an assignee | `assigned-to-other` |
| An open quickfix ticket with a status | assign, unless the current user is already an assignee | `assigned-to-other`, `open-pr` |

- **An open PR that names an issue outside ADP** stays a finding, `pr-names-outside-adp`, not a warning, as in `adp implement` today.
- **With `--adr`,** the writes are as today, and `warnings` is always empty.
- **The current user** is read only when `<N>` is given without `--adr`. With no `<N>`, the command still reads only the repository.

**The apply run** names each write with a flag (ADR-32-apply-re-plans-named-writes):

| Work | Command |
|---|---|
| New | `adp quickfix --apply --create --assign --title <title> --body-file <file>` |
| An issue outside ADP | `adp quickfix <N> --apply --adopt --assign`, without `--assign` when the write plan has no assignment |
| A quickfix ticket | `adp quickfix <N> --apply --assign` |
| With `--adr` | `adp quickfix --adr --apply --create …`, or `adp quickfix <N> --adr --apply --adopt` |

- **The named writes must be exactly the write plan's,** in every case. `CheckQuickfix`'s exception, that a create always holds, goes: a create's write plan never changes, so a create with a missing `--assign` is the only thing the check can refuse.
- **`--adr` now matters to an apply run,** since it decides whether the write plan has an assignment. The skill passes it. `--assign` with `--adr` is a usage error, and so is `--apply` with none of `--create`, `--adopt` and `--assign`, or `--assign` alone with no `<N>`.
- **An assignment to a ticket that isn't made yet** has a null `issue` in the write plan. `plan.Apply` fills in the number once the create is made, as it does for a block write. In text, it's "assign the current user to the new issue".

**When the ticket is created but the assignment fails,** the run ends with `write-failed`, as any partial failure does. The create's entry has `made` true and the new issue's number. The error's message then says to run the write plan again on that number, not with no number, which would plan a second ticket. The skill does the same: it runs `adp quickfix <N>`, whose write plan is only the assignment.

`quickfix.yaml` describes `warnings`, the new writes and the flags, and `common.yaml`'s `issue` says when an assignment's is null.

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

1. **Plan the work.** Plan before any code or apply run, in the harness's plan mode where there is one, and stop until it's approved. The plan says what the work builds and where, lists the write plan's writes in plain words, and lists each assumption. Any text the writes post is in the plan in full. If the developer asks for changes, revise and ask again. If they decline, stop, with nothing changed.
2. **Propose an amendment or an ADR,** when the skill's own gap rules call for one: the choice between building now, with the ticket's PR saying what to merge first, and waiting. An implementation PR never amends a founding document.
3. **Make the writes,** with the skill's own apply command, before any code. `write-plan-changed` goes back to the skill's input check.
4. **Open the amendment first,** if there is one, with the branch rules `adp-implement` has today.
5. **Build,** on the ticket's branch: change only what the work needs, tell the developer about anything else found, and test what the skill says to test.
6. **Open the PR,** following `pull-requests.md`, with `--ticket <N>`, and more the same way if review splits the work.

A table at the top says what each skill supplies, as `adr.md`'s does:

| | `adp-implement` | `adp-quickfix`, without `--adr` |
|---|---|---|
| **Builds from** | The slice, in the spec and design | The ticket's title and body, or for new work the request |
| **Gaps go to** | A spec or design amendment on the change ticket, or `adp-adr` | An amendment to a founding document, on the quickfix ticket. Work that needs a decision or a spec goes to the full flow |
| **Tests check** | The slice's Acceptance and its Scenario rows, at the design's test seams | The outcome wanted. A bug fix has a test that fails without the fix |
| **The PR's description adds** | Each Acceptance row with its evidence | Nothing more |

The details of each cell stay in that skill's `SKILL.md`, with its input check, its apply command and its reminder to run `adp-closeout`.

**Approving a new ticket's text in the plan.** `writes.md` says to show posted text in plain text and ask with no dialog, since a dialog can hide what came before it. It gains one exception: when the text is written in full inside an implementation plan, approving that plan in the harness's plan mode confirms it, because the developer reads the text in the thing they approve. With no plan mode, the rule applies as it is. `writes.md`'s example command gains `--assign`, too.

### `adp-quickfix`

The steps become: check the input; check the fit; read; plan, approve, write, build and open the PR, following `building.md`; and remind. With `--adr`, they stay: check the input, check the fit, confirm and apply, record the ADR.

- **Now or later.** When a request could be either, the skill asks whether to start the work now or write it down for later, which `adp-capture` does. It no longer offers a ticket for the developer to build.
- **Reading** follows `reading.md`, after the fit check, since planning needs the code, the glossaries and the ADRs.
- **If planning shows the work doesn't fit,** the skill says why, suggests `adp-spec`, with the issue's number if there is one, and stops before any write. On an existing quickfix ticket, it proposes `adp-abandon`, then `adp-spec` with no issue.
- **Resuming.** Given a quickfix ticket, the plan covers what's left, worked out from the ticket's text, the PRs in its `status`, and the current branch. A warning is named, and the skill asks whether to continue.
- **A ticket that looks like a decision.** Given a quickfix ticket without `--adr`, if its text asks for one decision with no code, the skill asks whether the developer meant `--adr` before it plans. If so, it starts again with `--adr`.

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

- **The hand-off** for an issue outside ADP says to close it by hand once the PR merges.
- **`pull-requests.md`'s table** of what a PR names changes with it: `none` is for work outside ADP, whether or not an issue describes it, and "Anything that needs tracking gets a ticket" goes, since a small edit made by hand needs none.
- **`adp pr` doesn't change.** It still refuses a `--ticket` outside ADP, so `pull-requests.md`'s advice for `pr-names-outside-adp` says to use `none` and mention the issue.

### Descriptions

The wording, by the convention in `benchmarks/routing/README.md`. It may change in review, or if a misrouted run shows a description is short of reach, and S4's PR names any such change.

- **adp-quickfix:** Carries small, single-ticket ADP work to its pull request: after one approval of the ticket and the implementation plan, it builds the work, with tests, and opens the PR; with --adr, it records one decision with no code as an ADR instead. Use it when someone wants to take on, pick up, fix or build an existing issue that's small, start a small fix, chore or improvement as a quickfix or as tracked work, build or resume a quickfix ticket, or record a decision that has no ticket yet. To write an issue down for later, use adp-capture; when a request could be either, it asks. For an edit that's already made, use adp-pr.
- **adp-implement:** Builds one slice ticket of an ADP change, with tests, from an implementation plan the developer approves, and opens its PR. Use it when someone wants to implement, build, start or work on a slice, or the next piece of a change whose design has merged. For a quickfix ticket, or an issue that isn't part of a change, use adp-quickfix.
- **adp-pr:** Opens a pull request for work that's already on a branch, naming its ADP ticket if it has one, when no other adp-\* skill is opening it, such as a small edit made by hand, a spec or design amendment, or a slice or quickfix finished by hand. Use it when someone wants to open, create or make a PR or pull request, or to push their work and open one, even when gh pr create looks simpler. adp-spec, adp-design, adp-adr, adp-implement and adp-quickfix open their own PRs; during one of their runs, that skill's own step opens it.
- **adp-capture:** only its boundary line changes, from "To track small work as ADP work now, use adp-quickfix" to "To start small work now, use adp-quickfix".

The others name no role that changes. An untracked edit, such as a `.gitignore` line, must still trigger no skill, so `adp-quickfix`'s description asks for an issue, a quickfix or tracked work, never any small edit.

### The routing benchmark

The prompts that rested on the old roles change:

| Prompt | Becomes |
|---|---|
| "let's build #42", must fire, `adp-implement` | "#42 isn't blocked anymore, let's build that slice". A bare number no longer says which skill builds it. The README's example changes too |
| "I'll take #81 next, the quickfix for the garbled --help output…" | Expects `adp-quickfix` |
| "…says 'recieve'. track that as a small fix and I'll knock it out" | "…says 'recieve'. do it as a quickfix" |
| "there's a dead link in the install docs. track it as a small fix" | "there's a dead link in the install docs. fix it, and track it as a small fix" |
| #61 and #95, near-miss, small issues to take and do | Expect `adp-quickfix` |
| "#88 is a chore someone filed… just get it tracked as ADP work…" | "#88 is a chore someone filed, bump the yaml library. I've already done it on this branch, get it up for review", which expects `adp-pr`, among `adp-implement`, `adp-pr` and `adp-quickfix`. No skill only labels an issue now |
| "…it's a ten-minute fix, track it so I can do it this afternoon" | Expects `adp-capture`: it's work for later |

Two prompts are new: a must-fire for `adp-implement`, "S2 of #150 is ready, get going on it", and a near-miss for `adp-implement`, "#131 is the last slice of the export change and it's tiny, just do it", among `adp-implement` and `adp-quickfix`.

S4 runs the benchmark after asking the developer, who may defer it. The before version is scored on the new prompts too, so its rate on a changed prompt says nothing about a drop: the reviewer compares before and after only on the prompts whose expected skill didn't change, and judges the changed ones by the after rate alone.

### Between the slices

Each slice leaves the source's skills matching the CLI, since `adp-bundle` and the tests check them together. Until S4, the descriptions are the old ones, and until S2, `adp-implement` still takes a quickfix ticket. Neither reaches an adopter unless a release is cut in between, so none should be until S4 merges.

## Test seams

- **The CLI's scenario rows,** in `internal/cli`, are the one seam for its behavior. Each `BQ` row is a write row named by its id. The rows they replace go or change: Q1 to Q3, and the Q9, Q10 and Q12 rows that name or expect quickfix writes; I8, I13 and I14's `#20` and `#30` cases, and the rows that use `--label`. Rows for the usage errors, and for a create whose assignment fails, are named `Q/…`.
- **`internal/reference`'s tests** check that the JSON reference describes every field and code the commands give.
- **`go run ./cmd/adp-bundle`** checks every link, code and description in the skills and references.
- **`benchmarks/routing`'s tests** check the prompts' format, and its run measures the descriptions.
- **Review** checks each `BS` row. Skills have no automated test, which is a gap: #51 holds the strategy.

## Slices

### S1: adp-quickfix builds small work and opens its PR

- **Delivers:** `adp quickfix`'s assignment, warnings and apply flags; `references/building.md`, followed by `adp-quickfix` and `adp-implement`; and `adp-quickfix`'s new steps, with `writes.md`'s exception. `building.md` is drafted for both skills, so S2 only removes from `adp-implement`, which until then still takes a quickfix ticket or an issue outside ADP.
- **Acceptance:** rows BQ1 to BQ7 and BQ12 pass by id, with rows for the usage errors and for a create whose assignment fails; rows BS1 to BS7 hold in review; the build procedure is written only in `building.md` (criterion 3); `go vet`, `go test`, `adp-bundle` and markdownlint pass.
- **Blocked by:** none

### S2: adp-implement takes only slice tickets

- **Delivers:** `adp implement` without `--label`, with its two new reports; `adp closeout`'s `ready-to-start` hint; and `adp-implement` with nothing about quickfixes or issues outside ADP.
- **Acceptance:** rows BQ8 to BQ11 pass by id; row BS8 holds in review; no skill body, reference, CLI message or JSON field description says that `adp-implement` takes a quickfix ticket or an issue outside ADP, or that `adp-quickfix` without `--adr` stops at the ticket (criterion 4, except the descriptions, in S4); `go vet`, `go test`, `adp-bundle` and markdownlint pass.
- **Blocked by:** S1

### S3: adp-pr opens a PR with or without a ticket

- **Delivers:** `adp-pr`'s new first step and hand-off; `pull-requests.md`'s table and its advice for `pr-names-outside-adp`; and `adp closeout`'s `outside-adp` hint.
- **Acceptance:** rows BS9 to BS14 hold in review; a test checks the `outside-adp` hint; `go vet`, `go test`, `adp-bundle` and markdownlint pass.
- **Blocked by:** none

### S4: Descriptions and benchmark prompts match the new roles

- **Delivers:** the four descriptions, the benchmark's changed and new prompts, its README's examples, and the benchmark's output in the PR's body, or why the developer deferred it.
- **Acceptance:** each description has the convention's three parts, and quotes no example request; criterion 4 holds for the descriptions too; the prompts match the table in this design, and the benchmark has been run and judged, or deferred as its README allows (criterion 5); `go vet`, `go test`, `adp-bundle` and markdownlint pass.
- **Blocked by:** S1, S2, S3
