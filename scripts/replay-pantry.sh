#!/usr/bin/env bash
# Replays the Pantry 0.8 unit (testdata/units/pantry-0.8) with Conflux in a
# throwaway setup, then prints the numbers docs/replay-pantry-0.8.md records.
#
# Everything lives in one new temp dir, printed at the start and kept at the
# end: a clone of the Pantry repo at the replay base with no remote, the
# engine config (clone mapping, agent, repo profile override), the Conflux
# home and a copy of the unit folder. The source Pantry clone is only read.
#
# Environment:
#   PANTRY_SRC     the Pantry clone to copy (default ~/Perso/github/gxmas/pantry)
#   CONFLUX_AGENT  the agent adapter (default claude). With fake-noop this is
#                  a dry run: it stops at the first agent start, cancels the
#                  run and exits 0.
#
# Exit status: 0 when the unit completes and its final full suite passes (or
# the dry run reaches the first agent start), 1 otherwise.
set -euo pipefail

readonly REPLAY_BASE=9bf18b7  # merge base of main and release-0.8 in Pantry
readonly TRIAL_RESULT=e4b6419 # release-0.8 at the end of the trial
readonly TRIAL_REF=refs/replay/trial
readonly UNIT_BRANCH=release-0.8
readonly FULL_SUITE="cabal test all"
readonly DRY_RUN_AGENT=fake-noop
readonly POLL_SECONDS=30
readonly DRY_RUN_TIMEOUT_SECONDS=300

conflux_repo=$(cd "$(dirname "$0")/.." && pwd)
pantry_src=${PANTRY_SRC:-$HOME/Perso/github/gxmas/pantry}
agent=${CONFLUX_AGENT:-claude}

die() {
  echo "replay-pantry: $*" >&2
  exit 1
}

git -C "$pantry_src" cat-file -e "$REPLAY_BASE^{commit}" 2>/dev/null ||
  die "$pantry_src has no commit $REPLAY_BASE"
git -C "$pantry_src" cat-file -e "$TRIAL_RESULT^{commit}" 2>/dev/null ||
  die "$pantry_src has no commit $TRIAL_RESULT"

tmp=${TMPDIR:-/tmp}
work=$(mktemp -d "${tmp%/}/replay-pantry.XXXXXX")
clone=$work/pantry
unit=$work/pantry-0.8 # the folder name is the unit name
export XDG_CONFIG_HOME=$work/config
export CONFLUX_HOME=$work/home
conflux=$work/bin/conflux

echo "replay-pantry: working in $work (agent: $agent)"

# The clone: local branch main at the replay base, the trial's result under
# $TRIAL_REF for the final diff, and no remote, so nothing can be pushed.
git clone --quiet --no-hardlinks "$pantry_src" "$clone"
git -C "$clone" checkout --quiet --detach
git -C "$clone" branch --quiet --force main "$REPLAY_BASE"
git -C "$clone" checkout --quiet main
git -C "$clone" update-ref "$TRIAL_REF" "$TRIAL_RESULT"
git -C "$clone" remote remove origin
for branch in $(git -C "$clone" for-each-ref --format='%(refname:short)' refs/heads); do
  [ "$branch" = main ] || git -C "$clone" branch --quiet --delete --force "$branch"
done

mkdir -p "$XDG_CONFIG_HOME/conflux/repos" "$CONFLUX_HOME" "$work/bin"
cat >"$XDG_CONFIG_HOME/conflux/config.yaml" <<EOF
clones:
  github.com/gxmas/pantry: $clone
agent: $agent
EOF

