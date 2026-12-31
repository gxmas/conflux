---
pr: 8
title: "PR 8: Event log"
blocked_by: [1]
---
Part of the Conflux first version (parent issue: {PARENT}).

Blocked by: PR 1. The GitHub "blocked by" links are the record; this line is for readers.

## Goal

Add internal/eventlog: an append-only JSON Lines file per run, per docs/design/AUTOMATE-WORK-LOCAL-DESIGN.md section "3. Saved state and the event log".

## Contract / Interface

- `` type Event struct { Seq int64 `json:"seq"`; T time.Time `json:"t"`; V int `json:"v"`; Type string `json:"type"`; Repo string `json:"repo,omitempty"`; Item string `json:"item,omitempty"`; Data json.RawMessage `json:"data,omitempty"` } ``
- `const FormatVersion = 1`
- `func Open(path string) (*Log, error)`: creates if missing; loads last Seq; refuses a file whose V major is newer.
- `func (l *Log) Append(typ, repo, item string, data any) (Event, error)`: writes one line, fsyncs before returning.
- `func ReadAll(path string) ([]Event, error)`: drops a torn final line; errors on a torn line elsewhere.
- `func Follow(ctx context.Context, path string, fromSeq int64) (<-chan Event, error)`: tails the file.

## Out of scope

Event type definitions (PR 9); snapshots (PR 11).

## Constraints

Single writer per file (the engine); readers never lock.

## Acceptance

- Tests for append and read-back, Seq continuity after reopen, a torn last line dropped, a newer V refused, Follow receiving appended events.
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
