# Improvements

## Summary

The work this table tracked is closed as of v0.184.0. Item 35's edit-time syntax check stays a recorded constraint, not planned work. The numbered records below retain completed fixes, accepted limits, decisions, and their release versions.

| Area | Status |
|---|---|
| Orchestration | Item 36 closed in v0.184.0. Concurrent permission display: identical requests take one answer. Child-session retention: decided, children are kept with no cleanup policy. |
| Client behavior | The UI ideas below are done as of v0.184.0, except the light theme and mobile layout, which were declined. |
| Coverage | Item 64 verified in v0.182.0 on a macOS runner. |
| SSH terminals | Item 67's four open cases accepted as limits in v0.182.0. Item 69, connections and browser tabs restored after a restart, done in v0.185.0. Item 72 open: concealed text with a colour is drawn. |
| Config messages | Item 70 open: a value expanded from `{env:NAME}` can appear in a config message. |
| Web UI in WKWebView | Item 71 open: elements faint by opacity outside the transcript, and the costs that still grow with a transcript left open. |

The summary said these four areas were open until v0.184.0. Items 64 and 67 had been closed in v0.182.0 without this table following.

Original review: 2026-07-18. Item numbers and recorded version statuses are preserved.

## Shipped in v0.12.0

| Item | Change |
|---|---|
| Conversation context lost on daemon restart | Session metadata persists in `<id>.meta.json`. `session.LoadAllFromDisk` loads it at startup. `agent.Loop.RehydrateAll()` rebuilds model history and token usage from the event log. |
| Local command replies included in model history | Replies from `/compact`, `/usage`, and other commands that do not call the model are excluded from replay. Their `message.user` events carry `"local": true`. The defect was found during live restart verification. |
| Startup logo | TUI startup prints the LOCALCODE banner. `--headless` suppresses it. |

## Shipped in v0.11.1

| Item | Change |
|---|---|
| `localcode mcp add/remove` dropped unknown config fields | Only `mcp_servers` is rewritten. Other values remain raw JSON. Removing a nonexistent entry leaves formatting unchanged. |
| Hook matcher accepted partial names | Matchers now apply to the full tool name. A `"bash"` matcher no longer matches `mcp__server__run_bash`. Patterns such as `"bash\|edit"` and `"mcp__github__.*"` remain supported. |
| Compaction tokens missing from `/usage` | Token accounting now includes the summarization API call. |
| Compaction summary truncated at 1,024 tokens | Summary output limit raised to 4,096 tokens, the default turn budget. |

## Remaining work, highest value first

Completed findings remain in this list to preserve item numbers and release history.

1. **Windows shell execution. Done in v0.23.0.**

   * `internal/shell` selects `sh` on PATH, then Git for Windows' `bash.exe` at known paths, then `cmd /c`.
   * The bash tool description identifies use of `cmd`.

2. **Turn serialization. Done in v0.122.0.**

   * The daemon's per-session busy flag rejects concurrent turns with HTTP 409.
   * Since v0.24.0, clients queue a rejected message and retry on `turn.done`.
   * Since v0.122.0, `/compact` no longer reaches a running turn. The daemon refuses it with a 409 the clients show, as it does `/clear`, `/rewind`, `/redo`, and a `/workspace` move (`heldUntilIdle` in `internal/daemon/turns.go`).
   * Since v0.37.0, both clients explicitly refuse commands entered during a turn. Commands are not queued as model input.

3. **Bash permission matching. Done in v0.20.0.**

   * Quote-aware splitting on `&&`, `||`, `;`, `|`, and newlines.
   * Each segment requires an allow decision.
   * Any deny decision rejects the complete command.
   * Command substitution and output redirection never receive automatic approval.

4. **Configurable hook timeout. Done in v0.118.0.**

   * Fixed timeout: 30 seconds.
   * Proposed setting: per-hook `timeout`.
   * Completed prerequisites: OS-specific shell selection in v0.23.0, process-group termination in v0.37.0, and session-workspace execution in v0.62.1.

5. **Remote MCP transports. Done in v0.29.0; OAuth remains open.**

   * Supported transports: `stdio`, streamable `http`, and `sse`.
   * Selection: explicit `type`, or URL-based inference.
   * Registration: `localcode mcp add --transport http|sse <name> <url>`.
   * Static authentication headers: `-H "Key: Value"`.
   * `import-claude` imports remote server entries.
   * Remaining: interactive OAuth setup. The SDK exposes `StreamableClientTransport.OAuthHandler`.

6. **Long-session replay. Partially done.**

   * Sessions open with recent events rather than the complete log.
   * Recorded measurement for 7,680 events: 1.63 MB and 751 ms for full replay; 0.08 MB and 4 ms for recent events.
   * v0.37.0 changed replay accounting so completed replies remain whole instead of consuming the window as individual streamed fragments.
   * The client control shipped: both clients ask for earlier events, over the `?since=` the daemon already supported. Verified against the code in the v0.120.0 sweep.

7. **MCP connection checks. Done in v0.28.0.**

   * `localcode mcp list` starts each server, performs the handshake, lists tools, and reports success with a tool count or failure with a reason.
   * Per-server timeout: 20 seconds.
   * `--no-test` retains the static listing.
   * Remaining optimization: query a running daemon's `GET /api/mcp-servers` instead of starting a temporary server process.

8. **Compaction above the context limit. Done in v0.37.0.**

   * Summarization input is trimmed before submission.
   * Trimming removes complete oldest messages and avoids an initial tool result without its call.
   * The prompt identifies omitted content.
   * A rejected summarization request is reduced and retried.
   * A normal turn rejected for context length is summarized and retried, then forcibly trimmed if needed.
   * Each reduction targets two thirds of the measured conversation size. The character estimate was approximately four times too low for Korean and Japanese.
   * Incoming tool results are capped at one quarter of the context window.

9. **Local-model context discovery. Done in v0.38.0.**

   * Discovery uses `GET /v1/models` and llama.cpp's `/props`.
   * Explicit configuration takes precedence.
   * A server that does not report its window uses the model-name estimate.
   * Remaining: `max_tokens` stays configurable with a 4,096 default. Servers do not report the desired answer length.

10. **Config key ordering. Done in v0.182.0.**

    * `localcode mcp` sorted top-level keys when rewriting configuration. So did every other writer, in a file with no comments.
    * Values were preserved, but diffs included ordering changes.
    * Since v0.182.0 every write replaces only the changed value in place, as it already did in a file with comments. A key it adds goes last. Entries inside `mcp_servers` and `permission` keep their order. A removal in a file with no comments rewrites the file whole, in its own key order. Pinned by `internal/config/ordered_test.go`.

11. **Cross-session usage totals. Done in v0.118.0.**

    * `/usage` reports one session.
    * Daily or weekly totals require separate aggregation.

12. **Quoted shell commands bypassing deny rules. Done in v0.33.4.**

    * Commands are matched both as written and after shell quoting is removed.
    * The stricter decision applies.
    * A `curl *` deny matches `"curl"`, `cu''rl`, and `c\url` spellings.
    * Both representations must match before quoting removal can preserve an allow decision.

13. **Engine-side dictation VAD. Closed by removal in v0.53.0.**

    * Dictation, the speech engine, and the Windows installer model download were removed.

14. **Whisper partials rereading complete utterances. Closed by removal in v0.53.0.**

    * Dictation, the speech engine, and the Windows installer model download were removed.

15. **Workspace boundary checks for file tools. Done in v0.55.0; extended through v0.63.0.**

    | Version or review | Change |
    |---|---|
    | v0.54.0 | With `smart_agent` enabled, paths outside the session workspace changed from allow to ask. The check included `..`. `read_file` gained a permission subject. |
    | v0.55.0 | Both sides of the comparison use resolved physical paths. New paths use their closest existing ancestor. Unresolvable paths are treated as outside the workspace. |
    | Round 10 | Missing components are checked with `Lstat`. Dangling symlinks are followed instead of being classified by their containing directory. A bounded hop count handles cycles. |
    | v0.63.0 | Boundary checks became independent of `smart_agent`. `grep` and `glob` gained permission subjects. External reads and writes gained separate switches. Approvals can cover a directory for the session or all locations. |

    * `permission-skip-tools` provides a way to reduce repeated prompts without disabling the other permission controls.

16. **Hook timeout failure policy. Done in v0.118.0.**

    * A `pre_tool_use` hook terminated after 30 seconds does not block the tool.
    * Current documented behavior: fail open.
    * Required decisions: per-hook `timeout`, a `fail_closed` option, and the default failure policy.

17. **Sensitive content in compaction logs. Done in v0.118.0.**

    * Since v0.12.0, the `compacted` event stores the full summary for restart recovery.
    * A summary may retain sensitive session content.
    * Review needed: log permissions and retention.

18. **Windows desktop caption. Done in v0.44.0; working behavior confirmed in v0.45.1.**

    * Custom framing uses `WM_NCCALCSIZE`, `WM_NCHITTEST`, and page-rendered controls.
    * Follow-up fixes cleared `WS_CAPTION` and routed move/resize requests from the page because WebView2's child window receives mouse input.
    * `LOCALCODE_TITLEBAR=1` restores the system frame.
    * `internal/gui/chrome_test.go` checks shared geometry.
    * Limitation: the development machine is a Mac. CI builds the Windows binary without opening a window. Hit testing still requires Windows runtime verification.

19. **Whisper hallucination filtering dependent on local VAD. Closed by removal in v0.53.0.**

    * Dictation, the speech engine, and the Windows installer model download were removed.

20. **Update rollback and installer verification. Mostly closed in v0.50.0; handoff since v0.86.0; rollback on a failed handoff and a startup update run end to end since v0.182.0; remaining gaps open.**

    * Writable binary installations are unpacked beside the existing binary, execution-checked, and renamed into place.
    * v0.53.0 restarted into the replacement. Since v0.86.0 the terminal hands the daemon over instead: `/update` starts the new binary on the listening socket and the old daemon finishes its turns. Since v0.85.0 the update is also applied at startup (`auto_update` turns it off), and since v0.88.0 that includes Windows, by a handoff before anything is served.
    * `/usr/bin` installations receive an `apt install` command.
    * `LocalCode.app` was replaced as a bundle until v0.200.0. Since then an update replaces the binary inside it, which the `localcode` command links to.
    * Windows: `/update` and the startup update install from the zip on both architectures, without elevation. A writable install renames the running `.exe` to `.old` and takes its name; an install under Program Files is staged under `%LocalAppData%\localcode\bin` and the successor runs from there. The MSI runs only from the settings window's button. Windows arm64 has no MSI. Since v0.149.0 a helper copy of localcode under `%LocalAppData%\localcode\updates` runs the MSI after the localcode that asked has exited, writes the installer's log beside it, and records the exit code; the MSI removes the old version after the new files are installed, in the same transaction.
    * No automatic rollback. On Windows the `.old` copy beside a writable install is a manual one; it is removed by the next update, never at startup. Elsewhere recovery requires a previous release installer or archive.
    * Since v0.182.0 an update whose new version does not start serving is undone wherever a handoff waits for it: `/update` in the terminal and the window, the startup update on Windows, and the window's startup update everywhere. The replaced binary is kept until the new one serves (`localcode.previous` on macOS and Linux, the `.old` name on Windows) and put back if it does not; a first staged copy is removed. The version is listed as not started, and the startup update passes it over (`internal/update/rollback.go`). Still not undone: the macOS and Linux startup update in the terminal and headless, which execs; the settings window's button and a `/update` that restarts; and a version that fails after it began serving.
    * The staged copy under `%LocalAppData%` is written by localcode, not the installer, and the MSI's uninstall does not remove it. Kept so, by decision in v0.182.0: an uninstall action would clean one account and add failure modes to the uninstall and to upgrades. `docs/INSTALL.md` says to delete the folder by hand.
    * Download integrity uses the asset SHA-256 recorded by GitHub. This is not a signature. Release trust depends on the repository and TLS.
    * The settings window's MSI path was run end to end on a GitHub Windows runner for v0.149.0: two versions built from the branch, the older installed, the button pressed, and the newer installed with the window reopened; a second request while one waited; and an install blocked by policy, which left the old version and reopened it. The workflow lived on a diagnostic branch and is not part of the release checks. `internal/update` tests use a controlled server. The startup handoff on Windows is verified in parts on the Windows CI runner (two-process handoff, rename install, window proxy); the assembled startup path needs a release server and has not been run end to end. Since v0.182.0 `update-e2e.yml` runs it on ubuntu, macOS and Windows runners: builds of this tree served through `update_url`, a headless start on the oldest that must come up on the good update, and on Windows an update that does not start, which must be undone and passed over at the next start.
    * The helper copy, the installer log and the install record under `%LocalAppData%\localcode\updates` are written by localcode, and the MSI's uninstall does not remove them.

21. **Published speech engines for macOS and Linux. Closed by removal in v0.53.0.**

    * Dictation, the speech engine, and the Windows installer model download were removed.

22. **Partial output from a slow remote speech engine. Closed by removal in v0.53.0.**

    * Dictation, the speech engine, and the Windows installer model download were removed.

