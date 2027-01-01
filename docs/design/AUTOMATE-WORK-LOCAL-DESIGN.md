# Conflux: design

Design decisions for Conflux, the tool that implements workflow 1. Started
2026-12-30.

## How to use this document

- Read [AUTOMATE-WORK-LOCAL-USE-CASE.md](AUTOMATE-WORK-LOCAL-USE-CASE.md)
  first. Its decisions are fixed unless the human reopens one. Its "Design
  questions to start with" list is the agenda for this document.
- Each design question is discussed one at a time. The recommendation
  comes first, then the rejected alternatives, then the use case decisions
  it depends on, and then only the questions the human must answer. A
  question is recorded here once it is settled.
- No code until the design is done.

## Status

| Question | Status |
|---|---|
| Form and runtime | Settled 2026-12-30 |
| Work unit format | Settled 2026-12-30 |
| Saved state and the event log | Settled 2026-12-30 |
| The scheduler | Settled 2026-12-30 |
| The integrator | Settled 2026-12-30 |
| The agent adapter | Settled 2026-12-30 |
| Item handoff | Settled 2026-12-30 |
| Repo profile | Settled 2026-12-30 |
| Notifier and tracker adapters, tuios integration | Settled 2026-12-30 |

All nine questions from the use case are settled. Open follow-ups are
listed at the end of this document.

