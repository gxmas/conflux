---
repo: conflux
title: "One unit-level question when the cost budget is spent"
touches: [internal/engine/budget.go, internal/engine/runloop.go]
---
Backlog item. Source: #37 report.

## Goal

When the unit's cost budget is spent, each ready item raises its own cost question, which can mean many notifications. The verifier's session gets no CostLimitUSD.

Raise one unit-level cost question and hold all starts until it is answered; pass the remaining budget to verifier and integrator sessions too.

## Acceptance

- A test with three ready items and a spent budget gets one question.
- `go build ./...`, `go vet ./...` and `go test ./...` pass.
