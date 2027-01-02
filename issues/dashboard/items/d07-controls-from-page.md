---
title: "Pause, resume and stop a run from the page"
phase: 2
depends_on: ["d06"]
status: backlog
---

# d07: Pause, resume and stop a run from the page

## What

Buttons for `conflux pause`, `resume` and `cancel`, on a run's row and on
its page.

## Done when

- Pause and Resume work from Home and from the run's page, and the row
  shows "Paused" with what that means: running items finish, nothing new
  starts.
- "Stop this run" asks for confirmation first and says what is kept.
- A stopped run appears under Finished as stopped by the user, with how
  many items were merged.
- The question's page offers "Pause the run until I decide".

## Notes

`pause --now` (stop running agents) gets no button and stays in the
terminal (settled 2027-01-01).
