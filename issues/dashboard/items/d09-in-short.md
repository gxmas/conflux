---
title: '"In short" for each question'
phase: 3
depends_on: ["d08"]
status: backlog
---

# d09: "In short" for each question

## What

When a question is asked, an assistant writes a summary of two or three
plain sentences, with no terms the user hasn't seen. It is stored with
the question and shown first on the question's page.

## Why

Tested on the mock. This wording was approved as the model:

> pr10 deleted an old documentation page, as planned. It then noticed that
> 11 code files have a comment at the top saying "see that page". It offers
> to fix those comments as one small extra task.

## Done when

- Each new question gets a summary within seconds; the question is
  usable before the summary arrives and if it never does.
- The summary is written from the run's records only: the question, its
  context (d08), the item's spec, what the item has done so far.
- The assistant doesn't interrupt or slow the agents doing the work.
- Its cost is recorded as part of the run's cost, and a setting limits it.
- Notifications use the summary's first sentence.

## Notes

The assistant is a new kind of agent call: it reads, it never edits, and
it has no worktree. Settled 2027-01-01: a small, cheap model
by default, changeable in the settings; its limit is set in the unit's
budgets, separate from the run's. See [next-phases.md](../next-phases.md).
