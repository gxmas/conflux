# Automate dependency-graph work, locally

The local-only version of [AUTOMATE-WORK.md](AUTOMATE-WORK.md). Started
2026-12-30. How the tool implementing workflow 1 will be used is in
[AUTOMATE-WORK-LOCAL-USE-CASE.md](AUTOMATE-WORK-LOCAL-USE-CASE.md).

## Goal

- **Scope:** one unit of work, such as a feature, a bug fix, or a research
  task, broken down into a graph of smaller work items. Together, the items
  achieve the goal of the unit. Everything runs on one machine, in one
  local repo, with git branches and worktrees.
- **Roles:** the human does the research, breaks the unit down, and writes
  the graph: the items, what each must do, and what each depends on.
  Agents do everything after that: the coding and the merging.
- **Parallel work:** items with no unfinished dependencies run at the same
  time, each in its own workspace. If C depends on A and B, and A and B
  depend on nothing, A and B run in parallel and C waits for both.
- **Merging is part of the workflow.** C starts from a point where A and B
  are merged and their conflicts resolved. Agents must do this themselves,
  so they can finish the whole unit without being told what to do next.
- **No human by default.** The human comes in only when work can't move
  forward without them, such as a merge conflict the agent can't resolve
  with confidence.
- **End result:** one branch holding the whole unit, and optionally a pull
  request created from it.

This document describes workflows at the conceptual level only. PRD,
design, and implementation come later.

## Terms

- **Work unit:** the whole job. It ends as one branch, optionally with a
  pull request.
- **Item:** one node of the graph. It has a spec (what it must achieve and
  how to check it) and the items it depends on. Its output is commits:
  code, tests, or for research, a written document.
- **Unit branch:** the branch made from the base for this work unit. When
  everything is done, it holds the finished result.
- **Ready:** an item whose dependencies are all done and merged.

## Workflow 1: one unit branch, merged as items finish

1. Create the unit branch from the base.
2. Every ready item gets its own worktree, made from the current tip of
   the unit branch, and an agent starts on it.
3. When an item finishes and passes its own checks, it joins a merge
   queue.
4. One integrator takes items from the queue one at a time. It brings the
   item up to date with the unit branch, resolves any conflicts, runs the
   checks again on the result, and moves the unit branch forward.
5. After each merge, the scheduler looks for items that are now ready and
   starts them.
6. When every item has merged, the unit branch is the result. The pull
   request is created from it.

Example: A and B run in parallel. Say A finishes first: it merges into the
unit branch, and C still waits. Then B finishes, and the integrator merges
it on top of A, resolving any conflict between the two. C now starts from
a point that holds both.

### Knowing when the unit is complete

The merge queue doesn't decide that; the scheduler does, by looking at
every item in the graph. An empty queue only means nothing is waiting to
merge right now. The scheduler keeps a state for every item (blocked,
ready, running, waiting to merge, merged, waiting on the human), and
after every change finds the unit in one of four situations:

- **Complete:** every item is merged. This is the only signal that the
  unit is done. The scheduler then creates the pull request.
- **In progress:** some items are running or waiting to merge. The
  scheduler waits for the next event.
- **Waiting on the human:** nothing is running or queued, and every
  unmerged item either waits on the human or depends on one that does. The
  scheduler stops and shows the open questions.
- **Stuck:** nothing is running or queued, nothing waits on the human, yet
  some items aren't merged. That points to a bug, such as an unrecorded
  failure or a cycle in the graph, and is a reason to stop for the human.

An item that isn't ready is still in the graph, in the blocked state, so
"not ready yet" is never confused with "done".

### Strengths and weaknesses

- **Strengths:** one moving point, so each conflict is resolved once, as
  soon as two pieces of work meet. Nothing is left to merge at the end.
- **Weaknesses:** merges happen one at a time. An item starts from
  everything merged so far, not only its own dependencies, but that rarely
  matters.

## Workflow 2: build each item's base on demand

1. There's no unit branch until the end. While items run, each has only
   its own branch. Each item with no dependencies starts from the base.
