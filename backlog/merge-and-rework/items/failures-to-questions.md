---
repo: conflux
title: "Ask at once when a retry can't help"
touches: [internal/engine/snapshots.go, internal/engine/owned.go, internal/engine/finalcheck.go, internal/engine/overlap.go]
---
Backlog item. Source: #23, #31, #34, #35 reports.

## Goal

A consumes refusal goes through retryLocked, so the agent is retried until attempts run out even though a new attempt won't change the consumes command. A failed owned-review or overlap review has no "skip review" answer.

Route consumes failures to a question as handler failures already are. Add a "skip review" option to failed-review questions.

## Acceptance

- A consumes failure raises a question on its first occurrence; answering "skip" on a failed review continues the merge or final check.
- `go build ./...`, `go vet ./...` and `go test ./...` pass.
