---
title: "A run's full story as JSON"
phase: 1
depends_on: []
status: backlog
---

# d02: A run's full story as JSON

## What

One JSON value per run that holds everything the pages draw.
`status --json` has states and questions but not the history.

## Done when

The JSON has, for each run:

- the unit name, the cost limit, when it started and how long it has run
- each item's title, what it depends on, and its stages over time
  (writing, tests, review, waiting to merge, merging) with start and end
- each attempt, and for each one that was sent back, where the reason is
- cost per item, and the cost that belongs to no item (final check)
- items added during the run: who proposed them and when
- the final check: started, passed or failed
- the branch that holds the result, and each item's notes from the report

It is built from the run's files, so it works while the engine is down,
and it is documented in `docs/cli-json.md` with a checked example.

## Notes

The mock's `build-real.py` already derives most of this from `events.jsonl`
and `report.md`; it shows which events are needed.
