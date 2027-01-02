---
title: "Plain reasons for retries"
phase: 3
depends_on: ["d09"]
status: backlog
---

# d10: Plain reasons for retries

## What

When an item is sent back, the assistant of d09 writes one plain sentence
saying why. It is stored with the event and shown in the item's row and
story.

## Why

The user wants to understand why something was retried and doesn't want to
read code. Today the reason is a findings file written for the next agent.

## Done when

- Each sent-back attempt has a one-sentence reason, such as "Answering no
  still left changes on disk."
- The full findings stay one click away.
- A finished run's summary lists the items that needed more than one try,
  with their reasons.
