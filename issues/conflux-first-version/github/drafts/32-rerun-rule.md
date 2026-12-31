---
pr: 32
title: "PR 32: Rerun rule"
blocked_by: [31]
---
Part of the Conflux first version (parent issue: {PARENT}).

Blocked by: PR 31. The GitHub "blocked by" links are the record; this line is for readers.

## Goal

When an item returns after a failed merge test and its new commits change only test files (files matched by a profile field `test_paths` you add, default ["test/**", "tests/**", "**/*_test.*", "**/*Spec.hs"]), the next merge test reruns only the previously failed tests plus the scoped tests; any other changed file reruns the full merge test.

## Contract / Interface

Profile gains `test_paths []string`. check.started gains {"rerun": "failed+scoped" | "full"}. Failed test names are taken from a profile field `failed_tests_regex` applied to the saved log; without it, the rule falls back to full.

## Out of scope

Test-impact analysis.

## Constraints

Missing data always falls back to full.

## Acceptance

- Tests: test-only fix gives "failed+scoped"; source fix gives "full"; no regex gives "full".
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