23. **Distinguishing stalled and completed turns. Done in v0.118.0.**

    * v0.48.0 added bounded continuation for models that describe a next step without executing it.
    * Known model families receive an instruction and a `keep_going` budget.
    * Termination uses the budget and a two-consecutive-prose-response heuristic.
    * A completed task with a continuation budget can cost one extra turn.
    * Models outside the quirk table require manual `keep_going` configuration.
    * Remaining: an explicit completion signal. Tool-use history alone does not distinguish completion from abandonment.

24. **Cancelled queued messages retain a sent indication. Done in v0.118.0.**

    * Source: August 2026 review, M19. Rechecked against v0.48.0.
    * Mid-turn input is displayed as sent with a promise of delivery at the next model step.
    * `turnTracker.cancel` discards the queue.
    * The Web UI's `turn.cancelled` handler clears queue and activity state but leaves the sent placeholder.
    * Required behavior decision: replace the placeholder with a discarded status or remove it.

25. **Conversation prompt caching. Done in v0.55.0; provider coverage remains partial.**

    * v0.54.0 added cache breakpoints for tool schemas and the system prompt on Anthropic and Bedrock.
    * v0.55.0 added breakpoints on the final block of each of the last two conversation messages.
    * Append-only history permits reuse of the previous prefix and a cache write for the new suffix.
    * Two moving conversation markers limit cache misses when a long tool round exceeds the lookup window.
    * Total: four markers, the API limit.
    * OpenAI-compatible requests receive no explicit cache controls. Local servers may cache prefixes themselves. Hosted providers with explicit controls remain unsupported.

26. **Turn-log retention. Done in v0.55.0; compression declined (item 63); tracing without Smart Agent remains open.**

    * Pruning runs after configured limits are applied at startup and at daily rotation.
    * Round 10 found pruning under the default 30-day limit before `trace_max_age_days` was applied. `Open` now deletes nothing.
    * `trace_max_age_days`: zero or negative values select the default, not unlimited retention.
    * `trace_max_total_mb`: optional total-size limit, deleting oldest files first.
    * Today's file is never deleted.
    * Retention uses rotation-generated filenames rather than mtime.
    * Remaining: tracing that writes without Smart Agent. Compression was declined (item 63). Note what the tracing half actually is: the writer is already independent. `cmd/localcode/wire.go` opens the trace writer and applies retention unconditionally, because a daemon started with Smart Agent off may have it turned on ten minutes later. What is still gated is the switch that decides what gets written: `Loop.tracer` returns nil unless Smart Agent is on for the turn (`internal/agent/observe.go`), deliberately, since the trace records which models answered and what they cost. Independence means ungating that switch, not building the writer.

27. **Retrying an endpoint before fallback. Done in v0.55.0.**

    | Failure | Behavior |
    |---|---|
    | HTTP 429, HTTP 5xx, dropped connection | Up to two same-endpoint retries with 1-second and 2-second waits |
    | HTTP 401, model not found, DNS failure | Immediate fallback |
    | Request defect | No retry |

    * Each fallback endpoint has its own retry allowance.
    * Retries appear in the transcript and turn log: `retry` spans and `retries` on `turn.end`.
    * Turn cancellation interrupts the wait.

28. **Instruction-source trust classification. Partially done.**

    | Version | Change |
    |---|---|
    | v0.56.0 | Prompt pieces carry declared trust classes separate from source and message role. |
    | v0.57.0 | Each request identifies dynamic sources from all included messages. Labels survive later turns and restarts. Delegated tasks have their own source class. |
    | v0.58.0 | Delegated authority is scoped to the receiving request. Custom-command `@path` and shell expansions no longer appear as direct user instructions. |
    | v0.76.0 | `#<name>` conversation references resolve to metadata. Transcript content is retrieved only as a tool result. |

    * With Smart Agent enabled, orchestrator and specialist prompts distinguish instructions from tool-result data.
    * MCP results identify the external server, including error results.
    * Compaction summaries identify machine-generated content and state that quoted content retains its original authority.
    * Conversation tool results do not reenter the user-message processing path. Embedded references and slash commands therefore do not execute through that path.
    * The provenance machinery is used, not defined-and-unused: `prompt.FromGeneratedSummary` marks live content in three production sites — the carried system prompt and carried unknown-source blocks in a compaction call (`internal/agent/compact.go`), and the recalled memory index (`internal/agent/prompt_assets.go`) — and `internal/prompt/activation.go` flags any asset pairing it with instruction trust, since text a model wrote cannot be an instruction. What is genuinely not there is structural provenance *inside* a compaction summary, and that half is impossible downstream rather than merely undone: the summary arrives from the model as one opaque string and re-enters the conversation as a single text block behind a header that declares it machine-written, so no later layer can attribute spans within it. The header and the prompt's source discipline are the whole mechanism, by necessity rather than by deferral.
    * Trust labels are declarations, not enforcement. They do not guarantee that a model ignores instructions in external content.
    * Permission checks remain the enforcement mechanism.

29. **Network egress policy. Done in v0.118.0.**

    * Permission rules control tools and paths.
    * They do not restrict network destinations used by an executing shell command or MCP server.
    * Destination allowlists or deny-by-default egress require a separate mechanism.

30. **MCP server trust records. Done in v0.55.0; declared-version pinning added in v0.122.0.**

    * Tool names, descriptions, and schemas are fingerprinted in `~/.localcode/mcp-pins.json` on first connection.
    * A changed fingerprint produces a startup warning naming the server, then updates the stored fingerprint.
    * The record includes first-seen and last-changed timestamps.
    * Declared-version pinning shipped in v0.122.0. A pin records the version the server declares, and the warning says when the surface changed under an unchanged version (`internal/mcp/pins.go`).
    * A known-server registry was declined (item 63).
    * Fingerprints describe the advertised interface. They cannot detect behavior changes that leave that interface unchanged.

31. **Debate review capabilities. Four planned parts completed in v0.69.0, each since grown past its bullet.**

    * Reviewers run the configured `verify_command` — and, beyond the bullet, they read too. The reviewer allowlist is the reading tools plus the check plus the verdict (`internal/agent/debate.go`): `read_file`, `glob`, `grep`, `check`. The shell is excluded deliberately, because a reviewer with a shell is a reviewer that can write; `check` is the narrow exception, running one person-written line no model can change or add an argument to.
    * Review briefs include `git diff HEAD` in a repository — and, beyond the bullet, the brief separates what the author says from what actually changed, so the reviewer checks the second against the first rather than reviewing a summary. Outside a repository the fallback is the watched file-tool list, labelled as what it is rather than passed off as a diff.
    * Up to three reviewers run independently — and, beyond the bullet, concurrently in child sessions of their own that persist across rounds, unable to see each other, because three models agreeing is worth something only if they arrived there separately. Ending still needs every reviewer that answered to approve, inside the round budget or a measured stall.
    * Entry points: command (`/debate`), natural-language tool (the Debate tool in `internal/agent/debate_tool.go`, which books the run for when the turn ends), and debate button (the Web UI dialog in `internal/daemon/static/js/debate.js`, which types the same `/debate` through the same guards rather than owning a path of its own).

    | Prior question, not a task | Settled position |
    |---|---|
    | One verification command | Tests and linters cannot be selected independently. Named checks would require a constrained selection interface. Open only if somebody designs that interface. |
    | No diff outside Git | The tool-call list misses shell changes. Workspace snapshots would require a tree hash per round. Open only with that design. |
    | Reviewer disagreement | The author resolves conflicting findings within the round budget. No additional model or automatic tie-breaking rule is configured. That is the decision, not a gap awaiting a rule. |

32. **Bedrock reasoning effort. Done in v0.71.0; API compatibility remains unverified in part.**

    * Reasoning configuration uses `additionalModelRequestFields` and merges with the million-token beta field.
    * Returned reasoning blocks are sent back on the assistant message required for continuation.
    * The change also fixed two v0.70.0 defects in other adapters: reasoning budgets above `max_tokens` and temperature supplied with thinking. Both caused HTTP 400 responses.
    * Unverified: the accepted Bedrock parameter name. The implementation uses Anthropic's name based on working `anthropic_beta` passthrough behavior.
    * Rejection messages identify the setting and how to disable it. The parameter name is defined by one constant.
    * Unverified: Bedrock support for `adaptive`, which newer families accept through the direct API.
    * Reasoning is streamed but not stored. Reload loses it, and `/context` does not account for its cost. Partly done in v0.148.0: a muse model's reasoning blocks are stored and drawn again after a reload while `fold_thinking` is on. Extended in v0.196.0 to every model whose profile does not set `fold_thinking` to `false`. Reasoning such a profile keeps open is still not stored, and `/context` still does not count it.

33. **CI test enforcement. Done in v0.121.0.**

    * `gate.yml` runs `scripts/check.sh` on ubuntu and macOS for every push to `main` and every pull request.
    * `gui-windows.yml` performs checkout, version resolution, build, smoke check, and upload.
    * Its `test-windows` job runs `go vet ./...` and `go test ./...` on Windows with `CGO_ENABLED=0`. See item 41 for how that scope grew.
    * `make check` records a local verification stamp. Release preflight requires a matching stamp.
    * The stamp does not enforce checks on commits or verify another machine.
    * A push-triggered workflow could provide both checks.
    * The recorded decision was to defer that workflow because development and releases use one machine and another workflow adds maintenance.
    * That decision was reversed in v0.121.0, after v0.118.0 shipped green with 27 failing Windows tests.

34. **Unused functions. Resolved; test-environment gaps remain, narrowed in v0.182.0.**

    * Five functions were removed after their replacement paths were identified.
    * `turnTracker.anyRunning` and `whileIdle`: obsolete process-wide guard after per-session workspaces in v0.39.0.
    * `turnTracker.busy`: duplicate of `anyBusy`; its test caller now uses `anyBusy`.
    * `Loop.systemPromptFor`: replaced by typed prompt assets in `internal/agent/prompt_assets.go`.
    * `dataStrings`: replaced by `dataSources` in v0.57.0.
    * `turnTracker.running` remains required by `handleListSessions`. It was restored after an initial removal caused `go build` to fail.
    * The obsolete `memory.SystemPromptSection` wrapper was also removed. Its two tests now exercise `PolicySection` and `IndexSection`, which `cmd/localcode/wire.go` calls.
    * A duplicate memory assertion in `internal/agent` was removed.
    * `scripts/deadcode.allow` contains sixteen entries: four reachable only from tests, one test hook, two build-tag variants, and nine helpers that only the Windows MSI path calls.

    | Remaining verification gap | Evidence or constraint |
    |---|---|
    | Debian package acceptance | The test skips without `dpkg-deb`, which is absent from the Mac release machine. The ubuntu CI gate has it, so the test runs there on every push to main. |
    | Conditional Web UI suite | Tests skip without `node` and under `-short`. Release preflight requires `node`. |
    | No browser execution in the verification suite | The Web UI suite uses `test/webui/dom.js`, a handwritten DOM. Narrowed in v0.182.0: `TestTheWebUIRunsInARealBrowser` (`internal/daemon/webui_browser_test.go`) loads the page the daemon serves into a real Chrome or Edge, sends a prompt as a person does and reads the reply as the browser drew it. It fails on any error the page throws, rejection nobody caught, `console.error`, file that failed to load, or request the daemon answered with an error. It skips without a browser and under `-short`. It covers startup and one turn. The behaviour of the page stays with the node suite. |
    | DOM fidelity | In v0.72.0, all 272 tests passed while browser startup failed because the test double returned an Array from `querySelectorAll`. It now returns a NodeList. `previousElementSibling` was also added. A startup failure of that kind now fails the real-browser test. |
    | Layout coverage | `offsetTop` and `scrollTop` are fixture values, not browser measurements. The real-browser test checks only that the prompt box is on screen. |

35. **Tool-interface validation. Partial; most enhancements require Smart Agent. Stale edits refused since v0.182.0.**

    * Smart Agent adds paging, omission accounting, and edit-failure diagnostics.
    * Four unconditional fixes address silent match-budget exhaustion, long-line scan termination, unreadable-file omission, and unhelpful unknown-tool errors.
    * The unknown-tool fix shipped in v0.76.0 after a transcript showed five repeated `bash.command` calls with no recovery guidance.
    * A related OpenAI streaming defect retained only the first function-name delta. A split `read_file` name could become `read_`.

    | Missing capability | Constraint |
    |---|---|
    | Validate edited syntax | Language-independent bracket checks would reject valid strings and comments. A project with `verify_command` configured gets the `check` tool on the default path (`internal/tools/check.go`, registered in `cmd/localcode/wire.go` with no Smart Agent gate), so a validator does ship by default for such projects — but it checks the tree on demand, not an edit at write time, and a project without the key gets no tool at all. A `post_tool_use` hook still cannot block an edit. |
    | Reject stale edits | A per-session read register must distinguish external changes from formatter changes made by localcode hooks. Timestamp comparison alone is insufficient. Done in v0.182.0: each conversation records the SHA-256 of what its own `read_file` returned, and of the file after its own write and the `post_tool_use` hooks that follow it; `write_file` and `edit` on a file that no longer matches are refused (`internal/tools/staleguard.go`). A file never seen is not refused. The record is in memory and a guard, not a lock. |

