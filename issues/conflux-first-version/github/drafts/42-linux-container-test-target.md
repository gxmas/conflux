---
pr: 42
title: "PR 42: Linux container test target"
blocked_by: [1]
---
Part of the Conflux first version (parent issue: {PARENT}).

Blocked by: PR 1. The GitHub "blocked by" links are the record; this line is for readers.

## Goal

Add a Dockerfile.test (golang image plus git >= 2.38) and a `make test-linux` target that runs `go test ./...` inside it, and a GitHub Actions workflow running `make test` on macos-latest and `make test-linux` on ubuntu-latest.

## Contract / Interface

`make test-linux` exits non-zero on any test failure.

## Out of scope

Release builds; real-agent tests in CI.

## Constraints

Tests needing osascript or a real agent are skipped on Linux CI by build tags or runtime checks.

## Acceptance

- `make test-linux` passes locally with Docker.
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
