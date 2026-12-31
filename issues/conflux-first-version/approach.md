# Approach: Conflux first version

Status: final

See also: [brief.md](brief.md), [verification.md](verification.md).

## Recommendation

Run three small experiments that could change the design. Then build a
pure, testable core (state machine and scheduler), then a walking skeleton
that runs end to end with a fake agent, then the real pieces, riskiest
first. The model and saved state handle several repos from the first
commit, even though multi-repo is exercised later; that is the rework the
"several repos in the first version" decision avoids.

The design itself is in `docs/design/AUTOMATE-WORK-LOCAL-DESIGN.md`.
Question numbers below refer to its sections.

## Methods

The field is a local workflow orchestration engine in Go.

- **Pure core, outer shell.** State changes are a pure function: (state,
  event) gives new state plus commands; the engine performs the side
  effects. Fits the design's "the log is the truth, state is a replay"
  (question 3). The pattern is from recall (assumption). It makes the
  scheduler and integrator decisions testable without git or agents, and
  log replay is the same function.
- **Ports and adapters.** Source, agent and notifier are interfaces with
  test fakes behind them. Follows the design's adapter interfaces
  (questions 1, 2, 6); the pattern name is from recall (assumption).
  Enables the deterministic fake agent and the later GitHub source.
- **Integration tests on real git in temporary repos.** Git is the truth for
  branches (question 3); mocking it would test the wrong thing.
- **Fault injection for crash recovery.** A test-only hook kills the engine
  at named points. The only way to check "record intent, act, record
  result".
- **Property tests on scheduler invariants** (slots never exceeded, no item
  starts before its dependencies merge, every run ends in a defined unit
  state), with `pgregory.net/rapid` (chosen from recall; assumption). The
  A to E reference covers one order; property tests cover the rest.

What would change this: if the pure core makes the engine awkward to
write, the scheduler can still be tested through the fake agent alone, at
the cost of slower, less exhaustive tests.

## Experiments first

| Experiment | What to observe | How the finding changes the plan |
|---|---|---|
| **E1: Claude Code headless contract**, in a temporary repo | Is `--session-id` honored? Does a deny rule for `git push` in a `--settings` file refuse the command in `-p` mode (not hang waiting for approval)? Does `claude -p --resume <id>` with a new message work after a normal exit and after an interrupt? Is cost in the stream's final result event? How does `--max-budget-usd` stop a session? | Deny rules not enforced headless: add PATH shims for `git` and `gh` that refuse push. Resume failing after an interrupt: "pause now" falls back to a fresh agent with the transcript attached (already in the design). No cost in the stream: the unit cost limit becomes unavailable and the engine warns. |
| **E2: git mechanics** | `git merge-tree --write-tree` output and exit code on a conflict; whether `git commit-tree` skips hooks (expected from recall); `git update-ref <ref> <new> <old>` with a stale old value; `cp -c` of a build folder between worktrees | If `commit-tree` skips hooks, merge commits are made with `git merge --no-ff` in the `_integrator` worktree, and `merge-tree` is used only to test first. Keeps the "never `--no-verify`" constraint. |
| **E3: write the Pantry 0.8 unit folder** from the 14 issues in gxmas/pantry | Does every issue fit the item format (`## Acceptance`, `touches`, `depends_on`)? | Tests the format on real data before the parser hardens. Needed for the final replay anyway. A misfit is raised with the human before changing the format. |

## Build order

Each step is testable on its own.

1. **Model, file source, graph check.** Pure, with fixture tests.
2. **Event log and the pure core:** item and unit states, scheduler choices
   (slots, `serial_with`, longest chain first). Tests: the A to E
   reference, property tests, replay tests.
3. **Git layer:** worktrees, snapshots, test merges, merge commits,
   compare-and-swap `update-ref`. Built from E2's findings.
4. **Walking skeleton:** the engine process and socket, the CLI with
   automatic engine start, `start` and `status`, `conflux-agent`,
   `conflux-run`, the fake agent. One repo, batches of one, from start
   through merge to a minimal report. Every later step plugs into it.
5. **Repo profile and check runner:** heavy-step slots, full output saved,
   scoped test selection, owned-file handlers, refusal without a profile.
6. **Crash recovery and controls:** reconciling with git on restart, pause,
   pause now, cancel, tested with fault injection.
7. **Claude Code adapter** from E1's findings: policy, minimal environment,
   session resume. Then the verifier. Then real-agent smoke tests.
8. **Integrator in full:** conflict agent, overlap review, batching with
   bisection, the rerun rule, the end-of-run review.
9. **Several repos exercised:** snapshots, `consumes`, the final check, with
   the `lib` plus `app` fixture.
10. **Around the core:** questions and answers, the desktop notifier,
    budgets, the report, the skill, `profile init`, `export-proposed`,
    `watch`, the warning for edits during a run.
11. **Last:** `go test ./...` in a Linux container, then the Pantry replay.

Parallel work: steps 5 and 6 can run in parallel after step 4; steps 7
and 9 can run in parallel after step 6. These steps are cut into 43
pull request prompts in [pr-slices.md](pr-slices.md).

## What's needed

- **In place (observed 2026-12-30):** git 2.50.1, Go 1.27.3, Claude Code
  2.1.357, cabal and ghc, Docker, the Pantry clone (base `9bf18b7`,
  reference `e4b6419`).
- **Assumed:** libraries `gopkg.in/yaml.v3` (YAML), `github.com/bmatcuk/doublestar`
  (globs for `touches` and `scope`), `github.com/fsnotify/fsnotify` (edit
  warning), `pgregory.net/rapid` (property tests). Chosen from recall; to
  confirm. Otherwise the Go standard library (`os/exec`, Unix sockets,
  `encoding/json`). Few dependencies suit a public binary.
- **Missing:** a code repository for Conflux, and a cost budget for the
  real-agent runs.

## Limits

- Real agents vary between runs, so the replay can't reproduce the trial's
  exact conflicts.
- E1 checks Claude Code 2.1.357 only; later versions may change the flags.
- Linux is checked with fake agents only.
- The approach doesn't establish that the design's batching or overlap
  choices are right for every repo; the replay is one data point.