**Revised 2026-12-30 after the full trial** (`TRIAL-LOG.md`, which ran all
15 Pantry items to pull request #17). The sections below already include
the changes; this list says where they are:

- Overlap informs by default; holding is opt-in through `serial_with`
  (questions 2 and 4). Reopened and decided by the human.
- Batch merging with bisection, on by default (question 5). Reopened and
  decided by the human. It bends the use case's "merged one at a time":
  items still merge one by one, in queue order, but are tested together.
- Merge-time overlap review, early test merges, build before tests after a
  resolution, the rerun rule, an end-of-run review of owned files, and the
  same review gates for engine commits (question 5).
- Full output saved for every check (question 3).
- "Overlap" and "Risks" report sections; risks shown first (question 7).
- Tracker status stated in the run summary; `conflux start` asks about
  tracker updates (question 9).

## 1. Form and runtime (settled 2026-12-30)

### Decision

- **One binary, `conflux`, written in Go.** It runs as the engine or as a
  client.
- **The engine:** `conflux serve` is a background process, one per user per
  machine. It runs every unit: scheduler, integrators, agents, notifiers,
  source watching. It is the only process that writes run state and the
  event log, and it owns the machine-wide limits.
- **The CLI:** `conflux start`, `status`, `answer`, `pause`, `cancel` and the
  rest talk to the engine over a local socket. If the engine isn't
  running, the CLI starts it in the background. Every command can print
  JSON with `--json`.
- **The always-running service** is the same engine with scanning turned
  on in its config. `conflux service install` registers it with launchd or
  systemd. Installing the service is optional.
- **The skill** is a `SKILL.md` that ships with the binary, and
  `conflux skill install` copies it into place. It calls the CLI with
  `--json`, so it works with any agent that can run shell commands.
- **Files on disk are the truth, and the engine's memory is only a cache.**
  `status` and the live view read the event log directly and work while
  the engine is down. The engine rebuilds everything from disk when it
  starts.
- **An engine crash counts as "pause now".** Agents are child processes of
  the engine and stop with it. Worktrees are kept, and on restart the
  engine resumes from saved work. There's no separate crash-recovery path.
- **Adapters:** the first ones are compiled into the binary (the Claude
  Code agent, the file and GitHub sources, desktop, tuios and tracker
  notifiers). A built-in `exec` adapter runs an outside command and talks
  to it in JSON over stdin and stdout, so third parties can add agents,
  trackers or notifiers without forking. The use case's "custom command"
  notifier is this `exec` adapter. The details belong to the adapter
  questions.
- **Git:** the engine calls the `git` command, not a library. It needs git
  2.38 or newer, for `git merge-tree --write-tree`.
- **Agents' own command-line tools** (`claude` and so on) must already be
  installed. Conflux doesn't bundle them.
- **Platforms:** macOS and Linux natively. Windows only through WSL.

### Rejected

- **No engine, where each `conflux run` process drives one unit.** The
  shared machine-wide limits, first come first served, and priority
  between units would become file locks shared across processes. Nothing
  would resume a unit whose process died.
- **A Claude Code workflow or plugin as the engine.** It breaks "no
  dependency on one coding agent", and a unit that runs for hours
  shouldn't depend on one agent session staying open.
- **An MCP server instead of a skill.** More to build, and the use case
  asks for a skill. An MCP server can wrap the JSON CLI later.
- **A system-wide engine shared by all users.** Agents run with one user's
  credentials and files, so a per-user engine is the right boundary.
- **Rust:** the same single binary, but more effort for this kind of code.
  **TypeScript:** a Node runtime to install, and the Claude CLI's JSON
  stream already gives the adapter what it needs. **Haskell:** hard to
  ship as a binary for every platform, and fewer outside contributors.
- **Native Windows:** the OS sandbox, copy-on-write cache warming and the
  engine socket all differ there. It would roughly double the sandbox
  work.

### Depends on (use case)

- Audience: public, not tied to tuios, one tracker or one agent.
- Three ways to start a unit, all handled by one engine.
- Scale: machine-wide limits shared by all units, so one process owns them.
- Questions saved with the run's state, and the "pause now" control.

## 2. Work unit format (settled 2026-12-30)

### Decision: the file adapter

A unit is a folder, with one Markdown file per item:

```
pantry-0.8/
  UNIT.md          unit settings in front matter; the body is the unit's goal
  items/
    warnings.md    one item: front matter for metadata, the body is the spec
    catalog.md
```

`UNIT.md`:

```markdown
---
status: ready            # the ready signal: draft or ready
repos:
  pantry: { remote: github.com/gxmas/pantry, base: main }
  site:   { path: ~/src/pantry-site, base: main }
unit_branch: release-0.8 # default: conflux/<folder name>
settings:                # optional; overrides engine defaults
  outside_actions: false
  auto_add_proposed: false
  max_agents: 4
---
Goal of the whole unit, in prose. Every item agent receives it.
```

`items/catalog.md`:

```markdown
---
repo: pantry
depends_on: [warnings]           # item IDs; the dependency can be in any repo
touches: [src/Catalog/**]        # optional: files the item expects to change
checks: ["cabal test catalog"]   # optional: commands the engine runs itself
done: false                      # optional: true means done outside the unit
serial_with: []                  # optional: items this one must not run alongside
---
## Goal
...
## Acceptance
...
```

- **Front matter is YAML.**
- **An item's ID is its file name.** IDs are unique within the unit, so a
  dependency on an item in another repo needs no repo prefix.
- **The spec is free Markdown but must have an `## Acceptance` section.**
  The agent or a verifier judges it. `checks` lists commands the engine
  runs itself and doesn't trust the agent to report.
- **Repos are named once in `UNIT.md`, by `path` or `remote`.** The
  engine's config maps a remote to a local clone, so a unit folder can
  move between machines and people. If a remote has no clone listed, the
  unit doesn't start and the engine says why. The engine never clones.
- **The engine never writes to a file source.** Only the human edits it.
  Run state lives elsewhere (question 3).
- **The folder can live anywhere,** including inside one of the repos. The
  service scans the folders listed in its config.
- **`done: true`** marks an item done outside the unit: it doesn't run, and
  its dependents can start. Its spec is passed to dependents in place of a
  report.

### Decision: the GitHub adapter

| Model | GitHub |
|---|---|
| Unit | A parent issue. Its body is the goal, plus an optional fenced `conflux` YAML block for settings and base branches. |
| Ready signal | A `conflux:ready` label on the parent issue |
| Item | A direct sub-issue of the parent. Its body is the spec. |
| Item ID | `owner/repo#N` |
| Item's repo | The sub-issue's repo. A `repo:` line in its `conflux` block can override it. |
| Dependency | Native "blocked by" links. "Depends on" sentences are ignored. |
| `touches`, `checks` | An optional fenced `conflux` block in the sub-issue's body |
| Sub-issue closed as "completed" | Done outside the unit, like `done: true`. Dependents receive its issue text as context. |
| Sub-issue closed as "not planned" | A question for the human before the unit starts |

- **The graph is checked when the unit is marked ready, for both adapters:**
  no cycles, no dependency outside the unit unless it is done, and every
  item has an Acceptance section. If the check fails, the unit doesn't
  start and the problems come back as one question.
- **When a unit starts, the engine lists the items it treats as done**, so
  a wrong assumption shows up in the first status check. The human keeps
  closed work reachable by choosing a base branch that holds it.
- **To verify before building the adapter:** that the GitHub API allows
  sub-issues and "blocked by" links across repos.

### Deferred: GitHub Projects

Not a unit source. Sub-issues and "blocked by" links already carry the
whole model. Projects need the GraphQL API, a token with the `project`
scope, and fields the user has to set up for each project. It may come
later as two optional extras that don't change the model:

- a tracker-update target: with outside actions on, the engine sets a
  Status field per item on a project the user names, giving a board of the
  run;
- a scan location for the service: parent issues whose project Status is
  "Ready" count as marked ready.

### Rejected

- **One file per unit** (YAML, or Markdown with a section per item).
  Prose specs inside YAML are awkward. Splitting one Markdown file depends
  on heading conventions, and one edit makes the whole unit look changed
  to the watcher. One file per item matches one issue per item and tells
  the watcher exactly which item changed.
- **TOML front matter.** YAML is the usual format for front matter.
- **Repo prefixes in dependency IDs.** IDs unique within the unit already
  resolve the repo.
- **The engine writing status into the file.** Item status belongs in run
  state, and in the tracker only when outside actions are allowed.
- **Cloning missing repos automatically.** It adds credentials and disk use
  to a tool that is local-only by default.
- **Refusing to start while any sub-issue is closed.** Busywork in the
  common case, and removing the issue would drop the dependency link.

### Depends on (use case)

- Units come from a file or a tracker, through adapters; file and GitHub
  first.
- The ready signal is a status field in the file, or a label in the
  tracker.
- An item belongs to one repo but can depend on items in other repos.
- "Changing a running unit" needs to know which item changed.
- Outside actions default to off.

## 3. Saved state and the event log (settled 2026-12-30)

### Decision: where state lives

One per-user Conflux home: `$XDG_STATE_HOME/conflux`, which is
`~/.local/state/conflux` by default on macOS and Linux. `CONFLUX_HOME`
overrides it.

```
~/.local/state/conflux/
  engine.lock            held by the running engine, so only one engine runs
  engine.sock            the socket the CLI talks to
  runs/<run-id>/
    events.jsonl         append-only; the record of truth for the run
    snapshot.json        state rebuilt from the log; a cache, safe to delete
    items/<item>/attempt-<n>/
      prompt.md          exactly what the agent was given
      transcript.jsonl   the agent's own output stream
      report.md          what the agent handed back
    report.md            the unit report
  worktrees/<run-id>/<repo>/<item>/
  worktrees/<run-id>/<repo>/_integrator/
```

- **One run per start of a unit.** A unit is identified by its source (the
  folder path, or `owner/repo#N`) and has at most one active run. Run IDs
  look like `pantry-0.8-20261230-1a2b`.
- **Worktrees live in the Conflux home** by default. The engine's config
  can override the location per repo, for example to keep worktrees on the
  same disk as the repo so copy-on-write cache warming works.
  `conflux status` prints the path of every kept worktree.
- **Nothing is written into the repos or the unit folder,** apart from the
  branches and worktrees git needs.

### Decision: the event log

One JSON object per line:

```json
{"seq":42,"t":"2026-12-30T15:04:05Z","v":1,"type":"item.finished","item":"catalog","data":{"commit":"9f3c…","attempt":1}}
```

- **The engine is the only writer.** It appends and syncs to disk before
  acting on the result. A line torn by a crash is dropped on load.
- **The run's state is computed by replaying the log:** item states, the
  merge queue, open questions, attempts and time used. `snapshot.json`
  only speeds this up. `status` and the live view read the log directly,
  and the live view follows the file as it grows.
- **Large output stays out of the log.** Transcripts, reports and the full
  output of every check the engine runs are files, and events point to
  them. Check output is always saved in full, never only a summary.
- **Each item's spec is stored in the log by content hash,** so the engine
  knows what it last saw of the source.
- **Questions are events:** `question.asked` (ID, item, text, options,
  recommendation) and `question.answered` (answer, channel). All answers go
  through the single writer, so the first one wins. Later answers get
  "already answered". The CLI starts the engine when needed, so no answer
  is lost.
- **Every event carries a format version (`v`).** An engine refuses a log
  from a newer major version.

### Decision: resuming after a crash, a restart or "pause now"

All three use the same path. One rule applies to every step with an
effect outside the log: **record the intent, act, record the result, and
on restart compare against git and the tracker.** Git is the truth for
branches, and the log is the truth for decisions.

- **Running items:** the item restarts in its kept worktree, with its
  commits and uncommitted changes in place. If the agent adapter can
  resume its own session (Claude Code's `--resume`), the engine resumes
  it. Otherwise a fresh agent starts with the previous transcript
  attached. An interrupted attempt doesn't count against the attempt
  budget.
- **Merges:** the integrator builds and checks the merge in its own
  worktree, logs `merge.candidate` with the resulting commit, then moves
  the unit branch in one step:
  `git update-ref <unit-branch> <new> <expected-old>`. On restart, if the
  branch is at the candidate, the engine logs `merged`. If the branch is at
  the old commit, the item goes back to the front of the queue. Anything
  else becomes a question for the human.
- **Worktrees and branches** are compared against `git worktree list` and
  the refs. A worktree that exists without its event is reused. A logged
  worktree that is missing means the item restarts from the unit branch.
- **Outside actions** (push, pull request, comment): before retrying, the
  engine checks whether the action already happened, for example whether a
  pull request already exists for the branch.
- **Source changes made while the engine was down:** the engine reads the
  source again, compares it with the hashes in the log, and applies the
  "changing a running unit" rules.
- **Open questions stay open** and aren't sent again on restart. Reminders
  may come later as a notifier setting.

### Decision: cleanup

Nothing is deleted automatically, except an item's worktree when the item
merges (from the use case). `conflux clean <run>` removes a finished run's
worktrees and state when the human asks.

### Rejected

- **SQLite.** You can't follow it or grep it like a text file, the use
  case asks for an append-only log, and a run has only hundreds to a few
  thousand events. An index can be added later.
- **A mutable state file as the truth, with the log as history.** Two
  records that can disagree after a crash.
- **State in each repo (`.git/conflux/`) or in the unit folder.** A unit
  spans repos, the GitHub source has no folder, and the unit folder
  belongs to the human.
- **Agents that outlive the engine.** Settled in question 1: a crash counts
  as "pause now". Agents in tuios panes may be an exception, to settle in
  the tuios question.
- **Worktrees next to each repo** (`~/src/pantry.conflux/<run>/<item>`).
  Easier to find, but they spread across source folders. Available through
  the per-repo override.

### Depends on (use case)

- An append-only event log that every way of watching reads.
- Questions saved with the run's state with IDs tied to items; the first
  answer wins.
- "Pause now" keeps worktrees and resumes from saved work.
- Nothing is deleted automatically, except item worktrees on merge.
- Changes to a running unit are applied as the engine sees them.

## 4. The scheduler (settled 2026-12-30)

### Decision: item states

| State | Meaning |
|---|---|
| `blocked` | At least one dependency isn't merged or done |
| `ready` | Dependencies met; waiting for a slot or for an overlapping item to merge (reason shown) |
| `running` | An agent is working on attempt *n* in the item's worktree |
| `verifying` | The engine is running the item's `checks` and the repo's scoped tests |
| `queued` | Passed its checks; waiting for this repo's integrator |
| `merging` | The integrator is working on it |
| `merged` | On the unit branch |
| `done` | Done outside the unit (`done: true`, or a sub-issue closed as completed) |
| `waiting` | Waiting on the human, with a question ID; remembers the state to return to |
| `dropped` | The human chose to leave it out |

Transitions:

- `blocked` to `ready`: every dependency is `merged` or `done`.
- `ready` to `running`: an agent slot is free, the unit isn't paused, and
  no item in its `serial_with` is unmerged and active. The worktree is created from the current tip
  of the unit branch.
- `running` to `verifying`: the agent reports it is finished. From
  `running`, an agent question moves the item to `waiting`: the session
  ends, the slot is freed, and the answer resumes the session. A time
  budget overrun also moves it to `waiting`.
- `verifying` to `queued`: checks pass. If they fail and attempts remain,
  back to `running` with a fresh agent and the failure report. If attempts
  are used up, to `waiting`.
- `queued` to `merging` to `merged`: one batch at a time per repo; items in
  a batch merge one by one, in queue order, and are tested together.
  Merge failures go back to `running` with a report, or to `waiting`, and
  items after a failing one in its batch return to `queued` (see the
  integrator question).
- `waiting`: the answer decides the next state: retry, return to the
  remembered state, or drop.
- `dropped`: items that depend on it get one question listing them all:
  drop them too, or run them without it.

### Decision: unit states

- **In progress:** something is running, verifying, queued or merging.
- **Waiting on the human:** nothing is moving, and every unfinished item
  waits or depends on one that does.
- **Stuck:** nothing is moving, nothing waits, and the unit isn't finished.
  Treated as a bug, logged, and turned into a question.
- **Final check:** every item is `merged`, `done` or `dropped`. The engine
  runs the check across repos. A failure becomes a question.
- **Complete:** the final check passed. The engine writes the report and
  does any allowed outside actions.
- **Paused** and **cancelled:** the human's controls.

The engine re-evaluates after every event. Nothing polls on a timer.

### Decision: readiness across repos

- A dependency in another repo is met when it is merged into that repo's
  unit branch.
- When the item starts, the engine adds a **read-only snapshot worktree**
  of the other repo, pinned to its unit branch tip at that moment. Items
  starting from the same commit share one snapshot. The start event
  records the commit.
- How the build uses the snapshot (a `cabal.project` path, a Go `replace`,
  an npm link) is defined in the repo profile.

### Decision: choosing among ready items

1. Unit priority, then units first come first served.
2. Within a unit, the item with the longest chain of dependents first.
3. File order breaks ties.

### Decision: overlap (revised after the full trial)

- **Overlap informs by default; it doesn't hold.** Two items whose
  `touches` share files run at the same time. Each agent's prompt shows
  the `touches` of items running at the same time, and each report names
  its overlaps ("Overlap" section, question 7). Conflicts are resolved when
  the second item merges, and the integrator reviews the named overlaps
  even when git merges cleanly (question 5).
- **Holding is opt-in through `serial_with: [ids]`** on an item: it stays
  `ready` while any listed item is `running`, `verifying`, `queued` or
  `merging`, and starts once they merge. For overlaps the human knows will
  be bad, such as two items restructuring the same module.
- Integrator-owned files (such as `CHANGELOG.md`) are never counted as
  overlap.
- Why: in the trial, #14 and #15 both edited `renderListSpans` and ran in
  parallel anyway. Their conflicts were exactly where both agents
  predicted and were resolved at merge. Holding would have cost #14's
  agent time plus its merge (a full suite of about 22 minutes), whether
  or not they clashed. The trial asked for overlap per function, which the
  engine can't know before the work is done.

### Decision: slots

- **Agent slots:** machine-wide; a unit's `max_agents` can limit it
  further. Default: half the cores, at least 2 (7 on a 14-core machine).
  Integrators don't take an agent slot and are never starved of one.
- **Heavy-step slots:** machine-wide, for builds and tests. Default: one
  sixth of the cores, at least 1 (2 on a 14-core machine). In the trial,
  three parallel full `cabal test` runs took 21 to 26 minutes each.
  - Steps the engine runs (`checks`, scoped tests, merge tests, the final
    check) take a slot automatically.
  - Agents run builds and tests through a wrapper on their PATH,
    `conflux-run -- <command>`, which waits for a slot. The agent's
    instructions and the repo profile's commands use it. It can't be
    enforced, but transcripts show whether it was used.
  - Priority when scarce: merge tests, then the engine's checks, then the
    agents' runs. Within a class: unit priority, then first come first
    served.
- Both defaults can be overridden in the engine's config.

### Rejected

- **Polling on a timer.** It delays everything, and the event log already
  signals every change.
- **Starting items on finished but unmerged dependencies** (option C in
  `AUTOMATE-WORK.md`). It brings back deferred work and rework.
- **Building against another repo's live unit branch.** It moves during
  the item's run, so builds can't be reproduced.
- **Integrators taking an agent slot.** Merges would wait behind item work,
  but merges are what unblock the next items.
- **Holding on any overlap without `touches`.** Files aren't known in
  advance, and workflow 1 resolves conflicts at merge anyway.
- **Holding on `touches` overlap by default** (the first version of this
  decision). A fixed wait on every overlap, real or not; the trial showed
  parallel overlapping items resolving cleanly at merge.
- **Overlap checked per function.** The engine can't know which functions
  an item will change before it runs.

### Depends on (use case)

- Machine-wide limits for agents and heavy steps, defaults from the CPU
  count; optional per-unit limits; first come first served with optional
  priority.
- While an item waits, only items that depend on it stall.
- Cross-repo dependencies build against the other repo's unit branch.
- Time and attempt budgets per item; going over becomes a question.
- Pause, pause now and cancel.

## 5. The integrator (settled 2026-12-30)

### Decision: who does what

- **The engine runs the merge loop** as plain code: take from the queue,
  test-merge, run checks, move the branch. A clean merge uses no model.
- **The integrator agent starts only when needed:** when git reports a
  text conflict, when the item's report names overlaps with items already
  merged (the overlap review), and once at the end to review owned files.
  It is a separate agent role with its own instructions and a narrower
  permission policy, started through the agent adapter, working in the
  repo's `_integrator` worktree. It takes no agent slot (question 4) and
  stops when its task is done.
- **The item owns making itself work on the current unit branch.** A clean
  text merge whose tests fail goes back to the item: `running`, with the
  failure report. This counts as an attempt.

### Decision: the merge loop, per repo

The integrator takes every item in the queue at that moment as one
**batch** (often a batch of one). Items are merged one by one, in queue
order, on a candidate in the `_integrator` worktree; the batch is tested
once; the unit branch moves once.

For each item in the batch, in order:

1. **Strip integrator-owned files.** The item's changes to them (such as
   `CHANGELOG.md`) are dropped and logged. Their content comes from the
   item's report.
2. **Test the merge** with
   `git merge-tree --write-tree <candidate> <item-branch>`.
3. **On a conflict,** start the integrator agent to resolve it.
4. **Overlap review:** if the item's report names overlaps with items
   already merged (or earlier in the batch), the integrator agent checks
   them for consistency even when git merged cleanly. A consistency fix
   goes back to the item as rework with notes (in the trial: install and
   upgrade wording, fixed on `item-9`).
5. **Apply the file handlers for owned files** from the repo profile (for
   example, add the report's changelog lines under the right heading, or
   regenerate a lock file). The item's changelog text is checked against
   what has merged so far, not only against the item. A failing handler
   becomes a question.
6. **Build** whenever a conflict was resolved, before going on. (In the
   trial, a "keep both" resolution dropped a bracket.)
7. **Make a merge commit** (`--no-ff`), message `Merge <item-id>: <title>`,
   on the candidate. The owned-file changes are part of it.

Then, for the whole batch:

8. **Check the candidate:** each item's own `checks`, then the repo
   profile's merge test (the full suite by default, can be scoped). Each
   takes a heavy-step slot at top priority. **Full output of every check
   is saved** to a file under the merge record (a lost log cost the trial
   a 21-minute rerun).
9. **On pass:** log `merge.candidate`, move the unit branch with
   `update-ref` (question 3), and mark every item in the batch `merged`.
10. **On failure: bisect by item.** Test the first half of the batch's merge
    commits, then narrow down, until the failing item is found. Items
    before it are merged (the branch moves to the last good merge commit);
    the failing item goes back to `running` with the failure output and the
    reports of items merged since it started; items after it return to the
    queue. When attempts are used up, the item goes to `waiting`.

- **Batching is on by default;** a unit setting turns it off (every batch
  is then one item). In the trial, one full suite for four items instead
  of four saved about 66 minutes on the critical path.
- **Early test merges:** while the integrator is busy, the engine runs
  `git merge-tree` for each queued item against the tip it is expected to
  land on, so conflicts surface early. An idle integrator agent may start
  resolving them.
- **The rerun rule:** when an item comes back after a failed merge test and
  its fix changes only test files, the merge test reruns only the failed
  tests plus the scoped tests. A change to any other file reruns the full
  merge test.
- **Review gates:** the engine never commits with `--no-verify`, so the
  repo's own hooks run on every commit, the integrator's included.
- If the unit branch moved during the merge (for example the human
  committed to it), `update-ref` fails. The engine logs it and starts the
  batch again on the new tip. That is not a question.

### Decision: end-of-run review of owned files

Before the final check across repos, one integrator agent pass reviews
the integrator-owned files (such as the whole changelog section) against
what was merged, and searches for leftover "for now" or "not yet" text. In
the trial, earlier entries went stale four times as later items landed.
Its fix is committed by the engine on the unit branch, after its checks
pass.

### Decision: merge commits

One merge commit per item. The agent's own commits stay as they are, and
`git log --first-parent` shows one line per item. A conflict resolution is
recorded in its merge commit. The final pull request can still be squashed
or rebased on GitHub.

### Decision: the integrator agent

It receives the conflicting hunks; the specs and reports of the item being
merged and of every item merged since that item started; and the unit's
goal. It sorts every conflict into one kind:

| Kind | Example | Action |
|---|---|---|
| Mechanical | Both sides add to a list or import block | Resolve, combining both |
| Compatible | Both change one function for different, compatible reasons | Resolve, keeping both intents, and explain how |
| Intent conflict | Both change behavior and nothing in the specs or unit goal says which wins | Stop and ask |

It may also send the item back as rework (for example, the item was built
on code that has since changed shape): the item returns to `running` in a
worktree updated from the new tip, with the integrator's notes.

It must not add features, rewrite either side's approach, or touch code
beyond the conflict and what is needed to build. It resolves hunk by hunk
with the code's structure in mind, not by joining text. After resolving,
the loop continues at step 4.

### Decision: the verifier agent (the `verifying` state)

- **On by default; a unit setting turns it off.** A fresh agent reads the
  spec's Acceptance section and the item's diff and judges whether the
  item meets it. With no human reviewing items, it is the main guard
  against an agent marking its own work done.
- It runs after the engine's `checks` and scoped tests pass. The item keeps
  its agent slot from `running` through `verifying`.
- A pass sends the item to `queued`. A fail sends it back to `running` with
  the verifier's findings and counts as an attempt.

### Decision: when the integrator asks the human

- an intent conflict;
- an integrator agent failing twice on the same conflict;
- a failing file handler;
- a failing final check across repos;
- a state on restart the engine can't explain (question 3).

Each question has the hunks, both specs, both reports, what was tried, the
options, and a recommendation. Every resolved conflict goes into a merge
record (files, kind, how resolved), which feeds the unit report's
"conflicts resolved and how".

### Rejected

- **An integrator agent for every merge.** Costs tokens and time on the
  common clean case, and adds little beyond the tests.
- **The integrator agent fixing failing tests.** It doesn't know the item's
  intent, and it would mix one item's work into another's merge. The
  trial's lesson: deferred work goes back through an agent with the
  reports.
- **Sending every conflict back to the item.** A mechanical conflict would
  cost a whole attempt and a new place in the queue.
- **Rebasing items.** The same conflict can come up once per commit, and it
  rewrites the commits the reports point to.
- **Squashing each item into one commit.** Loses the agent's commits from
  the unit branch.
- **No verifier by default.** Leaves the agent as the only judge of its own
  work.
- **Testing each item separately** (the first version of this decision).
  One full suite per item made test runs the main cost in the trial.
- **Starting dependents speculatively from pre-rebased branches** (a trial
  option). Brings back rework when a merge fails; batching and early test
  merges get most of the time back without it.

### Depends on (use case)

- Agents do the merging; the human comes in only when work can't move
  forward.
- Files that conflict every time are owned by the integrator.
- The unit report includes conflicts resolved and how.
- Outside actions belong to the engine.

## 6. The agent adapter (settled 2026-12-30)

### Decision: the interface

```go
type Adapter interface {
    Capabilities() Capabilities        // resume, cost reporting, native sandbox, needed network hosts and credentials
    Start(ctx, Task) (Session, error)
}

type Session interface {
    Events() <-chan Event              // progress, tool use, tokens and cost; for the transcript and live view
    Wait() (Exit, error)               // returns when the agent process exits
    Stop(mode StopMode)                // graceful (pause) or now (pause now, cancel)
    ResumeToken() string               // saved in the log; resumes a session after an answer or a crash
}
```

- `Task` holds the role (item, integrator, verifier), worktree, prompt
  file, read-only snapshot folders, permission policy, time limit,
  remaining cost budget, model for the role, and an optional resume token
  with an answer to deliver.
- **Adapters never decide outcomes.** They start, stop and stream events,
  nothing else. Retries and interpretation stay in the engine.

### Decision: results through `conflux-agent`

The engine puts a `conflux-agent` command on each agent's PATH:

| Command | Effect |
|---|---|
| `conflux-agent done --report report.md` | Finished. The report is checked against the required sections and refused with a clear error if one is missing. |
| `conflux-agent ask --question ... --option ... --recommend ...` | A question for the human. The command tells the agent to end its session. |
| `conflux-agent propose --title ... --spec spec.md --depends-on ...` | Proposes a new item; by default it becomes a question. |
| `conflux-agent resolve --file ... --kind mechanical\|compatible\|intent --note ...` | The integrator's record of each conflict |
| `conflux-agent verdict pass\|fail --findings findings.md` | The verifier's verdict |

- The command only checks its input and writes into the attempt's output
  folder. It doesn't talk to the engine, so the sandbox needn't allow the
  engine socket. The engine reads the folder when the agent exits.
- An agent that exits without a result is a failed attempt ("no outcome").

### Decision: safety

- **One agent-neutral policy (layer 1):** write access to the worktree and
  the repo profile's shared build caches; write access to the repo's
  shared `.git` folder (worktree commits store objects there); read access
  to snapshots; allowed network hosts.
- **Commands: everything is allowed except a deny list.** Denied by
  default: `git push`, `git remote`, `gh`, changes to global git config,
  and deleting files outside the worktree. The adapter translates the
  policy into its agent's own permission format.
- **Minimal environment:** agents get only the credential their adapter
  declares. `GH_TOKEN`, `SSH_AUTH_SOCK`, cloud credentials and similar are
  left out, so "agents never push" holds even with the sandbox off.
- **The OS sandbox (layer 2) is built by the engine,** wrapping the command
  line the adapter returns, so every agent gets the same one: a generated
  `sandbox-exec` profile on macOS, bubblewrap on Linux, and a small local
  proxy that only lets allowed hosts through. Optional at first, per the
  use case. Agents' native sandboxes are not used.

### Decision: Claude Code

| Need | Claude Code |
|---|---|
| Start | `claude -p --output-format stream-json --verbose --session-id <uuid>`, run in the worktree, prompt on stdin |
| Role instructions | `--append-system-prompt-file` |
| Permission policy | A generated `--settings` file with allow and deny rules, plus `--add-dir` for snapshots. Headless, so anything not allowed is refused, never prompted for. |
| Resume | `claude -p --resume <session-id>` with the answer as the new message |
| Cost budget | Cost from the stream's final result; `--max-budget-usd` set to the unit's remaining budget |
| Live view and transcript | Stream-json events saved as `transcript.jsonl` |
| Stop | Interrupt, then terminate after a grace period |
| Model per role | `--model` |

The engine chooses the session ID, so the resume token is known before the
agent prints anything.

### Decision: other agents

Through the `exec` adapter (question 1): an outside program reads the
`Task` as JSON on stdin and writes events as JSON lines on stdout. An agent
that can't report cost makes a unit's cost limit unavailable, and the
engine warns when the unit starts.

### Rejected

- **A result file in a fixed format.** Mistakes are found only after the
  agent exits, too late to fix them.
- **Claude Code's `--json-schema` structured output.** Claude only, and an
  item may need several outputs, not one final object.
- **An MCP server for results.** Not every agent supports MCP, and the
  sandbox would have to allow a socket.
- **The Claude Agent SDK.** TypeScript and Python only; the CLI's JSON
  stream gives everything needed.
- **Adapters making policy decisions.** Engine logic in every adapter, and
  agents behaving differently.
- **An allow list of commands.** Agents would hit refusals for ordinary
  tools and stall into questions.
- **Using the agent's native sandbox first.** Other agents would get none,
  and its behavior isn't under Conflux's control.

### Depends on (use case)

- Pluggable agents; Claude Code first and the default.
- Safety layers 1 to 3.
- Budgets, including an optional cost limit per unit.
- Questions saved with state; "pause now" resumes from saved work.

## 7. Item handoff (settled 2026-12-30)

### Decision: what an item agent receives

**Role instructions** (the same for every item, passed as the system
prompt addition): work only in this worktree and commit on this branch;
don't edit integrator-owned files, put those entries in the report; run
builds and tests through `conflux-run`, scoped tests only; never leave
work out silently, propose an item or ask; don't do another item's work;
finish with `conflux-agent done`.

**The prompt** (`prompt.md`, saved with the attempt):

| Section | Content |
|---|---|
| Unit | The unit's goal |
| Your item | ID, full spec, `touches`, `checks`, branch |
| The rest of the unit | One line per other item (ID, title, repo, state); items running at the same time also show their `touches` |
| Dependencies | Full reports of direct dependencies; only the "Built" section of indirect ones; spec or issue text for items done outside the unit |
| Already on the unit branch | One line per merged item it doesn't depend on (makes hidden dependencies visible) |
| Other repos | For each cross-repo dependency: snapshot path, commit, and how the build uses it (repo profile) |
| How to work in this repo | From the repo profile: build command, scoped test command, owned files and their entry format, conventions |
| Limits | Attempt *n* of *N*, time limit, budget left |
| Previous attempt | Retries only: what failed (check output, verifier findings, merge test failure or integrator notes) and the previous report. The worktree keeps earlier commits; the agent decides whether to build on them or reset. |

On resume after an answer, the new message is just the question and its
answer.

### Decision: what an item agent returns

- **Commits on its item branch, `conflux/<unit>/<item>`.**
  `conflux-agent done` refuses uncommitted changes or zero commits, unless
  the agent passes `--no-change` with a reason.
- **A Markdown report with fixed `##` sections,** checked by
  `conflux-agent`:

| Section | Content |
|---|---|
| Built | What exists now that didn't before |
| Decisions | Choices made where the spec was unclear, each with its reason |
| Deviations | Where the result differs from the spec, and why |
| Left out | Anything not done; each entry must name a proposed item or a question |
| Overlap | Other items this one shares code with, and what is shared; the integrator checks each at merge time |
| Risks | Findings the human should see even though nothing blocks (in the trial: Pantry 0.7.0 dropping installs after a downgrade). Shown first in the run summary and the pull request. |
| For review | Notable non-blocking design choices, collected into the unit report (answers the open point in `TRIAL-LOG.md`) |
| Owned files | Entries for integrator-owned files, in the format the repo profile asks for |
| Tests | What was run, through which command, and the result |

  Soft limit of about 150 lines: `conflux-agent` warns but accepts.
- **Proposed items** through `conflux-agent propose`, in the same shape as
  an item file (front matter and spec).
- **Questions** through `conflux-agent ask`.

### Decision: the verifier and the integrator

- **The verifier** gets the spec, the diff against the item's starting
  point, the item's report, and the check results. Not the transcript.
- **The integrator** gets what question 5 lists.

### Decision: where accepted proposed items live

**In the run only.** An accepted proposal (by the human, or automatically
when the unit's setting allows) lives in the event log and in
`runs/<run>/proposed/<id>.md`. It runs like any other item, the unit
report lists it as added during the run, and `conflux status` marks it.
`conflux export-proposed <run>` writes the files into the unit folder when
the human asks. For a GitHub unit with outside actions on, the engine
creates it as a sub-issue of the parent. The engine still never writes to
a file source.

### Rejected

- **Every dependency's full report, indirect ones included.** The last
  item of a 30-item unit would carry most of the unit's history.
- **Only the item's own spec.** The agent can't tell what belongs to other
  items; the trial showed agents doing work outside their item.
- **A JSON report.** Markdown with fixed headings reads well for people and
  agents and is still easy to check.
- **Giving the verifier the transcript.** It would judge the reasoning, not
  the result.
- **Resetting the worktree on every retry.** Earlier commits are often
  mostly right.
- **Writing accepted proposals into the unit folder.** The engine would
  become a second writer, trigger its own watcher, and clash with the
  human's edits.

### Depends on (use case)

- Questions stand on their own.
- Proposed items become questions by default; a setting adds them
  automatically.
- The unit report includes decisions, work left out or proposed, and
  questions answered.
- Files that conflict every time are owned by the integrator.

## 8. Repo profile (settled 2026-12-30)

### Decision: where it lives

- **`.conflux.yaml` in the repo,** shared by everyone who runs Conflux on it.
- **An override at `~/.config/conflux/repos/<name>.yaml`.** When both
  exist, the override wins field by field.
- **Read from the base branch when the run starts,** with its hash logged.
  Items that change the profile don't affect their own run.
- **`conflux profile init <repo>`** drafts a profile by detecting the build
  tool (cabal, go, npm, cargo, make and so on). The engine never writes it
  into the repo by itself.
- **A repo with no profile: the unit refuses to start.** The engine names
  the repo and suggests `conflux profile init`. No fallback to detection.

### Decision: what it holds

```yaml
version: 1
build: "cabal build all"
test:
  full: "cabal test all"
  scoped: "cabal test {targets}"        # how to run only some tests
  scope:                                # which tests cover which files
    - paths: ["src/Catalog/**", "test/Catalog/**"]
      targets: ["catalog-test"]
merge_test: full                        # full | scoped | a command
owned_files:
  - path: CHANGELOG.md
    handler: changelog                  # add the report's entries under a heading
    heading: Unreleased
  - path: package-lock.json
    handler: regenerate
    command: "npm install --package-lock-only"
caches: ["~/.cabal/store"]              # shared caches agents may write to
warm:
  copy: ["dist-newstyle"]               # copied from the integrator worktree into new worktrees
  setup: "cabal update"                 # optional command run once per new worktree
network: ["hackage.haskell.org"]        # extra hosts the sandbox allows
consumes:                               # how to build against another repo's snapshot
  pantry-lib: "printf 'packages: . {snapshot}\n' > cabal.project.local"
conventions: |                          # optional short notes for agents
  Use the existing Error type for new failures.
```

- **Scoped tests:** the engine works out targets from the item's changed
  files using `scope`. If any changed file matches no entry, the full suite
  runs. Scoped runs apply to the engine's checks and are what agents are
  told to run.
- **Owned-file handlers (built in):** `changelog` (add the report's entries
  under a heading), `union` (keep both sides' lines), `regenerate` (run a
  command), `command` (pass the file and entries to a script).
- **Cache warming:** `warm.copy` folders are copied from the `_integrator`
  worktree with copy-on-write (`cp -c` on macOS, `cp --reflink=auto` on
  Linux). The integrator builds once at run start, alongside the first
  items. Items that start before it finishes start cold; nothing waits.
- **Cross-repo builds (`consumes`):** run in the item's worktree, with
  `{snapshot}` replaced by the snapshot path, before the agent starts. It
  may only write ignored files (`cabal.project.local`, `go.work`). The
  engine checks that no tracked file changed.
- **The final check across repos:** for every repo with cross-repo
  dependencies, the engine applies `consumes` with the final unit branches
  and runs the full suite. A unit can add a `final_check` command in its
  settings.
- **`conventions`** is only for Conflux-specific notes. Agents read the
  repo's `CLAUDE.md` or `AGENTS.md` themselves.

### Rejected

- **The profile only in the user's config.** Not shared, not reviewed with
  the code. (Still available as the override.)
- **The profile inside the unit.** Repeated in every unit.
- **Agents choosing their own tests.** Unreliable, and it's the agent's word
  on its own work.
- **Test-impact analysis tools.** Language-specific. They can plug in
  through `scoped` as a command.
- **A `consumes` step that edits tracked files** (such as `go.mod` replace
  lines). The edits would be merged onto the unit branch.
- **Falling back to detection when there's no profile.** A wrong guessed
  test command makes checks pass or fail for the wrong reason, the hardest
  failure for an unattended run to notice.

### Depends on (use case)

- The repo profile covers test commands, scoped tests, files that conflict
  every time, and cache warming.
- The final check across repos is always on.
- Cross-repo dependencies build against the other repo's unit branch.
- The sandbox allows only permitted network hosts.
- Trial lessons: integrator-owned changelog, scoped tests, heavy-step
  contention.

## 9. Notifier and tracker adapters, tuios integration (settled 2026-12-30)

### Decision: notifiers

- **Interface:** `Notify(message)`, and `Closed(question ID)` when a
  question is answered elsewhere. A notifier may also take answers.
- **What is sent:** every question, plus unit complete, stuck, and final
  check failed. Item events are off by default. Set in the engine's config;
  a unit can add to it.

| Notifier | Sends | Takes answers |
|---|---|---|
| `desktop` (default) | `osascript` on macOS, `notify-send` on Linux; the text includes the `conflux answer` command to copy | No |
| `tuios` | `tuios ask-human` with the options | Yes, the reply is the answer |
| `tracker` | A comment on the item's issue (outside action, only when allowed) | Yes, by reply |
| `exec` | JSON on stdin to a command; covers phone push services such as ntfy or Pushover | Optional, through `conflux answer` |

### Decision: answer channels

Every channel ends in one engine call, `Answer(question ID, answer,
channel)`; the first answer wins (question 3).

- **CLI:** `conflux answer <run> Q-12 2`, or free text.
- **Skill:** calls the CLI.
- **tuios:** the reply to `ask-human`.
- **Tracker:** a comment containing `/conflux answer Q-12 <answer>`,
  accepted only from users with write access to the repo.

The phone path is a tracker comment through GitHub's mobile notifications,
or an `exec` push.

### Decision: the tracker adapter

- **As a source:** list units marked ready in the configured repos, load a
  unit into the model, and watch it. The engine polls every 60 seconds by
  default, with ETags to spare the rate limit.
- **As a writer, only with outside actions on:** comments for questions and
  the final report; state labels on item issues (`conflux:running`,
  `conflux:waiting`, `conflux:merged`).
- **Item issues close through the pull request.** Each pull request lists
  `Closes owner/repo#N` for its items, so GitHub closes them when the pull
  request merges into the base. The engine never closes an item issue when
  the item merges into the unit branch.
- **Say what the tracker shows.** For a tracker unit, the run summary
  states plainly whether the tracker was updated and when the issues will
  close. `conflux start` (and the skill) ask once about tracker updates
  when the unit doesn't set `outside_actions`; the service can't ask, so
  it keeps the default, off. (In the trial, the human looked at the issues
  for progress and found none.)
- **Credentials:** the engine uses `GH_TOKEN` or `gh auth token` and never
  passes them to agents.

### Decision: tuios

Detected through `TUIOS_SESSION` and the `tuios` command; optional
throughout.

- The `tuios` notifier and answer channel above.
- **Panes are live views.** One pane per agent shows its transcript
  (`conflux watch <run> <item>`), and one pane shows the unit's status.
  Agents stay child processes of the engine, so crash recovery, sandbox
  wrapping and stop controls are the same with or without tuios. This is
  how the use case's "runs agents in panes" is met.

### Note: other pane tools

tuios is an open-source terminal workspace. herdr is the same kind of tool
and may be supported later. Keep the tuios code behind a small interface
(start a view pane, notify, ask and get an answer) so a herdr integration
can sit next to it.

### Rejected

- **GitHub webhooks.** They need a public endpoint.
- **Tracker answers from anyone who can comment.** On a public repo, that
  hands control of an agent to strangers.
- **A comment on every state change.** Noisy; labels show state better.
- **Closing an item issue on merge into the unit branch.** The issue looks
  done while the code isn't on the base, and stays closed if the pull
  request is abandoned.
- **Agents running inside tuios panes.** They would outlive an engine
  crash, need a second way to start, stop and sandbox, and stop being
  headless.

### Depends on (use case)

- Pluggable notifiers, several at once.
- Answers through any channel; the first answer wins.
- Questions answerable from a phone.
- Tracker updates only when outside actions are allowed.
- tuios optional; every feature works without it.

## Open follow-ups

Not design questions from the use case, but things to settle or check
before or during implementation:

- **Verify** that the GitHub API allows sub-issues and "blocked by" links
  across repos (question 2).
- **Engine config file:** its location and full schema (scan locations,
  remote-to-clone map, slot overrides, notifiers, worktree overrides,
  models per role). Pieces are decided across questions 1 to 9; the file
  itself isn't written down.
- **Default budgets:** attempts per item, time per attempt, and how cost
  limits interact with `--max-budget-usd`.
- **CLI surface:** the full command list and the `--json` output shapes the
  skill relies on.
- **The unit report's exact layout,** and the pull request body built from
  it (links between repos, merge order). Decided so far: risks first;
  proposals deduplicated across items before they reach the human (three
  trial items proposed display width independently); the tracker status
  line (question 9). PR #17 in gxmas/pantry is a worked example: what
  changed, where to look closely, breaking changes, release steps,
  testing, proposed follow-ups.
- **Bisection details:** how a batch is split, and whether the scoped tests
  of each item run before the batch's full suite (the trial checked the
  batch on the affected specs first).
- **Build order:** which parts to build first for a usable first version
  (for example: file source, Claude Code adapter, scheduler, integrator,
  CLI, desktop notifier; sandbox, GitHub, tuios later).
