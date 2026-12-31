---
pr: 43
title: "PR 43: Pantry 0.8 replay runbook and script"
blocked_by: [7, 23, 24, 28, 30, 32, 34, 36, 38, 39, 40, 41, 42]
---
Part of the Conflux first version (parent issue: {PARENT}).

Blocked by: PR 7, PR 23, PR 24, PR 28, PR 30, PR 32, PR 34, PR 36, PR 38, PR 39, PR 40, PR 41, PR 42. The GitHub "blocked by" links are the record; this line is for readers.

## Goal

Add docs/replay-pantry-0.8.md and scripts/replay-pantry.sh: clone ~/Perso/github/gxmas/pantry into a temp dir at commit 9bf18b7 with a local branch main there and no remote push access, write the repo override profile (cabal build and test commands, scope mapping, CHANGELOG.md owned with the changelog handler, warm copy dist-newstyle), map github.com/gxmas/pantry to the temp clone in a temp config, start testdata/units/pantry-0.8 with a temp CONFLUX_HOME, and after completion print: items merged, full suite result on the unit branch, number of full suite runs, questions asked, total time, total cost, and `git diff --stat <unit-branch> e4b6419` against the trial's result. The runbook lists the human review step: compare each issue's acceptance with the unit branch.

## Contract / Interface

Script exit 0 only when the unit completes and the final full suite passes.

## Out of scope

Pushing, opening pull requests, modifying the real Pantry clone.

## Constraints

The real ~/Perso/github/gxmas/pantry clone is read only.

## Acceptance

- Dry run with CONFLUX_AGENT=fake-noop completes the plumbing up to the first agent start; the real run is executed by the human and its numbers recorded in docs/replay-pantry-0.8.md.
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