# The repo profile override, named after the unit's repo key. Each scope
# entry maps a module and its specs to hspec --match patterns; any other
# changed file runs the full suite.
cat >"$XDG_CONFIG_HOME/conflux/repos/pantry.yaml" <<EOF
version: 1
build: "cabal build all"
test:
  full: "$FULL_SUITE"
  scoped: "cabal test spec --test-options='{targets}'"
  scope:
    - paths: [src/Pantry/Agent.hs, test/Pantry/Agent*.hs, test/Pantry/*AgentSpec.hs]
      targets: ["--match=Agent/"]
    - paths: [src/Pantry/Catalog.hs]
      targets: ["--match=Pantry.Catalogs/", "--match=Pantry.Validate", "--match=Pantry.Entries/"]
    - paths: [src/Pantry/Catalogs.hs, test/Pantry/CatalogsSpec.hs]
      targets: ["--match=Pantry.Catalogs/"]
    - paths: [src/Pantry/Cli.hs, test/Pantry/*CliSpec.hs]
      targets: ["--match=Cli/"]
    - paths: [src/Pantry/Color.hs, test/Pantry/ColorSpec.hs]
      targets: ["--match=Pantry.Color/", "--match=Pantry.Entries/", "--match=Pantry.Cli/"]
    - paths: [src/Pantry/Diagnostic.hs]
      targets: ["--match=Pantry.Validate"]
    - paths: [src/Pantry/Entries.hs, test/Pantry/EntriesSpec.hs]
      targets: ["--match=Pantry.Entries/", "--match=Pantry.Cli/"]
    - paths: [src/Pantry/Hook.hs, test/Pantry/Hook*.hs, test/Pantry/*HookSpec.hs]
      targets: ["--match=Hook/"]
    - paths: [src/Pantry/Install.hs, test/Pantry/Install*.hs]
      targets: ["--match=Pantry.Install"]
    - paths: [src/Pantry/Site.hs, test/Pantry/SiteSpec.hs]
      targets: ["--match=Pantry.Site/"]
    - paths: [src/Pantry/Skill.hs, test/Pantry/ValidateSkillSpec.hs]
      targets: ["--match=Pantry.ValidateSkill/", "--match=Pantry.Install/"]
    - paths: [src/Pantry/Store.hs, test/Pantry/StoreSpec.hs, test/Pantry/DriftSpec.hs]
      targets: ["--match=Pantry.Store/", "--match=Pantry.Drift/"]
    - paths: [src/Pantry/Subscriptions.hs, test/Pantry/SubscriptionsSpec.hs]
      targets: ["--match=Pantry.Subscriptions/"]
    - paths: [src/Pantry/Upgrade.hs, test/Pantry/Upgrade*.hs]
      targets: ["--match=Pantry.Upgrade"]
    - paths: [src/Pantry/Validate.hs, test/Pantry/Validate*.hs]
      targets: ["--match=Pantry.Validate"]
    - paths: [docs/**, README.md]
      targets: ["--match=Pantry.Cli/"]
merge_test: full
owned_files:
  - path: CHANGELOG.md
    handler: changelog
    heading: Unreleased
caches: ["~/.cabal/store"]
warm:
  copy: [dist-newstyle]
network: [hackage.haskell.org]
EOF

cp -R "$conflux_repo/testdata/units/pantry-0.8" "$unit"
(cd "$conflux_repo" && go build -o "$conflux" ./cmd/conflux)

"$conflux" serve 2>"$work/engine.log" &
engine_pid=$!
trap 'kill "$engine_pid" 2>/dev/null || true' EXIT

started=$SECONDS
run_id=$("$conflux" start --json "$unit" | sed -n 's/.*"run_id": *"\([^"]*\)".*/\1/p')
[ -n "$run_id" ] || die "start printed no run ID"
events=$CONFLUX_HOME/runs/$run_id/events.jsonl

cat <<EOF
replay-pantry: started run $run_id
  To follow it or answer questions from another shell:
    export XDG_CONFIG_HOME=$XDG_CONFIG_HOME CONFLUX_HOME=$CONFLUX_HOME
    $conflux status --follow $run_id
EOF

count() { grep -c "\"type\":\"$1\"" "$events" || true; }

if [ "$agent" = "$DRY_RUN_AGENT" ]; then
  until [ "$(count item.started)" -gt 0 ]; do
    [ $((SECONDS - started)) -lt "$DRY_RUN_TIMEOUT_SECONDS" ] ||
      die "no agent started within ${DRY_RUN_TIMEOUT_SECONDS}s (see $work/engine.log)"
    sleep 1
  done
  "$conflux" status "$run_id"
  "$conflux" cancel "$run_id" >/dev/null
  echo "replay-pantry: dry run reached the first agent start in $((SECONDS - started))s; run cancelled"
  exit 0
fi

until [ "$(count unit.complete)" -gt 0 ] || [ "$(count unit.cancelled)" -gt 0 ]; do
  sleep "$POLL_SECONDS"
done
elapsed=$((SECONDS - started))

report=$("$conflux" status --report "$run_id")
final_check=$(sed -n 's/^- Final check: //p' <<<"$report")
cost=$(sed -n 's/^- Cost: //p' <<<"$report")
# Full suite runs: merge and verify checks running the full command, plus
# one per final check (its checks are not logged as events).
full_runs=$(($(grep -c "\"type\":\"check.started\".*\"command\":\"$FULL_SUITE\"" "$events" || true) + $(count final_check.started)))

cat <<EOF

Run:               $run_id
Items merged:      $(count item.merged)
Final full suite:  $final_check
Full suite runs:   $full_runs
Questions asked:   $(count question.asked)
Total time:        $((elapsed / 3600))h $((elapsed % 3600 / 60))m $((elapsed % 60))s
Total cost:        $cost
Report:            $CONFLUX_HOME/runs/$run_id/report.md
Unit branch:       $clone ($UNIT_BRANCH)

git diff --stat $UNIT_BRANCH $TRIAL_RESULT:
EOF
git -C "$clone" diff --stat "$UNIT_BRANCH" "$TRIAL_REF"

[ "$(count unit.complete)" -gt 0 ] && [ "$final_check" = passed ]
