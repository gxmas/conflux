---
pr: 26
title: "PR 26: Prompt builder (item handoff)"
blocked_by: [9, 15]
---
Part of the Conflux first version (parent issue: {PARENT}).

Blocked by: PR 9, PR 15. The GitHub "blocked by" links are the record; this line is for readers.

## Goal

Add internal/prompt building the role instructions and prompt.md for item, verifier and integrator roles, per docs/design/AUTOMATE-WORK-LOCAL-DESIGN.md section "7. Item handoff" (sections: Unit, Your item, The rest of the unit, Dependencies, Already on the unit branch, Other repos, How to work in this repo, Limits, Previous attempt).

## Contract / Interface

- `type ItemInput struct { Run *core.RunState; Item string; Reports map[string]string; Profile *profile.Profile; Snapshots map[string]Snapshot; Attempt, MaxAttempts int; TimeLimit time.Duration; BudgetLeftUSD float64; PreviousFailure, PreviousReport string }`
- `type Snapshot struct { Repo, Path, Commit, Consumes string }`
- `func ItemPrompt(in ItemInput) (system, prompt string)`
- `func VerifierPrompt(spec, diff, report, checkResults string) (system, prompt string)`
- `func IntegratorPrompt(kind string, hunks string, sides []Side, unitGoal string) (system, prompt string)` (kind "conflict" | "overlap" | "owned-review")

## Out of scope

Engine wiring; agent calls.

## Constraints

Direct dependencies get full reports; indirect ones only the "## Built" section; the verifier prompt contains no transcript.

## Acceptance

- Golden-file tests under internal/prompt/testdata for an item with direct and indirect dependencies, a retry, a cross-repo snapshot, and each integrator kind; `go test ./internal/prompt -update` regenerates goldens.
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
