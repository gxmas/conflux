---
repo: conflux
title: "Complete the unit report and status"
depends_on: [shared-report-parser]
touches: [internal/engine/report.go, internal/engine/finalcheck.go, internal/cli/status.go, internal/core]
---
Backlog item. Source: #34, #35, #37, #39, #44 reports.

## Goal

The unit report doesn't show snapshots, the owned-review commits (no event records them), or the final check's individual checks (no check events, so the replay script counts full-suite runs with an extra rule). Cost and counts are only in the report header, so scripts grep for them.

Record a review-commit event and check events for final-check commands; add snapshots and review commits to the report; add cost, limits and counts (questions, full-suite runs) to `conflux status --json`. Later, build a pull request body from Report.

## Acceptance

- The replay script reads its numbers from `status --json` with no grep.
- `go build ./...`, `go vet ./...` and `go test ./...` pass.
