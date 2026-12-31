---
pr: 34
title: "PR 34: Several repos: snapshots, consumes, cross-repo final check"
blocked_by: [33]
---
Part of the Conflux first version (parent issue: {PARENT}).

Blocked by: PR 33. The GitHub "blocked by" links are the record; this line is for readers.

## Goal

For an item with dependencies in other repos, create a read-only detached snapshot worktree per (repo, commit) at $CONFLUX_HOME/worktrees/<run>/<repo>/_snap-<short-commit> pinned to that repo's unit branch tip at item start (shared by items with the same commit), record it in item.started, pass it to the prompt and ReadOnlyDirs, and run the item repo's profile `consumes[<repo>]` command with {snapshot} replaced, before the agent starts; refuse with item.failed reason "consumes" if it leaves tracked changes. In the final check, apply consumes with the final unit branch tips in each integrator worktree before the full suite. Add testdata fixture repos `lib` and `app` (Go modules; app's consumes writes go.work).

## Contract / Interface

Item.started data gains "snapshots": [{"repo","commit","path"}].

## Out of scope

Build systems other than what the fixture needs.

## Constraints

Snapshots are never written to; consumes may write only ignored files.

## Acceptance

- End-to-end fake-adapter test with lib and app: app's item builds against lib's merged change; the start event records lib's commit; a consumes that edits go.mod is refused; the final check builds app against lib's unit branch.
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
