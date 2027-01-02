---
repo: conflux
title: "Close the remaining crash windows"
touches: [internal/engine/runloop.go, internal/engine/reconcile.go, internal/engine/proposals.go, internal/engine/integrator.go, internal/engine/report.go]
---
Backlog item. Source: #24, #30, #38, #39 reports.

## Goal

A crash between a session starting and item.started loses the session. #38 left three windows (reconcile should finish accepted adds; an orphan Proposed item makes writeReport dereference nil). Integrator sessions aren't in the event log, so a crash mid-session redoes the batch. A report write failure blocks unit.complete. `status --report` on a live run races with completion (last writer wins).

Extend the fault-injection tests (internal/engine/fault.go) to each window and fix what they find.

## Acceptance

- Each window has a crash test that passes.
- `go build ./...`, `go vet ./...` and `go test ./...` pass.
