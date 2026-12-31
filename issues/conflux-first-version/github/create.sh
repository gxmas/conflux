#!/usr/bin/env bash
# Creates the Conflux first-version issues on GitHub from drafts/:
# one parent issue, 43 sub-issues, their sub-issue links and "blocked by" links,
# then reads everything back and verifies it against drafts/graph.json.
#
# Usage: ./create.sh [--dry-run]
# Needs: gh (logged in, with write access to the repo), jq, python3.
# Safe to rerun: created issue numbers are kept in state.json and reused.
set -euo pipefail

REPO="${REPO:-gxmas/conflux}"
HERE="$(cd "$(dirname "$0")" && pwd)"
DRAFTS="$HERE/drafts"
STATE="$HERE/state.json"
DRY=0; [[ "${1:-}" == "--dry-run" ]] && DRY=1

[[ -f "$STATE" ]] || echo '{}' > "$STATE"
state_get() { jq -r --arg k "$1" '.[$k] // empty' "$STATE"; }
state_set() { local tmp_file; tmp_file="$(mktemp)"; jq --arg k "$1" --argjson v "$2" '.[$k]=$v' "$STATE" > "$tmp_file" && mv "$tmp_file" "$STATE"; }

title_of() { sed -n 's/^title: "\(.*\)"$/\1/p' "$1" | head -1; }
body_of()  { awk 'BEGIN{n=0} /^---$/{n++; next} n>=2' "$1"; }

create_issue() {  # key file parent_number -> prints "number id"
  local key="$1" file="$2" parent="${3:-}" num id body title
  num="$(state_get "$key.number")"
  if [[ -n "$num" ]]; then echo "$num $(state_get "$key.id")"; return; fi
  title="$(title_of "$file")"
  body="$(body_of "$file")"
  [[ -n "$parent" ]] && body="${body//\{PARENT\}/#$parent}"
  if (( DRY )); then echo "would create: $title" >&2; echo "0 0"; return; fi
  read -r num id < <(gh api "repos/$REPO/issues" -f title="$title" -f body="$body" --jq '"\(.number) \(.id)"')
  state_set "$key.number" "$num"; state_set "$key.id" "$id"
  echo "created #$num: $title" >&2
  echo "$num $id"
}

# 1. Parent
read -r PARENT _ < <(create_issue parent "$DRAFTS/00-parent.md")

# 2. Sub-issues
declare -A NUM ID
for f in "$DRAFTS"/[0-9][0-9]-*.md; do
  [[ "$(basename "$f")" == 00-parent.md ]] && continue
  pr="$(sed -n 's/^pr: //p' "$f" | head -1)"
  read -r NUM[$pr] ID[$pr] < <(create_issue "pr$pr" "$f" "$PARENT")
done
(( DRY )) && { echo "dry run: no links created"; exit 0; }

# 3. Sub-issue links
existing_subs="$(gh api --paginate "repos/$REPO/issues/$PARENT/sub_issues" --jq '.[].number' | sort -n)"
for pr in "${!NUM[@]}"; do
  grep -qx "${NUM[$pr]}" <<<"$existing_subs" && continue
  gh api -X POST "repos/$REPO/issues/$PARENT/sub_issues" -F sub_issue_id="${ID[$pr]}" >/dev/null
  echo "linked #${NUM[$pr]} under #$PARENT" >&2
done

# 4. "Blocked by" links
for pr in "${!NUM[@]}"; do
  existing_deps="$(gh api --paginate "repos/$REPO/issues/${NUM[$pr]}/dependencies/blocked_by" --jq '.[].number' | sort -n)"
  for dep in $(jq -r --arg k "$pr" '.[$k][]' "$DRAFTS/graph.json"); do
    grep -qx "${NUM[$dep]}" <<<"$existing_deps" && continue
    gh api -X POST "repos/$REPO/issues/${NUM[$pr]}/dependencies/blocked_by" -F issue_id="${ID[$dep]}" >/dev/null
    echo "#${NUM[$pr]} blocked by #${NUM[$dep]}" >&2
  done
done

# 5. Verify by reading back
python3 -I - "$REPO" "$PARENT" "$STATE" "$DRAFTS/graph.json" <<'PY'
import json, subprocess, sys
repo, parent, state_path, graph_path = sys.argv[1:]
state, graph = json.load(open(state_path)), json.load(open(graph_path))
issue_of = {pr: state[f"pr{pr}.number"] for pr in graph}
pr_of = {v: k for k, v in issue_of.items()}
def api(path):
    out = subprocess.run(["gh", "api", "--paginate", path, "--jq", ".[].number"],
                         check=True, capture_output=True, text=True).stdout.split()
    return {int(x) for x in out}
errors = []
subs = api(f"repos/{repo}/issues/{parent}/sub_issues")
if subs != set(issue_of.values()):
    errors.append(f"sub-issues differ: missing {sorted(set(issue_of.values()) - subs)}, extra {sorted(subs - set(issue_of.values()))}")
live = {}
for pr, issue in issue_of.items():
    got = {pr_of.get(x, f"#{x}") for x in api(f"repos/{repo}/issues/{issue}/dependencies/blocked_by")}
    want = {str(d) for d in graph[pr]}
    if got != want:
        errors.append(f"PR {pr} (#{issue}) blocked by {sorted(got)}, expected {sorted(want)}")
    live[pr] = got
seen, stack = set(), set()
def visit(pr):
    if pr in stack: errors.append(f"cycle through PR {pr}"); return
    if pr in seen: return
    stack.add(pr); [visit(dep) for dep in live[pr] if dep in live]; stack.discard(pr); seen.add(pr)
for pr in live: visit(pr)
if errors:
    print("VERIFY FAILED"); print("\n".join(errors)); sys.exit(1)
edges = sum(len(v) for v in live.values())
print(f"verified: #{parent} has {len(subs)} sub-issues, {edges} blocked-by links, no cycles")
PY
