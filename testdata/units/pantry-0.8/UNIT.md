---
status: ready
repos:
  pantry: { remote: github.com/gxmas/pantry, base: main }
unit_branch: release-0.8
settings:
  max_agents: 4
---
Pantry 0.8.0 in gxmas/pantry, a Haskell CLI.

Two features, each a parent issue with its slices: a readable `pantry list`
(#4, slices #12 to #16) and the new catalog statuses (#5, slices #6 to
#10). Also warnings in `pantry validate` (#11), which #6 and #16 need, and
versions in `pantry status` (#2). Each item is one issue of gxmas/pantry;
the item ID is the issue number. At the end, one pull request from
`release-0.8` to `main`.
