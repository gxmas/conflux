---
pr: 12
title: "PR 12: Git layer: branches, worktrees, refs"
blocked_by: [3]
---
Part of the Conflux first version (parent issue: {PARENT}).

Blocked by: PR 3. The GitHub "blocked by" links are the record; this line is for readers.

## Goal

Add internal/gitx wrapping the git command (os/exec), using the findings in docs/experiments/e2-git.md, for branch, ref and worktree operations.

## Contract / Interface

- `type Repo struct { Dir string }`; `var ErrRefMoved = errors.New("ref moved")`
- `func CheckVersion() error` (git >= 2.38)
- `func (r Repo) RevParse(ref string) (string, error)`
- `func (r Repo) CreateBranch(name, from string) error` (fails if it exists)
- `func (r Repo) BranchExists(name string) (bool, error)`
- `func (r Repo) AddWorktree(path, branch, from string) error` (creates branch at from)
- `func (r Repo) AddDetachedWorktree(path, commit string) error`
- `func (r Repo) RemoveWorktree(path string) error`
- `type Worktree struct { Path, Head, Branch string; Detached bool }`; `func (r Repo) Worktrees() ([]Worktree, error)`
- `func (r Repo) UpdateRefCAS(ref, newSHA, oldSHA string) error` (ErrRefMoved when oldSHA is stale)
- `func (r Repo) ChangedFiles(from, to string) ([]string, error)`
- `func (r Repo) StatusClean(worktree string) (bool, error)` (no tracked changes)

## Out of scope

Merging (PR 13); pushing or any remote operation.

## Constraints

No command touches a remote; every call sets GIT_TERMINAL_PROMPT=0.

## Acceptance

- Tests on temporary repos for each function, including ErrRefMoved and a detached worktree appearing in Worktrees().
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
