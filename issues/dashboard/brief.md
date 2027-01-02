---
title: A dashboard for watching runs, answering questions and asking about them
status: backlog
created: 2027-01-01
updated: 2027-01-01
component: conflux (dashboard, engine)
prs: []
---

# Brief: Conflux dashboard

Status: backlog. The design was tested on a clickable mock and approved.
Nothing is built.

## Outcome

`conflux dashboard` opens a local web page where someone who started a run
and went off to do other work can see, in a few seconds:

1. Does it need me? If so, what exactly is it asking?
2. Is it still making progress, or is it stuck or dead?
3. How much is done and how much is left?
4. Why was something retried or sent back, in plain words?
5. Is it really complete, and can I trust the result?
6. What has it cost?

The questions are in order of importance. The page is for people who may
be new to Conflux, so it uses plain words and no Conflux terms.

## Who and where

Each user runs their own local copy. They look at it in short glances
between other tasks, on a wide desktop monitor or a laptop. No phone
version for now.

## The approved design

- **Home** is a list, one row per unit. Runs of the same unit are grouped,
  with a combined count and cost. Each row shows a condition (working,
  waiting for you, blocked, quiet, stopped, paused), one cell per item, a count, the
  cost and one sentence about what is happening.
- **Needs you** is a short section above the list: one row per open
  question, blocked run or quiet run. The page never says "stuck": see
  [d03](items/d03-signs-of-life.md).
- **A question** opens its own page: a plain "In short" summary, each
  choice with one sentence about what follows from it, the details folded
  away, and a conversation box for follow-up questions. Talking never
  answers the question; only choosing does.
- **A run's page** has the pipeline graph (done, running, still to come),
  the items with the reason for each retry, and one item's story beside the
  list.
- **A finished run** opens with a summary: everything merged, final check
  passed, what needed retries, what was added, the total cost, what to do
  next.
- **Controls**: pause, resume and stop, for a whole run. Pausing a single
  item was considered and left out.

The mock is plain HTML and JavaScript in [mock/](mock/): open
`mock/index.html`. Its README says what is real and what is fake. It
draws the unit `manifest` from the event logs of two real runs.
[interview.md](interview.md) holds the answers behind this brief.

## What exists already

- `conflux status --json` gives runs, items, states and questions, and
  works while the engine is down (`docs/cli-json.md`).
- `conflux answer`, `pause`, `resume` and `cancel` do the actions.
- `internal/notify` sends questions, unit complete, stuck and final check
  failed to notifiers.
- The event log holds every timing and cost the graph needs.

## What is missing

The items in [items/](items/), in three phases. Each phase is usable on
its own.

| Phase | Items | What the user gets |
|---|---|---|
| 1. Watch | d01 to d05 | The pages, read-only, updating live |
| 2. Act | d06, d07 | Answering and controlling runs from the page |
| 3. Ask | d08 to d11 | Plain summaries, plain retry reasons, the conversation |

```text
d01 The dashboard command and page     (none)
d02 A run's full story as JSON         (none)
d03 Signs of life                      (none)
d04 Live updates                       (d01, d02)
d05 Browser notifications              (d04)
d06 Answer from the page               (d01)
d07 Pause, resume, stop from the page  (d06)
d08 Questions carry their context      (none)
d09 "In short" for each question       (d08)
d10 Plain reasons for retries          (d09)
d11 Conversation about a question      (d06, d09)
```

## Out of scope

- Showing code or diffs.
- Accounts, teams, access from other machines.
- A phone layout.
- Pausing a single item.

## Open points

None for phase 1. [next-phases.md](next-phases.md) holds what is settled
and what is open for phases 2 and 3.
