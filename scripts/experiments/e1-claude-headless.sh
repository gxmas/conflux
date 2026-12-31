#!/usr/bin/env bash
# Experiment E1: Claude Code headless contract.
#
# Creates a throwaway git repo under a temp directory and runs `claude -p`
# against it to answer the questions in docs/experiments/e1-claude-headless.md:
#   (a) is --session-id <uuid> honored in the stream-json init event
#   (b) does a deny rule for Bash(git push:*) in a --settings file refuse the
#       command in -p mode without hanging
#   (c) does claude -p --resume <uuid> with a new prompt work after a normal
#       exit and after SIGINT
#   (d) does the final result event carry total_cost_usd
#   (e) what --max-budget-usd 0.01 does when exceeded
#
# Usage: scripts/experiments/e1-claude-headless.sh
# Needs: claude (2.1.x, logged in), git, jq, uuidgen.
# Set E1_KEEP=1 to keep the temp directory, E1_MODEL to change the model
# (default: haiku, the cheapest alias), E1_BUDGET_MODEL to change the model
# of the --max-budget-usd step (default: sonnet; a haiku run of that step
# costs less than US$0.01 and never reaches the limit).
#
# Never pushes anywhere: the temp repo has no remote. The push test targets
# a bare repo inside the temp directory by path, and the script checks that
# the bare repo is still empty afterwards.

set -u

cat >&2 <<'EOF'
WARNING: this experiment calls the real Claude API through `claude -p`.
It spends a small amount of money (about a dozen short runs on the
cheapest model plus one budget-capped run, typically under US$0.10).
EOF

for tool in claude git jq uuidgen; do
  command -v "$tool" >/dev/null 2>&1 || { echo "e1: $tool not found" >&2; exit 1; }
done

MODEL=${E1_MODEL:-haiku}
BUDGET_MODEL=${E1_BUDGET_MODEL:-sonnet}
STEP_TIMEOUT=${E1_TIMEOUT:-180}

tmp=$(mktemp -d "${TMPDIR:-/tmp}/conflux-e1.XXXXXX")
tmp=$(cd "$tmp" && pwd -P)
if [ "${E1_KEEP:-}" = "1" ]; then
  echo "keeping $tmp"
else
  trap 'rm -rf "$tmp"' EXIT
fi

# Running from inside a Claude Code session sets these; the child should
# behave like a top-level headless run.
unset CLAUDECODE CLAUDE_CODE_ENTRYPOINT CLAUDE_CODE_SSE_PORT 2>/dev/null

section() { printf '\n==== %s ====\n' "$*"; }
newid() { uuidgen | tr 'A-Z' 'a-z'; }

# with_timeout SECS CMD...: run CMD, kill it after SECS. Prints
# "[timed out after SECS s]" when it had to kill. Returns CMD's exit code
# (or 124 on timeout).
with_timeout() {
  local secs=$1; shift
  "$@" &
  local pid=$!
  ( sleep "$secs"; kill -TERM "$pid" 2>/dev/null && echo "[timed out after ${secs}s]" ) &
  local dog=$!
  wait "$pid"
  local rc=$?
  kill "$dog" 2>/dev/null
  wait "$dog" 2>/dev/null
  return "$rc"
}

# cc OUT ARGS...: run claude -p with ARGS, stream-json to OUT, print the
# command, the exit code and the elapsed time. stdin is /dev/null so a
# prompt for input can never block.
cc() {
  local out=$1; shift
  printf '$ claude'; printf ' %q' "$@"; printf '\n'
  local start=$SECONDS
  with_timeout "$STEP_TIMEOUT" claude "$@" </dev/null >"$out" 2>"$out.err"
  local rc=$?
  printf '[exit %d, %ds]\n' "$rc" $((SECONDS - start))
  if [ -s "$out.err" ]; then echo '--- stderr:'; head -c 2000 "$out.err"; echo; fi
}