36. **Repeatable orchestration. Done in v0.184.0.**

    * Implemented: plan, validator, runner, and structured results.
    * Completed follow-up: settings toggle and model instructions describing when to use the tool.
    * `repeat_until` with mandatory `max_rounds` and a stopping-round report ships in this release: `internal/agent/orchestrate.go` (schema, validation, worst-case pricing), `internal/agent/orchestrate_run.go` (rerun loop, per-round `{{input}}` carry, `repeatSettled`, round-labelled report), `docs/USAGE.md` (field table, Repeats row, Unsupported line). Guarded by `TestRepeatUntilNeedsABound`, `TestRepeatSettledNeedsEvidence`, `TestARepeatStageRunsAgainUntilItsFieldHolds`, and `TestAnUnsettledLoopStopsAtMaxRounds`.
    * Re-verified still shipped, not rebuilt: each stage announces itself running and completed on the task channel (`internal/agent/orchestrate_run.go`), so progress events already fire; every unit's structured answer is recovered from its own child's durable log (`internal/agent/answer_tool.go`) rather than carried in memory, so per-unit results are already durable and reconstructable; stage children run in sessions of their own that no list shows, and deleting the parent takes them with it (`internal/session/session.go`) — the deletion machinery exists, and only the retention policy (when an old child goes) is missing.
    * Re-verified still done, not rebuilt: direct specialist selection (item 37, `handleListAgents` returns `DelegatableAgents` with the six specialists while the switch is on); `/compact` overlapping a running turn (item 2, `heldUntilIdle` in `internal/daemon/turns.go` holds `/compact` until the turn ends).
    * Declined again, not rebuilt: per-item pipelining (item 63, `internal/agent/orchestrate.go:66-69`), child-session retention policy (item 63, mechanism exists, nobody chose the number), concurrent permission display (broker exists, client presentation unspecified).
    * Done in v0.169.0: resume (`/workflow resume`), pipelining for a fanout over the fanout just before it (`pipeline: true`), `repeat_until_dry`, saved workflows with arguments (`/workflow`), and one task per run with its progress on the run's row. Files: `internal/agent/orchestrate_resume.go`, `orchestrate_pipeline.go`, `workflow.go`, `workflow_command.go`. Child-session retention and concurrent permission display remain open.
    * Decided 2026-11-30 by the user: child sessions are not deleted. No retention policy is built. They go with their parent when the parent is deleted, as before.
    * Done in v0.184.0, concurrent permission display. Four options were put to the user: leave it, list every request, offer one answer for identical requests, or a list with answer-all. The third was chosen. The broker gives each request a key over the tool, the subject, the text shown, the rule, and the boundary place (`alikeKey`, `internal/agent/permission.go`). The asking session is not in it. Both clients still show one request at a time. While identical ones wait behind it, the TUI offers its keys in upper case and the Web UI a check box, and the answer is sent to each request by its own id. Guarded by `TestIdenticalRequestsFromSiblingTasksShareAKey`, `TestEveryFieldThatIsShownOrGrantedSeparatesTheKey`, `TestAnUpperCaseKeyAnswersTheIdenticalRequestsWaiting` and `test/webui/permission_alike.test.js`.

    | Missing capability | Required design |
    |---|---|
    | Resume | Durable results keyed by stage, item, and copy. Write-step invalidation rules. An unchanged completed prefix could then be reused. Genuinely absent: nothing reuses a previous run today. Done in v0.169.0: each unit's key and answer are journaled in the run session, a resume reuses every completed unit whose key matches, and a run with builder or runner stages asks before it resumes. |
    | Pipeline | Per-item state tracking so a slow item does not block every later stage. This also requires phase visibility and a run ledger. Declined: stages run in order with every stage a barrier, stated as deliberate with the tradeoff at `internal/agent/orchestrate.go:66-69`. Done in v0.169.0 for one shape: a fanout over `$prev.field` marked `pipeline: true`, with ordered release so the report does not depend on timing. |
    | Child-session retention | A 32-agent run creates 32 stored sessions and 32 `/tasks` rows. The sessions delete with the parent; what does not exist is a policy for when anything else cleans them up. Declined: the mechanism exists for a policy nobody has chosen. Decided 2026-11-30: kept, no policy. |
    | Concurrent permission display | The broker represents concurrent requests, but client presentation is unspecified. All four execution slots can wait while the user sees one request. Declined: the broker half exists, the presentation spec does not, and no owner chose it. Done in v0.184.0: identical requests take one answer, as above. |

37. **Direct selection of Smart Agent specialists. Done in v0.118.0.**

    * Specialists are available for delegation but absent from direct selection.
    * `GET /api/agents` returns only `config.Agents`. TUI Tab, the Web UI menu, and `localcode run --agent oracle` therefore cannot select the six dynamic specialists.
    * The gap became visible when one-shot delegation shipped in v0.80.0.
    * Specialists are derived each turn so the Smart Agent switch can change mid-session.
    * Profile routing currently has no specialist override for `--profile` or `--model`.
    * Adding a specialist to `config.Agents` marks it as user-defined in `smart.Agents`. That changes its prompt assignment to the orchestration prompt.
    * Required design: an override interface in `internal/smart` that preserves specialist identity.

38. **Orchestration permission feasibility. Done in v0.118.0.**

    * `Orchestrate` requires permission for every call.
    * A run can contain up to 32 agent turns and last half an hour.
    * Unattended turns can generate a complete plan before discovering that permission cannot be obtained.
    * `skip_all`, `skip_tools`, or an allow rule can authorize the call.
    * `hiddenTools` cannot currently query the permission resolver at turn preparation time.
    * Debate's structural refusal was handled by hiding its tool in v0.80.0. Orchestration needs a resolver-aware check instead.
    * Until then, the required flag is documented in USAGE and covered by a test.

39. **Rewind recovery and capture coverage. Mostly done in v0.117.0; the capture set stays narrow by decision.**

    * `/redo` shipped in v0.117.0 and exists end to end: `routeRedo` answers it (`internal/agent/redo.go`), the rewind copies each file's about-to-be-overwritten content through `keepPostImage` (`internal/agent/checkpoint.go`) in the one moment it is still on disk, and the copies ride on the rewound marker itself, so there is no second store to disagree with the first. Offered only while the rewind is still the last thing that happened, because putting an undone turn back underneath a conversation that has moved on interleaves two histories.
    * What is genuinely left is the capture set, and it is narrow on purpose rather than by omission. Only `write_file` and `edit` are captured — a fixed two-name set the registry enforces structurally, matching Claude Code's documented scope. A shell command's writes, a file too large to keep, and anything behind a symlink are never copied either way, and both replies say which paths they could not put back rather than silently skipping them. The rows below are that decision's consequences, not oversights to pick up.

    | Capture gap | Effect |
    |---|---|
    | Hard links | Not detected. `Nlink` is not portable to the Windows target. Restoring one path also affects its linked names. The original comparison noted that Claude Code documents skipping hard links. |
    | MCP filesystem writes | Tools outside the two-name capture set are not captured, even when registered through the same registry. |
    | Background-task events | Rewind can remove `task.spawned` while later `task.status` events remain. Refusing rewind while a child is live reduces but does not eliminate the inconsistency. |

40. **Multiline TUI completion. Done in v0.118.0.**

    * Both clients complete commands and references within a sentence.
    * The TUI disables completion when the input contains more than one line.
    * `SetCursorColumn` selects a column in the current line. The widget exposes no line setter.
    * `CursorDown` moves by visual row, which differs from logical lines after wrapping.
    * `cursorRune` returns `-1` for multiline input, disabling the completion scan.
    * The Web UI uses the textarea's absolute `selectionStart` offset and supports multiline completion.
    * Required change: an upstream line setter or local row tracking consistent with the widget.

41. **Test suites that run on Windows. Done in v0.118.0.**

    * The Windows CI job runs tests since v0.87.0, scoped to what passes there: `internal/update` and `internal/childproc` whole, the handoff test in `cmd/localcode`, and the handoff and update tests in `internal/daemon`.
    * Widened in v0.92.0: `internal/userdirs`, `internal/skills` and `internal/rules` run whole, and the `cmd/localcode` filter also covers the two agent-directory wiring tests. Path resolution is a claim that has to be executed on the platform it is claimed for.
    * The first full run showed 52 failures across `cmd/localcode`, `internal/daemon` and `internal/session`, none in the code under test. Three causes account for nearly all of them:
        * A `t.TempDir()` holding a store's session logs cannot be removed while the store has them open; Windows refuses to delete an open file. `session.Store.Close` exists now, and the fix is `t.Cleanup(store.Close)` wherever a test builds a store, or a shared helper that does.
        * `TestDaemonEndToEnd` pastes a Windows path into JSON unescaped: `invalid character 'U' in string escape code`.
        * Tests isolating `HOME` did not set `USERPROFILE`, which is what `os.UserHomeDir` reads on Windows. Fixed at the three sites in `cmd/localcode`; others may exist in packages the job does not run yet.
    * Once a package is clean, drop it from the `-run` filter in `.github/workflows/gui-windows.yml` so the whole package runs.

42. **Handoff for `/update` inside the desktop window. Done in v0.95.0.**

    * The window serves the daemon's handler in its own process and wires no `Handoff` hook (`runGUI` in `cmd/localcode/modes.go`), so `/update` typed in the window takes the installer path: the MSI on Windows, the bundle replacement on macOS, and a reply asking for the window to be reopened. Anything else running is a refusal, as it was in the terminal before v0.86.0.
    * v0.88.0 described the window fronting a startup successor through `successorProxy` and did not wire it: `runGUI` never called `startupHandoffBinary`, and `successorProxy` had no caller outside its test. The deadcode allowlist recorded it as live behind the gui tag, which hid that.
    * Done in v0.95.0, both halves. At startup the window spawns the successor on a fresh loopback listener and serves the proxy. On `/update` it does the same mid-session: `windowHandoff` spawns the successor, retires the in-process daemon, swaps the window's handler to the proxy, and reloads the page. The successor watches the same alive pipe the terminal's does, so it exits with the window.
    * The settings window's install button still runs the MSI, and the window now registers with the Restart Manager so Windows starts it again when the install finishes (`internal/gui/restart_windows.go`). Windows' own rules apply: the window must have been open a minute, and an install needing a reboot does not restart anything.
    * Superseded in v0.149.0: the registration is removed. The window closes itself before the installer runs, so the Restart Manager never closed it and had nothing to restart. A helper runs the MSI after the window exits and starts the window again.

43. **Muse never receives the reasoning strength it asks for. Done in v0.95.0.**

    * The model's own card sets reasoning strength through the system prompt, as `Reasoning strength: <low|medium|high|xhigh>`, and asks for `high` or `xhigh` on coding and agentic work. localcode sends `reasoning_effort` on the request instead (`openAIEffort` in `internal/provider/openai.go`), which the model's chat template does not read, so every muse conversation runs at whatever the server defaults to. `/effort high` changes nothing on this family.
    * `/llm-doctor` writes the line into its own canaries (v0.90.0), so the probes run the model the way its publisher intends. Real conversations do not.
    * Done as described: `museReasoningLine` in `internal/agent/quirks.go` puts `Reasoning strength: <level>` into the system prompt on the model-quirk asset whenever an effort level is set on a muse profile or conversation, and `xhigh` is a level now, sent to the OpenAI wire as `high` and to Anthropic's as the high budget.

44. **No `top_p` or `top_k` on OpenAI-compatible requests. Done in v0.117.0.**

    * `oaRequest` carries `temperature` and nothing else from the sampling family, so a profile cannot ask for the `top_p` 0.95 and `top_k` 64 that muse's vLLM recipe specifies alongside temperature 1.0. `/llm-doctor` sets them directly on its own request bodies; a profile has no way to.
    * Adding them means a config field each and a decision about servers that reject `top_k`, which is not in the OpenAI schema and which vLLM accepts as an extension.
    * The decision taken: send it only when a profile asked, on the reasoning `reasoning_effort` is already sent on — most servers ignore an unknown field, and one that refuses it only ever sees it from somebody who set it deliberately.
    * Pointers rather than plain numbers, because zero is a value here: `top_k` 0 means "no limit" on vLLM, so "unset" had to be distinguishable from it.
    * Wired to all three backends rather than only the one the complaint named: a profile field that silently did nothing on Anthropic would be a new version of the same complaint. Both are dropped while a Claude model is reasoning, as temperature already was, so one profile can carry a sampling recipe and ask for reasoning without the two colliding.
    * Bounded in `Config.Validate`, because a sampling number outside its range is refused by the server in the middle of a turn — the worst place to read about a typo.


