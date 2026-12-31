---
pr: 33
title: "PR 33: End-of-run owned-file review and final check"
blocked_by: [29]
---
Part of the Conflux first version (parent issue: {PARENT}).

Blocked by: PR 29. The GitHub "blocked by" links are the record; this line is for readers.

## Goal

When every item is merged, done or dropped, run per repo an integrator session of kind "owned-review" over the owned files and a search for "for now" and "not yet" text in the unit diff; commit its changes on the unit branch after build and merge test pass. Then run the final check: the full test suite in each repo's integrator worktree plus the unit's `final_check` command; pass writes unit.complete, failure writes a question.

## Contract / Interface

Final_check.started, final_check.passed, final_check.failed{repo, log}.

## Out of scope

Cross-repo builds (PR 34).

## Constraints

The review session may edit only owned files and lines containing the searched phrases.

## Acceptance

- Fake-adapter tests: review changes committed then unit.complete; failing final check produces a question and no unit.complete.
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
