---
title: "Answer a question from the page"
phase: 2
depends_on: ["d01"]
status: backlog
---

# d06: Answer a question from the page

## What

The question's page has one button per option. Choosing one answers the
question, as `conflux answer` does.

## Done when

- Choosing an option answers the question; the page shows the answer and
  the run carries on.
- The answer's event records that it came from the dashboard.
- An answer the engine refuses (already answered, unknown) is shown as
  such.
- An answered question stays readable, with the answer given.
- Other websites open in the same browser can't trigger an answer: the
  page's requests that change anything are checked (origin or a token).
- With the engine down, the buttons are off and the page says why.