45. **Smart Agent's orchestration prompt told a muse to delegate to itself. Confirmed and fixed in v0.108.0.**

    * Reported: turning Smart Agent off noticeably reduced looping on Muse-Glimmer-30B. The bundle changes eleven things for the model (see `smartOn` and `smartAgent` sites), and the likeliest cause is the orchestration prompt `localVariant` in `internal/smart/prompt.go`, which every local family gets: "Searching the codebase: use Task with the explore agent. Do not grep the whole project yourself." and the same for review and verification. In a one-profile config every specialist is the same muse model, so the orchestrator delegates a search to itself, gets a summary it did not write, and re-delegates. Each Task is a full extra model call in a fresh context.
    * Second candidate: the paged `read_file` (800 lines with a `read on with offset=N` footer). A model that does not carry the offset re-reads the same window, which the repeat guard then ends.
    * How to confirm from what Smart Agent already records: with it on, every turn is in `~/.localcode/trace/localcode-<day>.jsonl`. Count `span == "tool"` records with `tool == "Task"` per `trace_id`, and count `span == "tool"` records per trace whose `parent_session_id` is set. A loop that is delegation shows as many Task spans under one trace; one that is re-reading shows as repeated `read_file` spans with the same session. The `stopped: N steps in a row only repeated` notice (v0.95.0) names the calls in the transcript either way.
    * If confirmed, the fix is a muse-specific orchestration variant that recommends delegation rather than ordering it, or that leaves the delegation tools out of a one-profile config where the specialist would be the orchestrator's own model. Not done unasked: it changes what every muse session is told.

    * **Confirmed against the reporter's own model**, a 30B muse served by LM Studio, through a shim that recorded every request. Same task, same workspace, one switch. With Smart Agent off: thirteen requests, two edits, both files correct. With it on: the orchestrator's first move was `Task(agent: "explore")`, and the sub-agent — the same muse — spent thirteen requests on `glob` and `grep` in a two-file project, found the answer at the eleventh, carried on, edited nothing, and was still running when it was cancelled. The two system prompts measured 4190 and 3547 characters, so the prefix cache could not hit either, exactly as predicted here.
    * **The second candidate is ruled out for this failure.** `read_file` was called twice with no repeat; the loop was delegation, not paging.
    * **Fixed by roster shape rather than by model id.** `smart.Solo` reports whether every routing category resolves to the same profile, and `OrchestrationPrompt`/`PlanPolicy` take it. The test is what the categories *resolve to*, not `len(Profiles) == 1`: `classify` reads a weight class out of a model id, so two local endpoints whose ids carry no size qualifier route everything to one profile — the population this exists for, and what a profile-count test would have let through.
    * The solo prompt states what delegation still buys — a context this conversation does not pay for — instead of ordering it, and says plainly that review, planning and running the build are not worth handing to the same model. Re-measured on the same model and task: no `Task` span at all in the trace, edits at request four, thirteen requests, both files correct. The penalty for having the switch on is gone.

46. **The window's installed copy stops updating after a startup handoff. Windows only, done in v0.117.0.**

   * On Windows an .exe cannot be replaced in place, so a startup update stages the new binary under `%LOCALAPPDATA%\localcode\bin` and the installed copy under Program Files — the one the shortcut starts — keeps whatever version the MSI put there.
   * The window then serves `successorProxy`, which forwards `GET /api/update` to the successor. The successor answers with its own version, which is the staged copy's and is current, so `available` is false and the settings panel says "localcode x.y.z is the latest release" with no install button.
   * The reply that creates the situation promises the opposite (`internal/update/install.go`: "the copy under … is still the old version, and the settings window's install button updates it"), and that button is now hidden by the same answer that hid the problem.
   * What still reaches the user: the daemon and the whole Web UI, because those are the staged copy. What never does: the window shell itself — the frameless chrome, the resize edges, `RegisterApplicationRestart`, the splash.
   * The decision taken: the window keeps one. `successorProxy` now takes the daemon this process built before it handed the listener over, and answers `GET /api/update` and `POST /api/update/install` from it while everything else goes to the successor. That daemon serves nothing and listens nowhere; it is kept precisely because it is the only thing in the process that knows how to run an installer, and because its version is the installed copy's rather than the staged one's.
   * The two routes join the two that were already kept for the same class of reason — the folder picker and the reveal — so the shape was there to follow rather than invent.
   * The mid-session handoff keeps nothing, and should not: that one happens *because* somebody just installed an update, and the daemon being retired is the one that did it. Asking it again would offer the release it has already applied.


47. **The four Web UI screenshots in `docs/img/` were of the old interface. Done in v0.106.0.**

   * `docs/where-localcode-differs.html` and its Korean twin embed `webui-full.png`, `webui-completion.png`, `webui-sessions.png` and `webui-outside.png`. All four had been taken before the interface study, so they showed the old palette, the old glyph icons, the full-width transcript and the permanent row of session buttons.
   * Recorded here as "needs a screen, and there is no path from this environment to a PNG on disk". That was wrong: Chrome over the DevTools Protocol both evaluates script and captures pixels, which is what the three interesting figures need — a completion walk mid-typing, the archive open, the permissions dialog scrolled to its boundary section. Retaken from a running v0.105.1 with three MCP servers, three named conversations and an archive.
   * Two interface faults surfaced in the taking and were fixed with them: every unclassed button was a filled lozenge of the accent, and a session row's controls reserved a blank band under every idle row. See the v0.106.0 entry.


48. **The carry-on nudge was measured on a task the model had already finished, and it went and worked again. Done in v0.109.0.**

   * `keep_going` sent one message — check whether the task is complete; if not, take the next step with the tools — and sent it **with the tools callable**. A model that had finished did what a compliant model does with tools in reach: it checked. Measured on the reporter's own 30B muse through a recording shim, a task finished correctly at request six cost seven more and the whole budget.
   * Both earlier fixes were patches over the same hole. v0.53.0 stopped the prompt asserting the work was unfinished; v0.107.0 narrowed what counted as work to a call that changes something. Neither touched the fact that the question and the means to answer it with more work arrived together.
   * The question is now its own request, sent with `tool_choice: none`. The tool definitions stay on the wire — a local server's prefix cache is keyed on the rendered prompt and the schemas are the front of it — and the model may answer but not act. A carry-on follows only an answer that says work remains.
   * LM Studio was checked directly for whether it honours the field on this model: with `tool_choice: none` the same request answers in prose where it otherwise calls a tool. A server that drops the field is handled rather than assumed away: a verdict reply carrying tool calls is counted as a carry-on, so the budget still bounds the turn.
   * Measured on the new build against the original repro, the same task and workspace the earlier entries used. Three runs, all three identical: seven provider requests, one question, **zero carry-ons**, both files correct. The same task cost thirteen requests under the shape v0.107.0 replaced and nine under v0.107.0 itself. On a second task — change a function's signature, then fix every caller until the build passes — two runs at eleven and fourteen requests, one question each, zero carry-ons, build passing; three control runs with the feature off took ten to twelve.
   * One measurement was thrown away rather than reported. A run came back as "no question asked", which would have meant the feature never fired on the repro; the request log showed the question going out and dying unanswered, because the trial script's poll cap had expired and it deleted the session mid-turn. The cap was raised, the script now reports whether it timed out, and the arm was re-run.
   * A second fault was found while reviewing the change and is fixed with it, having been in the old shape as well: pressing stop left the prompt in the history. A cancelled stream closes without a terminal event, which the loop reads as a model that stopped after running tools, so the carry-on was appended to a turn that was already over and the next thing the person typed arrived underneath it. The turn is now silent once its context is done, and a test that drives a real cancellation covers it.

49. **The transcript was a ribbon down the middle of a three-column window. Done in v0.109.0.**

   * `#transcript > *` was capped at a 37rem reading measure and centred, and the composer at that measure plus six rem. That is the right rule for a page of prose and the wrong one for this window: the middle column of three was a narrow band with empty ground either side, and a table, a diff or a file listing wrapped inside it while the window had room to spare.
   * Both now span and keep one `--gutter`, which is the only thing holding the text off the panel rules. The composer moved into the conversation column so that it is the transcript's width by construction — the panels either side are draggable and collapsible, so a padding would have had to be recomputed every time one of them moved.
   * Found in the same pass: two `#input` rules, the second of which reset `font: inherit` and had been silently discarding the document face the first asked for. Merged at the face the composer has actually been drawing, since changing it is not a change to how wide anything is.
   * And a second fault, in every build to date and nothing to do with width. `autoResizeInput` writes the measured height inline and nothing measures again, so a page laid out in a window with no size kept whatever `scrollHeight` returned there: measured at 996px on a page loaded into a hidden pane, drawn as a 240px empty box by the `max-height` cap, over a third of a small window. A box with no width is no longer measured, and a window that gains a size recomputes. Three tests, and the harness now models window-level events so a resize can be fired at all.

50. **A shelf that cost what the shelf being empty costs. Done in v0.110.0.**

   * Every session's event log was read and parsed at startup, archived or not, and the archive is the part nobody is looking at. Measured on a home shaped like the report's — 5 active and 100 archived conversations, 3,000 events each with two background tasks apiece, 708 MB on disk — the daemon answered its first request in 2.9s and sat at 1.8 GB resident. After: 0.18s and 109 MB.
   * Three things read it. `restoreOne` parsed every log into memory; `RehydrateAll` skipped an archived conversation but not the work that ran inside it; and `Scheduler.Restore` read every session's events looking for booked work.
   * The shelf is a subtree, not a flag. A background task's session is invisible and carries no `archived_at` of its own — `Store.Archive` refuses anything that is not a conversation — so a first attempt that gated on the flag alone still read every task log at startup, which on a busy conversation is the larger half of the events. `LoadAllFromDisk` now reads all the metadata first, computes the shelved set from the parent links that gives it, and reads only the logs outside it; `Store.ShelvedIDs` is that set, and the rehydrator and the scheduler ask for it rather than each doing their own one-hop parent check.
   * The log is read by the first request that wants it: `Append`, `Events` and `TailSince` ask before they take the store's lock. `Append` above all, since the sequence numbers live in the log and handing out seq 1 to a session whose file ends at 6,000 breaks `since=` replay and Last-Event-ID resume for it permanently.
   * Two faults were found reviewing the first attempt, and both are in it because of how the read was written rather than because of what it does. Reading the file **with the store's mutex held** stopped every other conversation's output for the length of the read — that mutex is taken by every append and every fan-out in the process — so the read now happens outside it and installs under a short lock. And **swallowing a read error** left the session present, empty, and with its sequence number at zero, which is exactly the duplicate-seq corruption above; a missing file is still an empty session, and every other error is returned so the caller refuses instead of writing.
   * The scheduler is a behaviour change, and a smaller one than the first attempt claimed. A booking has never run a turn in an archived conversation — `Scheduler.fire` looks at the parent and marks the row missed on sight — so the first attempt's justification, that archiving stopped a turn firing where nobody would see it, was false. What actually changes: a booking whose moment passes after a restart is no longer marked at that moment, because nothing under the shelf is armed; retrieval marks it, and says the conversation was archived rather than that localcode was not running. Archiving itself leaves the timers alone.
   * Two pre-existing scheduler faults surfaced in that review and are fixed with it: the per-conversation id counter was rebuilt only from surviving rows, so a cancelled booking's number was forgotten and reused, against what the comment beside it claimed; and a restore over an already-armed row left two timers on it.

51. **The splash named the version being replaced. Done in v0.110.0.**

   * Reported with a photograph: the window read `LocalCode v0.108.1` above a status line reading "starting localcode 0.109.0". Both were true. The label is the shell's own version, fixed when the window opens, and after a startup handoff the shell is the copy the shortcut points at rather than the one about to serve.
   * The version is what anybody looks at to decide whether an update took, so it is the wrong one to be stale. `Launch` now hands its start function a `setVersion`, the splash's version span has an id and a writer, and the handoff calls it as soon as it has read the successor's version — which is the same moment it already says "starting localcode x.y.z". It is put back if that successor will not start, since having just promised a version, leaving it up while the old binary serves is the same untruth the other way round.
   * Found in the same review: `internal/gui` is behind a build tag, so the race lane never compiled its tests and the check gate only built the package. Its suite had been failing since the icon was redrawn, on a test that pinned the old palette as its own premise — so a new test in that package could pass and be invisible. The gate now runs `go test -tags gui ./internal/gui/`, the premise asserts that there is a `#` to encode rather than which colour it is, and the two announcements the splash makes during a handoff are covered by tests in the default build.

52. **Reasoning effort was a word you had to know, and one answer for a conversation that can change model. Done in v0.111.0.**

   * Setting it meant typing `/effort xhigh` and knowing whether this model had that step. Four of the five words do nothing on an adaptive Claude, `xhigh` does nothing on anything but muse, and there was no way to find that out except by reading what `/effort` printed afterwards.
   * The control now offers the levels the model tells apart and refuses the rest. The list is computed from what the adapters actually put on the wire: `{off, high}` where the family decides the amount itself, `{off, low, medium, high}` where each level is a token budget or a `reasoning_effort` word, all five on muse, which reads the strength from its system prompt.
   * The list travels with the answer rather than living in each client. Two clients with their own copies of it is two places to update when a family is added, and one of them will be missed.
   * The answer is kept per model. One conversation can change model without being asked to — a fallback does it — and a level that suited a muse is a word a Claude has no step for. Keyed by model id, with the conversation-wide value that predates it still answering for a model with no entry of its own.
   * Eight faults came with the first cut and were caught by an adversarial review before release: the data race below, the level being the one request field re-read mid-turn, a level list that ignored the reply cap and so offered two steps that send the same number, "back to the profile's" doing nothing on a conversation that predates the per-model field, `/effort` storing a level the picker refuses, `/effort` changing the level without announcing it, a fork losing the level, and the terminal footer keeping the previous model's. Each is fixed with a test that fails without the fix.
   * The data race is the one worth naming. `Session` is copied by value everywhere it leaves the store, which was enough while every field was a value; the per-model levels are a map, and a value copy shares the map header. The daemon lists sessions on one request and sets a level on another, so that pair raced — and a caller could write into the store through a session it had been handed. Every path that hands one out detaches it now, with a regression test that fails both ways without the fix.
   * Found while building it: an agent switch changes the model and nothing told the control. It went on showing the level and the steps of the model it had left, which on a one-switch family is a dial that does nothing. The daemon announces from the switch handler, so both clients redraw from one place.

