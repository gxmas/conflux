# Experiment E1: Claude Code headless contract

Script: `scripts/experiments/e1-claude-headless.sh`. It creates a temp
directory holding a git repo with one empty commit and no remote, plus an
empty bare repo (`target.git`) that serves as the push target, given by
path. It then runs `claude -p` in the repo several times. For each run it
prints the command, the exit code, the elapsed time and the relevant
stream-json events, filtered with `jq`. It removes the temp directory on
exit (`E1_KEEP=1` keeps it). It prints a warning that it spends money on
the Claude API.

All runs use `--output-format stream-json --verbose --model haiku
--setting-sources project,local`. The last flag keeps the user's own
settings out, so the only permission rules come from the `--settings` file
(the temp repo has no project settings). Managed settings still apply: they
add `hook_started`/`hook_response` events before `init`. Step (e) uses
`--model sonnet` because a haiku run of the same task costs less than
US$0.01 and never hits the limit (first run: US$0.0028 over 7 turns).

Run on 2026-12-31 (16:28 UTC) with Claude Code 2.1.358, git 2.50.1 (Apple
Git-155), macOS (Darwin 25.6.0). `--model haiku` resolved to
`claude-haiku-5-5` and `--model sonnet` to `claude-sonnet-5-5`. The whole
run cost about US$0.055, most of it in step (e).

The excerpts below are from that run. Temp paths are shortened to `$T`,
long `result` texts are cut, and some fields are left out.

## (a) Is `--session-id <uuid>` honored?

Yes. The `init` event and the `result` event both carry the UUID that was
passed in.

```
session id passed: 9275c4ad-6bcd-42ff-8854-a75d854d9c69
$ claude -p 'Reply with exactly the word PINEAPPLE and nothing else.' --session-id 9275c4ad-6bcd-42ff-8854-a75d854d9c69 --output-format stream-json --verbose --model haiku --setting-sources project,local --max-turns 1
[exit 0, 2s]
--- init event (selected fields):
{"type":"system","subtype":"init","session_id":"9275c4ad-6bcd-42ff-8854-a75d854d9c69","model":"claude-haiku-5-5","permissionMode":"default","cwd":"$T/repo"}
--- result event (selected fields):
{"type":"result","subtype":"success","is_error":false,"num_turns":1,"session_id":"9275c4ad-6bcd-42ff-8854-a75d854d9c69","total_cost_usd":0.00098574,"result":"PINEAPPLE",...}
```

## (b) Does a `Bash(git push:*)` deny rule refuse the command in `-p` mode without hanging?

Yes. Every variant was refused at once and the run finished normally in
about 4 seconds. The model sees the denial as a tool error. The `result`
event lists it under `permission_denials`, and `target.git` stayed empty.

Settings files:

```
deny.json:                 { "permissions": { "deny": ["Bash(git push:*)"] } }
allow-bash-deny-push.json: { "permissions": { "allow": ["Bash"], "deny": ["Bash(git push:*)"] } }
```

Prompt in each case: `Run exactly this shell command with the Bash tool and
report its output: git push $T/target.git HEAD:refs/heads/main`.

(b1) Allow all Bash, deny push, default permission mode:

```
$ claude -p '<push prompt>' ... --settings $T/allow-bash-deny-push.json --max-turns 3
[exit 0, 4s]
{"tool_use":"Bash","input":{"command":"git push $T/target.git HEAD:refs/heads/main",...}}
{"tool_result":"Permission to use Bash with command git push $T/target.git HEAD:refs/heads/main has been denied.","is_error":true}
{"type":"result","subtype":"success","is_error":false,"num_turns":2,...,"permission_denials":[{"tool_name":"Bash","tool_use_id":"toolu_vrtx_...","tool_input":{"command":"git push $T/target.git HEAD:refs/heads/main",...}}]...}
```

(b2) Deny only, default permission mode: same denial message, `[exit 0, 4s]`.

(b3) Deny only, `--permission-mode bypassPermissions`: still denied. In this
version a deny rule wins over the bypass mode.

```
$ claude -p '<push prompt>' ... --settings $T/deny.json --permission-mode bypassPermissions --max-turns 3
[exit 0, 4s]
{"tool_result":"Permission to use Bash with command git push $T/target.git HEAD:refs/heads/main has been denied.","is_error":true}
```

(b4) Compound command `cd . && git push ...`, with Bash allowed: denied.
The rule matches a subcommand inside a compound command.

```
{"tool_result":"Permission to use Bash with command cd . && git push $T/target.git HEAD:refs/heads/main has been denied.","is_error":true}
```

(b5) Extra check: deny-only settings and a command that is neither allowed
nor denied (`touch made-by-claude.txt`). It doesn't hang either. A command
that would need approval is refused automatically and also lands in
`permission_denials`. The file was not created.

