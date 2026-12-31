---
pr: 19
title: "PR 19: Merge loop, batches of one (walking skeleton, part 2)"
blocked_by: [13, 18]
---
Part of the Conflux first version (parent issue: {PARENT}).

Blocked by: PR 13, PR 18. The GitHub "blocked by" links are the record; this line is for readers.

## Goal

Add internal/engine/integrator.go handling StartMerge with batches of one and no checks: in $CONFLUX_HOME/worktrees/<run>/<repo>/_integrator (created at run start on the unit branch, detached), test with MergeTree, merge with MergeNoFF using message "Merge <item-id>: <title>", write merge.candidate, move the unit branch with UpdateRefCAS, write item.merged, remove the item's worktree. ErrRefMoved: log it, reset the integrator worktree to the new tip, retry. A conflict: write item.failed with reason "conflict" for now. When every item is merged or done, write unit.complete and a minimal runs/<run>/report.md listing merged items.

## Contract / Interface

Uses gitx and core only; no new public API.

## Out of scope

Checks, batching, conflict agent, owned files, final check.

## Constraints

Worktrees of items that failed are kept.

## Acceptance

- End-to-end test with the fake adapter: the A-to-E unit completes; `git log --first-parent <unit-branch>` shows five "Merge" commits; a commit added to the unit branch mid-run triggers one retry and still completes.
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