53. **The desktop window never installs an update at startup on macOS or Linux. Done in v0.117.0.**

   * Two of the three startup modes ask whether there is a newer release: `runDaemon` and `runEmbedded` both call `autoUpdateAtStartup`. `runGUI` never has — the call was added to the other two when the feature landed and the window was already in the tree.
   * It is not an oversight to copy the line into. The window's daemon is built inside the callback `gui.Launch` runs, which is after the window is on screen, and `autoUpdateAtStartup` ends in `exec`: replacing a process that is holding a native window is not the same operation as replacing a headless one. Doing it before `gui.Launch` would mean building enough of a daemon to read the config before the window appears, which is the several-second blank the splash exists to remove.
   * Two ways out, both decisions rather than patches. The window could take the successor path it already has on Windows — `startupHandoffBinary` keys off a platform constant, and a caller that says "I cannot exec" rather than a platform that cannot would put every window on the proxy — or the update check could run before `gui.Launch` on a cut-down daemon. The first reuses machinery that took several releases to make reliable; the second reintroduces the delay the splash was built for.
   * The first way out was taken, and it was one line of meaning rather than one of code: `startupHandoffBinary` now takes the caller's answer to "can you exec?" instead of reading `selfRestartAvailable`. A window says no on every platform, because what stops it is holding a native window rather than anything about the operating system. The headless daemon and the terminal still ask the platform, which is right for them.
   * `ApplyForHandoff` was already correct on Unix — it falls through to `Apply`, which replaces the binary in place — so nothing about the install half had to change. The machinery this reuses is the one that took several releases to make reliable, which is exactly why it was the way out to take.
   * Guarded by reading the source rather than by running it: the next step of that function asks GitHub for a release and installs it, so a test that drove it would be a test that downloads. What is worth protecting is which answer each caller gives, and that is what is written down.

54. **Stop did not reach a search. Done in v0.113.0.**

   * Reported as "clicking stop should stop a running tool too". Most of it already worked and was measured doing so: a `sleep` started by the bash tool dies with the turn, because `shell.Command` binds it to the context and kills the whole process group; MCP passes the context to the server; `check` goes through the same shell; a permission prompt has a `ctx.Done()` arm.
   * The gap was `internal/tools/search.go`. Its three `filepath.WalkDir` sites took no context, so a stop during a `grep` or `glob` ended the turn on paper — the model was never asked again — while the walk carried on to the end of the disk, holding the turn's goroutine and the session's busy flag.
   * Three shapes, three answers. The walks check between entries and return a sentinel the caller can tell from a read error. A scan inside one file checks every 4,096 lines, because the walk only looks between files and one log can be the whole search. A pattern with no `**` is `filepath.Glob`, which has no hook at all, so the wait sits beside it and the abandoned glob finishes unread — safe here in a way it would not be for most work, since it reads directory entries and returns a list.
   * The first cut of this fix missed the third shape and its own comment claimed otherwise. The review measured it: a cancelled non-`**` glob ran 339ms and returned its whole 2.2 MB answer. Two of the new tests were also vacuous, matching nothing because the pattern's depth did not match the fixture; the uncancelled test now asserts every pattern it stops actually matches something.

55. **A slash command that did not exist was handed to the model. Done in v0.114.0.**

   * Reported with the transcript. Somebody typed `/clean`; nothing here recognised it, so it fell through every route and was sent to the model as an ordinary prompt. The model's own reasoning is in the log: "The user typed /clean twice. Possibly they want to clean up the home directory?" — then `find /home/... -name "*.md" -o -name "*.txt" -o -name "*.log"`, `ls -lh`, `du -sh` across the home directory, and the line "Maybe they want to clean up the home directory by removing empty directories or temporary files." It was cancelled before it removed anything.
   * Nothing was deleted, and that is luck rather than design: the model was choosing between asking for clarification and removing files, with a shell and skipped permissions, because a typed command reached it as an instruction.
   * A message beginning with a slash is somebody addressing the program. It is now answered here — last in the route table, so every built-in, custom command and skill still wins first — and never sent on. The answer names the closest command when exactly one is a single edit away, which is the case that produced this: `/clean` for `/clear`.
   * A path is not a command. A first word carrying a second slash or a dot goes to the model as it always did, so "/etc/hosts needs a line" is still prose.
   * Two existing tests asserted the old behaviour — "unmatched slash text is sent as is" and "unknown slash command still goes to model". Their comments defended it only as "keeps its old behavior". Both were rewritten to the safe contract, keeping the property they were really protecting: a near miss must not load somebody else's skill body.
   * The same report showed a second fault. `/clear` typed while that stuck turn was running was refused with a 409, and both clients read every 409 as "a turn is running, queue this" — so it was queued in silence and delivered later. The daemon marks this refusal now, and both clients show it.


56. **A command-by-command comparison with opencode, and the twelve things it found. Done in v0.116.0.**

   * Every one of opencode's 33 slash commands was matched against localcode's by reading both implementations, not by comparing names. Sixteen pairs had been called "already covered" in an earlier pass; none of the sixteen turned out to be identical, five were not covered at all, and one of them was a regression this project had just shipped.
   * The regression first. `routeUnknownCommand`, added in v0.114.0, answered any slash nothing else claimed — without checking whether the name existed. `/init`, `/memory` and `/usage` accept no argument, so `/init focus on tests` fell through to it and was told "There is no /init in this build", directly above a list containing `/init`. A name that is known now gets a different answer, saying what was refused and why, and still does not reach the model.
   * `/init` takes what to focus on, the way opencode's does, and its prompt asks for the things a repository actually says about itself: lockfiles, CI workflows, pre-commit configuration, monorepo boundaries, and rules files another agent left behind.
   * `/status` is the one that mattered most. An MCP server that fails to connect said so in a Web UI indicator and nowhere else, so a terminal had no way to see that a server was down, let alone read the error. It now lists every server with its state and last error, plus the skills, custom commands, agents and workspace.
   * `/debug` is the block to paste into a bug report: version, platform, session, agent, model, effort, workspace, config path, and what is attached. opencode copies its equivalent to the clipboard; this build has no clipboard code at all, so it prints.
   * `/workspace [path]` closed a plain asymmetry: the directory a conversation works in was reachable only from the Web UI's button. The move waits for an idle session, for the reason `/clear` and `/rewind` do — a relative path resolved either side of it lands in a different project — and both clients now hear about it on a `workspace.changed` event, so one client's button cannot go on naming a directory the other has left.
   * Four session operations existed only as Web UI buttons: `/new`, `/rename`, `/fork` and `/delete`.
   * Leaving was three keystrokes short. `/exit`, `/quit` and `/q` did not exist, and the bare word `quit` reached the model as an ordinary prompt. The three places that each held their own copy of the exit check are now one function, which is what would have let `quit` be added to two of them.
   * Ctrl+C took a half-written prompt with it. The first one clears the line, as a shell prompt does; the second leaves.
   * Any picker can be narrowed by typing. Every key was already being swallowed by the picker and doing nothing, so this costs no keystroke that meant something else.
   * Ctrl+E steps the reasoning effort without opening a list, which is what makes dialling it up and down through a long job tedious.
   * `/rewind` gives the undone prompt back, into an empty box only. This is as much of opencode's `/redo` as is honest here: the conversational half is restored, and the file half cannot be, because the pre-images are kept and the post-images are not.
   * Six aliases for commands that already existed, because they are the words people arrive typing: `/agents`, `/models`, `/mo`, `/sessions`, `/resume`, `/continue`.
   * Left for their own cycle, and why. Picking a model independent of the agent (opencode's `/models`) is a session model override, and model resolution also decides the provider, the effort levels and the token ceiling — too much blast radius to attach to this. Detaching a synchronous sub-agent mid-flight into the background (opencode's Ctrl+B) is a redesign of how `SpawnSync` blocks. Re-applying an undone turn's file writes needs post-images that are not kept.
57. **The three a parity review left for their own cycle. Done in v0.117.0.**

   * Item 56 closed twelve findings and named three it would not attach to that change: picking a model independent of the agent, letting go of a synchronous sub-agent, and re-applying an undone turn's file writes. Each was a design decision rather than a patch, and each is here with the decision stated.
   * **Which model answers.** What is chosen is a profile, not a model id. A model does not travel alone — the provider that serves it, the token ceiling, the context window — and storing "answer on claude-opus-5" against an agent pointed at a local vLLM would name a model that provider cannot serve. The profile already knows all of it, and the agent keeps its prompt, its tools and its permissions, which is what separates choosing a model from switching agent. Kept per agent for the reason effort is kept per model: agents are pointed at models that suit them, and a choice made while talking to one should not follow you to another.
   * **Letting go of a sub-agent.** The obstacle was a context, not a policy: `spawnSync` ran the child on the caller's own goroutine under the caller's own context, and a context cannot change parents once it is built, so a child derived from the parent turn could never outlive it. The child now runs under a context of its own and the link to the parent is a goroutine — which reproduces the old behaviour exactly while attached, and simply stops watching once the child is let go. What the model is told matters as much as the mechanism: "still working, do not start it again" rather than "cancelled", because a model told the second one reasonably starts the same job over, which is two sub-agents doing one piece of work with one of them invisible.
   * **Redo.** Not a new store, a moment. Pre-images are kept as a matter of course, which is what makes undoing always possible; post-images are not, which is why redoing was not. During a rewind, immediately before each pre-image goes back, the turn's own result is still on disk — so that is when it is copied, into the same content-addressed store, where a file the turn left unchanged costs nothing new. The conversation half is the append-only shape the rewind already uses: a marker naming the rewind it cancels, and `applyRewinds` reading both. Offered only while the rewind is still the last thing that happened, because putting an undone turn back underneath a conversation that has moved on interleaves two histories.

58. **The release gate ran every test one way. Done in v0.117.0.**

   * `check.sh` ran `go test ./... -race` and nothing else. The race detector is five to ten times slower, so a test whose timing assumption only holds at that speed passes the gate and fails for anybody who types `go test ./...`.
   * One did, and it shipped: a search cancelled two milliseconds in, on a tree that walks in under two without the detector. It was green in v0.116.0's gate and red on a plain run of the same commit.
   * Two fixes, because either alone leaves the hole. The test now measures how long the search takes on the machine it is running on and cancels a tenth of the way in, so it asserts a property of the code rather than a number from one build mode; and the gate grew a plain lane beside the race one, in its own group so it runs alongside rather than after.



59. **The eleven that were still open. Done in v0.118.0.**

   * Closed together because they were the whole remaining list, and several turned out to share a shape: a control that existed and could not be seen, or a claim wider than what was enforced.
   * **Hooks (4, 16).** A timeout arrived as `signal: killed` in a warning, indistinguishable from a script that ran and failed, and the tool went ahead — so a `pre_tool_use` guard written to stop something dangerous was silently not stopping it. A hook that does not finish now says it never decided. The default failure policy stays permissive and that is the decision, not inertia: a hook that cannot run and blocks everything locks somebody out of their own tools mid-session, which is the commoner accident and the more damaging one. `fail_closed` is one line of config for the other case, and covers not-finishing only — a script that ran and exited non-zero has decided, and treating each of its bugs as a veto would be a lockout per bug.
   * **Session logs (17).** The review's answer: `0644` in a `0755` directory, which on a shared machine is every other account on it — and compaction records its summary in full, so one event holds a condensed copy of the whole conversation. The checkpoint blobs in the same package had been `0700` since they were added; the tighter answer was already here, applied to the copies of files and not to the conversations about them. Existing directories are narrowed on open, because a directory keeps the mode it was made with. Retention stays manual and documented rather than automatic: deleting somebody's conversations on a timer is not a default to introduce.
   * **Usage (11).** Read from the logs when asked rather than kept as a running total, so there is one place the truth lives. Archived conversations count — they happened, and a total quietly leaving them out is wrong in the direction nobody checks, which is the same reasoning that keeps a rewound turn's tokens in the per-session figure.
   * **Terminal (24, 40).** A stopped turn left its queued prompts saying they had been sent, about messages the daemon had already dropped; they are rewritten rather than removed, because taking the words away silently is the other half of the same fault. And completion works past the first newline: reading the offset is exact arithmetic over the widget's own logical lines, and writing the cursor back never names a row at all — the tail goes in first, the cursor goes to the one position that needs no arithmetic, and the head is typed in front of it.
   * **Agents (37, 38, 23).** The specialists were delegatable and not selectable, and nothing underneath was ever the obstacle: `profileFor` and `agentConfig` have always resolved one by name, so the gap was the listing and the check beside it. Orchestration is no longer offered to a turn that could never authorize it — the permission resolver is asked before the tools are advertised, which needed the session id to be on the context from the start of a turn rather than only around the tool calls. And `/keep-going` now says what the conversation it was typed in actually gets; the explicit completion signal that item asked for arrived with the keep_going redesign, measured at 13 requests down to 7 with one tool-less question and no carry-ons.
   * **Network (29).** The honest scope, and saying so is the point. localcode's own outbound connections all meet at `http.DefaultTransport` or a clone of it, so one checked dialer covers the providers, remote MCP and the update check. A shell command is a separate process with its own sockets and is not covered; refusing to *run* commands whose names look networked would be theatre, defeated by a script or a different binary name in seconds. What bounds those is the permission prompt on bash and the operating system, and the documentation says exactly that rather than implying a control that is not there.
   * **Windows (41).** The three named causes fixed rather than worked around: every test that builds a store closes it, the end-to-end test marshals its nested tool arguments instead of hand-escaping one of the two levels, and the tests isolating `HOME` set `USERPROFILE` — which is what `os.UserHomeDir` reads there. `internal/session` and `internal/daemon` run whole on Windows CI now; `cmd/localcode` keeps its filter, since what remains there is about driving real processes rather than about paths.
   * And a fourth cause, found by widening the filter and reading the log rather than the badge: **the Windows test step could not fail the job.** A multi-line `run:` under PowerShell reports only the last command's exit code, so every `go test` line but the last was advisory. The first widened run had 27 failures in `internal/session` and was reported green. The step is `shell: bash` now, where Actions sets `-e` and the first failure ends it.
   * The 27 were one bug and one blind spot in the fix for it. `Store.Close` was being registered by a pass that matched `session.NewStore(` — which is every call outside the package and none inside it, so `internal/session`'s own tests got nothing; and `LoadAllFromDisk` returns a store too, which nothing was closing anywhere. Both shapes are covered now, and the check that found them is the one worth keeping: grep for every construction and assert a `t.Cleanup` within a few lines of it.


