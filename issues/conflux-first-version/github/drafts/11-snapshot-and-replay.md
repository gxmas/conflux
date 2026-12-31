---
pr: 11
title: "PR 11: Snapshot and replay"
blocked_by: [9]
---
Part of the Conflux first version (parent issue: {PARENT}).

Blocked by: PR 9. The GitHub "blocked by" links are the record; this line is for readers.

## Goal

Add internal/core/replay.go and snapshot.go: rebuild a RunState from an event log, and save/load snapshot.json as a cache, per section 3 of the design.

## Contract / Interface

- `func Replay(runID string, u *model.Unit, events []eventlog.Event) (*RunState, error)`
- `func SaveSnapshot(path string, s *RunState, lastSeq int64) error`: atomic write (temp file plus rename).
- `func LoadSnapshot(path string) (*RunState, int64, error)`
- `func Restore(runDir string, u *model.Unit) (*RunState, error)`: snapshot plus events after its Seq; falls back to full replay if the snapshot is missing or unreadable.

## Out of scope

Reconciling with git (PR 23); the engine.

## Constraints

Restore with or without the snapshot yields identical state.

## Acceptance

- Tests that replay a recorded event sequence, compare against live Apply, delete the snapshot and get the same state, corrupt the snapshot and get the same state.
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