2. When an item becomes ready, its starting point is built by merging only
   the branches of the items it depends on.
3. At the end, the items that nothing else depends on are merged into the
   unit branch.

Example: C's base is A merged with B, built just for C.

- **Strengths:** each item sees exactly what it depends on, and several
  bases can be built at the same time.
- **Weaknesses:** the same conflict can be resolved several times. If C and
  D both depend on A and B, the A+B merge is done twice, perhaps
  differently. Branches that never meet during the run collide only in the
  final merge, so their conflicts surface at the very end.

## Workflow 3: merges as items in the graph

Merges become items in the graph, done by an integrator agent, with
their own checks and record. Every item that needs a merge's result reuses
it. The final step is a merge item too.

Workflow 3 is really a family: what changes is where the merge items go.

- **One merge item wherever several items feed into one.** Each item's
  base holds only its dependencies, as in workflow 2, but each merge is
  done once and reused. Example: the graph becomes A, B, then "merge A and
  B", then C.
- **One merge item after every item, all chained in a single line.** That
  line is workflow 1's unit branch and merge queue. One difference: in
  workflow 1 the order of the line isn't fixed in advance. It's the order in
  which items finish, so the merge items are added as the work runs.

So workflows 1 and 2 are two ways of placing merge items. Workflow 3's idea,
merges as items with their own checks and record, can be the basis of the
design while still running the workflow 1 way by default.

- **Strengths:** each merge happens once and gets its own checks, its own
  record, and its own escalation, like any other item. The graph shows
  exactly where pieces of work come together.
- **Weaknesses:** the graph becomes busier. Branches that never meet still
  meet only at the final merge.

## The two placements on one example

The rest of this document calls them:

- **Placement 1:** a merge item only where several items feed into one
  (workflow 3 proper, and workflow 2 without repeated merges).
- **Placement 2:** a merge item after every item, chained in one line
  (workflow 1).

### The graph

- A and B depend on nothing.
- C depends on A and B.
- D depends on B.
- E depends on C and D.

```
A ──┐
    ├──> C ──┐
B ──┤        ├──> E
    └──> D ──┘
```

### Placement 1

Two items have more than one dependency, C and E, so the graph gets
exactly two merge items:

- **M1** merges A and B. C starts from M1.
- **M2** merges C and D. E starts from M2.

D depends only on B, so it needs no merge item. It starts straight from B's
branch.

```
A ──┐
    ├──> M1 ──> C ──┐
B ──┤               ├──> M2 ──> E
    └─────────> D ──┘
```

| Item | Starts from | Holds |
|---|---|---|
| A, B | the base | nothing yet |
| C | M1 | A, B |
| D | B's branch | B only, not A |
| E | M2 | A, B, C, D |

E is the only item nothing depends on, so E's branch is the final result
and no final merge is needed. With two such items, there'd be one more
merge item at the end.

### Placement 2

There's one unit branch, and each finished item gets its own merge item
onto it. The order isn't in the graph; it's the order in which items
finish. Say they finish B, A, D, C, then E:

1. A and B start from the base, U0.
2. B finishes. **M1** merges B, giving U1. D is now ready and starts from
   U1.
3. A finishes. **M2** merges A, giving U2. C is now ready and starts from
   U2.
4. D finishes. **M3** merges D, giving U3.
5. C finishes. **M4** merges C, giving U4. E is now ready and starts from
   U4.
6. E finishes. **M5** merges E, giving U5. Every item is merged, so the
   work unit is complete.

```
U0 ──> M1(B) ──> M2(A) ──> M3(D) ──> M4(C) ──> M5(E)
```

| Item | Starts from | Holds |
|---|---|---|
| A, B | U0 | nothing yet |
| D | U1 | B |
| C | U2 | B, A |
| E | U4 | B, A, D, C |

If A had finished before B, D would have started from a point holding A as
well, even though it doesn't depend on A. In placement 2, what an item
starts from depends on timing.

### What the example shows

- **Number of merges:** placement 1 has two, only where they're needed.
  Placement 2 has five, one per item.
