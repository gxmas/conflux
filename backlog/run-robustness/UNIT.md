---
status: draft
repos:
  conflux: { path: ~/Perso/github/gxmas/conflux, base: main }
unit_branch: backlog/run-robustness
settings:
  max_agents: 3
---
Runs that survive crashes, restarts and rate limits. Keep a run correct when the engine crashes, restarts or hits the model's rate limit, and keep the engine responsive while slow work runs.

Follow-up to the first version of Conflux, from the first run's final
report, item reports and branch-wide review. See ../index.md.
