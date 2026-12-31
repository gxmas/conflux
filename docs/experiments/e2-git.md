# Experiment E2: git mechanics

Script: `scripts/experiments/e2-git.sh`. It builds throwaway repos in a temp
directory, with git config and hooks isolated from the user's (`HOME`,
`GIT_CONFIG_GLOBAL` and `GIT_CONFIG_NOSYSTEM` point into the temp directory),
prints each command, its output and its exit code, and removes the temp
directory on exit (`E2_KEEP=1` keeps it). It exits with a message if git is
older than 2.38.

Run on 2026-12-31 with git 2.50.1 (Apple Git-155), macOS (Darwin 25.6.0,
APFS). The Linux branch of (f) (`cp --reflink=auto`) was not run.

Output excerpts below are from that run, with temp paths shortened to
`$T`.

## Setup

One repo, `main` at a base commit with `a.txt` (3 lines) and `b.txt`.

- `clean-left` edits line 1 of `a.txt`; `clean-right` adds `c.txt`.
- `conf-left` and `conf-right` both change line 2 of `a.txt`;
  `conf-right` also adds `d.txt`.
- For (b) and (c), the hooks `pre-commit`, `pre-merge-commit`,
  `prepare-commit-msg`, `commit-msg`, `post-commit` and `post-merge` each
  append their name to a log file. Hooks live in the common `.git/hooks`,
  so linked worktrees use them too.

## (a) `git merge-tree --write-tree`

Clean merge, with or without `--name-only`: one line, the tree OID, exit 0.

```
$ git merge-tree --write-tree clean-left clean-right
a9fed96dfe524142649d38266f429eafa19c29c2
[exit 0]
```

Conflict, without `--name-only`: tree OID (the tree holds files with
conflict markers), then one line per conflicted stage
(`<mode> <oid> <stage>\t<path>`), a blank line, then informational
messages. Exit 1.

```
$ git merge-tree --write-tree conf-left conf-right
b42dd41ad1adefc8073f07f6200d9e74e113e3c0
100644 83db48f84ec878fbfb30b46d16630e944e34f205 1	a.txt
100644 f9dc1dd024f9136a6838dc062616718ddeea9d2c 2	a.txt
100644 4c8129839546d7c69ad403ec4c7ddf8059e8788e 3	a.txt

Auto-merging a.txt
CONFLICT (content): Merge conflict in a.txt
[exit 1]
```

Conflict, `--name-only`: one path per conflicted file instead of the stage
lines. Adding `--no-messages` drops the blank line and messages. With `-z`
the fields are NUL-terminated.

```
$ git merge-tree --write-tree --name-only --no-messages conf-left conf-right
b42dd41ad1adefc8073f07f6200d9e74e113e3c0
a.txt
[exit 1]

$ git merge-tree --write-tree -z --name-only --no-messages conf-left conf-right
b42dd41...e3c0\0a.txt\0
```

`d.txt`, merged cleanly on the conflicting pair, is not listed. Only
conflicted paths are.

An unknown ref also exits 1, with nothing on stdout:

```
stdout: []
stderr: [merge-tree: no-such-branch - not something we can merge]
[exit 1]
```

`git status --porcelain` is empty afterwards: merge-tree touches neither
the index nor the working tree.

## (b) Does `git commit-tree` run hooks?

No. A merge commit built with `git commit-tree <tree> -p A -p B -m msg`
ran no hook at all. The control, a plain `git commit` in the same repo, ran
`pre-commit prepare-commit-msg commit-msg post-commit`.

```
$ git commit-tree a9fed96... -p clean-left -p clean-right -m merge via commit-tree
936b7d2bf65301f32a6f1678b7656eb495eb28de
[exit 0]
hooks run: (none)
```

## (c) Does `git merge --no-ff -m msg` in a linked worktree run hooks?

Partly. In the linked worktree `wt-integrator` (branch `candidate`):

