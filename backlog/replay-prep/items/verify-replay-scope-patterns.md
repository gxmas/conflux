---
repo: conflux
title: "Verify the Pantry replay's test-scope patterns"
touches: [scripts/replay-pantry.sh, docs/replay-pantry-0.8.md]
---
Backlog item. Source: #44 report.

## Goal

The replay profile maps each Pantry module to hspec `--match` patterns. Only the Site and Agent patterns were run. A pattern that matches nothing runs zero tests and passes, so an item with a broken change could pass its scoped tests and reach the merge test, or merge if the merge test is also scoped.

Run each scope entry's command once in a temp clone at 9bf18b7 and record the example count. Fix any pattern that runs zero examples. Consider making the scoped test step fail when the runner reports zero examples.

## Acceptance

- Every scope entry runs at least one example; the counts are in docs/replay-pantry-0.8.md.
- `go build ./...`, `go vet ./...` and `go test ./...` pass.
