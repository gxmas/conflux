---
pr: 24
title: "PR 24: Controls: pause, pause now, resume, cancel"
blocked_by: [19]
---
Part of the Conflux first version (parent issue: {PARENT}).

Blocked by: PR 19. The GitHub "blocked by" links are the record; this line is for readers.

## Goal

Add rpc and CLI commands `conflux pause <run>`, `conflux pause --now <run>`, `conflux resume <run>`, `conflux cancel <run>`, and `conflux clean <run>`, per the use case: pause (running items finish; nothing new starts or merges), pause now (sessions stopped with StopNow; worktrees kept; resume restarts from them the same way as crash recovery), cancel (everything stops; branches and worktrees kept), clean (removes a finished or cancelled run's worktrees and run dir after confirmation; `--yes` skips it).

## Contract / Interface

Rpc "pause" {"run_id","now":bool}, "resume" {"run_id"}, "cancel" {"run_id"}, "clean" {"run_id"}.

## Out of scope

Deleting branches; any automatic deletion.

## Constraints

Clean refuses an active run.

## Acceptance

- End-to-end tests with fake agents that sleep: pause lets the running item finish and starts nothing; pause --now stops it and resume completes the unit; cancel leaves all branches and worktrees; clean removes only that run's files.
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
