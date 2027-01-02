---
status: ready
repos:
  conflux: { path: ../../.., base: dashboard-backlog }
settings:
  max_agents: 3
  budgets: { cost_usd: 60 }
---
Conflux is a Go tool (module github.com/gxmas/conflux, public repo) that
runs a work unit, a graph of items, by running coding agents in parallel
and merging finished items into one unit branch per repo. Each run has a
folder, `<home>/runs/<run>/`, with an append-only log `events.jsonl`, the
unit in `unit.json` and one folder per attempt. This work adds `conflux
dashboard`, a read-only local web page that shows the runs. The plan is in
issues/dashboard/: brief.md, approach.md, verification.md, and mock/, the
approved clickable mock, which is the reference for layout and wording.
Logic lives in Go and is tested with `go test`; the page's JavaScript only
draws. Nothing in this work writes to the Conflux home or starts the engine. Every PR keeps
`make build`, `make vet` and `make test` green, adds no module to go.mod,
adds no network access to tests, and puts no home path, person's name or
text from a real run in the repo. The page never uses the word "stuck":
the unit state `stuck` is worded "Blocked: nothing can move forward", and
silence is worded "Quiet for 25 min".

Specs call items "PR 1" to "PR 21"; those are items pr01 to pr21. Where a spec
says to report something in the PR, put it in the item's report; where it
says to stop and report, ask the human with `conflux-agent ask`. The checks
behind the specs are in issues/dashboard/verification.md. Don't build anything
from phases 2 and 3 (items d06 to d11), and don't propose it.
