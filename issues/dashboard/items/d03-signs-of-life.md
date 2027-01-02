---
title: "Signs of life: last activity, and whether the engine runs"
phase: 1
depends_on: []
status: backlog
---

# d03: Signs of life: last activity, and whether the engine runs

## What

Two facts the page can't get today: when a run last did anything, and
whether the engine is running at all.

## Why

The user's computer went to sleep during a run, and they had to ask
whether the processes were still alive. The page must answer that without
help.

## Done when

- A run's JSON has the time of its last activity. An agent that is busy
  but silent for a long time still counts as alive if its process is
  making progress (define how: transcript growth, a heartbeat, or both).
- The JSON says whether the engine is running.
- The page shows "Last activity 20 s ago" on a working run, "Quiet for
  25 min" past a threshold, and "Conflux isn't running" when
  the engine is down, with the command to start it.

## Notes

Two different things, settled with the human on 2027-01-01. The page
never uses the word "stuck":

- **Blocked** is the existing unit state `stuck`: nothing is running,
  nothing waits on the human, and the unit isn't finished. Conflux knows
  it for a fact. Shown as "Blocked: nothing can move forward", with the
  blocked items.
- **Quiet** is new: Conflux believes an item is running, but nothing has
  shown a sign of life for longer than the threshold. It is a guess from
  silence. Shown as "Quiet for 25 min", with the item that was running.

Both appear under "Needs you".