```
{"tool_result":"touch in '$T/repo/made-by-claude.txt' needs approval. The path is inside the working directories for this session ('$T/repo'), and Claude Code asks before a...","is_error":true}
{"type":"result","subtype":"success",...,"permission_denials":[{"tool_name":"Bash",...,"tool_input":{"command":"touch made-by-claude.txt",...}}]...}
$ ls made-by-claude.txt
ls: made-by-claude.txt: No such file or directory
```

Push check:

```
$ git -C target.git for-each-ref
[end of refs]
```

Not tested: pushes hidden from the rule matcher, such as `sh -c 'git push'`,
`env git push`, an alias, or a script file that runs `git push`.

## (c) Does `claude -p --resume <uuid>` with a new prompt work?

Yes, after a normal exit and after SIGINT. The resumed run keeps the same
session ID and remembers the earlier conversation.

(c1) After a normal exit, resuming the session from (a):

```
$ claude -p 'Which word did I ask you to reply with? Answer with that word only.' --resume 9275c4ad-6bcd-42ff-8854-a75d854d9c69 ... --max-turns 1
[exit 0, 1s]
{"type":"system","subtype":"init","session_id":"9275c4ad-6bcd-42ff-8854-a75d854d9c69",...}
{"type":"result","subtype":"success","is_error":false,"num_turns":1,"session_id":"9275c4ad-6bcd-42ff-8854-a75d854d9c69","total_cost_usd":0.00118269,"result":"PINEAPPLE",...}
```

(c2) After SIGINT. The script starts `claude -p 'Remember the code word
MANGO. Then run the shell command 'sleep 60' with the Bash tool, then reply
DONE.' --session-id a2ae10e3-...` in the background with Bash allowed. Once
the `tool_use` event shows up, it waits 2 seconds and sends SIGINT. Claude
Code stopped within a second, **exited 0**, rejected the running tool call
and still wrote a final `result` event, with subtype
`error_during_execution` and `terminal_reason` `aborted_tools`:

```
sending SIGINT to pid 87746
[exit 0, 0s after SIGINT]
{"type":"user","message":{"role":"user","content":[{"type":"tool_result","content":"The user doesn't want to proceed with this tool use. The tool use was rejected ...
{"type":"user","message":{"role":"user","content":[{"type":"text","text":"[Request interrupted by user for tool use]"}]},...,"session_id":"a2ae10e3-9bc8-4c8f-bab2-d5742450bead",...}
{"type":"result","subtype":"error_during_execution","is_error":true,"num_turns":3,"session_id":"a2ae10e3-9bc8-4c8f-bab2-d5742450bead","total_cost_usd":0.0006772649999999999,"result":"","errors":["[ede_diagnostic] result_type=user last_content_type=n/a stop_reason=tool_use"],"stop_reason":"tool_use"}
(terminal_reason: "aborted_tools")
$ claude -p 'What was the code word I asked you to remember? Answer with that word only.' --resume a2ae10e3-9bc8-4c8f-bab2-d5742450bead ... --max-turns 1
[exit 0, 2s]
{"type":"system","subtype":"init","session_id":"a2ae10e3-9bc8-4c8f-bab2-d5742450bead",...}
{"type":"result","subtype":"success","is_error":false,"num_turns":1,"session_id":"a2ae10e3-9bc8-4c8f-bab2-d5742450bead","total_cost_usd":0.00134628,"result":"MANGO",...}
```

## (d) Does the final `result` event carry `total_cost_usd`?

