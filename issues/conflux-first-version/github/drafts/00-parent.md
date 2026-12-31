---
title: "Implement the first version of Conflux"
---
Build the first version of Conflux: a `conflux` binary in Go, for macOS and Linux, that runs a work unit defined in a folder, spanning one or more git repos, from `conflux start` to local unit branches that are ready and pass the final check across repos. No human is in the loop unless work can't move forward.

Each sub-issue is one pull request. The "blocked by" links between sub-issues form the dependency graph: a sub-issue can start once every issue blocking it is closed.

## Plan and design

- Brief (scope, settled decisions, constraints): `issues/conflux-first-version/brief.md`
- Approach (experiments, build order): `issues/conflux-first-version/approach.md`
- Verification (checks, ending with the Pantry 0.8 replay): `issues/conflux-first-version/verification.md`
- Design: `docs/design/AUTOMATE-WORK-LOCAL-DESIGN.md`

## Shape of the work

- **Spikes:** PR 2 (Claude Code headless contract), PR 3 (git mechanics), PR 7 (Pantry unit as test data).
- **Foundation, one layer per PR:** PRs 1 and 4 to 17.
- **Tracer bullet:** PRs 18 and 19 run a unit end to end with a fake agent.
- **Vertical increments:** PRs 20 to 43 each add one capability on top of the skeleton.
- **Suggested order:** take PRs 25, 26 and 27 right after PR 19, so a real agent runs inside the loop early. Their blocking issues allow it.

## Settled before starting (accepted 2026-12-30)

- `conflux-run` asks the engine for a heavy-step slot over the engine socket (unlike `conflux-agent`), so merge tests keep priority over agent runs. The future OS sandbox must allow that socket.
- PR 32 adds two repo profile fields, `test_paths` and `failed_tests_regex`. When either is missing, the engine reruns the full suite.

## Context for every sub-issue

Conflux is a Go tool that runs a work unit (a graph of items, possibly
spanning several git repos) by running ready items in parallel in their own
worktrees with coding agents and merging finished items into one unit
branch per repo. The design is docs/design/AUTOMATE-WORK-LOCAL-DESIGN.md
(sections "1." to "9."); the first-version plan is
issues/conflux-first-version/ (brief.md, verification.md, approach.md).
Repo: ~/Perso/github/gxmas/conflux (it already holds docs/design/,
issues/ and HANDOFF.md). Go module: github.com/gxmas/conflux (public repo
https://github.com/gxmas/conflux). Every PR keeps `go build ./...`,
`go vet ./...` and `go test ./...` green, adds no network access to tests,
and uses only the Go standard library plus gopkg.in/yaml.v3,
github.com/bmatcuk/doublestar/v4, github.com/fsnotify/fsnotify and
pgregory.net/rapid unless the PR says otherwise.

## Sub-issues

- PR 1: Repo bootstrap
- PR 2: Experiment E1: Claude Code headless contract (blocked by PR 1)
- PR 3: Experiment E2: git mechanics (blocked by PR 1)
- PR 4: Unit model and folder file parser (blocked by PR 1)
- PR 5: Graph check (blocked by PR 4)
- PR 6: Engine config, Source interface, folder source (blocked by PR 4, PR 5)
- PR 7: Pantry 0.8 unit folder as test data (E3) (blocked by PR 6)
- PR 8: Event log (blocked by PR 1)
- PR 9: Core state and reducer (blocked by PR 4, PR 8)
- PR 10: Scheduler decisions, A-to-E reference, property tests (blocked by PR 9)
- PR 11: Snapshot and replay (blocked by PR 9)
- PR 12: Git layer: branches, worktrees, refs (blocked by PR 3)
- PR 13: Git layer: test merges and merge commits (blocked by PR 12)
- PR 14: Repo profile parsing and test scoping (blocked by PR 1)
- PR 15: conflux-agent command (blocked by PR 1)
- PR 16: Agent adapter interface and fake agent (blocked by PR 15)
- PR 17: Engine process, socket, CLI auto-start, status (blocked by PR 8, PR 11)
- PR 18: Engine runs items (walking skeleton, part 1) (blocked by PR 6, PR 10, PR 12, PR 14, PR 16, PR 17)
- PR 19: Merge loop, batches of one (walking skeleton, part 2) (blocked by PR 13, PR 18)
- PR 20: conflux-run and heavy-step slots (blocked by PR 18)
- PR 21: Check runner and the verifying state (blocked by PR 14, PR 19, PR 20)
- PR 22: Owned-file stripping and handlers (blocked by PR 21)
- PR 23: Crash recovery and fault injection (blocked by PR 19)
- PR 24: Controls: pause, pause now, resume, cancel (blocked by PR 19)
- PR 25: Claude Code adapter (blocked by PR 2, PR 16)
- PR 26: Prompt builder (item handoff) (blocked by PR 9, PR 15)
- PR 27: Wire Claude adapter, prompts, policy, environment (blocked by PR 18, PR 25, PR 26)
- PR 28: Verifier agent (blocked by PR 21, PR 27)
- PR 29: Integrator agent for text conflicts (blocked by PR 22, PR 27)
- PR 30: Overlap review (blocked by PR 29)
- PR 31: Batching with bisection (blocked by PR 21)
- PR 32: Rerun rule (blocked by PR 31)
- PR 33: End-of-run owned-file review and final check (blocked by PR 29)
- PR 34: Several repos: snapshots, consumes, cross-repo final check (blocked by PR 33)
- PR 35: Questions, conflux answer, desktop notifier (blocked by PR 18, PR 16)
- PR 36: Budgets: attempts, time, cost (blocked by PR 21, PR 35)
- PR 37: Proposed items (blocked by PR 35)
- PR 38: Unit report (blocked by PR 33, PR 37)
- PR 39: watch, status --follow, edit warning (blocked by PR 6, PR 17)
- PR 40: conflux profile init (blocked by PR 14)
- PR 41: Skill and conflux skill install (blocked by PR 35)
- PR 42: Linux container test target (blocked by PR 1)
- PR 43: Pantry 0.8 replay runbook and script (blocked by PR 7, PR 23, PR 24, PR 28, PR 30, PR 32, PR 34, PR 36, PR 38, PR 39, PR 40, PR 41, PR 42)
