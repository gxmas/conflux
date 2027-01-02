---
repo: conflux
title: "Save the run's config at start"
touches: [internal/engine/start.go, internal/engine/reconcile.go]
---
Backlog item. Source: #24 report.

## Goal

A run restored after an engine restart gets the engine's current config and profiles, not the ones it started with. Changing models, budgets or a profile between restarts silently changes a run in progress.

Write the config and resolved profiles into the run folder at start (run.started already records spec and profile hashes) and load them on restore; warn when the on-disk profile hash differs.

## Acceptance

- A restart after editing the config keeps the run on its original settings.
- `go build ./...`, `go vet ./...` and `go test ./...` pass.
