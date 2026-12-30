# Cutting a release

A maintainer cuts a release by pushing a release tag, `vX.Y.Z` or `vX.Y.Z-rc.N`, choosing its version by the rules below. Merging a PR cuts nothing.

```bash
git tag -a v0.1.0-rc.1 -m "<release notes>" <commit on the default branch>
git push origin v0.1.0-rc.1
```

- **The version says what an upgrade costs a repository.** The maintainer who tags the release chooses it, and nothing computes it. While the major version is 0:
    - **Y goes up** when the new version reads some existing artifact or GitHub state differently from the version before it, such as a changed format or rule that can give in-flight work a finding.
    - **Z goes up** for everything else, such as fixes, guidance and wording in the skills, and new commands.
    - **N counts from 1** for each target version, and goes up with each prerelease of it.
- **The tag is annotated,** and its message is the release's notes. For a Y bump, they say what changed and what a repository does about it.
- **A published release can't change.** Releases are immutable, so neither its files nor its tag can be replaced: a fault is corrected by the next release.
- **Release file names and the archive layout are a promise:** `adp_<version>_<os>_<arch>.tar.gz` with `adp` at its top level, `checksums.txt`, `install.sh`, and the tag `v<version>`. Copies of `install.sh` in other repositories depend on them. If one has to change, the release notes say what adopters update first.
- **A fork changes the `REPOSITORY` line in `install.sh`** to its own `owner/name` before its first release. `adp-release.yml` builds nothing while the line names another repository.
- **Run any deferred routing benchmark first.** If a PR merged since the last release deferred the routing benchmark, run it before tagging, with `--before <last release tag>`. One run covers every deferred PR. Judge it as [Reading the output](benchmarks/routing/README.md#reading-the-output) says.
- **After about two months without commits, renew the contract result first.** GitHub turns off a public repository's scheduled workflows after 60 days without activity, which stops the weekly contract run, and the gate accepts the latest contract result however old it is. Run `gh workflow enable adp-remote.yml`, then run the contract suite on the default branch's head, as [Running on demand](cmd/adp-remote/README.md#running-on-demand) says, and tag once it passes.
- **`adp-release.yml` runs the gate:** the check `adp-release-contract`, which passes only if the contract suite's latest result on the default branch passed and no "Scheduled contract run failed" issue is open; then the local tier on the tagged commit, a draft built by GoReleaser, and the remote tier's live suite on the draft's archives, as the check `adp-release-live`. When both checks pass, `adp-remote.yml` publishes the draft, as a prerelease for a tag with a suffix. `cmd/adp-remote/README.md` has the details.
- **A failed gate deletes any draft and leaves the tag.** The version was never published, so tag it again on the fixed commit, after deleting the old tag (`git push origin :refs/tags/<tag>`, and `git tag -d <tag>`), or tag the next version.