| Command | Exit | Hooks run |
|---|---|---|
| `git merge --no-ff -m msg clean-right` (clean) | 0 | `pre-merge-commit prepare-commit-msg commit-msg post-merge` |
| `git merge --no-ff -m msg conf-right` (conflict) | 1 | none; `MERGE_HEAD` set |
| then resolve, `git add`, `git commit --no-edit` | 0 | `pre-commit prepare-commit-msg commit-msg post-commit` |
| `git merge --no-ff --no-commit clean-right` | 0 | none ("Automatic merge went well; stopped before committing as requested") |
| then `git commit -m msg` | 0 | `pre-commit prepare-commit-msg commit-msg post-commit` |

`git merge` runs `pre-merge-commit`, not `pre-commit`. A failing
`pre-commit` hook did not stop `git merge --no-ff -m msg`: the merge
commit was made, exit 0. A failing `pre-merge-commit` hook did stop it:

```
pre-merge-commit: refusing
Not committing merge; use 'git commit' to complete the merge.
[exit 1]
```

with `MERGE_HEAD` left in place.

Every merge commit above has two parents and the given message.

Most repos install `pre-commit` only (the pre-commit framework installs
`pre-merge-commit` only when asked; git's own `pre-merge-commit.sample`
just calls `pre-commit`). So a plain `git merge --no-ff -m msg` would skip
the gate most repos rely on.

## (d) `git update-ref refs/heads/x NEW OLD` with a stale OLD

Matching OLD: ref moves, exit 0, no output. Stale OLD: ref unchanged,
exit 128:

```
$ git update-ref refs/heads/x 63f8df2... 85232c0...
fatal: update_ref failed for ref 'refs/heads/x': cannot lock ref 'refs/heads/x': is at 1b50275... but expected 85232c0...
[exit 128]
```

Same with `-m reason`. OLD of 40 zeros means "must not exist": exit 128
with `reference already exists` on an existing ref, exit 0 (created) on a
missing one.

`update-ref` also moves a branch that is checked out in a linked worktree,
without complaint. That worktree's index and files stay where they were,
so `git status` there shows the difference as staged changes.

## (e) `git worktree add --detach` and `git worktree list --porcelain`

```
$ git worktree add --detach $T/wt-detached 1b50275...
Preparing worktree (detached HEAD 1b50275)
HEAD is now at 1b50275 left edits a
[exit 0]

$ git worktree list --porcelain
worktree $T/repo
HEAD 85232c0c026257bf9c2552aec2641e187f279061
branch refs/heads/main

worktree $T/wt-detached
HEAD 1b50275ad7e34c9b4a42310fded2ec2e7d9e736b
detached

worktree $T/wt-integrator
HEAD 85232c0c026257bf9c2552aec2641e187f279061
branch refs/heads/candidate
[exit 0]
```

One record per worktree, records separated by a blank line, main worktree
first. Lines are `worktree <abs path>`, `HEAD <sha>`, then `branch <full ref>` or `detached`. Paths are the
resolved real paths (`/private/var/...` on macOS, where `$TMPDIR` is under
`/var`). With `-z`, each line ends in NUL and each record in an extra NUL.
Other lines git documents (`bare`, `locked [reason]`,
`prunable [reason]`) did not appear here.

Adding a worktree for a branch already checked out elsewhere fails, exit
128: `fatal: 'candidate' is already used by worktree at '...'`.

## (f) Copy-on-write copy of a directory between worktrees

A `build-cache` directory (a 64 MiB random file, a small file, a symlink)
in `wt-integrator` copied to `wt-detached` with `cp -c -R -p` (macOS):

```
[exit 0]  seconds=0  free KiB before=225576872 after=225576872 (64 MiB blob)
```

Free space did not change, so the data was cloned, not copied. `diff -r`
found no difference; the symlink stayed a symlink; changing a file in the
copy left the original unchanged. Copying again when the destination
exists nests it (`build-cache/build-cache`), as with any `cp -R`. The copy
shows up as untracked (`?? build-cache/`) unless ignored.

Not tested: `cp -c` across volumes or on a filesystem without clone
support, and the Linux command.

## Findings

