---
title: "Live updates"
phase: 1
depends_on: ["d01", "d02"]
status: backlog
---

# d04: Live updates

## What

The page changes when the run changes, without a reload, and the browser
tab's title says when something needs the user.

## Done when

- A change in a run appears on the page within 5 seconds by default. The
  user can set another delay.
- The tab's title changes when a question is open, a run is blocked or quiet, or
  the engine is down, and changes back afterwards.
- A lost connection is shown, and the page reconnects by itself.

## Notes

`status --follow` already emits a value after each change; the same
source can feed the page.
