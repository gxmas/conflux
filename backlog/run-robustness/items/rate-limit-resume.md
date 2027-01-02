---
repo: conflux
title: "Treat rate-limit stops as interruptions and resume by token"
touches: [internal/agent/claude, internal/engine/runloop.go, internal/engine/controls.go]
---
Backlog item. Source: Trial log (quota pause); E1 findings.

## Goal

When the model quota ran out, four running agents stopped on HTTP 429 with uncommitted work. The engine would read that as a failed attempt. "pause now" stops sessions, but a plain pause lets running sessions keep calling the model.

Detect rate-limit and overload exits in the adapter, mark the session interrupted (not failed), keep the worktree, and resume it with its session token once capacity returns, with backoff. Consider a pause mode that also suspends model calls in running sessions.

## Acceptance

- A fake adapter that exits with a rate-limit error leads to a resumed session, not an attempt used.
- `go build ./...`, `go vet ./...` and `go test ./...` pass.
