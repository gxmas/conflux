---
pr: 13
title: "PR 13: Git layer: test merges and merge commits"
blocked_by: [12]
---
Part of the Conflux first version (parent issue: {PARENT}).

Blocked by: PR 12. The GitHub "blocked by" links are the record; this line is for readers.

## Goal

Extend internal/gitx with a test merge using `git merge-tree --write-tree` and merge commits made in a worktree with `git merge --no-ff` so hooks run (per docs/experiments/e2-git.md), plus aborting and reading conflicts.

## Contract / Interface

- `type MergeTreeResult struct { Clean bool; Tree string; Conflicts []string }`; `func (r Repo) MergeTree(base, other string) (MergeTreeResult, error)`
- `type MergeResult struct { Commit string; Conflicts []string }`; `func MergeNoFF(worktree, branch, message string) (MergeResult, error)` (leaves the merge in progress when Conflicts is non-empty)
- `func CommitMerge(worktree, message string) (string, error)` (after conflicts are resolved and staged)
- `func AbortMerge(worktree string) error`; `func ResetHard(worktree, commit string) error`

## Out of scope

Deciding what to merge; conflict resolution.

## Constraints

Never pass --no-verify; never use commit-tree to create commits.

## Acceptance

- Tests on temporary repos: clean merge produces a two-parent commit with the given message; a conflict returns the file list and leaves MERGE_HEAD; a pre-commit hook writing a marker file runs on MergeNoFF and CommitMerge.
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
