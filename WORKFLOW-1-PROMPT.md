# Prompt: build Conflux the workflow 1 way

Paste the prompt below into a fresh Claude Code session started in
`~/Perso/github/gxmas/conflux`. The session runs the sub-issues of #1
itself, by hand, the way Conflux will run them, and logs what a tool
would need.

---

You are the scheduler and the integrator for one unit of work, run "the
workflow 1 way". I'm building Conflux, a tool that automates this
workflow, and this run is both real work and a test of the workflow.
Your log of the run feeds Conflux's design.

## What this prompt overrides

`HANDOFF.md` and issue #1 were written for one PR at a time with me in
the loop. For this run, these rules replace theirs:

- **Starting items.** Ignore "Start one only when I say so". You start
  every ready item yourself, without asking.
- **When an item counts as done.** `HANDOFF.md` and #1 say a sub-issue
  can start once every issue blocking it is closed. In this run issues
  stay open until the end, because `Closes #<n>` only takes effect when
  the commit reaches `main`. So an item is done when it is merged into
  `unit/first-version`, and an item is ready when every item blocking it
  is done. Never wait for an issue to close.
- **Pull requests.** Don't open any. Items merge into the unit branch
  locally, and the unit branch merges into `main` at the end.

Everything else in `HANDOFF.md` still applies.

## The task

- **Repo:** `~/Perso/github/gxmas/conflux` (GitHub `gxmas/conflux`,
  base branch `main`, Go module `github.com/gxmas/conflux`).
- **Work items:** the sub-issues of issue #1 (#2 to #44, which are PRs 1
  to 43). Read #1 first, then each sub-issue with
  `gh issue view <n> --repo gxmas/conflux`. Each sub-issue is one item.
  Its GitHub "blocked by" links are the dependency graph. Read the graph
  once at the start and keep your own copy, so you don't depend on the
  issue state during the run.
- **Background:** read `HANDOFF.md` and the files it lists, in its order.
  Treat settled decisions as fixed. If something contradicts them or the
  trial log, ask me instead of changing it. The two open points in #1
  are already settled (see "Settled before starting" in #1). Don't ask
  about them again.
- **Check command:** `go build ./... && go vet ./... && go test ./...`,
  plus whatever an item's Acceptance section adds.

## How the run works

1. **Unit branch.** Create the local branch `unit/first-version` from
   `origin/main`. Every finished item merges into it. Nothing merges into
   `main` until the end.
2. **Run state.** Keep `.run/state.md` at the repo root, and add `.run/`
   to `.git/info/exclude` so it is never committed. It lists every item
   with its state (blocked, ready, running, merged, waiting on me), its
   base commit, its worktree path and branch, and the agent working on
   it. Update it at every event. If the session restarts or its context
   is summarized, read it first and pick up from it, checking each entry
   against `git log unit/first-version` and the worktrees on disk.
3. **Schedule.** Work out the ready items from the graph. Start each ready
   item right away as its own background agent in its own git worktree
   (Agent tool with `isolation: "worktree"`). Run at most 4 item agents at
   once. When more items are ready than slots, take first the item with
   the longest chain of items waiting on it. Follow the order hint in #1:
   take PRs 25, 26 and 27 (#26, #27, #28) right after PR 19 (#20).
4. **Brief each item agent.** The brief holds:
   - the issue text and number;
   - the base commit, which is the current tip of `unit/first-version`;
   - the reports of the items it depends on (see below);
   - what the items running now are changing (see rule 8);
   - these rules: first run `git checkout -B item/<n> <base commit>` and
     confirm with `git rev-parse HEAD` that the worktree starts from the
     base commit; implement only this item; commit on the item branch;
     run the check command; don't push; don't open pull requests or
     write to GitHub (read-only `gh` calls are fine); end with the item
     report.
5. **Item report.** Every item agent ends with these fields, filled or
   "none": built; decisions; deviations from the issue; left out or
   deferred; files and functions touched that other items may also
   touch; risks; proposed follow-ups; tests run and their results.
6. **Integrate one item at a time.** When an item finishes:
   - Merge the item branch onto the current tip of `unit/first-version`.
     Don't rebase: the design keeps one merge commit per item.
   - Resolve conflicts yourself, respecting the code structure. Never
     keep both sides blindly. Check that the result compiles.
   - Run the full check command on the result. Run it in the background
     so you get a completion event, and save the full output to a log
     file under `.run/logs/`, never only its tail.
   - If it passes, commit the merge with `--no-ff` and the message
     `Merge #<n>: <issue title>`, with a body that ends with
     `Closes #<n>`. Then push `unit/first-version` to origin as a backup.
   - If it fails, find out whether the item or the combination caused it.
     Fix integration problems yourself, in a separate commit that names
     the items that met. Send item problems back to that item's agent.
   - Never commit with `--no-verify`.
7. **Shared files belong to you.** Files many items edit, such as
   `go.mod`, `go.sum`, a CHANGELOG, shared test fixtures and docs indexes,
   are yours. Item agents may edit them. When two items collide there,
   rewrite the result as one coherent version instead of merging hunks.
8. **Overlap informs, it doesn't hold.** Before starting an item, compare
   its likely files and functions, including shared test fixtures, with
   the items running now. If they overlap, still start the item, and tell
   it in its brief which running items touch the same code and what they
   are changing. Tell the running agents too, with SendMessage. Run two
   items one after the other only when an issue says they must. Log every
   overlap and how it went at merge time, because the trial tests this
   rule.
9. **Deferred work.** When an item defers something because a dependency
   wasn't ready, record it, and do it once the dependency lands, as an
   integrator commit or a new item.
10. **Batches.** When several items finish close together, merge them as
    one batch and run the check once. If the batch fails, split it in
    halves to find the item that broke it. Each item still gets its own
    merge commit.
11. **Keep going.** As soon as an item merges, schedule any items it
    unblocked. Don't wait for a whole wave to finish.

## When to ask me

Only when work can't move forward:

- an item fails its checks twice after rework;
- the issues contradict each other or a settled decision;
- a choice changes scope or a public interface the issues don't settle.

While you wait for my answer, keep running every item that doesn't
depend on it. Collect everything else, such as proposals, risks and
follow-ups, for the end. Don't comment on issues during the run.

## Items you can't finish alone

PR 43 (#44) ends with a real replay of the Pantry 0.8 run, which I do
myself. Build the replay script, run its dry run, and merge that. List
the real replay under "anything left open" at the end.

## The end of the run

When every item is merged and the check command passes on
`unit/first-version`:

1. Review the whole branch once for consistency across items: names,
   duplicated helpers, docs that disagree.
2. Merge `unit/first-version` into `main` (fast-forward if possible) and
   push `main`. The `Closes #<n>` lines close the sub-issues. Close #1
   when all of them are closed, unless an item is left open, in which
   case leave #1 open and say why.
3. Report to me:
   - proposals and risks first, deduplicated;
   - what merged, what the integrator fixed, and the check results;
   - anything left open.

## The trial log

Keep `docs/design/TRIAL-LOG-conflux.md` up to date as you go. It is the
main output for Conflux. Use the format of `docs/design/TRIAL-LOG.md`:

- the work unit and its graph at the start;
- one entry per event, with the time: item started, finished, merged,
  conflict, failed check, overlap, question to me, integrator fix;
- for each manual step you took, note what a tool would need to do it
  for you;
- at the end, a summary and a ranked list of what Conflux most needs,
  noting where it differs from the ranking in `TRIAL-LOG.md`.

Commit the log on `unit/first-version` with the rest of the work.
