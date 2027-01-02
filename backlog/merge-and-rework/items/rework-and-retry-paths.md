---
repo: conflux
title: "Tidy the rework and retry paths"
touches: [internal/engine/conflict.go, internal/core/apply.go, internal/engine/checks.go]
---
Backlog item. Source: #30, #33 reports.

## Goal

After rework the item's BaseCommit is unchanged, so the verifier's diff and the scoped tests include the unit-tip changes merged into its worktree. `item.rework` doesn't clear #33's FailedMergeTest (safe today, since the rework commit changes non-test files). A `retry` answer to an integrator question doesn't merge the unit tip or write notes; only `rework` does. Check-failure output isn't passed into the retry prompt (only the previous report and verifier findings are).

Move BaseCommit to the merged tip on rework; decide and document FailedMergeTest on rework; make retry after a conflict question behave like rework; pass the failing check's log tail as PreviousFailure.

## Acceptance

- Tests cover each path.
- `go build ./...`, `go vet ./...` and `go test ./...` pass.
