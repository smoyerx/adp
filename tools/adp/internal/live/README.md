# Live tests

The live tests run every `adp` command on live GitHub, against a remote run's throwaway repository (spec §3.9 of `tools/adp/docs/changes/1-adp-cli-read-only-status-queries/spec.md`, §3.7 of `tools/adp/docs/changes/32-adp-skill-bundle-and-ticket-handling-skills/spec.md`, and §3.6 of `tools/adp/docs/changes/54-adp-skills-for-specs-designs-adrs-and-tickets/spec.md`). They're in the remote tier, and run only in a remote run: on PRs that change ADP, weekly on the default branch, in the release gate, and on demand (`cmd/adp-remote/README.md`, When it runs).

- **E6, W1 and #54's W7.** Every command answers with a token that can only read: the read commands, and the skill commands (`adp quickfix`, `adp capture`, `adp implement`, `adp closeout`, `adp abandon`, `adp adr`, `adp spec`, `adp design`, `adp tickets`) without `--apply`, which print their write plans.
- **W2.** With that token, `adp implement 2 --apply`, naming exactly its write plan's writes, fails with `write-failed`, saying GitHub refused the write, and #2's labels and assignees are unchanged.
- **E7, W5 and #54's W8.** In a fresh full clone, no command changes the refs (`HEAD` and `FETCH_HEAD` included), the index, the git config or the working tree. The clone is made at the default branch head's parent, so `adp list` has to fetch the head commit, which adds objects and nothing else. The refused apply run is checked too, and so is `adp pr`, run from a local branch GitHub doesn't have, which it refuses as `not-pushed` after reading the branch here and on GitHub.

## Their fixtures

The run's setup creates them with its write token, before the tests run, so every check runs in every run (`internal/remote/run.go`).:

1. `#1`, labeled `adp:change`: the change ticket;
2. `#2`, a sub-issue of `#1` whose body is `ADP-Slice: S1`, unassigned: its slice ticket, Ready to start, so `adp implement 2` plans an assign, for W2;
3. `#3`, labeled `adp:quickfix`: a quickfix ticket;
4. a second commit on `main`, with `docs/changes/1-fixture-change/`'s `spec.md` and `design.md`, whose one slice, `S1`, is blocked by none, and the ADR `docs/adr/1-fixture-decision.md`. The default branch's head then has a parent;
5. after the ruleset, an open PR from the branch `adp-live-fixture`, whose description is `ADP-Ticket: #3`, for `adp check`.

The fixtures' files are in `internal/remote/fixtures/`, flat. `run.go` gives each its path only when it pushes them, since at those paths in the home repository ADP would read them as its own change folder and ADR.

A missing fixture fails the test, rather than skipping a check. `internal/cli`'s `TestRemoteFixtures` checks, in the local tier, that the fixtures are ADP's normal case: no findings, an assign for `#2`, and a PR that passes `adp check`.

## Their environment

The run gives them:

- `ADP_TEST_REPO`: the throwaway repository, `owner/name`;
- `ADP_READONLY_TOKEN`: an installation token for that repository only, with Contents, Issues, Pull requests and Metadata set to Read, and nothing else;
- `ADP_BIN`: the `adp` of the commit's test build, which the run downloaded and installed the throwaway repository's skills from.

They get no token that can write. Without any of these, the test fails.

Each `gh` invocation backs off and retries when GitHub rate-limits it, as `cmd/adp-remote/README.md`'s Rate limits says.

## When they run

`adp-remote.yml` runs them on every home-repository PR that changes `tools/adp/**` other than `tools/adp/docs/`, except `docs/glossary.md`, `.github/workflows/adp-test.yml`, `.github/workflows/adp-remote.yml` or the root `mise.toml`, and posts the check `adp-live` on the PR's head commit. On any other PR, `adp-live` is posted as passed, titled "Not needed". The check is meant to be required.

To run them on demand, from the home repository, for any of its commits:

```bash
gh workflow run adp-remote.yml -f commit=<full sha> -f suites=live
```
