# Live tests

The live tests run every `adp` command against the repository this clone belongs to, on live GitHub (spec §3.9 of `tools/adp/docs/changes/1-adp-cli-read-only-status-queries/spec.md`):

- **E6.** Every command answers with a token that can only read, which shows the CLI never writes to GitHub.
- **E7.** In a fresh full clone, no command changes the refs (`HEAD` and `FETCH_HEAD` included), the index, the git config or the working tree. The clone is made at the default branch head's parent, so `adp list` has to fetch the head commit, which adds objects and nothing else.

They read only, so they run against the real repository, not the contract suite's scratch repository. They make one clone, in a temporary directory.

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

Without `ADP_READONLY_TOKEN`, commands use your `gh` login, which can write, so the run checks E7 only and says so. To check E6 by hand too, set `ADP_READONLY_TOKEN` to a fine-grained token for the repository with Contents, Issues, Pull requests and Metadata set to Read, and nothing else.

The fresh clone is fetched from the URL of this clone's remote for the repository, with your own git credentials.
