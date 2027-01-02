---
title: "A conversation about a question"
phase: 3
depends_on: ["d06", "d09"]
status: backlog
---

# d11: A conversation about a question

## What

On a question's page, the user can ask follow-up questions and get
replies, as many as they need, before choosing an answer.

## Why

Tested on the mock: even with context, a question may not be answerable.
The user asked for a way to ask clarifying questions. Today Conflux only
accepts the answer itself.

## Done when

- The user types a question and gets a reply from the assistant, which
  answers from the run's records and doesn't interrupt the agents.
- The conversation is multi-turn: later replies take earlier ones into
  account.
- Talking never answers the question. Only the option buttons do, and
  they stay visible beside the conversation.
- The page offers two standing requests: "Explain it more simply" and
  "Which would you pick, and why?"
- The page shows that a reply is on its way, and what asking has cost so
  far. That cost is part of the run's cost.
- The conversation is stored with the question and stays readable after
  the question is answered.
- When the assistant can't know something, it says so instead of
  guessing.

## Notes

Settled 2027-01-01: the assistant may read the relevant part of the asking
agent's transcript, and explains it in its own words. Open point: how much
of it to read.
