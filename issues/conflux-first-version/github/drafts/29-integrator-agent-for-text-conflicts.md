---
pr: 29
title: "PR 29: Integrator agent for text conflicts"
blocked_by: [22, 27]
---
Part of the Conflux first version (parent issue: {PARENT}).

Blocked by: PR 22, PR 27. The GitHub "blocked by" links are the record; this line is for readers.

## Goal

When MergeNoFF reports conflicts, start an integrator session (role "integrator", kind "conflict") in the _integrator worktree with the hunks, the specs and reports of the item and of every item merged since its base, and the unit goal. It records each conflict with `conflux-agent resolve`, then `done`; the engine builds (profile `build`), stages and calls CommitMerge. An "intent" resolution or a `rework` outcome stops: intent becomes question.asked; rework becomes item.rework (the item returns to running in its worktree with the unit tip merged in and the notes). Two failed integrator sessions on the same conflict become a question. Every resolution is stored in runs/<run>/merges/<n>.json.

## Contract / Interface

Conflux-agent gains `conflux-agent rework --notes <file>` writing outcome {"kind":"rework"}. Merge record {"repo","items","conflicts":[{"file","kind","note"}]}.

## Out of scope

Overlap review (PR 30); batching.

## Constraints

The integrator agent takes no agent slot; it stops after its task.

## Acceptance

- Fake-adapter tests: a mechanical conflict resolved and merged with a build step run; an intent resolution produces a question; rework sends the item back; merge record written.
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