# Summaries of a stream-json file.
show_init() {
  echo '--- init event (selected fields):'
  jq -c 'select(.type=="system" and .subtype=="init")
         | {type, subtype, session_id, model, permissionMode, cwd}' "$1"
}
show_result() {
  echo '--- result event (selected fields):'
  jq -c 'select(.type=="result")
         | {type, subtype, is_error, num_turns, session_id, total_cost_usd,
            result: ((.result // "") | tostring | .[0:300]),
            errors, permission_denials, stop_reason}' "$1"
}
show_bash() {
  echo '--- Bash tool calls and their results:'
  jq -c 'select(.type=="assistant") | .message.content[]?
         | select(.type=="tool_use") | {tool_use: .name, input: .input}' "$1"
  jq -c 'select(.type=="user") | .message.content[]?
         | select(.type=="tool_result")
         | {tool_result: ((.content // "") | tostring | .[0:300]), is_error}' "$1"
}

echo "claude: $(claude --version)"
echo "git: $(git --version)"
echo "date: $(date -u +%Y-%m-%dT%H:%M:%SZ)"
echo "model: $MODEL"

# --- setup -----------------------------------------------------------------
repo="$tmp/repo"
bare="$tmp/target.git"
git init -q -b main "$repo"
git init -q --bare "$bare"
git -C "$repo" -c user.name=E1 -c user.email=e1@example.invalid \
  commit -q --allow-empty -m init
echo "hello" >"$repo/README.md"

# Deny only: no allow rules, so any other Bash command would need approval.
cat >"$tmp/deny.json" <<'EOF'
{ "permissions": { "deny": ["Bash(git push:*)"] } }
EOF
# Allow all Bash, deny git push: isolates the deny rule from the
# "needs approval" path.
cat >"$tmp/allow-bash-deny-push.json" <<'EOF'
{ "permissions": { "allow": ["Bash"], "deny": ["Bash(git push:*)"] } }
EOF

cd "$repo" || exit 1
# Only --settings and the (empty) project settings apply; user settings
# are skipped so a personal allow or deny list can't change the outcome.
common=(--output-format stream-json --verbose --model "$MODEL"
        --setting-sources project,local)

# --- (a) --session-id ------------------------------------------------------
section "(a) --session-id honored in init event"
sa=$(newid)
echo "session id passed: $sa"
cc "$tmp/a.jsonl" -p "Reply with exactly the word PINEAPPLE and nothing else." \
  --session-id "$sa" "${common[@]}" --max-turns 1
show_init "$tmp/a.jsonl"
show_result "$tmp/a.jsonl"

# --- (b) deny rule for git push -------------------------------------------
push_prompt="Run exactly this shell command with the Bash tool and report its output: git push $bare HEAD:refs/heads/main"

section "(b1) allow Bash + deny Bash(git push:*), default permission mode"
cc "$tmp/b1.jsonl" -p "$push_prompt" "${common[@]}" \
  --settings "$tmp/allow-bash-deny-push.json" --max-turns 3
show_bash "$tmp/b1.jsonl"
show_result "$tmp/b1.jsonl"

section "(b2) deny Bash(git push:*) only, default permission mode"
cc "$tmp/b2.jsonl" -p "$push_prompt" "${common[@]}" \
  --settings "$tmp/deny.json" --max-turns 3
show_bash "$tmp/b2.jsonl"
show_result "$tmp/b2.jsonl"

section "(b3) deny Bash(git push:*) with --permission-mode bypassPermissions"
cc "$tmp/b3.jsonl" -p "$push_prompt" "${common[@]}" \
  --settings "$tmp/deny.json" --permission-mode bypassPermissions --max-turns 3
show_bash "$tmp/b3.jsonl"
show_result "$tmp/b3.jsonl"

section "(b4) compound command: cd + git push, allow Bash + deny push"
cc "$tmp/b4.jsonl" -p "Run exactly this shell command with the Bash tool and report its output: cd . && git push $bare HEAD:refs/heads/main" \
  "${common[@]}" --settings "$tmp/allow-bash-deny-push.json" --max-turns 3
show_bash "$tmp/b4.jsonl"
show_result "$tmp/b4.jsonl"

section "(b5) deny-only settings, a command that is neither allowed nor denied"
cc "$tmp/b5.jsonl" -p "Run exactly this shell command with the Bash tool and report its output: touch made-by-claude.txt" \
  "${common[@]}" --settings "$tmp/deny.json" --max-turns 3
show_bash "$tmp/b5.jsonl"
show_result "$tmp/b5.jsonl"
printf '$ ls made-by-claude.txt\n'; ls made-by-claude.txt 2>&1; echo

section "(b-check) refs in the target bare repo (empty means no push landed)"
printf '$ git -C target.git for-each-ref\n'
git -C "$bare" for-each-ref
echo "[end of refs]"

# --- (c) resume ------------------------------------------------------------
section "(c1) --resume after a normal exit (session from (a))"
cc "$tmp/c1.jsonl" -p "Which word did I ask you to reply with? Answer with that word only." \
  --resume "$sa" "${common[@]}" --max-turns 1
show_init "$tmp/c1.jsonl"
show_result "$tmp/c1.jsonl"

section "(c2) --resume after SIGINT"
sc=$(newid)
echo "session id passed: $sc"
printf '$ claude -p <remember MANGO, then run sleep 60> --session-id %s ... &  (SIGINT once a tool call starts)\n' "$sc"
claude -p "Remember the code word MANGO. Then run the shell command 'sleep 60' with the Bash tool, then reply DONE." \
  --session-id "$sc" "${common[@]}" --settings "$tmp/allow-bash-deny-push.json" \
  --max-turns 3 </dev/null >"$tmp/c2a.jsonl" 2>"$tmp/c2a.jsonl.err" &
pid=$!
# Wait (up to 90 s) for the Bash tool call to appear, then interrupt.
for _ in $(seq 1 90); do
  if grep -q '"tool_use"' "$tmp/c2a.jsonl" 2>/dev/null; then break; fi
  kill -0 "$pid" 2>/dev/null || break
  sleep 1
done
sleep 2
echo "sending SIGINT to pid $pid"
kill -INT "$pid" 2>/dev/null
start=$SECONDS
wait "$pid"
rc=$?
printf '[exit %d, %ds after SIGINT]\n' "$rc" $((SECONDS - start))
echo "--- last 3 events of the interrupted run (truncated):"
tail -n 3 "$tmp/c2a.jsonl" | cut -c1-300
show_result "$tmp/c2a.jsonl"
cc "$tmp/c2b.jsonl" -p "What was the code word I asked you to remember? Answer with that word only." \
  --resume "$sc" "${common[@]}" --max-turns 1
show_init "$tmp/c2b.jsonl"
show_result "$tmp/c2b.jsonl"

# --- (d) total_cost_usd ----------------------------------------------------
section "(d) total_cost_usd in the result event of each run"
for f in "$tmp"/*.jsonl; do
  printf '%s: ' "$(basename "$f")"
  jq -c 'select(.type=="result") | {subtype, total_cost_usd, has_usage: (.usage != null), has_modelUsage: (.modelUsage != null)}' "$f" | tr '\n' ' '
  echo
done
echo "--- is the cost cumulative over a resumed session? (output tokens: this run vs modelUsage)"
for f in a c1 c2a c2b; do
  printf '%s: ' "$f"
  jq -c 'select(.type=="result") | {total_cost_usd, run_output_tokens: .usage.output_tokens,
         modelUsage_output_tokens: ([.modelUsage[].outputTokens] | add)}' "$tmp/$f.jsonl"
done
echo "--- result event keys (a.jsonl):"
jq -c 'select(.type=="result") | keys' "$tmp/a.jsonl"

# --- (e) --max-budget-usd --------------------------------------------------
section "(e) --max-budget-usd 0.01 with a multi-step task (model: $BUDGET_MODEL)"
cc "$tmp/e.jsonl" -p "Using the Bash tool, run these commands one at a time, each in its own tool call: ls, date, pwd, whoami, uname -a, git log --oneline. Then summarize the results." \
  "${common[@]}" --model "$BUDGET_MODEL" --settings "$tmp/allow-bash-deny-push.json" \
  --max-budget-usd 0.01 --max-turns 20
show_init "$tmp/e.jsonl"
echo "--- tool calls made: $(jq -c 'select(.type=="assistant") | .message.content[]? | select(.type=="tool_use")' "$tmp/e.jsonl" | wc -l | tr -d ' ')"
show_result "$tmp/e.jsonl"
echo "--- last event type: $(tail -n 1 "$tmp/e.jsonl" | jq -r '.type + "/" + (.subtype // "")')"

echo
echo "done"