- **When conflicts show up:** if A and D change the same code, in placement
  1 they first meet at M2, just before E, the last item. In placement 2 they
  meet at M3, as soon as D finishes, while C is still running.
- **What an item sees:** in placement 1, exactly what it depends on, every
  time. In placement 2, everything merged so far, so the same graph can give
  different starting points from one run to the next.

### Parallel work in placement 2

The items run in parallel; only the merges run one at a time, and a merge
is short compared with doing an item. An item doesn't wait for other items
to merge, only for its own dependencies.

Same graph and finish order:

```
time ──────────────────────────────────────────────────────>

A      [==========]
B      [======]
D              [==========]
C                   [==============]
E                                    [=======]

merges        M1(B) M2(A)      M3(D)  M4(C)    M5(E)
```

1. A and B run at the same time.
2. B finishes and M1 merges it. D starts right away, while A is still
   running.
3. A finishes and M2 merges it. C starts while D is still running.
4. D finishes and M3 merges it while C is still running. Nothing new
   becomes ready, because E also needs C.
5. C finishes and M4 merges it. E starts.
6. E finishes and M5 merges it. The unit is complete.

What limits the parallelism:

- **The graph.** No workflow can run E before C and D exist. Placement 1
  allows exactly the same parallel work in this example.
- **Merge time.** An item starts only once its dependencies are merged, not
  just finished, so each merge adds a little delay to the items waiting on
  it.
- **Two items finishing together.** The second waits in the queue while the
  first merges. If every merge runs a long test suite, merge time stops
  being short and the integrator becomes the bottleneck. Running only the
  tests a merge touches keeps merges short.

### Are merge items barriers?

Only for the items that depend on what they merge, not for the whole
graph.

- **Items that depend on the merged item wait.** D can't start until M1,
  the merge of B, is done.
- **Running items don't wait.** While M1 runs, A keeps working.
- **In placement 2, merges wait their turn.** Each merge is a barrier for
  the merge after it.

That last point causes one extra wait in placement 2. If A and B finish at
nearly the same time and A reaches the queue first, D, which depends only
on B, also waits for the merge of A. That wait comes from the single line,
not from the graph. Placement 1 doesn't have it: its merge items exist only
where the graph needs them, and unrelated merges can run at the same time.

Neither placement has true barriers. Running in waves does: a whole group
of items must finish and merge before any item of the next group starts,
whether related or not.

## Parts any of these workflows needs

- **Checks.** An item is done when its own acceptance checks pass and the
  repo's tests pass. A merge is done when the tests pass on the merged
  result. The checks can be run by the agent that did the work, or by a
  separate verifier agent, which is harder to fool.
- **Context passed forward.** When an item finishes, it writes a short
  report of what it built, the decisions it made, and anything it left
  out. Items that depend on it receive those reports along with their
  spec. That's how C knows what A and B actually did, without asking the
  human.
- **When to stop for the human.** An item or merge waits for the human only
  when it cannot proceed. For example:
  - a conflict where both sides change behavior and nothing in the specs
    says which intent wins;
  - checks still failing after a set number of attempts;
  - a spec that contradicts the code or another item;
  - an action blocked by permissions.

  The item waits with a specific question. Items that don't depend on it
  keep running, so only the part of the graph behind it stalls.
- **Changing the graph.** Agents shouldn't change the graph silently. When
  an item turns out bigger than expected, or has to leave part of its work
  to later, it proposes a new item. Whether new items need the human's
  approval or are added automatically is a policy choice.
- **Retries.** A failed item gets a fresh agent with the failure report
  attached. After a set number of failures, it waits for the human.
- **Saved state.** The graph, each item's state, and the queue are written
  to disk, so an interrupted run can resume where it stopped.
- **Limits.** Cap how many agents run at once to fit the machine. In the
  first trial, parallel full test runs took one agent about 26 minutes.
- **Fewer conflicts from the start.** Each item lists the files it expects
  to touch, and the scheduler can run two overlapping items one after the
  other. Files that conflict every time, like a CHANGELOG, are owned by the
  integrator, not by individual items.

