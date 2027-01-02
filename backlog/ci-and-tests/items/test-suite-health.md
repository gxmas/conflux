---
repo: conflux
title: "Test-suite speed and gaps"
touches: [internal/gitx, internal/agent/claude, internal/agent/fake, internal/notify, internal/engine/testdata]
---
Backlog item. Source: #13, #17, #32, #36, #39 reports.

## Goal

The engine package takes 3 to 5 minutes and gitx tests are slow. `TestStopEscalatesToSIGTERM` flaked once under load. The fake adapter has no resume or cost support (tests wrap it). The desktop notifier can fire under tests. The unit-report fixture was written by hand, not recorded from a run.

Parallelise or share repos in gitx tests; harden the SIGTERM test; add resume and cost to the fake adapter; stub the notifier in tests; record the report fixture from a real fake-agent run.

## Acceptance

- `go test ./...` is faster and the listed tests are stable across ten runs.
- `go build ./...`, `go vet ./...` and `go test ./...` pass.
