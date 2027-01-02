---
repo: conflux
title: "Build warm.copy and warm.setup"
touches: [internal/profile, internal/engine/runloop.go]
---
Backlog item. Source: #44 report.

## Goal

Profiles accept `warm.copy` and `warm.setup`, but the engine never reads them. The Pantry profile copies dist-newstyle to save build time, and it does nothing.

When a worktree is placed, copy the listed paths from the repo (copy-on-write where the filesystem allows) and run warm.setup before the agent starts.

## Acceptance

- A test shows a warm-copied file present in a new item worktree.
- `go build ./...`, `go vet ./...` and `go test ./...` pass.
