---
status: ready
repos:
  pantry: { remote: github.com/gxmas/pantry, base: main }
  site:   { path: ~/src/pantry-site, base: develop }
unit_branch: release-0.8
settings:
  outside_actions: true
  auto_add_proposed: true
  max_agents: 4
  priority: 2
  verifier: false
  batching: true
  final_check: make e2e
  budgets:
    attempts: 5
    attempt_time: 45m
    cost_usd: 12.5
---
Ship Pantry 0.8 and its site.
