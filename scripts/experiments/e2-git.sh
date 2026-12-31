#!/usr/bin/env bash
# Experiment E2: git mechanics.
#
# Builds throwaway repos under a temp directory and prints what git does for
# each question in docs/experiments/e2-git.md:
#   (a) git merge-tree --write-tree: output and exit code, clean and conflict,
#       with and without --name-only
#   (b) does git commit-tree run pre-commit / commit-msg hooks
#   (c) does git merge --no-ff -m in a linked worktree run those hooks
#       (plus: merge --no-commit followed by git commit)
#   (d) git update-ref refs/heads/x NEW OLD with a stale OLD
#   (e) git worktree add --detach and git worktree list --porcelain
#   (f) copy-on-write copy of a directory between worktrees
#
# Usage: scripts/experiments/e2-git.sh
# Touches nothing outside its temp directory, which it removes on exit.
# Set E2_KEEP=1 to keep the temp directory.

set -u

# --- git version check (>= 2.38 for merge-tree --write-tree) ---------------
ver=$(git --version | sed -E 's/^git version ([0-9]+)\.([0-9]+).*/\1 \2/')
major=${ver% *}
minor=${ver#* }
if [ "$major" -lt 2 ] || { [ "$major" -eq 2 ] && [ "$minor" -lt 38 ]; }; then
  echo "e2-git: git >= 2.38 is required (found: $(git --version))" >&2
  exit 1
fi

tmp=$(mktemp -d "${TMPDIR:-/tmp}/conflux-e2.XXXXXX")
tmp=$(cd "$tmp" && pwd -P)
if [ "${E2_KEEP:-}" = "1" ]; then
  echo "keeping $tmp"
else
  trap 'rm -rf "$tmp"' EXIT
fi

# Isolate from the user's git config and hooks.
export HOME="$tmp/home"
mkdir -p "$HOME"
export GIT_CONFIG_NOSYSTEM=1
export GIT_CONFIG_GLOBAL="$HOME/.gitconfig"
export GIT_TERMINAL_PROMPT=0
git config --global user.name "E2"
git config --global user.email "e2@example.invalid"
git config --global init.defaultBranch main
git config --global advice.detachedHead false

section() { printf '\n==== %s ====\n' "$*"; }
# run CMD...: print the command, its combined output, and its exit code.
run() {
  printf '$ %s\n' "$*"
  out=$("$@" 2>&1)
  rc=$?
  [ -n "$out" ] && printf '%s\n' "$out"
  printf '[exit %d]\n' "$rc"
  return 0
}

echo "git: $(git --version)"
echo "os: $(uname -sr)"
echo "date: $(date -u +%Y-%m-%dT%H:%M:%SZ)"

# --- base repo --------------------------------------------------------------
repo="$tmp/repo"
git init -q "$repo"
cd "$repo" || exit 1
printf 'line1\nline2\nline3\n' > a.txt
printf 'b\n' > b.txt
git add . && git commit -q -m base
base=$(git rev-parse HEAD)

# Clean pair: left edits a.txt, right adds c.txt.
git checkout -q -b clean-left "$base"
printf 'line1 left\nline2\nline3\n' > a.txt
git commit -q -am "left edits a"
git checkout -q -b clean-right "$base"
printf 'c\n' > c.txt
git add c.txt && git commit -q -m "right adds c"

# Conflict pair: both edit line 2 of a.txt; also right adds d.txt cleanly.
git checkout -q -b conf-left "$base"
printf 'line1\nline2 LEFT\nline3\n' > a.txt
git commit -q -am "left line2"
git checkout -q -b conf-right "$base"
printf 'line1\nline2 RIGHT\nline3\n' > a.txt
printf 'd\n' > d.txt
git add . && git commit -q -m "right line2 + d"
git checkout -q main

# --- (a) merge-tree --------------------------------------------------------
section "(a) git merge-tree --write-tree"
echo "-- clean merge"
run git merge-tree --write-tree clean-left clean-right
echo "-- clean merge, --name-only"
run git merge-tree --write-tree --name-only clean-left clean-right
echo "-- conflict"
run git merge-tree --write-tree conf-left conf-right
echo "-- conflict, --name-only"
run git merge-tree --write-tree --name-only conf-left conf-right
echo "-- conflict, --name-only --no-messages"
run git merge-tree --write-tree --name-only --no-messages conf-left conf-right
echo "-- conflict, -z --name-only --no-messages (NUL shown as \\0)"
printf '$ git merge-tree --write-tree -z --name-only --no-messages conf-left conf-right\n'
git merge-tree --write-tree -z --name-only --no-messages conf-left conf-right | od -c | sed 's/^/    /'
echo "-- unknown ref (error case)"
printf '$ git merge-tree --write-tree conf-left no-such-branch  (stdout and stderr apart)\n'
so=$(git merge-tree --write-tree conf-left no-such-branch 2>"$tmp/stderr"); rc=$?
printf 'stdout: [%s]\nstderr: [%s]\n[exit %d]\n' "$so" "$(cat "$tmp/stderr")" "$rc"
echo "-- worktree and index untouched? (status after merge-tree)"
run git status --porcelain

# --- hooks -----------------------------------------------------------------
# Each hook appends its name to $repo/.git/hook.log (common dir, shared by
# all linked worktrees).
hooklog="$repo/.git/hook.log"
for h in pre-commit pre-merge-commit prepare-commit-msg commit-msg post-commit post-merge; do
  cat > "$repo/.git/hooks/$h" <<EOF
#!/bin/sh
echo "$h" >> "$hooklog"
exit 0
EOF
  chmod +x "$repo/.git/hooks/$h"
done
show_hooks() {
  if [ -s "$hooklog" ]; then
    echo "hooks run: $(tr '\n' ' ' < "$hooklog")"
  else
    echo "hooks run: (none)"
  fi
  : > "$hooklog"
}
: > "$hooklog"

section "(b) git commit-tree and hooks"
tree=$(git merge-tree --write-tree clean-left clean-right)
run git commit-tree "$tree" -p clean-left -p clean-right -m "merge via commit-tree"
show_hooks
echo "-- control: git commit in the main worktree"
git checkout -q -b control main
echo x > x.txt && git add x.txt
run git commit -m "control commit"
show_hooks
git checkout -q main

section "(c) git merge --no-ff -m in a linked worktree"
wt="$tmp/wt-integrator"
git worktree add -q -b candidate "$wt" clean-left
echo "-- clean merge"
run git -C "$wt" merge --no-ff -m "Merge clean-right" clean-right
show_hooks
run git -C "$wt" log -1 --format='parents=%P subject=%s'
echo "-- conflicting merge (stops before committing)"
git -C "$wt" reset -q --hard conf-left
run git -C "$wt" merge --no-ff -m "Merge conf-right" conf-right
show_hooks
run git -C "$wt" rev-parse -q --verify MERGE_HEAD
echo "-- resolve and git commit to conclude the merge"
printf 'line1\nline2 BOTH\nline3\n' > "$wt/a.txt"
git -C "$wt" add a.txt
run git -C "$wt" commit --no-edit
show_hooks
run git -C "$wt" log -1 --format='parents=%P subject=%s'
echo "-- clean merge with --no-commit, then git commit -m"
git -C "$wt" reset -q --hard clean-left
run git -C "$wt" merge --no-ff --no-commit clean-right
show_hooks
run git -C "$wt" commit -m "Merge clean-right (no-commit + commit)"
show_hooks
run git -C "$wt" log -1 --format='parents=%P subject=%s'
echo "-- a failing pre-merge-commit hook blocks git merge"
cp "$repo/.git/hooks/pre-merge-commit" "$tmp/pmc.bak"
printf '#!/bin/sh\necho "pre-merge-commit: refusing" >&2\nexit 1\n' > "$repo/.git/hooks/pre-merge-commit"
git -C "$wt" reset -q --hard clean-left
run git -C "$wt" merge --no-ff -m "Merge clean-right" clean-right
run git -C "$wt" rev-parse -q --verify MERGE_HEAD
show_hooks
git -C "$wt" merge --abort 2>/dev/null
cp "$tmp/pmc.bak" "$repo/.git/hooks/pre-merge-commit"
echo "-- a failing pre-commit hook: does git merge (auto-commit) notice?"
cp "$repo/.git/hooks/pre-commit" "$tmp/pc.bak"
printf '#!/bin/sh\necho "pre-commit: refusing" >&2\nexit 1\n' > "$repo/.git/hooks/pre-commit"
git -C "$wt" reset -q --hard clean-left
run git -C "$wt" merge --no-ff -m "Merge clean-right" clean-right
show_hooks
cp "$tmp/pc.bak" "$repo/.git/hooks/pre-commit"

# --- (d) update-ref CAS ----------------------------------------------------
section "(d) git update-ref refs/heads/x NEW OLD"
git branch x "$base"
new=$(git rev-parse clean-left)
other=$(git rev-parse clean-right)
echo "x=$base  new=$new  other=$other"
echo "-- OLD matches"
run git update-ref refs/heads/x "$new" "$base"
run git rev-parse refs/heads/x
echo "-- OLD stale (x is now $new, we pass $base)"
run git update-ref refs/heads/x "$other" "$base"
run git rev-parse refs/heads/x
echo "-- OLD stale, -m reason"
run git update-ref -m "conflux merge" refs/heads/x "$other" "$base"
echo "-- OLD all zeros (ref must not exist) on an existing ref"
run git update-ref refs/heads/x "$other" 0000000000000000000000000000000000000000
echo "-- create with OLD all zeros on a missing ref"
run git update-ref refs/heads/y "$other" 0000000000000000000000000000000000000000
echo "-- moving the branch checked out in a linked worktree (candidate)"
run git update-ref refs/heads/candidate "$base" "$(git rev-parse candidate)"
run git -C "$wt" status --short --branch

# --- (e) detached worktree -------------------------------------------------
section "(e) git worktree add --detach and list --porcelain"
dwt="$tmp/wt-detached"
run git worktree add --detach "$dwt" "$new"
run git -C "$dwt" rev-parse --abbrev-ref HEAD
echo "-- git worktree list --porcelain"
run git worktree list --porcelain
echo "-- git worktree list --porcelain -z (NUL shown as \\0)"
git worktree list --porcelain -z | od -c | sed 's/^/    /'
echo "-- add a worktree on a branch already checked out elsewhere"
run git worktree add "$tmp/wt-dup" candidate

# --- (f) copy-on-write copy -----------------------------------------------
section "(f) copy-on-write copy between worktrees"
cache="$wt/build-cache"
mkdir -p "$cache/sub"
dd if=/dev/urandom of="$cache/blob.bin" bs=1048576 count=64 2>/dev/null
echo hello > "$cache/sub/small.txt"
ln -s small.txt "$cache/sub/link"
case "$(uname -s)" in
  Darwin) cpcmd="cp -c -R -p" ;;
  *)      cpcmd="cp -R -p --reflink=auto" ;;
esac
df_before=$(df -k "$tmp" | awk 'NR==2{print $4}')
start=$(date +%s)
printf '$ %s %s %s\n' "$cpcmd" "$cache" "$dwt/build-cache"
$cpcmd "$cache" "$dwt/build-cache"
rc=$?
end=$(date +%s)
df_after=$(df -k "$tmp" | awk 'NR==2{print $4}')
echo "[exit $rc]  seconds=$((end - start))  free KiB before=$df_before after=$df_after (64 MiB blob)"
run diff -r "$cache" "$dwt/build-cache"
run ls -l "$dwt/build-cache/sub"
echo "-- modify the copy; original unchanged?"
echo changed > "$dwt/build-cache/sub/small.txt"
run cat "$cache/sub/small.txt"
echo "-- copying into an existing destination nests the directory"
$cpcmd "$cache" "$dwt/build-cache" 2>&1
run ls "$dwt/build-cache"
echo "-- git status in the target worktree (cache untracked)"
run git -C "$dwt" status --porcelain

echo
echo "done"
