---
pr: 41
title: "PR 41: Skill and conflux skill install"
blocked_by: [35]
---
Part of the Conflux first version (parent issue: {PARENT}).

Blocked by: PR 35. The GitHub "blocked by" links are the record; this line is for readers.

## Goal

Add skill/SKILL.md (embedded with go:embed) describing how an agent session starts a unit, checks status, reads questions and answers them using `conflux ... --json`, and `conflux skill install [--dir <path>]` copying it to ~/.claude/skills/conflux/SKILL.md by default. Make every CLI command accept --json with stable output documented in docs/cli-json.md.

## Contract / Interface

SKILL.md front matter name "conflux"; documented JSON shapes for start, status, answer, pause, resume, cancel.

## Out of scope

An MCP server; tuios.

## Constraints

Install refuses to overwrite a different existing file without --force.

## Acceptance

- Test that install writes the embedded file; tests asserting each command's --json output matches docs/cli-json.md examples.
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
