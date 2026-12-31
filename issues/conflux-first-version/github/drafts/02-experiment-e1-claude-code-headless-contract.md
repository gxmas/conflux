---
pr: 2
title: "PR 2: Experiment E1: Claude Code headless contract"
blocked_by: [1]
---
Part of the Conflux first version (parent issue: {PARENT}).

Blocked by: PR 1. The GitHub "blocked by" links are the record; this line is for readers.

## Goal

Add scripts/experiments/e1-claude-headless.sh and docs/experiments/e1-claude-headless.md. The script creates a temporary git repo and runs Claude Code 2.1.x headless to answer: (a) is `--session-id <uuid>` honored in the stream-json init event; (b) does a deny rule for `Bash(git push:*)` in a `--settings` JSON file refuse the command in `claude -p` mode without hanging; (c) does `claude -p --resume <uuid>` with a new prompt work after a normal exit and after SIGINT; (d) does the final `result` event carry `total_cost_usd`; (e) what `--max-budget-usd 0.01` does when exceeded. The doc records the exact commands, observed output excerpts, the Claude Code version, the date, and for each finding the design consequence listed in issues/conflux-first-version/approach.md ("Experiments first", E1).

## Contract / Interface

None in Go. The doc ends with a "Findings" table: question, observed answer, consequence for the adapter (PR 25).

## Out of scope

Go code; changing the design doc; testing other agents.

## Constraints

The script never pushes anywhere (the temporary repo has no remote); it prints a warning that it spends a small amount on the Claude API.

## Acceptance

- The doc's Findings table has an observed answer for all five questions, each with a pasted output excerpt.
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
