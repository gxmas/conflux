# Prompt to resume the dashboard work

Written 2027-01-01, before the phase 1 run was started. Paste it into a new
session, once there is enough API credit for the run's $60 limit. Keep the
computer awake during the run.

```text
Resume the Conflux dashboard work. The Conflux repo is ~/Projects/conflux,
branch dashboard-backlog. Don't merge that branch to main.

Read these first, in issues/dashboard/: brief.md, dashboard-watch/UNIT.md,
dashboard-watch/after-the-run.md and next-phases.md.

Phase 1 is planned but not started. I have topped up my API credit, so start
the run and monitor it:
  cd ~/Projects/conflux && bin/conflux start issues/dashboard/dashboard-watch

Before starting, check that the engine is running with ANTHROPIC_API_KEY set,
without printing the key, and that no other run is active. Tell me as soon as
Conflux asks a question: pr01 and pr02 need me to run something. Explain each
question in plain words and never answer it for me. When the run is complete,
go through after-the-run.md with me.
```

To talk before spending anything, replace the third paragraph and everything
after it with:

```text
Don't start the run yet. Tell me where we are and what comes next.
```
