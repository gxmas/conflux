---
repo: conflux
title: "Remove dead code found in the branch review"
touches: [internal/core, internal/agent, internal/engine]
---
Backlog item. Source: Branch review findings 11 to 15, 19.

## Goal

- `item.dropped` is applied but never recorded (drops go through question.answered).
- `Limits.Heavy` and `Usage.Heavy` in core.Decide are never read.
- `RunStartedData.ProfileHashes` is written, never read (keep if it serves save-run-config).
- `claude.SubtypeSuccess` is unused; `SubtypeBudgetExceeded` and `Capabilities.NativeSandbox` are test-only.
- `run.started` is read from events.jsonl in three places (finalcheck.go, watch.go, report.go).

Delete or unexport the dead names; add one readRunStarted helper.

## Acceptance

- grep shows no unused exported names from the list.
- `go build ./...`, `go vet ./...` and `go test ./...` pass.
