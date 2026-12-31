---
pr: 40
title: "PR 40: conflux profile init"
blocked_by: [14]
---
Part of the Conflux first version (parent issue: {PARENT}).

Blocked by: PR 14. The GitHub "blocked by" links are the record; this line is for readers.

## Goal

Add `conflux profile init <repo-dir> [--name <name>]` that detects the build tool (cabal.project or *.cabal, go.mod, package.json, Cargo.toml, Makefile) and prints a draft .conflux.yaml to stdout (or writes it with --write to <repo-dir>/.conflux.yaml only when the file doesn't exist), with build and full test commands filled and commented placeholders for scope, owned_files (CHANGELOG.md with the changelog handler when the file exists), warm, network and consumes.

## Contract / Interface

Output parses with profile.Load.

## Out of scope

Running commands to validate the profile; agent-assisted drafting.

## Constraints

Never overwrites an existing file.

## Acceptance

- Tests on fixture dirs for cabal, go and npm; output loads with profile.Load; --write refuses when the file exists.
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
