---
title: "Browser notifications"
phase: 1
depends_on: ["d04"]
status: backlog
---

# d05: Browser notifications

## What

A desktop notification from the browser when a run needs the user.

## Why

The user isn't looking at the page when a question arrives. In the first
real use they learned about the question only because an assistant told
them.

## Done when

- The page asks once for permission to notify.
- It notifies for: a new question, a run that is blocked or has gone quiet, the engine
  going down, a run completing, a final check failing.
- Clicking the notification opens the question or the run.
- It doesn't notify twice for the same thing.
- The desktop notifier wins (settled 2027-01-01). When `desktop` is in
  the engine config's `notifiers`, the page sends no browser
  notification and only changes its tab title. When it isn't, the page
  notifies.
