---
pr: 37
title: "PR 37: Proposed items"
blocked_by: [35]
---
Part of the Conflux first version (parent issue: {PARENT}).

Blocked by: PR 35. The GitHub "blocked by" links are the record; this line is for readers.

## Goal

Read proposals/<n>.md from an attempt's OutDir. By default each becomes a question (accept or reject); with unit setting `auto_add_proposed: true` it is added directly. Accepted proposals are stored in runs/<run>/proposed/<id>.md, added to the run's graph (cycle check; a cycle makes it a question), and marked "proposed" in status. Exact duplicate titles across items are merged into one proposal listing every proposer. Add rpc and CLI `conflux export-proposed <run> [--to <dir>]` copying accepted proposals into items/ of a folder the user names.

## Contract / Interface

Item.proposed{id, title, by[]}, item.added{id}.

## Out of scope

Near-duplicate detection; writing into the unit folder automatically.

## Constraints

The engine never writes into the source unit folder; export-proposed writes only where --to points.

## Acceptance

- Fake-adapter tests: proposal becomes a question; accepted proposal runs and merges; auto-add skips the question; duplicates merged; export writes files only to --to.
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
