---
name: conflux
description: Run a Conflux work unit from an agent session. Use to start a unit folder, check a run's progress, read the questions its items ask, answer them, and pause, resume or cancel the run. Calls the conflux CLI with --json.
---

# Conflux

Conflux runs a work unit: a folder with a `UNIT.md` and one file per item in
`items/`. The engine runs ready items in parallel, each in its own git
worktree with a coding agent, and merges finished items into one unit
branch per repo. You drive it with the `conflux` command. Pass `--json` to
every command and read its stdout as JSON. The output shapes are in
`docs/cli-json.md` of the Conflux repo.

Each command exits 0 on success. On exit 1 or 2 the reason is a line of text
on stderr and stdout is empty, with one exception: a refused answer still
prints its JSON. The CLI starts the engine in the background when it isn't
running, so you never need `conflux serve`.

## Start a unit

```sh
conflux start --json <unit-folder>
```

stdout is `{"run_id": "<run>", "warnings": []}`; show any warning to the
person. Keep the run ID: every other command takes
it. When the engine refuses the unit, stderr lists every problem (a repo
without a `.conflux.yaml` profile, a dependency cycle, a missing
acceptance section). Show the list to the person and stop. Don't edit their
unit to get past the check unless they ask you to.

## Check progress

```sh
conflux status --json <run>
```

stdout is `{"runs": [...]}` with one run. Read these fields:

- `state`: `in_progress`, `waiting` (questions need answers), `stuck`,
  `final_check`, `complete`, `paused` or `cancelled`.
- `items[]`: each item's `id`, `repo`, `state`, `attempt` and `worktree`.
  Item states are `blocked`, `ready`, `running`, `verifying`, `queued`,
  `merging`, `merged`, `done`, `waiting` and `dropped`.
- `questions[]`: every question asked so far. The ones with
  `"answered": false` need an answer.

`status` reads the run's files and works while the engine is down. Without a
run it lists every run. Don't poll more often than every 30 seconds. To wait
for changes, `conflux status --follow --json <run>` prints one compact JSON
status per line each time the run changes, until interrupted.

## Answer a question

An item that needs a decision asks a question and waits. Its slot goes to
other items meanwhile. For each unanswered question, show the person its
`text`, its `options` and its `recommendation`, and ask which to take. Don't
answer for them unless they told you to pick the recommendation.

```sh
conflux answer --json <run> <question-id> <answer>
```

The answer is an option number (`2`) or free text. Every word after the
question ID is part of the answer, so put `--json` before the run. stdout is
`{"run_id", "question_id", "accepted", "reason"}`. When `accepted` is false
(the question was already answered, say from a tracker comment), the exit
code is 1 and `reason` says why. Tell the person and read the status again.

## Pause, resume, cancel

```sh
conflux pause --json <run>         # running items finish, nothing new starts
conflux pause --now --json <run>   # running agents stop now; worktrees are kept
conflux resume --json <run>
conflux cancel --json <run>        # stops everything; branches and worktrees stay
```

Each prints `{"run_id": "<run>", "result": "paused"}`, with `result` set to
`paused`, `resumed` or `cancelled`. Ask the person before you cancel.

`conflux clean --yes --json <run>` removes the worktrees and saved state of a
complete or cancelled run and keeps its branches. It deletes files, so run
it only when the person asks.

## Other commands

- `conflux status --report --json <run>` writes the run's unit report
  (risks, what was built, decisions, conflicts, follow-ups, questions) and
  prints it; read it to the person when a run completes.
- `conflux watch --json <run> <item>` follows one item's agent transcript as
  JSON lines until interrupted.
- `conflux export-proposed --json <run> [--to <dir>]` copies items that
  agents proposed and the run accepted into a unit folder.
- `conflux profile init --json <repo-dir>` drafts the `.conflux.yaml` a repo
  needs before a unit can use it. Add `--write` to create the file.
