---
pr: 17
title: "PR 17: Engine process, socket, CLI auto-start, status"
blocked_by: [8, 11]
---
Part of the Conflux first version (parent issue: {PARENT}).

Blocked by: PR 8, PR 11. The GitHub "blocked by" links are the record; this line is for readers.

## Goal

Add internal/rpc (JSON lines over a Unix socket at $CONFLUX_HOME/engine.sock), internal/engine/server.go (`conflux serve`: takes an flock on $CONFLUX_HOME/engine.lock, serves requests, restores runs from $CONFLUX_HOME/runs/*/ with core.Restore), and internal/cli with `conflux serve` and `conflux status [--json] [<run>]`. Other CLI commands start the engine in the background when the socket is absent. `status` reads event logs directly and works without the engine.

## Contract / Interface

- `` type Request struct { Cmd string `json:"cmd"`; Args json.RawMessage `json:"args"` } ``
- `` type Response struct { OK bool `json:"ok"`; Error string `json:"error,omitempty"`; Data json.RawMessage `json:"data,omitempty"` } ``
- Commands now: "ping". Reserved for later PRs: "start","answer","pause","resume","cancel","clean","export-proposed".
- `func Dial(home string, autostart bool) (*Client, error)`
- status --json: {"runs":[{"run_id","unit","state","items":[{"id","repo","state","attempt","worktree"}],"questions":[...]}]}

## Out of scope

Starting units (PR 18); service install; scanning.

## Constraints

A second `conflux serve` exits with "engine already running (pid N)"; `status` never needs the socket.

## Acceptance

- Test starting serve in a temp CONFLUX_HOME, ping over the socket, second serve refused, status on a run dir with a hand-written events.jsonl prints the expected JSON with the engine stopped.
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
