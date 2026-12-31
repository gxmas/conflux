---
pr: 9
title: "PR 9: Core state and reducer"
blocked_by: [4, 8]
---
Part of the Conflux first version (parent issue: {PARENT}).

Blocked by: PR 4, PR 8. The GitHub "blocked by" links are the record; this line is for readers.

## Goal

Add internal/core with the event type constants, the run state, and a pure reducer, per docs/design/AUTOMATE-WORK-LOCAL-DESIGN.md section "4. The scheduler" (item states, transitions, unit states). No I/O.

## Contract / Interface

- `type ItemState string`: "blocked","ready","running","verifying","queued","merging","merged","done","waiting","dropped"
- `type UnitState string`: "in_progress","waiting","stuck","final_check","complete","paused","cancelled"
- Event types (constants): run.started{unit, spec_hashes, profile_hashes, base_commits}, item.started{attempt, worktree, branch, base_commit, snapshots}, item.finished{commit}, item.failed{reason, output}, item.asked{question_id}, verify.started, verify.passed, verify.failed{findings}, item.queued, batch.started{repo, items}, merge.candidate{repo, commit, items}, item.merged{commit}, item.rework{notes}, question.asked{id, item, text, options, recommendation, tried}, question.answered{id, answer, channel}, item.dropped, unit.paused{now}, unit.resumed, unit.cancelled, final_check.started, final_check.passed, final_check.failed{output}, unit.complete
- `type ItemStatus struct { State, ReturnTo ItemState; Attempt, Interrupted int; Branch, Worktree, BaseCommit, Commit, QuestionID string }`
- `type RunState struct { RunID string; Unit *model.Unit; Items map[string]*ItemStatus; Queue map[string][]string; Questions map[string]*Question; Paused, PausedNow, Cancelled bool; Merging map[string][]string }`
- `func NewRun(runID string, u *model.Unit) *RunState`: items with Done start "done", others "blocked", then readiness applied.
- `func Apply(s *RunState, e eventlog.Event) error`: mutates; returns error on an impossible transition.
- `func (s *RunState) Unit() UnitState`

## Out of scope

Choosing what to start (PR 10); persistence (PR 11).

## Constraints

Apply is deterministic and does no I/O; blocked-to-ready is recomputed inside Apply after merged, done or dropped events.

## Acceptance

- Table tests for every transition in section 4, each unit state including "stuck", and an error on an impossible transition (for example item.merged on a running item).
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
