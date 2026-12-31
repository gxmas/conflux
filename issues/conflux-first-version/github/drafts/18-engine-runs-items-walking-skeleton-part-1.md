---
pr: 18
title: "PR 18: Engine runs items (walking skeleton, part 1)"
blocked_by: [6, 10, 12, 14, 16, 17]
---
Part of the Conflux first version (parent issue: {PARENT}).

Blocked by: PR 6, PR 10, PR 12, PR 14, PR 16, PR 17. The GitHub "blocked by" links are the record; this line is for readers.

## Goal

Add `conflux start <unit-folder>` and the engine run loop up to queued: load the unit through the folder source, refuse on graph problems or a missing repo profile (one message listing all), create unit branches with gitx, write run.started, then loop on core.Decide: for each StartItem create the worktree at $CONFLUX_HOME/worktrees/<run>/<repo>/<item> on branch conflux/<unit>/<item> from the unit branch tip, prepare OutDir runs/<run>/items/<item>/attempt-<n>/, put a bin dir with `conflux-agent` and `conflux-run` symlinks on PathPrepend, set CONFLUX_OUT, CONFLUX_WORKTREE, CONFLUX_BASE, start the configured adapter, and on exit read outcome.json: done gives item.finished then item.queued (no checks yet); no outcome gives item.failed. Adapter selection from config.Agent; tests inject the fake adapter.

## Contract / Interface

Rpc "start" Args {"folder": string} -> Data {"run_id": string}. Run ID format "<unit-name>-<YYYYMMDD>-<4 hex>". `func (e *Engine) RegisterAdapter(name string, a agent.Adapter)`.

## Out of scope

Merging (PR 19); checks and verifier (PRs 21, 28); questions (PR 35); prompts (PR 26).

## Constraints

The engine never writes inside the unit folder; agent slots come from config.Slots.Agents (default max(2, NumCPU/2)).

## Acceptance

- End-to-end test with the fake adapter on a fixture repo and a two-item unit: both items reach "queued", branches and worktrees exist, events.jsonl has the expected sequence; a unit with a missing profile is refused with the repo named.
- `go build ./...`, `go vet ./...` and `go test ./...` pass on the branch.

## Context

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

Plan: issues/conflux-first-version/ (brief.md, approach.md, verification.md, pr-slices.md).
