#!/usr/bin/env bash
# ADP walking-skeleton test: does GitHub record a timeline cross-reference
# on an issue when a PR's description is EDITED to name it?
#
# Uses an existing scratch repo; creates two issues and three PRs:
#   A  created with "ADP-Ticket: #1"                     (baseline)
#   B  created with no field, then edited to name #1     (add by edit)
#   C  created naming #2, then edited to name #1         (correct by edit)
# Then squash-merges B and C and re-checks, to see the merged state.
# It never deletes anything; what it creates stays in the scratch repo.
set -euo pipefail

OWNER=${OWNER:-smoyerx}
NAME=${NAME:-adp-scratch}
R="$OWNER/$NAME"
WORK=$(mktemp -d)
WAIT=${WAIT:-15}

xrefs() {  # list cross-reference events on issue $1
  gh api graphql -F owner="$OWNER" -F name="$NAME" -F n="$1" -f query='
    query($owner:String!,$name:String!,$n:Int!){
      repository(owner:$owner,name:$name){ issue(number:$n){
        timelineItems(first:50,itemTypes:[CROSS_REFERENCED_EVENT]){ nodes{
          ... on CrossReferencedEvent{ createdAt isCrossRepository
            source{ ... on PullRequest{ number state baseRefName body } } } } } } } }' \
    -q '.data.repository.issue.timelineItems.nodes[]
        | "  PR #\(.source.number) state=\(.source.state) base=\(.source.baseRefName) at=\(.createdAt) body=\(.source.body|@json)"'
}

pr() {  # pr <branch> <body>: commit a file on a new branch and open a PR
  git -C "$WORK/repo" switch -q -c "$1" main
  echo "$1" > "$WORK/repo/$1.txt"
  git -C "$WORK/repo" add "$1.txt"
  git -C "$WORK/repo" commit -q -m "Add $1"
  git -C "$WORK/repo" push -q -u origin "$1"
  gh pr create -R "$R" -B main -H "$1" -t "Test $1" -b "$2" | sed 's|.*/||'
}

echo "== Using existing $R"
git clone -q "git@github.com:$R.git" "$WORK/repo" 2>/dev/null
if ! git -C "$WORK/repo" rev-parse -q --verify HEAD >/dev/null; then
  echo "== Empty repo: seeding main"
  git -C "$WORK/repo" switch -q -c main
  echo "# adp-scratch" > "$WORK/repo/README.md"
  git -C "$WORK/repo" add README.md
  git -C "$WORK/repo" commit -q -m "Seed scratch repo"
  git -C "$WORK/repo" push -q -u origin main
fi
TAG=$(date +%s)   # unique branch names, so the test can be re-run

I1=$(gh issue create -R "$R" -t "Target ticket" -b "Target." | sed 's|.*/||')
I2=$(gh issue create -R "$R" -t "Wrong ticket"  -b "Wrong."  | sed 's|.*/||')
echo "== Issues: target #$I1, wrong #$I2"

A=$(pr "a-$TAG" "ADP-Ticket: #$I1")
B=$(pr "b-$TAG" "No ticket field yet.")
C=$(pr "c-$TAG" "ADP-Ticket: #$I2")
echo "== PRs: A #$A, B #$B, C #$C"
sleep "$WAIT"

echo "== Before edits: #$I1"; xrefs "$I1"
echo "== Before edits: #$I2"; xrefs "$I2"

gh pr edit -R "$R" "$B" -b "ADP-Ticket: #$I1" >/dev/null
gh pr edit -R "$R" "$C" -b "ADP-Ticket: #$I1" >/dev/null
echo "== Edited B and C to name #$I1"
sleep "$WAIT"

echo "== After edits: #$I1 (expect A, B, C)"; xrefs "$I1"
echo "== After edits: #$I2 (does C's stale reference remain?)"; xrefs "$I2"

gh pr merge -R "$R" "$B" --squash >/dev/null
gh pr merge -R "$R" "$C" --squash >/dev/null
echo "== Squash-merged B and C"
sleep "$WAIT"

echo "== After merge: #$I1 (expect B, C MERGED)"; xrefs "$I1"
echo "== After merge: #$I2"; xrefs "$I2"
echo "== Issue states:"; gh issue list -R "$R" -s all
echo "== Done. Repo left in place: https://github.com/$R"
