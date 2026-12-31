---
pr: 28
title: "PR 28: Verifier agent"
blocked_by: [21, 27]
---
Part of the Conflux first version (parent issue: {PARENT}).

Blocked by: PR 21, PR 27. The GitHub "blocked by" links are the record; this line is for readers.

## Goal

After an item's engine checks pass, start a verifier session (role "verifier", prompt from internal/prompt.VerifierPrompt with the spec, the diff from the item's base, the report and check results) in a read-only copy of the item worktree (a detached worktree at the item commit). `verdict pass` gives verify.passed then item.queued; `verdict fail` gives verify.failed and a new attempt with the findings; no verdict counts as fail. Unit setting `verifier: false` skips it. The item keeps its agent slot through verifying.

## Contract / Interface

Uses events verify.started, verify.passed, verify.failed{findings}.

## Out of scope

Verifying merges; integrator.

## Constraints

The verifier's Policy has no write dirs except its OutDir.

## Acceptance

- Fake-adapter tests for pass, fail (attempt incremented, findings in the next prompt), missing verdict, and verifier disabled; a `-tags realagent` test with an item seeded to miss one acceptance point expects verify.failed.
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
