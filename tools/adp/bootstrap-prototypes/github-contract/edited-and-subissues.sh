#!/usr/bin/env bash
# ADP walking-skeleton tests, part 2, on an existing scratch repo:
#  1. Does a pull_request workflow re-run when a PR's description is edited
#     (the `edited` event), so an invalid ADP-Ticket: field can't be edited in
#     after the check passes?
#  2. Sub-issues and blocked-by dependencies through gh and GraphQL.
set -euo pipefail

OWNER=${OWNER:-smoyerx}
NAME=${NAME:-adp-scratch}
R="$OWNER/$NAME"
WORK=$(mktemp -d)
TAG=$(date +%s)

git clone -q "git@github.com:$R.git" "$WORK/repo" 2>/dev/null
cd "$WORK/repo"

########## Test 1: the `edited` event ##########
echo "=== Test 1: pull_request 'edited' re-runs the check"
mkdir -p .github/workflows
cat > .github/workflows/adp-check.yml <<'EOF'
name: adp-check
on:
  pull_request:
    types: [opened, edited, synchronize, reopened]
jobs:
  adp-check:
    runs-on: ubuntu-latest
    steps:
      - name: Check ADP-Ticket field
        env:
          BODY: ${{ github.event.pull_request.body }}
          ACTION: ${{ github.event.action }}
        run: |
          echo "event action: $ACTION"
          printf 'body: %s\n' "$BODY"
          n=$(printf '%s\n' "$BODY" | grep -ciE '^ADP-Ticket:' || true)
          ok=$(printf '%s\n' "$BODY" | grep -ciE '^ADP-Ticket: *(#[1-9][0-9]*|none) *$' || true)
          if [ "$n" = 1 ] && [ "$ok" = 1 ]; then echo PASS; else echo "FAIL: lines=$n valid=$ok"; exit 1; fi
EOF
if ! git diff --quiet HEAD -- .github 2>/dev/null || [ -n "$(git status --porcelain .github)" ]; then
  git add .github && git commit -q -m "Add adp-check test workflow" && git push -q origin HEAD:main
  echo "pushed workflow to main"
fi

git switch -q -c "d-$TAG"
echo d > "d-$TAG.txt"; git add .; git commit -q -m "Add d"; git push -q -u origin "d-$TAG" 2>/dev/null
D=$(gh pr create -R "$R" -B main -H "d-$TAG" -t "Test d-$TAG" -b "ADP-Ticket: banana" | sed 's|.*/||')
echo "PR D #$D opened with an invalid field"

runs() {  # wait until no run for the branch is pending, then list them
  for _ in $(seq 60); do
    pending=$(gh run list -R "$R" -b "d-$TAG" -w adp-check --json status \
      -q '[.[]|select(.status!="completed")]|length')
    [ "$pending" = 0 ] && [ "$(gh run list -R "$R" -b "d-$TAG" -w adp-check --json status -q length)" -ge "$1" ] && break
    sleep 5
  done
  gh run list -R "$R" -b "d-$TAG" -w adp-check --json event,conclusion,createdAt,headSha \
    -q 'sort_by(.createdAt)[]|"  run event=\(.event) conclusion=\(.conclusion) sha=\(.headSha[:7]) at=\(.createdAt)"'
  gh pr view -R "$R" "$D" --json statusCheckRollup \
    -q '.statusCheckRollup[]|"  rollup: \(.name) \(.conclusion)"'
}
sleep 10; echo "-- after open (expect 1 failure):"; runs 1

gh pr edit -R "$R" "$D" -b "ADP-Ticket: #1" >/dev/null
sleep 10; echo "-- after editing to a valid field (expect a 2nd run, success, rollup success):"; runs 2

gh pr edit -R "$R" "$D" -b "ADP-Ticket: #1
ADP-Ticket: #2" >/dev/null
sleep 10; echo "-- after editing in a duplicate field (expect a 3rd run, failure, rollup failure):"; runs 3

gh pr edit -R "$R" "$D" -t "Retitled d-$TAG" >/dev/null
sleep 10; echo "-- after a title-only edit (does it re-run?):"; runs 3

