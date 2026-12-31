---
pr: 23
title: "PR 23: Crash recovery and fault injection"
blocked_by: [19]
---
Part of the Conflux first version (parent issue: {PARENT}).

Blocked by: PR 19. The GitHub "blocked by" links are the record; this line is for readers.

## Goal

Add internal/engine/reconcile.go run at engine start for each restored run, per docs/design/AUTOMATE-WORK-LOCAL-DESIGN.md section 3 ("resuming after a crash"): running items restart in their kept worktree (attempt not counted, Interrupted incremented, ResumeToken passed when the adapter supports resume); merge.candidate without item.merged is resolved by comparing the unit branch with the candidate (equal: write item.merged; at the old commit: requeue at the front; otherwise: write a question.asked); worktrees are compared with gitx.Worktrees (exists without event: reuse; logged but missing: restart from the unit branch). Add a test-only fault hook: env CONFLUX_FAULT=<point> makes the engine exit with code 137 at that point.

## Contract / Interface

Fault points "item.running", "merge.after_candidate", "merge.after_update_ref", "worktree.after_add".

## Out of scope

Pause and cancel (PR 24).

## Constraints

The fault hook compiles in all builds but is inert unless the env var is set.

## Acceptance

- For each fault point, an end-to-end test kills the engine there, restarts it, and asserts the unit completes with no duplicate merge commits and correct attempt counts.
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
