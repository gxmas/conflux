---
pr: 5
title: "PR 5: Graph check"
blocked_by: [4]
---
Part of the Conflux first version (parent issue: {PARENT}).

Blocked by: PR 4. The GitHub "blocked by" links are the record; this line is for readers.

## Goal

Add internal/graph with a single validation entry point that returns every problem in a unit at once, per docs/design/AUTOMATE-WORK-LOCAL-DESIGN.md section 2 ("The graph is checked when the unit is marked ready").

## Contract / Interface

- `type Problem struct { Item, Field, Message string }`
- `func Check(u *model.Unit) []Problem`. Checks: dependency cycles (message lists the cycle); depends_on or serial_with naming an unknown item; item.Repo not in u.Repos; spec without a "## Acceptance" heading (skipped when Done); duplicate IDs; a RepoRef with neither Path nor Remote; Status not "draft" or "ready".
- `func LongestChain(u *model.Unit) map[string]int`: number of items on the longest path of dependents below each item, used by the scheduler.

## Out of scope

Checking that paths exist or profiles exist (PR 6 and PR 18); any I/O.

## Constraints

Pure functions; deterministic ordering of problems (by item ID, then field).

## Acceptance

- Table tests covering each problem type, a unit with three problems returning all three, and LongestChain on the A-to-E graph from docs/design/AUTOMATE-WORK-LOCAL.md (A:2, B:2, C:1, D:1, E:0).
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
