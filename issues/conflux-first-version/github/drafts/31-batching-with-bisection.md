---
pr: 31
title: "PR 31: Batching with bisection"
blocked_by: [21]
---
Part of the Conflux first version (parent issue: {PARENT}).

Blocked by: PR 21. The GitHub "blocked by" links are the record; this line is for readers.

## Goal

Change StartMerge handling so the batch is the whole queue for the repo (unit setting `batching: false` restores batches of one): merge items one by one in queue order on the candidate (each with its own merge commit, owned files and conflict handling), run checks once for the batch, move the unit branch once. On failure, bisect over the batch's merge commits (reset the integrator worktree to a prefix, rerun the merge test) to find the first failing item; move the branch to the last good merge commit (items before it merged), send the failing item back with its log, return the items after it to the queue front.

## Contract / Interface

Batch.started{repo, items}, bisect.step{good, bad, testing}, merge.candidate{items}.

## Out of scope

Early test merges; speculative starts.

## Constraints

A batch where the first item fails merges nothing.

## Acceptance

- Fake-adapter tests: a batch of 3 that passes moves the branch once with three merge commits; a batch of 3 whose middle item breaks the merge test merges the first, sends back the second, requeues the third; batching false gives three separate test runs.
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
