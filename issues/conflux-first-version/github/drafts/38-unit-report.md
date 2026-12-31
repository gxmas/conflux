---
pr: 38
title: "PR 38: Unit report"
blocked_by: [33, 37]
---
Part of the Conflux first version (parent issue: {PARENT}).

Blocked by: PR 33, PR 37. The GitHub "blocked by" links are the record; this line is for readers.

## Goal

Write runs/<run>/report.md at unit.complete (and on demand with `conflux status --report <run>`) per the use case's "unit report": Risks first (from every report's "## Risks"), then per repo what was built, decisions agents made, conflicts resolved and how (merge records), work left out, proposed follow-ups (deduplicated), questions asked and answers, items done outside the unit, and a line stating that no tracker was updated and no branch was pushed.

## Contract / Interface

Report sections in this order: Risks, Summary per repo, Decisions, Conflicts resolved, Left out, Proposed follow-ups, Questions, Done outside the unit, Outside actions.

## Out of scope

Pull request creation.

## Constraints

Generated only from the event log and saved reports.

## Acceptance

- Golden test from a recorded run directory under testdata.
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
