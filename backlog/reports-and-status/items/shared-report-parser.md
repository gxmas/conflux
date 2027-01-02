---
repo: conflux
title: "One shared parser for item reports"
touches: [internal/agentcli, internal/prompt, internal/graph, internal/engine/owned.go, internal/engine/report.go, internal/engine/overlap.go]
---
Backlog item. Source: Branch review findings 6 to 10.

## Goal

The item-report format is known in four packages with different rules. agentcli and prompt skip code fences; the engine doesn't. agentcli accepts `##\t` and trailing `#`; the engine needs an exact `## `. A report with a fenced `## Risks` example passes `conflux-agent done` and is then split wrongly by the unit report, the overlap review and the owned-file handlers. Section names and outcome kinds ("done", "ask", "verdict", "rework") are literals or separate constants in several packages, and the claude adapter's `conflux_stderr` record type is a literal in two.

Add one fence-aware section parser (in agentcli or a small internal/mdreport) and use it everywhere. Export constants for section names, outcome kinds, verdicts and resolution kinds from agentcli, and the stderr record type from the claude package. The empty-section rule is already shared (agentcli.IsNone, fc5c53d).

## Acceptance

- grep finds no second heading parser and no bare outcome-kind literals; a test with a fenced heading gives the same sections in done and in the unit report.
- `go build ./...`, `go vet ./...` and `go test ./...` pass.
