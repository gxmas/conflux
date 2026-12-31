---
pr: 6
title: "PR 6: Engine config, Source interface, folder source"
blocked_by: [4, 5]
---
Part of the Conflux first version (parent issue: {PARENT}).

Blocked by: PR 4, PR 5. The GitHub "blocked by" links are the record; this line is for readers.

## Goal

Add internal/config (engine config at $XDG_CONFIG_HOME/conflux/config.yaml, default ~/.config/conflux/config.yaml; CONFLUX_HOME env for state root, default $XDG_STATE_HOME/conflux or ~/.local/state/conflux) and internal/source (interface) with internal/source/folder implementing it using PR 4's parser and PR 5's check, resolving each RepoRef.Remote to a local clone through the config.

## Contract / Interface

- `package config`; `type Config struct { Clones map[string]string; Slots struct{ Agents, Heavy int }; Worktrees map[string]string; Models struct{ Item, Integrator, Verifier string }; Agent string; Notifiers []string }`; `func Load() (*Config, error)`; `func Home() string`
- `package source`; `type Source interface { Kind() string; Load(ctx context.Context, key string) (*model.Unit, []graph.Problem, error); SpecHashes(ctx context.Context, key string) (map[string]string, error) }`. Load resolves repos to local dirs in RepoRef.Path; SpecHashes maps item ID to hash, for edit detection.
- `folder.New(cfg *config.Config) source.Source`

## Out of scope

GitHub; watching with fsnotify (PR 39); profile loading.

## Constraints

No type from internal/source/folder appears in the source package API. Remotes are matched as host/owner/repo strings with no host hard-coded; github.com must not appear in non-test code. An unresolved remote is a graph.Problem, not a panic.

## Acceptance

- Tests with a temp config mapping a remote to a temp dir; a unit with an unmapped remote returns a Problem naming it; `grep -rn "github.com" --include=*.go . | grep -v _test.go` finds only import paths.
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
