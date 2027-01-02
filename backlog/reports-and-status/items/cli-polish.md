---
repo: conflux
title: "CLI polish"
touches: [internal/cli, internal/core, skill/SKILL.md, docs/cli-json.md]
---
Backlog item. Source: #18, #26, #40, #42 reports.

## Goal

- `status --follow` should say why it stopped.
- State types have no JSON tags, so `--json` field names follow Go names.
- `--setting-sources` for the claude adapter.
- `profile init --json` leaves a relative path relative.
- `profile init` drafts no `test_paths` or `failed_tests_regex` placeholders.

Address each; keep docs/cli-json.md in step (TestDocExamplesCoverCommands).

## Acceptance

- Each bullet done, docs updated.
- `go build ./...`, `go vet ./...` and `go test ./...` pass.