########## Test 2: sub-issues and dependencies ##########
echo; echo "=== Test 2: sub-issues and blocked-by"
gh label create adp:change -R "$R" -c 5319e7 -d "ADP change ticket" 2>/dev/null || true
P=$(gh issue create -R "$R" -t "Change $TAG" -b "Change ticket." -l adp:change | sed 's|.*/||')
Q=$(gh issue create -R "$R" -t "Other change $TAG" -b "Another parent." -l adp:change | sed 's|.*/||')
S1=$(gh issue create -R "$R" -t "S1 $TAG" -b "ADP-Slice: S1" --parent "$P" | sed 's|.*/||')
S2=$(gh issue create -R "$R" -t "S2 $TAG" -b "ADP-Slice: S2" --parent "$P" --blocked-by "$S1" | sed 's|.*/||')
echo "change #$P, other #$Q, slices S1 #$S1, S2 #$S2 (S2 blocked by S1)"

# gh's JSON for these fields is {nodes, totalCount}, not a bare array.
echo "-- gh issue view parent:"
gh issue view -R "$R" "$P" --json subIssues,subIssuesSummary \
  -q '"  subIssues: \([.subIssues.nodes[]|.number])  summary: \(.subIssuesSummary)"'
echo "-- gh issue view S2:"
gh issue view -R "$R" "$S2" --json parent,blockedBy \
  -q '"  parent: \(.parent.number)  blockedBy: \([.blockedBy.nodes[]|.number])"'

# Observed 2026-11-08: gh does NOT error here; it silently moves S1 to Q.
echo "-- gh: add S1 (already under P) as a sub-issue of Q:"
gh issue edit -R "$R" "$Q" --add-sub-issue "$S1" 2>&1 | sed 's/^/  /' || true
gh issue view -R "$R" "$S1" --json parent -q '"  S1 parent now: \(.parent.number) (P is #'"$P"')"'

# The API itself enforces one parent unless replaceParent is set.
id() { gh issue view -R "$R" "$1" --json id -q .id; }
M='mutation($p:ID!,$s:ID!,$r:Boolean!){addSubIssue(input:{issueId:$p,subIssueId:$s,replaceParent:$r}){subIssue{number parent{number}}}}'
echo "-- GraphQL addSubIssue S1 -> P, replaceParent=false (expect 'Sub issue may only have one parent'):"
gh api graphql -F p="$(id "$P")" -F s="$(id "$S1")" -F r=false -f query="$M" 2>&1 | sed 's/^/  /' || true
echo "-- replaceParent=true (moves S1 back to P):"
gh api graphql -F p="$(id "$P")" -F s="$(id "$S1")" -F r=true -f query="$M" -q '.data.addSubIssue.subIssue' | sed 's/^/  /'
echo "-- REST POST sub_issues S1 -> Q, no replace_parent (expect 422):"
gh api -X POST "repos/$R/issues/$Q/sub_issues" -F sub_issue_id="$(gh api "repos/$R/issues/$S1" -q .id)" 2>&1 | head -c 200 | sed 's/^/  /' || true
echo
gh issue view -R "$R" "$S1" --json parent -q '"  S1 parent now: \(.parent.number)"'

echo "-- close S1, then re-read S2's blockers and the parent's sub-issues:"
gh issue close -R "$R" "$S1" >/dev/null
gh issue view -R "$R" "$S2" --json blockedBy -q '"  S2 blockedBy: \([.blockedBy.nodes[]|"#\(.number) \(.state)"])"'
gh issue view -R "$R" "$P" --json subIssues,subIssuesSummary \
  -q '"  P subIssues: \([.subIssues.nodes[]|"#\(.number) \(.state)"])  summary: \(.subIssuesSummary)"'

echo "-- one GraphQL query: labeled change tickets with sub-issues, bodies, blockers:"
gh api graphql -F owner="$OWNER" -F name="$NAME" -f query='
  query($owner:String!,$name:String!){ repository(owner:$owner,name:$name){
    issues(first:20, labels:["adp:change"], states:OPEN){ nodes{ number
      subIssues(first:50){ nodes{ number state stateReason body
        labels(first:5){nodes{name}}
        parent{number}
        blockedBy(first:10){nodes{number state}} } } } } } }' \
  -q '.data.repository.issues.nodes[] | select(.number=='"$P"') | .subIssues.nodes[]
      | "  #\(.number) \(.state)/\(.stateReason) body=\(.body|@json) labels=\([.labels.nodes[].name]) parent=\(.parent.number) blockedBy=\([.blockedBy.nodes[]|"#\(.number):\(.state)"])"'

echo; echo "=== Done. Left in place in https://github.com/$R: PR #$D, issues #$P #$Q #$S1 #$S2, workflow on main."
