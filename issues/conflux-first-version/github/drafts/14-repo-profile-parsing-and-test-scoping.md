---
pr: 14
title: "PR 14: Repo profile parsing and test scoping"
blocked_by: [1]
---
Part of the Conflux first version (parent issue: {PARENT}).

Blocked by: PR 1. The GitHub "blocked by" links are the record; this line is for readers.

## Goal

Add internal/profile: load .conflux.yaml from a repo's base branch (via `git show <base>:.conflux.yaml`), merge the override at ~/.config/conflux/repos/<name>.yaml field by field, validate it, and compute scoped test targets, per docs/design/AUTOMATE-WORK-LOCAL-DESIGN.md section "8. Repo profile".

## Contract / Interface

- `type OwnedFile struct { Path, Handler, Heading, Command string }` (Handler: changelog | union | regenerate | command)
- `type Scope struct { Paths, Targets []string }`
- `type Profile struct { Version int; Build string; Test struct{ Full, Scoped string; Scope []Scope }; MergeTest string; OwnedFiles []OwnedFile; Caches []string; Warm struct{ Copy []string; Setup string }; Network []string; Consumes map[string]string; Conventions, Hash string }`
- `var ErrNoProfile = errors.New("no repo profile")`
- `func Load(repoDir, baseRef, repoName, overrideDir string) (*Profile, error)`
- `func (p *Profile) ScopedTargets(changed []string) (targets []string, full bool)`: full when any changed file matches no Scope entry; owned files ignored.
- `func (p *Profile) IsOwned(path string) bool`

## Out of scope

Running commands (PR 21); handlers (PR 22); `profile init` (PR 40).

## Constraints

Globs with doublestar; ErrNoProfile when neither file exists.

## Acceptance

- Tests: repo profile only; override only; both with field-wise override; ErrNoProfile; ScopedTargets for mapped files, an unmapped file (full), and owned files ignored.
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
