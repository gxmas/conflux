# Interview: Conflux dashboard

The answers behind [brief.md](brief.md).

Approved by the customer on 2027-01-01. Step 1 (Understand) of the loop:
understand, structure, sketch, mock up, test, build.

## Who it's for

Someone who started a Conflux run and went off to do other work (research,
a bug, meetings). They may be new to Conflux, so the dashboard uses plain
words and never assumes they know its terms. Each user runs their own local
copy.

## How it's used

Short glances between other tasks, not watched continuously. A glance
should take a few seconds. Devices: a wide desktop monitor and a laptop.
No phone version for now.

## What it must answer, in order

1. Does it need me? If so, what exactly is it asking?
2. Is it still making progress, or is it stuck or dead?
3. How much is done and how much is left?
4. Why was something retried or sent back, in plain words?
5. Is it really complete, and can I trust the result?
6. What has it cost?

## Decisions

- Being told: a desktop notification, plus the browser tab's title changes
  (such as "Needs your answer").
- Answering: in the dashboard, by clicking a choice. The real dashboard must
  be able to send answers to Conflux.
- Left out: code and diffs, team features, accounts.

## Evidence

During the manifest run the customer asked an assistant for: the current
status (several times), what is left and what it waits for, what the
question from Conflux was, whether a sleep had killed the processes, the
total cost across all runs of the unit, and how to find the run and its
items. They learned about the pending question only because the assistant
told them. After the run they asked questions to make sure everything was
complete. They want the reason for a retry, not the code.