- **Warm build caches.** Keep one long-lived worktree for the integrator,
  seed every new worktree with a copy of a recent build directory, and use
  content-keyed caches wherever the repo supports them. See "Build caching"
  below.

## How they compare

Workflow 1 is the simplest, finds conflicts earliest, and resolves each one
once, so it's the natural default. Workflow 3 is worth it if each merge
should be a reviewable step with its own checks and record. Workflow 2 alone
resolves the same conflicts more than once, so it's mainly a stepping stone
to workflow 3.

Between the two placements, neither is better on every count. Placement 2
pays a steady, predictable cost (more merges, more test runs) to find
conflicts early. Placement 1 saves merges but can find conflicts late, and
a late conflict can mean redoing work.

### Risk

**Placement 1 is riskier for conflicts and rework.**

- Items that don't depend on each other meet only at a merge item further
  down the graph, or at the final merge. By then, other work may have been
  built on assumptions the conflict breaks.
- Changes that are each correct alone but break together are also found
  late, after more code depends on them.
- Each merge combines branches that have drifted apart for longer, so merges
  are bigger, harder for an agent to resolve with confidence, and more likely
  to need the human.

**Placement 2 is riskier for reproducibility.**

- What an item starts from depends on timing, so two runs of the same graph
  can give an item different starting points.
- An item can come to rely on code from an item it doesn't depend on, just
  because that item merged first. That hidden dependency isn't in the
  graph.
- Within one run this is usually harmless, since everything merges
  eventually. It matters when an item is retried or the graph is replayed.

Placement 1's risk is usually the more expensive one: rework costs more than
a confusing retry.

### Build and test time

**Placement 2 inherently runs more checks:** one merge per item, each
running the tests, so N merge-time test runs for N items. **Placement 1 runs
fewer:** one per point where items come together, plus the final one (2
against 5 in the example). With slow tests the difference is real. Running
only the tests a merge touches narrows the gap but doesn't close it.

### Build caching

Placement 2 tends to get more from incremental builds, but the difference
isn't built into the workflows. It comes from where builds run and which
kind of cache is used.

- **Where placement 2 gains.** It naturally does all merges in one place.
  The integrator can keep one long-lived worktree for the unit branch; each
  merge adds one item on top of the last, so an incremental build recompiles
  only what that item changed.
- **Where placement 1 loses.** Its merge items combine branches that have
  drifted apart. In a fresh worktree the first build starts from nothing,
  and even in a reused one, more files change at once, so more is rebuilt.
- **Item worktrees start cold in both.** Every item gets a new worktree with
  no build directory, so placement 2's saving is only on the merges.
- **Placement 1 can merge in a long-lived worktree too.** Check out one side,
  already built, merge the other in, and rebuild incrementally. The saving is
  smaller, but not zero.
- **Content-keyed caches don't care about the worktree.** Caches keyed by
  content, not directory, such as a language's package store, ccache,
  sccache, Bazel, or Nix, are shared by every worktree on the machine. For
  these, both placements behave the same.
- **A cold worktree can be warmed.** Copying a recent build directory into a
  fresh worktree avoids most of the cold build. On macOS's file system the
  copy is nearly free.
- **Tests usually aren't cached at all.** When test runs dominate, choosing
  which tests a merge runs matters more than build caching. In the first
  trial, the long runs came from parallel test suites, not from building.

With cache warming in the engine, the build-time difference mostly goes
away. What remains is the number of test runs, where placement 2 runs more.

### Time to finish

Both are limited by the longest chain of dependencies in the graph.

- **When conflicts are rare, placement 1 finishes sooner.** Its merges can
  run at the same time, and no item waits behind an unrelated merge.
- **When items overlap a lot, placement 2 tends to finish sooner.** It pays
  small waits all along, but avoids the late conflict that forces
  downstream items to be redone.

### Rule of thumb

- **Items touch the same code often:** placement 2. Pay the steady cost and
  find conflicts early.
- **Items are well separated and the tests are slow:** placement 1. Save the
  merges and accept the occasional late conflict.

How much items overlap is something the human controls when building the
graph. Listing the files each item expects to touch tells the scheduler in
advance which situation it's in.
