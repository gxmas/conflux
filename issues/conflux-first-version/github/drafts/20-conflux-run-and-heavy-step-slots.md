---
pr: 20
title: "PR 20: conflux-run and heavy-step slots"
blocked_by: [18]
---
Part of the Conflux first version (parent issue: {PARENT}).

Blocked by: PR 18. The GitHub "blocked by" links are the record; this line is for readers.

## Goal

Add heavy-step slots in the engine (default max(1, NumCPU/6), config.Slots.Heavy) and the `conflux-run -- <command>` command (argv[0] dispatch) that asks the engine for a slot over the socket, runs the command, streams its output, and releases the slot. Priority when slots are scarce: merge tests, then engine checks, then agent runs; within a class, run priority then request order.

## Contract / Interface

Rpc "slot.acquire" Args {"class":"merge|check|agent","run_id","item"} -> Data {"token"} (blocks until granted); rpc "slot.release" Args {"token"}; `func (e *Engine) AcquireHeavy(ctx, class, runID, item string) (release func(), err error)`.

## Out of scope

Running profile commands (PR 21); sandbox socket access.

## Constraints

A crashed conflux-run releases its slot when its socket connection closes.

## Acceptance

- Tests: with Heavy=1, two conflux-run calls run one after the other; a merge-class request queued behind an agent-class request is granted first; killing a conflux-run frees the slot.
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
