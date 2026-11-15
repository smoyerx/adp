# Slicing

How a design breaks its change into slices. `adp-design` follows this file when it writes the Slices section of `design.md`. The breakdown is part of the design: the design PR is where it's reviewed, line by line, and `adp-tickets` only maps it onto issues.

## 1. The rules

- **Vertical by default.** Each slice is a narrow but complete path through every layer the change touches, and can be demoed or verified on its own.
- **One agent session per slice.** Split a slice that won't fit in one fresh context window.
- **Foundation first.** The first slice is usually a walking skeleton, the thinnest end-to-end path, or a foundation every other slice needs. The rest widen it.
- **Wide refactors are the exception.** A mechanical change whose blast radius spans the codebase is sequenced expand → migrate → contract, with the migration in batches, each its own slice. Don't force it into vertical slices.
- **Real dependencies only.** A slice is blocked only by slices that genuinely gate it, so independent slices can run in parallel.
- **Titles that stand alone.** A slice's title becomes its ticket's title, which people read in issue lists and boards, away from the design. It says what the slice delivers, in a few words, not a one-word topic.

## 2. Acceptance and shared interfaces

- **A slice's Acceptance names only what that slice can fully meet.** A check that needs a later slice goes in that slice's Acceptance, or the earlier slice names the part it covers, such as "rows R1–R4 pass, with R5's write in S3".
- **Review an interface that later slices consume against their needs in the first slice that drafts it.** Then it grows slice by slice, instead of being found short at the end. Say in that slice's Delivers what the later slices need from it.

## 3. The slice format

Each slice is a subsection of the design's Slices section:

```markdown
## Slices

### S1: One card payment works end to end
- **Delivers:** a customer can pay for a one-item cart with a test card; the order shows as paid.
- **Acceptance:** paying with the test card returns 200 and a paid order; the order page shows "Paid".
- **Blocked by:** none

### S2: Declined cards show an error
- **Delivers:** a declined card shows an error and leaves the order unpaid.
- **Acceptance:** a declined test card shows the error; the order stays unpaid.
- **Blocked by:** S1
```

**The `adp` CLI parses part of it, so that part is exact.** `design.md` is read as CommonMark: nothing inside a code block counts, and emphasis such as `**Blocked by:**` is only for readers.

- **The section.** The design has exactly one `## Slices` heading. Every `###` heading under it is a slice, and there's at least one.
- **The heading** is `S<n>: <title>`. `<n>` is a positive integer with no leading zeros, and each id is unique in the design. Number a new design's slices `S1`, `S2`, … in order.
- **`Blocked by:`** is a list item directly in the slice, exactly one per slice. Its value is `none`, or a comma-separated list of slice ids from the same design, such as `S1, S3`. The edges form no cycle. It's the only source of a slice ticket's blockers.
- **`Dropped: <reason>`** is an optional list item, at most one per slice. A new design has none.

**Everything else is prose for readers,** and the CLI never parses it: `Delivers:` and `Acceptance:`, and any other text in a slice. Write both for every slice anyway. The slice's ticket links to its section, and `adp-implement` builds from it.

**Once a design merges, its slices are permanent.** A slice keeps its id for the life of the change, even if later slices are added, reordered or dropped, and a dropped slice's id is never reused. A slice is dropped, never deleted. None of this is `adp-design`'s to do: changes to a merged design are amendments, normal PRs naming the change ticket.

## 4. Check the PR

The design PR runs the `adp check` CI check, which fails a `design.md` that doesn't fit the slice format. Once the PR is open, run the same check yourself, following [Calling the CLI](cli.md#calling-the-cli), and read [`adp-json/common.yaml`](adp-json/common.yaml) and [`adp-json/check.yaml`](adp-json/check.yaml):

```bash
adp check <PR> --json
```

It reads the PR's head on GitHub, so push first. It exits 1 when the check fails, with the result still printed.

- **`passed` is true:** done.
- **`passed` is false:** fix each entry in `failures`, commit, push, and run it again. For `design-invalid`, each of its `problems` gives the line of `design.md` and what's wrong. For any other code, follow its hint.
- **An `error`:** follow [Errors](cli.md#errors).

Never open another PR, or change the PR's `ADP-Ticket:` field by hand, to get around a failure.
