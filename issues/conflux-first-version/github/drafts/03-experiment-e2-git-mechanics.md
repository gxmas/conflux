---
pr: 3
title: "PR 3: Experiment E2: git mechanics"
blocked_by: [1]
---
Part of the Conflux first version (parent issue: {PARENT}).

Blocked by: PR 1. The GitHub "blocked by" links are the record; this line is for readers.

## Goal

Add scripts/experiments/e2-git.sh and docs/experiments/e2-git.md. The script builds temporary repos to answer: (a) output format and exit code of `git merge-tree --write-tree A B` for a clean merge and for a conflict (with `--name-only` and without); (b) whether `git commit-tree` runs pre-commit and commit-msg hooks; (c) whether `git merge --no-ff -m msg` in a linked worktree runs those hooks; (d) `git update-ref refs/heads/x NEW OLD` behavior and exit code when OLD is stale; (e) `git worktree add --detach` on a commit and `git worktree list --porcelain` format; (f) `cp -c` (macOS) / `cp --reflink=auto` (Linux) of a directory between worktrees.

## Contract / Interface

The doc ends with a "Findings" table: question, observed answer, consequence for the git layer (PRs 12 and 13). The consequence for (b) and (c) states which command makes merge commits.

## Out of scope

Go code; libgit2 or go-git evaluation.

## Constraints

Git >= 2.38 required; the script checks and exits with a message otherwise.

## Acceptance

- Running the script prints each answer; the doc's table is filled with observed output.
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
