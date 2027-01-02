---
repo: conflux
title: "Set the attempt time limit for slow suites"
touches: [testdata/units/pantry-0.8/UNIT.md, docs/replay-pantry-0.8.md]
---
Backlog item. Source: #37 report; first trial's timings.

## Goal

Every attempt now has a 60-minute limit by default. The full Pantry suite took about 22 minutes in the first trial; an item that builds, runs its checks and reworks once can pass 60 minutes and raise a time question that isn't a real problem.

Set `budgets: attempt_time` for the Pantry unit (for example 120m) in the replay's copy of the unit, and note the choice in the runbook. Later, consider a default taken from the profile's measured suite time.

## Acceptance

- The replay runs without time questions caused by normal suite length.
- `go build ./...`, `go vet ./...` and `go test ./...` pass.
