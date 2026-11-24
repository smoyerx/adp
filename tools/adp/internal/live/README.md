# Live tests

The live tests run every `adp` command against the repository this clone belongs to, on live GitHub (spec §3.9 of `tools/adp/docs/changes/1-adp-cli-read-only-status-queries/spec.md`, §3.7 of `tools/adp/docs/changes/32-adp-skill-bundle-and-ticket-handling-skills/spec.md`, and §3.6 of `tools/adp/docs/changes/54-adp-skills-for-specs-designs-adrs-and-tickets/spec.md`):

- **E6, W1 and #54's W7.** Every command answers with a token that can only read: the read commands, and the skill commands (`adp quickfix`, `adp capture`, `adp implement`, `adp closeout`, `adp abandon`, `adp adr`) without `--apply`, which print their write plans.
- **W2.** With that token, `adp implement <N> --apply`, naming exactly its write plan's writes for the newest open issue that has any, fails with `write-failed`, saying GitHub refused the write, and the issue's labels and assignees are unchanged.
- **E7, W5 and #54's W8.** In a fresh full clone, no command changes the refs (`HEAD` and `FETCH_HEAD` included), the index, the git config or the working tree. The clone is made at the default branch head's parent, so `adp list` has to fetch the head commit, which adds objects and nothing else. The refused apply run is checked too, and so is `adp pr`, run from a local branch GitHub doesn't have, which it refuses as `not-pushed` after reading the branch here and on GitHub.

Nothing they run can write: the token can't, and the one apply run is one GitHub refuses. So they run against the real repository, not a throwaway repository like the contract suite's. They make one clone, in a temporary directory.

## In CI

`.github/workflows/adp-live.yml` runs them on demand and on PRs that change them. The workflow's own token, with `contents`, `issues` and `pull-requests` set to `read`, is the read-only token, so no personal token is kept for these tests. To run them:

```bash
gh workflow run adp-live.yml
```

## By hand

From `tools/adp` in a clone of the repository:

```bash
go test -count=1 -tags live -v ./internal/live/...
```

Without `ADP_READONLY_TOKEN`, commands use your `gh` login, which can write, so the run checks E7 and W5 only, skips W2's apply run, and says so. To check E6, W1 and W2 by hand too, set `ADP_READONLY_TOKEN` to a fine-grained token for the repository with Contents, Issues, Pull requests and Metadata set to Read, and nothing else.

The fresh clone is fetched from the URL of this clone's remote for the repository, with your own git credentials.
