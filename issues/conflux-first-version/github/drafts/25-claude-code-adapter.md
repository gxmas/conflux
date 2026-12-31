---
pr: 25
title: "PR 25: Claude Code adapter"
blocked_by: [2, 16]
---
Part of the Conflux first version (parent issue: {PARENT}).

Blocked by: PR 2, PR 16. The GitHub "blocked by" links are the record; this line is for readers.

## Goal

Add internal/agent/claude implementing agent.Adapter with the findings of docs/experiments/e1-claude-headless.md: start `claude -p --output-format stream-json --verbose --session-id <uuid> --append-system-prompt-file <SystemFile> --settings <generated settings.json> --add-dir <ReadOnlyDirs...> --model <Model> [--max-budget-usd <CostLimitUSD>]` in the worktree with the prompt file on stdin; resume with `claude -p --resume <token>` and ResumeMessage; parse stream-json lines into agent.Event and the transcript file; Stop sends SIGINT, then SIGTERM after 10 seconds; settings.json translates Policy.DenyCommands into permission deny rules (plus PATH shims if E1 found deny rules not enforced headless); Env is exactly Task.Env plus HOME, PATH, and the credential variables in Capabilities.CredentialEnv.

## Contract / Interface

`claude.New(binary string) agent.Adapter`; Capabilities{Resume: true, CostReport: true, Hosts: ["api.anthropic.com"]}.

## Out of scope

Prompt content (PR 26); engine wiring (PR 27); sandbox.

## Constraints

Never pass --dangerously-skip-permissions.

## Acceptance

- Tests with a fake `claude` script on PATH that records its arguments and stdin and emits canned stream-json: argument list, settings deny rules, environment without GH_TOKEN or SSH_AUTH_SOCK, cost parsed from the result event, resume arguments, SIGINT on Stop.
- `go build ./...`, `go vet ./...` and `go test ./...` pass on the branch.

## Context

Conflux is a Go tool that runs a work unit (a graph of items, possibly
spanning several git repos) by running ready items in parallel in their own
worktrees with coding agents and merging finished items into one unit
branch per repo. The design is docs/design/AUTOMATE-WORK-LOCAL-DESIGN.md
(sections "1." to "9."); the first-version plan is
issues/conflux-first-version/ (brief.md, verification.md, approach.md).
Repo: ~/Perso/github/gxmas/conflux (it already holds docs/design/,
issues/ and HANDOFF.md). Go module: github.com/gxmas/conflux (public repo
https://github.com/gxmas/conflux). Every PR keeps `go build ./...`,
`go vet ./...` and `go test ./...` green, adds no network access to tests,
and uses only the Go standard library plus gopkg.in/yaml.v3,
github.com/bmatcuk/doublestar/v4, github.com/fsnotify/fsnotify and
pgregory.net/rapid unless the PR says otherwise.

Plan: issues/conflux-first-version/ (brief.md, approach.md, verification.md, pr-slices.md).
