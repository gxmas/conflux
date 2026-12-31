---
pr: 36
title: "PR 36: Budgets: attempts, time, cost"
blocked_by: [21, 35]
---
Part of the Conflux first version (parent issue: {PARENT}).

Blocked by: PR 21, PR 35. The GitHub "blocked by" links are the record; this line is for readers.

## Goal

Enforce per-item attempts (default 3) and time per attempt (default 60 minutes, Stop with StopGraceful then StopNow), and the optional unit cost limit (sum of Exit.CostUSD; remaining budget passed as Task.CostLimitUSD). Exceeding any limit becomes a question with options retry, drop, or raise the limit. When the adapter has no CostReport capability and a cost limit is set, warn at start.

## Contract / Interface

Budget.exceeded{kind, limit, used}.

## Out of scope

Cost estimation.

## Constraints

Interrupted attempts do not count against attempts.

## Acceptance

- Fake-adapter tests for each limit producing a question; answering "retry" grants one more attempt.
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