60. **Two permission tables nothing walked. Fixed in v0.120.0.**

    * A sweep for remaining work looked for hand-maintained lists with no guard — the shape item 59's coverage guard had just found four untested commands in. Both permission tables in `internal/config` were that shape, and neither was merely untested.
    * `secretPatterns` denied the absolute spelling of seven credential files and allowed the relative one. The patterns read `*/.npmrc`, and `*` matching any run of characters still leaves the `/` a literal the subject must carry. The subject arrives as the model wrote it, so the guarded spelling was the one that almost never arrived: `.npmrc`, `.pypirc`, `.aws/credentials`, `.aws/config`, `.kube/config`, `.docker/config.json`, `.gnupg/secring.gpg` and `.ssh/config` were all readable with Smart Agent on. The existing test passed because its one `.npmrc` path was `/home/u/.npmrc`. Two entries — `.env` and `.netrc` — were listed bare beside their prefixed forms, so whoever wrote the list saw this twice and the other seven were not caught.
    * `wideProgramNames` never trimmed `.exe`, so on Windows an "always" on one narrow command became a wildcard: `rm.exe -rf build` persisted `rm.exe *`, and so did `python3.exe`, `bash.exe`, `node.exe` and `sudo.exe`. Two names were worked around by listing them twice; the other forty-five were not.
    * The guards state the requirement rather than the list: a table of credential files each checked relative, absolute and tilde, because keying the test on the patterns is what let the hole survive. Reverting either fix fails them with the symptom.

61. **What the v0.120.0 sweep found, and what it did not.**

    * Ninety-five candidates were raised from six angles — this file's own open items, the UI ideas table, the CI and gate lanes, source markers, hand-maintained lists with no guard, and documentation drift — and each was verified against the code by a separate reader, because a record saying "Open" two releases after the work shipped is the failure mode this file has.
    * Seventy-four are genuinely open or partial, twelve had already shipped without the record being updated, and nine were notes with no work in them. The stale twelve are corrected in place above.
    * The largest single gap is coverage, not features: there is no Linux or macOS CI job at all, so `vet`, `gofmt`, `-race`, `deadcode`, the doc-link check and the Web UI suite run only on the developer's machine, and 23 packages with tests — `internal/agent`, `internal/tui`, `internal/tools` and `internal/provider` among them — never run on Windows. Item 33 records the decision to defer a second workflow; that decision predates v0.118.0 shipping green with 27 failing Windows tests.
    * `scripts/check-fmt.sh` discarded `gofmt`'s stderr and forced success, so a Go file that would not parse passed the fmt check — the fifth check-that-cannot-fail found in three releases, and in a script whose own comment exists to explain why the naive version cannot fail. Fixed in v0.120.0.

