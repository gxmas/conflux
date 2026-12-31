---
pr: 21
title: "PR 21: Check runner and the verifying state"
blocked_by: [14, 19, 20]
---
Part of the Conflux first version (parent issue: {PARENT}).

Blocked by: PR 14, PR 19, PR 20. The GitHub "blocked by" links are the record; this line is for readers.

## Goal

Add internal/engine/checks.go: after item.finished, move the item to verifying, run the item's `checks` and the profile's scoped tests (profile.ScopedTargets over gitx.ChangedFiles from the item's base) in its worktree under a check-class heavy slot, save full output to runs/<run>/items/<item>/attempt-<n>/checks/<k>.log, then item.queued on pass or item.failed with the log path on failure (a new attempt starts with a fresh agent while attempts remain, default 3). In the integrator, run each merged item's checks and the profile's merge test (full by default) in the _integrator worktree under a merge-class slot before UpdateRefCAS; on failure reset the candidate and send the item back with the log. Also run the profile's `build` before tests.

## Contract / Interface

Events check.started{kind, command}, check.passed{kind, log}, check.failed{kind, log}.

## Out of scope

Verifier agent (PR 28); rerun rule (PR 32); batching (PR 31).

## Constraints

Output is always saved in full; commands run through `sh -c` with the worktree as working directory.

## Acceptance

- End-to-end tests with the fake adapter: a failing scoped test sends the item back with the log path in the next attempt's events; a failing merge test sends the item back and leaves the unit branch unmoved; logs exist on disk.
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
