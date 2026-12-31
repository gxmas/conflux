---
pr: 30
title: "PR 30: Overlap review"
blocked_by: [29]
---
Part of the Conflux first version (parent issue: {PARENT}).

Blocked by: PR 29. The GitHub "blocked by" links are the record; this line is for readers.

## Goal

When a merged item's report has a non-empty "## Overlap" section naming items already merged (or earlier in the same batch), start an integrator session of kind "overlap" after the clean merge and before checks, with both items' specs and reports and the diff. `done` continues; `rework` sends the item back with notes; the review result is added to the merge record.

## Contract / Interface

Overlap section lines must start with "- <item-id>:"; items not in the unit are ignored with a warning event.

## Out of scope

Comparing items that don't name each other.

## Constraints

No review when the Overlap section is empty or names only unmerged items.

## Acceptance

- Fake-adapter tests: overlap naming a merged item triggers the review; rework sends it back with notes in the next prompt; an empty section triggers nothing.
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
