# Automate dependency-graph work

## Goal

A repeatable, automated way to deliver a large feature that's been split
into work items with dependencies between them. It must work for any
feature in any repo, not only the one it was first tried on.

1. **Treat the work as a dependency graph.** Each work item, usually an
   issue that becomes one PR, is a node. A "depends on" link is an edge.
   The graph has no cycles.
2. **Run as much in parallel as the graph allows.** Every item whose
   dependencies are all done starts right away, each in its own isolated
   workspace, such as a git worktree.
3. **Integrate automatically when parallel work finishes.** Merge the
   finished branches, resolve conflicts, run the tests, and finish any
   work that was deferred because a dependency wasn't ready yet. The
   result is a new base for the next items in the graph.
4. **Repeat until the whole feature lands,** then release it as one unit
   if the feature needs that.
5. **Keep it generic.** Nothing in the process should depend on a
   particular repo, language, build tool, test command, or feature shape.

## What it should prevent

- A person manually working out which items are ready next.
- Doing merge and conflict work by hand after every parallel wave.
- Integration problems found late, which pile up because agents work
  without knowing about each other. Examples: two branches adding to the
  same CHANGELOG section, or an item that defers part of its work because
  a dependency hasn't merged yet.
- Waiting for a whole wave to finish when only some of its items block
  the next step.

## Not in scope yet

- Decisions for any one feature, such as its merge order.
- An implementation. Work out the process first.

## Open questions

- **Where the graph lives.** GitHub issues with "Depends on" lines, a file
  in the repo, or a separate plan document.
- **What "done" means for one item.** Branch committed and tests passing,
  PR opened, or PR merged.
- **How much human review sits between waves.** Fully automated merging,
  or a stop at each integration step for approval.
- **What it runs on.** Claude Code workflows and agents, a CI system, or
  both.

## Ideas so far

- **Integration step.** After each wave, one agent merges branches in a
  fixed order, resolves conflicts, runs the full test suite once, and
  completes deferred work.
- **Tell each item its merge position,** so it avoids reshaping code that
  an earlier item changes.
- **Remove files that conflict every time.** For example, agents leave the
  CHANGELOG alone and the integrator writes it, or each change gets its own
  fragment file in a `changelog.d/`-style directory.
- **Keep the release gated.** Merging to `main` in order is safe as long as
  no release is cut midway. Use an integration branch instead when `main`
  must stay releasable for unrelated fixes.
- **Use one test run, not many.** Parallel agents should run only their own
  tests, and the integrator runs the full suite once.

## Options compared (2026-12-30)

Recommendation: **option B**, an event-driven ready queue with a serial
integrator, run as a local Claude Code workflow, with each repo's own CI
as the test gate before each merge.

### What was checked

- **GitHub can store the graph natively.** Sub-issues and "blocked by"
  links both have APIs (`gh api repos/OWNER/REPO/issues/N/sub_issues`,
  `.../issues/N/dependencies/blocked_by`). In gxmas/pantry the sub-issue
  links were set, but "blocked by" links were almost unused and one was
  wrong. The real graph lived only in "Depends on" sentences.
- **GitHub's merge queue is probably out for personal repos.** GitHub
  documents it as needing an organization-owned repo. Not tested.
- **The test case had CI** (five Actions workflows), usable as the gate.
- **Conflicts were cheap; contention wasn't.** Test-merging two parallel
  branches conflicted only in `CHANGELOG.md`. Running full test suites in
  parallel pushed one agent's run to about 26 minutes.

### A. Waves

Group items by depth in the graph, run a group in parallel, merge them
all, start the next group.

- Simplest to build and reason about.
- Breaks two goals: everything waits for the slowest item in a group, and
  an item that depends on something in its own group has to defer work.
- A reasonable first version, not the end state.

### B. Ready queue plus serial integrator (recommended)

- A scheduler keeps the graph and a state per item: blocked, ready,
  running, waiting to merge, merged.
- A ready item gets an agent and a worktree based on the current tip of
  the integration target.
- A finished item joins a queue. The integrator takes one at a time:
  rebase onto the tip, resolve conflicts, run the full tests, merge, then
  mark newly unblocked items as ready.
- "Done" means merged, and readiness depends on that, which removes
  deferred work.
- Meets every goal. The cost is a loop that keeps state and can resume
  after an interruption.
- The integrator is a bottleneck only if merges are slow; merges are
  usually short compared with implementing an item.

### C. Start on unmerged dependencies, with stacked branches

An item starts when its dependencies have finished branches, not merged
ones. Its base is those branches merged together.

- Most parallelism.
- Costs rework: when a dependency changes in review, everything stacked on
  it must be rebased. Graphite, ghstack, and git-spr manage this but mostly
  assume a linear stack, not a graph.
- Worth it only with slow review and a deep graph. Add it to B as an
  option for specific items, not as the default.

### D. Run everything inside CI

Agents start from issue labels in GitHub Actions; the merge queue
integrates.

- Ties the process to GitHub, needs an API key and agent infrastructure in
  CI, and the merge queue may not be available.
- Conflicts with the requirement to stay generic. Rejected as the main
  design; CI still does the testing in B.

### Open questions, answered for option B

- **Where the graph lives:** the issue tracker's native links (on GitHub,
  sub-issues and "blocked by"), read through a small adapter so another
  tracker or a plan file can stand in. "Depends on" sentences become
  comments for humans, not the source.
- **What "done" means:** merged into the integration target, either `main`
  or a feature branch, chosen per feature. Use a feature branch when
  `main` must stay releasable.
- **Human review:** a gate on each pull request, which doesn't block
  unrelated items, plus one gate at release. Fully automatic mode can be a
  setting.
- **What it runs on:** a Claude Code workflow for orchestration, with each
  repo's CI as the test gate.

### Three layers, to stay generic

- **Engine (generic):** scheduler, states, worktrees, the integrator loop.
- **Repo profile (one small file per repo):** the test command, how to run
  only some tests, which files conflict every time and how to handle them
  (for example, CHANGELOG fragments), and how many parallel agents the
  machine can take.
- **Feature graph (per feature):** the issues and their links.

Before agents start, each item lists the files it expects to touch, so
the scheduler can run two items one after the other when they overlap on
shared code.

### What could change the recommendation

- Very slow review with a deep graph: add option C for items stuck behind
  review.
- An org-owned repo with a merge queue: the integrator can hand merges to
  it, leaving only the scheduler to build.

### Next step

Try option B by hand on the next Pantry wave (#8, #9, #10, #13, #14, #15)
once the first three branches have merged. Correct the "blocked by" links
first. Running it by hand shows where the integrator's judgment is
actually needed before anything gets automated.

## First test case

The statuses feature in gxmas/pantry (issue #5 and its slices, plus #4 and
#11), started 2026-12-30. Three independent items (#6, #11, #12) were run
in parallel worktrees. Test-merging #6 and #11 showed the only conflict was
in `CHANGELOG.md`.
