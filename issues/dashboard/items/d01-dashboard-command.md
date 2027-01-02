---
title: "The dashboard command and page"
phase: 1
depends_on: []
status: backlog
---

# d01: The dashboard command and page

## What

`conflux dashboard` serves the dashboard on this machine and prints its
address. The page's files are built into the binary. This item delivers
Home, a run's page and the finished summary, read-only, from the data of
d02.

## Why

Today the only views are `conflux status` and `conflux watch` in a
terminal. In the first real use, the user asked an assistant for the
status many times because the CLI wasn't clear to them.

## Done when

- `conflux dashboard` serves the page on localhost only, on a port the
  user can choose.
- Home lists every run, grouped by unit, newest run last in its group.
- A run's page shows the pipeline graph, the items and one item's story.
- A complete run opens with its summary; a run whose final check failed
  says so first.
- The page works while the engine is down, as `status` does.

## Notes

- Layout and wording come from the mock (see [brief.md](../brief.md)).
- Supported widths: laptop to wide desktop monitor.
