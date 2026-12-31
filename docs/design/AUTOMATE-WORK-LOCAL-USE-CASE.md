# Conflux: use case

How the tool that implements workflow 1 will be used. Settled 2026-12-30.
The next step is the design discussion, which starts from this document.

## Context

- [AUTOMATE-WORK.md](AUTOMATE-WORK.md): the broad idea, covering any
  feature in any repo, with GitHub and CI in the loop.
- [AUTOMATE-WORK-LOCAL.md](AUTOMATE-WORK-LOCAL.md): the local version.
  Defines the terms (work unit, item, unit branch, ready), compares three
  workflows, and picks **workflow 1**: one unit branch per repo, every
  ready item runs in parallel in its own worktree, and one integrator
  merges finished items one at a time. Read its "Workflow 1" and "Parts
  any of these workflows needs" sections before designing.

The split of roles: the human does the research and writes the graph of
work items. Agents do all the coding and merging, and come to the human
only when work can't move forward without them.

## Decisions

### Audience

Public. Anyone can install it. It must not depend on tuios, on one issue
tracker, or on one coding agent.

### Writing and marking a work unit

- A work unit is a graph of items with specs and dependencies. It can span
  several repos, such as app code, library code, and config.
- An item belongs to one repo but can depend on items in other repos.
- The unit lives in a file or in an issue tracker, read through
  **adapters**. A file adapter and a GitHub adapter come first.
- The human sets a **ready signal**: a status field in the file, or a label
  in the tracker.

### Three ways to start a unit

1. **An always-running service** scans the places listed in its config
   (folders, repos, trackers) and picks up units marked ready.
2. **A command-line tool** starts or manages a specific unit.
3. **A skill for coding agents** lets an agent session, such as Claude
   Code, start a unit, check its status, and answer its questions.

### Running

- Workflow 1 runs in each repo the unit touches, with one unit branch and
  one integrator per repo.
- Each item gets its own worktree and agent.
- Agents are **pluggable** through an adapter, with Claude Code first and
  the default.
- Cross-repo dependencies: an item that depends on an item in another repo
  builds against that repo's unit branch, not its released version.

### Questions to the human

- Questions are **saved with the run's state**, each with an ID tied to its
  item, so they survive restarts and long absences.
- **Notifiers are pluggable:** desktop notification (default where
  supported), tuios, tracker comment, or a custom command. Several can be
  on at once.
- **Answer through any channel:** the command-line tool, the skill, a
  tracker reply, or tuios. The first answer wins, and the others see the
  question as closed.
- A question stands on its own: unit and item, what the agent tried, the
  options, and its recommendation, so it can be answered from a phone
  notification.
- **While an item waits, the rest keeps going.** Only items that depend on
  it stall.

### Watching a run

- The engine writes an **append-only event log**: item started, finished,
  merged, conflict resolved, question asked, and so on.
- Every way of watching reads that log:
  - a **status command** (a snapshot, also used by the skill);
  - a **live terminal view**;
  - **tuios panes** when tuios is present, one per agent;
  - **tracker updates** when the unit came from a tracker and outside
    actions are allowed, such as closing an issue when its item merges.

### Safety

All four layers:

1. **Agent permission policy.** The tool passes a policy into each agent
   through the agent adapter.
2. **An operating-system sandbox** around each agent (worktree, shared build
   caches, allowed network only). Optional at first, the default once it
   works on the main operating systems.
3. **Outside actions belong to the engine.** Agents never push, open pull
   requests, or post on a tracker. The engine does, only when the run's
   settings allow it. **The default is local branches only.** Agents
   therefore need no credentials for those services.
4. **Budgets:** time and attempt limits per item, optionally a cost limit
   per unit. Going over a limit becomes a question for the human.

### Scale

- A typical unit has **10 to 30 items**.
- **Machine-wide limits, shared by all units:** one for agents, one for
  heavy steps (builds and tests). Defaults come from the CPU count and can
  be overridden.
- Optional limits per unit, so one large unit can't take every agent.
- Between units: first come, first served, with an optional priority.

### Changing a running unit

- The tool **watches the unit's source** and applies changes as it sees
  them:
  - adding an item, editing the spec of an item that hasn't started, or
    adding a dependency to one: applied at once, with a cycle check;
  - changing a running item: the item restarts, after asking the human
    whether to keep its work;
  - changing a merged item: refused, with a suggestion to add a new item.
- **Items proposed by agents** become questions for the human by default. A
  setting lets a unit add them automatically.
- **Controls:**
  - **pause** (running items finish; nothing new starts or merges);
  - **pause now** (agents stop at once; worktrees kept; resume restarts
    from saved work);
  - **cancel** (everything stops; branches and worktrees kept).
- Nothing is ever deleted automatically.

### The end of a run

- A **final check across repos**, such as building the app against the
  library's unit branch. Always on.
- A **unit report**: what was built in each repo, decisions agents made,
  conflicts resolved and how, work left out or proposed as follow-up, and
  questions answered. Always written, and used as the pull request
  description.
- Item worktrees are removed as their items merge, except for items that
  failed or waited on the human, which are kept for inspection.
- With outside actions allowed: one pull request per repo, each linking to
  the others and to the unit, and noting the order they must merge in.
- The tool's job ends at "pull requests opened", or at "local branches
  ready" when outside actions are off. Following pull requests through
  review is out of scope for now.

### tuios

Optional throughout. When present, it runs agents in panes, notifies the
human, and accepts answers. Without it, every feature still works.

## Lessons from the first trial

From running three items of the Pantry statuses work (gxmas/pantry #6,
#11, #12) in parallel worktrees by hand:

- The only merge conflict among the three branches was in `CHANGELOG.md`.
  Files that conflict every time should be owned by the integrator.
- Parallel full test runs took up to 26 minutes each because the agents
  competed for the machine. Heavy steps need their own limit.
- One item (#6) had to leave part of its work out because a dependency
  (#11) hadn't merged. Workflow 1 avoids that by starting items only after
  their dependencies merge.

## Design questions to start with

- **Form and runtime:** what runs where. For example, a service process,
  a command-line tool talking to it, and a skill wrapping the command-line
  tool. The language and how it's packaged for a public audience.
- **Work unit format:** the file schema for units, items, specs,
  dependencies, and repos; how the GitHub adapter maps onto the same model.
- **Saved state and the event log:** where they live, their format, and how
  a run resumes after a crash or restart.
- **The scheduler:** item states and transitions, readiness across repos,
  and the shared limits.
- **The integrator:** a separate agent or not, how it resolves conflicts,
  which checks it runs, and how it decides to ask the human.
- **The agent adapter:** what an adapter must provide (start, stop,
  permission policy, sandbox, report back) and how Claude Code fits it.
- **Item handoff:** what an item agent receives (spec, dependency reports,
  repo profile) and what it must return (report, proposed items,
  questions).
- **Repo profile:** test commands, scoped tests, files that conflict every
  time, and cache warming.
- **Notifier and tracker adapters,** and the tuios integration points.
