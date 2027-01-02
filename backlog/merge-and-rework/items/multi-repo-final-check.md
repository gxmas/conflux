---
repo: conflux
title: "Decide where the unit's final_check runs for several repos"
touches: [internal/engine/finalcheck.go, internal/engine/snapshots.go, internal/engine/conflict.go]
---
Backlog item. Source: #34, #35 reports.

## Goal

The unit's `final_check` runs in the first repo by name. Conflict resolution and owned-review builds in _integrator rely on a go.work an earlier consume left there, so the first conflicting app merge can build without it.

Let the unit name the repo (or a scratch dir with all repos) for final_check, and run consumes before conflict-resolution and review builds.

## Acceptance

- The lib/app fixture passes with a conflict in app before any clean merge.
- `go build ./...`, `go vet ./...` and `go test ./...` pass.
