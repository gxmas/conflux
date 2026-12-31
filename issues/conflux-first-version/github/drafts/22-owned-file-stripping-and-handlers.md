---
pr: 22
title: "PR 22: Owned-file stripping and handlers"
blocked_by: [21]
---
Part of the Conflux first version (parent issue: {PARENT}).

Blocked by: PR 21. The GitHub "blocked by" links are the record; this line is for readers.

## Goal

Add internal/engine/owned.go: before merging, drop the item's changes to profile-owned files (restore them from the candidate in the integrator worktree after the merge and log owned.stripped), then apply each owned file's handler using the item report's "Owned files" section: `changelog` (add bullets under the given heading, creating Keep a Changelog categories in order), `union` (append lines not present), `regenerate` (run the command), `command` (run the command with the file path and the entries file as arguments). The result is part of the item's merge commit. A failing handler writes item.failed with reason "handler".

## Contract / Interface

Report "Owned files" format: one "### <path>" subsection per file; under it, for changelog, "#### <Category>" headings with bullet lines.

## Out of scope

End-of-run review (PR 33); conflict agent.

## Constraints

Handlers never edit files that are not owned.

## Acceptance

- Tests: an item that edits CHANGELOG.md has its edit dropped and its report entries added under "## Unreleased" / "### Added"; two items adding to the same category merge without conflict; a failing regenerate command fails the item.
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