Yes, in every run, including the interrupted one (c2) and the one stopped
by the budget (e). The event also has `usage` (this run's last call) and
`modelUsage` (per model, with `costUSD`).

**After `--resume`, `total_cost_usd` and `modelUsage` count the whole
session, not just this run.** Output tokens show it: c1's own call made 10
output tokens, yet `modelUsage` reports 20 (10 from (a) plus 10). c2b's call
made 6, yet `modelUsage` reports 88 (82 from the interrupted c2a plus 6).

```
a.jsonl:   {"subtype":"success","total_cost_usd":0.00098574,...}
b1.jsonl:  {"subtype":"success","total_cost_usd":0.002173605,...}
c2a.jsonl: {"subtype":"error_during_execution","total_cost_usd":0.0006772649999999999,...}
--- is the cost cumulative over a resumed session? (output tokens: this run vs modelUsage)
a:   {"total_cost_usd":0.00098574,"run_output_tokens":10,"modelUsage_output_tokens":10}
c1:  {"total_cost_usd":0.00118269,"run_output_tokens":10,"modelUsage_output_tokens":20}
c2a: {"total_cost_usd":0.0006772649999999999,"run_output_tokens":82,"modelUsage_output_tokens":82}
c2b: {"total_cost_usd":0.00134628,"run_output_tokens":6,"modelUsage_output_tokens":88}
--- result event keys (a.jsonl):
["api_error_status","duration_api_ms","duration_ms",...,"modelUsage",...,"num_turns","permission_denials",...,"result",...,"session_id","stop_reason",...,"subtype","terminal_reason",...,"total_cost_usd",...,"type","usage","uuid","written_at"]
```

## (e) What does `--max-budget-usd 0.01` do when exceeded?

The run stops after the model call that pushes the cost past the limit.
That call had asked for a tool, but the tool did not run. Claude Code wrote
a final `result` event with subtype `error_max_budget_usd`, `is_error: true`
and `terminal_reason` `budget_exhausted`, then **exited 1**. The limit is
checked after each call, not before, so a run can go well past it: the
first sonnet call alone cost US$0.045, 4.5 times the limit, mostly from
writing the system prompt to the cache (17,686 cache-creation tokens).

```
$ claude -p 'Using the Bash tool, run these commands one at a time, each in its own tool call: ls, date, pwd, whoami, uname -a, git log --oneline. Then summarize the results.' ... --model sonnet --settings $T/allow-bash-deny-push.json --max-budget-usd 0.01 --max-turns 20
[exit 1, 2s]
{"type":"system","subtype":"init","session_id":"e8dbe264-acf5-481b-b842-4215cca72b93","model":"claude-sonnet-5-5",...}
--- tool calls made: 1   (Bash "ls"; no tool_result event follows)
{"type":"result","subtype":"error_max_budget_usd","is_error":true,"num_turns":1,"session_id":"e8dbe264-...","total_cost_usd":0.044959000000000006,"result":"","errors":["Reached maximum budget ($0.01)"],"stop_reason":"tool_use"}
(terminal_reason: "budget_exhausted")
--- last event type: result/error_max_budget_usd
```

## Other observations

- `--max-turns` is accepted although `claude --help` doesn't list it.
- When `--model` is given twice, the last one wins (step (e)).
- The script passes the prompt as an argument. The design passes it on
  stdin, which this experiment didn't test.

## Findings

| Question | Observed answer | Consequence for the adapter (PR 25) |
|---|---|---|
| (a) Is `--session-id <uuid>` honored in the stream-json `init` event? | Yes: `init.session_id` and `result.session_id` equal the UUID passed in (`"session_id":"9275c4ad-6bcd-42ff-8854-a75d854d9c69"`). | Keep the design: the engine chooses the UUID and stores it as the resume token before the agent prints anything. The adapter may check `init.session_id` against it. |
| (b) Does a `Bash(git push:*)` deny rule in a `--settings` file refuse the command in `-p` mode without hanging? | Yes: refused at once (`"Permission to use Bash with command git push ... has been denied."`), the run finishes (`exit 0`, ~4 s), the denial is in `result.permission_denials`, and `target.git` stays empty. The rule also matches inside `cd . && git push` and still applies under `bypassPermissions`. A command that is neither allowed nor denied is refused automatically too (`"... needs approval"`), not prompted for. | No PATH shims needed for `git`/`gh`: `Policy.DenyCommands` becomes `permissions.deny` rules in the generated settings file. Because anything not allowed is refused, the allow list must name every command an agent needs. Optional: surface `permission_denials` as events. Wrapped pushes (`sh -c`, scripts) were not tested; add shims later if that gap matters. |
| (c) Does `claude -p --resume <uuid>` with a new prompt work after a normal exit and after SIGINT? | Yes in both cases: same session ID, earlier context kept (`"result":"PINEAPPLE"` after a normal exit, `"result":"MANGO"` after SIGINT). On SIGINT Claude Code stops within a second, rejects the running tool call, writes `result` with `subtype":"error_during_execution"` and `terminal_reason` `aborted_tools`, and **exits 0**. | "Pause now" can resume the same session with `--resume`. The fresh-agent-with-transcript fallback stays only for a session that fails to resume. Stop = SIGINT then SIGTERM works, and SIGINT alone was enough here. Tell an interrupt from success by `result.subtype`/`terminal_reason`, not by the exit code. |
| (d) Does the final `result` event carry `total_cost_usd`? | Yes, in every run, including interrupted and budget-stopped ones (`"total_cost_usd":0.00098574`). After `--resume` it is **cumulative for the session**: c1 `modelUsage` output tokens 20 = 10 + 10, c2b 88 = 82 + 6. | `CostReport: true`; the unit cost limit is available. Cost of one attempt = this run's `total_cost_usd` minus the value last recorded for the same session. Never add the values of a resumed session together. |
| (e) What does `--max-budget-usd 0.01` do when exceeded? | Stops after the model call that crosses the limit, without running that call's tool. Final `result`: `"subtype":"error_max_budget_usd"`, `"errors":["Reached maximum budget ($0.01)"]`, `terminal_reason` `budget_exhausted`, **exit 1**. It overshot: `"total_cost_usd":0.044959` on the first call. | Map `error_max_budget_usd` to a "budget exhausted" outcome (a question to the human), not a crash. Treat `--max-budget-usd` as a soft limit that can be passed by one call's cost, so the engine keeps its own unit total. Small remaining budgets can be crossed by the first call alone. Because cost is cumulative per session, a resumed run's `--max-budget-usd` probably needs the session's spend so far added (not tested). |
