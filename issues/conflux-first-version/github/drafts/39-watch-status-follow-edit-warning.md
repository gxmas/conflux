---
pr: 39
title: "PR 39: watch, status --follow, edit warning"
blocked_by: [6, 17]
---
Part of the Conflux first version (parent issue: {PARENT}).

Blocked by: PR 6, PR 17. The GitHub "blocked by" links are the record; this line is for readers.

## Goal

Add `conflux watch <run> <item>` (follows the current attempt's transcript.jsonl and prints tool use and text), `conflux status --follow` (follows events.jsonl with eventlog.Follow and reprints a compact table on change), and the edit warning: the engine watches the unit folder with fsnotify, compares source.SpecHashes with the hashes in run.started, and writes source.changed{items}; status shows "unit folder changed after start: <items>; changes are not applied in this version".

## Contract / Interface

Source.changed{items []string}.

## Out of scope

Applying changes to a running unit.

## Constraints

Watch and status work with the engine stopped.

## Acceptance

- Tests: editing an item file mid-run produces source.changed and the status warning; status --follow prints a new line after an appended event.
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