62. **Six records describing shipped work as remaining. Corrected in this pass.**

    * Items 39, 31, 35, 26, 28, and 36 each described work as remaining that the code already did: `/redo` end to end, all four debate parts (each past its bullet), the `check` validator on the default path, the unconditional trace writer with retention, a provenance class used in three production sites, and orchestration's stage events, durable per-unit answers, and child-session deletion. It had already happened that week: somebody was sent to build something that exists.
    * The cause is structural, not carelessness. Nothing ties an item's status to the code it describes — a record goes stale the moment the work ships, and no check fails when it does. The v0.120.0 sweep found twelve of the same shape for the same reason. A file whose value is being the record cannot rely on being re-read.
    * What was done about it: each correction above cites the file that proves it, so the next reader can re-verify rather than re-trust; settled exclusions (the two-name capture set, per-item pipelining) are named as decisions with their locations instead of sitting in missing-capability tables where they read as oversights; and prior questions (item 31's table) are labelled as questions so nobody picks one up as a task. What was not done: no status is wired to any test, so this file will go stale again — that wiring is the actual remaining work, recorded here so it is not lost with the rest.

63. **Seven questions that were somebody's to answer, answered: none of them.**

    * A scoping pass over the eight partially-done items separated what the code could settle from what it could not, and the second list came back to the owner. All seven are declined. They are recorded here rather than left out, because a question nobody wrote down is a question the next sweep re-opens — twelve items came back that way in v0.120.0.
    * **Signing and notarization.** Who holds the Apple Developer ID and the Windows code-signing certificate, and where the private keys live during a release cut from one machine. Declined. The macOS `.app` stays unsigned and the `.msi` unsigned, which is a real cost to somebody installing either, and it is the cost being accepted rather than an oversight. Nothing in the tree references a key, and no build script asks for one.
    * **A known-server registry for MCP.** What the source of truth for "known" would be. Declined, and it is the one with no buildable answer either way: there is no list, no feed and nothing to fetch, so the choice was between inventing a curation source and not having the feature. Declared-version pinning, the half that needed no such source, shipped instead.
    * **Language-specific syntax validators.** Whether to ship Go validation through `go/parser`, which would be exact and small here, or stay language-agnostic. Declined. localcode stays agnostic and leans on the project's own `verify_command` and `post_tool_use` hook, which already reach the default path.
    * **Widening the rewind capture set to MCP filesystem writes.** Declined. The two-name set is a documented structural exclusion, not an omission: a restore that quietly puts back three of the five files a turn changed is worse than one that puts back none, and every reply says which files it could not cover.
    * **A retention default for orchestration child sessions.** How many to keep. Declined, which leaves the sessions on disk and the deletion machinery unused — the mechanism exists for a policy nobody has chosen, and that is the state, written down.
    * **Turn-log compression.** Declined, and it was declined once already: `docs/SMART_AGENT_DEFERRED_ITEMS_IMPLEMENTATION_2026_08_26.md` records under its design decisions that "compression is not implemented. The recorded decision favored bounded line-JSON retention over maintaining another file format." The bound it was meant to provide exists. Re-asking a settled question and getting the same answer is worth recording once so it stops being asked.
    * **Per-item pipelining in Orchestrate.** Declined, and likewise already settled in the code itself: `internal/agent/orchestrate.go:66-69` states the tradeoff and the decision — "pipelining an item through the remaining stages on its own buys wall clock and costs a per-item state machine, and it is deliberately not in this version."
      Reversed in v0.169.0 for one shape, a fanout over the fanout just before it, at the user's request. Other stages still run as barriers.
    * The pattern in the last two is worth naming: both were listed as open work in this file while the decision against them sat in a source comment and a design document. A record that does not know what the code already decided will keep proposing it.

64. **Desktop window: links and drags on macOS are unverified. Verified in v0.182.0.**

    * v0.150.0 answers WebView2's new-window request, so a link opens in the system's default browser on Windows (`internal/gui/newwindow_windows.go`). The macOS window installs no handler. What WKWebView does with a `target="_blank"` link is not verified.
    * Card and group drags were driven with a real mouse in WebView2 on a Windows runner, by a workflow on a `diag/` branch that is not part of the release checks, and in a Chromium pane. A request to drive the macOS window was declined, so no drag has been tried in WKWebView.
    * The Windows hook reads an unexported field of `webview_go` and calls COM through hand-built tables. `internal/gui/newwindow_test.go` pins the library version and checks every slot number against its header. Bumping the module means repeating a real click on Windows.
    * The first bullet was out of date by v0.174.0: since then the macOS and Linux window binds `lcOpenExternal` (`internal/gui/newwindow_other.go`), and the page sends a click on a web link to it (`internal/daemon/static/js/links.js`).
    * Verified in v0.182.0 on a GitHub macos-15 runner by `gui-macos-e2e.yml` (`test/gui-macos-e2e`), with a real WKWebView window and mouse events posted through the Accessibility API. A link in the model's reply, clicked, opened in Safari and reached its page, and the window kept the conversation. A card dragged onto another moved in its group, and a group header dragged onto another moved the group, each read back through `/api/sessions`. The run is by hand (`gh workflow run gui-macos-e2e.yml`) and on pushes to `ci/**` that change it, not on every push. A runner that does not allow posted events fails it with exit status 3.

65. **Settings: an answer and an announcement cannot be put in order. Fixed in v0.180.11.**

    * A setting change is answered to the client that made it and announced to every client as `settings.changed`. Neither carries anything that orders the two. The page compares the announced value with the one it holds, and takes a difference as "moved from somewhere else".
    * Found by review of v0.179.2: when the announcement of a page's own change arrives after the answer to its next change of the same switch, the page clears the "applied, but not saved" warning the second change earned. The switch is then in force, not saved and not warned about. Reproduced in the test harness for keep going and auto-delegation. The same comparison has been in the five Agents-tab switches since v0.179.0.
    * The other direction, also known: an answer that arrives after the announcement of a later change made elsewhere is drawn over it, for every switch that answers in two parts.
    * Both need the announcement to be late by a whole further change, which has not been seen outside the harness. Not fixed in v0.179.2.
    * A fix: number the daemon's setting changes, apply and announce each under one lock, and carry the number in `settings.changed`, in each two-part answer and in `GET /api/settings`. A page can then drop whatever is older than what it has drawn. The commands in `internal/agent/toggles.go` change the same settings and would have to take the same lock.
    * **Fixed in v0.180.11.** `settingsChanged` in `internal/daemon/daemon.go` takes the next number, reads the snapshot and sends `settings.changed` under one lock, so announcements go out in number order and a higher number is always a later read. Each daemon names its count with an epoch that is new at every start; the page compares numbers within one epoch and takes a new epoch as current, so a daemon that replaced another (a restart, an update's handover) is drawn though it counts from the start again. An epoch the page has left is not drawn again: a second review found that during a handover the daemon being replaced can still answer or announce after its successor has, and was taken as current. A count from the start time, which the first version used, was found by review to drop everything a daemon started with its clock set back announced. The snapshot carries the delegation target, and the page draws it from `settings.changed`: review found an announced target was never drawn, and an older answer for it is no longer drawn either. Every route that changes a daemon-wide setting answers from the snapshot its own announcement carried, with the same number, and `GET /api/settings` reads its values and the number under the same lock. The apply itself stays outside the lock, so the commands in `internal/agent/toggles.go` are unchanged: they reach the same function through `OnSettingsChanged`. The page draws nothing numbered lower than what it has drawn (`settingsCurrent` in `state.js`), and an answer older than that keeps its warning while the switch still has the value it reports (`takeAnswer` in `settings.js`, the same rule in the delegation panel). `internal/daemon/settings_seq_test.go` and `test/webui/settings_order.test.js` cover it.
    * Not covered. `config.changed`, which a command writes into its conversation's log, carries some of the same switches with no number, and the page still applies it. A change made between a route's apply and its announcement by another writer is answered with that writer's value, under this route's save outcome. A late answer keeps its warning when the switch was moved elsewhere and back to the same value. The per-conversation switches in the permissions window (`permissions.changed`) are not numbered: see item 66. Epochs carry no order: a page meets them in the order daemons start, except in one shape a third review found. Two handovers in a row, A to B and B to C while A still drains a turn, with B's answer to a change arriving after the page took C, make the page take B and drop C until it reloads; it reloads when its stream moves off A, which `daemon.replaced` tells it to do. Re-reading `GET /api/settings` on a new epoch was considered and not done: the read can go out on a kept connection to a daemon still draining. Ordering epochs needs the successor to know its predecessor's, through the handover.

66. **Permissions window: a switch's answers are not ordered, and not tied to their conversation. Fixed in v0.180.10.**

    * The four switches in the permissions window are sent as they are pressed (`setSessionSwitch` in `internal/daemon/static/js/modals.js`). Two changes of one switch can be out at once and their answers can arrive in either order. The delegation panel and the rules list send one change at a time since v0.179.2. The switches do not.
    * An answer that arrives last is drawn last. A failure that arrives after a later change of the same switch was taken is still said, though the daemon has what the box shows. A snapshot from an earlier change draws the box at a value the daemon no longer has.
    * The answer is not checked against the open conversation. A request still out when the conversation is switched applies its snapshot to the new conversation's window, or says its failure there. `loadSessionPermissions` in the same file has that check.
    * All three are in v0.179.0. Found by review of v0.179.2, which for one commit cleared a switch's failure when a later change of it was taken: with the answers crossed that cleared a failure the box still disagreed about, and it was taken out again. A failure stays said until the window is opened again.
    * A fix: send the switches through `serial()` as the other two windows do, and drop an answer whose conversation is no longer the open one. Clearing a failure when the switch is next taken is sound after that, and not before.
    * **Fixed in v0.180.10.** The four switches share one `serial()` queue (`switchChanges`), one queue rather than one per switch because every answer is a snapshot of all four. The **forget** buttons go in the same queue, because their answer is the same snapshot: review of the first fix found a forget sent ahead of a queued switch change, its older snapshot drawn last. Each change is sent to the conversation it was made in, and its answer, snapshot or failure, is dropped when another conversation is open by then. A switch's failure is cleared when a later change of the same switch is taken. `test/webui/permission_switch_order.test.js` covers the order, forget, the clearing and the conversation switch. Not covered: a conversation left and opened again while a change is out takes that change's answer and the fresh read in whichever order they arrive, which needs the numbering item 65 describes. A change that is never answered holds the switch changes behind it, as in the other two windows: the API client sets no timeout. The queue is one for the page, so that holds other conversations' changes too. A queued answer is not ordered against a `permissions.changed` announcement (another window, a prompt toggle, an "allow anywhere" answer): one slow to arrive is drawn over the newer announced state until the next snapshot. Found by the second review, reproduced on v0.180.9 as well, and also needs item 65's numbering.

67. **SSH terminal: text sent ahead of a prompt is taken as gone. Text typed after Ctrl+C fixed in v0.179.3, text typed while a command runs in v0.180.5. A mark taken as the end of whatever runs open. The four open cases accepted as limits in v0.182.0.**

    * Found in v0.179.3 while fixing the opposite fault (a line taken as holding text it did not). Each case ends with the model's `run` typed onto text nobody ran, so the shell runs one line made of both. Each was reproduced with a test.
    * **Text typed after Ctrl+C at the prompt. Fixed in v0.179.3.** Ctrl+C drops what came before it. The mark of the prompt it brings cleared everything the terminal knew of typed text, the text after the key included. For the model that took one `key` call (`ctrl+c r m` left `rm` on the line). For `type`, and for your own typing after a Ctrl+C, it took a remote slow enough that the text was sent before the prompt arrived. A mark now clears only what was typed before the last key that drops the line or sends it (a Ctrl+C at the prompt, yours or the model's, your Enter, a `run`). `TestNoRunIsTypedOntoTextInAnyOrderOfKeys` in `internal/sshterm/line_test.go` goes through every order of those keys and prompt arrivals to five steps.
    * **Your text typed while a command runs. Fixed in v0.180.5.** Typed and not sent, it is on the next prompt's line when the command ends, unless the command read it. The terminal did not count it, and a `run` more than 10 seconds after your last key was typed onto it: `echo typedecho hi`, bash and zsh through a real sshd.
    * How it is told: bash and zsh draw what waited for them right after the prompt, in the same write (measured, 0.2 ms apart), and draw nothing of what a command read. For text alone, the terminal reads the line when the prompt is drawn: the prompt is taken to end where the end of what you typed starts, so the line is empty again once you erase it, and a line with none of it on is empty (`q` to a pager). Anything else keeps the line yours until your Enter or Ctrl+C, read by the command or not, because the screen cannot say what the shell made of it: a key that is not text (measured: Up recalls a command, Escape and Ctrl+X show nothing and take the next line's first character, `cho RAN-ok`), a Tab, a bracketed paste that keeps a line end or that the shell at its prompt does not take as one (bash 3.2 draws its marks), text after a line sent while the command ran, text with a character no shell draws as typed (U+200B, a combining accent: bash draws it in no cell of its own, zsh draws `<200b>`, measured) or that the terminal draws in the cell before it (an emoji's skin tone, Thai SARA AM: first after the prompt, it is in the cell of the prompt's space), a prompt still not drawn, a cursor at the left edge (nothing left of it on the row to read), and a cursor in the last column (on the last character written or over a blank cell, which the screen does not tell apart). Text that reaches the left edge of the cursor's row can go on in the row above, and keeps the line yours too. The prompt is recorded only where the row up to it ends as the last prompt did: at the cursor when none of the text is there, and where the text starts when some is. Output drawn since the command ended (a background job's, before the prompt or after it, its end matching the text's or not) holds the line, and so does a prompt whose last character the terminal drew in one cell with the text's first. A signal to a command drops what waits in the terminal and ends no hold: the terminal cannot tell text after a line sent ahead, which the signal drops, from text after a line a command read, which the shell has on its line. What is typed after the signal starts on an empty line (Ctrl+D then leaves a REPL). Reviewed in eleven rounds before release, the last after v0.180.5 and fixed in v0.180.7; each found ways the reading took text for gone (Alt+Enter, a smaller terminal before the reading, the last column, wrapped and recalled lines, bracketed pastes, text after a line sent ahead, PowerShell's Ctrl+U, a no-break space, a zero-width space, a Ctrl+C to a command dropping the line zsh's Ctrl+O brings back, output drawn since the prompt, a signal key to a full-screen program, a character drawn in the cell before it, output ending as the text does), each reproduced and kept as a test in `internal/sshterm/typedahead_review_test.go`. `TestRealZshKeepsTheLineCtrlOBringsBackPastACtrlC` holds the Ctrl+O case against the real zsh. Judging keys by the screen, as the second to fourth rounds tried, each time opened a new way, and was given up for the rule above. `TestRealShellsKeepWhatWasTypedWhileACommandRan` and `TestARealPowerShellKeepsWhatWasTypedWhileACommandRan` hold it against the real shells.
    * Accepted with it: after a key that is not text, typed while a command ran on the main screen (an arrow to `git log`'s pager, which uses no alternate screen), the line is yours until your Enter or Ctrl+C. So it is at a prompt that leaves nothing on its row or ends in the last column, and after text typed after a line end while a command ran (lines typed into `cat` or a REPL), unless that ends with a line end too. Ctrl+D at the start of a line is no such key: it ends a command's input. Enter and other keys typed while a full-screen program has the screen are that program's: no line is sent to the shell by them. Keys other than text typed while a full-screen program has the screen (the Tab key included) are not counted, so one typed after the program read its last key and before it gave the screen back waits for the shell uncounted. Text typed there is read off the screen as any other; a paste into an editor with a Tab or a line end in it, left without a line end of yours (`ZZ` in vim), keeps the line yours until your Enter or Ctrl+C. The prompt and the shell's drawing of what waited arriving more than 150 milliseconds apart is read as none of it there: a `run` made in that time is typed onto it, and one made after is refused. Text the shell draws as something else (a printable key bound to a command, a line editor that starts each line in vi command mode, text other than ASCII in a shell whose locale is not UTF-8: zsh draws `<0095>`, bash 3.2 rings the bell, measured) is read as read by the command. After Ctrl+O, a Ctrl+C to the command it ran leaves the line yours until your Enter or Ctrl+C: zsh brings the next line back after it, bash 3.2 does not. So does a Ctrl+C to a command a line you sent while another ran started, when you typed after that line, and to the first of several pasted lines. A prompt whose end (its last two characters before its spaces) changes from one prompt to the next, or that left nothing on its row last time, keeps the line yours after text typed while a command ran, read or on the line, until your Enter or Ctrl+C, erased or not. Text the command read whose end is the prompt's end (`$ ` read, at a `$ ` prompt) reads as on the line. When the model typed while the command ran too, after you, the line is yours until your Enter or Ctrl+C. After what you typed while a command ran is judged, the line counts as yours as at any prompt: a later change on it (a notice the shell prints over the prompt) refuses until your Enter or Ctrl+C.
    * Open with it: a mark is taken as the end of whatever command is running. A `run` typed before the prompt that answers your Ctrl+C has arrived takes that prompt for its own end. So does your own line sent before that prompt, and so do the lines of a paste after the first, in a shell that runs each pasted line: the first line's mark ends them all. Seen in a test with the 10 seconds a `run` leaves you after a key shortened. With them, it takes a remote more than 10 seconds behind.
    * Open with it: with `stty intr undef` (and `susp` or `quit` undef for Ctrl+Z and Ctrl+\ in a remote shell), the key is no signal and drops nothing, and what you typed before it while a command ran is not followed: a `run` can be typed onto it. Following it was tried for two rounds (the text kept to be read off the screen), and each round found another way the reading went wrong (Backspace after the key, the model's typing after it) and a line refused that was empty.
    * Open with it: output drawn after what you typed while a command ran, that ends as the prompt does (`$` after the text at a `$ ` prompt), is read as the prompt, and a `run` is typed onto the text. The row is compared with the last prompt's last two characters before its spaces, so a progress line (`50%`) at zsh's ` %` prompt holds.
    * Open with it: what you type is judged empty by the screen, so text of yours whose echo has not arrived is not seen. The 10 seconds cover it, and so does recording no prompt while a Ctrl+C is unanswered, for 10 seconds at most. A second Ctrl+C whose prompt is more than 10 seconds late is not covered.
    * Accepted as limits in v0.182.0, with no code change, after a consultation with codex: the four "Open with it" cases above. Two need a remote more than 10 seconds behind: a `run` or a line of yours sent before the prompt that answers a Ctrl+C, and text of yours whose echo has not arrived after a second Ctrl+C whose prompt is that late. One needs `stty intr undef`. The fourth needs no lag: output drawn after what you typed while a command ran, ending as the prompt does, has a `run` typed onto the text at ordinary speed. No counting rule settles any of them. A mark carries no command identity (the `D` case of `track` in `internal/sshterm/terminal.go`). Two Ctrl+C can bring one prompt or none. The terminal cannot see which pasted lines a shell ran. Every widening of the screen rule so far opened a new misreading, and the reproductions above stay as they are.
    * The prompt itself is still taken early in three cases, listed in USAGE under "Where the prompt is": nothing drawn for more than 2 seconds, a prompt drawn in parts, and output from something else before the prompt.
    * Accepted: after a Ctrl+C the shell did not take (`stty intr undef`), the line counts as typed on until you send it. After two Ctrl+C the shell answered with one prompt, the next `run` waits out the 10 seconds. What you type after your Ctrl+C and erase before its prompt arrives keeps the line yours until your Enter, or until the prompt your next Ctrl+C brings. A key bound to send the line that is not Enter, Ctrl+M, Ctrl+J or Ctrl+O does the same. A shell that takes one Ctrl+C and reads the next as a character, with no line sent between (`stty` run from another session), is not followed: every order the tests go through has a shell that does one or the other.
    * Fixed with it in v0.179.3, and older than it: a `run` typed on the alternate screen a killed program left on, onto a line at a prompt that leaves nothing on its row (a line that wraps), onto a line with a line break in it whose last row reads as the prompt (a bracketed paste of text copied with a prompt in it), and onto text a smaller terminal cut off. Also older, and closed: the model could not clear its own text from a line you had typed on and erased.
    * Accepted, and older than v0.179.3: the prompt is recorded once and not again while the line counts as typed on. A prompt the shell draws differently after a new size (a right prompt in zsh, a prompt wider than the new width) no longer matches the record. A line you typed on and erased before the resize is then refused until your Enter or Ctrl+C. Found by review of v0.179.3.
    * The person's line is judged empty by comparing the cursor's row, and the rows under it, with the prompt as it was recorded. A screen that makes text of theirs look like that prompt, other than the shapes closed above, would be read as empty.

68. **Permission prompts: text a model wrote is drawn as it is given. Fixed in v0.180.9.**

    * **Fixed in v0.180.9.** The broker writes every question with control characters, bidirectional and zero-width marks and the other default-ignorable characters as escapes (`VisibleText` in `internal/events/visible.go`), so every tool is covered, a later one included. Both clients read the fields a question draws through the same rule (the TUI through `VisibleText`, the Web UI through `visibleText` in `format.js`), so a log written before v0.180.9 is drawn clean, and so are the directory, workspace and rule, which the log keeps as they were. `Schedule`, `Debate` and `memory_save` show the whole text up to 8,000 characters and then say how many they left out; `Subject` is unchanged. The Web UI keeps line breaks and wraps. The TUI writes a question with a line break, or wider than 80 columns, into the transcript, wraps its permission line to the terminal, and takes the rows the line needs from the transcript and the prompt box so its keys, drawn last, stay on any terminal of nine rows or more. `memory_save` also shows the index line the note is listed under. `Orchestrate` still summarizes its plan, and `browser` does not show the text a `type` call types.

    * Four tools build their own permission text from decoded model input: `Schedule`, `Debate`, `Browser` and `Orchestrate` (`Describe` in `internal/agent`). Every other tool shows the call's JSON text, in which valid JSON escapes a control character. Only `Schedule` was probed.
    * `Schedule` and `Debate` draw the model's text up to its first line break and then ` …` (`promptSummary`). A prompt of two paragraphs is confirmed as its first. The second is booked, runs unattended under the conversation's permission switches, and is shown only after booking, in the booking's details. A model steered by text it read can book a prompt of that shape.
    * Nothing cleans the text. A carriage return, the ANSI conceal sequence (`ESC [ 8 m`) and a right-to-left override (U+202E) in a `Schedule` prompt reach the description unchanged, and each reached the drawn modal in the TUI (`modalStyle.Render` in `internal/tui/view.go`, with no filter between). `Browser` draws the URL it was given the same way. `Orchestrate` quotes the first line of its goal with `%q`, which escapes them.
    * The Web UI sets the text with `textContent` in a paragraph with no wrapping rule: a line break collapses and a long unbroken run is not wrapped. The TUI puts it in its footer with no width or scroll rule of its own.
    * Found by review of how a scheduled prompt is shown, and reproduced with a probe of `Describe` and of the TUI modal. It predates the author mark on scheduled prompts and is not part of it. `Subject`, the text permission rules match against, shares `promptSummary` and must not change with the confirmation.
    * `/permission-skip-tools` removes the `Schedule` confirmation altogether. This item is about the case where it is asked.
    * A fix, where the request is drawn so that a tool added later is covered: draw control and bidirectional characters as visible escapes, keep line breaks, show a bounded preview with the exact count of what is left out, give a way to read the whole text before answering, and wrap and scroll in both clients. USAGE says what the confirmation shows until then.
69. **SSH terminals and browser tabs: a restart closed them all, and nothing brought them back. Done in v0.185.0.**

    * Asked for by the user: keep what a restart needs at the end, and restore the SSH connections and their working directories at the start, behind a setting that is on by default; then "the browser too". The settings are `ssh_restore` and `browser_restore`, toggled from the settings window, `/ssh restore` and `/browser restore`.
    * Browser tabs open again when a window shows the conversation's browser panel, not at startup: the browser is only used from a window. Each tab's address comes from the browser's own target events (`Target.targetInfoChanged`), so keeping them asks the browser nothing.
    * The working directory was not tracked. The integration line now has bash and zsh report `$PWD` in a W mark before the D mark, whenever it changed, as hex: the emulator ends an OSC at byte 0x9C, which is in the UTF-8 of many Hangul syllables. A restored terminal goes back with `builtin cd --` at the end of its integration line, typed as ASCII only (`$'\xHH'` per byte for any other name). `TestRealShellsReportAndRestoreTheDirectory` holds both through bash 3.2 and zsh behind a real sshd.
    * Kept on disk while the daemon runs, not written at the end: a quit from the Dock, a terminal tab closed under the TUI and a crash run no cleanup. One file per conversation and kind in `~/.localcode/restore`, naming the process that wrote it, so a start takes only what no running daemon holds (`internal/daemon/restore.go`).
    * Design consulted with codex before it was built. Its points taken: a model's connection is restored as the model's, held to the subject approved for it, and refused when no approval is on record; a W mark is not a capture boundary; only ASCII is typed; `builtin cd` passes over a person's `cd` function; an update hands the connections over once the old daemon's drain is over.
    * Reviewed by agy and muse before release. muse found nothing. agy reproduced five defects in the first design, each fixed and kept as a test in `internal/daemon/restore_review_test.go`: a file being taken could be taken again by a second start, because a rename keeps the file's time and a claim was judged abandoned by age (a claim is now named for its taker's process); one file per conversation let a daemon write over another's, and a successor that used a conversation during the drain lost its predecessor's terminals (each daemon now writes its own file); a successor stopped watching while its predecessor had nothing on disk yet (it now watches until the predecessor marks its release); restored tabs queued while others opened were stranded, and a list replaced by turning restore off and on had its new tab dropped (each tab is now read off the live list, with a generation check); a stop could lose a file a watch had just taken (a take now runs under the keeper's lock).
    * Two more rounds before release. agy's second reproduced a release mark from before an exec that ended the next successor's watch early, a stop while the daemon started that took files and wrote none back, and waiting tabs dropped without moving the generation; its third, a start that set keeping from a value read before its lock, tabs opened in a daemon already stopping, and one generation shared by every conversation. Each is fixed and kept as a test (`restore_review2_test.go`, `restore_review3_test.go`). The keeper's rules after them: a start takes, turns on and writes under one hold of its lock, reading the setting there, and does nothing once released; a release writes, marks and stops, and nothing is taken or opened after it; each daemon writes only its own files; a claim is its taker's until that process is gone.
    * Accepted limits. A crash followed by another process taking the same pid leaves that conversation's file held until that process ends. During an update's drain, the new version's panels do not show the old version's connections and tabs. A terminal or tab opened in the old version in the moment before the new one serves can be missed until the next start. A page loads again from its address: form input and scroll position are not kept.
70. **Config messages: a value expanded from `{env:NAME}` is quoted. Open.**

    * A message about a setting names the value it refuses, as it did before v0.199.0: `default_profile "X" not found in profiles`, `autoupdate is "X"`, a permission rule, opencode's `share`. When X came from `{env:NAME}`, the message shows what the variable holds. No message quotes an `api_key` or a header value, and from v0.199.0 none quotes an MCP server's `url`, whose query is where a token goes.
    * Found by review of v0.199.0, which adds the line and column to these messages and changes none of the values they quote. Decided with a second model before release: keep USAGE accurate about it, fix the `url` message, and record redaction here.
    * A fix: record which bytes of each expanded string came from a variable, carry that through decoding, the opencode reader and validation, and have every message that quotes a value write `{env:NAME}` for those bytes. About 40 messages quote a value.

71. **Web UI in WKWebView: elements faint by opacity outside the transcript, and what still grows with a transcript left open. Open.**

    * v0.204.3 draws the transcript's repeated faint parts by colour. In WKWebView, which draws the macOS app, an element with opacity below 1 forms a stacking context, and on a page that also has code blocks scrolling sideways, every frame and every scroll walks all of them.
    * Still faint by opacity: the SSH panel's faint text (`.ssh-faint`, one span a faint run; 5,000 lines of scrollback, every line faint, added 3.5 ms a keystroke while the panel is open; a hidden or collapsed panel is `display: none` and costs nothing), an idle conversation's light in the sidebar (`.session-led.idle`) and an archived conversation's row (`.session-item.archived`; 300 idle and 100 archived added 0.6 ms). Faint text in a terminal takes its colour from a palette class (`.f0` to `.f15`, after `.ssh-faint` in the sheet) or an inline colour, so drawing it by colour needs the colour in a custom property. Opacity also fades a faint run's background, and colour would not: a visible change. Reverse video and conceal need their own order.
    * Still growing with a transcript left open, measured in WKWebView at 80,000 elements against 8,000: a change of the transcript's width 57 ms against 12, a tool call appended 11 against 8 ms, memory about 370 MB against 95. A bound that drops the oldest turns was reviewed three rounds and left out of v0.204.3 (branch `wip/transcript-bound`): it removes nodes from a live page, and its reviews kept finding defects in that.
    * A position other than static, and z-index on a positioned, flex or grid item, give an element a layer too, and the stylesheet guard (test/webui/transcript_layers.test.js) does not police them: they are too common in the stylesheet to list. `position: relative` on every tool call's state at 80,000 elements made the frame after a keystroke 9.3 ms against 3.4.
    * Found by review of v0.204.3. Decided with a second model before release: these go in a following release with their own review.

72. **SSH terminal: concealed text with a colour is drawn. Open.**

    * `.ssh-conceal { color: transparent; }` comes before the palette classes `.f0` to `.f15` in the stylesheet, with the same specificity, and an inline colour beats any class. Chrome computes a run with `f3 ssh-conceal` as `rgb(229, 192, 123)` and a run with an inline red as `rgb(255, 0, 0)`. A run with no colour of its own and no reverse video is concealed.
    * Found by review of v0.204.3, outside its change.

## UI ideas

### Web UI

| Idea | Status and scope |
|---|---|
| Markdown rendering | Done in v0.27.0. The dependency-free renderer supports headings, emphasis, code, lists, blockquotes, links, and rules in the Web UI and GUI. Code blocks are highlighted in the Web UI since v0.122.0. The terminal does not highlight code, by decision: it would need a dependency. Corrected in v0.183.0: the terminal tints code too, since v0.122.0, without a dependency. |
| Collapsible tool-call cards | Done. `internal/daemon/static/js/transcript.js` expands tool input and output. The row said "Open" until the v0.120.0 sweep read the code. |
| Diff viewer | Partial in v0.122.0. Both clients draw a collapsed minus/plus diff for `edit`, and a created file's lines for `write_file`. Remaining: the before half of a `write_file` that replaced a file, which needs the old text on the wire. Done in v0.184.0: `write_file` records a replaced file's old text beside its result (`before` in the `tool.end` event, text of at most 64 KiB, never sent to the model), and both clients diff the two files line by line, with runs of unchanged lines counted. |
| Persistent permission approval | Done in v0.20.0. Options: allow once, allow for session, and always allow. The last option writes a matching config rule. |
| Usage visualization | Partial. Per-model token bars done in v0.122.0: the Web UI's usage window draws one segmented bar per model, one segment per token kind, from `GET /api/usage` since v0.146.0. Remaining: a graphical context-use indicator; the status line shows a percentage. Done in v0.184.0: a bar beside the percentage, as the TUI has had since v0.122.0. |
| Session completion indication | Done in v0.40.0. The session light identifies running work and unread completed replies. Cross-client activity sources were aligned in v0.42.0. Running indicators became amber in v0.52.0 across the session list, prompt status, and task panel. Green indicates an available session. |
| Session search and filter | Done in v0.122.0. The Web UI filters the session list by title and full workspace path. Manual card ordering shipped in v0.43.0. |
| Scroll control | Done in TUI v0.31.0 and Web UI v0.51.0. Output follows only when the view was already at the bottom before an update. Web UI and background-task windows provide a jump-to-bottom control. |
| Workspace is process-wide | Done in v0.39.0. Relative paths resolve per session. `os.Chdir` was removed. File tools use the session directory and bash uses `cmd.Dir`. Only the session's own running turn blocks its workspace switch. |
| Per-session workspace | Added in v0.28.0; underlying isolation completed in v0.39.0. Switching one client's session no longer changes another client's workspace. |
| Dark/light theme and mobile layout | **Declined.** v0.52.0 introduced role-based color properties with a test for undefined properties, so a light theme is a second value set away — and the decision is not to add one, nor a mobile layout, nor `/themes`. |
| MCP server status | Partial. `/status` reports each server's connection state and its last error (v0.116.0), and `/mcps` turns one off for one conversation (v0.119.0). Since v0.122.0 the Web UI panel has a "reconnect all" button, which sends `/reset-mcp` and resets every server machine-wide. Remaining: a per-server retry. Done in v0.184.0: `/reset-mcp <server>` reconnects one server with the configuration it is running and replaces its tools, and a degraded or disconnected row in the Web UI panel has a retry button that sends it. |

### TUI

| Idea | Status and scope |
|---|---|
| Markdown and code rendering | Markdown done in v0.122.0, in `internal/tui/markdown.go` with no markdown dependency. Code is not highlighted in the terminal, by decision: it would need a dependency. Corrected in v0.183.0: the terminal has tinted code since v0.122.0, with a word-list highlighter and no dependency. Since v0.183.0 the reply is parsed with goldmark (CommonMark and GFM, one module with no dependencies of its own) and drawn from the syntax tree. Tables are drawn as boxes. The regular-expression pass's broken lines (a link after bold text), dropped blank lines, and missing escapes, strikethrough and hard breaks are gone. |
| In-program session picker | Done in v0.59.0. `/session` selects a conversation without restart. `/model` provides agent selection. Since v0.122.0, Ctrl+D deletes a session from the in-program picker, after a second press to confirm. |
| Tool progress | Done in v0.25.0; extended in v0.32.11 and v0.122.0. Displays the running tool, queue depth, and background-task count. Transcript tool-call entries persist. Elapsed time on the running tool since v0.122.0. |
| Context indicator | Done in v0.119.0. The terminal was ignoring usage events entirely; it warns at 70% of the window and again at 90%, matching the Web UI. The 85% in the original proposal was not adopted, because the two clients agreeing matters more. A bar beside the percentage since v0.122.0. Note that auto-compaction fires at 50% by default, before either warning. |
| History search | Open. Search earlier output with the `/` key. Done in v0.184.0 on **Ctrl+F**, the Web UI's find key, not `/`, which starts every slash command. Backwards from the newest match, every match marked. |

### Both clients

| Idea | Status and scope |
|---|---|
| Daemon-provided help | Partial in v0.60.0; done in v0.119.0. `GET /api/slash-commands` supplies command names and descriptions for completion. Release-verification tests required both help strings to include every `SlashCommands()` entry. Initial tests found one missing TUI command and eight missing Web UI commands. Since v0.119.0 each command also carries its usage, and both clients render `/help` from that list. Each client still writes help for the commands it answers itself. A guard test fails if a client copy of the daemon's list comes back. |
| English program output | Done in v0.13.0. Documentation followed in v0.19.0. |
