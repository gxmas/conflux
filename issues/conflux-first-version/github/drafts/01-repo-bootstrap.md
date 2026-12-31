---
pr: 1
title: "PR 1: Repo bootstrap"
blocked_by: []
---
Part of the Conflux first version (parent issue: {PARENT}).

Blocked by: nothing. The GitHub "blocked by" links are the record; this line is for readers.

## Goal

Add the Go project skeleton to the existing repository ~/Perso/github/gxmas/conflux: go.mod for github.com/gxmas/conflux (Go 1.27), cmd/conflux/main.go printing `conflux <version>` for `conflux version`, a Makefile with `build`, `test`, `vet` targets, a README stating what Conflux is and that it is pre-release and links to docs/design/ and issues/, an MIT LICENSE, and .gitignore.

## Contract / Interface

`conflux version` prints one line and exits 0. Version string set through `-ldflags "-X main.version=..."`, default "dev".

## Out of scope

Any engine, CLI framework, or subcommand other than `version`; CI configuration; release tooling.

## Constraints

Docs/design/, issues/ and HANDOFF.md stay unchanged.

## Acceptance

- `make build && ./bin/conflux version` prints `conflux dev`; `make test vet` passes.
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
