---
title: "Questions carry their context"
phase: 3
depends_on: []
status: backlog
---

# d08: Questions carry their context

## What

A question holds more than its text and options, so a person who wasn't
watching can answer it.

## Why

Tested on the mock: with only the question's text, the user couldn't tell
what was being asked or why. The real question of the first run was one
long sentence with a file path in it.

## Done when

A question can hold, and `status --json` shows:

- why the asker needs the answer
- for each option, one sentence about what follows from choosing it
- what is waiting on the answer (the engine can work this out from the
  graph: the item itself, and the items that depend on it)
- the document the question is about, when there is one (a proposal's
  spec, a failing check's output)

`conflux-agent ask` takes the new parts, the prompt tells agents to give
them, and questions the engine itself asks (proposals, budgets, dropped
items) fill them in.
