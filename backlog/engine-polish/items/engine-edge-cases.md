---
repo: conflux
title: "Small engine correctness fixes"
touches: [internal/core/apply.go, internal/engine]
---
Backlog item. Source: Item reports #17 to #38.

## Goal

Collected from item reports, each small:
- Apply could refuse the same attempt twice without Resume.
- `Engine.Run` returns live state (a race for callers).
- source.changed can be recorded after unit.complete.
- A failed retry-agent start leaves the item running.
- A merging item that leaves its batch through a question still gets item.merged.
- A profile command that calls conflux-run can deadlock with one heavy slot.
- The proposal question lists only the first proposer.
- Overlap lines can't name IDs with spaces or colons, and backtick or `*` bullets are ignored.
- Owner and repo case handling in repo mapping.
- A forced RemoveWorktree for dirty worktrees.

Fix each with a test; split into separate items if any grows.

## Acceptance

- Each bullet has a test.
- `go build ./...`, `go vet ./...` and `go test ./...` pass.
