# Phases 2 and 3: what to know before planning them

Written 2027-01-01, before phase 1 was built, for a session that starts
with no memory of the design work. Nothing here is a plan. Phases 2 (Act,
d06 and d07) and 3 (Ask, d08 to d11) get their plans after phase 1 is
built and the human has tested the real page.

Read first: [brief.md](brief.md), [interview.md](interview.md), the items
in [items/](items/), and the [mock](mock/README.md), which already shows
the answer buttons, pause and stop, and the conversation.

## Settled with the human (2027-01-01)

1. **Pausing:** the page has Pause, Resume and Stop for a whole run. It has
   no button for `pause --now`; that stays in the terminal. Pausing a
   single item was declined earlier.
2. **The assistant's model** (d09 to d11): a small, cheap one by default,
   which the user can change in the settings.
3. **The assistant's spending limit** is set in the unit's budgets,
   separate from the run's `cost_usd`, so that asking questions can never
   stop the work.
4. **The working agent's transcript:** the assistant may read the relevant
   part, and explains it in its own words instead of quoting it.

## Still open

- **Typed answers (d06).** The item asks for one button per option, but
  Conflux takes any text for most questions, and sometimes the text
  matters: after a failed final check, the answer is given to the reviewing
  agent, and "retry" is the only option offered. The two experiments of
  phase 1 (`pr01`, `pr02`) also expect typed results. Decide whether the
  page gets a text field. Suggested: yes, below the buttons, where Conflux
  accepts free text.
- **The name of the setting** for the assistant's limit, its default, and
  what the page says when it is reached.
- **How much of a transcript** the assistant reads, given its cost.

## Facts from the code (checked 2027-01-01; check again)

**Answering and controls**

- The engine's socket already serves `answer`, `pause`, `resume` and
  `cancel` (`internal/rpc/rpc.go`). `AnswerArgs` has a `Channel`; only
  `cli` exists, so the page needs its own value.
- `core.CheckAnswer` decides what is accepted. Questions about a proposal
  or a budget take only their listed options; a question about the items
  that depend on a dropped one takes only `drop` or `run_without`; the rest
  take any text.
- A failed final check raises a question, so that run is both "Finished
  with problems" and waiting for an answer.
- `conflux` commands start the engine when it is down. The page doesn't in
  phase 1, and with the engine down its buttons are off (d06).

**The assistant**

- `agent.Task` needs a worktree and the existing roles are item, verifier
  and integrator. The assistant has no worktree and edits nothing, so it
  is a new kind of call.
- A run's cost is the sum of its `cost.spent` events, and the run's limit
  is compared with that sum (`internal/engine/budget.go`). Recording the
  assistant's cost the same way would use up the run's limit, against
  decision 3. Its cost must be told apart, and still be shown in the total.
- Models are set per role in the engine's config (`models:`), which refuses
  unknown keys, so a new role needs a new field.
- The plain reason for a retry (d10) is written after the event it
  explains, and the log is append-only, so it needs its own event type.
  The event-coverage test of phase 1 then asks for it to be classified.

## What phase 1 leaves to build on

Names are those of [pr-slices.md](pr-slices.md); check them against the
code that was merged.

- `internal/story` and `internal/dashboard`: every fact and decision the
  page shows. New facts go there and not in the JavaScript.
- The server refuses foreign `Host` headers and every method but GET and
  HEAD. Phase 2 opens it to changes, so it must first add a check that the
  request comes from the page itself (origin or a token, d06).
- The question page already shows the text, the options and the command to
  copy. Buttons replace the command.
- `internal/fixture` and `make check-dashboard`: each new situation gets a
  fixture run and a browser check.

d08 changes the engine and doesn't need the page, so it can be planned
before the rest of phase 3.

## How phase 1 was planned

The same steps work for each phase, one phase at a time:

1. The human tests the real page and says where they hesitated. Update the
   items, and the mock if the design changes.
2. `/plan-approach` for the phase, saved like [approach.md](approach.md).
3. `/plan-done`, saved like [verification.md](verification.md).
4. The `pr-slices` skill, saved like [pr-slices.md](pr-slices.md). It is in
   the `pantry-catalog-staples` repo under `components/pr-slices/`; when it
   isn't installed, read its `SKILL.md` and follow it.
5. A unit folder made from the slices, like
   [dashboard-watch/](dashboard-watch/UNIT.md), whose base branch holds
   phase 1.

Three lessons. Read the code before slicing: that is where it showed that
browser notifications could never have been turned on. Steps only the human
can do go in the unit as questions, or in a list for after the run. The
human decides by trying the page, not by reading code, and wants plain
words.
