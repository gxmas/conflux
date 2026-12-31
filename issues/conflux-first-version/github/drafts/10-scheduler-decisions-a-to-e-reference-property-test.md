---
pr: 10
title: "PR 10: Scheduler decisions, A-to-E reference, property tests"
blocked_by: [9]
---
Part of the Conflux first version (parent issue: {PARENT}).

Blocked by: PR 9. The GitHub "blocked by" links are the record; this line is for readers.

## Goal

Add internal/core/decide.go: a pure function that returns the commands to issue next across all active runs, per section 4 of the design ("choosing among ready items", "slots", serial_with, priority, first come first served). Add the A-to-E reference test and property tests with pgregory.net/rapid.

## Contract / Interface

- `type Limits struct { Agents, Heavy int }`; `type Usage struct { Agents, Heavy int }`
- `type Command interface{ isCommand() }`
- `type StartItem struct { RunID, Item string; Attempt int }`
- `type StartMerge struct { RunID, Repo string; Items []string }`: batch = whole queue for that repo, or the first item when batching is off.
- `type StartFinalCheck struct { RunID string }`; `type CompleteRun struct { RunID string }`
- `func Decide(runs []*RunState, lim Limits, use Usage) []Command`
- Order: run Priority (higher first), then run start order; within a run, graph.LongestChain descending, then item ID. No StartItem for paused runs. An item is held while any item in its SerialWith is running, verifying, queued or merging. One StartMerge per repo at a time. A unit's MaxAgents caps its running items.

## Out of scope

Heavy-slot accounting for checks (PR 20); executing commands.

## Constraints

Pure; deterministic.

## Acceptance

- The A-to-E test drives Decide and Apply with simulated events for finish order B, A, D, C, E and asserts each item starts after exactly the merges in the placement 2 table of docs/design/AUTOMATE-WORK-LOCAL.md (D after B; C after B and A; E after B, A, D, C). Property tests over random acyclic graphs and finish orders assert: no item starts before its dependencies are merged or done; running items never exceed Limits.Agents or MaxAgents; every simulation ends in complete, waiting or stuck.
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
