---
pr: 7
title: "PR 7: Pantry 0.8 unit folder as test data (E3)"
blocked_by: [6]
---
Part of the Conflux first version (parent issue: {PARENT}).

Blocked by: PR 6. The GitHub "blocked by" links are the record; this line is for readers.

## Goal

Add testdata/units/pantry-0.8/ (UNIT.md and one items/<n>.md per issue) transcribing the 14 Pantry 0.8 issues of gxmas/pantry with their dependencies from the table in docs/design/TRIAL-LOG.md "The work unit", #6 depending on #11. Read issue bodies with `gh issue view <n> --repo gxmas/pantry`. Repo `pantry` with remote `github.com/gxmas/pantry`, base `main`, unit_branch `release-0.8`. Add docs/experiments/e3-pantry-unit.md listing any issue that did not fit the item format and why.

## Contract / Interface

A test in internal/source/folder loads the folder with a config mapping the remote to a temp dir and expects zero graph problems and 14 items.

## Out of scope

Changing the item format; running the unit.

## Constraints

Specs keep the issues' acceptance criteria under "## Acceptance"; no other rewording beyond formatting.

## Acceptance

- `go test ./internal/source/folder -run Pantry` passes; the E3 doc exists.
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