| Question | Observed answer | Consequence for the git layer (PRs 12 and 13) |
|---|---|---|
| (a) `merge-tree --write-tree` output and exit code | Clean: tree OID, exit 0. Conflict: tree OID, then stage lines (`<mode> <oid> <stage>\t<path>`) or, with `--name-only`, one path per conflicted file, then a blank line and messages (dropped by `--no-messages`); exit 1. Bad ref: exit 1 with empty stdout. Index and working tree untouched. | PR 13 `MergeTree` runs `git merge-tree --write-tree -z --name-only --no-messages base other`. Exit 0: `Clean`, `Tree` = output. Exit 1 with a valid OID as first field: conflict, `Conflicts` = remaining fields. Exit 1 with empty stdout, or any other code: error carrying stderr. Safe to run anywhere, any time, for early test merges. |
| (b) Does `commit-tree` run hooks? | No hook runs (not `pre-commit`, not `commit-msg`). | PR 13 never creates commits with `commit-tree` (it would bypass the repo's gates, the same as `--no-verify`). Merge commits are made by `git merge` / `git commit` in the `_integrator` worktree. `merge-tree` is only the test. |
| (c) Does `git merge --no-ff -m` in a linked worktree run hooks? | It runs `pre-merge-commit`, `prepare-commit-msg`, `commit-msg`, `post-merge`, but **not `pre-commit`**; a failing `pre-commit` does not stop it. `git commit` concluding a merge runs `pre-commit`, `prepare-commit-msg`, `commit-msg`. Hooks from the common `.git/hooks` apply in linked worktrees. Conflict: exit 1, no hooks, `MERGE_HEAD` set. | PR 13 `MergeNoFF` makes merge commits with **`git merge --no-ff --no-commit <branch>` followed by `git commit -m <message>`** in the `_integrator` worktree, so `pre-commit` and `commit-msg` both run. On conflict (exit 1, `MERGE_HEAD` set) it returns the conflicted paths and leaves the merge in progress; `CommitMerge` is the same `git commit -m`. A hook failure is a failed `git commit` with `MERGE_HEAD` still set. Repo-specific `pre-merge-commit` hooks do not run on this path. |
| (d) `update-ref` with stale OLD | Ref unchanged, exit 128, stderr `cannot lock ref '<ref>': is at <sha> but expected <old>`. 40 zeros as OLD = "must not exist". It moves a branch checked out in a worktree without touching that worktree. | PR 12 `UpdateRefCAS` maps a failed `git update-ref <ref> <new> <old>` whose stderr contains `but expected` (or `reference already exists` for a zero OLD) to `ErrRefMoved`; other failures are plain errors. Exit code alone (128) does not tell a stale OLD from other errors. The unit branch should not be checked out in any worktree the engine uses; the `_integrator` works on its own candidate branch or detached. |
| (e) `worktree add --detach` and `list --porcelain` | `--detach <path> <commit>` gives a worktree with detached HEAD. Porcelain: blank-line-separated records of `worktree <path>`, `HEAD <sha>`, `branch refs/heads/<name>` or `detached` (also possibly `bare`, `locked`, `prunable`). Paths are real paths. A branch checked out elsewhere cannot be added again (exit 128). | PR 12 `Worktrees` parses `git worktree list --porcelain -z` (NUL-separated, so paths with newlines parse), keys on the line prefix, ignores unknown lines, strips `refs/heads/` for `Branch`. Callers compare paths after `filepath.EvalSymlinks` (macOS `/var` vs `/private/var`). `AddWorktree` must fail clearly when the branch is in use elsewhere. |
| (f) Copy-on-write copy between worktrees | macOS `cp -c -R -p src dst`: exit 0, instant, no free space used, symlinks kept, copies independent. Existing `dst` nests the copy. Linux `cp --reflink=auto` not run here. | `warm.copy` (not in PRs 12/13; the engine's cache warming) runs `cp -c -R -p` on macOS and `cp -R -p --reflink=auto` on Linux into a destination that does not exist yet, and treats a failure as "start cold", not an error. Copied folders should be git-ignored in the target repo, or they show as untracked; PR 12 `StatusClean` counts tracked changes only, so it is unaffected. |
