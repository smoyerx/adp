#!/usr/bin/env bash
# ADP deferred tests on the (now public) scratch repo:
#  1. A required check gates on its LATEST run for the head SHA:
#     pass after earlier failures -> mergeable; fail after a pass -> blocked.
#  2. Editing a MERGED PR's description to name an issue records a
#     cross-reference on that issue.
set -euo pipefail
OWNER=${OWNER:-smoyerx}; NAME=${NAME:-adp-scratch}; R="$OWNER/$NAME"
PR=${PR:-6}
BR=$(gh pr view -R "$R" "$PR" --json headRefName -q .headRefName)

latest() {  # wait for no pending runs on the branch, then show the latest run and merge state
  sleep 8
  for _ in $(seq 60); do
    p=$(gh run list -R "$R" -b "$BR" -w adp-check --json status -q '[.[]|select(.status!="completed")]|length')
    [ "$p" = 0 ] && break; sleep 5
  done
  sleep 5   # let mergeStateStatus settle
  gh run list -R "$R" -b "$BR" -w adp-check -L 1 --json conclusion,createdAt -q '.[]|"  latest run: \(.conclusion) at \(.createdAt)"'
  gh pr view -R "$R" "$PR" --json mergeStateStatus -q '"  mergeStateStatus: \(.mergeStateStatus)"'
}
try_merge() {
  if out=$(gh pr merge -R "$R" "$PR" --squash 2>&1); then echo "  merge: SUCCEEDED"; else echo "  merge: REFUSED: $out" | head -3; fi
}

echo "=== Test 1: required check gates on the latest run"
gh api -X POST "repos/$R/rulesets" --input - >/dev/null <<'EOF'
{ "name": "require adp-check", "target": "branch", "enforcement": "active",
  "conditions": { "ref_name": { "include": ["~DEFAULT_BRANCH"], "exclude": [] } },
  "rules": [ { "type": "required_status_checks", "parameters": {
      "strict_required_status_checks_policy": false,
      "required_status_checks": [ { "context": "adp-check" } ] } } ],
  "bypass_actors": [] }
EOF
echo "ruleset created; rulesets now:"
gh api "repos/$R/rulesets" -q '.[]|"  \(.id) \(.name) \(.enforcement)"'

echo "-- current state (latest run failed: duplicate field):"
latest; try_merge

gh pr edit -R "$R" "$PR" -b "ADP-Ticket: #1" >/dev/null
echo "-- edited to a valid field (earlier runs on this SHA failed; expect CLEAN):"
latest

gh pr edit -R "$R" "$PR" -b "ADP-Ticket: banana" >/dev/null
echo "-- edited to an invalid field after a pass (expect BLOCKED, merge refused):"
latest; try_merge

gh pr edit -R "$R" "$PR" -b "ADP-Ticket: #1" >/dev/null
echo "-- edited back to valid (expect CLEAN, merge succeeds):"
latest; try_merge

echo; echo "=== Test 2: editing a merged PR's description"
T=$(gh issue create -R "$R" -t "Merged-edit target" -b "Target for a merged PR's edited field." | sed 's|.*/||')
echo "new issue #$T; PR #$PR state: $(gh pr view -R "$R" "$PR" --json state -q .state)"
gh pr edit -R "$R" "$PR" -b "ADP-Ticket: #$T" >/dev/null
sleep 15
echo "-- cross-references on #$T (expect PR #$PR MERGED):"
gh api graphql -F owner="$OWNER" -F name="$NAME" -F n="$T" -f query='query($owner:String!,$name:String!,$n:Int!){repository(owner:$owner,name:$name){issue(number:$n){
  timelineItems(first:20,itemTypes:[CROSS_REFERENCED_EVENT]){nodes{... on CrossReferencedEvent{createdAt
  source{... on PullRequest{number state body}}}}}}}}' \
  -q '.data.repository.issue.timelineItems.nodes[]|"  PR #\(.source.number) \(.source.state) at=\(.createdAt) body=\(.source.body|@json)"'
echo "-- did adp-check run on the merged PR's edit?"
gh run list -R "$R" -b "$BR" -w adp-check -L 1 --json event,conclusion,createdAt -q '.[]|"  latest run: \(.conclusion) at \(.createdAt)"'
echo "=== Done. The 'require adp-check' ruleset is left in place."
