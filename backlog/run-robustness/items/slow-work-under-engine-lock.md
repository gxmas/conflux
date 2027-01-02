---
repo: conflux
title: "Move slow work out from under the engine lock"
touches: [internal/engine/runloop.go, internal/engine/verifier.go, internal/engine/snapshots.go]
---
Backlog item. Source: #19, #29, #35 reports.

## Goal

Git commands, the verifier's worktree setup and diff, and the consumes command at item start run while runLoop.mu is held. A slow `git worktree add` or a slow consumes command stalls every run: status, answers and merges wait.

Do the slow steps in the item's own goroutine before taking the lock, and take the lock only to record events. Keep the rule that every event goes through record under the lock.

## Acceptance

- A test with a consumes command that sleeps shows status and answers still served during the sleep.
- `go build ./...`, `go vet ./...` and `go test ./...` pass.
