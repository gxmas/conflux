---
pr: 15
title: "PR 15: conflux-agent command"
blocked_by: [1]
---
Part of the Conflux first version (parent issue: {PARENT}).

Blocked by: PR 1. The GitHub "blocked by" links are the record; this line is for readers.

## Goal

Add internal/agentcli implementing the `conflux-agent` command that agents call to report results, dispatched from cmd/conflux/main.go when os.Args[0] has base name `conflux-agent`, per docs/design/AUTOMATE-WORK-LOCAL-DESIGN.md sections 6 ("results through conflux-agent") and 7 ("what an item agent returns"). It writes only into the directory in $CONFLUX_OUT.

## Contract / Interface

- `conflux-agent done --report <file> [--no-change --reason <text>]`
- `conflux-agent ask --question <text> --option <text>... --recommend <n> --tried <text>`
- `conflux-agent propose --title <text> --spec <file> [--depends-on <id>...] [--repo <name>]`
- `conflux-agent resolve --file <path> --kind mechanical|compatible|intent --note <text>`
- `conflux-agent verdict pass|fail --findings <file>`
- Output files in $CONFLUX_OUT: outcome.json {"kind":"done|ask|verdict|rework", ...}, report.md, proposals/<n>.md (front matter title, repo, depends_on; body spec), resolutions.jsonl.
- Report sections required: Built, Decisions, Deviations, Left out, Overlap, Risks, For review, Owned files, Tests. Every "Left out" bullet must reference a proposal title or the word "question". Reports over 150 lines print a warning and are accepted.
- done refuses when `git status --porcelain` in $CONFLUX_WORKTREE shows tracked changes, or when there are zero commits since $CONFLUX_BASE, unless --no-change.
- ask prints "Question recorded. End your session now." and exits 0.

## Out of scope

Talking to the engine socket; the engine reading these files (PR 18).

## Constraints

Every refusal exits 2 with a message saying exactly what to fix.

## Acceptance

- Unit tests for each subcommand, each refusal, the warning, and argv[0] dispatch through a symlink in a temp dir.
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
