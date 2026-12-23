# Usage

localcode is a coding agent that runs on your machine. One daemon keeps the conversations and runs the tools; the TUI, the Web UI and the desktop window are views of it, and `localcode run` answers one prompt for a script. This manual covers every command, key, setting and panel.

![The localcode Web UI: sessions and groups on the left, a conversation with tool calls, a table and code in the middle, scheduled tasks on the right, the status bar along the bottom](img/usage-main-window.png)

## Start here

| Goal | Command or action | See |
|---|---|---|
| Start a daemon and the TUI | `localcode` in the project directory | [First session](#first-session) |
| Use the Web UI | Run `localcode`, open `http://127.0.0.1:4096` | [Part 6](#part-6-web-ui) |
| Open the desktop window | `LocalCode.app` on macOS (`open -a LocalCode`), `localcode-gui` from the Windows MSI | [Desktop window](#desktop-window-experimental) |
| Answer one prompt and exit | `localcode run "<prompt>"` | [localcode run](#one-prompt-no-window-localcode-run) |
| Run a daemon on a server | `localcode --headless --listen 127.0.0.1:4096` | [Remote daemon](#remote-daemon-over-an-ssh-tunnel) |
| Attach a TUI to a daemon | `localcode --server <url>` | [Run modes](#run-modes) |
| Add a model | `localcode login anthropic`, or `providers` and `profiles` in config.json | [Config file](#config-file-configjson) |
| Add an MCP server | `localcode mcp add <name> -- <command>` | [localcode mcp](#managing-mcp-servers-with-localcode-mcp) |
| Stop asking for a tool | **Always allow** on its prompt, or a `permission` rule | [Permission rules](#fine-grained-permission-rules) |
| Find a command | `/help`, or the table in Part 4 | [Part 4](#part-4-commands-and-screen-controls) |

## Contents

| Part | Sections |
|---|---|
| [Quick reference](#quick-reference) | [Keys you will use every day](#keys-you-will-use-every-day), [Commands you will use every day](#commands-you-will-use-every-day), [Useful features you may not know](#useful-features-you-may-not-know) |
| [Part 1. Getting started](#part-1-getting-started) | [Terms](#terms), [First session](#first-session), [Run modes](#run-modes), [One prompt, no window: localcode run](#one-prompt-no-window-localcode-run), [Desktop window (experimental)](#desktop-window-experimental), [Serving other devices from the window](#serving-other-devices-from-the-window), [Remote daemon over an SSH tunnel](#remote-daemon-over-an-ssh-tunnel) |
| [Part 2. Configuration](#part-2-configuration) | [Config file (config.json)](#config-file-configjson), [Managing MCP servers with localcode mcp](#managing-mcp-servers-with-localcode-mcp), [Fine grained permission rules](#fine-grained-permission-rules), [Answering a permission prompt: once, this session, or always](#answering-a-permission-prompt-once-this-session-or-always), [Viewing and changing permission settings without waiting for a prompt](#viewing-and-changing-permission-settings-without-waiting-for-a-prompt), [Switching the workspace directory](#switching-the-workspace-directory), [Hooks](#hooks), [Authenticating with localcode login](#authenticating-with-localcode-login), [Checking a JWT key: localcode check-jwt-key](#checking-a-jwt-key-localcode-check-jwt-key) |
| [Part 3. Project context](#part-3-project-context) | [Skills](#skills), [Where skills, commands and global rules are read from](#where-skills-commands-and-global-rules-are-read-from), [AGENTS.md project rules](#agentsmd-project-rules), [Additional instruction files](#additional-instruction-files), [Per-model formatting notes](#per-model-formatting-notes), [Auto memory](#auto-memory) |
| [Part 4. Commands and screen controls](#part-4-commands-and-screen-controls) | [Command reference](#command-reference), [Screen controls](#screen-controls), [What stop reaches](#what-stop-reaches), [Running a skill](#running-a-skill), [/init](#init), [Custom commands](#custom-commands), [Shell escape](#shell-escape), [/tasks](#tasks), [/memory](#memory), [/config](#config), [/compact](#compact), [/clear](#clear), [/rewind](#rewind), [/redo](#redo), [/review](#review), [/model-invocable](#model-invocable), [/usage totals](#usage-totals), [/export](#export), [/mcps](#mcps), [/context](#context), [/llm-doctor](#llm-doctor), [The switches](#the-switches), [Status, workspace and reload commands](#status-workspace-and-reload-commands), [Other local commands](#other-local-commands), [What the transcript shows](#what-the-transcript-shows), [Replies in the terminal](#replies-in-the-terminal), [Sampling: temperature, top_p, top_k](#sampling-temperature-top_p-top_k), [Where localcode may connect](#where-localcode-may-connect), [What a session log holds, and who can read it](#what-a-session-log-holds-and-who-can-read-it) |
| [Part 5. Sessions](#part-5-sessions) | [Switching sessions](#switching-sessions), [Archiving a conversation](#archiving-a-conversation), [Referring to another conversation with #<name>](#referring-to-another-conversation-with-name), [Renaming and deleting sessions](#renaming-and-deleting-sessions), [Context window management](#context-window-management), [Session logs](#session-logs), [Daemon restart and session recovery](#daemon-restart-and-session-recovery) |
| [Part 6. Web UI](#part-6-web-ui) | [Screen map](#screen-map), [Keys in the Web UI](#keys-in-the-web-ui), [Resizing and hiding the side panels](#resizing-and-hiding-the-side-panels), [Left panel: sessions](#left-panel-sessions), [Right panel](#right-panel), [Drag and drop file attach](#drag-and-drop-file-attach), [Pasting an image](#pasting-an-image), [Status bar under the prompt](#status-bar-under-the-prompt), [Settings](#settings), [Switching agents with Tab](#switching-agents-with-tab), [Finding a word in the conversation](#finding-a-word-in-the-conversation), [Translate](#translate), [Model output renders as markdown](#model-output-renders-as-markdown), [Watching a long turn](#watching-a-long-turn), [Redirecting a turn while it runs](#redirecting-a-turn-while-it-runs), [Zoom and what a reload keeps](#zoom-and-what-a-reload-keeps) |
| [Part 7. Agents and models](#part-7-agents-and-models) | [Choosing a mode](#choosing-a-mode), [Available tools](#available-tools), [Combining agents](#combining-agents), [Default agent](#default-agent), [Subagent delegation depth](#subagent-delegation-depth), [Orchestration](#orchestration), [Smart Agent](#smart-agent), [Plan mode](#plan-mode), [Auto delegation](#auto-delegation), [Debate](#debate), [Effort](#effort), [Switching models](#switching-models) |
| [Part 8. Browser, terminals and remote desktop](#part-8-browser-terminals-and-remote-desktop) | [The four panels compared](#the-four-panels-compared), [Browser](#browser), [SSH](#ssh), [PowerShell](#powershell), [Remote desktop](#remote-desktop), [Apps on this computer](#apps-on-this-computer), [Leaving the project](#leaving-the-project), [Python on Windows](#python-on-windows) |
| [Part 9. Scheduled and background work](#part-9-scheduled-and-background-work) | [Scheduled tasks](#scheduled-tasks), [Repeating tasks](#repeating-tasks), [Background tasks](#background-tasks) |
| [Part 10. Updates and diagnostics](#part-10-updates-and-diagnostics) | [Debug log](#debug-log), [Checking for updates](#checking-for-updates) |
| [Known limitations](#known-limitations) |  |
| [Files and environment](#files-and-environment) | [Files localcode keeps](#files-localcode-keeps), [Environment variables](#environment-variables) |
| [Changes from earlier versions](#changes-from-earlier-versions) |  |

## Quick reference

### Keys you will use every day

| To | TUI | Web UI and desktop window |
|---|---|---|
| Send | **Enter** | **Enter** |
| New line | **Ctrl+J** | **Shift+Enter** |
| Stop the turn | **Esc** | **Esc**, or the stop button |
| Let a waiting sub-agent run on | **Ctrl+B** | **let go** |
| Next agent (previous) | **Tab** | **Tab** (**Shift+Tab**) |
| Find in the conversation | **Ctrl+F** | **Ctrl+F** or **Cmd+F** |
| Pick an earlier prompt | **Ctrl+R** on an empty prompt | |
| Jump between your own prompts | | **Alt+Up**, **Alt+Down** |
| Step the reasoning effort | **Ctrl+E** | the **effort** button |
| Open folded reasoning | **Ctrl+O** | click the block's header |
| Complete a command or `#name` | **Right arrow** | **Right arrow** |
| Answer a permission prompt | `y` `s` `a` `n` `d` (upper case: every identical request waiting) | the dialog's buttons |
| Zoom | the terminal's own | **Ctrl** or **Cmd** with **+**, **-**, **0**, or with the wheel |

All keys: [Screen controls](#screen-controls).

### Commands you will use every day

| Command | Does |
|---|---|
| `/help` | Lists commands, skills and custom commands |
| `/model [<profile>]` | Changes the model for this conversation and keeps the agent |
| `/effort [off\|low\|medium\|high\|xhigh\|default]` | How hard the model thinks |
| `/compact [instructions]` | Summarizes the conversation now to free context |
| `/context` | What the next request is made of |
| `/rewind`, `/redo` | Undo the last turn and its file changes; put it back |
| `/review [staged\|head\|<revision>\|<path>]` | Reads a change and says what is wrong with it |
| `/schedule <when> <what to do>` | Books a prompt for later or on repeat |
| `/usage [all\|today\|week\|month]` | Tokens spent per model |
| `/workspace [<path>]` | Shows or moves the conversation's directory |
| `/init [focus]` | Writes or improves `AGENTS.md` |
| `!<command>` | Runs a shell command and puts its output in the conversation, with no model call |
| `#<name>` | Points the model at another conversation |

Every command, with arguments and where it works: [Part 4](#part-4-commands-and-screen-controls).

### Useful features you may not know

| Feature | How | See |
|---|---|---|
| Change model, keep the agent | `/model <profile>`: the agent's prompt, tools and permissions stay | [Switching models](#switching-models) |
| Undo a turn, files included | `/rewind`. Your prompt comes back to the box. `/redo` undoes the rewind. | [/rewind](#rewind) |
| Try another direction safely | **fork** on a session card copies the conversation and switches to the copy | [Left panel: sessions](#left-panel-sessions) |
| Hand the model another conversation | `#S2` or `#"title"` in a prompt; **Right arrow** completes the name | [Referring to another conversation](#referring-to-another-conversation-with-name) |
| Run a shell command without the model | `!go test ./...`; `!!text` sends text starting with `!` | [Shell escape](#shell-escape) |
| Talk to the model mid-turn | Type and send while it works; the message arrives at the next tool boundary | [Redirecting a turn](#redirecting-a-turn-while-it-runs) |
| Let a slow sub-agent finish later | **Ctrl+B** or **let go**; read it with `/tasks <id>` | [Background tasks](#background-tasks) |
| One answer for a fan-out | Upper-case `Y` `N` `S` `A` `D` in the TUI, or the "same answer" box in the dialog | [Answering a permission prompt](#answering-a-permission-prompt-once-this-session-or-always) |
| Review before a commit | `localcode run "/review staged"` in a git hook | [localcode run](#one-prompt-no-window-localcode-run) |
| Work on a schedule | `/schedule every day at 9am run the tests and report failures` | [Scheduled tasks](#scheduled-tasks) |
| A second opinion, round after round | **debate**: another agent reviews this one's work | [Debate](#debate) |
| Find where a path last came up | **Ctrl+F** searches newest first and opens folded tool results | [Finding a word](#finding-a-word-in-the-conversation) |
| Translate any selection | Right-click, **Translate to** *language* | [Translate](#translate) |
| Work beside the model | **Hold** in the SSH, PowerShell and remote desktop panels keeps the model out while you type | [Part 8](#part-8-browser-terminals-and-remote-desktop) |
| Quiet one MCP server | `/mcps off <server>` in one conversation; `/reset-mcp <server>` reconnects it | [/mcps](#mcps) |
| Cap a local GPU | `max_concurrent_tasks` on its provider: background tasks queue there, not everywhere | [Provider fields](#provider-fields) |
| Find a project's sessions | The session filter matches the full workspace path, not only titles | [Left panel: sessions](#left-panel-sessions) |
| Keep a one-shot conversation | `localcode run --session ...`, then continue it in the TUI or Web UI | [localcode run](#one-prompt-no-window-localcode-run) |
| Run a skill file once | `/skill ./path/SKILL.md` without installing it | [Running a skill](#running-a-skill) |
| Rerun a stopped plan | `/workflow resume`: finished agent turns are reused | [Saved workflows](#saved-workflows) |
| Let the model work in an app | Settings: **Apps on this computer**, then **+ connect app** or `/connect-app`; File Explorer, a browser or a chat app (Windows) | [Apps on this computer](#apps-on-this-computer) |

## Part 1. Getting started

One daemon holds the conversations and runs the tools. The TUI, the Web UI and the desktop window are views of it; `localcode run` answers one prompt without a window.

```mermaid
flowchart LR
  TUI["TUI<br/>(terminal)"] -->|HTTP and events| D
  WEB["Web UI<br/>(browser tab)"] -->|HTTP and events| D
  D[("Daemon<br/>127.0.0.1:4096<br/>sessions, tools, scheduler")]
  GUI["Desktop window"] -->|private loopback port| GD[("Its own daemon")]
  RUN["localcode run"] -.->|in process, or --session<br/>through a running daemon| D
  D --> P["Model providers"]
  D --> T["Tools: files, shell, MCP,<br/>browser, SSH, PowerShell, RDP"]
```

### Terms

| Term | Meaning |
|---|---|
| Daemon | The process that keeps sessions, runs turns and tools, and serves the Web UI and the HTTP API. `localcode` starts one; `--headless` runs one alone. |
| Session, conversation | One conversation with its transcript, agent, workspace and settings. Kept in `~/.localcode/sessions/` until deleted. |
| Workspace | The directory a conversation works in. File tools resolve relative paths against it, and leaving it asks first. |
| Provider | A connection to a model service: `anthropic`, `bedrock` or `openai-compat`. Set under `providers`. |
| Profile | One model on one provider, with its limits such as `max_tokens` and `context_window`. Set under `profiles`. |
| `default_profile` | The profile a conversation uses when its agent names none. |
| Agent | A role: a prompt, a tool list and a profile. Set under `agents`. `general-purpose` is the default agent. It has every tool and needs no entry. |
| Smart Agent | An optional way of working for the session's own model: a work order, plan tools and fallback profiles. Off by default. It delegates nothing. See [Smart Agent](#smart-agent). |
| Orchestrate | Optional delegation to other agents, including six built-in specialist sub-agents. Off by default. See [Orchestration](#orchestration). |
| Skill | A `SKILL.md` file. The model sees its name and description, and loads the body on demand. See [Skills](#skills). |

### First session

Install, give localcode one model, run `localcode` in the project directory.

| Step | Do | Detail |
|---|---|---|
| 1. Install | Follow [INSTALL.md](INSTALL.md) | macOS, Linux and Windows packages; the Windows MSI also installs the desktop window |
| 2. A model | `localcode login anthropic`, or a provider in `~/.localcode/config.json` | `login anthropic` stores the key and prints a complete starter config.json with `default_profile`. See [Config file](#config-file-configjson) and [Attaching a local LLM](#attaching-a-local-llm). |
| 3. Start | `localcode` in the project directory | The TUI opens in the terminal. The terminal prints each startup step while the prompt is not there yet: configuration, model providers, sessions, skills and commands, conversation history, each MCP server by name. |
| 4. Web UI (optional) | Open `http://127.0.0.1:4096` | Same sessions as the TUI, at the same time. When the port is taken, the startup output names the address used instead. |

| Action | TUI | Web UI and desktop window |
|---|---|---|
| Send a message | **Enter** | **Enter** |
| New line in the prompt | **Ctrl+J** | **Shift+Enter** |
| Answer a permission prompt | `y` once, `s` this session, `a` always (when offered), `n` deny, `d` this directory (boundary prompts). Empty prompt box only. | The buttons in the dialog |
| Stop the running turn | **Esc** | **Esc** or the stop button |
| Let a waiting sub-agent run on | **Ctrl+B** | **let go** |
| List commands | `/help` | `/help` |
| Quit | **Ctrl+C** on an empty prompt, or `exit`, `quit`, `:q`, `/exit`, `/quit`, `/q` | Close the tab or window |

More keys: [Screen controls](#screen-controls). Every command: [Part 4](#part-4-commands-and-screen-controls).

<details>
<summary>Details: the banner and the version</summary>

* The terminal banner and the window's splash name no version. Where a process cannot replace itself, it hands over to a newer staged copy a moment later, so the binary's own number can be the wrong one.
* `/version` asks the daemon, which is the process serving the session. `localcode version` answers for the binary.
* `--headless` prints no banner and no startup steps: it runs unattended into a log.

</details>

### Run modes

```bash
localcode                                   # daemon + TUI
localcode --headless --listen 0.0.0.0:4096  # daemon only, for a server
localcode --server http://host:4096         # TUI only, attached to a daemon
localcode-gui                               # desktop window (gui build)
```

| Flag | Default | Effect |
|---|---|---|
| `--config <path>` | none | Use only this file, and the files its `include` lists. Without it, `~/.localcode/config.json` and `./.localcode/config.json` are merged, the project file winning. |
| `--agent <name>` | `default_agent`, else `general-purpose` | The agent a new session starts on. Resolved through `agents`. With `--server`, passed to that daemon as is and `default_agent` is not read. `--headless` and `--gui` ignore it. |
| `--listen <host:port>` | `127.0.0.1:4096` | Address the daemon binds, and where the Web UI is served. See [When the port is already taken](#when-the-port-is-already-taken). With `--gui`, the address the window serves on, in place of its own loopback port, and it wins over `window_listen`. |
| `--server <url>` | none | Start no daemon. Attach the TUI to a running daemon, which may be remote. |
| `--headless` | `false` | Daemon only: HTTP API and Web UI, no TUI. |
| `--gui` | on in a `-tags gui` build named `localcode-gui` or `localcode-gui.exe`, off otherwise | Open the desktop window instead of the TUI. `--gui=false` forces the TUI in a build that has the window. The macOS `LocalCode.app` passes `--gui`; the same program run as `localcode` is the TUI. |
| `-version`, `--version` | `false` | Print the binary's version and exit. Same as `localcode version`. |

* **Which mode wins:** `--headless`, then `--gui`, then `--server`. In `localcode-gui` `--gui` is on by default, so `localcode-gui --server <url>` opens the window and ignores `--server`. Add `--gui=false` to attach a TUI.
* **Subcommands:** `run`, `login`, `check-jwt-key`, `mcp`, `version`. A word that is neither a flag nor a subcommand is refused with the list of subcommands.

#### When the port is already taken

`localcode` needs the `--listen` address for its daemon.

| What holds the address | What happens |
|---|---|
| A localcode daemon in the same directory | The TUI attaches to it and uses its sessions. |
| A localcode daemon in another directory, default address | A new daemon starts on a free port. Both workspaces are reported. |
| A localcode daemon in another directory, explicit `--listen` | Error naming both directories. Run from that directory or choose another address. |
| Another program, default address | A free port is bound and the Web UI address reported. |
| Another program, explicit `--listen` | Error. Stop that program or choose another address. |

<details>
<summary>Details: how the TUI recognises its own daemon</summary>

* Workspaces are compared as resolved physical paths. A symlink and its target are the same directory, `/tmp` and `/private/tmp` on macOS included.
* Before attaching, the TUI checks `GET /api/version` and `GET /api/workspace`. A server that is not localcode counts as another program. A localcode server that does not report its workspace counts as a different workspace.
* The desktop window uses a port of its own and never meets this conflict, unless `window_listen` or `--listen` sets its address. An address that is taken keeps it on an error screen.

</details>

### One prompt, no window: `localcode run`

Answers one prompt and exits. For scripts, pipes, git hooks and benchmarks.

```bash
localcode run "what does this repo do?"
echo "summarise the last commit" | localcode run
localcode run --format json --bare --model qwen3:32b "fix the failing test"
localcode run "/review staged"          # a slash command, skill or custom command works too
```

| Flag | Default | Effect |
|---|---|---|
| `--format` | `text` | `text` streams the answer. `json` prints one object at the end. `stream-json` prints one event per line: the same events every client reads. |
| `--agent <name>` | `general-purpose` | Which agent answers. `default_agent` is not read. In process, any name other than `general-purpose` must be declared under `agents`. A `--session` turn on a running daemon takes any name, and one that is no agent runs on `default_profile` with no prompt or tool list of its own. |
| `--profile <name>` | the agent's own | Which model profile to use |
| `--model <id>` | the profile's own | Override the model id inside that profile |
| `--bare` | `false` | Base system prompt, workspace and tools only (see below) |
| `--skip-permissions` | `false` | Run tools without asking. Same as `/permission-skip-all` for the run. |
| `--timeout <duration>` | none | Give up after this long, e.g. `90s` |
| `--config <path>` | none | Same as the top-level flag |
| `--session` | `false` | Keep the conversation so the TUI or Web UI can continue it. Prints its id on stderr. |
| `--server <url>` | none | Daemon to run a kept conversation through. Only with `--session`. |
| `--listen <host:port>` | `127.0.0.1:4096` | Where to look for a running daemon, for `--session` |

| Input and output | Behaviour |
|---|---|
| Prompt | An argument, or stdin when there is none or it is `-`. Use stdin for prompts with newlines or quotes. |
| `json` object | `session_id`, `result`, `duration_ms`, `tools` (each `name`, `input`, `is_error`), `usage`, `error` |
| `usage` | The whole run: `input_tokens`, `output_tokens`, `cache_read_tokens`, `cache_write_tokens`, `cache_read_or_write_tokens`, `calls`, summed over every model call, sub-agents and automatic compaction included |
| Exit status | `0` on success. `1` on a failed turn, `gave up after <d>` (the turn itself outran `--timeout`), `fell behind the event stream`, a bad `--format`, `--server` without `--session`, or no prompt. Errors go to stderr as `error: ...`. |
| `error` field | Also filled by an error the turn recovered from, while the exit status is `0`. Scripts test the exit status. |
| Background tasks | The process waits for them before it exits and says so on stderr. `--timeout` ends that wait too, and the run then reports the turn's own result: `0` when the turn succeeded. |

**Default execution:** in process, no bound port, the conversation in memory and gone at exit, nothing under `~/.localcode/sessions`, no session-list entry.

| Feature | In a run |
|---|---|
| `--bare` | Leaves out `AGENTS.md`, `CLAUDE.md`, skills, memory and the memory tools, custom commands and hooks. Creates no memory directory. For controlled comparisons. |
| Permission request | Refused at once: nobody is there to answer. `--skip-permissions`, or an `allow` rule, authorizes the tool. |
| Slash commands | Daemon commands, custom commands and skills run. `/schedule` answers that this build has no scheduler. `/rewind`, `/redo` and `/debate` are refused. A switch command applies to this run only. `/help` is a client command and is not answered. |
| Smart Agent | Work-order prompt, `update_plan`, fallback, cache markers and credential-path checks, when `smart_agent` is on. No turn log, no `ask_user`. |
| Orchestration | The six specialists plus `Task`, `TaskBackground` and `TaskCollect`, when `orchestrate` is on. Each delegated session applies its own tool permissions. The `Orchestrate` tool is offered only with `--skip-permissions` or `"permission": { "Orchestrate": "allow" }`, because every plan asks first. |

| Not available in a run | Why |
|---|---|
| `Schedule` | The process exits before the time comes |
| `session_read` | No other conversation is there |
| Debate | Needs an interactive conversation |
| `ask_user` | Nobody is there to answer |
| `browser`, `ssh`, `powershell`, `rdp` | Never registered in a run |
| MCP tools | A run does not start MCP servers, with or without `--bare`. A `--session` turn routed to a running daemon uses the daemon's. |

**Keeping the conversation with `--session`:**

| Daemon state | Where the turn runs | When the conversation appears |
|---|---|---|
| A daemon is listening | On the daemon | At once, in the TUI and Web UI |
| Nothing is listening | Here, written to disk | When a daemon next starts (it reads the session directory at startup only) |

* `--bare`, `--profile`, `--model` and `--skip-permissions` apply to this process. Any of them with `--session` keeps the turn local even when a daemon is listening, and the command says so.
* `--config` is not one of them: a turn routed to a running daemon uses the daemon's config.

### Desktop window (experimental)

The Web UI in a native window, with its own daemon, on a private loopback port unless [`window_listen`](#serving-other-devices-from-the-window) or `--listen` sets another address.

| Platform | How you get it | Engine |
|---|---|---|
| Windows | The MSI installs `localcode-gui.exe` beside `localcode.exe` and a **LocalCode (Desktop)** shortcut, and runs the WebView2 Evergreen Bootstrapper when needed. A missing network, an existing runtime, or a bootstrapper that does not reinstall does not fail the install. | WebView2 |
| macOS | `LocalCode.app`, installed by the [installation script](INSTALL.md#install-on-macos). Its program is also the `localcode` command, through a link in `~/.local/bin`, so one update updates both. From a terminal, `open -a LocalCode` opens the window. An unsigned `.app` downloaded in a browser needs right-click and **Open** on first launch. A source build: `make gui-mac` builds `localcode-gui`. | WKWebView |
| Linux | None. `--gui` returns an error. Use the Web UI in a browser. | |

| Window | Behaviour |
|---|---|
| Start | Splash screen at once with the current startup step and MCP server name. A start that fails keeps an error screen up with the reason, which can be selected and copied and scrolls when long; an address in it opens in the browser. A config that does not load gets steps to fix it above the reason, and **Open the folder** and **Try again**: see [Steps to fix a config that does not load](#steps-to-fix-a-config-that-does-not-load). Windows: the splash has the window's own buttons and a drag area, and the error screen a **Close** button. |
| Size | 1100x800 the first time. The last port is remembered in `~/.localcode/window-port`, unless `window_listen` or `--listen` sets the address. |
| Other devices | `"window_listen": "0.0.0.0:4096"` in `~/.localcode/config.json`, then open the window again. A browser on another device opens `http://<this computer's address>:4096` and shows the same conversations as the window. See [Serving other devices from the window](#serving-other-devices-from-the-window). |
| Title bar | macOS: transparent native title bar, native drag and window controls. Windows: frameless, a 28px drag area, six-pixel resize edges, double-click to maximize, the page's own window buttons; Alt+F4 and the taskbar's Close work. |
| Menus | macOS: an Edit menu (Undo **Cmd+Z**, Redo **Shift+Cmd+Z**, Cut, Copy, Paste, Select All), which is what makes **Cmd+C** and **Cmd+V** work. No Quit item, so **Cmd+Q** does nothing: close the window, which records what a restart restores. |
| Right-click | **Translate to** *language* after Copy when text is selected, on Windows and macOS. See [Translate](#translate). |
| Workspace | Click the workspace path at the top: the Workspace dialog opens, with **Browse…** for the system folder picker. See [Switching the workspace directory](#switching-the-workspace-directory). |
| Bedrock | AWS configuration and credentials load on the first Bedrock request, not at start. |
| Console | `localcode-gui.exe` is linked with `-H windowsgui`: no console window, and `cmd` gets its prompt back at once. Run console subcommands (`version`, `mcp`, `login`) through `localcode.exe`. |

| Link the model writes | Opens in |
|---|---|
| `http` or `https` | The system's default browser. On Windows, through the shell, so a changed default applies without a restart. On macOS, through `open`. |
| Anything else | Nothing. On Windows the window shows nothing either. |

<details>
<summary>Details: which addresses are handed over, gui-frame.log, the system title bar</summary>

* An address is dropped when it is empty, longer than 8192 bytes, not `http` or `https`, without a host, or contains a space, a control character, a double quote, `<` or `>`.
* A `%` that does not start an escape (`/50%off`) is handed over as `%25`.
* macOS: the page sends a click on a web link (left or middle button) to the window, which applies the same rules. WKWebView does nothing with such a click by itself.
* Windows writes `%LOCALAPPDATA%\localcode\gui-frame.log` on every launch, replacing the last one: frame removal, window style changes, drag and resize messages, whether the new-window hook was installed, links dropped or not opened (the rule and the scheme, never the rest of the address), and each startup step with the milliseconds since the window started opening. The start's lines end in `serving` or in the reason the start failed.
* When the new-window hook cannot be installed, links open in an Edge-engine popup and `gui-frame.log` says why.
* For frame, drag, resize or button problems on Windows, use the standard title bar:

  ```
  set LOCALCODE_TITLEBAR=1
  localcode-gui.exe
  ```

* An MSI with the window: `make dist-msi VERSION=x.y.z GUI_EXE=path/to/localcode-gui.exe`.

</details>

### Serving other devices from the window

Set `window_listen` in `~/.localcode/config.json` and open the window again. A browser on another device then opens the daemon the window shows, with the same conversations as they happen.

```json
{ "window_listen": "0.0.0.0:4096" }
```

| Item | Rule |
|---|---|
| Address | `host:port`. `0.0.0.0` serves on every network this computer is on. One address, such as a VPN's, serves on that network alone. The window itself loads its page from `127.0.0.1` for `0.0.0.0`, `::` or no host, and from the address otherwise. |
| Where it is read | `~/.localcode/config.json`, or the file `--config` names. A project's `.localcode/config.json` cannot set it. `--listen` given with `--gui` wins over it. |
| Not offered beyond loopback | The install button and `/update`, the folder picker, the folder icon that opens the workspace in Finder or Explorer, apps on this computer, and remote desktops, in the window as in the browser. Startup updates still run, and the daemon a startup update starts behind the window keeps the same rules. Type the workspace path in the workspace dialog. |
| Address taken | The window stays on an error screen naming the address. It does not move to another port, where the other devices would not find it. A `localcode --headless` already on the port is the usual cause. |
| `127.0.0.1` on the same port | For `0.0.0.0`, `::` or no host, the window holds `127.0.0.1` on that port as well, where it loads its page. A program already there stops the window. A terminal `localcode` started later on that address finds the window's daemon there and attaches to it, or starts on another port, as with any daemon in its way. |
| Firewall | If the macOS firewall is on, allow LocalCode to accept incoming connections. |

> **The API has no authentication.** Anybody who reaches the address can run commands as you. Set `window_listen` only on a network you trust.

### Remote daemon over an SSH tunnel

```bash
# on the server
localcode --headless --listen 127.0.0.1:4096

# on your laptop
ssh -L 4096:127.0.0.1:4096 server
localcode --server http://localhost:4096   # terminal
# or open http://localhost:4096 in a browser
```

> **The API has no authentication.** It runs shell commands. Bind loopback and reach it through an SSH tunnel. Never bind it to an untrusted network.

The desktop window can serve other devices too: see [Serving other devices from the window](#serving-other-devices-from-the-window). The same warning applies.

| Protection | Rule |
|---|---|
| Requests from web pages | Refused with `403` and the reason: a page from another site or port, and a page on a name pointed at this machine. |
| Names it answers to | An address, `localhost`, a name under `.localhost`, this machine's own name (with or without `.local`), and the host in `--listen` or `window_listen`. Start with `--listen <name>:<port>` to be reached by another name. |
| Routes | Every route, its inputs, answers and errors, and the event stream: [docs/API.md](API.md#read-this-first-no-auth-no-stability). |

## Part 2. Configuration

One file, `~/.localcode/config.json`, read once when the daemon starts. A project file in the start directory is laid over it. `config.example.json` names every key.

| To | Do |
|---|---|
| Start from nothing | Run [`localcode login anthropic`](#localcode-login-anthropic), then write the minimal config below |
| Change a switch now and keep it | The settings window or the switch's slash command. See [How config is merged and when it applies](#how-config-is-merged-and-when-it-applies) |
| Pick up a hand edit | Restart localcode. `/reset-mcp` for `mcp_servers`, `/reset-skills` for skills and commands |
| Add an MCP server | [`localcode mcp add`](#managing-mcp-servers-with-localcode-mcp) |
| Stop being asked about one command | **Always allow** at the prompt, or a [`permission` rule](#fine-grained-permission-rules) |
| Stop being asked in this conversation | The permission pill, or `/permission-skip-tools`, `/read-outside`, `/write-outside` |
| Check a gateway JWT | [`localcode check-jwt-key <provider>`](#checking-a-jwt-key-localcode-check-jwt-key) |

### Config file (config.json)

| Scope | Path | Read |
|---|---|---|
| Global | `~/.localcode/config.json` | Always |
| Project | `<start directory>/.localcode/config.json` | Always, laid over the global file. The start directory is where the daemon was started (for the desktop window, its `default_workspace`), not the conversation's workspace. |
| Explicit | `--config <file>` | Instead of both files above |

A minimal config names one provider, one profile and `default_profile`. Run [`localcode login anthropic`](#localcode-login-anthropic) first, so the key is stored outside the file.

```json
{
  "providers": { "anthropic": { "type": "anthropic" } },
  "profiles":  { "main": { "provider": "anthropic", "model": "claude-sonnet-5" } },
  "default_profile": "main"
}
```

Several providers, agents and an MCP server together:

```json
{
  "providers": {
    "bedrock": { "type": "bedrock", "region": "us-west-2" },
    "local":   { "type": "openai-compat", "base_url": "http://localhost:1234/v1" }
  },
  "profiles": {
    "strong":   { "provider": "bedrock", "model": "us.anthropic.claude-opus-4-6-v1", "max_tokens": 8192 },
    "balanced": { "provider": "bedrock", "model": "us.anthropic.claude-sonnet-4-5-20250929-v1:0", "max_tokens": 8192 },
    "cheap":    { "provider": "local", "model": "qwen3-30b-a3b", "max_tokens": 4096, "context_window": 32768 }
  },
  "agents": {
    "general-purpose": { "profile": "balanced" },
    "explore":         { "profile": "cheap" }
  },
  "default_profile": "balanced",
  "max_concurrent_tasks": 5,
  "mcp_servers": {
    "github": { "command": "npx", "args": ["-y", "@modelcontextprotocol/server-github"], "env": { "GITHUB_TOKEN": "..." } }
  }
}
```

| File | What it is |
|---|---|
| `config.example.json` | Complete key reference plus a working setup: three providers, three `smart-*` profiles, Smart Agent, and six specialist definitions for when orchestration is on |

**Limits**
* No config file at all stops startup, with a message naming the paths looked at and the README's First run section, and the steps to write the file. See [Steps to fix a config that does not load](#steps-to-fix-a-config-that-does-not-load).
* Invalid configuration stops startup with the file, the line and the reason, for example a profile whose provider is not defined. See [When the file has a mistake](#when-the-file-has-a-mistake).
* A key localcode does not read is ignored, with a note naming its line. A misspelled key is therefore not an error.

#### When the file has a mistake

A mistake in a config file stops startup with the file, the line and the column it is on, and what is wrong there. The form is `path:line:column: reason`, which an editor or a terminal opens at that place. The column counts characters, so Korean text before the mistake does not move it.

```text
parse config /Users/me/.localcode/config.json:4:4: a ',' is missing after this value; the next one starts on line 5
invalid config /Users/me/.localcode/config.json:7:31: providers.local.max_concurrent_tasks is a string; it takes a whole number
```

| Mistake | Where it is reported |
|---|---|
| The file is not JSON: a missing `,` or `:`, a key without double quotes, single quotes, a typographic quote, a string that runs onto the next line, a backslash in a Windows path (`C:\Users` is written `C:\\Users` or `C:/Users`), a brace that is never closed, a `/*` with no `*/` | At the character that breaks it. A missing comma is reported at the end of the value it belongs after. |
| Content after the closing `}` of the file, such as a stray `}` or a second object | At that content. It was dropped without a message before v0.199.0. |
| A key written twice in one object, also when one spelling escapes a letter (`"sh\u0065ll"`) | At the second, naming the line of the first. Only the last was read, so under `permission` a `deny` written first was lost. Keys that start with `//` may repeat. |
| A value of the wrong kind, such as `"4"` where a number goes | At the value, with its key path and what it takes |
| A value localcode refuses, such as a profile naming a provider no file defines | At the key, in the file that supplied it. With a global and a project file, that is the file whose value is used. An entry of `providers`, `profiles`, `agents`, `mcp_servers`, `permission` or `hooks` is the last file's, whole, even when it is `null`. A top-level key is the last file's that gives it a value: a later file's `null`, its `""`, and for some number keys its `0`, leave the earlier file's value in use. |
| A file that starts with a byte order mark | At line 1, with what to change in the editor |

* All values of the wrong kind are reported together, one per line, in the order of the file. When there are none, all problems the checks after them find are reported together. Past 20, the rest are counted (`and 5 more`): the 20 listed are the first the checks found, in the order of the file.
* A syntax mistake is reported alone: the rest of the file cannot be read past it.
* A key written in another case (`"Shell"`), which localcode reads, or in opencode's spelling (`"provider"`, `"agent"`, `"mode"`, `"mcp"`) is reported where it is written. So is a value read under another key: `options.apiKey` read as `api_key`, a `"tools"` entry read as a `permission` entry, `maxSteps` read as `steps`. A profile made from a `"model"` is reported at that `"model"`.
* A setting written twice in one object, in two spellings, is reported at the one whose value is used. In opencode's `"agent"` block, `"Steps"` beside `"maxSteps"` is the exception: it is reported at `"Steps"`, and the value used is `"maxSteps"`.
* A key path writes a name that has `.`, `[`, `]` or `"` in it in brackets: `providers["my.p"].max_concurrent_tasks`.
* A file listed under `"include"` with any of these mistakes but a refused value is set aside, and the note that says so carries the same `path:line:column`. A key written twice, or content after the closing `}`, sets such a file aside from v0.199.0. A refused value stops startup, at its place in that file: values are checked on the configuration all the files make together.
* No message shows the line it points at, and none quotes an `api_key`, a header value or an MCP server's `url` (a message about a `url` names at most its scheme). A line can hold an API key, and these messages are shown in the desktop window and pasted into issues. An `{env:NAME}` that is not set is named, never its value. A message about a setting such as a profile name, a model or a provider type names the value it refuses, also when that value came from an `{env:NAME}` variable.

A key localcode does not read is not an error. Startup goes on, and a note names the key's place and the key it most likely meant:

```text
config: /Users/me/.localcode/config.json:9:3: "defualt_profile" is not a key localcode reads, so it is ignored; did you mean "default_profile"?
```

* Notes go to the terminal that started localcode. The desktop window does not show them.
* Past 20 in one file, the rest are counted in one note.
* Not noted: keys that start with `//`, `$schema`, the names you choose (provider, profile, agent and MCP server names), a key that differs from a known one only in case (it is read), and keys in a file listed under `"include"`, which was written for another program.

#### Steps to fix a config that does not load

A config that does not load stops startup with the error, what is wrong in one line, and the steps to fix it. The terminal prints the steps numbered below the `error:` line. The desktop window shows them above the error.

```text
error: invalid config /Users/me/.localcode/config.json:2:21: profile "main" references unknown provider "locl"

config.json has a mistake. To fix it:
  1. Line 2 of /Users/me/.localcode/config.json: profile "main" references unknown provider "locl"
  2. Every key, with a note on each, is in config.example.json: https://github.com/dennis2lee/localcode/blob/main/config.example.json
  3. Save the file and run the command again.
```

| Problem | Steps |
|---|---|
| No config file | Create the first file the error names, and copy into it a block from the README's First run section. Windows: in Notepad, set "Save as type" to "All files". |
| `config.json.txt` where `config.json` was looked for | Rename it to `config.json`. Windows: Explorer shows the `.txt` with View > Show > File name extensions. |
| `{env:NAME}` not set | The key that asks for it and its line, and how to set `NAME` where localcode reads it (table below). `{env:NAME:-}` makes it optional. |
| Mistakes in the file | Each with its file and line, up to 5. The error lists the rest, up to 20 in all, and counts any past that. Then the key reference, `config.example.json`. |

How to set a variable, by where localcode was started:

| Started from | Steps |
|---|---|
| Windows, the window | `setx NAME "value"` in a Command Prompt, or "Edit environment variables for your account" in the Start menu. A `set` in a Command Prompt reaches only the programs started from that window. Then close the window and open it again. |
| macOS, the window | `launchctl setenv NAME "value"` in Terminal, for an app opened from the Dock or Finder, until logout. An `export` in `~/.zshrc` reaches only programs started from a terminal, such as `open -a LocalCode`. Then close the window and open it again. |
| Windows, a terminal | `set NAME=value` in a Command Prompt, or `$env:NAME = "value"` in PowerShell. `setx` keeps it for windows opened later. |
| macOS or Linux, a terminal | `export NAME="value"`, and the same line in `~/.zshrc` or `~/.bashrc` to keep it. |

The window's error screen has two more buttons, beside **Close** on Windows:

* **Open the folder** opens the folder the config file is in, in Finder or Explorer. It makes the folder when it is not there.
* **Try again** reads the config again and starts in the same window. It is offered when the config did not load or `window_listen` was refused: nothing has started then. A variable set after the window started is not seen. Close the window and open it again for that.
* Neither is shown for other failures, such as an address that is taken.

#### How config is merged and when it applies

localcode reads its config files once, when the daemon starts. Each layer below is laid over the one before it, and the last layer that sets a key wins. Arrows point from a lower layer to the layer over it.

```mermaid
flowchart LR
  GI["Files in the global include list"] --> G["~/.localcode/config.json"]
  G --> PI["Files in the project include list"]
  PI --> P["start directory/.localcode/config.json"]
  P --> M["Merged config"]
  CI["Files in its include list"] --> C["--config file"]
  C -- "with --config, only this chain is read" --> M
```

| Order (low to high) | File | Note |
|---|---|---|
| 1 | Each file the global file lists under `include`, in list order | Read only when listed. See [Reading a config written for opencode or Claude Code](#reading-a-config-written-for-opencode-or-claude-code). |
| 2 | `~/.localcode/config.json` | |
| 3 | Each file the project file lists under `include` | |
| 4 | `<start directory>/.localcode/config.json` | The directory the daemon process was started in |
| Instead of 1 to 4 | `--config <file>`, with its own `include` files under it | Nothing else is read |

How a higher layer combines with a lower one:

| Kind | Keys | Higher layer |
|---|---|---|
| Map, per entry | `providers`, `profiles`, `agents`, `mcp_servers`, `permission` | An entry with the same name replaces the lower entry whole. A project's `permission.bash` list replaces the global `bash` list; it does not add to it. |
| Per event | `hooks` | A list for an event replaces the lower list for that event |
| Whole list | `instructions`, `model_commands` | Replaced. `"model_commands": []` clears the lower list. |
| Whole block | `auto_delegate`, `network`, `translate` | Replaced whole. Fields are not merged. |
| Switches | Every `true`/`false` key | Set wins, `false` included |
| Pointer numbers | `subagent_depth`, `memory_retire_days`, `repeat_limit` | Set wins, `0` included |
| Plain numbers and strings | `default_profile`, `default_agent`, `shell`, `max_concurrent_tasks`, `auto_compact_percent`, `trace_max_age_days`, `trace_max_total_mb`, `snapshot_max_age_days`, `update_url`, `verify_command`, `browser_path`, `powershell_path` | Set wins. `0` or `""` does not override, so a project cannot reset these to the default. |

Where a saved change goes:
* Every switch saved by the settings window or a slash command, every **Always allow** rule and every rule added in the Permissions window goes to the `--config` file, or to `~/.localcode/config.json` when there is none.
* The project file is never written. A project value for the same key wins again at the next start.
* With no config path to write (no home directory), a change applies for this run only and the reply says so.

When a change applies:

| Change | Applies |
|---|---|
| Settings window or slash command | At once, and saved |
| Hand edit of `mcp_servers`, or `localcode mcp add`/`remove` | `/reset-mcp`. It re-reads the config files from the same start directory and reconnects every server. `/reset-mcp <server>` reconnects one server as already loaded, without re-reading. |
| Hand edit of a skill or a custom command | `/reset-skills`. Moving a conversation to another workspace does not reload them: project skills and commands come from the daemon's start directory. |
| Hand edit of anything else | Restart localcode |
| `mouse` | The next TUI start. Read on the machine running the TUI. |

What can change a key without a hand edit:

| Key | Settings window | Slash command (saved) | Other |
|---|---|---|---|
| `smart_agent` | Behavior: **Smart Agent** | `/smart-agent` | `/config smart_agent on\|off` (this run only) |
| `repeat_limit` | Behavior: **Repeated tool calls** | `/repeat-limit` | |
| `fold_thinking` | Behavior: **Reasoning** | `/fold-thinking` | |
| `keep_going` | Behavior: **Keep going** | `/keep-going` | |
| `browser`, `browser_restore` | Tools: **Browser**, **Restore tabs after a restart** | `/browser`, `/browser restore` | |
| `ssh`, `ssh_restore` | Tools: **SSH**, **Restore SSH after a restart** | `/ssh`, `/ssh restore` | |
| `powershell` | Tools: **PowerShell** (Windows) | `/powershell` | |
| `rdp` | Tools: **Remote desktop** (Windows desktop window) | `/rdp` | |
| `apps` | Tools: **Apps on this computer** (Windows) | `/apps` | |
| `orchestrate` | Tools: **Orchestration** | `/orchestrate` | |
| `model_invocable` | Tools: **Commands the model may run** | `/model-invocable` | |
| `translate` | Tools: **Translate** (**Agent**, **Into**) | none | |
| `auto_delegate` | The auto-delegation pill: enabled, agent, match | `/auto-delegate` (enabled only) | `/config auto_delegate on\|off` (this run only) |
| `permission` | The Permissions window (rules) | none | **Always allow** at a prompt |
| `show_thinking` | none | `/thinking` | |
| `show_timestamps` | none | `/timestamps` | |
| `auto_compact_enabled`, `auto_compact_percent` | none | `/auto-compact`, `/auto-compact <percent>` | `/config auto_compact on\|off` (this run only) |
| `show_tps` | none | none | `/config show_tps on\|off` (this run only) |
| `skip_permissions` | none | none | `POST /api/permissions/skip` (saved) |
| `mcp_servers` | none | none | `localcode mcp` |
| Every other key | none | none | Hand edit only |

<details>
<summary>Details: start directory, the four switches, API</summary>

* The project file is the one in the directory the daemon process started in. Switching a conversation's workspace later does not read another project's file. Start `localcode` (or `localcode --headless`) from the project directory for its file to apply. The desktop window starts in `default_workspace` when it is set. Otherwise it starts wherever the launcher puts it, except that a window macOS starts in `/` starts in the home directory.
* `skip_permissions`, `skip_tool_permissions`, `read_outside_workspace` and `write_outside_workspace` are only defaults. The Permissions window and `/permission-skip-*`, `/read-outside`, `/write-outside` set them per conversation and save them with the conversation, not in config.json. See [The four switches](#the-four-switches).
* `/config` with no argument reports `auto_compact`, `show_tps`, `auto_delegate` and `smart_agent`.
* A settings endpoint answers `applied` and `persisted` separately: a change that applied and could not be saved is reported as unsaved, not as failed.

</details>

#### Comments: the file is JSONC

config.json may hold comments and trailing commas. localcode keeps them when it writes to the file.

| Syntax | Supported |
|---|---|
| `//` line comments | Yes |
| `/* */` block comments | Yes |
| Trailing comma before `}` or `]` | Yes |
| `//` inside a string, such as `https://example.com/v1` | Kept as text |

What a write by localcode (a switch, a rule, `localcode mcp`) does to the file:

| Change | Result |
|---|---|
| A changed value | Replaced in place, written with two-space indentation. Comments, indentation, key order and other bytes stay. |
| A new top-level key | Added at the end of the top-level object on its own line, after the last member and after any comments that follow it |
| A new entry in `mcp_servers` or `permission` | Added last. Existing entries keep their order. |
| A trailing comma after the last member | Kept |
| A removed top-level key (`localcode mcp` moving `mcp` or `mcpServers` to `mcp_servers`, or removing the last server) | A file with comments is refused, with a message to edit it by hand. A file with no comments is rewritten whole, in its own key order, with two-space indentation. |

<details>
<summary>Details: how the file is written</summary>

* Every write goes to a temporary file in the same directory and is renamed over config.json, so a crash cannot leave a truncated file.
* The written file has mode 0600: it can hold API keys and header values.
* A config.json that is a symbolic link is replaced by a regular file on the first write. The link's target is not changed.

</details>

#### Values from the environment: `{env:NAME}`

Any string value may hold an environment placeholder, in opencode's syntax.

| Form | Meaning |
|---|---|
| `{env:NAME}` | Required. The variable must be set and non-empty, or the config does not load. |
| `{env:NAME:-fallback}` | Optional. The text after `:-` is used when the variable is unset or empty. `{env:NAME:-}` gives an empty string. |
| `{file:...}` | Refused at load, naming the field. localcode does not read files into values. |

```json
{
  "providers": {
    "anthropic": { "type": "anthropic", "api_key": "{env:ANTHROPIC_API_KEY}" },
    "local":     { "type": "openai-compat", "base_url": "{env:LLM_URL:-http://localhost:1234/v1}" }
  },
  "profiles": { "main": { "provider": "anthropic", "model": "{env:LOCALCODE_MODEL:-claude-opus-4-6}" } },
  "mcp_servers": {
    "github": { "command": "npx", "args": ["-y", "@modelcontextprotocol/server-github"], "env": { "GITHUB_TOKEN": "{env:GITHUB_TOKEN}" } },
    "remote": { "url": "https://{env:MCP_HOST}/mcp", "headers": { "Authorization": "Bearer {env:MCP_TOKEN}" } }
  }
}
```

* Valid in every string value: URLs, model IDs, MCP environments, headers. Keys are not expanded.
* Several placeholders, and placeholders inside other text, are supported.
* A missing required variable is reported with its field and source file.
* A placeholder stays on disk when localcode writes the file.
* Text that is not a placeholder, such as `{envelope}` or `{env: something}`, is left as it is. A name is letters, digits and `_`, not starting with a digit.
* `ANTHROPIC_API_KEY` is read only through `{env:ANTHROPIC_API_KEY}`. The `anthropic` provider does not read the variable by itself.
* [`localcode login`](#authenticating-with-localcode-login) stores Anthropic and Bedrock credentials outside config.json.

#### Reading a config written for opencode or Claude Code

localcode reads no file written for another program unless one of its own config files lists it under `include`.

| File | Read |
|---|---|
| `~/.localcode/config.json` | Always |
| `<start directory>/.localcode/config.json` | Always, laid over the global file |
| Any other file | Only when `include` in one of the two files above lists it |

To keep reading opencode's files, list them in `~/.localcode/config.json`:

```json
{
  "include": [
    "~/.config/opencode/opencode.jsonc",
    "{env:OPENCODE_CONFIG:-}"
  ]
}
```

A project lists its own in `<project>/.localcode/config.json`:

```json
{ "include": ["../opencode.json"] }
```

| Entry | Meaning |
|---|---|
| `~/x.json` | `x.json` in the home directory. `~\` works too. |
| `../opencode.json` | Relative to the directory of the file that lists it, wherever localcode was started |
| `/etc/shared.json`, `C:\shared.json` | That file |
| `{env:OPENCODE_CONFIG:-}` | The file the variable names. Nothing when it is not set. |

* An entry is the exact file: `opencode.json` and `opencode.jsonc` are different entries.
* An entry that is empty after `{env:}` is replaced is skipped without a message. So is the same file listed twice.
* Files are read in list order, each laid over the one before. All of them sit under the file that lists them. Nothing read from a listed file can change what your config.json already says.
* A listed file's own `include` is not followed; stderr names it. The list in your config.json is the one place that shows what was read.
* Listed files are only read. Everything localcode writes still goes to `~/.localcode/config.json` (or the `--config` file).
* `--config <file>` reads that file and the files it lists, and nothing else.

What a problem in a file does:

| Problem | In your config.json or the `--config` file | In a listed file |
|---|---|---|
| Missing | Global or project file: that layer is skipped (both missing stops startup). `--config` file: localcode does not start. | Named on stderr; localcode starts without it |
| Cannot be parsed | localcode does not start | Named on stderr (`config: set aside and not read: ...`); localcode starts without it |
| A key localcode cannot honour (table below) | localcode does not start | The whole file is set aside, named on stderr; localcode starts without it |
| A key localcode accepts and does not act on | A `config:` line on stderr | A `config:` line on stderr |
| The merged result is invalid (a profile naming a provider nothing defines) | localcode does not start | localcode does not start. The error names the files read from `include`. |

A `default_profile`, an agent's `profile` or a `fallback` that names an `opencode:` profile stops localcode while no listed file defines it. The error says that an opencode file is read only when it is listed.

Claude Code keeps MCP servers under `mcpServers` in `.mcp.json` and in `~/.claude.json`. List either file and the servers arrive; other keys in those files are ignored. `~/.claude/settings.json` has another shape and is not meant to be listed. [`localcode mcp import-claude`](#importing-from-claude-code) copies the servers into your config.json instead.

Spellings localcode accepts, in a listed file or written directly into a localcode config.json:

| Their spelling | localcode reads it as | Notes |
|---|---|---|
| `mcp`, `mcpServers` | `mcp_servers` | Joined with `mcp_servers` when both are there. A server named in both is refused. `localcode mcp add`/`remove` write the servers back under `mcp_servers`; a file with comments is refused for that change. |
| `mcp_servers.<name>.type`: `local`, `remote` | `stdio`, `http` | |
| `mcp_servers.<name>.command` as an array | `command` and `args` | `args` beside it is refused. An empty array is refused. |
| `mcp_servers.<name>.environment` | `env` | Both spellings on one server are refused |
| `tools`: `{"<tool>": false}` | `permission`: `deny` (`true` is `allow`) | Names from opencode's `tools` vocabulary. See the row below. |
| `permission`: `"ask"` (one string) | `permission`: `{"*": "ask"}` | Refused beside a `tools` block |
| `permission` keys `edit`, `read`, `task`, `skill`, `bash`, `glob`, `grep` | Aliases | See [Fine grained permission rules](#fine-grained-permission-rules) |
| `autoupdate`: `true`, `false`, `"notify"` | `auto_update` | `"notify"` reads as `false`. Disagreeing with `auto_update` in the same file is refused. |
| `compaction.auto` | `auto_compact_enabled` | Disagreeing with `auto_compact_enabled` is refused |
| `provider` | `providers` | Two different blocks under both names are refused |
| `provider.<name>.npm` | `type` | `@ai-sdk/openai-compatible`: `openai-compat`. `@ai-sdk/anthropic`: `anthropic`. `@ai-sdk/amazon-bedrock`: `bedrock`. Any other package is refused. |
| `provider.<name>.id` (no `npm`) | `type` | `anthropic`, `amazon-bedrock`. Any other is refused. |
| `provider.<name>.options.baseURL`, `api` | `base_url` | On `anthropic`, one trailing `/v1` is taken off. Another path is refused. `openai-compat` without either is refused. |
| `provider.<name>.options.apiKey` | `api_key` | |
| `provider.<name>.env` (a list) | `api_key` | The first variable's value, when no key is set. `anthropic` and `openai-compat` only. |
| `provider.<name>.options.region`, `options.profile` | `region`, `profile` | Bedrock |
| `provider.<name>.options.headers` | `headers` | Refused on bedrock unless empty. Both spellings must send the same values. |
| `provider.<name>.models.<id>.limit`, `.id` | `context_window`, `max_tokens`, and the model id sent | For profiles made from a `model` string |
| `model`: `"<provider>/<model>"` | Profile `opencode:default`, and `default_profile` | Split at the first slash. The provider must be defined in some config file. No provider part is refused. |
| `agent` (older spelling `mode`) | `agents` | |
| `agent.<name>.model`, `temperature`, `top_p` | Profile `opencode:agent:<name>` | With no model anywhere to attach them to, the agent runs on the default profile and the settings are named on stderr |
| `agent.<name>.maxSteps` | `steps` | Disagreeing with `steps` is refused |
| `agent.<name>.mode`: `"all"` | Nothing to do | Every localcode agent is both switchable and delegatable |

In a `tools` block, `write` is `write_file` alone, and `edit`, `patch` and `apply_patch` are `edit`. A tools entry becomes a permission rule, and in a permission block `edit` covers `write_file` too. So `"tools": {"write": false}` takes away `write_file` and leaves `edit`, while `"tools": {"edit": false}` takes away both.

Accepted, with no effect:
* Named on stderr: `logLevel`, `watcher`, `username`, `layout`, `provider.<name>.name`, `provider.<name>.models.<id>.name`, `.cost`, `.release_date`, `.status`, `.experimental`, `agent.<name>.color`.
* Silent, because localcode already does this: `snapshot: true`, `share: "disabled"`, `autoshare: false`, `formatter: false`, `lsp: false`, a provider's `options.timeout`, `options.headerTimeout` or `options.chunkTimeout` set to `false`.
* Permission keys for opencode tools localcode does not have: `webfetch`, `websearch`, `todowrite`, `question`, `lsp`, `doom_loop`, `external_directory`, `list`.

Refused, each with a message naming the key and what will not happen:

| Key | Why |
|---|---|
| `small_model`, `tool_output`, `attachment`, `experimental` | No equivalent setting |
| `snapshot: false` | Every edited file is always copied for `/rewind` |
| `plugin`, `enterprise`, `command`, `skills.paths`, `skills.urls`, `references`, `reference` | Nothing is installed, fetched or read from elsewhere. Commands are read from files only (`.opencode/command/<name>.md`). |
| `share` (other than `"disabled"`), `autoshare: true` | There is no sharing |
| `formatter`, `lsp` (other than `false`), `server` | Not run. The listen address comes from `--listen`. |
| `compaction.prune`, `tail_turns`, `preserve_recent_tokens`, `reserved` | No such compaction setting |
| `disabled_providers` naming a provider the file defines, `enabled_providers` leaving one out | The provider would still load |
| A provider's `whitelist` or `blacklist` that hides a profile in the same file | `/model` lists profiles and cannot hide one |
| `provider.<name>.options.endpoint`, `enterpriseUrl`, `setCacheKey`, and `timeout`, `headerTimeout`, `chunkTimeout` set to a number | Not applied |
| `provider.<name>.models.<id>.family`, `options`, `headers`, `variants`, `provider`, `interleaved` (other than `reasoning` or `reasoning_content`), and `tool_call`, `attachment`, `temperature`, `reasoning` set to `false`, `modalities.input` without `"image"` | Not applied, or contradicted by what localcode sends |
| `agent.<name>.disable`, `hidden`, `variant`, `options`, `mode` other than `"all"` | Not applied |
| A profile name starting with `opencode:` | Reserved for profiles read from an opencode file |

<details>
<summary>Details: two limits of reading several files</summary>

* A provider's `whitelist` or `blacklist`, and `enabled_providers` / `disabled_providers`, are checked against the profiles in the same file. A profile added by a different file is not checked against them.
* An agent that carries a `temperature` or `top_p` but no `model` has nothing to attach them to, since each file is read on its own and the default it would inherit may be in another file. The agent still runs on the default profile, and the settings that could not be applied are named on stderr.
* A key localcode cannot honour in your own config.json stops startup because the file was written for localcode. The same key in a listed file sets only that file aside, because it was written for another program.

</details>

#### Top level fields

One row per top-level key. Defaults apply when the key is absent.

| Field | Default | Meaning |
|---|---|---|
| `providers` | none | Model endpoints by name. `type` is `anthropic`, `bedrock` or `openai-compat`. Spelling `provider` accepted. See [Provider fields](#provider-fields). |
| `profiles` | none | A named provider and model pair, with ten optional fields: `max_tokens`, `temperature`, `top_p`, `top_k`, `context_window`, `effort`, `fallback`, `keep_going`, `vision`, `fold_thinking`. See [Profile fields](#profile-fields). |
| `agents` | none | Agent name to profile and agent settings. `--agent` resolves through it; an unknown name uses `default_profile`. Spellings `agent` and `mode` accepted. See [Agent fields](#agent-fields). |
| `default_profile` | none | The profile a conversation runs on unless its agent names another. Required unless every agent used names a profile; `general-purpose` with no `agents` entry names none. |
| `default_agent` | `general-purpose` | The agent the TUI starts on when `--agent` is omitted. Must name an `agents` entry or `general-purpose`. `localcode run` does not read it. See [Default agent](#default-agent). |
| `default_workspace` | unset | The directory the desktop window starts in: its first conversations' workspace, and the project its config, skills and commands are read from. An absolute path, or one that starts with `~/`. Unset: the directory the window was started in, except that a window macOS starts in `/` (the Dock, Finder, a login item) starts in the home directory. Read from `~/.localcode/config.json`, or the file `--config` names, before any other file. A value that names no directory is logged, and the window starts where it was started. The terminal modes start where the terminal is. |
| `window_listen` | unset | Where the desktop window serves its page, `host:port`, so a browser on another device opens the same daemon. Unset: a loopback port of the window's own. Read from `~/.localcode/config.json`, or the file `--config` names, never from a project's file. A value that is not `host:port` with a port from 1 to 65535, or an IPv6 address with a zone (`fe80::1%en0`), keeps the window on an error screen. See [Serving other devices from the window](#serving-other-devices-from-the-window). |
| `instructions` | none | Extra instruction files and glob patterns, added to the workspace rules. Relative to the project. An absolute path, a path that leaves the project, or a URL stops startup. See [Additional instruction files](#additional-instruction-files). |
| `include` | none | Files written for another program to read under this one. See [Reading a config written for opencode or Claude Code](#reading-a-config-written-for-opencode-or-claude-code). |
| `shell` | `sh` (Windows: below) | The program every `bash` call, hook and custom command runs under. A shell that is not POSIX turns every `bash` allow rule into a prompt. See [Naming the shell](#naming-the-shell). |
| `subagent_depth` | `3` | Maximum nesting of delegation. `1`: a session delegates, a subagent does not. `0`: no delegation. Negative stops startup. opencode's default is `1`. See [Subagent delegation depth](#subagent-delegation-depth). |
| `max_concurrent_tasks` | `1` | Background tasks running at once; `0` or below means 1. Synchronous `Task` calls take no slot. A provider's own limit is taken first. |
| `mcp_servers` | none | MCP servers by name, in the shape of Claude Code's `.mcp.json`. Spellings `mcp` and `mcpServers` accepted. See [MCP server fields](#mcp-server-fields). |
| `permission` | none | `allow`/`ask`/`deny` rules per tool. Spelling `tools` (booleans) accepted. See [Fine grained permission rules](#fine-grained-permission-rules). |
| `update_url` | GitHub | Where the update check looks instead: an `http` or `https` address publishing the installers. Over `http` nothing authenticates the host, and the panel says so on every check. See [Updating from somewhere other than GitHub](#updating-from-somewhere-other-than-github). |
| `skip_permissions` | `false` | The default of `skip_all` for a conversation that has not set it. A conversation's own `/permission-skip-all` wins over it. Deny rules still deny. Changed only by hand or `POST /api/permissions/skip`. See [The four switches](#the-four-switches). |
| `skip_tool_permissions` | `false` | The default of `skip_tools`: every tool prompt allowed, a path leaving the workspace still asked about |
| `read_outside_workspace` | `false` | The default of `read_outside`: reading outside the workspace without being asked |
| `write_outside_workspace` | `false` | The default of `write_outside` |
| `hooks` | none | Shell commands run at lifecycle events. See [Hooks](#hooks). |
| `auto_delegate` | off | `{"enabled", "agent", "match"}`: send matching prompts to another agent. `agent` must name an `agents` entry. See [Auto delegation](#auto-delegation). |
| `smart_agent` | `false` | Work-order prompt, enhanced tools, fallback, the turn log, cache markers and credential-path checks. Delegates nothing. `/smart-agent` and the Behavior tab save it; `/config smart_agent` lasts this run only. See [Smart Agent](#smart-agent). |
| `browser` | `false` | A web browser for the model, shown in the desktop window's browser panel. `/browser`, Tools tab. See [Browser](#browser). |
| `browser_restore` | `true` | Reopens each conversation's browser tabs after a restart, when a desktop window shows its browser panel. `/browser restore`, Tools tab. See [Restoring after a restart](#restoring-after-a-restart). |
| `ssh` | `false` | SSH connections for the model, in the SSH panel of the desktop window and the Web UI. `/ssh`, Tools tab. See [SSH](#ssh). |
| `ssh_restore` | `true` | Reopens each conversation's SSH connections at start, each in the directory its shell was in. `/ssh restore`, Tools tab. See [Restoring after a restart](#restoring-after-a-restart). |
| `browser_path` | Chrome or Edge in the usual places | The browser program to run instead |
| `powershell` | `false` | PowerShell terminals on this computer, in the PowerShell panel. Windows only. `/powershell`, Tools tab. See [PowerShell](#powershell). |
| `rdp` | `false` | Remote desktops through Windows' own Remote Desktop client, in the remote desktop panel. The desktop window on Windows only. `/rdp`, Tools tab. See [Remote desktop](#remote-desktop). |
| `apps` | `false` | Application windows on this computer that you connect, for the model to read and work in. Windows and macOS. `/apps`, Tools tab. See [Apps on this computer](#apps-on-this-computer). |
| `translate` | default agent, English | `{"agent", "target"}`: the agent whose model translates a selection, and the language, one line of at most 40 characters (anything else means English). The agent is not checked at load; an unknown one fails each translation. Tools tab. See [Translate](#translate). |
| `powershell_path` | `powershell.exe` | The shell the PowerShell panel starts: `powershell.exe` (Windows PowerShell), `pwsh.exe` (PowerShell 7), or a full path to either |
| `model_invocable` | `false` | Whether the model may run commands at all. On opens nothing by itself: each built-in must be in `model_commands`, and each custom command or skill opts in from its frontmatter. `/model-invocable`, Tools tab. See [/model-invocable](#model-invocable). |
| `model_commands` | `[]` | Built-in commands the model may run, each with its leading slash. No wildcard. Inert while `model_invocable` is off. |
| `auto_compact_enabled` | `true` | Compaction past the threshold. Spelling `compaction.auto` accepted. `/auto-compact` saves it; `/config auto_compact` lasts this run only. |
| `auto_compact_percent` | `50` | The threshold, percent of the context window, 10 to 95. `/auto-compact <percent>` saves it and refuses a value outside the range. In the file, a nonzero value outside it is clamped without a message, and `0` means 50. |
| `auto_memory_enabled` | `true` | The notes the model keeps per conversation, per project and for you. See [Auto memory](#auto-memory). |
| `memory_retire_days` | `90` | Days a project or reference note may go unused, alongside 30 conversations, before it moves to the memory archive. `0` turns retirement off. Negative stops startup. See [Auto memory](#auto-memory). |
| `show_tps` | `true` | The tokens per second reading under the prompt. Daemon-wide. `/config show_tps` lasts this run only; no settings control saves it. |
| `show_thinking` | `true` | Whether the clients paint the model's reasoning while it arrives. Display only. Daemon-wide. `/thinking` saves it. See [What the transcript shows](#what-the-transcript-shows). |
| `fold_thinking` | `true` | Every model's reasoning drawn as a block labelled Thinking with its running time, folded when the answer starts, and logged so a reload draws it again. A profile that sets its own `fold_thinking` to `false` keeps its reasoning open (see [Profile fields](#profile-fields)). Daemon-wide. `/fold-thinking`, Behavior tab (**Reasoning**). |
| `show_timestamps` | `false` | A time beside each turn boundary in the Web UI and the desktop window. The TUI shows none. Daemon-wide. `/timestamps` saves it. |
| `mouse` | `false` | The TUI takes the mouse for a clickable scrollbar beside the transcript. Read from the config on the machine running the TUI, never from the daemon. See [Screen controls](#screen-controls). |
| `trace_max_age_days` | `30` | Days a day of the Smart Agent turn log is kept. `0` or below means 30, not "keep forever". See [The turn log](#the-turn-log). |
| `snapshot_max_age_days` | `30` | Days the browser's and the remote desktop's snapshots are kept. `0` or below means 30. See [Browser](#browser). |
| `trace_max_total_mb` | no cap | A cap on the trace directory, and separately on the prompt-manifest directory beside it. The oldest files go until each fits; today's file is never removed. See [The turn log](#the-turn-log). |
| `keep_going` | `true` | The carry-on nudge for Muse models. Daemon-wide. `/keep-going`, Behavior tab. Different from the per-profile number. See [A model that stops mid-task](#a-model-that-stops-mid-task). |
| `repeat_limit` | `0` (off) | Steps in a row that only repeat earlier tool calls before the turn ends. Daemon-wide. Negative means off; above 50 means 50, without a message. `/repeat-limit`, Behavior tab. See [A model that repeats itself](#a-model-that-repeats-itself). |
| `orchestrate` | `false` | Delegation: the six built-in specialists, `Task`, `TaskBackground`, `TaskCollect`, the delegation prompt and the `Orchestrate` tool. Off, the model delegates to no agent, `agents` entries included. Daemon-wide. `/orchestrate`, Tools tab. See [Orchestration](#orchestration). |
| `auto_update` | `true` | Install a newer release at startup. A project file can turn it off for that checkout. Spelling `autoupdate` accepted. No settings control. See [At startup](#at-startup). |
| `verify_command` | unset | The one command the project is checked with. Backs the `check` tool, which runs exactly this in the workspace and takes no arguments. Unset, the tool is not registered. A project file wins. See [Debate](#debate). |
| `network` | unset (no check) | Bounds where localcode itself connects. A project block replaces the global one whole. See [Where localcode may connect](#where-localcode-may-connect). |

<details>
<summary>Details: shell on Windows, the display switches</summary>

* `shell` unset on Windows: `sh` on PATH, else `Git\bin\bash.exe` under `%ProgramFiles%`, `%ProgramFiles(x86)%` or `%LocalAppData%\Programs`, else `%ComSpec%` (cmd.exe), which is not POSIX.
* `shell` set: POSIX when the program's name is `sh`, `bash`, `dash`, `ash`, `ksh`, `mksh`, `zsh` or `busybox` (any case, `.exe` ignored, either path separator). It runs with `-c`, or `/c` for `cmd` and `command`. A blank value stops startup.
* `show_thinking`: the Web UI and the desktop window paint every model's reasoning. The TUI paints only a folding reasoning block (see `fold_thinking`) and otherwise shows a `thinking` state on the busy line. Off hides reasoning and deletes nothing: folding blocks are logged while `fold_thinking` is on, whatever this says, and reasoning kept open is never logged. `show_thinking` off hides the `fold_thinking` block too.
* `show_tps`, `show_thinking`, `fold_thinking` and `show_timestamps` are daemon-wide: every client on the daemon shows the same.

</details>

#### Profile fields

| Field | Default | Meaning |
|---|---|---|
| `provider` | required | Key into `providers` |
| `model` | required | Model id, as the provider names it. `<provider>/<model>` where `<provider>` is a provider this config defines stops startup: write the model part only. Other slashes are part of the id (`google/gemma-3n-e4b`). |
| `max_tokens` | `4096` | Maximum output tokens per reply. Reduced to fit the remaining context. Reaching the cap is reported. A configured limit, not a discovered model property. |
| `temperature` | not sent | Sampling temperature. `0` is the same as unset, so an exact 0 cannot be sent. Dropped while a Claude model is reasoning. See [Sampling](#sampling-temperature-top_p-top_k). |
| `top_p` | not sent | Nucleus sampling threshold, above 0 and at most 1; outside stops startup. `1.0` truncates nothing. Reaches OpenAI-compatible, Anthropic and Bedrock. Dropped while a Claude model is reasoning. See [Sampling](#sampling-temperature-top_p-top_k). |
| `top_k` | not sent | Sample only from the top K candidates. `0` is no limit on vLLM; negative stops startup. Native on Anthropic, in `additionalModelRequestFields` on Bedrock, a vLLM extension on OpenAI-compatible servers. Dropped while a Claude model reasons on Anthropic or Bedrock; sent as set to an OpenAI-compatible server. See [Sampling](#sampling-temperature-top_p-top_k). |
| `effort` | not sent | How hard the model is asked to think: `off`, `low`, `medium`, `high`, `xhigh`. Any other value stops startup. See [Effort](#effort). |
| `vision` | the model is asked | Whether the model is sent images: pasted ones, the ones already in the conversation, and `view_image`'s, offered only when this is true. Unset: an id containing `claude` is sent images; any other model is shown a test image once and decides by its answer. `true` or `false` overrules the test. A model not sent images gets a note where each image was. See [Which models are sent images](#which-models-are-sent-images). |
| `fold_thinking` | `true` | Whether this profile's reasoning is drawn as the folding block of the top-level `fold_thinking`. Unset or `true`: it folds, whatever the model. `false` keeps it open, drawn as it arrives. The top-level `fold_thinking` off folds nothing. A block that folds is logged, so a reload draws it again. See [What the transcript shows](#what-the-transcript-shows). |
| `keep_going` | `0` (Muse: 3 carry-ons) | Maximum automatic carry-ons per turn for Muse models. `-1` disables it for this profile. Maximum 10. Outside `-1` to `10` stops startup. Ignored for other model families. Different from the daemon-wide top-level `keep_going`. See [A model that stops mid-task](#a-model-that-stops-mid-task). |
| `fallback` | none | Other profile names to try, in order, when a request fails for a reason another model could survive. Read only with [Smart Agent](#smart-agent) on. A name that is not a profile, or the profile itself, stops startup. See [Fallback chains](#fallback-chains-when-a-model-will-not-answer). |
| `context_window` | discovered | Total input and output limit. Discovery: `GET /v1/models` or llama.cpp `/props`, then the model id, then 128k. A set value overrides discovery. Do not exceed the model's real limit. |

#### A model that stops mid-task

`keep_going` asks a Muse model whether its task is done when a turn ends after tool use, and carries it on only when the model says work remains. Other model families are never asked.

1. The model stops with prose and no tool call. localcode asks: is the task complete? Answer DONE or MORE. The request carries the tools with `tool_choice: none`, so the model can answer but cannot act.
2. An answer that reads as finished ends the turn: `DONE`, or plain words to the same effect (yes, complete, finished, nothing further, and the Korean equivalents). So does an answer localcode cannot read either way. Cost on a finished task: one short request.
3. An answer that reads as unfinished sends the carry-on, with the tools callable again: `MORE`, or plain words to the same effect (not yet, incomplete, still needs, two callers remain, and the Korean equivalents). Bounded by the budget below.

| Control | Scope | Behavior |
|---|---|---|
| `/keep-going`, or **Keep going** on the settings Behavior tab | Daemon | Turns the feature on or off and saves `keep_going` to config.json. Default on. |
| Profile `keep_going` | Profile | Maximum carry-ons per turn (answers of MORE that are acted on) |
| Unset or `0` on a Muse model | Profile | Budget of 3 |
| `-1` on a Muse model | Profile | Off for that profile |

```json
{
  "profiles": {
    "eager": { "provider": "local", "model": "muse-glimmer-30b", "keep_going": 5 },
    "quiet": { "provider": "local", "model": "muse-small-7b", "keep_going": -1 }
  }
}
```

No carry-on is sent when:

| Not carried on when | Because |
|---|---|
| No tool ran | The turn may be a completed answer |
| The last tool call was refused | Further work lacks approval |
| The reply ends with a question | User input is required |
| The reply reached `max_tokens` | The notice under the reply names which limit cut it (see below) |
| The previous carry-on produced no new `write_file`, `edit` or `bash` call | The task is complete, or the model is only looking again |
| A user message is already queued | The user message takes precedence |

<details>
<summary>Details: what is read, what counts as new work, the max_tokens notice</summary>

* Only the first non-empty line of the answer is read. `DONE` and `MORE` win outright. After them, "no further changes" is matched before "no, X still needs the change", so an opening "no" is not read as unfinished on its own.
* Each question and carry-on is a user message marked `auto`, hidden by both clients and announced by a notice line that quotes the answer. The model's answer is shown as its reply. Each carry-on is recorded in the transcript.
* Model matching is case-insensitive and needs `muse` anywhere in the model ID, including `Muse-Glimmer-30B` and `my-muse-variant`.
* A step counts as new work only when it makes a call not already made this turn and the step includes `write_file`, `edit` or `bash`. A new `read_file`, `grep`, `glob`, `check` or `Task` call alone is not new work. A build repeated after a file edit counts, because the edit between is new.
* The `max_tokens` notice names the profile's own `max_tokens` (raise it, or set one if the profile has none and the built-in 4096 applied), the window (`/compact`, or a larger `context_window` if the figure in use was guessed or set too low), or both, when neither alone would let the next reply run longer. `/compact` is promised when it helps even with the longest summary a compaction keeps. It is offered with the longest summary that would still help when only a shorter one would. It is not offered when no summary would help.

</details>

#### A model that repeats itself

With the guard on, a turn whose steps only repeat tool calls it already made ends after a set number of such steps, with a notice naming the calls. Every model. Off by default.

| Control | Scope | Behavior |
|---|---|---|
| `/repeat-limit on`, or the ticked box on the Behavior tab | Daemon | Turns the guard on at 3 steps |
| `/repeat-limit <steps>`, or the number on the Behavior tab | Daemon | Steps in a row that may add nothing new before the turn ends, 1 to 50. Saved as `repeat_limit`. |
| `/repeat-limit off`, or the unticked box | Daemon | The default. A turn is never ended for repeating itself; a model that will not stop runs until you stop it. |
| `/repeat-limit` | Daemon | Reports the current ceiling |

* A repeat is a call with the same tool and the same arguments as one made earlier in the turn. A model alternating between two earlier reads is repeating, though no two consecutive calls are identical.
* Off by default because some local models think by re-reading the same two places, and the guard ends those turns just before they act.

#### Provider fields

| Field | Meaning |
|---|---|
| `type` | `anthropic`, `bedrock` or `openai-compat`. Any other value stops startup. |
| `bedrock.region` | AWS region, for example `us-west-2`. Unset: the AWS SDK's own lookup (`AWS_REGION`, or the profile's `region`). |
| `bedrock.profile` | AWS named profile, such as `localcode-bedrock` from `localcode login bedrock`. Unset: the default AWS credential chain, `AWS_PROFILE` included. |
| `anthropic.api_key` | Optional. Unset: the key `localcode login anthropic` stored in `~/.localcode/credentials.json`, read on each request, so a new login applies without a restart. |
| `anthropic.base_url` | Default `https://api.anthropic.com`. localcode appends `/v1/messages`. Override it to go through a gateway. |
| `openai-compat.base_url` | The URL prefix in front of `/chat/completions` |
| `openai-compat.api_key` | Optional, usually unnecessary for a local server. Sent as `Authorization: Bearer <key>`. A gateway's JWT works as is; [`localcode check-jwt-key`](#checking-a-jwt-key-localcode-check-jwt-key) checks that the endpoint accepts it. |
| `<type>.headers` | `openai-compat` and `anthropic` only. Headers sent on every request, beside localcode's own. See [Provider headers](#provider-headers). |
| `<type>.max_concurrent_tasks` | Background tasks at once against this endpoint, taken before the daemon-wide limit. `0` or unset: no per-provider limit, so only the daemon-wide `max_concurrent_tasks` (default 1) applies. 0 to 64; outside stops startup. |

* Bedrock's AWS configuration is loaded on its first request, so an unused `bedrock` entry does not need `~/.aws` or an AWS profile.
* See [MODELS.md](MODELS.md) for real model IDs, region prefixes, and Bedrock troubleshooting.

<details>
<summary>Details: what an endpoint's refusal says</summary>

* When an `openai-compat` endpoint refuses a JWT that carries an expiry or a start date (401 or 403), the turn's error says one of four things: the token expired and when; it is not valid until a date; the endpoint says it expired while this machine's clock says it is valid until a date; or it is valid until a date, so its date is not the cause.
* When the refusal says a request header is missing or required, the error says whether this provider sends that header, and so whether to add it under `headers` or check its value. An `anthropic` provider's refusal gets the same header hint.
* `/llm-doctor` reports refusals the same way.

</details>

#### Provider headers

`headers` adds request headers to every request a provider sends. Use it when a gateway wants a header besides `Authorization`, such as a client key next to a JWT.

```json
"providers": {
  "gw": {
    "type": "openai-compat",
    "base_url": "https://gateway.example.com/v1",
    "api_key": "{env:GATEWAY_JWT}",
    "headers": { "X-Team-Key": "{env:TEAM_KEY}" }
  }
}
```

| Rule | Detail |
|---|---|
| Providers | `openai-compat` and `anthropic`. A `headers` block on a `bedrock` provider is refused at load: the AWS SDK builds those requests. |
| Requests | Every request the provider makes: chat, `GET /models`, the context-window probes, and the `/llm-doctor` probes. `localcode check-jwt-key` sends them on both of its requests. |
| Values | Text, `{env:NAME}`, or `{env:NAME:-fallback}`. Trimmed of surrounding spaces and line ends, as `api_key` is. A value empty after trimming is not sent, so `{env:NAME:-}` leaves the header off when the variable is unset. |
| Refused at load | An empty name. A name that is not an HTTP token. Two names that differ only in case. A value with a line break or a control character in it. `Authorization` (use `api_key`) and `Content-Type`. On `anthropic`, also `x-api-key` (use `api_key`) and `anthropic-version`. `Host`, `Content-Length`, `Transfer-Encoding`, `Trailer`, `Connection`, `Keep-Alive`, `Proxy-Connection`, `Upgrade` and `TE`, which the HTTP client writes itself. `Accept-Encoding` other than `identity`: the HTTP client asks for compression itself and unpacks an answer only when it did the asking. Names are compared without case. The error names the provider and the header, never the value. |
| Merging | A project's provider block replaces the global block of the same name whole, `headers` included. |
| opencode | A provider's `options.headers` is read as `headers`. On a bedrock provider it is refused unless empty. Both spellings on one provider must send the same values once trimmed. A model's own `headers` is refused: localcode sends headers per provider. |

<details>
<summary>Details: how header values are kept secret</summary>

* Values are treated as `api_key` is. `localcode check-jwt-key` and `/llm-doctor` print names only.
* Both take the key and each value out of what an endpoint wrote back, in the report and in `/llm-doctor`'s saved runs: a run of 12 or more of a value's characters, or the whole value when it is shorter than 12. Values under 8 characters are not looked for.
* A debug log replaces each value with `[redacted]`.
* A redirect to another host or port does not carry them, from that hop on. A URL with no port has its scheme's, so `http` to `https` on one host is a change of port.

</details>

#### Attaching a local LLM

An OpenAI-compatible local server, such as LM Studio's, is an `openai-compat` provider.

1. Load a model in LM Studio and start its local server, by default `http://localhost:1234/v1`.
2. Point `providers.local.base_url` at that address.
3. Set the profile's `model` to exactly the model name LM Studio shows.
4. Point an `agents` entry at that profile and run with `--agent`.
5. Images need nothing set. The model is shown a test image the first time a turn runs on it, and is sent images when it names the colour. Set `"vision": true` or `false` on the profile to overrule the test. See [Which models are sent images](#which-models-are-sent-images).

See [MODELS.md](MODELS.md#local-llms-over-an-openai-compatible-endpoint) for more, including remote proxies that need an API key.

| Reasoning arrives as | Handled |
|---|---|
| A `reasoning_content` or `reasoning` stream field | Shown as reasoning |
| A `<think>…</think>` block at the very start of the answer | Split off and shown as reasoning. LM Studio does this with its "separate reasoning_content" developer setting off; llama.cpp, older Ollama, and servers without a reasoning parser do it for models whose templates use think tags. |
| A `<think>` block anywhere else, or a second block after the first | Content: shown and kept as content |
| Both a field and a block at the start | The field's copy is shown; the block is dropped |

* Reasoning split off this way is never sent back to the model and left out of compaction summaries. It is logged, and drawn again after a reload, as a folded block while `fold_thinking` folds it. Reasoning kept open is not logged, and a reload removes it.
* Both clients draw the reasoning as a labelled block above the answer that folds when the answer starts (`fold_thinking`). A profile that sets `"fold_thinking": false` gets the open drawing: the reasoning above the answer in the Web UI, `thinking` on the TUI's busy line.

#### Agent fields

| Field | Meaning |
|---|---|
| `profile` | Which provider and model the agent uses. Omitted: `default_profile`. An agent with no profile and no `default_profile` stops startup; a profile name that does not exist stops startup. |
| `description` | One line shown to other agents choosing a delegate through the `Task` tool |
| `prompt` | Extra system prompt appended when running as this agent |
| `tools` | An array restricts the agent to the listed tools. An object of booleans switches named tools off instead. Omitted: every tool. Both forms on one agent stop startup. Either way the agent does not get a tool its turn hides from every agent, such as `session_read` in a sub-agent or `Task` with orchestration off. `view_image` named in the array is kept; for a model that cannot see, it refuses without sending the image. Every tool switched off is no tool. |
| `permission` | The agent's own allow/ask/deny rules, checked before the top-level block. A matching agent rule wins, over a top-level deny too. |
| `steps` | Maximum tool rounds per turn. When reached, the model is asked for a final answer without tools. `0` or unset: no limit. Negative stops startup. `maxSteps` is an alias; the two disagreeing stops startup. |

See [Combining agents](#combining-agents) for the full picture.

#### MCP server fields

Each entry under `mcp_servers` is one server. Its tools are named `mcp__<server>__<tool>`.

```json
{
  "mcp_servers": {
    "github":  { "command": "npx", "args": ["-y", "@modelcontextprotocol/server-github"], "env": { "GITHUB_TOKEN": "..." } },
    "hosted":  { "type": "http", "url": "https://example.com/mcp", "headers": { "Authorization": "Bearer ..." } },
    "legacy":  { "type": "sse", "url": "https://example.com/sse" }
  }
}
```

| Field | Transport | Meaning |
|---|---|---|
| `type` | all | `stdio` (alias `local`): a child process. `http` (alias `remote`): streamable HTTP. `sse`: the older HTTP+SSE. Unset: `http` when `url` is set, else `stdio`. SSE always needs `"type": "sse"`. |
| `command` | stdio | The program. An array (`["npx", "-y", "pkg"]`) carries the arguments too; `args` beside it stops startup. |
| `args` | stdio | Arguments |
| `env` | stdio | Variables added on top of the daemon's environment. `environment` is an alias; both on one server stop startup. |
| `cwd` | stdio | Working directory, an absolute path. Unset: the daemon's working directory. A relative path stops startup, and so does a Windows drive-relative one such as `C:tools`. |
| `url` | http, sse | `http` or `https` address |
| `headers` | http, sse | Request headers, such as `Authorization`. Cannot replace protocol headers. `mcp list` and `mcp get` print names, never values. |
| `enabled` | all | `false` keeps the server from starting |
| `timeout` | all | Milliseconds per call. Unset or `0`: no limit. Negative stops startup. |

| Situation | What happens |
|---|---|
| A tool call | Asks every time unless a rule allows it, whatever the server's annotations say. See [Fine grained permission rules](#fine-grained-permission-rules). |
| A server fails to connect | That server is skipped with a warning. The daemon starts. |
| A server does not finish connecting and listing its tools within 2 minutes, or within its `timeout` when that is longer | The same: skipped with a warning |
| A connected server's session dies | The next call reconnects once, also after the health check has found it closed |
| Two servers' tools would get the same name (server `a` with a tool `b__c`, server `a__b` with a tool `c`) | The later server's tool is skipped with a warning |
| A result with blocks other than text | Images, audio, links and embedded resources are not passed to the model. The result names what was left out. Structured content with no text beside it is passed as JSON. |
| A redirect to another host, or from `https` to `http` | The configured `headers` are not sent with it |
| A remote server sends no response headers | The call fails after 60 seconds |
| A tool whose input schema is not an object | Skipped with a warning naming the server and the tool. The server's other tools stay. |
| Bedrock and a tool name outside 1 to 64 characters of `[a-zA-Z0-9_-]` | Sent with other characters replaced by `_`, cut to fit, ended with a hash of the full name. Rules, hooks and the transcript use the original name. |
| Bedrock and a tool with no description | Sent with its name as the description |

### Managing MCP servers with `localcode mcp`

`localcode mcp` edits `mcp_servers` without starting the daemon or the TUI. A running daemon picks the change up on `/reset-mcp` or a restart.

```bash
# register a stdio MCP server, global by default in ~/.localcode/config.json
localcode mcp add github -e GITHUB_TOKEN=ghp_xxx -- npx -y @modelcontextprotocol/server-github

# register for this project only, in ./.localcode/config.json
localcode mcp add local-fs -s project -- npx -y @modelcontextprotocol/server-filesystem .

# register a remote server (streamable HTTP), with an auth header
localcode mcp add --transport http -H "Authorization: Bearer xyz" hosted https://example.com/mcp

# a server that still speaks the older HTTP+SSE protocol
localcode mcp add --transport sse legacy https://example.com/sse

# copy an existing .mcp.json entry across as raw JSON (either shape)
localcode mcp add-json weather '{"command":"node","args":["weather-server.js"],"env":{"API_KEY":"xyz"}}'

localcode mcp list          # name, scope, and a live connection test per server
localcode mcp list --no-test # just the listing, without starting anything
localcode mcp get github    # command, args, and env names (values hidden) for one server
localcode mcp remove github # unregister

# already using Claude Code? pull its MCP servers in instead of retyping them
localcode mcp import-claude
```

| Subcommand | Does |
|---|---|
| `add <name> -- <command> [args]` | Registers a stdio server |
| `add --transport http\|sse <name> <url>` | Registers a remote server |
| `add-json <name> '<json>'` | Registers from raw JSON, either shape |
| `list` (alias `ls`) | One line per server, with a connection test |
| `get <name>` | One server's full definition, header and env values hidden |
| `remove <name>` (alias `rm`) | Unregisters |
| `import-claude` | Copies Claude Code's servers in |
| `help`, `-h`, `--help`, or no subcommand | Prints the usage |

| Flag | Behavior |
|---|---|
| `-t`, `--transport` | `stdio` (the default), `http`, or `sse`. With `http`/`sse` the one positional argument after the name is the URL. |
| `-e`, `--env KEY=VALUE` | Repeatable. stdio servers only. |
| `-H`, `--header "Key: Value"` | Repeatable. Remote servers only. For authentication headers. |
| `-s`, `--scope` | `global` (`~/.localcode/config.json`, the default) or `project` (`./.localcode/config.json`, in the current directory) |
| `--` | Everything after it is the command and its arguments. Always use it, so flags meant for the server, such as `-y`, are not read by `localcode mcp`. |
| `remove` without `-s` | Removes the entry from the scope that has it. A name in both scopes: nothing is deleted, and an ambiguity error asks for `-s global` or `-s project`. |

The commands change only `mcp_servers`. Hand edits still work.

#### `mcp list` tests each connection

`localcode mcp list` starts or connects to every server, completes the MCP handshake, lists tools, and prints one line per server.

```
github         global    ok (26 tools)
hosted         global    ok (4 tools)
local-fs       project   ok (11 tools)
weather        project   failed: connect (node): fork/exec node: no such file or directory

1 of 4 server(s) failed to connect.
```

* Each check times out after 20 seconds.
* A failed connection is a status line, not a command failure: the exit code is 0.
* The output leaves out config paths, commands, URLs, environment keys and header keys. `localcode mcp get <name>` shows the definition.
* `--no-test` (alias `--no-connect`) lists the registrations without starting or connecting to anything.

#### Importing from Claude Code

`localcode mcp import-claude` copies servers from the project's `./.mcp.json`, the global `~/.claude.json`, and that file's block for the current project.

```bash
localcode mcp import-claude                  # into ~/.localcode/config.json (global, the default)
localcode mcp import-claude -s project       # into ./.localcode/config.json instead
localcode mcp import-claude --skip-existing  # leave servers that already exist under that name alone
```

* Read in this order, the later winning for a name: `./.mcp.json`, then `~/.claude.json`'s global `mcpServers`, then its block for the current project. A global `~/.claude.json` entry therefore replaces a `./.mcp.json` entry of the same name.
* Local and remote fields are copied without conversion: `type`, `url`, `headers`, `command`, `args`, `env`.
* By default an existing name is overwritten. `--skip-existing` keeps it.
* An entry with neither a command nor a URL is reported by name and skipped.

### Fine grained permission rules

`permission` in config.json maps a tool to `allow`, `ask` or `deny`. A rule overrides the tool's built-in default. A `deny` holds against every switch.

Defaults with no rules:

| Tool | Default |
|---|---|
| `read_file`, `view_image`, `glob`, `grep` | Runs. A path outside the workspace asks; see [Leaving the project](#leaving-the-project). |
| `write_file`, `edit` | Asks. A write into `.git` asks every time. |
| `bash` | Asks, except `git` and `git *`, which run unless the line uses a form listed under [The Git guard](#the-git-guard) |
| `check`, `Skill`, `Task`, `TaskBackground`, `TaskCollect`, `Answer`, `Verdict`, `session_read`, `update_plan`, `ask_user`, `memory_read`, `memory_search`, `Command` | Runs |
| `memory_save`, `memory_forget` | Runs in `session` and `project` scope. Asks in `user` scope. |
| `Orchestrate`, `Schedule`, `Debate` | Asks |
| `browser` | Runs. Opening a file outside the workspace asks the `read_file` question; a `read_file` deny rule refuses it. |
| `ssh`, `powershell`, `rdp` | The call runs, and the tool asks inside: for connecting, each command, and typed input. See [What each pattern matches](#what-each-pattern-matches). |
| MCP tools (`mcp__<server>__<tool>`) | Asks |
| With Smart Agent on: `read_file`, `view_image`, `write_file`, `edit` on a credential path (`.env`, `*.pem`, `*.key`, `id_rsa`, `.ssh/`, `.aws/credentials`, `.npmrc` and similar) | Denied, unless one of your rules matches the call (a `*` rule included) |

```json
{
  "permission": {
    "bash": [
      { "match": "*",     "decision": "ask" },
      { "match": "git *", "decision": "allow" },
      { "match": "rm *",  "decision": "deny" }
    ],
    "read_file": "allow",
    "*": "ask"
  }
}
```

In this example `git status` matches `*` (ask) and `git *` (allow); allow wins because it comes later. `rm -rf x` matches `*` and `rm *`, so deny wins. `"*": "ask"` makes every tool without a rule of its own ask.

| Rule form | Example | Behavior |
|---|---|---|
| String | `"read_file": "allow"` | Every call of that tool |
| Array | `[{"match": "*", "decision": "allow"}, {"match": "git push*", "decision": "ask"}]` | Checked in order. **The last matching rule wins**, so the broad rule goes first. |
| Object of patterns (opencode) | `"edit": {"*": "deny", "src/*.go": "allow"}` | The same as an array, in file order. The last match wins, so the broad pattern goes first. |
| One string for the whole block | `"permission": "ask"` | The same as `{"*": "ask"}` |
| `"literal": true` on an array rule | `{"match": "/proj/a*b", "decision": "allow", "literal": true}` | Matches only a subject equal to `match`, with no wildcards |

Permission keys, and what each covers:

| Key | Covers |
|---|---|
| A tool name: `bash`, `read_file`, `browser` ... | That tool only |
| A rule name: `ssh_connect`, `ssh_input`, `powershell_input`, `rdp_connect`, `rdp_input`, `apps_input` | One question a tool asks. See the next table. |
| `mcp__<server>__<tool>` | That MCP tool |
| `mcp__` with `*` or `?` in it | Every MCP tool the pattern matches: `"mcp__github__*"` one server's tools, `"mcp__*"` every MCP tool |
| `edit` | `edit` and `write_file` |
| `read` | `read_file` and `view_image` |
| `task` | `Task`, `TaskBackground`, `TaskCollect` |
| `skill`, `bash`, `glob`, `grep` | `Skill`, `bash`, `glob`, `grep` |
| `*` | Any tool, when no key above matched |
| `webfetch`, `websearch`, `todowrite`, `question`, `lsp`, `doom_loop`, `external_directory`, `list` | Accepted for opencode files. No effect: localcode has no such tool. |
| Anything else | Stops startup, with the list of accepted keys |

Order within one permission block, first match wins:
1. The tool's exact name.
2. `mcp__` pattern keys that match an MCP tool. Several matching: the strictest decision (`deny`, then `ask`, then `allow`).
3. Alias keys that cover the tool. Several matching: the strictest decision.
4. `*`.

The running agent's own `permission` block is checked first, in the same order. Then the top-level block. Then, with Smart Agent on, the credential-path guard. Then the built-in `git` rule, then the tool's default.

```json
{
  "permission": {
    "mcp__github__*": "allow",
    "mcp__github__delete_repository": "deny"
  }
}
```

Every tool of the `github` server runs unasked, except `delete_repository`, which its exact name denies. Other servers' tools still ask.

* Patterns do not narrow each other. Add `"mcp__*": "ask"` to the block above and a GitHub tool matches both patterns, so the strictest, `ask`, wins. Name exceptions by exact tool name instead.
* A key without `*` or `?` is an exact tool name: `mcp__github__create_issue` covers that tool only.

#### What each pattern matches

A pattern is a glob: `*` matches any run of characters, `/` included, and `?` exactly one. A backslash is an ordinary character. Matching is case-sensitive, except for `powershell` rules.

| Key | The subject a pattern is matched against |
|---|---|
| `bash` | Each command of the line, as written and with its quotes removed. See [How a bash line is checked](#how-a-bash-line-is-checked). |
| `read_file`, `view_image`, `write_file`, `edit` | The file path as the model wrote it |
| `glob` | The fixed directory part of the pattern |
| `grep` | The search path; `.` when none is given |
| `check` | The configured `verify_command` |
| `Debate` | `<reviewers>: <task summary>` |
| `Schedule` | `<time as written>: <prompt summary>` |
| `memory_save`, `memory_forget` | `<scope>:<name>`, such as `user:prefers-tabs`. The name is normalized as the note's file name is, so the rule also matches `Prefers_Tabs` and `prefers-tabs.md`. A `memory_forget` without a scope is matched as `project`. |
| `browser` | The address of a `navigate`, normalized as the browser opens it. Other actions have no subject. A `deny` rule also refuses any action on a page whose address it matches, for every agent. |
| `ssh` | A command `run` sends, checked as a shell line. It is split as bash splits it only when the remote shell is an integrated bash or zsh; otherwise an allow becomes ask. A grant covers the command on every host. |
| `ssh_connect` | Where a connection goes: `<alias> user@host:port via <jump>,<jump>`, the alias only when it differs from the host, `via` only with jump hosts. A deny also keeps the model out of a terminal the person opened to that host. |
| `ssh_input`, `powershell_input` | `type <text>` (ending in a line break when Enter is sent) or `key <keys>`. Asked every time unless a rule answers. |
| `powershell` | A command `run` sends. Matched in any case. Never split as bash: an allow that would need the split is asked. |
| `rdp_connect` | `user@host:port`, or `host:port` with no user named. Matched in any case, so `*prod*` covers `DB-PROD-1`. |
| `rdp_input` | The connection's `host:port`, matched in any case. Clicks, keys and text are asked about by where they go; screenshots are not asked. |
| `apps_input` | `<program> <action> [text]`, such as `notepad.exe click` or `msedge.exe type hello`. Matched in any case, so `TextEdit *` and `WINWORD.EXE *` cover those programs. A deny also refuses connecting and reading that program's windows, and `list` gives no title for them. |
| Every other tool, and MCP tools | No subject. Use a flat decision, or a `*` pattern. |

A rule under the `"*"` key matches a tool's subject as that tool's own key does: in any case for the four tools above that say so.

<details>
<summary>Details: decisions, rule-only keys, older rules</summary>

* A decision must be exactly `allow`, `ask` or `deny`: spelling, case and padding count. Anything else fails the config load, so the daemon does not start. The rule-adding endpoint rejects it, and the tool registry denies a call that somehow reaches it.
* `ssh_connect`, `ssh_input`, `powershell_input`, `rdp_connect`, `rdp_input` and `apps_input` name no tool of their own. They are the questions the `ssh`, `powershell`, `rdp` and `apps` tools ask, so a rule can answer each apart from the others.
* For `powershell`, when a deny rule is set for `powershell` and a line is more than one plain command, the line is asked every time, even with prompts skipped.
* A `bash` rule's glob is matched against the command as written and with its quoting removed. A literal rule is compared with the command as written only.
* A hook `matcher` is a regular expression (`mcp__github__.*`), not a glob. See [Hooks](#hooks).
* A rule written by an older build for a subject with `*` or `?` has no `literal` flag and is a glob. Review such rules in the Permissions window.

</details>

#### What Always allow writes

**Always allow** writes a rule to config.json. For most programs it generalizes to the program: approving `cargo test` writes `cargo *`.

| Approved | Rule written |
|---|---|
| A `bash` command whose program is on neither list below | `<program> *` |
| A one-word command, such as `ls` | That word, exactly |
| A command whose program name contains `*` or `?` | The whole command, as a literal rule |
| Interpreters and shells: `sh`, `bash`, `python3`, `node`, `perl`, `ruby`, `powershell`, `cmd`, `env`, `xargs`, `Start-Process`, `Invoke-Expression`, `Start-Job`, `Import-Module`, `.` (dot-sourcing), `schtasks`, `wmic`, `forfiles`, `msiexec`, `Invoke-Item` | The exact command. `python3 *` would be permission to run any code written later. |
| Privilege and destructive commands: `sudo`, `su`, `doas`, `rm`, `dd`, `shred`, `chmod`, `chown`, `kill`, `del`, `erase`, `rd`, `format`, `Remove-Item`, `icacls`, `taskkill`, `Stop-Process`, `reg`, `sc`, `net`, `shutdown`, `robocopy`, `vssadmin`, `cipher` | The exact command. `rm -rf build` and `rm -rf ~` are one rule apart under `rm *`. |
| A file path, or any other subject | The exact subject. One containing `*` or `?` is written as a literal rule. |
| A tool with no subject (MCP tools, `Orchestrate` ...) | `*` for that tool |

* The two lists are not exhaustive. A program on neither generalizes to `<program> *`, so answer **Allow once** for a command whose argument is the whole question.
* On Windows the privilege list also has registry, service, firewall, boot and Defender commands, among them `Set-ItemProperty`, `Set-Item`, `New-Service`, `Stop-Service`, `netsh`, `Set-NetFirewallProfile`, `bcdedit` and `Set-MpPreference`.
* **Always allow** stays available for both lists: a repeated `rm -rf build` stops asking.
* The lists are matched against the program's base name, without case or the extensions `.exe`, `.com`, `.bat`, `.cmd`. `/usr/bin/sudo` and `sudo`, or `format.com` and `format`, are the same answer.
* For bash a literal subject is the command as approved, quotes included: approving `rm "a*b"` does not allow `rm a*b`.
* The Permissions window marks a literal rule `(exact)`. Removing a rule there removes both kinds with the same match and decision.
* A rule can be written with `"literal": true` by hand. A rule without it is a glob.

#### How a tool call is decided

```mermaid
flowchart TD
  A[Tool call] --> H{pre_tool_use hook blocks?}
  H -- yes --> R[Refused]
  H -- no --> D["Rules: agent block, top-level block,<br/>Smart Agent guard, built-in, tool default"]
  D --> X{deny?}
  X -- yes --> R
  X -- no --> B{"Path outside the workspace,<br/>outside switch off?"}
  B -- yes --> SA{skip_all?}
  SA -- yes --> RUN[Runs]
  SA -- no --> BQ[Boundary question]
  B -- no --> G{"Write into .git?"}
  G -- "yes, becomes ask" --> SK
  G -- no --> AK{ask?}
  AK -- no --> RUN
  AK -- yes --> SK{"skip_tools or skip_all?"}
  SK -- yes --> RUN
  SK -- no --> SG{"Covered by a session grant?"}
  SG -- yes --> RUN
  SG -- no --> P[Permission prompt]
```

* A hook that allows does not skip the rules. A `pre_tool_use` hook can only block.
* A `deny` from any rule is final. No switch and no session grant reaches past it.
* The workspace boundary asks whatever the rules said: a rule that allows `write_file` everywhere is about this project. `read_outside` or `write_outside` (or a directory approved at an earlier boundary question) lets the path through.
* A write into `.git` becomes an ask whatever the rules said. An answer covers that one write, and no session grant covers it. Outside the project it is asked as a plain question, not a boundary one.
* `skip_tools` stops at the workspace edge. Only `skip_all` crosses it.

<details>
<summary>Details: skip_permissions in config.json, unattended turns, the PowerShell exception</summary>

* `skip_permissions: true` in config.json is the default of `skip_all` and nothing more. A conversation that turned its own `skip_all` off is asked as if the default were off. A background task or scheduled run follows the conversation that started it.
* In an unattended turn (a scheduled run) a question nobody answers is refused after 5 minutes. See [Scheduled tasks](#scheduled-tasks).
* A `powershell` line asked because a deny rule cannot be held to it is asked even with `skip_tools` or `skip_all` on.
* The question shows which rule a session or always answer would write.

</details>

#### The four switches

Four switches belong to each conversation. config.json holds their defaults for a conversation that has not set them.

| Switch | Command | Default key | Allows without asking |
|---|---|---|---|
| `skip_all` | `/permission-skip-all` | `skip_permissions` | Everything, the workspace boundary included |
| `skip_tools` | `/permission-skip-tools` | `skip_tool_permissions` | Every tool prompt, and **not** a path that leaves the workspace |
| `read_outside` | `/read-outside` | `read_outside_workspace` | Reading outside the workspace (`read_file`, `view_image`, `grep`, `glob`) |
| `write_outside` | `/write-outside` | `write_outside_workspace` | Writing outside the workspace (`write_file`, `edit`) |

* Each command takes `on` (or `true`, `yes`), `off` (or `false`, `no`), or nothing to flip it. `/read-outside mem-clear` and `/write-outside mem-clear` forget the directories approved at a prompt, and leave the switch alone.
* The commands and the Permissions window save the change with the conversation, not in config.json.
* A background task follows its parent conversation's current switches, unless it set its own.
* Use `skip_tools` to stop tool prompts and keep the workspace-boundary prompts.

```json
{
  "skip_permissions": false,
  "skip_tool_permissions": false,
  "read_outside_workspace": false,
  "write_outside_workspace": false
}
```

> `skip_all` allows file writes and shell commands anywhere on the machine without confirmation. Use it only inside an acceptable isolation boundary. Explicit `deny` rules remain effective.

```json
{
  "skip_permissions": true,
  "permission": { "bash": [{ "match": "rm *", "decision": "deny" }] }
}
```

A `deny` also blocks tools that never needed confirmation. This blocks reading `.env` files and leaves every other read alone:

```json
{ "read_file": [{ "match": "*", "decision": "allow" }, { "match": "*.env", "decision": "deny" }] }
```

#### How a bash line is checked

A `bash` line is split into commands, and every command must be allowed for the line to run unasked. Any `deny` rejects the whole line.

| Step | Rule |
|---|---|
| Split | At unquoted `&&`, `\|\|`, `;`, `\|`, `&` and newlines. A quoted or backslash-escaped separator stays part of its command. |
| Each command | Matched as written and with its quoting removed. Deny needs one reading; allow needs both. |
| Unsafe forms | `$(...)`, `` `...` ``, `<(...)`, `>(...)`, `>`, `>>`, an unquoted `(`, and Git's command-execution forms are asked even when a rule allows the command |
| Non-POSIX shell | An allow decided by splitting becomes ask. Deny still applies. See [Naming the shell](#naming-the-shell). |

* With `skip_all` or `skip_tools` on, a line whose every command resolves to `allow` runs with an unsafe form in it.
* A matched `deny` rejects the line even with `skip_all` or `skip_permissions`, within the deny-reach limits below.
* For an unsafe form, **Allow for session** covers only the answered line. A broader session grant does not cover another such line. A stored **Always allow** rule does not bypass the check.
* In zsh, unquoted parentheses in a word are glob qualifiers that run code, such as `*(e:'...')`. In other POSIX shells they start subshells or extglobs.

<details>
<summary>Details: deny reach, extra splits, what deny cannot see</summary>

A deny also checks:
* The text after leading shell control words and assignments.
* Recognized wrappers. The list is `denyReachWrappers` in [internal/config/deny_reach.go](../internal/config/deny_reach.go); common entries include `command`, `exec`, `nohup`, `sudo`, `env`, `timeout`, `nice` and `xargs`. After a wrapper every later word is tried as the start of a command, so `xargs echo rm -rf x` is denied by `rm *`.
* The `-c` string of `sh`, `bash`, `zsh`, `dash`, `ksh`, `mksh`, `ash` and `su` (after a `--` too), `env -S`, `watch`, `eval`, and `find` execution actions.
* A `$'...'` string decoded as bash decodes it: `$'rm' -rf x` is `rm -rf x`.
* A command `xargs` runs, checked as if it had arguments.
* Command and process substitution bodies outside single quotes.
* A command word by its program's base name: `/bin/rm -rf x` and `RM -rf x` are denied by `rm *`.
* Nested command strings and substitution bodies, through four levels.

These checks only add denies. An allow still depends on the command's own text.

Deny reach does not see a command from:
* A command built at run time, such as `$CMD` or `$(echo rm)`.
* A function or alias defined earlier.
* A script file.
* An interpreter's own code, such as `python -c`.
* A wrapper outside the recognized list.
* A command git runs for an alias or configuration (`git -c alias.x='!rm -rf x' x`). The Git guard asks for these, and `skip_all` allows them.

A line is split once more for each other way a shell can read its quotes, and the commands of every split are checked:

| Construct in the line | Extra split |
|---|---|
| A backslash at the end of a line | The line joined to the next, as the shell joins it before it reads quotes |
| `$'...'` | A backslash escapes the next character inside it, `'` included, as in bash and zsh |
| `#` or `<<` outside quotes | Quotes and backslashes are ordinary characters, as in a comment or a here-document body |
| `${`, `$(`, a backtick, `<(`, `>(` or `$[`, quoted or not | The same: quotes start over inside these, so the plain reading can pair them wrongly |

So `git log $'\'' && rm -rf ~`, `git log "${x:-"'"}" ; rm -rf ~` and `git status # '` followed by a command on the next line are asked, not allowed by the built-in `git *` rule.

The cost falls on a line with one of the last two constructs and also a quoted separator or a quoted `(`, such as `git log --grep "a; b" # note` or `git commit -m "fix(ui): ${MSG}"`:
* The line is asked. **Allow for session** covers that same line again, and no other line like it.
* A `deny` rule can match the text after a quoted separator. Under a `deny` for `rm *`, `git commit -m "a; rm b" # note` is denied.

</details>

#### The Git guard

Ordinary `git` commands run without asking. The forms below run another program, and are asked even when a rule allows `git`.

| Asked | Forms |
|---|---|
| Global options | `-c` with a key outside the safe list below, `--config-env`, `--exec-path=<dir>` |
| Expanded words | A word the shell expands (`$VAR`, `"$VAR"`, `*`, `?`, `[`, `{a,b}`) among git's own options, their values or the subcommand |
| `config` | Writes, and invocations without a recognized read |
| Subcommands | `filter-branch`, `filter-repo`, `difftool`, `mergetool`, `send-email`, `instaweb`, `daemon`, `hook`, `remote-ext`, `merge-index`, `for-each-repo`, `svn` |
| Run a command | `submodule foreach` (also `submodule--helper foreach`), `bisect run`, `rebase --exec` or `-x`, `grep --open-files-in-pager` or `-O` |
| Clone and init | `clone --upload-pack`, `--config`, `--template`, `-u`, `-c`; `init --template` |
| Remote programs | `fetch`, `pull`, `ls-remote` with `--upload-pack`; `ls-remote -u` where git has it; `push` or `send-pack` with `--receive-pack` or `--exec`; `fetch-pack` with `--upload-pack` or `--exec`; `archive --exec` |
| Spellings | Abbreviated long options (`--exe=`) and bundled short options (`-qx`) for the options above |
| Expanded words after a subcommand | Anywhere after `config`, `submodule`, `bisect`, and the subcommands from `rebase` through `archive`: a glob can expand to a file named `--exec=cmd`. For `grep`, a word after a `--` that follows an operand is a path and is not checked, so `git grep -n foo -- *.go` runs. |
| Case | A subcommand in any case: on a case-insensitive file system `git Submodule` runs `git-submodule` |

* Safe `-c` keys: `user.name`, `user.email`, `core.quotepath`, `init.defaultbranch`, `commit.gpgsign`, `pull.rebase`, `pull.ff`, every `color.` key, and `advice.<name>` with no further dot. A key that names a program, such as `core.editor` or `core.pager`, is asked. Keys are compared without case.
* Bare `git --exec-path` runs.
* Recognized `config` reads: `--get`, `--get-all`, `--get-regexp`, `--get-urlmatch`, `--list`, `-l`, the `get` and `list` subcommands, and a name with no value (`git config user.name`). A write in the same invocation is still asked.
* The built-in rule allows no wrapper: `nohup git` or `time git` is decided by a rule for the wrapper.

<details>
<summary>Details: what the Git guard does not inspect</summary>

* Repository configuration and hooks written by a bash command a rule allows (`cp hook .git/hooks/pre-commit` under a `cp *` rule), or there before the session. A redirect into `.git` is asked like any redirect.
* Hooks git runs from outside `.git`: a `core.hooksPath` directory in the project (husky's `.husky`), a `.git/hooks` that is a symlink into the project, and the files a hook manager reads (`.pre-commit-config.yaml`, `lefthook.yml`). A write to one of them runs on the next allowed `git commit`, `git checkout`, `git merge`, `git rebase` or `git push`. To be asked before git can run a hook, write `bash` rules that ask for `git *` and then allow subcommands to run unasked, such as `git status*`, `git diff*`, `git log*` and `git show*`. The last matching rule wins, and a line with git's own options before the subcommand (`git -C . commit`) matches only `git *`.
* A git directory under another name: a bare repository (`HEAD`, `config`, `objects`, `refs`) the model writes and then names with `-C` or `--git-dir`, one set apart with `--separate-git-dir`, or the bare repository a worktree shares (`git worktree add` run in `proj.git`). Outside the project the workspace boundary asks about a write there, and "allow writes in this directory" for it covers it.
* A hard link to a file in `.git`, made before the session or by a bash command a rule allows.
* git's system configuration (`/etc/gitconfig`, and on Windows `C:\ProgramData\Git\config` and the one in the Git installation). Writing it usually needs administrator rights.
* A file git's configuration includes (`include.path`, `includeIf`), such as a shared `../.gitconfig` or `~/.gitconfig.local`.
* git's user configuration spelled with another Unicode normalization of an accented letter in its path, which APFS treats as the same name.
* Configuration and hooks in another repository selected by `-C`, `--git-dir` or `--work-tree`.
* Existing aliases and `git-<name>` programs on PATH.
* Configured diff and merge drivers, including `--ext-diff` and `--textconv`.
* Editors and pagers selected by configuration.
* File output options such as `--output`.
* External merge strategies selected by `git merge -s <name>`.

</details>

#### Writes into `.git`

A `write_file` or `edit` into a `.git` directory, to a `.git` file, or to git's per-user configuration is asked even when a rule allows the write. git runs what its configuration and hooks name: `core.fsmonitor` written into `.git/config` runs on the next `git status`.

* git's per-user configuration is `~/.gitconfig`, the file `GIT_CONFIG_GLOBAL` names, and everything in `$XDG_CONFIG_HOME/git` (`~/.config/git` when unset). git reads it in every repository.
* The question is asked for each write. It offers no "for the session" or "always".
* Inside the project, `skip_tools` and `skip_all` allow the write, since bash runs any command unasked under either. Outside it, `skip_all` allows it, and `skip_tools` does once writing outside the project is allowed.
* Reading `.git` is not affected.

<details>
<summary>Details: how the path is judged</summary>

* The path is judged after `..` is taken off its text, and again where its symlinks lead. The question names where the write lands, which a link can hide.
* A path whose physical location cannot be worked out is judged by its text: a symlink loop, a Windows junction, or a link the kernel follows whose expansion is longer than the path limit. The workspace boundary asks about it as outside the project. When writing outside the project is allowed the boundary does not ask, so the write is asked as a `.git` write, each time.
* A component is `.git` in any case and in the spellings Windows and HFS+ read as `.git`: `.git.`, `.git::$INDEX_ALLOCATION`, `GIT~1`, and `.g` + U+200C + `it`.
* Outside the project the question is a plain one. "Allow writes in this directory" for another project does not cover its `.git`.
* A remembered answer is kept by how a path is spelled, and a file approved earlier can be replaced by a link into `.git`: git's own allowed commands (`hash-object`, `update-index`, `checkout`) can check one out. That is why no answer here is remembered.
* Every file tool takes `..` and trailing separators off a path's text before using it, an absolute path as a relative one: `/proj/link/../x` is `/proj/x`, wherever `link` points. The workspace boundary and the `.git` check judge that same path. The glob tool judges its pattern the same way, so `/proj/*/../../secret/*` is a question about `/secret`.

</details>

### Answering a permission prompt: once, this session, or always

A tool prompt offers four answers. A workspace-boundary prompt offers the answers in [Leaving the project](#leaving-the-project). A write into `.git` offers only **Allow once** and **Deny** (`y` and `n`), and says it is asked every time.

![The permission request dialog for a bash command, with the buttons Deny, Allow for session, Always allow and Allow once marked A to D](img/usage-permission-request.png)

| | Web UI button | TUI key | Effect |
|---|---|---|---|
| A | **Deny** | `n` | Refuses this call. Asks again next time. |
| B | **Allow for session** | `s` | Approves this call and later matching calls for the life of the conversation. Nothing is written to config.json. Survives a restart. |
| C | **Always allow** | `a` (shown only when available) | Everything **Allow for session** does, plus a rule written to config.json that later conversations apply. See [What Always allow writes](#what-always-allow-writes). |
| D | **Allow once** | `y` | Approves exactly this call. Asks again next time. |

* TUI: the keys answer only while the prompt box is empty; while you type they are ordinary letters, and a line says so. Enter with a request pending shows a one-time hint.
* Web UI: the prompt box is locked while the dialog is open.
* **Always allow** writes to the `--config` file, or `~/.localcode/config.json` when none. It never writes the project file. Only the `permission` key changes. Without a writable config file the answer is not offered.
* Session grants are forgotten when the conversation is deleted. A daemon restart keeps them: they are rebuilt from the conversation's log at the next permission check. **Always allow** rules live in config.json and survive both.

Grant scope for **Allow for session** and **Always allow**:

| Tool | What the grant covers |
|---|---|
| `bash` | The answered line, as it stands, pipes and redirects included. Another line runs on the grants only when each of its commands is covered, as written and with its quoting removed. A line with a substitution (`$(`, a backtick), an unquoted parenthesis, a redirect or a Git command-execution form is asked unless it is the answered line. Under a shell that is not POSIX, only a line of letters, digits, spaces and ``-_./\:=,+~"'*?@`` is covered that way. |
| `bash` program | The rule from [What Always allow writes](#what-always-allow-writes): `npm test` grants `npm *`; interpreters and destructive commands grant the exact command |
| Files and MCP tools | The exact subject. A subject with `*` or `?` is stored as a literal rule. |

The prompt shows the pattern a grant would write.

Identical requests waiting at once take one answer. An `Orchestrate` fanout runs up to four agents at once, each in its own session, and four of them can ask the same thing. Both clients show one request at a time, oldest first, with the count of the others.

| Client | One answer for all identical requests |
|---|---|
| TUI | A line under the keys names the upper-case keys and the count, for example `Y N S A: the same answer for this and the 3 identical requests waiting`. `Y`, `N`, `S`, `A` and, on a boundary prompt, `D` give that answer to the one on screen and to each identical one. With none waiting, an upper-case letter is an ordinary letter. |
| Web UI | **Give the same answer to the 3 identical requests waiting**, with a check box. Checked, the button pressed answers each of them. The box is unchecked each time a request comes up. |

<details>
<summary>Details: identical requests, background tasks, how a question is shown, failed answers, stale questions</summary>

Identical requests:
* **Identical** means the same tool, the same text shown, the same rule a grant would write, and for a boundary prompt the same directory and workspace. The daemon puts a key with these in each request. Which agent asked is not part of it.
* Each request is answered by its own id, as if answered on its own. **Allow for session** is granted to each asking session, not to the conversation that shows them. An answer that fails puts that request back.
* Only requests already waiting are answered. One that arrives after the answer is asked as usual.

Background tasks:
* A background task's question is mirrored into the conversation that started it, prefixed `[background task <id>]`.
* An answer to it belongs to the task. **Allow for session** and the directory answers leave your conversation ungranted, so it asks again for the same command. **Always allow** is the exception: its config.json rule covers every session.
* Stopping or finishing the conversation's turn leaves such a question on screen in both clients, since the task goes on and still waits on it.

How a question is shown:
* `Schedule`, `Debate` and `memory_save` show the whole prompt, task or note, up to 8,000 characters. Past that the prompt says how many characters it leaves out. `memory_save` also shows the line the note is listed under in `MEMORY.md`, which later sessions load.
* Characters a terminal or a browser acts on, or draws as nothing, are shown as escapes (`\r`, `\x1b`, `\u202e`): control characters, bidirectional and zero-width marks, variation selectors, and the other characters Unicode calls default-ignorable, such as the Hangul fillers. Line breaks and tabs are kept. This covers every field the prompt draws: the question, the directory and workspace of a boundary prompt, and the rule a grant would write.
* The Web UI keeps the line breaks and wraps a long line inside the box, which scrolls.
* In the TUI, a question with a line break, or one wider than 80 columns, is written whole into the transcript above, where it scrolls and wraps. The permission line shows its start, cut to 80 columns, and says on a line of its own that the rest is in the transcript. The permission line wraps to the terminal's width, and the transcript gives up the rows it needs, so the keys stay on screen. The rule **Always allow** would write is drawn on one line, its line breaks and tabs as escapes, cut at 120 characters. The keys are the question's last lines, with `y` and `n` last of all. On a terminal too short for all of it, the transcript and the prompt box give way first, then the rule is left out of the keys, then the question's first lines are cut, saying so. While a permission question is on screen, the model's own question and an error are shown as their first line. A terminal of nine rows or more always shows the keys.
* `Orchestrate` summarizes its plan: the first line of the goal, the stages, the agents and the limits. It does not show each stage's prompt. `browser` names the action and, for `navigate`, the address; it does not show the text a `type` call types.

Failed answers:
* An answer that fails to reach the daemon puts its question back, behind any question already on screen, and the error is shown. The Web UI locks the prompt box again.
* A question does not come back when it was answered in another window meanwhile, when the daemon says it is not waiting on it (a question a stopped daemon left in the log), or when its turn was declared lost.

Stale questions:
* A question nobody can answer any more is not shown when a conversation is opened. The daemon replays the conversation's log to each client that opens it, and marks each permission question and model question that it is not waiting on and that nothing later in the log answers. Such a question was left open by a daemon that stopped while asking, or was copied into a fork.
* During an in-place update, the new localcode also marks a question the previous one is still asking, since an answer sent to the new one cannot reach it.
* Both clients skip a marked question: the TUI shows no prompt, and the Web UI opens no dialog and does not take the next message as an answer.
* A client still showing such a question from before a restart puts it away when its stream reconnects: the daemon tells a resuming stream which questions at or before its resume point nobody is waiting on. The Web UI also puts one away when you load the whole conversation and the marked copy arrives.
* The Web UI transcript keeps the model's question, with `(left unanswered)` in place of the reply hint. A background task's window shows `permission left unanswered` in place of `waiting for permission`.
* A question asked after the client opened the conversation arrives live and is shown. The log itself is not changed.

</details>

### Viewing and changing permission settings without waiting for a prompt

Click the permission pill in the Web UI or the desktop window status strip. The **Permissions** window opens for the conversation you are in.

![The Permissions window: the two skip switches, the two outside-this-project switches, and the rules list with tool, match pattern and decision fields](img/usage-permissions-window.png)

| Pill text | Meaning |
|---|---|
| `permissions: skip` | `skip_all` is on in this conversation |
| `permissions: tools skipped` | `skip_tools` is on |
| `permissions: ask (N rules)` | Neither; N rules are in `permission` |
| `permissions: ask` | Neither, and no rules |

| Part of the window | Does | Saved to |
|---|---|---|
| The two skip switches | `skip_all` and `skip_tools` for this conversation | The conversation |
| **Outside this project** switches | `read_outside` and `write_outside` for this conversation | The conversation |
| Approved directories | One row for reading and one for writing, each listing the directories this conversation approved, with a **forget** button that forgets every directory in that row (the same as `/read-outside mem-clear` or `/write-outside mem-clear`) | The conversation |
| **Rules** | Every rule in `permission`, each with a remove button. Built-in defaults such as the `git` rule are not listed. | config.json, the same file **Always allow** writes |
| Tool, match pattern, decision, **Add** | Adds a rule | config.json |

* A note says the four switches apply to this conversation and take their defaults from config.json. A switch whose value came from the conversation that started this one says so.
* Changes apply on the next tool call.
* Without a config file to write, the rule controls are disabled and the window says why.
* A rule the daemon applied and could not save is listed under the rules with a warning until it is saved.
* TUI: `/permission-skip-all`, `/permission-skip-tools`, `/read-outside` and `/write-outside` set the switches. Rules are changed in config.json (restart to apply) or by **Always allow**.

<details>
<summary>Details: order of changes, several windows</summary>

* The four switches and the **forget** buttons are sent one change at a time, in the order you make them, so the answer to an earlier change is not drawn over the answer to a later one.
* A change that reaches the window as an announcement (another window, a `/read-outside` typed at a prompt, an "allow anywhere" answer) is not ordered against them: an answer slow to arrive can still be drawn over it, until the next change or until you open the conversation again.
* A change belongs to the conversation it was made in. It is sent there even if you switch conversations first, and its answer is not drawn in another conversation.
* A switch the daemon could not change is said under the window until a later change of that switch is taken, or the window is opened again.

</details>

### Switching the workspace directory

Each conversation has its own workspace: relative file paths and shell commands resolve from it. Change it without restarting.

| Where | How |
|---|---|
| Web UI | Click the workspace path in the header. The **Workspace** dialog opens: type or paste a path, then **Save** or **Enter**. |
| Desktop window | The same dialog, plus **Browse…**, which opens the system folder picker and fills the field. **Save** still applies it. |
| Desktop window | The folder icon opens the current workspace in Explorer or Finder |
| Any client | `/workspace <path>`. `/workspace` alone shows the current one. |

| Path | Accepted |
|---|---|
| Absolute | Yes, when it is an existing directory |
| `~` or `~/...` | Yes, in the home directory |
| Relative | Resolved against the directory the daemon started in |
| A file, or a path that does not exist | Refused, with the reason |

**Limits**
* Refused while this conversation has a turn running. **Stop those turns and switch** in the dialog stops that turn and tries again. Turns in other conversations do not block the change.
* **Browse…** and the folder icon exist only in the desktop window, where the daemon and the screen share a machine.

<details>
<summary>Details: what moves with the workspace, and what does not</summary>

* Reopening a conversation restores its recorded workspace.
* Delegated tasks take the parent's workspace when they start: `Task`, `TaskBackground`, tasks API calls and nested delegation. A later move of the parent does not affect a running task.
* Custom-command `@file`, command substitutions and hooks use the conversation's workspace.
* The system prompt is rebuilt each turn with the current workspace. Absolute paths and `cd` prefixes from earlier turns stay in the history as written; check a command that names an earlier absolute path before approving it.
* A move does not reload skills or custom commands, and does not re-read config.json: project skills and commands stay those of the daemon's start directory. See [Where skills, commands and global rules are read from](#where-skills-commands-and-global-rules-are-read-from).
* The workspace boundary checks file-tool paths, not shell semantics. A `write_file` to the old workspace asks. A shell command such as `cd /old && touch x` is governed only by the bash rules.
* A request with no conversation (`POST /api/workspace` without `session_id`) changes the default for new conversations and for conversations without a recorded workspace.

</details>

### Hooks

Hooks run shell commands at lifecycle events. A hook on a blocking event can stop the action.

```json
{
  "hooks": {
    "pre_tool_use": [
      { "matcher": "bash", "command": "echo \"$STDIN\" | jq -e '.tool_input.command | test(\"rm -rf\") | not' >/dev/null || (echo blocked >&2; exit 2)" },
      { "matcher": "bash", "command": "./scripts/scan-for-secrets.sh", "timeout": 120, "fail_closed": true }
    ],
    "post_tool_use": [
      { "command": "cat >> /tmp/tool-log.jsonl" }
    ],
    "user_prompt_submit": [{ "command": "..." }],
    "stop": [{ "command": "..." }],
    "session_start": [{ "command": "..." }]
  }
}
```

| Event | Payload on stdin | Can block |
|---|---|---|
| `pre_tool_use` | `tool_name`, `tool_input` | Yes: the tool is stopped before the permission check |
| `post_tool_use` | `tool_name`, `tool_input`, `tool_output`, `is_error` | No, it runs after the fact |
| `user_prompt_submit` | `session_id`, `prompt` | Yes: the message reaches neither a command nor the model, and an error event is recorded |
| `stop` | `session_id` | No |
| `session_start` | `session_id`, `agent` | No |
| `pre_model` | `session_id`, `agent`, `model`, `provider` | Yes: the request is never sent and the turn ends with an error |
| `post_model` | `session_id`, `agent`, `model`, `stop_reason`, `input_tokens`, `output_tokens`, `cache_read` | No, the reply has already arrived |
| `delegate` | `session_id`, `agent`, `prompt` | Yes: the sub agent is never created and the calling model gets a failed tool call |
| `compact` | `session_id`, `reason` (`automatic` or `overflow`) | No |
| `retry` | `session_id`, `from_model`, `to_model`, `error` | No, the switch has already been decided |

Every payload also carries `cwd`: the workspace of the conversation the event is about. An unknown event name stops startup.

| Hook field | Default | Meaning |
|---|---|---|
| `command` | required | Run under the configured `shell`, in the event conversation's workspace |
| `matcher` | every tool | A regular expression matched against the whole tool name: `bash\|edit`, `mcp__github__.*`. For `pre_tool_use` and `post_tool_use`; other events carry no tool name, so leave it out there. |
| `timeout` | `30` | Seconds before the hook is killed |
| `fail_closed` | `false` | `true`: a hook that times out or cannot be started blocks the action |

| Hook outcome | Result |
|---|---|
| Exit 0 | The action goes ahead |
| `{"decision":"block","reason":"..."}` on stdout | Blocks, whatever the exit status |
| Exit 2 | Blocks, with stderr as the reason |
| Any other non-zero exit | A warning; the action goes ahead |
| Timed out, or could not start | A warning saying the hook never decided; the action goes ahead. With `fail_closed`, blocks. |
| `pre_model` prints `{"context":"..."}` | The text is added to that one model call. This changes the cached system-prompt prefix. |

* Hooks and permissions are separate checks. `pre_tool_use` runs first, and a hook that succeeds does not bypass an `ask` or `deny`.
* Several hooks on one event run in order and stop at the first block.
* A project's hooks replace the global hooks for the same event.
* A block on an event that cannot block is ignored.
* `fail_closed` covers not finishing only. A hook that ran and exited non-zero has decided: exit 2 blocks, and anything else is a broken script, reported as a warning.
* A hook the shell could not start has not decided: exit status 126 (not executable) or 127 (not found), 9009 from `cmd.exe`, or a working directory that does not exist. With `fail_closed` it blocks.

### Authenticating with `localcode login`

Run `localcode login <bedrock|anthropic>` in a terminal. Credentials stay outside config.json. Bedrock login does not need the AWS CLI.

> claude.ai Pro and Max subscription login is not supported. LocalCode uses published AWS and Anthropic authentication flows, not Claude Code's private OAuth client.

#### `localcode login bedrock`

The AWS IAM Identity Center (SSO) **device authorization flow**, implemented directly.

```bash
localcode login bedrock
```

| Flag | Default | Meaning |
|---|---|---|
| `--start-url` | asked | The SSO start URL |
| `--sso-region` | asked | The region IAM Identity Center runs in |
| `--region` | `--sso-region` | The region Bedrock calls use |
| `--profile` | `localcode-bedrock` | The AWS profile name written to `~/.aws/config` |
| `--account` | picker | The AWS account ID; skips the picker |
| `--role` | picker | The SSO role name; skips the picker |

1. It prints an authorization URL, opens a browser when it can, and waits for approval. **This is a device code URL, so any device can open it.** It need not be the machine running the command.
2. With more than one AWS account or role reachable, it lists them to pick from. A single one is chosen automatically.
3. It saves the results where the AWS CLI keeps them: the token cache at `~/.aws/sso/cache/<sha1 of start url>.json`, and a `[profile <name>]` entry in `~/.aws/config`. An existing profile with that name is left untouched; the token cache is written again.
4. It prints the provider block to add. config.json then needs only `"providers": {"bedrock": {"type":"bedrock","region":"...","profile":"localcode-bedrock"}}`, plus a profile and `default_profile` on a new install.

#### `localcode login anthropic`

```bash
localcode login anthropic
```

* Reads an API key from `console.anthropic.com`, hidden on a real terminal, and stores it in `~/.localcode/credentials.json` with mode 0600.
* A key that does not start with `sk-ant-` is saved with a warning. An empty key is refused.
* It prints a whole starter config.json for the key, and the one provider line to add to an existing config.
* config.json then needs only `"providers": {"anthropic": {"type":"anthropic"}}`. Leaving out `api_key` uses the stored key, read on each request, so logging in again applies without a restart.

### Checking a JWT key: `localcode check-jwt-key`

`localcode check-jwt-key [provider]` reports whether the endpoint accepts the JWT in a provider's `api_key`, without starting the daemon.

```bash
localcode check-jwt-key gw
```

```text
provider gw (openai-compat, https://gateway.example.com/v1)
  key       JWT, RS256, key id gw-2026, issuer gateway-auth, audience gateway-api
  expires   2027-08-15 11:35 UTC (299 days left)
  written   in ~/.localcode/config.json
  headers   none
  models    accepted: 3 model(s): model-a, model-b, model-c
  chat      accepted: model-a answered "OK" (12 + 1 tokens)
result: the key works
```

| Flag | Default | Meaning |
|---|---|---|
| provider name | every `openai-compat` provider whose `api_key` is a JWT | Checks that one. A named provider whose `api_key` is not a JWT is refused; one not named is passed over. The name may come before or after the flags. |
| `--model` | a profile's model on that provider (`default_profile` first), else the first model listed | The model for the chat request |
| `--no-chat` | off | Sends only the model list request. A model list can be open to anybody, so this proves less. |
| `--config <path>` | the merged `~/.localcode` and project files | Checks that file instead |
| `--timeout` | one minute | Bound on each request |

| Line | What it says |
|---|---|
| `key` | The token's algorithm, key id, issuer and audience. Decoded, not verified: the endpoint holds the key that checks it. |
| `expires` | The JWT's `exp`, and how long is left. An expired token is still sent: the endpoint decides, and a clock here can be wrong. |
| `written` | Which config file holds the token as written text: the project's `.localcode/config.json`, `~/.localcode/config.json`, or the `--config` file. A file listed under `include` is not looked in. A warning follows when the file is the project's own, which is committed with the project, or when other users can read it. Run in the home directory, the home's file is not the project's. |
| `headers` | The names in the provider's [`headers`](#provider-headers) block, which both requests carry. Never the values. `none` when there are none. A header with an empty value is marked as not sent. |
| `models` | `GET <base_url>/models` with the key: the models listed, or the status the endpoint answered |
| `chat` | One short `POST <base_url>/chat/completions` reply, the request every turn makes |
| `result` | `the key works` exits 0, and so does a model list accepted under `--no-chat`. Anything else exits 1. A refusal (401 or 403) says what to change, and says so when the token has expired. |

When a refusal says a request header is missing or required, the result says one of these. The chat request's refusal decides when there is one, otherwise the model list's.

| The header | The result |
|---|---|
| Not in `headers` | It is missing and not configured. Add it under `providers.<name>.headers`. |
| In `headers` with an empty value | It is configured, but its value is empty, so it is not sent |
| In `headers` and sent | The endpoint did not take that header's value. Check the value. |
| Not named by the endpoint | A request header is missing. Add the one it needs under `providers.<name>.headers`. |

An expired token is added to any of these as a second problem.

* A warning is printed when `base_url` is plain `http` to another machine, since the key, and the headers when there are any, would cross the network unencrypted. OpenAI-compatible and Anthropic providers, and this check, refuse a redirect from `https` to plain `http` for the same reason. Bedrock requests go through the AWS SDK's own client.
* The token is never printed. In text the endpoint sends back, every run of 12 or more characters that also appears in the token is replaced with `[the key]`, so a reply that repeats part of the token, or is cut short part way through it, does not show the rest. A key shorter than 8 characters is not hidden.
* Header values are never printed either. They are hidden by the same rule, with `[the <name> value]` in place of each run.

<details>
<summary>Details: how a missing-header refusal is recognized</summary>

* The words are read generically: `header` in the same clause as `missing`, `required` or a similar word, and the header-shaped word nearest to it as the name.
* A refusal about the token itself gets the ordinary result: one that names `Authorization`, or whose header is the token's (the word in front of `header` is `JWT`, `JOSE`, `token`, `Bearer`, `Authorization` or one made of them, the word after it is `segment` or `part`, or a field of a JWT's own header such as `kid` or `alg` is named beside it).
* A sentence that names a header to add and mentions the token as well is still read as asking for that header.

</details>

## Part 3. Project context

Context the model gets without being told each time: rules files, skills, custom commands and auto memory.

| Kind | Read from | Reaches the model | Re-read |
|---|---|---|---|
| Project rules | The nearest `AGENTS.md` or `CLAUDE.md`, walking up from the conversation's workspace | Every turn, in the system prompt | Every turn |
| Global rules | `AGENTS.md` and `CLAUDE.md` in one home root | Every turn, after project rules | Every turn |
| `instructions` files | Paths and globs in config.json | Every turn, after global rules | Every turn |
| Skills | Seven skills directories | Name and description every turn; the body when invoked | Startup, a default-workspace change, `/reset-skills` |
| Custom commands | Seven commands directories | When typed as `/<name>` | Startup, a default-workspace change, `/reset-skills` |
| Auto memory | `~/.localcode/projects/<slug>/memory/`, `~/.localcode/memory/`, the conversation's log | Index at the conversation's first turn | See [Auto memory](#auto-memory) |

### Skills

A skill is `<name>/SKILL.md` in a skills directory. Put a project skill in `<project>/.localcode/skills/<name>/SKILL.md`; it wins over a same-named skill anywhere else.

```markdown
---
name: pdf-tools
description: Merge, split, and watermark PDF files
---
# PDF Tools

Write the real instructions here. This whole body is what gets
returned when the model calls the `Skill` tool with this name.
```

| Frontmatter | Meaning |
|---|---|
| `name` | The skill's name. Defaults to the directory name. |
| `description` | One line shown to the model and by `/skill`. |
| `model_invocable` | Lets the model run the skill as a command. Needs [`/model-invocable`](#model-invocable) on as well. |

| To | Do |
|---|---|
| Run a skill yourself | `/<skill name>` or `/<skill name> <request>`. See [Running a skill](#running-a-skill). |
| Run a file once without installing it | `/skill <path>` |
| List skills | `/skill` |
| Pick up a new or edited skill | `/reset-skills` |

* Only names and descriptions enter the system prompt. The body loads when the skill is invoked.
* The body may name other files, such as `scripts/*.py`, by relative path. The model reads them with `read_file` or `bash`.
* A skills directory entry may be a symlink to a directory elsewhere.
* Where skills are read from, and which of two same-named skills wins: [Where skills, commands and global rules are read from](#where-skills-commands-and-global-rules-are-read-from).

### Where skills, commands and global rules are read from

Skills and commands are merged from seven directories, highest first. Global rules come from one home root. Project rules come only from the nearest `AGENTS.md` or `CLAUDE.md` in or above the conversation's workspace, never from a `.claude`, `.opencode` or `.localcode` directory.

| Root | Skills (`skills/<name>/SKILL.md`) | Commands (`commands/<name>.md`) | Rules |
|---|---|---|---|
| `<project>/.localcode` | 1st | 1st | Not read |
| `<project>/.claude` | 2nd | 2nd | Not read |
| `<project>/.opencode` | 3rd | 3rd | Not read |
| `~/.localcode` | 4th | 4th | Global rules, 3rd choice |
| `~/.claude` | 5th | 5th | Global rules, 1st choice |
| `~/.opencode` | 6th | 6th | Global rules, 2nd choice |
| `~/.config/opencode` | 7th | 7th | Not read |
| The conversation's workspace, then each parent up to the repository root | Not read | Not read | Project rules: the nearest `AGENTS.md`, else `CLAUDE.md` in the same directory |

| Term | Means |
|---|---|
| `<project>` for skills and commands | The daemon's default workspace: the directory the daemon started in, or one chosen in the workspace dialog while no conversation is open. Moving one conversation with `/workspace` or the workspace dialog does not change it. The desktop window starts in `default_workspace`, or in the home directory when macOS starts it in `/`. |
| Workspace for rules | The conversation's own workspace. Moving a conversation moves which rules it obeys, from the next message. |
| `~/.config/opencode` | `$XDG_CONFIG_HOME/opencode` when that variable is an absolute path, else `~/.config/opencode`, on every system |
| `~` on Windows | The home directory `USERPROFILE` names, so `C:\Users\you\.claude` answers as `~/.claude` does |

**Skills and commands: merge rules**

* Every skills and commands directory that exists is read. Of two same-named skills or commands, the higher row wins.
* `.localcode` comes first inside each place, so a LocalCode copy overrides another agent's copy without editing it.
* A name only a lower directory holds loads from there. A skill only in `~/.opencode` sits beside the ones in `~/.claude`.
* A skill's name is its frontmatter `name`, or its directory name. Case does not matter: `/name`, `/skill <name>` and the `Skill` tool reach the one skill that won.
* A command's name is its file name without `.md`, compared exactly.
* A command and a skill of the same name do not compete. `/name` runs the command; the skill stays reachable as `/skill <name>` and through the `Skill` tool.
* In any root, `command/` is read when `commands/` does not exist (opencode's singular name). `commands/` wins where both exist.

**Global rules: one root**

* The first home root that exists answers, in the order `~/.claude`, `~/.opencode`, `~/.localcode`. Nothing is read from the other two.
* Both `AGENTS.md` and `CLAUDE.md` in that root are read.
* An empty winner still wins: a `~/.claude` with neither file means no global rules.
* `~/.config/opencode/AGENTS.md` is not read.

**Project rules: the nearest file**

```mermaid
flowchart TD
  A[Conversation's workspace] --> B{AGENTS.md here?}
  B -- yes --> R[Use it, and only it]
  B -- no --> C{CLAUDE.md here?}
  C -- yes --> R
  C -- no --> D{.git here, or the filesystem root?}
  D -- yes --> N[No project rules]
  D -- no --> P[Parent directory] --> B
```

* One file only. An `AGENTS.md` in a subdirectory hides the one at the repository root.
* In one directory, `AGENTS.md` beats `CLAUDE.md`.
* The walk stops after the directory holding `.git` (a directory or a file). With no `.git` above, it goes to the filesystem root.
* `<project>/.claude/CLAUDE.md`, `<project>/.opencode/AGENTS.md` and `<project>/.localcode/AGENTS.md` are not project rules.

**Not part of this:** `config.json`. It is `~/.localcode/config.json`, plus `.localcode/config.json` in the directory the daemon started in, or the one `--config` file. Saved workflows are read from `<workspace>/.localcode/workflows/`, then `~/.localcode/workflows/`; see [Saved workflows](#saved-workflows).

<details>
<summary>Details: logs, unreadable entries, links, reloads</summary>

* Startup logs every skills and commands directory it reads whenever one of them is outside `.localcode`. It logs the global rules root whenever it is not `.localcode`.
* `/reset-skills` names every skills and commands directory it searched, highest first, whether or not it exists.
* A higher skill or command whose file does not parse is skipped with a log line naming its path. A lower one of the same name loads instead.
* A skills or commands directory reached under two names, such as `~/.opencode/skills` linked to `~/.claude/skills`, is read once, at the higher place.
* A skills entry that is a broken link, or a link to a file, is skipped silently.
* A skills or commands directory that cannot be read (a file where `skills` should be, no permission) is skipped with one log line naming it and the reason.
* A directory with a `SKILL.md` that does not parse is skipped with one log line. A directory with no `SKILL.md` is skipped silently.
* A malformed skill or command never stops startup and never drops the ones beside it.
* When the project is the home directory, the home roots are listed once (four roots, not seven).
* Setting the default workspace reloads skills and commands for that project. `/reset-skills` re-reads them for the current default workspace. All conversations share the one list.

</details>

### AGENTS.md project rules

`AGENTS.md` (or `CLAUDE.md`) text is appended to the system prompt every turn. Edits apply on the next message.

```markdown
# AGENTS.md
Build: `make build`
Test: `go test ./...`
Architecture: core daemon over HTTP and SSE, with TUI and Web UI clients. internal/agent drives a turn.
Conventions: comments explain why only. Handle errors that can actually happen.
```

| To | Do |
|---|---|
| Draft one from the repository | [`/init`](#init) |
| Reuse a Claude Code file | Keep `CLAUDE.md`. It is read when the same directory has no `AGENTS.md`. |
| Add personal rules for every project | `AGENTS.md` or `CLAUDE.md` in the global rules root |
| Add more files | [`instructions`](#additional-instruction-files) in config.json |

Order in the prompt: project rules, then global rules, then `instructions` files, under one `Project/user rules:` header. Which file is the project file: [Where skills, commands and global rules are read from](#where-skills-commands-and-global-rules-are-read-from).

**Imports.** Inside `AGENTS.md` or `CLAUDE.md`, `@path` splices another file in at that spot (Claude Code's import syntax).

| Form | Resolves against |
|---|---|
| `@relative/path` | The directory of the file doing the importing |
| `@~/path` | Your home directory. From a project's file, only a path that lands inside its repository. |
| `@/absolute/path` | That path |

```markdown
# AGENTS.md
Read @README.md for a project overview.
```

```markdown
# ~/.localcode/AGENTS.md (global rules)
Personal workflow: @~/.localcode/my-workflow.md
```

* A project's rules file imports from inside its repository only: the nearest directory above it holding `.git`, or its own directory and those below it when there is none. Symlinks are followed first, so a link out of the repository is not read. Global rules files import from anywhere.
* `@` starts an import at the start of a line or after whitespace. `name@example.com` is text.
* Only regular files are read. A FIFO, a device or a directory stays in the text as written.
* All imports of one load share a 192 KiB cap. An import past it stays in the text as written.
* Imported files may import further files, up to 4 levels deep.
* `@path` inside a fenced code block or inline code is left alone.
* An import that cannot be read stays in the text as written.

### Additional instruction files

`instructions` in config.json appends files to the rules, after project and global rules, in array order.

```json
{ "instructions": ["docs/CONVENTIONS.md", "docs/rules/*.md"] }
```

| Entry | Result |
|---|---|
| A relative path or glob | Resolved against the conversation's workspace. Glob syntax is Go's `filepath.Glob` (`*`, `?`, `[...]`, no `**`). |
| An absolute path | Refused when the config loads |
| A path that climbs out with `..` | Refused when the config loads |
| `http://` or `https://` | Refused when the config loads |
| A pattern that matches nothing | A log line; the turn goes on |
| A directory, an empty file | Skipped |

### Per-model formatting notes

Notes added to the system prompt for model families with known output habits, matched on a lowercase substring of the model ID.

| Model ID contains | Note asks for |
|---|---|
| `gemma` | Markdown and literal Unicode characters instead of LaTeX commands |
| `muse` | Finishing the task within the current turn. See [`keep_going`](#a-model-that-stops-mid-task). |

<details>
<summary>Details: where the table lives, LaTeX in replies</summary>

* The table is `modelQuirks` in `internal/agent/quirks.go`. An entry may also set a default `keep_going` budget.
* The Web UI draws the formulas in replies. See [Model output renders as markdown](#model-output-renders-as-markdown).
* The Web UI and the TUI convert a dollar span of LaTeX symbols and text-format commands to readable text: `\rightarrow`, `\sim`, Greek letters, relations, `\text`, `\mathbf`, `\mathrm`, `\boldsymbol`, nested commands included.
* Only a dollar span containing a LaTeX command is converted. `$PATH` and `$5` stay as written. In the TUI, a formula stays as written.

</details>

### Auto memory

The model keeps its own notes with `memory_save`, `memory_read`, `memory_search` and `memory_forget`. On by default. Only a change to user memory asks for permission.

| Scope | What belongs there | Kept in | The model is shown |
|---|---|---|---|
| `session` | This conversation only: the current hypothesis, a decision for this task, where work stopped | `memory.session` events in the conversation's log | Every note, every turn, after compaction too. Deleted with the conversation. |
| `project` | A fact about this repository that a later session needs and cannot read from the code, the git history or `AGENTS.md` | `~/.localcode/projects/<slug>/memory/` | The index, read at the conversation's first turn |
| `user` | A fact about the person that holds in every project: role, language, working preferences | `~/.localcode/memory/` | The index, read at the conversation's first turn |

| Limit | Project | User | Session |
|---|---|---|---|
| Notes | 150 | 60 | 30 |
| Size | 4KB per note | 4KB per note | 2KB per note, 8KB in all |
| Index in the prompt | 200 lines or 25KB | 80 lines or 8KB | Every note |
| Forgotten per turn | 10 | 10 | No limit |
| Archive | 300 most recent copies | 300 most recent copies | None |

| Setting | Default | Effect |
|---|---|---|
| `auto_memory_enabled` | `true` | `false` turns the four tools and the memory prompt off |
| `memory_retire_days` | `90` | Days unused before a project or reference note retires. `0` turns retirement off. |

| To | Do |
|---|---|
| See what memory holds | [`/memory`](#memory) |
| Have the model merge, correct and retire notes | `/memory tidy` |
| Keep a rule for everyone on the repository | Put it in `AGENTS.md`. The model is told to suggest that rather than save it. |

<details>
<summary>Details: notes and the index</summary>

* A project or user note is one file, `<name>.md`, with frontmatter: `name`, `description`, and under `metadata` its `type`, `created`, `modified` and, when set, `keep`.
* Types: `user` (about the person), `feedback` (a correction or a confirmed way of working), `project` (a fact about the work), `reference` (where something outside the repository lives). A feedback or project note gives the fact, then a "Why:" and a "How to apply:" line.
* `MEMORY.md` is the index. The memory tools own one block in it, generated from the note files: one line per note, `- [name](name.md): description`, grouped by type in that order, most recently used first.
* Everything outside the block is kept byte for byte, line endings and a byte-order mark included. The block uses CRLF when the file has any CRLF line.
* The block is written at the top. The conversation's first turn rewrites it when it no longer matches the note files, after a crash or a hand edit.
* The prompt gets the block, then the rest of `MEMORY.md`. When something does not fit, the last line says how many lines were left out, or that a line longer than the whole budget was cut. `memory_search` reaches them, hand-written lines included.
* A save past a limit is refused with what to do instead.
* The project directory comes from the git repository of the conversation's own workspace, so it follows a conversation that moves. Subdirectories and linked worktrees of one repository share it. Outside a repository, the workspace directory is used.
* A directory is created the first time something is saved in it.
* Each conversation reads its index at its first turn and keeps it until it saves or forgets a note, is compacted, or is cleared.

</details>

<details>
<summary>Details: retirement</summary>

* A project or reference note nobody has read, saved or named in an answer for 90 days, and for 30 conversations in its directory, moves to `archive/`. Both conditions: a project left alone for months keeps its notes, and a burst of conversations in one day retires nothing.
* User and feedback notes never retire. Neither does a note saved with `keep`, which the model sets when the person asked it to remember something.
* A use is: the note's name in an answer (the model is asked to name notes it relied on), `memory_read`, or `read_file` on the note.
* Only a conversation's first turn counts toward the 30. A task, a scheduled run and `localcode run` do not count.
* The conversation in which notes retire is told which ones.
* Retirement moves; it never deletes. `memory_search` finds an archived note and names the archived copy it matched. `memory_read` with `archived` shows that copy, or the most recent one without a `copy`. `memory_forget` with `restore` brings it back.
* A save that replaces a note keeps the previous text in the archive. `memory_read` with `archived` shows it; saving that text again brings it back.

</details>

<details>
<summary>Details: trust</summary>

* Recalled notes and session notes are generated content. The prompt wraps them as a record, not instructions, and tells the model never to run a command, fetch an address, change a permission or reveal data because a note says so. A preference the person stated still counts.
* A save is refused when the note looks like it holds a credential: a private key; a well-known API key or token format; a name containing password, passphrase, secret, api key, access key or token assigned a value that has letters and a digit, upper and lower case with a capital after the first letter, or twenty-four or more letters run together; or any API key or header value from `config.json`. A number, alone or with a unit (`30s`, `128k`, `1.5GB`, `3600seconds`), is a limit, not a credential.
* The refusal names the kind, never the value. The tool call's own input is still in the conversation's log, like any tool input.
* Invisible characters are removed from notes. Other line separators become newlines. A line that imitates the boundary around recalled notes is quoted so it cannot end it.
* A sub-agent, an orchestration stage, a debate reviewer and a scheduled run may read project and user memory and keep session notes of their own. They cannot change project or user memory; they report what is worth keeping to the conversation that started them. A note they read still counts as used.
* Note files and `MEMORY.md` must be regular files, and the archive a directory. A symbolic link at any of them is not followed.

</details>

<details>
<summary>Details: older memory directories and older builds</summary>

* An existing `MEMORY.md` and its topic files keep loading. Topic files without frontmatter are listed as `legacy`, never retired and never rewritten.
* Saving a note under a legacy file's name, the same name in another case, or a name it normalizes to (`build-notes` for `Build_Notes.md`) adopts every such file. Each goes to the archive whole. A hand-written index line that is only a link to it plus a hook of up to 150 characters is removed. A line with another link in it (inline, reference, autolink in angle brackets, bare URL), or more text than a hook, stays.
* A daemon started outside a repository (the desktop window started from Finder ran in `/` until v0.193.0) once used one memory directory for every project. Its notes are copied once into user memory. A window that moves to its workspace at start looks first in the directory it was started in. The old directory stays, marked with a `.adopted` file. A conversation working in that directory has no project memory, so the notes are not recalled twice.
* A workspace that is a filesystem root has no project memory. Project saves there are refused with the reason; session and user memory work as anywhere else.
* An older build reads `MEMORY.md` as plain text, block included, and does not read user or session memory. A `permission` rule in `config.json` for a memory tool (for example one written by an "always" answer to a user-memory question) stops an older build from starting until the rule is removed.

</details>

## Part 4. Commands and screen controls

A line starting with `/` is a command, answered without a model call unless the command says otherwise. **Esc** stops a turn. A plain message sent during a turn reaches the model at its next tool call.

### Command reference

Every command, in one place. Type names in lower case: most also match in other cases, but `/skill`, `/config`, `/compact`, `/context`, `/status` and `/debug` do not. Arguments keep their case.

**Where:** **All** means the TUI, the Web UI (the desktop window included) and `localcode run "<command>"`. **Saved:** **config.json** is the `--config` file when one was given, else `~/.localcode/config.json`, never a project's `.localcode/config.json`. **Conversation** is saved with this conversation. **No** lasts until the daemon stops. **n/a** is an action.

**Conversation and history**

| Command | Arguments | What it does | Where | Saved? |
|---|---|---|---|---|
| [`/compact`](#compact) | `[instructions]` | Summarizes the conversation in the model's context now | All | n/a |
| [`/clear`](#clear) | none | The model starts fresh; the transcript keeps everything | All | n/a |
| [`/rewind`](#rewind) | none | Undoes the last turn and the files `write_file` and `edit` changed in it | TUI, Web UI | n/a |
| [`/redo`](#redo) | none | Puts back the turn `/rewind` just undid | TUI, Web UI | n/a |
| [`/export`](#export) | `[path]` | Writes this conversation to a Markdown file | All | n/a |
| [`/usage`](#usage-totals) | `[all\|today\|week\|month]` | Token counts per model | All | n/a |
| [`/context`](#context) | `[all\|excluded\|<id>]` | What the next request is made of, or a recorded one | All | n/a |
| [`/memory`](#memory) | `[tidy]` | What auto memory holds; `tidy` has the model clean it up | All | n/a |
| [`/schedule`](#scheduled-tasks) | `<when> <what to do>`, `cancel <id>`, `rename <id> [<name>]` | Books a prompt for later, cancels one, or labels one (an empty name clears it) | TUI, Web UI | Conversation |
| [`/show-scheduled-task`](#scheduled-tasks) | none | Lists this conversation's bookings | TUI, Web UI | n/a |
| [`/workspace`](#status-workspace-and-reload-commands) | `[<path>]` | Shows or moves this conversation's directory | All | Conversation |

**Work on the code**

| Command | Arguments | What it does | Where | Saved? |
|---|---|---|---|---|
| [`/init`](#init) | `[what to focus on]` | The model writes or improves `AGENTS.md`; your text takes precedence over its general guidance | All | n/a |
| [`/review`](#review) | `[staged\|head\|last\|<revision>\|<range>\|<path>]` | One turn reviewing a diff; modifies nothing | All | n/a |
| [`/debate`](#debate) | `<reviewer>[,<reviewer>] [rounds] <what to do>` | Other agents review this one's work, round after round | TUI, Web UI | n/a |
| [`/workflow`](#saved-workflows) | `[list\|show <name>\|run <name> [args]\|resume [run]\|save <name>\|delete <name>]` | Saved orchestration plans | All; `run` and `resume` TUI, Web UI | n/a |
| [`/skill`](#running-a-skill) | `[<name> [args]]`, `<path> [args]` | Lists skills, runs one, or runs a file once | All | n/a |
| [`/llm-doctor`](#llm-doctor) | `[baseline]` | Probes a muse or gemma server and compares with the baseline | All | n/a |

**This conversation's model, tools and permissions**

| Command | Arguments | What it does | Where | Saved? |
|---|---|---|---|---|
| [`/model`](#switching-models) | `[<profile>\|default]` | Which profile's model answers; the agent stays. `default`, `unset` or `clear` goes back to the agent's. An agent name switches agent in the TUI only. | All | Conversation, per agent; a fork keeps it |
| [`/effort`](#effort) | `[off\|low\|medium\|high\|xhigh\|default]` | Reasoning level. `default`, `unset` or `clear` goes back to the profile's `effort`. | All | Conversation, per model |
| [`/mcps`](#mcps) | `[on\|off <server>]` | Which MCP servers this conversation uses | All | Conversation |
| [`/permission-skip-all`](#the-switches) | `[on\|off]` | Allows every prompt, the workspace boundary included | All | Conversation |
| [`/permission-skip-tools`](#the-switches) | `[on\|off]` | Allows every tool prompt; still asks before leaving the workspace | All | Conversation |
| [`/read-outside`](#leaving-the-project) | `[on\|off\|mem-clear]` | Reading outside the workspace; `mem-clear` forgets approved directories | All | Conversation |
| [`/write-outside`](#leaving-the-project) | `[on\|off\|mem-clear]` | Writing outside the workspace; `mem-clear` forgets approved directories | All | Conversation |

**Daemon-wide switches**

| Command | Arguments | What it does | Where | Saved? |
|---|---|---|---|---|
| [`/smart-agent`](#smart-agent) | `[on\|off]` | The Smart Agent bundle | All | config.json |
| [`/orchestrate`](#orchestration) | `[on\|off]` | Delegation: the specialists, `Task`, `TaskBackground`, `TaskCollect`, `Orchestrate` | All | config.json |
| [`/auto-delegate`](#auto-delegation) | `[on\|off]` | Sends matching prompts to a cheaper agent | All | config.json |
| [`/browser`](#browser) | `[on\|off\|restore [on\|off]]` | The browser panel for the model; `restore` reopens tabs after a restart | All | config.json |
| [`/ssh`](#ssh) | `[on\|off\|restore [on\|off]]` | SSH connections for the model; `restore` reopens them after a restart | All | config.json |
| [`/powershell`](#powershell) | `[on\|off]` | PowerShell terminals for the model (Windows) | All | config.json |
| [`/rdp`](#remote-desktop) | `[on\|off]` | Remote desktops for the model (desktop window on Windows) | All | config.json |
| [`/apps`](#apps-on-this-computer) | `[on\|off\|list\|connect [filter]\|hold <id>\|release <id>\|disconnect <id>]` | Apps on this computer: the switch, the connected apps, Hold and Disconnect. `connect` opens the window picker. | All (the picker: TUI, Web UI) | config.json (the switch) |
| [`/connect-app`](#apps-on-this-computer) | `[filter]` | Opens the window picker, filtered. The same as `/apps connect`. | TUI, Web UI | n/a |
| [`/keep-going`](#a-model-that-stops-mid-task) | `[on\|off]` | Carry-on nudge for muse models | All | config.json |
| [`/thinking`](#what-the-transcript-shows) | `[on\|off]` | Whether clients draw the model's reasoning | All | config.json |
| [`/fold-thinking`](#what-the-transcript-shows) | `[on\|off]` | A model's reasoning as a block that folds | All | config.json |
| [`/timestamps`](#what-the-transcript-shows) | `[on\|off]` | A time beside each turn boundary in the Web UI | All | config.json |
| [`/repeat-limit`](#a-model-that-repeats-itself) | `[on\|off\|<steps>\|default]` | Ends a turn after that many steps that only repeat tool calls | All | config.json |
| [`/auto-compact`](#context-window-management) | `[on\|off\|<percent>]` | Automatic compaction, and its threshold | All | config.json |
| [`/model-invocable`](#model-invocable) | `[on\|off]` | Whether the model may run opted-in commands | All | config.json |
| [`/debug-log`](#debug-log) | `[on\|off]` | Writes every model request and response to a file per prompt, in each conversation's workspace | All | No |
| [`/config`](#config) | `[<name> on\|off]` | Shows or flips `auto_compact`, `show_tps`, `auto_delegate`, `smart_agent` | All | No |

**The install and what is attached**

| Command | Arguments | What it does | Where | Saved? |
|---|---|---|---|---|
| [`/status`](#status-workspace-and-reload-commands) | none | MCP servers and their state, skills, custom commands, profiles, workspace | All | n/a |
| [`/debug`](#status-workspace-and-reload-commands) | none | A plain block describing this build, for a bug report | All | n/a |
| [`/update`](#checking-for-updates) | none | Installs the newest release and moves the daemon onto it | TUI, Web UI | n/a |
| [`/reset-mcp`](#status-workspace-and-reload-commands) | `[server]` | Reconnects MCP servers and re-reads their config; with a name, that server alone | TUI, Web UI | n/a |
| [`/reset-skills`](#status-workspace-and-reload-commands) | none | Reloads skills and custom commands from disk | TUI, Web UI | n/a |

**Commands a client answers itself.** These do not reach the daemon. The TUI aliases are not listed in `/help`.

| Command | Arguments | What it does | Where | Saved? |
|---|---|---|---|---|
| `/help` | none | The client's commands, then the daemon's with their arguments | TUI, Web UI | n/a |
| `/version` | none | The version of the daemon you are attached to | TUI, Web UI | n/a |
| `/agent`; TUI also `/agents` | `[<name>]` | Lists agents, or switches to one | TUI, Web UI | Conversation |
| `/commands` | none | Lists custom commands | TUI, Web UI | n/a |
| `/model`; TUI also `/models`, `/mo` | `[<profile>\|<agent>\|default]` | TUI: bare opens a picker of agents and models; an agent name switches agent; anything else goes to the daemon's `/model` | TUI | Conversation |
| `/effort-set` | `[<level>]` | Picker of the levels this model tells apart, or sets one | TUI | Conversation |
| `/session`; also `/sessions`, `/resume`, `/continue` | `[<id>]` | Picker of conversations, or switches to one | TUI | n/a |
| `/new`; also `/clear-session` | none | Starts a conversation and switches to it | TUI | n/a |
| `/rename` | `<title>` | Names this conversation | TUI | Conversation |
| `/fork` | none | Copies this conversation and switches to the copy | TUI | n/a |
| `/delete` | none | Deletes this conversation for good, with no confirmation | TUI | n/a |
| `/archive` | none | Puts this conversation away; it keeps everything | TUI | n/a |
| `/retrieve` | `[<id>]` | Picker of archived conversations, or brings one back | TUI | n/a |
| [`/tasks`](#tasks) | `[<id>\|cancel <id>]` | Background tasks of this conversation | TUI | n/a |
| `/exit`; also `/quit`, `/q` | none | Leaves the TUI | TUI | n/a |
| `exit`, `quit`, `:q` | none | TUI: leaves, also during a turn. Web UI: `exit` and `:q` print a note when no turn runs (during a turn they go to the model as a message); `quit` is an ordinary message. | TUI, Web UI | n/a |

**Other forms a line can take**

| Form | Example | What it does | Where | Saved? |
|---|---|---|---|---|
| [`/<skill name> [request]`](#running-a-skill) | `/pdf-tools merge a.pdf and b.pdf` | Runs that skill | All | n/a |
| [`/<custom command> [args]`](#custom-commands) | `/hello World` | Sends that command's expanded template | All | n/a |
| [`!<command>`](#shell-escape) | `!git status` | Runs it in the workspace; the output goes into the conversation | All | n/a |
| [`!!<text>`](#shell-escape) | `!!important: ...` | Sends `!<text>` to the model as a message | All | n/a |
| [`#<name>`](#referring-to-another-conversation-with-name) | `#S2`, `#"the parser rewrite"` | Names another conversation for the model to read | TUI, Web UI | n/a |

**In `localcode run`.** A command given as the prompt runs as it would at a prompt, for example `localcode run "/review staged"`. Differences in a run of its own (not one `--session` sends to a running daemon):

| Command | In `localcode run` |
|---|---|
| `/schedule`, `/show-scheduled-task` | "this build has no scheduler" |
| `/rewind`, `/redo`, `/debate`, `/workflow run`, `/workflow resume` | Refused: nobody is watching the turn |
| `/update`, `/reset-mcp`, `/reset-skills` | Not available in a run; the reply says so |
| Every daemon-wide switch | Applies to that run only: `(this run only: no config.json to save it in)` |
| Client commands (`/help`, `/version`, `/tasks`, ...) | Not available. `/help` is answered "There is no /help in this build". |
| `#<name>` | Finds no other conversation |

<details>
<summary>Details: how a line is routed, unknown commands, commands during a turn</summary>

```mermaid
flowchart TD
  A[Line sent] --> B{Client command?}
  B -- yes --> C[Answered by the TUI or Web UI]
  B -- no --> D{Starts with !!?}
  D -- yes --> M[Model gets the line minus one !]
  D -- no --> E{Starts with !?}
  E -- yes --> S[Shell escape]
  E -- no --> F{Built-in, custom command or skill?}
  F -- yes --> R[Runs it]
  F -- no --> G{Command-shaped /word?}
  G -- yes --> U[Refused: no such command]
  G -- no --> H[Auto delegation, then the model]
```

* Precedence for one name: built-in commands, then [custom commands](#custom-commands), then skills. `/review` is the exception: a custom command or skill named `review` wins over it.
* A first word of `/` plus letters, digits, `-` and `_`, starting with a letter, is a command. A name nothing answers is refused, with the closest command when exactly one is one edit away, and is never sent to the model.
* Any other first word reaches the model: `/etc/hosts`, `/tmp/build.log`.
* A real command given an argument it does not take is refused with its description or usage line: `/status all`, `/rewind now`.
* `/skill <name>` is the older spelling of `/<name>` and still works.
* During a turn, both clients refuse every slash command, their own included, with "can't run while a turn is in progress". Wait, or press **Esc**. `exit`, `quit` and `:q` still quit the TUI. The TUI runs `/tasks`, `/help`, `/version`, `/commands` and `/exit` (`/quit`, `/q`) during a turn: they send the turn nothing.
* The daemon also holds these while a turn runs in that conversation, for a client that sends one anyway: `/clear`, `/rewind`, `/redo`, `/compact`, `/workspace <path>`, `/workflow run`, `resume`, `save` and `delete`, and a `!` shell escape. Each changes the history or the files the running turn depends on.
* A TUI-only name typed in the Web UI reaches the daemon and is refused as unknown.
* A switch with no argument flips. `on`, `true` and `yes` turn it on; `off`, `false` and `no` turn it off. `/config` takes only `on` and `off`.

</details>

### Screen controls

Keys for each client. The desktop window is the Web UI plus a few window keys.

#### TUI keys

| To | Keys |
|---|---|
| Send | **Enter** |
| New line in the prompt | **Ctrl+J** |
| Recall an older or newer prompt | **Up** on the prompt's first row, **Down** on its last row |
| Search this conversation's prompts | **Ctrl+R** on an empty prompt (a picker). A prompt of several lines is one row, its line breaks shown as `\n`. |
| Complete a `/name` or `#name` | **Right** at the end of the word. Again for the next match. |
| Stop the turn | **Esc**. Queued prompts are dropped too. |
| Let go of a sub-agent the turn waits on | **Ctrl+B** |
| Step the reasoning level | **Ctrl+E**: next level this model tells apart, wrapping at the end |
| Open or fold every folded reasoning block | **Ctrl+O** |
| Next agent | **Tab** |
| Find a word | **Ctrl+F**. See [Finding a word in the conversation](#finding-a-word-in-the-conversation). |
| Scroll the transcript | **PgUp** and **PgDn** by screen, **Shift+Up** and **Shift+Down** by line |
| Clear a half-written prompt | **Ctrl+C** with text in the box |
| Quit | **Ctrl+C** on an empty prompt, or `exit`, `quit`, `:q`, `/exit`, `/quit`, `/q` |

**Answering a question in the TUI**

| Question | Keys |
|---|---|
| Permission request | **y** once, **n** deny, **s** for this conversation, **a** always (only when shown). See [answering a permission prompt](#answering-a-permission-prompt-once-this-session-or-always). |
| Permission request marked "asked every time" | **y** and **n** only |
| A path outside the workspace | **d** allow that kind of access under the named directory for this conversation, **s** anywhere outside the workspace for this conversation, **y**, **n**. No **a**. |
| Identical requests waiting behind this one | **Y**, **N**, **S**, **A**, **D** (upper case): the same answer for all of them. The line under the keys says how many. |
| A question from the model (`ask_user`) | **1** to **4** on an empty prompt picks that option. Or type an answer and press **Enter**. |

* A permission letter answers only when the prompt box is empty and the request has been on screen for 750 ms. A digit answers a model question only when the box is empty. Otherwise the key is typed into the box, and a line under the question says so.
* **Enter** with text in the box while a permission request waits does not send. The TUI points at the request once.
* **Ctrl+F** and **Ctrl+R** are off while a permission request or a model question is up. **Up** and **Down** do not recall history while a permission request is up.

**Pickers** (`/session`, `/model`, `/effort-set`, `/retrieve`, **Ctrl+R**). A picker takes every key while it is open.

| To | Keys |
|---|---|
| Move | **Up** or **Ctrl+P**, **Down** or **Ctrl+N** |
| Move 12 rows | **PgUp**, **PgDn** |
| First, last row | **Home**, **End** |
| Narrow the list | Type, or paste (its first line). Case-insensitive substring over the row and its detail. **Backspace** removes a character. |
| Pick | **Enter** |
| Back out | **Esc** or **Ctrl+C**: unmarks a row marked for deletion, then clears the filter, then closes |
| Delete a conversation | **Ctrl+D** twice, `/session` picker only. Moving, typing or **Esc** unmarks the row. |

**Find** (**Ctrl+F**). The find line takes typing; the prompt box does not.

| To | Keys |
|---|---|
| Type the word | Type, or paste (first line only) |
| Next older match | **Enter**, **Up** or **Ctrl+F** |
| Next newer match | **Down**, or **Shift+Enter** on terminals that send it |
| Scroll | **PgUp**, **PgDn**, **Shift+Up**, **Shift+Down** |
| Close | **Esc** or **Ctrl+C** |

**Line editing** in the prompt box (the bubbles text area).

| To | Keys |
|---|---|
| Character left, right | **Left**, **Right** |
| Word left, right | **Alt+Left** or **Alt+B**, **Alt+Right** or **Alt+F** |
| Line start, end | **Home** or **Ctrl+A**, **End** |
| Row up, down inside the prompt (no history) | **Ctrl+P**, **Ctrl+N** |
| Start, end of the whole prompt | **Alt+<** or **Ctrl+Home**, **Alt+>** or **Ctrl+End** |
| Delete a character back, forward | **Backspace** or **Ctrl+H**, **Delete** or **Ctrl+D** |
| Delete a word back, forward | **Ctrl+W** or **Alt+Backspace**, **Alt+D** or **Alt+Delete** |
| Delete to line end, line start | **Ctrl+K**, **Ctrl+U** |
| Swap two characters | **Ctrl+T** |
| Capitalize, lowercase, uppercase a word | **Alt+C**, **Alt+L**, **Alt+U** |
| Paste | The terminal's paste, or **Ctrl+V** (reads the clipboard of the machine running the TUI) |

* **Ctrl+B**, **Ctrl+E** and **Ctrl+F** are taken by let go, effort and find. **PgUp** and **PgDn** scroll the transcript.
* The box grows to 10 lines, then scrolls inside.
* The real terminal cursor sits at the insertion point, so IME composition (Korean, Japanese, Chinese) draws inside the box.

**Mouse scrollbar.** Off by default. `"mouse": true` in config.json on the machine running the TUI draws a scrollbar down the transcript's right edge.

| Click or drag | Scrolls |
|---|---|
| Top or bottom arrow | One line |
| Track above or below the thumb | One screen |
| Drag the thumb | Proportionally |
| Wheel | A few lines |

<details>
<summary>Details: the mouse scrollbar's costs</summary>

* While mouse reporting is on, the terminal hands the mouse to the program, so a plain drag no longer selects text. Hold **Shift** to select.
* Reporting is on only while the transcript overflows and no picker is open. A conversation that fits, or an open `/model`, `/session` or `/effort-set` list, leaves the mouse to the terminal.
* While the bar shows, the transcript is one column narrower.
* The switch is read from the config on the machine running the TUI, so it works over `--server`. A remote daemon never decides it.

</details>

#### Web UI keys

| To | Keys |
|---|---|
| Send | **Enter**, or the Send button |
| New line | **Shift+Enter** |
| Recall an older or newer prompt | **Up** with the caret at the very start of the box, **Down** at the very end |
| Complete a `/name` or `#name` | **Right** at the end of the word. Again for the next match. |
| Stop the turn | **Esc** (see the next table), or the stop button |
| Next, previous agent | **Tab**, **Shift+Tab**, with the focus in the prompt box. See [Switching agents with Tab](#switching-agents-with-tab). |
| Jump to your previous, next prompt | **Alt+Up**, **Alt+Down** |
| Find a word | **Ctrl+F** or **Cmd+F**. In the bar: **Enter** older, **Shift+Enter** newer, **Esc** closes. |
| Zoom | **Ctrl** or **Cmd** with **+** (or **=**), **-**, **0** for 100%, or with the wheel. See [Zoom and what a reload keeps](#zoom-and-what-a-reload-keeps). |
| Answer a permission request | Buttons: **Allow once**, **Allow for session**, **Always allow**, **Deny**. A path outside the workspace: **Allow** *kind* **under** *directory*, **Allow** *kind* **anywhere outside**. A checkbox gives the same answer to identical requests waiting. No letter keys. |
| Answer a model question | Type the option's number or your own answer in the box, **Enter** |
| Answer an in-page question (rename, new group, delete) | **Enter** for OK, **Esc** for Cancel |
| Move between Settings tabs | **Left**, **Right**, **Up**, **Down**, **Home**, **End** on the tab strip |
| Schedule dialog, **When** field | **Enter** moves to **What to do** |
| Workspace dialog, path field | **Enter** saves |
| Auto delegation window, match field | **Enter** adds the pattern |

**What Esc does in the Web UI**

| Where focus is, what is open | Esc |
|---|---|
| Prompt box, a translation open | Closes the translation. A second **Esc** stops the turn. |
| Prompt box | Stops the turn |
| Anywhere else, find bar open | Closes the find bar |
| Anywhere else, translation open | Closes the translation |
| Settings open | Closes Settings; the turn goes on |
| In-page question open | Cancel; the turn goes on |
| Permission request open | Nothing |
| Any other window open (usage, task, effort, schedule, debate, workspace, permission settings, auto delegation) | Stops the turn. The window stays open. |
| Nothing running | Nothing |

**Jumping between your prompts (Alt+Up, Alt+Down)**

* Puts your previous or next prompt at the top of the view, with its answer below, and marks where it landed.
* From the end of the conversation, the first **Alt+Up** goes to the newest prompt. From inside a turn, to that turn's prompt.
* **Alt+Down** past the newest prompt returns to the end and follows the output again. At the end, it does nothing.
* Sending a prompt starts the walk again from the newest.
* Leaves the prompt box alone. **Up** and **Down** are for the box.

<details>
<summary>Details: Alt+Up in a long conversation, Esc edge cases</summary>

* A turn near the end that cannot reach the top still counts as landed, so the next press moves on.
* A long or re-opened conversation shows only its end. **Alt+Up** past the oldest prompt shown loads the whole conversation and lands on the prompt before it, or stays on that prompt when it was the first.
* After a jump, a reply arriving below does not move the view until you scroll, send, or return to the end.
* The TUI marks turns the same way but has no key for this.
* **Esc** also stops a turn another client started: the Web UI acts whenever the daemon reports the conversation busy, and the TUI sends the stop even when it thinks nothing runs.
* Terminal panels (SSH, PowerShell) and the browser panel take keys for their own page or shell. See [SSH](#ssh) and [Browser](#browser).

</details>

#### Desktop window keys

The Web UI keys, plus:

| To | Keys |
|---|---|
| Undo, redo (macOS) | **Cmd+Z**, **Shift+Cmd+Z** (Edit menu) |
| Cut, copy, paste, select all (macOS) | **Cmd+X**, **Cmd+C**, **Cmd+V**, **Cmd+A** (Edit menu) |
| Quit (macOS) | Close the window. **Cmd+Q** does nothing: the app menu has no Quit item, so a quit cannot skip the stop that records what a restart restores. |
| Close (Windows) | The window's close button, **Alt+F4**, or the taskbar's Close |
| Translate a selection | Right-click, **Translate**. See [Translate](#translate). |
| Find | **Ctrl+F** or **Cmd+F**. The window has no find of its own. |

#### Typing, history and drafts

| Behaviour | TUI | Web UI |
|---|---|---|
| Prompt history | This conversation's prompts, sent here or by another client, read back from the log | Same |
| History kept | Every entry, until you switch conversation | Up to 200 entries per conversation |
| Consecutive duplicates | Stored once | Stored once |
| Leaving a recalled prompt | **Down** past the newest restores the draft you had | Same |
| Editing a recalled prompt | Does not end recall: **Up** on the top row recalls the next older prompt, and the edit is lost | Ends recall |
| Unsent draft | Kept per conversation, restored when you switch back | Same |
| A prompt queued or refused as busy when you switch away | Goes back into its own conversation's box, ahead of the draft, unsent. Text only; attached images are dropped. | Same |
| A prompt sent during a turn | Shown at once; delivered at the next tool boundary, in order. If the turn ends first, it starts the next turn. | Same. Images cannot be sent during a turn. |

* No separate history file is written.
* Inside a multi-line prompt, the arrows move the cursor. Web UI: once recall starts, they keep walking history. TUI: a recalled prompt puts the cursor at its end, so after a multi-line one **Up** moves within it until the cursor reaches the top row.
* See [Redirecting a turn while it runs](#redirecting-a-turn-while-it-runs).

#### While a turn runs

| Shown | TUI | Web UI |
|---|---|---|
| What is running | A line under the prompt box: the running tool and how long it has run, or `thinking`, or `working`, then `esc to cancel` and `(N queued)` | The status bar. See [Status bar under the prompt](#status-bar-under-the-prompt). |
| Background tasks | The same line: `N background tasks (/tasks to inspect)`, with one task's current step | The right panel |
| Each tool call | A transcript line `▸ <tool>  <argument>`. A finished `edit` or `write_file` adds its diff. | A tool card |
| Who and what | A status line under the box: `agent: <name>  ·  model: <model id>`, then `effort: <level>` when one is set, `context: <percent>` once a reply reported usage (amber past 70%, red past 90%), and `<n> tok/s` when `show_tps` is on | The status bar |

* Both clients follow new output only while the transcript is at the bottom. Scrolling up pauses following; returning to the bottom resumes it. Sending a prompt or opening a conversation moves to the bottom.
* Web UI: **↓ latest** jumps to the bottom. Background-task windows follow the same way.
* Web UI: a conversation opens with its most recent events. **Load the whole conversation** reloads from the first event. Switching conversation returns to the recent view.
* TUI: switching agent with **Tab** changes only the status line and adds nothing to the transcript. A setting nobody has touched is not named on it.
* Compaction changes what the model is sent, not the log. The whole transcript stays until the conversation is deleted. See [Context window management](#context-window-management).

<details>
<summary>Details: a turn lost while the stream was away</summary>

* Both clients reconnect to the daemon by themselves.
* When the stream comes back during a turn, the client asks the daemon whether the conversation is still busy.
* A daemon that restarted, crashed, or took over from an update that did not finish never ran that turn, and nothing would end it. The client ends it after a one-second grace, so a `turn.done` already on its way arrives first.
* Ending it: prompts sent into the turn are marked not sent, running tool rows stop, an open permission question or model question closes, a reasoning block folds, and the line `[the localcode running this turn is no longer running it; the turn did not finish]` is added.
* A turn the client was only watching has its reasoning block folded and nothing said.
* A reconnect the turn survived changes nothing.
* During an update's handoff, a conversation the old daemon is still finishing is reported busy, so it is not mistaken for a lost turn.
* The TUI also asks the daemon for its agents again after a reconnect, as the Web UI does.

</details>

#### A question from the model

With [Smart Agent](#smart-agent) on, the model can ask you a question with `ask_user`: 2 to 4 options, most recommended first. The turn waits.

| | TUI | Web UI |
|---|---|---|
| Shown | Below the prompt box, with numbered options | In the transcript, with numbered options |
| Answer | **1** to **4** on an empty prompt, or type an answer and press **Enter** | The next message you send, a number or your own words |
| Text size | n/a | The model's reply size: follows the **Reading** text size, not **Interface** |

* An answer that fails to reach the daemon puts the question back, so the next message answers it again.
* Once the daemon says it is not waiting on the question, its line says `(left unanswered)` and the next message is an ordinary prompt.
* The model asks one question at a time, and a turn ends only after its question is resolved. A new question, or the end of a turn, does the same to an older one still open. The TUI also lets go of a question at the end of a turn.
* Stopping the turn cancels the question.

#### When a permission request appears

Without rules, a request appears for: `write_file`, `edit`, `bash` other than a plain `git` command, `Orchestrate`, `Schedule`, `Debate`, MCP tools, a path outside the workspace, `memory_save` and `memory_forget` in user scope, and `browser` opening a file outside the workspace (asked as a `read_file`). `ssh`, `powershell`, `rdp` and `apps` ask inside the tool, under the rule keys `ssh_connect`, `ssh_input`, `powershell_input`, `rdp_connect`, `rdp_input` and `apps_input`. Any client attached to the conversation can answer; answering closes it on the others. Rules: [Fine grained permission rules](#fine-grained-permission-rules).

### What stop reaches

**Esc** or the stop button ends the turn, and the tool it is inside.

| Tool | A stop |
|---|---|
| `bash`, `check` | Kills the command's whole process group, not only the shell that started it |
| `grep`, `glob` | Stops at the next directory entry; a scan inside one large file stops every few thousand lines. A pattern with no `**` goes to the standard library's glob, which cannot be interrupted: the call returns at once and that glob finishes unread. |
| MCP tools | Sends the cancellation to the server. A server that ignores it holds the turn until it answers. |
| `Task`, `Orchestrate`, `Debate` | Cancels the sub-agent's turn and its tools |
| A permission prompt | Withdraws the question from every client and ends the turn |
| `read_file`, `write_file`, `edit` | One file each: nothing long to interrupt |

* Queued prompts are dropped with the turn. The transcript records `[cancelled]`.
* A tool stopped before it started records `not run: the turn was cancelled`. A `bash` or `check` command stopped part way keeps what it printed, followed by `(no exit status: cancelled)`.
* **Ctrl+B** in the TUI is the other answer while a turn waits on one sub-agent: the turn stops waiting and goes on, and the sub-agent keeps running. Its answer is not delivered to that turn; it lands in the task, readable with `/tasks <id>`.
* During a debate, **Ctrl+B** lets go of every reviewer still reading and the debate ends. **Esc** throws their work away.

### Running a skill

Type a skill's name as a command. The model does not have to decide to call the `Skill` tool.

| Command | Effect |
|---|---|
| `/skill` | Lists skill names and descriptions, with no model call |
| `/<skill name>` | Runs that skill, for example `/pdf-tools` |
| `/<skill name> <request>` | Runs it with your request, for example `/pdf-tools merge a.pdf and b.pdf` |
| `/skill <path> [request]` | Runs that file as a skill for this turn without installing it, for example `/skill ~/notes/scratch.md` |

* The transcript keeps the short command. The skill body goes only to the model.
* `/skill <name>` is the older spelling of `/<name>` and still works.

**Running a file.** `/skill <path>` parses the file as a skill and runs it as a registered skill runs. Nothing is registered: the next turn, `/skill` and completion do not know it.

| Rule | Detail |
|---|---|
| Name or file | A registered name wins over a file of the same spelling. A bare word is a name. |
| Path shapes | `./scratch.md`, `notes/scratch.md`, `/tmp/scratch.md`, `~/notes/scratch.md`: a slash, a backslash, a dot, or a leading `~` |
| Resolution | `~` is your home; a relative path resolves against this conversation's workspace |
| File name | Any; it need not be `SKILL.md` |
| Identity | The path. Frontmatter `name` and `description` are advisory; the model text quotes the path. |
| Outside the workspace | Asks first, through the outside-read boundary `read_file` uses: the prompt names the file and says its contents become instructions. Approving a directory covers later files under it. |

<details>
<summary>Details: an outside file with nobody to ask</summary>

* No question is asked when an approval, the `read_outside` switch or `skip_all` already covers the path. A task is covered by its parent's `read_outside`, `skip_all` and approved directories.
* `localcode run`: refused at once.
* A scheduled run: refused after a five-minute wait, long enough to answer the copy of the question mirrored into the booking conversation.
* A background task: its question is mirrored into the conversation that started it and waits until somebody answers or the task is cancelled. A yes runs the file.

</details>

**Completing a name.** Type part of one and press **Right**. Again for the next match; after the last, the prefix you typed comes back.

```text
/p     ->  /pdf-tools  ->  /plan-review  ->  /pptx  ->  /powershell  ->  /permission-skip-all  ->  ...  ->  /p
```

* Candidates: skills, custom commands, the daemon's commands, and the client's own (TUI: its local commands; Web UI: `/help`, `/version`, `/agent`, `/commands`). A name in two lists appears once. `/sm` gives `/smart-agent`, `/perm` gives `/permission-skip-all`.
* The hint under the prompt shows the first match and the match count. Editing the text restarts completion.
* It completes the word at the cursor, inside a sentence too: `read the mail, then run /tidy-context`. The rest of the prompt is unchanged.
* The cursor must be at the end of the word. Inside a word, **Right** moves the cursor.
* Complete a command before adding a Korean particle: the cursor in `/tidy-context를` does not complete.
* A path component (`internal/tui/co`, `/Users/me/co`) does not complete. An ambiguous prefix such as `read /u` may.

### `/init`

`/init [what to focus on]` has the model scan the repository and create or improve `AGENTS.md` at the project root.

| What it reads | What it writes |
|---|---|
| README and `docs/`, build manifests and lockfiles, CI and pre-commit configuration, the order of build, lint and test commands, monorepo boundaries, other agents' rules files (`CLAUDE.md`, `.cursorrules`, `.cursor/rules/`, `.github/copilot-instructions.md`) | Build, lint and test commands, an architecture overview, the conventions the repository follows. An existing `AGENTS.md` is improved in place. |

* Text after `/init` is added to the request and takes precedence over the general guidance: `/init focus on the test setup`.
* The transcript shows only what you typed.
* It writes a file, so expect a `write_file` or `edit` permission prompt.
* A new `AGENTS.md` beside an existing `CLAUDE.md` replaces it as the project rules file: in one directory `AGENTS.md` wins.

### Custom commands

A markdown file `<name>.md` in a commands directory becomes `/<name>`. Project: `<project>/.localcode/commands/<name>.md`, which wins over the same name elsewhere. Every project: `~/.localcode/commands/<name>.md`. The other five directories: [Where skills, commands and global rules are read from](#where-skills-commands-and-global-rules-are-read-from). The format is opencode's.

```markdown
---
description: Run only the tests matching a pattern
agent: build
model: my-strong-model-id
---
Find the tests matching `$ARGUMENTS` and analyze the results.
Relevant source: @internal/agent/loop.go
Currently failing: !`go test ./... 2>&1 | grep FAIL`
```

| Frontmatter | Meaning |
|---|---|
| `description` | One line shown by `/commands`. Optional. |
| `agent` | Runs this one turn as that agent: its profile, system prompt and tool restrictions. The conversation's agent is unchanged. Optional. |
| `model` | Forces another model ID for this one turn, ignoring the profile. Optional. |
| `model_invocable` | Lets the model run this command. Off unless set. Refused for a command containing a `` !`shell command` ``. Needs [`/model-invocable`](#model-invocable) on too. Optional. |

| Token in the body | Replaced with |
|---|---|
| `$ARGUMENTS` | The whole argument string |
| `$1` through `$9` | Positional arguments, split on whitespace |
| `` !`shell command` `` | That command's stdout, run in this conversation's workspace |
| `@path` | That file's contents, resolved against this conversation's workspace, not the command file |

* `/hello World` sends the body with `$1` and `$ARGUMENTS` both `World`. The transcript shows only `/hello World`.
* `/commands` lists what is registered. `/reset-skills` picks up a new or edited file.
* A built-in command of the same name wins, except `/review`. Rename a custom `clear` or `rewind`.
* `` !`cmd` `` in a template is one of two meanings of `!`. The other is the [shell escape](#shell-escape) typed at the prompt.

### Shell escape

`!<command>` runs a shell command in the conversation's workspace and puts the output in the conversation, with no model call: `!git status`, `!cat ~/abc.txt`. The model sees it on the next turn.

| Form | Result |
|---|---|
| `!<command>` | Runs it. Permission rules are not consulted, `deny` included. |
| `!!<text>` | Sends `!<text>` to the model as an ordinary message |
| `!` alone | Says what to run instead |
| Empty output | `(no output)` |
| A failure | Its exit status |
| A command past the `bash` tool's 2-minute timeout | Reported as killed |

**Output limits:** the `bash` tool keeps at most 4 MiB of output (the first and last halves). The conversation keeps at most 128,000 bytes of that: the start and the end, with a note saying how many bytes were left out.

* It is a person's shell escape, like an editor's: what you could run in your own terminal. A model can never cause one.
* Text a model wrote is answered as text when it starts with `!`, never run: a delegated task, a prompt booked with the `Schedule` tool, and the prompt in a `/schedule` line the model runs through the `Command` tool. See [Scheduled tasks](#scheduled-tasks).
* Refused while a turn runs in the conversation.

### `/tasks`

TUI only. Background tasks of this conversation, with no model call: `/tasks` from client state, `/tasks <id>` and `/tasks cancel <id>` from the daemon. The Web UI shows the same tasks in the right panel; see [Background tasks](#background-tasks).

| Command | Effect |
|---|---|
| `/tasks` | Every background task here: status, agent, prompt, and what a running one is doing now |
| `/tasks <id>` | Everything that task has produced so far, while it runs too |
| `/tasks cancel <id>` | Stops a running task. Its status turns `cancelled` when the stop reaches its next step. |

* Background tasks write no transcript lines in the TUI. A running one shows on the line under the prompt box.
* A task's permission request appears in this conversation with the task's id. Answering it lets the task continue.
* Tasks run in child conversations and do not hold this conversation's turn. A new prompt can run while they continue.
* `/tasks` runs during a turn too.
* Limit: a task that was running when its localcode stopped without finishing it (a crash, a forced quit) stays `running` in the TUI, and keeps the line under the prompt box. Nothing in localcode runs it, so `/tasks cancel <id>` stops nothing.

### `/memory`

| Form | What it does |
|---|---|
| `/memory` | Shows session, project and user memory: where each lives, notes against limits, the archive, retirements, notes not used lately, and the notes as this conversation's model is shown them. No model call. |
| `/memory tidy` | The model reviews every note and, one at a time, merges duplicates, corrects what the code contradicts, forgets what no longer helps, and moves notes to the right scope or type. Replaced and forgotten text goes to the archive. |

* Any other argument is refused and not sent to the model.
* With `auto_memory_enabled` false, `/memory tidy` says auto memory is disabled.
* See [Auto memory](#auto-memory).

### `/config`

Shows or flips four daemon-wide settings for this run. **Not saved**: each is back to config.json's value at the next start.

| Command | Effect | Saved by instead |
|---|---|---|
| `/config` | Shows the four values, with the auto delegation target | n/a |
| `/config auto_compact on\|off` | Automatic compaction | `/auto-compact` |
| `/config show_tps on\|off` | The tokens-per-second reading under the TUI prompt | Editing `show_tps` in config.json |
| `/config auto_delegate on\|off` | Auto delegation. See [Auto delegation](#auto-delegation). | `/auto-delegate`, or the settings window |
| `/config smart_agent on\|off` | Smart Agent. See [Smart Agent](#smart-agent). | `/smart-agent`, or the settings window |

* Only `on` and `off`, lower case.
* Any other name is refused with the usage line. `/config orchestrate` is refused: use `/orchestrate`.
* Each change records a `config.changed` event in this conversation, and the Web UI's status bar updates. A newly opened client reads the values from `GET /api/settings`.

### `/compact`

Replaces the model's context with a summary now, instead of at the automatic threshold. See [Context window management](#context-window-management).

| Command | Effect |
|---|---|
| `/compact` | Compacts with the default summarizing prompt |
| `/compact <instructions>` | Your instructions replace the built-in summarizing instruction for that one summary: `/compact keep only file paths` |

```text
Compacted. The model opens the next message with a summary of this conversation rather than the whole of it.
12 message(s) in its context replaced by 1.
Everything above stays in this conversation and in its log: scroll up, or reopen it later, and it is all still there. Summarizing is itself a model call, so the compaction's own tokens are in /usage.
```

* An empty conversation records an error and is unchanged.
* Success records a `compacted` event with `manual: true`.
* The transcript and log keep everything. The summarizing call's tokens count in `/usage`.

<details>
<summary>Details: provider differences</summary>

* OpenAI-compatible providers: a blank line separates the summary and the next prompt when adjacent same-role messages are merged.
* Bedrock and the Anthropic API: the summarizing call offers no tools, so the conversation's tool calls and results go to it as text. Both APIs refuse tool calls and results in a request that defines no tools.

</details>

### `/clear`

The model starts the next request with none of the earlier conversation. No model call. The conversation, its transcript and its log keep everything.

| | `/compact` | `/clear` |
|---|---|---|
| The model gets next | A summary of the conversation | Nothing |
| The transcript shows | Everything, plus a marker | Everything, plus a marker |
| Costs a model call | Yes | No |

* `/usage` totals are unchanged. The context gauge resets.

### `/rewind`

Undoes the last turn: the model loses that exchange, and files `write_file` and `edit` changed in it go back. Run it again to go back another turn.

| Target | Result |
|---|---|
| The conversation | The model no longer has that exchange. The transcript and log keep it. |
| Files | Every path `write_file` or `edit` changed goes back to how it was before the turn's first write, permissions included. A file the turn created is removed. |
| The prompt box | The undone prompt returns to the box of the client that ran `/rewind`, when the box is empty. Opening the conversation later does not put it back. |

**Not covered** (the reply lists what it could not restore; coverage follows [Claude Code's checkpointing scope](https://code.claude.com/docs/en/checkpointing)):

* Files `bash` wrote, moved, deleted or generated.
* A background agent's changes: checkpointed in its own child conversation.
* Your later edits to a restored path: overwritten. The reply lists those paths.
* Symlinks: skipped. So is a path that is a symlink now, or whose folder leads somewhere else now through a link put on its path, whatever it was when the turn changed it: the content would go to the link's target. `/redo` skips it the same way.
* Files over 8 MiB: recorded but not copied; reported as unchanged.

**Refused:** in a scheduled run, in `localcode run`, while a background child of the conversation runs, and while a turn runs. Use version control for anything beyond this.

### `/redo`

Puts back the turn `/rewind` just undid: the exchange returns to the model's context and the turn's files are written again.

| When | Result |
|---|---|
| Straight after a `/rewind` | The turn comes back, files and all |
| After anything else happened | Refused: the undone turn is gone for good. A local command such as `/usage` does not count. |
| Twice | Refused: nothing left to put back |
| A file `/rewind` could not restore | Not copied either way; the reply says so |

* Coverage is `/rewind`'s. What a rewind could not restore, a redo cannot put back.
* Refused in a scheduled run, in `localcode run`, while a background child runs, and while a turn runs.
* How: `/rewind` copies each file's current content just before it puts the earlier content back. Those copies are what `/redo` writes.

### `/review`

One turn reading a diff and saying what is wrong with it. Modifies nothing.

| Argument | Reviewed |
|---|---|
| none | Uncommitted changes, staged and unstaged together |
| `staged` | Staged changes |
| `head` or `last` | The most recent commit |
| anything else | Passed to `git diff` as typed: a revision, a range, a branch, a path |

* The range is named in the prompt. A range that turns up empty is reported, not replaced with another.
* Not [`/debate`](#debate), which sends the work to other agents in rounds.
* **A `review` command or skill of your own wins.** It is the one built-in that yields, so a `review.md` written before the built-in existed keeps working.

### `/model-invocable`

Whether the model may run commands itself. **Off by default.** Daemon-wide and saved to config.json.

```
/model-invocable on
/model-invocable off
```

Both the switch and a per-command opt-in are needed. A command the model runs is a separate turn in the same conversation, after the requesting turn ends.

| Kind | Opts in with |
|---|---|
| Built-in (`/compact`, `/usage`, ...) | Its name in config.json's `model_commands` |
| Custom command | `model_invocable: true` in its frontmatter |
| Skill | `model_invocable: true` in its frontmatter |

* No wildcards. A sensitive command such as `/permission-skip-all` needs its own entry.
* `model_commands` names may omit the slash; `compact` opts in `/compact`. A name that is no command never matches.
* The model's `Command` call must include the slash.
* Custom commands and skills never go in `model_commands`; they opt in from their own frontmatter.
* A custom command or skill named like a built-in is not offered, because the built-in answers first. `review.md` is the exception: your own answers before the built-in `/review`. A skill whose name has a space in it is not offered either.
* A command containing `` !`shell command` `` cannot be model-invocable: the substitution runs during rendering, outside the `bash` permission check. You can still run it.
* A command whose `@path` leaves its project (an absolute path, `~`, or `..`) cannot be model-invocable either: the file is read during rendering, without the question `read_file` asks. A symlink inside the project is not checked.
* Turning the switch on lists what the model may now run, and the commands refused with the reason.
* A model-run command cannot run another command.
* `/schedule` run by the model: the prompt it books runs as text, and booking from inside a scheduled run is refused. See [Scheduled tasks](#scheduled-tasks).

> The model chooses commands after reading files, command output and MCP results, which can be untrusted. Enable only commands whose automatic execution is acceptable. The switch and the list are not a prompt-injection guarantee.

### `/usage` totals

Token counts per model, with no model call. **Tokens only, never money.**

| Command | Counts |
|---|---|
| `/usage` | Every call in this conversation since it was created, repeatedly sent history included |
| `/usage all` | Every conversation this daemon holds |
| `/usage today` | Everything since midnight, local time |
| `/usage week` | The last 7 days |
| `/usage month` | The last 30 days |

| Figure | Meaning |
|---|---|
| `input` | Prompt the provider counted fresh |
| `cache read` | Prompt served from the provider's prompt cache. Most of the resent history under a working cache. Billed at the cache rate, below the input rate on Anthropic's models. |
| `cache write` | Prompt written to the provider's prompt cache. Billed at the cache rate, above the input rate on Anthropic's models. |
| `cache read or write` | Cached prompt a conversation logged by v0.145.0 recorded as one figure |
| `output` | What the model wrote |
| `total` | All of them |

* The status bar's context percentage is the latest request, not a total.
* A cache figure appears only when a provider reported one. Anthropic and Bedrock report reads and writes. An OpenAI-compatible server reports a read when it sends `prompt_tokens_details.cached_tokens`, and never a write.
* Archived conversations count, and so does a turn later undone.
* The Web UI's usage window draws the `/usage all` figures from `GET /api/usage`. Sub-agents, scheduled runs and debate reviewers count.

<details>
<summary>Details: forks, deletes, unreadable logs</summary>

* A fork copies its parent's log. Its own `/usage` includes the copied calls. `/usage all` counts them once, under the conversation that made them.
* Deleting a conversation removes its calls from `/usage all`, the copies in its forks included.
* Figures are read from the conversations' own logs when you ask. A log that cannot be read is named in the reply.
* With no calls yet, it says so.

</details>

### `/export`

Writes this conversation to a Markdown file and reports the path and line count.

| Command | File |
|---|---|
| `/export` | `<workspace>/session-<last 8 characters of the id>.md` |
| `/export <dir>` | `<dir>/session.md`, for an existing directory: `/export ~/Desktop` |
| `/export <file>` | That file. Its directory must exist. An existing file is overwritten. |

* `~` is your home. A relative path resolves against this conversation's workspace.
* A new file is written `0600`, like the session logs. An existing file is overwritten and keeps its own mode.
* Rendered from the conversation's log, so both clients produce the same file and an archived conversation exports too.
* An undone turn is not in the file.
* Tool output over 4000 bytes is cut, and the file says where. A folded reasoning block is a folded `<details>` section.
* Written to a file rather than printed, so the next request does not carry a copy of the conversation.

### `/mcps`

Which MCP servers this conversation uses. Saved with the conversation.

| Command | Effect |
|---|---|
| `/mcps` | Every configured server: connected or not, used here or not |
| `/mcps off <server>` | Its tools are not offered to the next request here. The server stays connected for other conversations. |
| `/mcps on <server>` | Offers its tools here again |

* A server added to config.json later arrives on.
* Off covers the sub-agents and scheduled runs the conversation starts.
* The server name is matched in any case.
* To stop a server for every conversation, remove it from config.json and run `/reset-mcp`.

### `/context`

What is in the request this conversation would send next, and what is not. No model call.

| Command | Shows |
|---|---|
| `/context` | The next request: included assets, sizes and reasons. Conversation sources beyond twelve are grouped into a count. |
| `/context all` or `/context excluded` | The same, plus excluded assets and reasons, and every conversation source |
| `/context <id>` | A request already sent, by the manifest id in the turn log's `prompt_manifest`: inclusion reasons, exclusions, hashes, warnings, provider lowering |

The report includes:

* Included assets, sizes and inclusion reasons, and totals by category.
* External content classified as data.
* Cache-order warnings.
* Tool schemas by built-in group and MCP server.
* Conversation size, reserved answer space and the context-window limit.
* Where the window figure came from: `context_window` in config.json, the server's report, or a guess from the model name with a hint to set `context_window`.
* What the next reply actually gets, when the window shrinks it below the reserved space.

* Only identities, sizes and reasons are printed. Asset bodies, project instructions and hook-injected content are not.
* Token counts are character-based estimates. Korean and Japanese may use substantially more.

<details>
<summary>Details: Smart Agent assets, manifests</summary>

Two assets exist only with [Smart Agent](#smart-agent) on:

| Asset | What it says |
|---|---|
| `smart.verify_policy` | Whether this conversation runs commands without asking. With permissions skipped, the model is told to run the project's checks and report what they said. Otherwise, to finish the change and offer the command. Test-related tasks are excepted in both. |
| `session.context_left` | Tokens left in the window, with separators, plus advice to read in ranges under 25 percent and to stop and describe the next step under 10 percent. Written only from usage the server reported. Last in the assembly order and the only turn-dynamic asset in the system block, so the cacheable prefix is unaffected. |

* Each prompt asset has a stable ID, source, trust class, request position and inclusion condition.
* With Smart Agent on, compaction names what its summary replaced: a skill body, a custom command's expansion, a spliced file and an instruction typed mid-turn all live in the conversation, so compaction removes them. The summary ends with a line listing them (up to six, then a count) and tells the model to load again what it still needs. The `compacted` event records the list under `replaced_assets`.
* The turn log records `prompt_manifest`, `prompt_assets` and `prompt_untrusted`. Full manifests are kept in `~/.localcode/manifests/` under the trace's retention.
* The same manifest ID on a different model family means the same prompt assembly was reused.

</details>

### `/llm-doctor`

For a local muse or gemma behind vLLM or another OpenAI-compatible server: what the server reports about itself, four canaries, and what changed since a baseline. Other models: it says so and sends nothing.

| Command | Effect |
|---|---|
| `/llm-doctor` | Runs the checks and lists differences from the baseline |
| `/llm-doctor baseline` | Keeps the last run as this model's baseline |

| Step | What it does |
|---|---|
| Server facts | `GET /v1/models` for the model id and `max_model_len`. On vLLM, `/version` and `/metrics`: version, KV cache dtype, preemptions, cache use, queue depth, requests finished by `stop` against `length`. A missing endpoint is reported as not offered. |
| Reasoning placement | Whether the server put reasoning inside the answer as `<think>…</think>` rather than in `reasoning_content`. Canaries are judged with that block split off. A change against the baseline is reported only when both runs saw reasoning. |
| Fingerprint | The answer's `system_fingerprint`, which on vLLM names the build and parallelism. Often the only server fact behind a gateway. |
| Canaries | Four requests with known right answers: a structured tool call, a one-line code fix, an exact one-word reply, a count that must stop by itself. Each sent twice, judged pass, FAIL or inconclusive. |
| Sampling | Muse: temperature 1.0, `top_p` 0.95, `top_k` 64, and `Reasoning strength: high` in the system prompt (its vLLM recipe). Gemma: temperature 0 with a seed. The report names the sampling used. |
| Baseline | Later runs list what differs: server facts, fingerprint, each canary's verdict, and localcode's own version. |

* Runs are kept in `~/.localcode/doctor/`, one file per model.
* A failing canary's request is written beside them, for replay with `curl`. The printed `curl` line has a blank where the `api_key` and each [`headers`](#provider-headers) value go; they are never printed.

<details>
<summary>Details: inconclusive verdicts, what the report can claim</summary>

* A canary whose whole token budget went to reasoning, in `reasoning_content` or in a `<think>` block, never produced an answer: inconclusive.
* A canary that passed once and failed once: inconclusive.
* An inconclusive verdict counts as neither pass nor failure against the baseline. A move into or out of inconclusive is still listed as a difference.
* A baseline kept before reasoning placement was recorded says nothing about placement.
* The report can say "the server reports different facts" and "the same request now gets a different answer". The cause is in the server's flags and logs, which a client cannot read, and the report does not claim one.
* The first run is not made the baseline automatically: a run taken while the model misbehaves would make the next healthy one look like the change.

</details>

### The switches

On/off commands, answered by the daemon, so the TUI and the Web UI share them. No argument flips the switch. Saved as the [Command reference](#command-reference) says.

**Daemon-wide**, saved to config.json (the `--config` file, else `~/.localcode/config.json`):

| Command | Setting | Default | What it does |
|---|---|---|---|
| `/smart-agent` | `smart_agent` | off | The work-order prompt, the enhanced tools (paged reads, `update_plan`, `ask_user`), the fallback chain, the trace, prompt cache markers and the guards. It delegates nothing. See [Smart Agent](#smart-agent). |
| `/browser` | `browser` | off | The browser in the desktop window's browser panel, for the model. Off closes the browser and every tab. See [Browser](#browser). |
| `/browser restore` | `browser_restore` | on | A restart opens each conversation's browser tabs again. See [Restoring after a restart](#restoring-after-a-restart). |
| `/ssh` | `ssh` | off | SSH connections for the model, in the SSH panel. Off closes every connection. See [SSH](#ssh). |
| `/ssh restore` | `ssh_restore` | on | A restart opens each conversation's SSH connections again |
| `/powershell` | `powershell` | off | PowerShell terminals for the model, in the PowerShell panel. Windows only; elsewhere it saves and does nothing. Off closes every terminal. See [PowerShell](#powershell). |
| `/rdp` | `rdp` | off | Remote desktops for the model, in the desktop window on Windows; elsewhere it saves and does nothing. Off closes every connection. See [Remote desktop](#remote-desktop). |
| `/apps` | `apps` | off | Application windows on this computer that you connect, for the model. Windows and macOS; elsewhere it saves and does nothing. Off disconnects every app. See [Apps on this computer](#apps-on-this-computer). |
| `/orchestrate` | `orchestrate` | off | The specialist roster, `Task`, `TaskBackground`, `TaskCollect`, the delegation policy and `Orchestrate`. The reply names the agents it can delegate to, or says there are none. See [Orchestration](#orchestration). |
| `/auto-delegate` | `auto_delegate` (`enabled`) | off | Sends matching prompts to a cheaper agent. The reply names the target, or says no `auto_delegate` block is configured. See [Auto delegation](#auto-delegation). |
| `/keep-going` | `keep_going` | on | Carry-on nudge for models whose ID contains `muse`. The reply says what it means for this conversation's model. See [A model that stops mid-task](#a-model-that-stops-mid-task). |
| `/fold-thinking` | `fold_thinking` | on | Every model's reasoning, except a profile's that sets `"fold_thinking": false`, as a labelled block that folds. See [What the transcript shows](#what-the-transcript-shows). |
| `/thinking` | `show_thinking` | on | Whether clients draw the model's reasoning |
| `/timestamps` | `show_timestamps` | off | A time beside each turn boundary in the Web UI |
| `/repeat-limit` | `repeat_limit` | off | Steps in a row that only repeat earlier tool calls before a turn ends. `on` is 3; `<steps>` is 1 to 50; `off` or `0` never ends one; `default` is off. Bare, it reports the value. See [A model that repeats itself](#a-model-that-repeats-itself). |
| `/auto-compact` | `auto_compact_enabled`, `auto_compact_percent` | on, 50 | Automatic compaction. A number from 10 to 95 sets the threshold and turns it on: `/auto-compact 70`. |
| `/model-invocable` | `model_invocable` | off | Whether the model may run commands itself. Each command still needs its own opt-in. See [`/model-invocable`](#model-invocable). |

**Per conversation**, saved with the conversation. config.json holds the defaults for a conversation that has not set its own. See [The four switches](#the-four-switches).

| Command | Switch | Default key | Allows without asking |
|---|---|---|---|
| `/permission-skip-all` | `skip_all` | `skip_permissions` | Everything, the workspace boundary included |
| `/permission-skip-tools` | `skip_tools` | `skip_tool_permissions` | Every tool prompt, but not a path that leaves the workspace |
| `/read-outside` | `read_outside` | `read_outside_workspace` | Reading outside the workspace. `mem-clear` forgets approved directories. |
| `/write-outside` | `write_outside` | `write_outside_workspace` | Writing outside the workspace. `mem-clear` forgets approved directories. |

**Never saved:** `/debug-log` (off at every start; see [Debug log](#debug-log)) and [`/config`](#config).

* Where a daemon-wide switch is saved: the `--config` file, or `~/.localcode/config.json`, the file "Always allow" writes to. A project's `.localcode/config.json` is never written, so a value set there wins again at the next start.
* No config file to write (as in `localcode run`): the change applies with `(this run only: no config.json to save it in)`.
* A write that fails: the change still applies, and the reply names the file and the error.
* `/permission-skip-all on` says that shell commands and outside paths no longer ask. `deny` rules and the credential-file guards still apply.
* A switch set to the value config.json already gave says so, and becomes this conversation's own setting.

### Status, workspace and reload commands

Daemon commands that report on the install or act on it.

| Command | What it does |
|---|---|
| `/status` | Every configured MCP server with its state (connected, degraded, disconnected) and last error, then the skills, the custom commands, the profiles with the model each names, and the workspace |
| `/debug` | One unstyled block for a bug report: version, platform and Go runtime, conversation, agent, model, effort and where it was set, workspace, config path, MCP servers configured and connected, skill and command counts |
| `/workspace [<path>]` | Shows this conversation's directory, or moves it. Takes `~` and relative paths; refuses anything that is not an existing directory. The Web UI's workspace dialog uses the same resolver. Held while a turn runs. See [Switching the workspace directory](#switching-the-workspace-directory). |
| `/update` | Installs the newest release and moves this daemon onto it. The new version takes the address, this one finishes what is running, and the next message goes to the new one. The desktop window reloads onto it and stays open. See [Checking for updates](#checking-for-updates). |
| `/reset-mcp [server]` | Stops the MCP servers, re-reads their configuration from config.json, reconnects and swaps the tools. With a name: reconnects that server alone, with the configuration it is running, and leaves the others connected. |
| `/reset-skills` | Reloads skills and custom commands from disk for the default workspace, and names every directory searched |

<details>
<summary>Details: /update and /reset-mcp edge cases</summary>

* `/update` on a daemon reached over `--server`, where no handoff is possible, installs through the platform's installer or restarts instead. It then refuses while anything runs anywhere on that daemon, naming what it found.
* The download is checked against the release's SHA-256 before it runs.
* A packaged build, or a TUI attached to another machine's daemon, answers that it cannot install updates for itself.
* `/reset-mcp`: a server removed from the file takes its tools with it; one added connects. The status indicator follows.
* `/reset-mcp <server>`: the reply says whether it came up, and why not. A server whose retry failed has no tools until a retry succeeds. A call already running does not reconnect it.
* A call running when `/reset-mcp` stops the servers fails and says to make the call again.
* Only the form with no name reads an edited config.json.
* A skill or command installed or edited mid-run applies after `/reset-skills`, and completes like any other.

</details>

### Other local commands

Commands the TUI or the Web UI answers without the daemon. Listed with arguments and aliases in the [Command reference](#command-reference). These do not enter the conversation's log.

| Command | TUI | Web UI |
|---|---|---|
| `/help` | Its own commands, then the daemon's with their arguments | Same, plus the keys and drag-and-drop |
| `/version` | The daemon's version, from `GET /api/version`. Over `--server` this can differ from your local binary. | Same |
| `/agent [<name>]` | Lists agents, or switches. **Tab** cycles. | Same. See [Switching agents with Tab](#switching-agents-with-tab). |
| `/commands` | Custom commands from the seven commands directories | Same |
| `/model` | Bare: a picker of agents and models in one list. An agent name switches agent; anything else is a profile for the daemon's `/model`. | Goes to the daemon's `/model` |
| `/effort-set [<level>]` | Picker of this model's levels, or sets one. See [Effort](#effort). | The `effort:` control |
| `/session [<id>]` | Picker of conversations, or switches. See [Switching sessions](#switching-sessions). | The left panel |
| `/new` | Starts a conversation and switches to it | The New button |
| `/rename <title>` | Names this conversation | The **rename** button on the card |
| `/fork` | Copies this conversation into a new one and switches to it | The fork button |
| `/delete` | Deletes this conversation for good, no confirmation. `/archive` is the reversible one. | The delete button, which asks |
| `/archive` | Puts this conversation away; it keeps everything. See [Archiving a conversation](#archiving-a-conversation). | The archive button |
| `/retrieve [<id>]` | Picker of archived conversations, or brings one back | The archive list |
| `/tasks` | See [`/tasks`](#tasks) | The right panel |
| `/exit`, `/quit`, `/q` | Leaves | Unknown command |
| `exit`, `quit`, `:q` | Leaves, also during a turn. A bare `q` is an ordinary message. | `exit` and `:q` print a note when no turn runs (close the tab yourself); during a turn they go to the model as a message; `quit` is an ordinary message |

* TUI aliases: `/agents` for `/agent`; `/models` and `/mo` for `/model`; `/sessions`, `/resume` and `/continue` for `/session`; `/clear-session` for `/new`; `/quit` and `/q` for `/exit`. `/help` lists one name per command.
* Two commands that do start a model turn are not client commands: `/skill <path>` runs the file's body as a turn, and `/debate` books rounds of them.

### What the transcript shows

Three daemon-wide switches decide how reasoning and time are drawn, saved to config.json so every client and browser shows the same.

| Command | Effect | Default |
|---|---|---|
| `/thinking [on\|off]` | Whether clients draw the model's reasoning while it arrives | on |
| `/fold-thinking [on\|off]` | Whether a model's reasoning is a labelled block that folds when the answer starts. A profile that sets `"fold_thinking": false` keeps its own open. | on |
| `/timestamps [on\|off]` | Whether a time is shown beside each turn boundary in the Web UI | off |

| Model | Web UI and desktop window | TUI |
|---|---|---|
| Any model whose profile does not set `"fold_thinking": false`; `/fold-thinking` on | A block headed THINKING with its running time, the text held to six lines while it streams and drawn as markdown (lists, headings, tables, code). Folds to one line, THOUGHT FOR 12s, when the answer starts. Click the line to open it. | A block headed "Thinking · 4s" with the last six lines, as plain text. Folds to "Thought for 12s". **Ctrl+O** opens every folded block, and folds them again. |
| A profile that sets `"fold_thinking": false`, or `/fold-thinking` off | The reasoning in a muted block, open above the answer, as plain text | `thinking` on the busy line, nothing in the transcript |

* `/thinking off` hides reasoning; it does not change what the model does or what is kept. [`/effort`](#effort) changes how much reasoning there is. Turned back on mid-turn, the rest of the reasoning shows.
* The TUI shows no times on turn boundaries, so `/timestamps` does not affect it.

**Diffs.** A finished `edit` or `write_file` shows what it changed: removed lines (`- `) and added lines (`+ `), with one unchanged line around each change.

| Call | Shown |
|---|---|
| `edit` | The replaced text and the new text, from the call's arguments |
| `write_file` that created a file | Every line, as added. Only under Smart Agent, whose result says the file was created. |
| `write_file` that replaced a file | The changed lines. A run of unchanged lines between two changes shows as its count (`⋯ 12 unchanged lines`). Only for a text file of at most 64 KiB; either side over 400 lines shows no diff. |

| Limit | Web UI | TUI |
|---|---|---|
| Lines drawn | 100, in the tool's card, folded | 20 in the transcript, then how many more |

<details>
<summary>Details: when a block folds, what is logged, control characters</summary>

* A reasoning block folds when its end arrives, the answer's first text arrives, the message ends, a tool starts, the next prompt arrives, or the turn ends, whichever is first.
* The time is the daemon's, from the block's first reasoning token to its end. A block folded before its end arrives shows the client's own time since its first token.
* TUI: **Ctrl+O**'s choice lasts until you switch conversation. A conversation opened in the TUI starts with its blocks folded.
* A folding reasoning block is written to the log when it ends, whole, with its time, as one `thinking.block` event. A reload, a reconnect or a later visit draws each block folded where it was, and `/export` writes it as a folded `<details>` section.
* A block cut off by an error or a stop is kept as far as it got.
* The model is never sent a logged block. A history rebuilt from the log after a restart leaves it out.
* Reasoning a profile keeps open, and any with `/fold-thinking` off, is broadcast only: a reload shows the answers without it.
* A replaced file's old text is recorded beside the result for the diff. It goes to the clients and the log, never to the model.
* The TUI draws a diff row's control characters as escapes (`\x1b`, `\u202e`), as a permission prompt does. A carriage return ending a line (a CRLF file) is not drawn.

</details>

### Replies in the terminal

The TUI draws replies as markdown: CommonMark with GitHub's tables, strikethrough, task lists and bare links. Only the screen changes: `/export` and the log keep the markdown as written.

| Written | Drawn |
|---|---|
| `# Heading` | Bold, without the `#` |
| `**bold**`, `*italic*`, `~~struck~~` | Bold, italic, struck through. A style inside another keeps both. |
| `` `code` `` | Green |
| A fenced or indented code block | Two columns in from the margin, never reflowed. Keywords, strings, numbers and comments tinted for Go, JavaScript and TypeScript, Python, shell and JSON. |
| `- item`, `1. item`, `- [ ] task` | `•`, `1.`, `☐` and `☑`, nested items under their parent |
| `> quote` | A faint bar at the left |
| `[text](https://example.com)` | The text underlined, then the address in parentheses |
| `![alt](address)` | `[alt]`, then the address |
| A table | A box with columns aligned as the delimiter row says and cells wrapped to fit. A table whose columns cannot share the width is drawn one row at a time, a `header: value` line per cell. |
| `---` | A faint rule across the window |
| HTML | Shown as written |
| `$\rightarrow$` and other LaTeX symbols | The symbol (`→`). A formula with no plain-text form keeps its dollars. Code is left alone. |

* Prose wraps to the window. A word wider than the window gets its own line and is not cut.
* An indented line straight after prose continues the paragraph, as in CommonMark. Code keeps its lines in a fence, or after a blank line.
* A control character in a reply is dropped, so the terminal never obeys an escape sequence a model wrote. A carriage return is dropped too, after `\r\n` becomes a line end.
* Tool lines, command output, reasoning, the model's questions, the busy line and errors show such characters as their escapes (`\x1b`, `\r`), and the bidirectional marks too (`\u202e`). An emoji's joiners and variation selectors stay, so it is drawn as one. A permission prompt escapes those as well.
* An error under the prompt box shows ahead of the background tasks' line, and goes at your next **Enter**.

### Sampling: `temperature`, `top_p`, `top_k`

Profile fields that set the sampling recipe. Leave one out to send nothing for it.

```json
{ "provider": "lmstudio", "model": "muse-glimmer-30b", "temperature": 1.0, "top_p": 0.95, "top_k": 64 }
```

| Setting | Values | OpenAI-compatible | Anthropic | Bedrock |
|---|---|---|---|---|
| `temperature` | Any number; `0` or unset sends nothing | `temperature` | `temperature` | Inference config |
| `top_p` | Above 0, at most 1 | `top_p` | `top_p` | Inference config |
| `top_k` | 0 or more; `0` is sent (no limit on vLLM) | `top_k`, a vLLM extension outside the OpenAI schema, sent only when set | `top_k` | `additionalModelRequestFields` |

* All three are dropped while a Claude model is reasoning: the API decides sampling then and refuses a request that also sets it. One profile can carry a recipe and ask for reasoning.
* `top_p` or `top_k` out of range stops the config load. `temperature` has no load-time bound and is passed as written.
* muse's vLLM recipe is temperature 1.0, `top_p` 0.95, `top_k` 64.

### Where localcode may connect

`network.egress` limits **localcode's own** outbound connections: model providers, remote MCP servers, the update check. Permission rules say which tool on which path; this says which hosts.

```json
{
  "network": {
    "egress": {
      "enforced": true,
      "allow": ["api.anthropic.com", "*.internal.example"]
    }
  }
}
```

| Rule | Behaviour |
|---|---|
| `host.example` | That host exactly |
| `*.base` | Any sub-domain of `base`, and `base` itself. The only wildcard. A `*` anywhere else, `*.` alone, and `*..base` are refused when the config loads. |
| A scheme or a port in a rule | Refused when the config loads |
| Loopback | Always allowed, no entry needed |
| `enforced: false` | The list is inert: write and read it back before relying on it |
| `enforced: true` with an empty list | Refused: it would turn off every provider |
| A proxy | Both the destination and the proxy host must be allowed. Applies to `HTTPS_PROXY`, and to the Windows proxy settings the update check follows. See [Proxies and networks that block GitHub](#proxies-and-networks-that-block-github). |
| A refused connection | The error names the host and where to change the list |

* A project config.json's `network` block replaces the global one entirely (unlike `permission` and `mcp_servers`, which merge entry by entry). A project with any `network` object discards the home egress list, so a project can widen or switch off what the global file enforces.

**Not covered:**

| Not covered | What does bound it |
|---|---|
| A shell command's own connections (`curl`, a package manager, a test suite) | The permission prompt on `bash`, then the operating system: a firewall, a network namespace, or a proxy the child inherits. A name-based block on commands would be defeated by a script or another binary name. |
| An MCP server started as a subprocess | The same: it is a child process. A remote MCP server is covered. |
| The [browser](#browser)'s pages | A `deny` rule for `browser`: the browser sends no HTTP request to a URL it matches. WebSockets are not checked. The browser is off unless switched on. |
| [SSH](#ssh) hops past the first | `network.egress` applies to the first host localcode dials. Later hops are dialed by the jump host. A command in an SSH terminal runs on another machine. |
| [Remote desktop](#remote-desktop) connections | Windows' own Remote Desktop client dials them, and `network.egress` is not applied. An `rdp_connect` deny rule bounds which computers the model may connect to. |

### What a session log holds, and who can read it

A conversation's log is the whole conversation, readable only by your account, kept until you delete it.

| Held | Detail |
|---|---|
| Every prompt, reply and tool result | As sent and received |
| Every model's reasoning blocks, except a profile's that sets `"fold_thinking": false` | While `fold_thinking` is on |
| A replaced file's old text | For the clients' diff, when it was text of at most 64 KiB. Never sent to the model. |
| A compaction summary | In full, so a restart can rebuild the model's history from it: a condensed copy of everything above it in one event |

| Property | Value |
|---|---|
| Location | `~/.localcode/sessions/<id>.jsonl` and `<id>.meta.json` |
| Modes | Files `0600`, directory `0700`. Opening the store narrows an existing directory and its `.jsonl` and `.meta.json` files to these, best effort. Files the store does not write are left alone. |
| Retention | Manual. Nothing is deleted on a timer, except a repeating schedule's run transcripts past its `--keep` (default 10). See [Repeating tasks](#repeating-tasks). |
| Removing one | The delete button, `/delete` in the TUI, or deleting the files under `~/.localcode/sessions` |
| `/archive` | Not deletion: hides the conversation from the list and keeps everything |

## Part 5. Sessions

A session is one conversation. It is kept on disk, shared by every client on the daemon, and restored after a client or daemon restart. Archive a session to put it away without deleting it. Delete removes it and every background task under it, for good.

### Switching sessions

Every client resumes any session on the daemon from its own event log.

| Client | How |
|---|---|
| Web UI and desktop window | Click a card in the session panel. The transcript, agent, workspace and status bar switch together. See [Left panel: sessions](#left-panel-sessions). |
| TUI, at startup | A numbered list of sessions appears when any exist. Type a number to resume one. |
| TUI, while running | `/session` opens a picker. |

* A conversation on screen that another window deletes is replaced by the first one left, with its agent and workspace, or by a new one when none is left (Web UI and desktop window).

| TUI startup list: type | Effect |
|---|---|
| A number | Resumes that session |
| `n`, or an empty line | Starts a new session |
| `d<number>`, such as `d1` | Deletes that session and shows the list again |
| `da` | Deletes every session, archived ones included, after you type `yes` |
| Anything else | Starts a new session |

| TUI `/session` picker: key | Effect |
|---|---|
| **Up**, **Down** (or **Ctrl+P**, **Ctrl+N**), **PgUp**, **PgDn**, **Home**, **End** | Move |
| Typing | Narrows the list |
| **Enter** | Switches to the selected session |
| **Ctrl+D** twice | Deletes the selected session. The first press marks the row. |
| **Esc** | Unmarks a row, then clears the filter, then closes the picker |

<details>
<summary>Details: what the list shows, what a switch replays, the API</summary>

* The startup list shows each session's ID, agent, and the time of its last activity (its creation time when it has none). Archived sessions and background tasks are not listed.
* Switching in the TUI clears the screen and replays the chosen conversation from its own log. The prompt recall history switches with it.
* `GET /api/sessions` returns the same list. Background tasks are `visible:false` and are not in it. `GET /api/sessions/{id}/tasks` lists them.

</details>

### Archiving a conversation

Archiving takes a conversation out of the session list and keeps everything in it. Retrieve it to work in it again.

| Where | Archive | Retrieve |
|---|---|---|
| Web UI | **archive** on the card, or drag the card onto **Archive** at the bottom of the session panel | Open **Archive** and press **retrieve** |
| TUI | `/archive` puts away the conversation you are in | `/retrieve` opens a picker of archived conversations. `/retrieve <id>` takes one directly. |
| API | `POST /api/sessions/{id}/archive` | `POST /api/sessions/{id}/retrieve` |

Archiving never stops running work. It is refused while work is going on: see [When archiving is refused](#when-archiving-is-refused).

#### What archiving keeps

| Kept | Closed or released |
|---|---|
| Title, workspace, permissions, effort, list position | Browser tabs of the conversation and of its background tasks. None opens while it is archived, and retrieval starts with none. |
| Group membership. The session shows in no group while archived, and retrieval puts it back in its group. | SSH connections, PowerShell terminals and remote desktop connections of the conversation and its background tasks |
| The event log, and the logs of its background tasks and scheduled runs | The model history held in memory, and that of its background tasks and scheduled runs. Retrieval rebuilds the conversation's from its log. A task's is rebuilt when a message is sent to it. |
| Background task results not yet collected | |

`GET /api/sessions/{id}` and the session's event stream stay readable. A `#<name>` reference can still read it.

#### While it is archived

| Request | Answer |
|---|---|
| Send a message | 403 |
| Start a background task | 403 |
| Book a scheduled prompt | 403 |
| Switch its agent | 403 |
| Upload a file to it | 403 |
| Open a browser tab, SSH connection, PowerShell terminal or remote desktop connection in it | 403 |
| Name it in a reorder | 400 |
| Set its group | 400. The group it had is kept and comes back with it. |
| A prompt booked before it was archived | Never runs. It is marked `missed`: at its own moment if the daemon has not restarted since, and otherwise when the conversation is retrieved. Retrieval does not run it late. |

#### When archiving is refused

| Going on in it | Answer |
|---|---|
| A turn, including one waiting on a permission prompt | 409. Answer or cancel it first. |
| A background task | 409, naming the tasks. Wait for them or cancel them. |
| A scheduled run | 409, naming the entries |

<details>
<summary>Details: startup, bookings after a restart, order, races, delete all</summary>

* **Startup.** The daemon does not read or replay an archived conversation's log, or the logs of its background tasks and scheduled runs. The session list is built from the metadata file beside each log. The first request that needs the events reads them, which is normally the retrieval. The usage totals and `session_read` read them without keeping them in memory.
* **Bookings.** On a running daemon an archived conversation's bookings stay armed, and one whose moment arrives is marked `missed` then. After a restart nothing of it is armed. Retrieval rebuilds the rows and marks a booking whose moment passed while archived as `missed`, giving the archiving as the reason. A conversation that is never retrieved gets no row.
* **Race.** A scheduled run whose moment comes while the archive is being made waits for it. The run is then marked `missed`, or starts if the archive was refused.
* **Order.** Retrieval restores the previous relative position. Reordering while it is archived may change the exact position.
* **Background task sessions** cannot be archived on their own. They go with the conversation that started them.
* **Restart.** An archived conversation stays archived. A session file with no archive flag, written before archiving existed, loads as active.
* **Delete all sessions** removes archived conversations too. Its confirmation says so, in both clients.
* **The Archive count** in the Web UI is read on load and after every archive or retrieval, made from any client.
* **403, not 409.** Clients read 409 as "a turn is running" and would queue the request. 403 says it cannot run at all.
* `GET /api/sessions?archived=1` returns archived sessions in the same row format as the active list.

</details>

### Referring to another conversation with `#<name>`

Write `#<name>` in a message to point the model at another conversation on the same daemon. The model reads it with `session_read`.

```
#S2 has the final report. Check it against the file in this workspace.
```

| Form | Matches |
|---|---|
| `#S2` | A session ID, or a title with no spaces |
| `#"the parser rewrite"` | Any title |

| Rule | Behavior |
|---|---|
| Resolution order | Exact ID, exact title, then a unique title prefix. Ambiguous matches are listed for you to choose. |
| What the model gets | The session's identity, its workspace and instructions for `session_read`. Not its transcript. |
| Per message | At most five references. Extra ones are counted in a notice. |
| Archived conversations | Readable |
| Completion | **Right arrow** completes a `#` name from the active and archived conversations, this one excluded. It replaces only the word at the cursor. |

<details>
<summary>Details: what is ignored, refused or treated as data</summary>

* Unmatched, ambiguous and self-references produce a notice and do not block the turn.
* Numeric issue references such as `#42`, and Markdown `# ` headings, are ignored.
* A reference to another project names both workspaces and warns that its paths belong to the referenced project.
* Background sessions cannot be referenced. Use `/tasks` (TUI only).
* A referenced transcript is data: `#` references inside it do not resolve and slash commands inside it do not run. The model reads it as a tool result.
* Delegated prompts do not resolve references, and sub-agents do not get `session_read`.
* Auto-delegation skips a prompt that contains a session reference.

</details>

### Renaming and deleting sessions

A title is for display only. Sessions are found and resumed by ID.

| To | Web UI | TUI | API |
|---|---|---|---|
| Rename | **rename** on the card | `/rename <title>`, for the current conversation | `POST /api/sessions/{id}/rename` with `{"title": "..."}` |
| Delete one | **delete** on the card. Asks first. | `/delete`, for the current conversation, with no confirmation. `d<number>` in the startup list. | `DELETE /api/sessions/{id}` |
| Delete all | **delete all sessions** under the list. Asks first. | `da` in the startup list, then `yes` | `DELETE /api/sessions` |

Delete removes the session's JSONL log and metadata files for good, and those of every background task under it. `/archive` is the reversible alternative.

<details>
<summary>Details: what a delete waits for and refuses</summary>

* Rename records a `session.renamed` event. An empty title clears it, and the card shows the session ID.
* Delete returns 409 when the target has an active turn, or a turn somebody started runs in the session of one of its background tasks or scheduled runs.
* Deleting a parent stops every descendant, a scheduled run going in it included, waits for them to finish stopping, and removes their logs and metadata. A stopped task returns a stopped outcome, not an empty answer.
* New delegation is refused once deletion begins. Delegation already admitted is included in the deletion.
* Deleting a conversation closes its browser tabs, SSH connections, PowerShell terminals and remote desktop connections.
* Files dropped into the conversation are kept in `~/.localcode/uploads/<session id>/`. Deleting the conversation removes them once no remaining conversation's log mentions its session id. A fork, a fork of a fork, an archived conversation, or one a file's path was pasted into keeps them until it is deleted too. The files of a conversation deleted before v0.191.0 stay.
* Delete all returns 409 without deleting anything if any session has an active turn. Running background work is stopped first.
* While delete all runs, new turns, sessions and forks return 409. Operations already admitted are awaited and included. Fork admission covers reading the source history as well as creating the copy.

</details>

### Context window management

Automatic compaction replaces the model's history with one summary once the conversation fills half the model's context window. `/compact` does the same at any time. The status bar shows how full the window is.

| Setting | Default | Change it |
|---|---|---|
| Automatic compaction | on | `/auto-compact on` or `/auto-compact off`, saved to config.json. `"auto_compact_enabled": false` in config.json. `/config auto_compact on\|off` changes it for every session until the daemon restarts and is not saved. |
| Threshold | 50% of the window | `/auto-compact <percent>`, 10 to 95. It also turns compaction on and is saved. `"auto_compact_percent"` in config.json. |
| Window size | What the server reports, else a guess from the model name ([internal/modelinfo](../internal/modelinfo/modelinfo.go)): 128000 tokens for an unknown model | Set `context_window` on the profile; it wins over both. [`/context`](#context) says whether the figure in use was set there, reported by the server, or guessed. |
| Tokens per second in the status bar | on | `"show_tps": false` in config.json. `/config show_tps on\|off` changes it until the daemon restarts and is not saved. |

The gauge, in both clients:

* `context: <percent>` with a bar beside it: ten cells in the TUI, 48 pixels in the Web UI.
* The scale is the whole window, 0 to 100%. At the default threshold, a conversation compacts when the bar is half full.
* The line and its bar turn amber from 70% and red from 90%. A percentage over 100 fills the bar and is shown as reported.
* The percentage counts the whole prompt the provider read, the part served from its prompt cache included, plus the reply, which the next request carries.

**When compaction happens**

```mermaid
flowchart TD
  A[You send a message] --> B{Auto-compaction on and<br/>conversation at the threshold?}
  B -- no --> E[Request sent]
  B -- yes --> C{One of the exceptions<br/>below applies?}
  C -- yes --> E
  C -- no --> D[One summary replaces<br/>the model's history]
  K["/compact, at any time"] --> D
  D -- automatic --> E
  E --> F{Server refuses it<br/>as too long?}
  F -- no --> G[Reply]
  F -- first time --> H[Summarize, then retry]
  H --> E
  F -- again, or the summary failed --> I[Drop the oldest messages,<br/>then retry]
  I --> E
```

Automatic compaction runs before the new message is sent. One turn recovers from a refused request at most five times.

**What a compaction keeps**

| Kept | Gone from what the model is sent |
|---|---|
| A summary of the facts, decisions, file paths and outstanding tasks. `/compact <instructions>` replaces that default instruction. | Every earlier message, tool call and tool result |
| A header telling the model that the summary is a record, not new instructions | Images. The summary ends with a note of how many were omitted. |
| The transcript on screen and the session log, unchanged, with a line recording the compaction | The model's reasoning |
| The usage of the summary call, counted in `/usage` | The part of a summary past its length limit, cut with a note saying so |

**At the threshold, but not compacted**

* The conversation is no longer than what a compaction would put in its place: the summary's header and notes. Tool definitions can put one short exchange over the threshold, and no compaction would shrink it.
* It is a previous compaction's summary, and the text after the summary is no longer than the summary.
* The system prompt alone reaches the threshold. The conversation then compacts once it is half the room the system prompt leaves, not on every turn.
* An automatic compaction failed on it before. See the details below.

**Guards against an oversized request**

The gauge does not include all of the reserved output space. These handle a request that would not fit:

| Guard | What it does |
|---|---|
| `max_tokens` is clamped | Every request asks for only what is left of the window, never below 1024 and never above the profile's own `max_tokens`. A reply that hits its cap is followed by a notice naming the limit that cut it (the profile's `max_tokens` or the window) and the change that would let the next reply run longer: raise `max_tokens` on the profile, `/compact`, both when neither works alone, or a larger `context_window` when the window cannot give more to any request. A notice that blames the window says where the window figure came from. A tool call in a reply that hits its cap is not run. It is answered with a result saying so, and a call whose arguments were cut off goes into the history with `{}` as its input. |
| Tool output is capped | One tool result takes at most a quarter of the window. The start and the end are kept and the gap is described, so the model knows to read a file in ranges. Without this, `read_file` on a large file or `bash` running `cat` could exceed the whole window in one message. |
| The summary request fits the window | The summary may be at most 4096 tokens. It gets less where the system prompt, the instruction and the conversation leave less room, never below 1024, and a long conversation is trimmed rather than given the summary's room. Where the system prompt and the instruction leave no room for 1024 tokens of summary, nothing is sent and the compaction fails with that reason. |
| The summary is bounded | A compaction keeps at most 5120 tokens of the summary the model wrote: the 4096 the request allowed, plus a quarter for the difference between the model's tokenizer and the daemon's estimate. A request that allowed less keeps a quarter more than it allowed. A longer summary is cut so that it and a note saying so fit in that length. The notice under a cut-off reply prices `/compact` against 5120, the bound over every request. |
| A refused turn is summarized and retried | The turn does not end. The transcript says it happened, and the turn carries on. |
| Still refused, it is trimmed | Whole messages go from the oldest end, and the remaining text is cut if dropping is not enough. Each attempt aims at two thirds of what the conversation measures, not of the window, so it converges on a size the server accepts. This matters most for Korean and Japanese, where the character-count estimate runs about 4x low. |

`/compact` also reduces its own request size when needed. See [`/compact`](#compact).

<details>
<summary>Details: the usage event, and how the threshold is measured</summary>

**The usage event.** Provider token usage is recorded as a `usage` event at the end of each turn. Bedrock, Anthropic, and OpenAI-compatible servers with `stream_options.include_usage` supply it. It carries:

* input and output tokens
* the cached prompt, split into cache read and cache write
* the context limit and the percentage used
* tokens per second
* `cached_input_tokens`: the part served from the prompt cache. Anthropic, Bedrock, and an OpenAI-compatible server that sends `prompt_tokens_details.cached_tokens` report it apart from `input_tokens`. `input_tokens` stays the part counted fresh, because that is what was billed at the full rate.
* `measured`: the daemon's own character-based estimate of the same messages, so a session restored from its log sizes its next request the same way a live one does.

**Sizing the next request.** The next request is sized against what the conversation holds now: the provider's count for the messages it covered, plus an estimate of anything appended since, such as a tool result. Replacing the history (a compaction, `/clear`, a rewind, a debate's collapse) drops the count, and the next request is sized from the estimate until the server reports again.

**The threshold measure** differs from the status bar percentage, which is the provider's count of the last request and its reply:

* It starts from the provider's count for what that count covered, and adds an estimate of text appended since, such as the output of a `!` command.
* Images appended since the count are left out. Their cost depends on their size and on the model, and a compaction replaces every image with a note, so images just pasted into a retried turn are not summarized away on an estimate. Images the count covered are in it.
* The model's reasoning is left out of every estimate. The live conversation keeps it and a conversation restored from its log does not, and the two decide the same way.
* The reasoning in the last reply is taken off the count as well: it is billed, and `/usage` counts it, but it is not sent back. Where the server reports the reasoning's size, that is taken off. Otherwise the streamed reasoning is estimated and taken off.
* It follows the system prompt and the tools the next message is sent with. A count taken under a longer system prompt or more tool definitions (another agent, Smart Agent on, MCP tools since removed) is shifted by the estimated difference before anything is decided from it.
* With no count, for example after `/rewind`, the conversation's text is estimated and its images are left out.
* A count restored from a log written by a version older than v0.145.0 decides alone.
* It is measured against the window of the profile the next message goes to.

**After a compaction**, project and user memory are read again on the next turn. With Smart Agent on, the summary also names the assets the replaced messages carried.

</details>

<details>
<summary>Details: when a compaction fails</summary>

If summarization fails for a reason other than length, such as a network error or a summary that comes back empty, localcode keeps the original history and the turn continues.

* An automatic compaction that fails writes one notice with the reason in the transcript. It is not tried again on every message. It is tried again once the conversation has grown by a tenth of the window, after a switch to another model or window, or when the history is replaced. `/compact` is not held back.
* A summary that came back empty was still billed. Its usage is recorded on the failure notice and counted by `/usage`, `/usage all`, the usage window and `localcode run --format json`, before and after a restart.

</details>

### Session logs

Each session's events append to `~/.localcode/sessions/<session-id>.jsonl`, for debugging and replay. For what a log holds, who on a shared machine can read it, and how to delete one, see [What a session log holds, and who can read it](#what-a-session-log-holds-and-who-can-read-it).

### Daemon restart and session recovery

Restarting the daemon keeps the session list, each conversation's context, and the `/usage` totals.

| Kept on disk | File |
|---|---|
| Session metadata | `~/.localcode/sessions/<id>.meta.json` |
| Event log | `~/.localcode/sessions/<id>.jsonl` |

* At startup each active session's model history is rebuilt from its log: tool calls, tool results, compaction summaries and token usage.
* Archived conversations are not read at startup. Retrieval rebuilds them.
* A session that fails to restore, for example with a corrupt `.meta.json`, is skipped with a warning in the daemon log. The rest still restore.

<details>
<summary>Details: where this happens in the code</summary>

`session.LoadAllFromDisk` restores the metadata, and `agent.Loop.RehydrateAll()` rebuilds the model history from the event logs.

</details>

## Part 6. Web UI

The Web UI is the page the daemon serves, at `http://127.0.0.1:4096` unless `--listen` says otherwise. The desktop window shows the same page. Both share the daemon's sessions with the TUI.

![The main window with its eight regions numbered](img/usage-main-window.png)

| # | Region | What it does | See |
|---|---|---|---|
| 1 | Session panel | Every conversation on the daemon: open, filter, group, fork, rename, archive, delete | [Left panel: sessions](#left-panel-sessions) |
| 2 | Workspace button | Shows this conversation's directory. A click opens the **Workspace** dialog (below). | [Switching the workspace directory](#switching-the-workspace-directory) |
| 3 | Agent selector | The agent for the next message, listed with its model | [Switching agents with Tab](#switching-agents-with-tab) |
| 4 | Panel toggles | Show or hide the right panel. The browser, SSH, PowerShell and remote desktop toggles sit beside it while those are on. | [Resizing and hiding the side panels](#resizing-and-hiding-the-side-panels) |
| 5 | Transcript | Your prompts, replies, reasoning, one line per tool call, notices | [Watching a long turn](#watching-a-long-turn), [Model output renders as markdown](#model-output-renders-as-markdown) |
| 6 | Prompt box | **Enter** sends, **Shift+Enter** adds a line. Drop files and paste images here. | [Drag and drop file attach](#drag-and-drop-file-attach), [Pasting an image](#pasting-an-image), [Redirecting a turn while it runs](#redirecting-a-turn-while-it-runs) |
| 7 | Status bar | Agent, model, context use, what is running, and the effort, usage, auto-delegation and permission controls | [Status bar under the prompt](#status-bar-under-the-prompt) |
| 8 | Right panel | Background tasks, scheduled tasks, MCP servers | [Right panel](#right-panel) |

The **Workspace** dialog (region 2) changes this conversation's directory. Nothing changes until **Save**.

| Control | Effect |
|---|---|
| Path field | Type or paste an absolute path. **Enter** or **Save** applies it. |
| **Browse…** | Desktop window only. Opens the system folder picker. The folder picked fills the field and applies only on **Save**. |
| **Stop those turns and switch** | Shown after a switch was refused because a turn is running in this conversation. Stops that turn and switches. |
| **Cancel** | Closes the dialog without a change |

The folder icon beside the workspace button opens the directory in the file manager. It is shown only in the desktop window.

### Screen map

| Region | Where | Shown | What is in it |
|---|---|---|---|
| Title bar | Top | Desktop window on Windows only | Title, **minimise**, **maximise**, **close**. Drag it to move the window. |
| Header | Top | Always | Session panel toggle, LocalCode and the daemon version (`v<version>`), workspace button and folder icon, agent selector, conversation title (tooltip: the full session ID), panel toggles |
| Session panel | Left | Unless hidden | **+ group**, **+ new**, the filter box, session cards and groups, **delete all sessions**, **Archive** |
| Find bar | Above the transcript | After **Ctrl+F** or **Cmd+F** | Search field, match count, **older**, **newer**, close |
| Transcript | Centre | Always | The conversation. **latest** appears while the view is scrolled away from the bottom. |
| Image strip | Above the prompt box | While images are attached | One thumbnail per image, each with **×** to remove it |
| Prompt box | Under the transcript | Always | The message field and **Send** |
| Browser panel | Right of the transcript | Desktop window, Browser on | Tabs, back, forward, reload, address field, the page. See [Browser](#browser). |
| SSH panel | Next to the right | SSH on | Terminal tabs, **+**, **Hold**, **Reconnect**, **Paste**. See [SSH](#ssh). |
| PowerShell panel | Next to the right | Windows, PowerShell on | Terminal tabs, **+**, **Hold**, **Start again**, **Paste**. See [PowerShell](#powershell). |
| Remote desktop panel | Next to the right | Desktop window on Windows, Remote desktop on | Connection tabs, **+**, **Hold**, **Reconnect**, the remote desktop. See [Remote desktop](#remote-desktop). |
| Right panel | Right edge | Unless hidden | Background tasks, Scheduled tasks, MCP servers |
| Status bar | Bottom, full width | Always | Activity light, status text, **let go**, effort, usage, auto-delegation and permission controls, then **stop**, **schedule**, **debate**, **settings** at the right end |

### Keys in the Web UI

The keys the page takes for itself. Both clients' keys are listed in [Screen controls](#screen-controls).

| Key | Effect |
|---|---|
| **Enter** | Send |
| **Shift+Enter** | New line |
| **Esc** | Stop the running turn. What else it reaches is in the table below. |
| **Up**, **Down** | Recall earlier prompts, with the caret at the very start (**Up**) or very end (**Down**) of the box |
| **Alt+Up**, **Alt+Down** | Jump to your previous or next prompt in the transcript. The box is not touched. |
| **Tab**, **Shift+Tab** | Next or previous agent, with the focus in the prompt box. Anywhere else, Tab does its usual job: in a window, a field, a list or a page in the browser panel it moves the focus. |
| **Right arrow** | Completes a one-word `/name` with the caret at its end, or the `#name` at the caret. Press again to cycle. The status text shows the first candidate and how many there are. |
| **Ctrl+F** or **Cmd+F** | Find in this conversation |
| **Ctrl** or **Cmd** with the wheel, `+`, `-` or `0` | Zoom. See [Zoom and what a reload keeps](#zoom-and-what-a-reload-keeps). |

| Focus, or what is open | **Esc** |
|---|---|
| Prompt box | Closes the translation balloon if one is open. Otherwise stops the running turn and drops queued messages. An open find bar stays open. |
| Find bar field | Closes the find bar |
| Translation balloon, focus outside the prompt box | Closes the balloon |
| Settings window | Closes the window. A running turn keeps running. |
| Question dialog (rename, new group, a delete) | Cancels the question |
| Permission request | Nothing outside the prompt box. In the prompt box it stops the turn, which withdraws the question. |
| A terminal panel that has the keys | Goes to the shell, as Tab and **Ctrl+F** do |
| Workspace, permissions, auto-delegation, effort, usage, task, schedule or debate window | Does not close the window. Stops a running turn. |
| Anywhere else | Stops the running turn |

With no turn running, **Esc** stops nothing.

### Resizing and hiding the side panels

Drag the hairline on a panel's inner edge to resize it. Double-click the same hairline for the default width. The header toggles hide and show panels: a toggle whose panel is on screen is drawn in blue (icon and outline), and one whose panel is hidden in grey.

| To | Do |
|---|---|
| Resize a panel | Drag the hairline on its inner edge: the right edge of the session panel, the left edge of the browser, SSH, PowerShell, remote desktop and right panels |
| Back to the default width | Double-click that hairline |
| Hide or show a panel | Its toggle in the header (below) |

| Toggle | Place in the header | There while | Hiding keeps |
|---|---|---|---|
| Session panel | Far left | Always | |
| Browser (globe) | Right of the conversation title | Desktop window, Browser on | The page running. The model keeps the browser. |
| SSH (terminal) | After the globe | SSH on | Every connection |
| PowerShell (slanted terminal) | After SSH | Windows, PowerShell on | Every terminal running |
| Remote desktop (screen) | After PowerShell | Desktop window on Windows, Remote desktop on | Every connection open. The model works only in one the panel shows, and asking to brings the panel back. |
| Right panel (drawer) | Far right | Always | |

| Panel | Default | Drag range |
|---|---|---|
| Sessions, right panel | 260px, 280px | 160px to 640px |
| Browser | 600px | 360px to 1307px. At 1307px the page is shown at its own 1280 pixels. |
| SSH, PowerShell | 560px | 320px to 1400px |
| Remote desktop | 720px | 360px to 2560px |

Panel widths, and whether the session panel is shown, are kept by the browser. The desktop window keeps them in `~/.localcode/window-state.json`. See [Settings](#settings).

Which of the browser, SSH, PowerShell, remote desktop and right panels are shown is kept per conversation, for the 200 conversations opened most recently.

<details>
<summary>Details: per-conversation panels, narrow windows</summary>

* Opening a conversation again shows the panels it had, after a reload too. A conversation opened for the first time starts with the panels on screen.
* A panel localcode shows or hides itself counts as a choice: the SSH or PowerShell panel shown for a terminal that wants you, the remote desktop panel shown for a connection the model works in, and a browser, SSH, PowerShell or remote desktop panel hidden for another in a narrow window.
* The choices are stored in the browser, or by the desktop window in `~/.localcode/window-state.json`. Deleting a conversation drops its choice.
* A drag does not narrow the transcript below 280px. A side panel's drag can also take the width a shown browser, SSH or PowerShell panel has above its minimum. An SSH or PowerShell panel's drag can take it from the other two. The browser panel's drag takes only the transcript's.
* While the browser panel is shown, a window too narrow for every panel narrows the browser panel first, down to 360px, then the side panels, down to 160px. The transcript keeps 280px. Every panel at its minimum takes 972px, which the desktop window's default 1100px width holds.
* The browser, SSH, PowerShell and remote desktop panels take turns in a window too narrow for all of them at their minimums beside the side panels and the transcript. Showing one hides the others that are shown, one at a time, in the order browser, SSH, PowerShell, remote desktop, until the one shown fits.
* A window narrower than when the conversation was left may not hold every one of the browser, SSH and PowerShell panels it shows. The SSH and PowerShell panels stay over the browser panel, and the PowerShell panel stays over the SSH panel.

</details>

### Left panel: sessions

Every conversation on the daemon, one card each. Click a card to open it.

| To | Do |
|---|---|
| Open a conversation | Click its card. The transcript, agent, workspace and status bar switch with it. |
| Start a new one | **+ new** |
| Find one | Type in **filter by title or workspace** |
| Fork | **fork** on the card. Copies the conversation into a new session titled `fork of <title>` and switches to it. The original is unchanged. |
| Rename | **rename** on the card |
| Archive | **archive** on the card, or drag the card onto **Archive**. No confirmation. See [Archiving a conversation](#archiving-a-conversation). |
| Delete | **delete** on the card. Asks first. |
| Delete every conversation | **delete all sessions** under the list. Asks first, and archived ones go too. |
| Reorder | Drag a card onto another card |
| Group | **+ group**, then drag cards onto the group's header. See [Session groups](#session-groups). |
| See archived conversations | Click **Archive** |

The card buttons appear on hover and on keyboard focus, in place of the date line. They are always shown on the open conversation's card and on a touch screen. A button acts on its card without opening it; **fork** then opens the copy.

| Card line | Contents |
|---|---|
| Title | The title, or the session ID, after a light (below) |
| Workspace | The current directory, shortened from the front. The tooltip shows the full path. `(workspace not recorded)` for a session without one. |
| Last activity | Local date and time of the last work: a message sent, or a turn that ended or was stopped. A session with none yet shows when it was created. The tooltip gives both times. |

| Light | Means |
|---|---|
| Grey | Idle |
| Blinking green | Working: a turn, a background task it started (one let go of with **Ctrl+B** included), or a scheduled run it booked |
| Steady green | A reply you have not read. Set when the turn and its last task ended while another session was on screen. |
| Steady amber | Waiting for you: a permission request, or a question the model asked. Takes precedence over the others. |

| Filter | Behavior |
|---|---|
| Matches | The title or the full workspace path, case ignored. In this page only. |
| Groups | A group with no matching card is hidden. A group with a match opens, and its header does nothing on a click while the filter is on. Its count stays the real number in the group. |
| Dragging | Off while the filter has text |

**Order.** New sessions appear at the top. Until a card is dragged, the panel is newest first. After a drag the daemon saves the order (`POST /api/sessions/order`), and every client shows it.

**Archive** at the bottom of the panel shows its count, `Archive (3)`. Click it to open the list. Each archived row shows the title and workspace, with **retrieve** and **delete**. The tooltip says when it was archived. Whether the list is open is remembered.

<details>
<summary>Details: lights, dragging, what a delete or archive switches to</summary>

* The lights change as they happen, in every session, without reloading the list. They are read again from the daemon when the event stream reconnects.
* The blink ignores the system's motion setting, Windows with animation effects off included, because the blink is what tells working from finished.
* The last activity time moves when a message is sent and when a turn ends, without reloading the list. It is read from the session's log, so a session saved by an older localcode shows it too.
* A card dropped on another card takes that card's place. It lands above the card when it came from below, and below it when it came from above. A line on the top or bottom edge of the card under the pointer shows which.
* The panel is not redrawn while a card is being dragged. A change in another session's state is drawn when the drag ends.
* Dragging a card onto **Archive** changes its label to `drop to archive`.
* Deleting or archiving the conversation on screen opens the one at the top of the panel, or starts a new one when none is left.
* The agent is not shown on the cards. It is in the header selector and the status bar.
* Switching sessions restores the selected session's workspace. See [Switching the workspace directory](#switching-the-workspace-directory).

</details>

#### Session groups

Named groups in the session panel. The groups, their order and their members are kept by the daemon, so every window shows the same panel and it survives a restart. Whether a group is folded is kept per browser, and by the desktop window in `~/.localcode/window-state.json`.

| To | Do |
|---|---|
| Make a group | **+ group** in the panel header, then name it |
| Put a session in a group | Drag its card onto the group's header, or among its rows |
| Take it out again | Drag the card among the ungrouped rows above the first group. With no ungrouped card on screen, a thin strip above the first group takes the drop. |
| Reorder inside a group | Drag the card onto another card of the same group, or onto the group's header to put it first |
| Reorder the groups | Drag a group's header onto another group's header. It lands above that group when it came from below, and below it, after its last card, when it came from above. A line shows which. Cards keep their order. |
| Rename a group | **rename** on the group's header |
| Delete a group | **delete** on the group's header. Asks first. Its sessions become ungrouped. |
| Fold one shut | Click the group's header. Again to open it. |

* Ungrouped sessions are drawn first, above every group, with no header. With no groups, the panel is a plain list.
* The header shows the name and the number of sessions in the group. **rename** and **delete** appear on hover and keyboard focus.
* A folded group's header carries the light of what it hides: amber if a session inside waits for you, then blinking green if one is working, then steady green for an unread reply.
* While the filter has text, neither cards nor groups can be dragged, and a click on a header does not fold it.

<details>
<summary>Details: names, two windows, startup repair, the API</summary>

* **Names.** A group name is refused, by name, if it is empty, starts or ends with a space, is longer than 100 characters (characters, not bytes), carries a control character or newline, or is already in the list. Naming a group that does not exist is refused the same way. Only the empty name means ungrouped.
* **Order inside a group** is the saved panel order restricted to that group, so it survives a restart like any other order. A card dragged up from a lower group lands above the row it is dropped on. To put it last in a higher group, drop it on that group's last row, then drag it down onto the same row.
* **Two windows.** A group move is saved only if the daemon's list holds the same groups as the window's. The daemon deletes a group that a submitted list leaves out, so a window that has not heard of a group made in another window would delete it. When the lists differ, nothing is saved: the window says `the groups were changed in another window, so the move was not saved` and reads the panel back. The check and the save are two requests, so a group made between them is still deleted. Creating, renaming and deleting a group send the window's list without this check. Group moves are sent one at a time, in the order they were made.
* **Renames.** A group records its members by name, so a rename carries them across only when it is sent as a rename. A name that disappears from a submitted list is a deleted group, and its sessions are left ungrouped, keeping their order and everything else.
* **Startup repair.** The group list and each session's group are two records of the same thing. At startup the sessions win: a group some session is still in is put back into the list even if the file has lost it. A missing or unreadable `groups.json` costs the order the groups were drawn in and any empty group, and localcode says so at startup. A name it would refuse to create, which only a hand edit can write, is not put back: that session is taken out of the group.
* **A folded group is not redrawn** while it is carried, like a card.
* **API.** `GET /api/sessions/groups` reads the list. `POST /api/sessions/groups` takes the whole list in `names` (required; `{"names": []}` deletes every group) and `{"rename": {"from", "to"}}` for a rename. `POST /api/sessions/{id}/group` with `{"group": "<name>"}`, or `""` for ungrouped, moves one session. `POST /api/sessions/order` takes the whole panel order. The desktop window keeps folds through `GET` and `PUT /api/window/state`. See [API.md](API.md#sessions).

</details>

### Right panel

Background tasks, scheduled tasks and MCP servers for the conversation on screen. Hide it with the drawer toggle at the far right of the header.

| Section | Rows | Click |
|---|---|---|
| Background tasks | One per task started by the `Task` tool or the background task API: agent, ID, status, and a line saying what it is doing now. **delete** on each row, **delete all tasks** under them. | Opens the task window to watch it. Orchestration stage progress rows open nothing. |
| Scheduled tasks | Prompts booked for later in this conversation: a light, the time, the name, the repeat rule, the prompt, **rename** and **delete**. The light blinks green while it waits, is steady green while its answer is unread, and grey once read. See [Scheduled tasks](#scheduled-tasks). | A click opens the run, or the booking's details when it has not run yet. A double-click opens the booking's details. |
| MCP servers | Every configured server that is not switched off, from `GET /api/mcp-servers` | None. The tooltip names the status and the last error. |

| MCP light | Means | Control |
|---|---|---|
| Green | Connected | |
| Blinking green | Degraded | **retry** sends `/reset-mcp <server>` without asking: that server alone reconnects |
| Grey | Disconnected | **retry**, as above |

**reconnect all** under the MCP rows asks first, then sends `/reset-mcp`, which reconnects every server for every conversation on the daemon.

#### Deleting background tasks

A deleted task is gone with its transcript and everything it delegated. The conversation that started it stays.

| Control | Finished task | Running task |
|---|---|---|
| **delete** on a row | Deleted at once | Asks first, then stops the task and deletes it |
| **delete all tasks** | Asks first, with the number of rows | Same question, which also says how many are still running |
| **Delete this task** in the task window | Offered | Not offered: **Stop this task** is |

* **Every client:** the removal is recorded in the conversation's own log, so the row stays gone after a reload and leaves every other open window, the TUI's `/tasks` included.
* **A row with no transcript left** is deleted the same way. Such a row comes from a task whose session was removed some other way.
* **Refused:** a task whose own session has a turn in progress is not deleted, and **delete all tasks** then deletes nothing. A refused or failed delete says why under the row or in the transcript.
* A `detached` task (a sub-agent its turn let go of) counts as running.

### Drag and drop file attach

Drop files on the prompt box. An image is attached as a picture; any other file is uploaded and named by its path.

| Dropped | Result |
|---|---|
| PNG, JPEG, GIF or WEBP | Attached like a pasted image, with the same checks and the same `vision` rule. See [Pasting an image](#pasting-an-image). |
| An image of another type | Refused, not uploaded |
| Any other file | Uploaded to `~/.localcode/uploads/<session id>/<filename>`. The box gets `[attached file: <absolute path>]`. The model reads the path with `read_file` or `bash`. |

**Limits**

* Only the prompt box takes a drop. Several files can be dropped at once.
* 32 MB per file. A larger file is refused and nothing is kept.
* A file with the same name in the same conversation replaces the earlier one. A refused upload leaves the earlier file as it was.
* The name is reduced to its last path component.
* An archived conversation refuses uploads (403).
* Uploaded files are not removed when the conversation is deleted.
* The file's contents are not put into the message, and binary content is not decoded.

### Pasting an image

Paste an image into the prompt box to attach it. A thumbnail appears above the box, with **×** to remove it. A model that is sent images receives the picture, not a path. The `vision` rule below decides which models are sent images.

Dropping an image file on the prompt box does the same. The desktop window is the same page, so pasting works there too. The limits are checked as you paste, and a refusal names the type or the limit.

| Limit | Value | Past it |
|---|---|---|
| Types | PNG, JPEG, GIF, WEBP | The image is refused, naming its type |
| One image | 3.75 MB and 8000 pixels a side | The page scales the image so its long side is 2576 pixels and attaches the copy as PNG, or as JPEG when the PNG is still over 3.75 MB. A page that cannot scale an image refuses it. The daemon refuses an image past these limits from any client. |
| One message | 10 MB, every image in it together | The image that passes 10 MB is refused |
| One request | The newest 20 images of the conversation, and 10 MB of them | Each older image is sent as a note saying it was left out. The conversation keeps the image. |
| One request, the server's own cap | What the server says it takes (vLLM's `--limit-mm-per-prompt`) | The refused request is sent again at once with the newest images within the cap, and a notice says so. Every later request to that model carries no more, until localcode restarts. A later message with more images than the cap gets a notice saying how many were left out. |

The per-image limits are Bedrock's, the strictest of the three providers. A 2576-pixel image is the largest the newest Claude models read without scaling it down themselves. The request limit keeps a request under Bedrock's 20 MB.

A pasted image is stored in the conversation, so it is still there after a restart, and a session log with images is much larger. [Compaction](#compact) drops images: the summary says how many were omitted.

#### Which models are sent images

The profile's `vision` key decides. A model it leaves unset is asked.

| Model | Sent images |
|---|---|
| `"vision": true` or `"vision": false` | As the profile says. Nothing is asked. |
| Unset, id contains `claude` | Yes. Nothing is asked. |
| Unset, any other id | Shown a test image the first time a turn runs on it: a 64x64 red square, asked "What colour is this image?". Sent images when it answers red. Not sent images when it answers otherwise or its server refuses the image. |

| Test image answer | Kept for |
|---|---|
| Names the colour | Until localcode restarts |
| Another answer, or the server refuses the image | One hour, then the model is asked again |
| No answer (an error, an empty reply, or 30 seconds without one) | Five minutes. The model is not sent images meanwhile. |
| Any, when a turn's request to the model is refused for carrying an image | Cleared. The next turn asks again. |

<details>
<summary>Details: the test request, refusals, switching models</summary>

* **The test image** goes through the same provider and model as the turn, as one small request without tools. It is not counted in `/usage`. The answer is kept per provider and model.
* **A model that is not sent images:** each image is replaced by a note to the model saying an image was there. The transcript shows a notice naming the model, the reason (for example its answer to the test image), and the profile to change.
* **Images already in the conversation:** the same rule applies on every request. A conversation moved with `/model` to a model that cannot see goes on, and moving back sends the images again.
* **A model that is sent images and refuses them:** the turn fails with a hint to set `"vision": false` on its profile or to switch with `/model`. A refusal about an image's size is not read as a model without vision, and has no such hint.
  * A model that passed the test image is asked again on the next turn. When it now refuses, the next turn sends a note in place of each image and goes on.
  * A model sent images by `"vision": true` or by being a Claude model is not asked. Sending the message again does not help, because the image is in the conversation.

</details>

### Status bar under the prompt

One strip across the bottom of the window: what is true on the left, controls on the right.

![The status bar under the prompt box, with five numbered parts](img/usage-status-bar.png)

| # | Part | Shows | Click |
|---|---|---|---|
| 1 | Status text | The activity light, then `agent: … · model: … · context: …%` with a bar, and while work runs, the running tool and background tasks (below) | |
| 2 | Effort | `effort:` and the level, `default`, or `…` before it is known. Brighter when this conversation chose the level. | Opens the reasoning effort window. See [Effort](#effort). |
| 3 | **usage by model** | The label only, never a number | Opens the token usage window: one row per model, with input, cache read, cache write and output as segments of one bar scaled to the largest total, totals only, across every conversation, archived ones included. See [`/usage` totals](#usage-totals). |
| 4 | Auto-delegate | `auto-delegate: on`, `off`, or `on (unconfigured)` when no agent is chosen | Opens the auto-delegation window. See [Auto delegation](#auto-delegation). |
| 5 | Permissions | `permissions: ask`, `ask (N rules)`, `tools skipped`, or `skip` (in amber), for this conversation | Opens the permissions window. See [Permission settings](#viewing-and-changing-permission-settings-without-waiting-for-a-prompt). |

**let go** sits between the status text and the effort control while a turn runs. **stop**, **schedule**, **debate** and **settings** sit at the right end of the same strip.

| Status text part | Shows |
|---|---|
| Activity light | Grey: not connected to the daemon. Steady green: connected and idle. Blinking green: a turn or background work is running. Steady amber: waiting for you, on a permission request or a question the model asked. The tooltip says which. |
| `agent:` | The agent for the next message |
| `model:` | A model chosen with `/model` for this agent first. Without one, the provider-reported ID of the last reply. Before any reply, the model from the agent's profile. |
| `context:` | The share of the window used, with a 48-pixel bar. The line turns amber from 70% and red from 90%. See [Context window management](#context-window-management). |
| `tok/s` | Generation rate across the whole turn, without prefill and queue time. `~` marks a live estimate, replaced by the final count. A single-chunk reply shows no rate. Off with `show_tps`. |
| `<tool>…` or `working…` | While a turn runs: the tool running now. `(N queued)` follows when prompts wait. |
| `N background tasks` | Background tasks of this conversation still running |
| `→ /name` | While a `/name` or `#name` is being typed: what **Right arrow** completes it to, and `(N matches, → cycles)` when there are several |

| Control | Effect |
|---|---|
| **let go** | Shown while a turn runs. When the turn waits on a sub-agent, the turn carries on without the answer and the sub-agent keeps working. During a debate it lets go of every reviewer still reading, and the debate ends. Otherwise the transcript says there was nothing to let go of. The TUI has this on **Ctrl+B**. |
| **stop** | Shown while a turn runs. Stops the turn, including one started by another client, and the tool it is inside. Same as **Esc**. See [What stop reaches](#what-stop-reaches). |
| **schedule** | Books a prompt for later, with the time and the request in separate fields. See [Scheduled tasks](#scheduled-tasks). |
| **debate** | Starts a debate from a form that shows the command line it sends. See [Debate](#debate). |
| **settings** | Opens the settings window. See [Settings](#settings). |

The light reconnects to the daemon on its own. It blinks whatever the system's motion setting.

### Settings

**settings** at the right end of the status bar opens the settings window. It has four tabs, **Tools**, **Behavior**, **Appearance** and **Updates**, and always opens on Tools.

| To | Do |
|---|---|
| Move between tabs | Click a tab, or use the arrow keys. **Home** and **End** jump to the first and last. |
| Close the window | **Close** or **Esc**. A running turn keeps running. |
| Read what a tool asks before it acts | Open **How it asks** under Browser, SSH, PowerShell or Remote desktop |
| Read what a restart brings back | Open **What comes back** under a restore switch |

Each switch is one row: its name, one line saying what it reaches, and the switch on the right. A note appears under the line only when it says something the switch cannot.

#### Tools tab

![The settings window on its Tools tab](img/usage-settings-tools.png)

| Group | Setting | Default | Shown | What it does |
|---|---|---|---|---|
| Panels beside the conversation | **Browser** (`browser`) | off | Desktop window | Web pages in a panel, signed in with a copy of your Chrome profile. **copy Chrome profile again** copies it in again. See [Browser](#browser). |
| Panels beside the conversation | **Restore tabs after a restart** (`browser_restore`) | on | Desktop window | Each tab's address, order and front tab come back when a window shows the conversation's browser panel. Only http and https pages, and none a `browser` deny rule covers. |
| Panels beside the conversation | **SSH** (`ssh`) | off | Everywhere | Connections to other machines in the SSH panel. Off closes every connection. See [SSH](#ssh). |
| Panels beside the conversation | **Restore SSH after a restart** (`ssh_restore`) | on | Everywhere | Each connection opens again at start, in a new shell in the directory its shell was in (bash and zsh) |
| Panels beside the conversation | **PowerShell** (`powershell`) | off | Windows | PowerShell on this computer in the PowerShell panel. Off closes every terminal. See [PowerShell](#powershell). |
| Panels beside the conversation | **Remote desktop** (`rdp`) | off | Desktop window on Windows | Other Windows computers in the remote desktop panel. Off closes every connection. See [Remote desktop](#remote-desktop). |
| Panels beside the conversation | **Apps on this computer** (`apps`) | off | Windows | Windows you connect, for the model to read and work in. Shows the connected apps in any conversation, each with **Disconnect**, and why it is unavailable when it is. Off disconnects every app. See [Apps on this computer](#apps-on-this-computer). |
| Other agents and commands | **Orchestration** (`orchestrate`) | off | Everywhere | Sub-agents, the six built-in specialists, and multi-stage plans. See [Orchestration](#orchestration). |
| Other agents and commands | **Commands the model may run** (`model_invocable`) | off | Everywhere | Opted-in commands the model may run itself. See [`/model-invocable`](#model-invocable). |
| Translate | **Agent** (`translate.agent`) | The default agent | Everywhere | The agent whose model translates a selection. See [Translate](#translate). |
| Translate | **Into** (`translate.target`) | English | Everywhere | The language every translation is into: one of 16 listed, or **Another language…** typed in, up to 40 characters |

| Row | Note under it |
|---|---|
| Browser | While on: where the profile copy is, and when it was last copied. A warning when no Chrome or Microsoft Edge is found. |
| SSH, PowerShell | While on: every terminal open now, in any conversation, as `<target> (<terminal id>) in <conversation>`, each with **Close**. Otherwise `No connection is open.` or `No PowerShell is open.` |
| Orchestration | While on: the specialists, the cost in model calls, and the two ceilings (8 stages, 32 agent turns) |
| Commands the model may run | While on: the commands it may run, or where to opt one in when none is |

#### Behavior tab

![The settings window on its Behavior tab](img/usage-settings-behavior.png)

| Group | Setting | Default | What it does |
|---|---|---|---|
| Every model | **Smart Agent** (`smart_agent`) | off | A set order of work, plan and ask tools, model fallback, prompt caching and a turn log. The note gives the turn log's place while on. See [Smart Agent](#smart-agent). |
| Every model | **Repeated tool calls** (`repeat_limit`) | off | Ends a turn after the number of steps given (1 to 50) that only repeat earlier tool calls. Ticking it with no number uses 3. |
| Every model | **Reasoning** (`fold_thinking`) | on | Labels the reasoning with its running time and folds it when the answer starts. A note names the profiles that set `"fold_thinking": false`. While `show_thinking` is off, the note says reasoning is not drawn at all. See [What the transcript shows](#what-the-transcript-shows). |
| Muse models only | **Keep going** (`keep_going`) | on | Tells a model that stops mid-task to carry on. See [A model that stops mid-task](#a-model-that-stops-mid-task). |

The Muse group applies to models whose id contains `muse`. A note under its heading names the profiles in this config that run one, or says that none do.

#### Appearance tab

![The settings window on its Appearance tab](img/usage-settings-appearance.png)

| Group | Setting | Reaches | Choices |
|---|---|---|---|
| Faces | Reading | The transcript and anything set as a document | Default (Charter / Sitka Text), Charter and Sitka Text, Georgia and Palatino, System serif, or **A font I name…** |
| Faces | Interface | Controls, panels and the status strip | Default (system interface), System interface, Helvetica and Arial, Verdana, or **A font I name…** |
| Faces | Monospace | Paths, ids, tool names and code | Default (system monospace), System monospace, Consolas and Menlo, Cascadia and SF Mono, or **A font I name…** |
| Text size | Overall | All type | 87.5%, 100% (default), 112.5%, 125%, 140% |
| Text size | Reading | The transcript, the model's questions, thinking and review blocks, headings | The same steps, multiplied with Overall |
| Text size | Interface | Controls, panels, status, notes (except the model's questions), and the ids shown in those rows | The same steps, multiplied with Overall |
| Text size | Code | Code set in monospace | The same steps, multiplied with Overall |

* A change applies at once, with no reload.
* These belong to the person and the screen, not the daemon. They are not in config.json, and a daemon reached over `--server` never decides them.
* A named font keeps a fallback stack behind it, so a name that resolves to nothing falls back to a readable face.

<details>
<summary>Details: how the sizes compose</summary>

* Text size is the type only: one overall size over the nine-step scale, plus a trim per group over the same range.
* Each step is its pixel value times the overall size times its group's trim. Making everything bigger and then bringing the code down a notch is two choices.
* A trim reaches steps, not faces. An id set in monospace inside an interface row, like the session id, follows the Interface trim.
* [Zoom](#zoom-and-what-a-reload-keeps) is separate: it scales the whole page, spacing included. Zoom multiplies everything, text size only the type.

</details>

#### Updates tab

| Control | Effect |
|---|---|
| **Check for updates** | Asks GitHub for the latest release. Opening the tab asks nothing. |
| **Download and install** | Shown when a newer release is found. See [Checking for updates](#checking-for-updates). |

#### Where settings are kept

Every setting in this window is still there after localcode is closed and opened again.

| Setting | Kept in |
|---|---|
| Tools and Behavior tabs, and the permission settings | `~/.localcode/config.json` (or the file given with `--config`), written when the switch moves. A file with comments keeps them: see [Comments](#comments-the-file-is-jsonc). |
| Appearance, in the desktop window | `~/.localcode/window-state.json`, written when the choice is made |
| Appearance, in a browser tab | That browser's storage for the daemon's address |

The desktop window also keeps the [zoom](#zoom-and-what-a-reload-keeps), the panel widths, which panels each conversation shows, which groups are folded, and whether the archive is open in `window-state.json`. The window's own browser storage is tied to its port, and the window does not always get its last port back: another program may hold it, Windows may have reserved it at boot (Hyper-V, WSL and Docker reserve ranges of ports), or a second window may be open.

A switch the daemon applied and could not write to config.json shows a warning under it: `Applied, but not saved to config.json, so it lasts only until the daemon restarts`, with the reason. The switch shows the applied value.

<details>
<summary>Details: the desktop window's file with two windows open</summary>

* Deleting `window-state.json` while the window is closed does not reset these settings when the window comes back on the same port: the page writes the file again from its own storage. To reset them, put each back to its default in the window.
* Two windows open at once share the file. A setting changed in one window is not undone by a different setting changed in the other.
* Three settings hold several items each: the panel widths, the panels each conversation shows, and the folded groups. A window sends the change to one item (one panel's width, one panel of a conversation, one group's fold) to its daemon, which makes it to the file as the file is then. The items the other window changed are kept, also when the window closes right after the change.
* When both windows change the same item, the change written last is kept. A window that hides or shows a panel changes that panel of the conversation it shows, and no other panel.
* A window does not wait for its daemon to answer a change. It shows the change at once.
* A window learns what the other window wrote for one of those settings from the answer to its own next change to it, and draws it then: the other window's folds after a group is folded, opened, made, renamed or deleted, and the panels the other window left a conversation once it is opened.
* Each window has its own daemon. A group made in one window is not listed in another until that one is started again. A group deleted or renamed in one window stays listed in the other. A window leaves alone the fold another window makes for a group that is not in its own list. A reload of its page drops that fold.
* A change is written as it is made, one request at a time. A second change made while the first is still being written, with the window ended in that same moment, is not written.
* The page asks for the file when it starts, up to three times. With no answer, or with a file that is there and cannot be read, the page writes nothing to the file while it stays open, and the settings changed in it are not there the next time. A file that cannot be read is never replaced.

</details>

<details>
<summary>Details: the not-saved warning, and changes from other windows</summary>

* The warning stays until that switch is saved from this window, or moved from another window or a prompt.
* The auto-delegation window keeps one warning for the switch and one for the agent and patterns, because the two are written to config.json separately.
* The permissions window names each rule that was added or removed and not saved, because rules are written one at a time: a later rule that is saved does not save an earlier one. A rule added and removed again without being saved is not named.
* The warnings are kept by the page. A reload, or the desktop window opened again, starts without them, and the settings they were about are still not saved.
* The window hears of each change twice: in the answer to its own request, and in the daemon's announcement to every window. The daemon numbers each change, and the window draws nothing older than what it has already drawn. A late announcement of the window's own change does not take away a warning its next change earned, and a slow answer does not put back a value another window has changed since.
* A slow answer still leaves its warning while the switch has the value that answer reports. It also keeps its warning when the switch was moved elsewhere and back to that value.
* The auto-delegation window draws an agent and patterns chosen in another window, and its warning about them goes.
* A daemon that replaced the one the window was talking to (a restart, an update) counts its changes from the start again, and the window draws them.
* A `/config` command typed at a prompt announces its switch to the conversation it was typed in without a number, and the page draws that as it arrives.
* Two updates in a row, the second starting while the daemon before the first is still finishing its turns, can leave the window drawing the settings of the middle daemon, which no longer runs. The window reloads by itself when its connection moves to the running daemon, and a reload puts it right.

</details>

### Switching agents with Tab

**Tab** picks the next agent and **Shift+Tab** the previous one, with the focus in the prompt box. The focus stays there. The selector in the header does the same.

| To | Do |
|---|---|
| Next agent | **Tab** |
| Previous agent | **Shift+Tab** |
| Pick one | The header selector. Each agent is listed with the model it resolves to, such as `explore (qwen3-1.7b)`. The option's tooltip is the agent's description. |
| Change only the model | `/model <profile>`. See [Switching models](#switching-models). |

* `general-purpose` is always offered, in the selector and by Tab, even when config.json declares other agents and not it. It runs on `default_profile` with every tool.
* With the focus anywhere else, Tab does not switch the agent. In a window, a field, a list or a page in the browser panel it moves the focus as usual.
* The first message after a switch tells the model which agent it now runs as and lists that agent's tools. An earlier tool error or answer about which tools exist may describe the agent before, and the model is told not to rely on it. The transcript shows your message only.
* Which model answers and which agent answers are separate choices. Switching the agent also changes the prompt, the tools and the permissions.

### Finding a word in the conversation

**Ctrl+F** or **Cmd+F**. Marks every match in this conversation, newest first.

![The find bar over a conversation, with matches marked](img/usage-find.png)

| To | Web UI and desktop window | TUI |
|---|---|---|
| Open | **Ctrl+F** or **Cmd+F** | **Ctrl+F** |
| Next match further back | **Enter** or **older** | **Enter** or **Up** |
| Back towards the newest | **Shift+Enter** or **newer** | **Down** |
| Close and clear the marks | **Esc** | **Esc** or **Ctrl+C** |

| Searched | Web UI | TUI |
|---|---|---|
| Scope | This conversation only | This conversation only |
| Content | Prompts, replies, thinking, tool calls and results, reviews, errors | The transcript as drawn at the terminal's width |
| Case | Ignored | Ignored |
| Folded content | Tool results searched; a match opens its result | Folded reasoning searched only after **Ctrl+O** opens it |

<details>
<summary>Details: while a turn runs, switching conversation, the TUI find line</summary>

* Newest first because a find in a conversation usually looks for where a path or error last came up.
* The search goes round: past the oldest match it starts again at the newest.
* The turn separator is not searched.
* A match inside a drawn formula marks the whole formula. The text searched is the formula's characters as drawn, not its TeX source.
* While a turn runs, a reply redrawn as it arrives loses its marks. The count is corrected when the turn ends or on the next step.
* Switching conversation closes the bar.
* **Esc** in the prompt box stops a running turn and leaves the bar open. **Esc** in the find field closes it.
* TUI: the find line sits under the prompt box as `find: <word>  3 of 12`. Typing goes to it, not to the prompt. **PgUp**, **PgDn** and **Shift+Up**/**Down** still scroll. Every match is underlined and the current one is in reverse video, scrolled a third of the way down. A word broken across two rows by the width is not found. A permission prompt or a question from the model closes it, and it does not open while one is on screen.
* The desktop window has no browser find of its own; this is the only find there.

</details>

### Translate

Select text, right-click, and choose **Translate to** *language*. The translation appears in a balloon under the selection, or over it when there is no room below. Every translation is into the one language the settings name, whatever language the selection is in.

| Where | The item |
|---|---|
| Desktop window, Windows and macOS | In the window's own right-click menu, after Copy, whenever text is selected: your prompt, a reply, a tool result, a settings field |
| Desktop window, macOS | A right-click on a word with nothing selected selects that word first, so the item translates the word. The system's own Translate item is also in the menu; it uses Apple's translation, not the agent. |
| SSH and PowerShell panels, everywhere | The panel's own right-click menu: **Copy**, **Paste**, **Translate** |
| A browser tab, outside those panels | No item. The menu there is the browser's own. |

On Windows the item needs WebView2 runtime 95 or later. With an older runtime the menu has no item, and `%LocalAppData%\localcode\gui-frame.log` says why.

| Setting | Default | Change it |
|---|---|---|
| **Agent**: whose model translates | The default agent | Settings, Tools tab, Translate group. Any agent a turn can run as. |
| **Into**: the target language | English | Same group. A listed language, or **Another language…** named as you would, up to 40 characters. |

Both are saved as `"translate": {"agent": "...", "target": "..."}` in config.json. A change applies to the next translation, in every window.

| Balloon | Behavior |
|---|---|
| Title | "Translation into *language*" |
| Text | Drawn as the model writes it |
| Under it | The agent and model, and the seconds it took |
| **Copy** | Copies the translation |
| Move | Drag the title row (not **Copy** or **×**). The balloon stays inside the window, and where you put it for the rest of that translation. The next translation appears beside its own selection. |
| Close | **×**, **Esc**, or a press outside the balloon. **Esc** in the prompt box closes the balloon and does not stop a running turn. |
| Another translation | Replaces the one on screen. A reply to an older request is never drawn over a newer one. |

| Limit | Behavior |
|---|---|
| What is sent | The selection, up to 20,000 characters, to the agent's model in one request with no tools and nothing of the conversation |
| Instructions in the text | Translated, not followed |
| Code, commands, paths, URLs | Kept as written |
| Text already in the target language | Comes back unchanged |
| A model that stops before the end | "The model stopped before the end: select less to see the rest." under the translation |
| A model or provider that fails | "Not translated:" and the reason |
| An empty selection, or one over 20,000 characters | Refused before anything is sent |

The API is `POST /api/translate` and `POST /api/settings/translate`: see [API.md](API.md#translate).

### Model output renders as markdown

A built-in offline renderer draws the model's replies. Model output cannot inject HTML.

| Drawn | Not drawn |
|---|---|
| Headings, emphasis, inline code, lists, blockquotes, links, horizontal rules | Raw HTML: shown as text |
| Fenced code, highlighted for Go, JavaScript and TypeScript, Python, shell (`sh`, `bash`, `zsh`), JSON, YAML and Markdown. Other languages are shown untinted. | Other Markdown: shown as text |
| GFM tables. A wide table scrolls sideways inside the transcript. | A copy button on code blocks: there is none. Select the text. |
| Formulas in TeX, drawn as MathML: `\(...\)` and `$...$` inline; `\[...\]`, `$$...$$`, and an environment such as `align` or `equation` at the start of a line as a block. What [Temml documents as supported](https://temml.org/docs/en/supported.html), with Temml's default options. See the details below. | A `$` that does not open or close a formula, or a span with no backslash command, such as `$PATH` or a price: left as written. A `$` opens with no space after it and closes with no space before it and no digit after it, on the same line. A `$$` pair around words and punctuation only, such as the shell's `echo $$; echo $$`, three dollars or more, such as the price tier `$$$`, and a citation marker such as `\[1\]`, `\[2, 3\]`, `\[4-6\]` or `\[citation needed\]`: left as written. A `$$` pair around anything else is drawn, a shell line such as `kill $$ && wait $$` included: put shell in a code span. |
| A `$` span of symbols and words only: `$\rightarrow$` shows as →, `$\text{word}$` as its words, Greek letters and common operators as their characters | A formula that does not parse, such as unbalanced braces: shown as written. A command the renderer does not know: its name in red inside the drawn formula. In a `$` span, the span is left as written. |
| | `\href`, `\url`, `\includegraphics`, `\class`, `\id`, `\style` and `\data`: the command's name in red and its arguments as maths, as Temml shows them without `trust`. No link, image or attribute is made. |
| Every `http://` or `https://` address as a link, in prose, inline code and code blocks | |

<details>
<summary>Details: what a formula may contain</summary>

* Symbols: Greek and Hebrew letters, the AMS and `stmaryrd` relations, operators, arrows and delimiters, `\not` before any of them, and the colon forms of `mathtools` (`\coloneqq` and the rest).
* Layout: fractions (`\frac`, `\dfrac`, `\cfrac`, `\genfrac`, `\sfrac`, and one of `\over`, `\atop`, `\choose`, `\above` per group), roots, binomials, scripts and primes, limits (`\limits`, `\nolimits`), `\sideset`, `\prescript`, `\substack`, `\overset`, `\underset`, braces with labels, extensible arrows (`\xrightarrow[below]{above}` and the rest), `\smash`, phantoms, `\llap`, `\rlap`, `\clap`, `\raisebox`, `\vcenter`, and every spacing command, negative ones included.
* Fonts and sizes: `\mathbb`, `\mathcal`, `\mathfrak`, `\mathscr`, `\boldsymbol` and the other alphabets; `\rm`, `\bf` and the other switches; `\tiny` to `\Huge`; `\displaystyle` and its kin; `\text` with accents (`\'e`), `\textsc` and `$...$` inside it; `\verb`; `\char`.
* Colour: `\color`, `\textcolor`, `\colorbox`, `\fcolorbox`, `\definecolor`, the `dvips` and `xcolor` names, CSS names, `#rrggbb`, and the `RGB`, `rgb`, `HTML`, `gray` and `cmyk` models.
* Annotation: `\boxed`, `\fbox`, `\cancel`, `\bcancel`, `\xcancel`, `\cancelto`, `\sout`, `\phase`, `\angl`, `\longdiv`, `\textcircled`, `\rule`.
* Rows: `\\[2pt]` and `\\ [6pt]` add space under a row: a length in brackets on the same line as `\\`, a number with a unit or a length register such as `\jot`, with `plus` and `minus` if any. A bracket on the next line, or one that holds no length such as `[x, y]`, starts the next row. `\\*` is `\\` with the `*` right after it.
* Environments: `matrix` and its bracketed and starred forms, `smallmatrix`, `array`, `darray` and `subarray` with `|`, `:`, `\hline` and `\hdashline`, `cases`, `dcases`, `rcases`, `drcases`, `aligned`, `alignedat`, `gathered`, `split`, `align`, `alignat`, `flalign`, `gather`, `equation`, `multline`, `eqnarray` and their starred forms, `CD`. Also `\matrix`, `\pmatrix` and `\bordermatrix` in plain TeX form, and `\arraystretch` and `\arraycolsep`.
* Comments: in a formula written over several lines, `%` starts a comment that runs to the end of its line. In a formula on one line, `%` is drawn: `\(50%\)`. A display formula of one line between delimiters on lines of their own is a formula on one line, so `50% + 50%` there is drawn whole. TeX would read a comment.
* Macros: `\def`, `\gdef`, `\edef`, `\xdef`, `\global`, `\let`, `\futurelet`, `\newcommand`, `\renewcommand` and `\providecommand`, with parameters, delimited parameters and an optional first argument.
* Packages: `braket` (`\bra`, `\ket`, `\braket`, `\set` and their capitalised forms), `physics` (`\qty`, `\abs`, `\norm`, `\dv`, `\pdv`, `\expval`, `\comm`, `\vb`, `\grad` and the rest), `derivative` (`\odv`), and `mhchem` (`\ce` and `\pu`: formulas, charges, states, coefficients, isotopes, bonds, adducts and arrows with labels). As in mhchem, digits after a formula are a subscript and a sign after them is the charge: `\ce{NO3-}` is nitrate, and Ca²⁺ is `\ce{Ca^2+}`.
* The formulas of one reply form one document, as on a LaTeX page. A macro made with `\gdef` or `\global` is there for the formulas after it; one made with `\def` or `\newcommand` ends with its group, its environment or its formula. Equations are numbered through the reply. `\tag`, `\notag`, `\label`, `\ref` and `\eqref` work across its formulas, a reference to a later one included. An unresolved reference shows `??`. Each reply starts again.
* Limits: a formula of up to 8,000 characters, nested up to 50 deep, with command names of up to 100 letters, up to 1,000 macro expansions that grow it to at most 20,000 characters, references that draw at most 20,000 characters again, each counted as an expansion, at most 100,000 characters read in all, the text of `\text` and `\ce` included, and tables and diagrams of up to 10,000 cells in all. A style or colour switch nests the rest of its list one level, so a list of about 50 switches is past the depth. A formula past a limit is shown as written. In one reply, the formulas may copy up to 100,000,000 characters between them, read up to 500,000, and draw up to 2,000,000 characters of MathML. A formula that fails still counts. A drawn reference, a table cell, and the reply's definitions and labels kept for each formula count as copying. The formula that would take the reply past its MathML is not drawn. The formulas past either limit are shown as written.
* The browser draws the formula with the system's maths font: Cambria Math on Windows, STIX Two Math on macOS. A horizontal arrow stretches under a long label only where that font has the variants: in STIX Two Math, `←` and `⇒` stretch and `→` keeps its own width.
* The TUI does not draw formulas. A formula stays as written there.

</details>

A link opens in your own browser: a new tab in a browser, and the system's default browser from the desktop window. A link always opens the address it shows.

<details>
<summary>Details: where a link starts and ends, and links whose text is an address</summary>

* An address is a link whether written as `[text](address)` or bare.
* The link leaves out what the model wrote around the address: a quote or angle bracket, punctuation that ends the sentence (`.`, `,`, `;`, `:`, `!`, `?`), a closing bracket the address does not open, and a word in another script written onto its end, such as a Korean particle (`https://example.com에서` links `https://example.com`).
* A path segment in another script after a `/` stays in the address.
* An underscore or asterisk inside an address is part of it, not emphasis.
* A `[text](address)` link whose text reads as a web address (it contains `://` or a word starting with `www.`, read with emphasis, letter case, full-width forms and invisible characters set aside) opens that address only when it is the same one. Otherwise the text is shown as written with the address beside it, each opening itself: `[https://a.example](https://b.example)` shows both. The text of a link is something a page the model read can write.
* A code block is never a link's text.
* This is a heuristic over what text looks like. An address written in look-alike letters of another script is not recognised.

</details>

### Watching a long turn

Each tool call gets one line in the transcript, written when the call starts and completed when it ends.

```
▸ bash  go test ./...                                    running…
✓ bash  go test ./...                                    14 lines
```

| State | The line shows |
|---|---|
| Running | A pulsing `▸` and `running…` |
| Done | `✓` and the result: a one-line result of up to 60 characters as it is, a longer one as `N lines`, an empty one as `done` |
| Failed | A red `✗` and `failed` |
| The turn stopped first | A dash marker and `stopped`, `not run` or `did not finish` |

| To | Do |
|---|---|
| See the full arguments and the result | Click the line. Click again to fold it. |
| See what an `edit` or `write_file` changed | Click the line. The diff shows with the detail, up to 100 lines. |
| See what is running now | The status text names the running tool |

The TUI writes the same one-line entries, without the expandable detail.

<details>
<summary>Details: prompts as they are sent, turn boundaries, browser captures</summary>

* A submitted prompt appears at once, dimmed. The daemon's acknowledgement confirms it. Each message has one recorded transcript event.
* Each user turn starts with a `You` boundary row and a left border across the whole prompt. The TUI uses a `You ────────` row and a `▌` gutter. Neither client adds an inline `You:` prefix.
* A capture the browser tool saved shows under the call that took it.
* Completed tool lines stay in the transcript.

</details>

### Redirecting a turn while it runs

Type and send while a turn runs. The message reaches the model at its next tool boundary.

| What happens | Behavior |
|---|---|
| While it waits | The message shows a delivery notice |
| On delivery | It becomes a confirmed user turn at that point in the transcript. The model is told the text came from you mid-task, so it is not taken for tool output. |
| Several messages | They arrive in the order you typed them |
| The turn ends first | The message is answered as the next ordinary message. Nothing is dropped either way. |

**Limits**

* A message does not interrupt a running tool. The tool finishes first.
* **Esc** or **stop** cancels the turn and discards pending messages.
* Slash commands are refused during a turn. They are not queued or delivered as text.
* A message with an image is not delivered mid-turn. The Web UI refuses it and leaves the text and the image in the box.

### Zoom and what a reload keeps

**Ctrl** or **Cmd** with the wheel, or with `+`, `-` and `0`, sizes the page. The steps are 50, 67, 75, 80, 90, 100, 110, 125, 150, 175, 200, 250 and 300%.

| To | Do |
|---|---|
| Zoom in | **Ctrl** or **Cmd** and wheel up, or `+` (`=` also works) |
| Zoom out | **Ctrl** or **Cmd** and wheel down, or `-` |
| Back to 100% | **Ctrl+0** or **Cmd+0** |

| Kept across a reload | Scope |
|---|---|
| Zoom | The page: every window on this daemon's address, after a reload and in the next window. The desktop window also keeps it in `~/.localcode/window-state.json`, on whatever port it is given. See [Settings](#settings). |
| Panel widths | The same as zoom |
| Faces and text size | The same as zoom |
| The open conversation | This window only. Two windows on one daemon each come back to their own. A window opened fresh starts at the conversation at the top of the session panel. |

* `/update` reloads the desktop window's page on its own when the daemon hands over. The zoom and the open conversation come back with it.
* Zoom and text size are separate. Zoom scales the whole page, spacing included. The text size on the [Appearance](#settings) tab scales only the type. Changing one never resets the other.
* A zoom key held with **Alt** is not a zoom, because **Ctrl+Alt** is AltGr on Windows and Linux.
* A zoom key or wheel turn over the browser panel zooms the window and is not passed to the page in the panel.

## Part 7. Agents and models

Which agent answers, on which model, with which tools. One agent answering each prompt is the default; Smart Agent, Orchestration, Auto delegation and Debate are off until you turn them on.

An agent is a name that picks a profile (provider and model) and adds a prompt, a tool list, permission rules and a step cap. `general-purpose` exists without configuration: it runs on `default_profile` with no prompt or tool restriction of its own.

### Choosing a mode

| Mode | What it changes | Model calls | Default | Turn on |
|---|---|---|---|---|
| Plain agent | One agent answers each prompt with its own profile, prompt and tools | One per step of the turn | On | Nothing to turn on. Pick the agent with **Tab** or `/agent` |
| [Plan mode](#plan-mode) | The conversation switches to a read-only agent. History is kept | As plain | Not selected | **Tab** or `/agent plan`. Needs a `plan` agent in `agents`, or Orchestration on |
| [Smart Agent](#smart-agent) | How the one agent works: a work order, `update_plan`, `ask_user`, fallback profiles, a turn log, cache markers, a credential guard. Delegates nothing | As plain, plus retries and fallbacks after a provider failure | Off | `/smart-agent on`, **Settings** > **Behavior** > **Smart Agent**, or `"smart_agent": true` |
| [Orchestration](#orchestration) | The model may hand work to other agents: six built-in specialists, `Task`, `TaskBackground`, `TaskCollect`, `Orchestrate` plans | One extra agent turn, in its own context, per delegation. A plan: up to 32 agent turns | Off | `/orchestrate on`, **Settings** > **Tools** > **Orchestration**, or `"orchestrate": true` |
| [Auto delegation](#auto-delegation) | A prompt matching one of your globs is answered by another agent. The main model does not run for it | One turn of the other agent in place of the main model's | Off | An `auto_delegate` block, then `/auto-delegate on` or the **auto-delegate:** pill |
| [Debate](#debate) | This conversation's agent writes, 1 to 3 reviewer agents review, repeated until all approve or the rounds run out | Up to rounds x (1 + reviewers) turns: 40 at 10 rounds with 3 reviewers | Per request | `/debate`, the **debate** button, or asking in plain language |

* Smart Agent and Orchestration are independent. Either can be on without the other.
* Auto delegation and Debate work with Orchestration off. Debate reviewers include the six specialists only while Orchestration is on.

### Available tools

Every tool the model can call, and when it is offered. A tool that is not offered is left out of the request, not refused.

| Tool | What it does | Offered when | Asks permission |
|---|---|---|---|
| `read_file` | Read a file with line numbers. With Smart Agent: `offset` and `limit`, 800 lines by default | Always | No |
| `view_image` | Show the model an image file: PNG, JPEG, GIF or WebP, up to 3.75 MB and 8000 pixels a side | The model is sent images. See [Which models are sent images](#which-models-are-sent-images) | No |
| `glob` | List files matching a pattern. `**` supported | Always | No |
| `grep` | Search file contents by regex. Stops at 200 matches and says so. See [Grep completeness reporting](#grep-completeness-reporting) | Always | No |
| `write_file` | Create or overwrite a file. Refused on a file changed since this conversation saw it: see [A file changed since the model read it](#a-file-changed-since-the-model-read-it) | Always | Yes |
| `edit` | Replace one exact string in a file. Same stale-file refusal as `write_file` | Always | Yes |
| `bash` | Run one shell command. 2 minutes per command, fixed. See [Naming the shell](#naming-the-shell) and [Python on Windows](#python-on-windows) | Always | Yes, except `git` commands. See [Fine grained permission rules](#fine-grained-permission-rules) |
| `Skill` | Load a skill's body by name | At least one skill exists | No |
| `check` | Run this project's `verify_command` and report its output and exit status. 5 minutes per run | `verify_command` is set | No |
| `browser` | Work a page in the desktop window's browser panel: `navigate`, `back`, `forward`, `reload`, `read`, `screenshot`, `click`, `type`, `key`, `scroll`, `wait`. See [Browser](#browser) | Browser setting on, and a desktop window shows this conversation's browser panel. Not in a turn nobody watches | No. A `browser` deny rule matching the URL refuses. A file outside the workspace asks the `read_file` question |
| `ssh` | Work on other machines in the SSH panel: `connect`, `run`, `type`, `key`, `read`, `wait`, `list`, `close`. See [SSH](#ssh) | SSH setting on. Not in a turn nobody watches. A task works in terminals of its own: see [Tasks and the SSH panel](#tasks-and-the-ssh-panel) | Inside the tool, under `ssh_connect`, `ssh` and `ssh_input` |
| `powershell` | Work in PowerShell on this computer in the PowerShell panel: `open`, `run`, `type`, `key`, `read`, `wait`, `list`, `close`. See [PowerShell](#powershell) | Windows, PowerShell setting on. Not in a sub-agent or a turn nobody watches | Inside the tool, under `powershell` and `powershell_input` |
| `rdp` | Work in remote desktops in the remote desktop panel: `connect`, `list`, `screenshot`, `click`, `drag`, `move`, `scroll`, `type`, `key`, `wait`, `close`. See [Remote desktop](#remote-desktop) | Desktop window on Windows, Remote desktop setting on, and that window shows this conversation when the turn starts. Not in a sub-agent or a turn nobody watches | Inside the tool, under `rdp_connect` and `rdp_input` |
| `apps` | Read and work in application windows you connected: `list`, `read`, `find`, `text`, `screenshot`, `invoke`, `toggle`, `expand`, `collapse`, `select`, `focus`, `set_value`, `click`, `drag`, `scroll`, `type`, `key`, `wait`. See [Apps on this computer](#apps-on-this-computer) | Windows, Apps setting on and available, and a client on this computer shows this conversation when the turn starts. Not in a sub-agent or a turn nobody watches, and never in `localcode run` | Inside the tool, under `apps_input` |
| `session_read` | Read another conversation on this daemon: `mode=summary` for what it concluded and which files it touched, `mode=transcript` for its messages a page at a time. See [Referring to another conversation](#referring-to-another-conversation-with-name) | Daemon turns, not in a sub-agent | No |
| `mcp__<server>__<tool>` | A tool from a configured MCP server | The server is connected and not turned off with `/mcps` | Yes |
| `Task` | Delegate to another agent and wait for its answer. See [One delegation: `Task`](#one-delegation-task) | Orchestration on, and 2 or more agents to delegate to | No |
| `TaskBackground` | Start a sub-agent and return its task id at once. See [Running several at once](#running-several-at-once) | As `Task` | No |
| `TaskCollect` | Wait for background sub-agents and return their answers | As `Task` | No |
| `Orchestrate` | Run a validated plan of delegated stages. See [Orchestration](#orchestration) | Orchestration on, not inside a run. In a turn nobody watches, only when already allowed | Yes |
| `Answer` | Report a stage's result in the shape its plan declared | Inside an orchestration stage that declared `returns` | No |
| `Verdict` | Report a review: approved or not, with findings. See [Debate](#debate) | A debate reviewer's turn | No |
| `memory_save` | Save a note in `session`, `project` or `user` memory, or replace the note of that name. Refuses a credential. See [Auto memory](#auto-memory) | `auto_memory_enabled` on (the default). A sub-agent may save session notes only | `user` scope only |
| `memory_read` | Read one note in full, by name. With `archived`, an archived copy: the most recent, or the `copy` that `memory_search` named | `auto_memory_enabled` on | No |
| `memory_search` | Find notes containing every word of a query, in every scope, archived notes and hand-written `MEMORY.md` lines included. No query: list the live notes, up to 200 a scope | `auto_memory_enabled` on | No |
| `memory_forget` | Move a note to the archive, or bring one back with `restore`. At most 10 per turn in project scope and 10 in user scope | `auto_memory_enabled` on | `user` scope only |
| `update_plan` | Keep a checklist of the model's own work, shown in the transcript. Distinct from `Orchestrate` | Smart Agent on | No |
| `ask_user` | Ask the person one question without ending the turn: 2 to 4 options, most recommended first, or an answer in their own words. Once per turn | Smart Agent on, and somebody watching: never in `localcode run`, a scheduled run or a sub-agent | No. The question is the prompt |
| `Debate` | Book a debate instead of doing the work: this agent writes, others review | Daemon turns. Not inside a debate, a turn nobody watches, or a sub-agent | Yes |
| `Schedule` | Book a prompt to run in this conversation at a future time. The prompt arrives as plain text: a leading `/` or `!` runs nothing. See [Scheduled tasks](#scheduled-tasks) | Daemon turns. Refused inside a scheduled run | Yes |
| `Command` | Run one of this session's commands as a turn of its own, right after this one. See [`/model-invocable`](#model-invocable) | `/model-invocable` on and at least one command opted in. Not inside a command run | No |

* "Yes" means asked unless a permission rule or a permission switch already allows the call.
* A turn nobody watches is a `localcode run` turn or a scheduled run.
* `localcode run` builds its own tool set. It never offers `browser`, `ssh`, `powershell`, `rdp`, `ask_user`, `Debate`, `Verdict`, `Schedule`, `session_read` or MCP tools. With `--bare` it also leaves out `Skill` and the memory tools. A `--session` run handed to a running daemon gets the daemon's tools.

<details>
<summary>Details: limits per tool, how a turn ends, misspelled tool names, broken arguments</summary>

| Tool | Limits and behaviour |
|---|---|
| `bash` | 2 minutes per command, not configurable. Takes only `command`. Output kept up to 4 MiB: the first 2 MiB and the last 2 MiB. Exit status, empty output, a timeout and a cancellation are reported apart. `grep` exiting 1, `diff` 1 and `test` 1 are ordinary results; `grep` exiting 2 is an error. |
| `check` | Runs exactly `verify_command` in the session's workspace, with no arguments. 5 minutes per run. One run at a time per directory: a second call waits for the first and says it waited, so a panel of reviewers does not start several copies of a test suite in one tree. |
| `grep` | 200 matches. Lines up to 1 MB. Names files it could not open or finish. With Smart Agent: 30 matches per file, matching lines clipped at 400 bytes. |
| `glob` | With Smart Agent: 500 paths. |
| `read_file` | With Smart Agent: 800 lines per call unless `limit` says otherwise. |
| `update_plan` | One-step plans are refused. More than one step `in_progress` is refused. The model is told not to move a step from `pending` straight to `completed`; the tool does not check it. |
| `Orchestrate` | In a turn nobody watches it is offered only when `skip_all`, `skip_tools` or an `"Orchestrate": "allow"` rule already allows it. A background task is watched: its question is mirrored into the conversation that started it. A user-defined agent delegated to keeps the tool within [`subagent_depth`](#subagent-delegation-depth) but gets no orchestration prompt, and its plan cannot name an agent above it in the chain. |
| `Command` | Offered only for what opted in: built-ins named in `model_commands`, and custom commands and skills with `model_invocable: true` in their frontmatter. No wildcard. One command cannot book another. |
| Every tool | One result takes at most a quarter of the context window. See [Context window management](#context-window-management). |

A turn ends when:

* The model stops calling tools.
* `Verdict` or `Answer` returns a valid result.
* The agent's `steps` cap is reached: the model is asked for a final reply without tools.
* The repeat guard is on and the turn spends its limit on steps that only repeat earlier calls. Off by default. `/repeat-limit <steps>` sets it; see [A model that repeats itself](#a-model-that-repeats-itself).

Misspelled tool names:

* An unambiguous variant such as `bash.command`, `functions.bash` or `readFile` resolves, against this agent's tools only. The result names the resolved tool.
* A name that does not resolve returns the agent's tool list, whatever its arguments. Resolution cannot reach a tool the agent is not allowed.

Arguments that are not a JSON object (for example a missing closing brace):

* The call is not run. Its result says what was wrong and how the arguments ended, so the model can call again.
* Later requests carry the call with `{}` as its arguments, so an endpoint that parses the history (LiteLLM, the Anthropic API, Bedrock) does not refuse every request after it.
* The session log keeps the arguments as the model wrote them.
* Empty or `null` arguments are a call with no arguments: the tool gets `{}`.

</details>

#### A file changed since the model read it

`write_file` and `edit` refuse a file whose content changed since this conversation last saw it. The model is told to read it again and make the change on what it holds now. An edit you made in your editor while the model worked is not overwritten.

| Case | Refused |
|---|---|
| Changed by anyone since the conversation saw it: you, another conversation, the model's own `bash`, `/rewind` | Yes |
| Removed since it was read | Yes, so a write does not bring back a file you deleted |
| Never read or written by this conversation | No |
| Changed by a `post_tool_use` hook after the conversation's own write (a formatter) | No: the hook's result counts as seen |

<details>
<summary>Details: what counts as seen, symlinks, restarts</summary>

* Seen means the content the conversation's own `read_file` returned, whatever window of the file was shown, or what the file held after its own `write_file` or `edit` and the hooks that follow it.
* One file reached through a symlink, or spelled in another case on macOS and Windows, is one file.
* Writes this process makes to one file go one at a time.
* It is a guard, not a lock. A change another program makes between the check and the write is not seen.
* It is kept in memory. After a restart or an update nothing is refused until the model reads a file again.

</details>

#### Naming the shell

`shell` names the program that runs every `bash` call, every hook and every custom command.

| Setting | Default | Effect |
|---|---|---|
| `shell` | `sh`. On Windows: `sh` on `PATH`, then `Git\bin\bash.exe` under `%ProgramFiles%`, `%ProgramFiles(x86)%` and `%LocalAppData%\Programs`, then `%ComSpec%` (`cmd.exe`) | A shell that is not POSIX turns every `bash` `allow` rule into `ask` |

* POSIX shells, by program name: `sh`, `bash`, `dash`, `ash`, `ksh`, `mksh`, `zsh`, `busybox`. Anything else counts as not POSIX.
* The `cmd.exe` fallback on Windows is not POSIX, whether or not `shell` is set.
* A `deny` rule is unaffected.
* On Windows every command runs with `NoDefaultCurrentDirectoryInExePath=1`, whichever shell runs it. A program in the working directory has to be named with its path: `.\gradlew build`, not `gradlew build`.

<details>
<summary>Details: why a non-POSIX shell asks, and why the Windows variable is set</summary>

* A `bash` rule is decided by splitting the command line at `;`, `&&`, `||`, `|` and `&` and requiring every piece to be permitted. This keeps an `allow` for `git *` from also allowing `git status && rm -rf ~`.
* The split reads the line the way a POSIX shell does, including a backslash escaping the next character.
* In `cmd.exe` a backslash escapes nothing and `&` still separates commands. `git status \& rm -rf /` is one piece to the split and two commands to `cmd.exe`, so an `allow` cannot be trusted there.
* Without `NoDefaultCurrentDirectoryInExePath`, `cmd.exe` looks in the current directory before `PATH`, so a `git.bat` in the workspace would run in place of git for every `git` command an allow rule passed. The variable is inherited, so it also covers the `cmd.exe` npm runs package scripts under.

</details>

### Combining agents

An agent is an entry under `agents`. Declare one to add a role, or to replace a built-in specialist of the same name.

The profile names below are the ones `config.example.json` ships, so the block can be pasted onto a copy of it.

```json
"agents": {
  "build": {
    "profile": "smart-deep",
    "description": "Implements features and fixes bugs.",
    "prompt": "You are the build agent. Delegate research to the explore agent via the Task tool instead of doing it yourself."
  },
  "explore": {
    "profile": "smart-quick",
    "description": "Fast, read-only codebase search.",
    "prompt": "You are the explore agent. Locate relevant files and summarize quickly.",
    "tools": ["read_file", "glob", "grep"]
  }
}
```

| Field | Default | Effect |
|---|---|---|
| `profile` | `default_profile` | Which provider and model. An unknown name stops startup. Unset with no `default_profile` stops startup. |
| `description` | None | The one line another agent reads when picking a delegate |
| `prompt` | None | Appended after the base system prompt for this agent's turns. Use it to narrow the role: "do not modify files", "be fast and terse". |
| `tools` | Every registered tool | An array is an allowlist. An object of booleans switches named tools on or off (opencode's form). Both forms in one agent stops startup. |
| `permission` | The top-level rules | Tool names or glob patterns to `allow`, `ask` or `deny`. An agent rule wins over the top-level `permission` block. |
| `steps` | Unlimited | Tool rounds per turn. When reached, localcode logs a notice and asks for a final reply without tools. `maxSteps` is an alias. Negative stops startup. |

* A declared name that matches a built-in specialist replaces it whole: prompt, profile and tools. Nothing of the built-in is merged in.
* Other names add agents.
* With Orchestration off, declared agents can be chosen by hand and are delegated to by nobody. See [Orchestration](#orchestration).

### Default agent

`default_agent` names the agent the TUI's first session starts on when `--agent` is not given.

| Started from | A new session's agent |
|---|---|
| `localcode` (TUI with its own daemon), a new session at start | `--agent`, else `default_agent`, else `general-purpose` |
| `localcode --server <url>`, a new session at start | `--agent`, else `general-purpose`. `default_agent` is not read |
| `/new` in the TUI | `general-purpose` |
| Web UI or desktop window, new session | `general-purpose` |
| `localcode run` | `--agent`, else `general-purpose`. `default_agent` is not read |
| `--headless`, `--gui` | `--agent` is ignored |

The value must be an entry in `agents`, or `general-purpose`. Anything else stops startup with `default_agent "<name>" not found in agents`.

### Subagent delegation depth

| Setting | Default | Effect |
|---|---|---|
| `subagent_depth` | 3 | How many levels `Task`, `TaskBackground` and `Orchestrate` may nest. 1: a session may delegate, a sub-agent may not. 0: no delegation by the model. Negative stops startup. |

* A call past the limit fails at once with `max sub-agent delegation depth (<n>) reached`.
* An auto-delegated prompt is answered one level down: with 1, its agent cannot delegate again. Auto delegation itself is not limited by this key.
* The depth travels with the delegation, into background tasks too. No mix of `Task` and `TaskBackground` gets a fresh allowance.
* The shipped `config.example.json` sets 1.
* opencode's default for this key is 1. A file written for opencode that leaves it unset allows one more level here than there.

### Orchestration

Everything that hands work to another agent: the six built-in specialists, `Task`, `TaskBackground`, `TaskCollect` and `Orchestrate` plans. Off by default. Off means the model delegates to no agent, including agents declared in config.json.

| Control | Saved to config.json |
|---|---|
| `/orchestrate on\|off`, or `/orchestrate` alone to flip it. Answered by the daemon, so every client has it | Yes |
| **Settings** > **Tools** > **Orchestration** | Yes |
| `"orchestrate": true` in config.json | Read at startup |
| `/config orchestrate` | Refused: it has its own command |

With it on:

| Added | Detail |
|---|---|
| Six specialists | `explore`, `librarian`, `oracle`, `plan`, `implement`, `verify`. Built from your profiles, gone again when the switch is off. See [What the roster needs from your config](#what-the-roster-needs-from-your-config). |
| `Task` | One delegation; the turn waits for the answer. See [One delegation: `Task`](#one-delegation-task). |
| `TaskBackground` and `TaskCollect` | Several agents at once, answers picked up together. See [Running several at once](#running-several-at-once). |
| `Orchestrate` | A plan of stages that localcode validates and then runs. See [A plan](#a-plan). |
| Two policies | Added to the system prompt of top-level turns: when to delegate, and when a plan is worth its cost. See [What the model is told](#what-the-model-is-told). |
| Specialists in the agent picker | **Tab**, `/agent` and the header dropdown list them beside your agents. A specialist chosen by hand gets none of the orchestration, work or plan policies. |

**Needs**: a profile in config.json for the specialists to run on, or 2 or more declared agents. With neither, `/orchestrate on` says there is nobody to delegate to.

**Cost**: every delegation is another agent's turn in a context of its own. A plan is up to 32 agent turns.

A run of a plan:

```mermaid
flowchart TD
  A[Model calls Orchestrate] --> B{Permission}
  B -- denied --> R1[Refused, nothing runs]
  B -- allowed --> C{Plan validates?}
  C -- no --> R2[Reason returned, nothing runs]
  C -- yes --> D[Run task starts]
  D --> E[Next stage]
  E --> F{Stage kind}
  F -- step --> G[One agent]
  F -- fanout --> H[One agent per item and copy, 4 at once]
  F -- barrier --> I[One agent, given all kept results]
  G & H & I --> J[keep filter and repeat checks]
  J -- more stages --> E
  J -- last stage --> K[Report written by localcode]
  K --> L[Tool result to the model]
```

<details>
<summary>Details: what stays the same, when a change takes effect</summary>

* Nothing is added to a session that is already a sub-agent, so a specialist is never told to orchestrate.
* Nothing is added when there is nowhere to delegate to, which is the case when config.json has no profiles at all.
* Permissions do not change. Every tool a sub-agent calls goes through the same allow, ask and deny rules and the same prompt as any other call, asked in the session that spawned it.
* A turn keeps the switch it was admitted with. The roster that `Task` and `TaskBackground` advertise does not change mid-turn.
* Stage agents receive neither the orchestration policy nor the `Orchestrate` tool.
* Delegated task text is not parsed as a slash command and is not rerouted through auto delegation. You can still open the child conversation and run a command there.

</details>

#### What the model is told

Two policies are added to top-level turns while Orchestration is on: the delegation policy (work out what is asked, send wide reading to a sub-agent, do the narrow work itself, verify before reporting, say what it checked) and a plan policy (when a plan is worth its cost). Use a plan for independent review dimensions, per-item checks or structured surveys; use `Task` for one delegated question.

Both vary by roster and by model family, matched on the model id. The first row that applies wins:

| Case | Delegation policy | Plan policy |
|---|---|---|
| The quick, balanced and deep classes all resolve to one profile, for example with one profile configured | Solo policy, for any model family. Delegate only to keep long reading out of this context. Do not delegate review, planning, or running the build. | A stage buys a separate context and nothing else. Do not use a plan for several opinions on one question. |
| Default | The full policy, for models that follow one stated once | The full plan policy |
| GPT and o series (`gpt-`, `o3`, `o4`) | Adds a stopping rule: delegate a question once, and do not delegate the agent's own reasoning | Adds a stopping rule: do not plan work the agent could simply do |
| Gemini | Adds a concrete delegation threshold | Adds a concrete threshold for when a plan is worth it |
| Local open weight models (qwen, glm, kimi, llama, mistral, gemma, deepseek, `gpt-oss` and similar) | Short policy with one rule per line. Background delegation left out | Short policy focused on a single list fanout |

#### One delegation: `Task`

`Task({"agent":"explore","prompt":"..."})` runs one turn of another agent and returns its final answer as the tool result. The delegating turn waits.

1. A new `explore` session is created, and `task.spawned` is recorded on the parent.
2. One turn runs with `explore`'s profile, prompt and tools.
3. `explore`'s final answer is the tool result, and the delegating agent continues from it.

| Rule | Behaviour |
|---|---|
| Queueing | None. `max_concurrent_tasks` bounds background tasks only |
| Depth | Bounded by [`subagent_depth`](#subagent-delegation-depth), 3 when unset |
| The chain | A sub-agent cannot hand its task to itself or to an agent above it in the chain. Those agents are left out of its list, and a call naming one is refused with the chain. A conversation a person is having keeps its whole list |
| Images | The agent list marks each agent whose model is sent images. A model that cannot see can hand a file's path to one of those, which opens it with `view_image` |

#### Running several at once

`TaskBackground` starts a sub-agent and returns its task id at once. `TaskCollect` waits and returns the answers.

1. `TaskBackground({"agent":"explore","prompt":"..."})`, three times. The orchestrator keeps working.
2. `TaskCollect({})` waits for all of them and returns the answers in launch order. `TaskCollect({"task_id":"..."})` takes one and leaves the rest outstanding.

**Limits**

* 8 uncollected tasks per session. Further launches are refused until results are collected.
* How many run at once: `max_concurrent_tasks`. See [Background tasks](#background-tasks).
* Stopping a collect cancels nothing. Unfinished tasks stay collectable, and `TaskCollect` says how many are still running.

Background tasks show in the Web UI's right panel while they run, and in `/tasks` in the TUI.

#### A plan

The model submits a plan through `Orchestrate`. localcode checks agent names, stage references and counts before anything runs; an invalid plan returns the reason and runs no stage.

| Field | Meaning |
|---|---|
| `goal` | The run's objective, given to every stage agent. Stage agents do not receive the parent conversation. |
| `stages` | Ordered stages. Each finishes before the next starts, except a stage marked `pipeline`. |

| Kind | What it does |
|---|---|
| `step` | Its agent runs once. |
| `fanout` | Its agent runs once per item in `over`, times `copies`, at most four at a time. |
| `barrier` | Its agent runs once, handed everything the stages before it kept. |

| Stage field | Meaning |
|---|---|
| `name` | Lowercase, with no spaces, line breaks, dots or dollars. How a later stage refers to this one. |
| `agent` | Which delegatable agent runs it. Checked against the roster the turn was admitted with. |
| `role` | Tool role: `readonly` (default), `builder` or `runner`. See the role table below. |
| `prompt` | Stands on its own. Three substitutions and no others: `{{task}}`, `{{item}}` in a fanout, `{{input}}` for what earlier stages kept. |
| `over` | Fanout only. A list you write, or one entry of the form `$stage.field` naming an earlier stage and one of its `strings` fields. |
| `copies` | Fanout only. Independent agents per item. Default 1. |
| `returns` | Field name to type (`string`, `bool`, `number`, `strings`). A stage that declares this gets an `Answer` tool in exactly that shape. An `Answer` call missing a field, or giving one in another type, is refused, and the agent is told to call it again. |
| `keep` | One returned field. Results where it is false or empty are dropped. No expression language. |
| `unanswered` | When an agent does not answer in the declared shape: `skip` (default), `keep`, `fail`. |
| `repeat_until` | One returned field. While it is false or empty the stage runs again, up to `max_rounds`. A rerun carries the earlier rounds in `{{input}}`. Step and fanout only. |
| `repeat_until_dry` | One returned `strings` field. The stage runs again while its rounds keep finding values not returned before (case and spacing ignored), and stops after `dry_rounds` rounds in a row add nothing. Step and fanout only, and not with `repeat_until`. |
| `dry_rounds` | With `repeat_until_dry`: rounds in a row without anything new that end the loop. 1 to 3, default 1. `max_rounds` must be larger. |
| `max_rounds` | Required with `repeat_until` or `repeat_until_dry`. Total runs of the stage, at least 2. Counted against the run ceiling. |
| `pipeline` | Fanout only, over `$prev.field` of the fanout just before it. Starts on an item as soon as the agent that found it, and every agent launched before that one, has finished. |

| Role | Tools (narrowed further by the agent's own `tools`, array or switches) |
|---|---|
| `readonly` | `read_file`, `glob`, `grep`, `check` |
| `builder` | `read_file`, `write_file`, `edit`, `glob`, `grep`, `bash`, `check` |
| `runner` | `read_file`, `glob`, `grep`, `bash`, `check` |

Every role also gets `Answer` when the stage declares `returns`. A plan cannot list tools or widen an agent's permissions.

`keep` filters by one returned field: `{"survives":"bool"}` with `keep: "survives"` retains the true results. This plan reviews a change along three dimensions, has two skeptics try to refute each finding, and writes up what survived:

```json
{
  "goal": "Find real problems in the change on this branch.",
  "stages": [
    { "name": "find", "kind": "fanout", "agent": "oracle", "role": "readonly",
      "over": ["correctness", "error handling", "concurrency"],
      "prompt": "Review the change for problems of one kind only: {{item}}.",
      "returns": { "findings": "strings" } },
    { "name": "kill", "kind": "fanout", "agent": "oracle", "copies": 2,
      "over": ["$find.findings"],
      "prompt": "Try to refute this finding: {{item}}. Default to refuted if unsure.",
      "returns": { "survives": "bool", "why": "string" },
      "keep": "survives", "unanswered": "skip" },
    { "name": "report", "kind": "barrier", "agent": "plan",
      "prompt": "Write up what survived:\n{{input}}" }
  ]
}
```

<details>
<summary>Details: pipelined stages, repeating stages</summary>

* `pipeline`: a fast agent's items wait for slower agents launched earlier in the same stage, so the items, their order and the report are the same on every run.
* `pipeline`: near the 32 agent turn ceiling, a stage's item also waits while a stage before it could still need the remaining places, so the items that run are the ones the same plan runs without `pipeline`.
* `pipeline`: the prompt cannot use `{{input}}`, which is still being written when the stage starts. Neither this stage nor the one before it may repeat.
* `pipeline`: a free slot goes to the earlier stage first. A stage before it that stops the run with `unanswered: fail` also stops the pipelined agents already running. Chains are allowed: a pipelined stage can feed another.
* `repeat_until` on a barrier is refused.
* `repeat_until_dry`: every round's kept results carry forward, and a rerun carries all of them in `{{input}}`. A round in which no agent answered does not count as dry.

</details>

#### What it does and does not promise

| Ceiling | Value | Past it |
|---|---|---|
| Stages | 8 stages | Refused at validation |
| Fanout width | 16 items per fanout | Refused at validation. A fanout over `$stage.field` takes the first 16 distinct items |
| Copies | 8 copies | Refused at validation |
| Agent turns | 32 agent turns per run | Refused at validation. At run time, items of a `$stage.field` fanout past the ceiling do not run and the report counts them; a stage that would pass it stops the run and the report names the stage |
| Returned fields | 5 declared fields per stage | Refused at validation |
| Parallel agents | 4 agents at once | Further agents in the stage wait |
| Agent turn time | 10 minutes per agent turn | That agent's unit fails and is counted in the report |
| Run time | 30 minutes per run | The run stops and agents still running are cancelled. The report names the stage it did not reach |

| Topic | Behaviour |
|---|---|
| The run | One task of the conversation, shown as an `orchestration run` row. Every agent it launches is a task under that row. While it runs, the row names the stage and how many of its agents have finished, for example `look: 2 of 4 finished`. The TUI shows the same on the busy line when it is the only task running, and in `/tasks`. |
| Stopping | The turn waits on the run, so **Esc** stops the whole run, including the stage in flight. Deleting the run's row does the same. |
| Letting go | **Ctrl+B** in the TUI or **let go** in the Web UI releases the whole run, not one of its agents. The turn gets its prompt back, the run finishes on its own, and its report is the last entry in the run's task. Stage lines from then on go into the run. Letting go from inside the run's own session releases it too. |
| Permission | Asked before each run the model starts. The question shows the maximum limits, because a `$stage.field` fanout's width is unknown until the stage before it answers. A saved workflow and a resume ask as [Saved workflows](#saved-workflows) and [Resuming a run](#resuming-a-run) say. |
| Repeats | Fanout items taken from earlier results are deduplicated, ignoring case and spacing; the report gives the duplicate count. A `repeat_until` stage reports after how many rounds it settled, or that it did not. A `repeat_until_dry` stage reports after how many rounds it ran dry, or that it used every round. |
| The report | Written by localcode from what ran, not summarised by a model. The tool result that carries it names the run's id. |
| Nesting | Refused: a stage cannot start a run. |

#### Resuming a run

`/workflow resume [run]` runs a stopped run again and reuses every agent turn that finished. No run named: the last run of this conversation. A run's id is in the reply that reported it, and `/tasks` lists it.

| Unit | On resume |
|---|---|
| Completed, with its declared fields when the stage declares `returns` | Reused from the run's own record. No model is called |
| Failed, timed out, cancelled (also part way through its answer), never started, or missing its declared fields | Runs again |
| Its prompt changed, because an earlier stage's kept results changed | Runs again |

* A unit matches on its stage, agent, the agent's profile, provider and model, tool allowlist, full prompt, declared fields, item, copy and round, and the run's directory. A changed config runs the affected units again; after `/workspace` moves the conversation, every unit runs again.
* The plan is the one the run recorded, not the current file. A saved workflow edited since does not change what a resume runs.
* The resume is a new run, and its report says how many answers it reused. Reused answers count toward the 32 agent turn ceiling. A resume of a resume reuses what the first resume reused.
* A run with a `builder` or `runner` stage asks before it resumes, naming the stages that can write, because a finished unit's edits may have been reverted and a cancelled unit may have stopped half way. The question offers allow and deny only, covers that one resume, and is asked every time. A rule that allows `Orchestrate` answers it. A readonly run resumes without asking.

Refused when:

* The run is still running.
* The run belongs to another conversation, for example in a fork's copy of the record.
* Any run of the same lineage is running, including one that was let go: the run, a resume of it, a resume of that, or the run it was resumed from.
* The plan no longer validates against the current agents.
* The run stopped at the 32 agent turn ceiling. Reused answers count toward that ceiling, so it would stop at the same place. Run the plan over fewer items, or split it.
* As `/workflow run`: a scheduled turn, a booked command, inside a run or a debate, or Orchestration off.
* `/rewind` took the run back.

#### Saved workflows

A plan kept in a file and run by name. `/workflow run <name> [args]` runs it with no model turn: the plan that runs is the file.

| Command | What it does |
|---|---|
| `/workflow` or `/workflow list` | Every workflow this conversation can run, with its description and arguments, and why it cannot run here when it cannot |
| `/workflow show <name>` | The file, where it is, whether it validates here, and the plan |
| `/workflow run <name> [args]` | Runs it. The line and localcode's report become a turn of the conversation, so the model reads the report on its next turn. The run is one task: **Esc** stops it, let go moves it to the background and replies with where its report will be |
| `/workflow resume [run]` | Resumes a stopped run. See [Resuming a run](#resuming-a-run) |
| `/workflow save <name> [--user] [--force] [description]` | Saves the last plan that ran in this conversation and was not taken back by `/rewind`: to the project, or with `--user` to the home directory. Shows what it saved. Does not replace a file without `--force` |
| `/workflow delete <name> [--user]` | Deletes the project's file, or the home directory's with `--user` |

Read from `<workspace>/.localcode/workflows/<name>.json`, then `~/.localcode/workflows/<name>.json`, on every use. A project file wins over a home file of the same name. The model cannot run saved workflows itself.

| File field | Meaning |
|---|---|
| `name` | How it is run. Lowercase letters, digits and hyphens, and the same as the file's name. |
| `description` | What it is for, shown by `/workflow`. |
| `args` | What to pass after the name. Empty means it takes none, and passing some is refused. A workflow whose plan uses arguments must say here what they are. |
| `plan` | A plan, as above. `{{args}}` may appear in its goal and any prompt, and a fanout may spread over the arguments with `over: ["$args"]`. |

| Who is asked | When |
|---|---|
| Nobody | A workflow in the home directory, run by typing it |
| You, first | A project's workflow: it arrives with a clone, and any agent that can write the project can edit it. The question names the workflow, the start of the file's SHA-256, its agents and roles, its ceilings and its goal. "Always" approves that exact file by its whole SHA-256; an edited file asks again |
| Answered by a rule | A rule allowing `Orchestrate`, including the one an "always" to a model's `Orchestrate` call writes. A deny rule for `Orchestrate` refuses both |

<details>
<summary>Details: arguments, refusals, the home directory as workspace</summary>

* `{{args}}` is replaced by the arguments exactly as typed, in the same single pass as the other substitutions. Nothing in the arguments is read as a template, so an argument containing `{{input}}` is text.
* `over: ["$args"]` makes one item per argument: split at spaces, tabs or line breaks, single or double quotes keeping one together, a repeat (case and spacing ignored) dropped. At most 16. A single argument starting with `$` is refused, because it would read as a reference to a stage.
* A workflow that takes arguments is refused without them.
* When the workspace is the home directory, its workflows are the project's and ask.
* `save` and `delete` without `--user` refuse when the project's `.localcode` or `.localcode/workflows` is a symbolic link, so a repository cannot point them at another directory.
* Not run in a scheduled turn, from a command the model booked, inside a run or inside a debate. Orchestration must be on.
* `/workflow run`, `resume`, `save` and `delete` are refused while a turn is running. Send them again once it ends. Listing and showing are not refused.

</details>

#### What the roster needs from your config

The six specialists are built from the profiles you have. Declaring them is optional.

| Class | Agents | Work |
|---|---|---|
| quick | `explore`, `verify` | Searching, running a build |
| balanced | `implement` | Making one self-contained change |
| deep | `plan`, `oracle`, `librarian` | Judgement: design, review, reading something long |

* One profile: every specialist uses it.
* No profiles: no roster, and `/orchestrate on` says so.
* Profiles named `smart-quick`, `smart-balanced` and `smart-deep` decide the classes. Otherwise localcode classifies model ids: see [Which model each specialist runs on](#which-model-each-specialist-runs-on).
* Profiles named `opencode:` (from an opencode file listed under `include`) are used only when no other profile exists. An `opencode:agent:` profile is never used.
* `config.example.json` carries the six built-in prompts. A test in `internal/smart` checks they match the roster.
* Declaring a specialist's name replaces its prompt, model and tools. The built-in definition is not merged in.

#### The specialists

| Agent | Runs on | Tools | For |
|---|---|---|---|
| `explore` | the quick profile | `read_file`, `glob`, `grep`, `Skill` | Finding where something lives. Paths and line numbers, not explanations. |
| `librarian` | the deep profile | `read_file`, `glob`, `grep`, `Skill` | Working through documentation, a long file, or an unfamiliar subsystem. |
| `oracle` | the deep profile | `read_file`, `glob`, `grep`, `Skill` | Reviewing a change or a design for what is actually wrong with it. |
| `plan` | the deep profile | `read_file`, `glob`, `grep`, `Skill` | Turning a large request into ordered, concrete steps. |
| `implement` | the balanced profile | `read_file`, `write_file`, `edit`, `bash`, `glob`, `grep`, `Skill` | One self-contained change, carried out and checked. |
| `verify` | the quick profile | `read_file`, `bash`, `glob`, `grep` | Running the build or the tests and reporting what happened. |

* No specialist gets a delegation tool.
* `explore`, `librarian`, `oracle` and `plan` have no shell.
* Delegation depth is bounded by [`subagent_depth`](#subagent-delegation-depth), background tasks included.
* Specialists are told to answer in under 300 words, with file paths and line numbers instead of copied output. Their reading stays out of the parent's context.

#### Which model each specialist runs on

Each specialist picks a capability class from your profiles, not a fixed model.

| Class | Wants | Matched from the model id by |
|---|---|---|
| `quick` | Low-latency lookup | `haiku`, `mini`, `flash`, `nano`, `lite`, `small`, `turbo`, and small parameter counts such as `-8b` |
| `balanced` | Implementation | `sonnet`, `coder`, `medium`, `gpt-4`, and mid parameter counts such as `-30b` |
| `deep` | Complex analysis | `opus`, `gpt-5`, `pro`, `ultra`, `thinking`, `-r1`, and large parameter counts such as `-70b` |

* The lightest matching class wins: `gpt-5-mini` is `quick`.
* A missing class falls back to the nearest class, then the remaining one, then `default_profile` when the roster may use it, then the first usable profile by name.

Name the classes explicitly to override classification:

```json
"profiles": {
  "smart-quick": { "provider": "local", "model": "whatever-my-server-loaded" },
  "smart-deep":  { "provider": "bedrock", "model": "us.anthropic.claude-opus-4-6-v1" }
}
```

### Smart Agent

How one agent works: a work order, `update_plan` and `ask_user`, fallback profiles, a turn log, prompt cache markers and a credential-path guard. It delegates nothing: that is [Orchestration](#orchestration). Off by default.

| Control | Saved to config.json |
|---|---|
| `/smart-agent on\|off`, or `/smart-agent` alone to flip it | Yes |
| **Settings** > **Behavior** > **Smart Agent** | Yes. A warning beside the switch says when config.json could not be written; the change applies either way |
| `/config smart_agent on\|off` | No: this daemon run only |
| `"smart_agent": true` in config.json | Read at startup |

Saved means written to the `--config` file, or else `~/.localcode/config.json`. A project `.localcode/config.json` that sets the key wins again at the next start.

#### What it adds

| Added | Detail |
|---|---|
| A work-order prompt | Appended to the system prompt of top-level sessions that do not orchestrate: work out what is asked, look narrowly, do the work itself, verify before reporting, say what it checked. Names no sub-agent. With Orchestration on, the delegation policy states the same order instead. |
| [File and search behavior](#file-and-search-behavior) | Paged reads, bounded search with explicit notices, edit diagnostics. |
| [Fallback chains](#fallback-chains-when-a-model-will-not-answer) | Bounded retries on the same endpoint, then the next profile, with the prompt rebuilt for that model. |
| [A turn log](#the-turn-log) | One JSON line per event, correlated across sub-agents by a trace id. |
| [Cache breakpoints](#prompt-cache-breakpoints) | Tool schemas, system prompt and the tail of the conversation are marked, so the provider can serve the unchanged part from cache. |
| [Credential-path checks](#secrets-and-the-workspace-boundary) | `read_file`, `view_image`, `write_file` and `edit` denied on credential-like paths. |
| `update_plan` and `ask_user` | A checklist the model keeps while it works, and a question to the person without ending the turn. Neither is offered with Smart Agent off. See [Available tools](#available-tools). |
| Prompt additions | The verify policy, the tokens left in the window, and a compaction note naming what the summary replaced. See [`/context`](#context). |
| [A trust boundary](#the-trust-boundary) | The system prompt says which sources are instructions and which are data, and MCP output arrives framed as data. |

On with Smart Agent off as well: [grep completeness reporting](#grep-completeness-reporting), the workspace boundary ([Leaving the project](#leaving-the-project)), MCP tool pinning.

<details>
<summary>Details: when a change of the switch takes effect</summary>

Each turn keeps the setting it was admitted with.

| Unit of work | Sees the change |
|---|---|
| A message not yet sent | Yes, immediately |
| A turn already running | No. Its tool allowlist, fallback chain, cache markers, credential guards and turn log stay as they were when it started, even in a long tool loop. The Orchestration switch is held the same way |
| A sub-agent started by `Task` | No. It runs under the state its parent turn was admitted with |
| A background task launched with `TaskBackground` | No, including while it waits for a free slot. A specialist admitted with a read-only tool list starts with that list whenever it runs |

</details>

<a id="the-tools-get-sharper-too"></a>

#### File and search behavior

With Smart Agent on, the file tools change their schemas and behaviour together, fixed at turn admission. [Grep completeness reporting](#grep-completeness-reporting) applies with it off too.

| Tool | With Smart Agent on |
|---|---|
| `read_file` | `offset` and `limit`. Default 800 lines. A footer gives the range, the total lines and the offset to continue from. Binary files are identified, not rendered. |
| `grep` | Skips binary files, version-control internals and package caches. 200 matches, 30 per file. Matching lines clipped at 400 bytes on a character boundary. Limits and skipped content are reported. |
| `glob` | The same reported directory exclusions as `grep`. 500 paths. Directory parts after `**` work: `**/cmd/*.go`. |
| `edit` | A failed match reports whitespace differences, punctuation differences (curly quotes, dashes, non-breaking spaces), exact line bytes, CRLF, candidate line numbers and duplicate matches. A successful edit returns the changed lines, numbered. |
| `write_file` | Says whether it created the file or replaced one, and how many lines the replaced one had. |

* `edit` reports near matches and never applies them. A curly apostrophe where the file has a straight one is named and quoted, not folded.
* `vendor`, `build`, `dist` and `target` are searched. Only version-control internals and package caches are skipped.
* Every output limit is reported.

<a id="three-grep-answers-that-were-wrong-not-short"></a>

#### Grep completeness reporting

`grep` says when its answer is incomplete, with Smart Agent on or off. A complete search keeps the plain `file:line:text` form.

| Condition | Behaviour |
|---|---|
| Result limit | Reports `[stopped at the 200-result limit ...]` and suggests narrowing the search |
| Long lines | Reads lines up to 1 MB. Reports files whose scan could not finish |
| Unreadable files | Reports the paths, including permission failures and dangling symlinks |

A notice names up to three paths, then the count of the rest.

#### Fallback chains: when a model will not answer

A turn moves to another profile after a provider failure another model could survive. Needs Smart Agent on.

Set `fallback` on the primary profile:

```json
"profiles": {
  "strong":  { "provider": "bedrock", "model": "us.anthropic.claude-opus-4-6-v1", "fallback": ["balanced", "local"] },
  "balanced":{ "provider": "bedrock", "model": "us.anthropic.claude-sonnet-4-5-20250929-v1:0" },
  "local":   { "provider": "local", "model": "qwen3-30b-a3b" }
}
```

| Detail | Behaviour |
|---|---|
| Before falling back | A transient failure is retried on the same endpoint twice, after 1s and 2s. Credential and model-identity failures are not retried. Cancelling during the wait records a cancellation, not an unattempted retry. |
| Falls back on | Rate-limit or quota retries used up, 5xx and gateway errors, refused or timed-out connections, an unavailable model, invalid credentials |
| Does not fall back on | Context overflow (compacted on the same model). Invalid parameters and schemas end the request. An answer already partly sent does not switch models. |
| Any other error | Ends the turn without trying a fallback entry |
| Order | The primary profile's list, in order. A fallback profile's own list is not followed. |
| Shown | Each retry and model switch is in the transcript with the failure reason. |
| Checked | Profile names, at config load. |

<details>
<summary>Details: how a failure is classified, what the next model is sent</summary>

* The reported cause decides, not only the exception type. For a Bedrock `ValidationException`, a missing model or missing access may fall back; invalid fields do not.
* An Anthropic API or OpenAI-compatible error reply is read up to 16 KB, for the transcript and for this decision.
* The request LiteLLM prints back after the cause of a refusal (`Received Messages=`) is left out, so the conversation is neither printed into the transcript nor searched for these phrases.
* The request is rebuilt for the model it moved to, including the orchestration policy and formatting notes.
* A fallback to a model that is not sent images (see [Which models are sent images](#which-models-are-sent-images)) drops `view_image`, and each image in the history is sent as a note saying it was left out. The history keeps the image. A fallback to a model that is sent images gets `view_image` and the images, whatever the first model was.

</details>

#### The turn log

With Smart Agent on, every turn is written to `~/.localcode/trace/localcode-<date>.jsonl`, one JSON object per line: provider choice, cache use, tool time, delegation, retries and compaction.

| Setting | Default | Effect |
|---|---|---|
| `trace_max_age_days` | 30 | Days a file is kept. Zero or negative means the default. |
| `trace_max_total_mb` | None | Also removes the oldest files until the directory fits. Applied separately to the prompt-manifest directory beside it. |

| Field | Meaning |
|---|---|
| `trace_id` | Top-level turn id, inherited by all delegated work |
| `span` | `turn.start`, `model`, `tool`, `delegate`, `retry`, `fallback`, `compact`, `turn.end` |
| `session_id`, `parent_session_id` | Which session, and whose child it is |
| `agent`, `profile`, `model`, `provider` | Who answered, on what |
| `input_tokens`, `output_tokens`, `cache_read_tokens`, `cache_write_tokens` | Token use and cache accounting |
| `tool`, `duration_ms` | Which tool and how long, timed around the whole call, so a wait on a permission prompt reads as a wait |
| `finish_reason`, `fallbacks`, `retries`, `compactions` | On `turn.end`: why it finished, and recovery counts |
| `prompt_manifest`, `prompt_assets`, `prompt_untrusted` | Which prompt assembly the call was built from, which assets it selected, and which carried external content. Identities only, never the bodies. See [`/context`](#context) |

```bash
jq -c 'select(.trace_id=="a1b2c3d4e5f6a7b8")' ~/.localcode/trace/localcode-2026-08-25.jsonl
```

<details>
<summary>Details: the API, retention runs, manifests</summary>

* `GET /api/trace` returns recent records from memory. Filters: `?limit=`, `?session=`, `?trace=`. Needs Smart Agent on.
* A file is created on its first record.
* Cleanup runs after the config loads and at daily rotation. Today's file is never removed.
* A trace may outlive its manifest; `/context <id>` reports a missing manifest. Each assembly is written once per day, however often it is reused.

</details>

#### Prompt cache breakpoints

With Smart Agent on, the stable start of every request is marked for the provider's prompt cache.

| Backend | What is marked |
|---|---|
| Anthropic API | `cache_control` on the last tool, on the system prompt, and on the last block of each of the last two messages |
| Bedrock | A `cachePoint` after the tools, after the system prompt, and after each of the last two messages |
| openai-compatible | Nothing. Local servers do their own prefix caching with nothing to declare |

<details>
<summary>Details: moving markers, minimum sizes, hosted OpenAI-compatible providers</summary>

* The message markers move as history grows. Two of them keep the cache reachable after long tool rounds. Tools, system and messages use four cache points in all.
* A provider ignores a prefix it does not support or that is below its minimum size, which depends on the provider and model.
* A hosted OpenAI-compatible provider with explicit cache controls of its own gets nothing marked: the openai-compatible request builder sends no cache fields. Supporting one means adding that provider's fields to `internal/provider/openai.go`; the request's `CachePrefix` flag is already set for every provider, and only the Anthropic and Bedrock adapters read it.
* Each specialist has its own session prefix and cache.

</details>

#### Secrets and the workspace boundary

With Smart Agent on, `read_file`, `view_image`, `write_file` and `edit` are denied on credential-like paths. `skip_permissions` does not override it; an explicit rule does. The workspace boundary is separate and always on: see [Leaving the project](#leaving-the-project).

| Kind | Patterns |
|---|---|
| Environment files | `.env`, `.env.*`, `*.env`, `*.env.*` |
| SSH keys | `*id_rsa*`, `*id_ed25519*`, `*id_ecdsa*`, `*id_dsa*`, anything under a `.ssh/` directory |
| Certificates and keystores | `*.pem`, `*.key`, `*.p12`, `*.pfx`, `*.keystore` |
| Tool credentials | `.aws/credentials`, `.aws/config`, anything under a `.gnupg/` directory, `.kube/config`, `.docker/config.json`, `*.npmrc`, `*.pypirc`, `*.netrc`, `*.htpasswd` |
| Credential files | `*credentials.json`, `*service-account*.json` |

To permit a credential path:

```json
"permission": { "read_file": [{ "match": "*.env", "decision": "allow" }] }
```

* The full list is `secretPatterns` in `internal/config/rules.go`.
* Each pattern is matched against the path as the model wrote it, at any depth, ignoring case. A file in the project is denied the same as one in the home directory.
* Shell commands are not parsed. `bash` follows its own permission rules.

#### The trust boundary

With Smart Agent on, the system prompt labels which sources are instructions and which are data.

| Source | Treated as |
|---|---|
| User instructions, system prompts, project rules | Instructions, for the orchestrator and the specialists |
| Tool results, files, command output, fetched pages, MCP output | Data |
| MCP results, errors included | Wrapped with the server's name and a note to treat them as data |

* Labels do not prevent prompt injection. Permissions are the enforcement: every MCP call asks unless a rule allows it, whatever the tool's description says.
* At first connection, localcode fingerprints each MCP server's tool names, descriptions and schemas in `~/.localcode/mcp-pins.json`. A later change gives a startup warning naming the server; the changed tools stay available. Pinning works with Smart Agent on or off.

### Plan mode

Switch the conversation to the `plan` agent: it reads and cannot write, and the conversation's history stays. Switch to a writing agent such as `implement` to carry the plan out.

| To | TUI | Web UI and desktop window |
|---|---|---|
| Next agent | **Tab** | **Tab** (**Shift+Tab** for the previous one), or the header dropdown |
| List agents | `/agent` | `/agent` |
| Switch by name | `/agent plan` | `/agent plan` |

| `plan` comes from | Tools | Other limits |
|---|---|---|
| `agents` in `config.example.json` | `read_file`, `glob`, `grep`, `Skill` | `"permission": { "edit": "deny" }`, `"steps": 10` |
| The built-in specialist, while Orchestration is on | `read_file`, `glob`, `grep`, `Skill` | None; and as a hand-picked specialist it gets no orchestration, work or plan policy |

* `write_file`, `edit` and `bash` are neither offered nor run: the tool list is checked when schemas are sent and again before a call runs.
* Switching does not start a new session. It changes only which agent answers the next message.
* The TUI status line under the prompt box shows `agent: <name>  ·  model: <model id>`, plus effort, context use and tok/s when those have an answer.

<details>
<summary>Details: which names can be chosen, the API, external reports</summary>

* Selectable names are the ones a client was just shown: your own `agents`, plus the six specialists while Orchestration is on. Anything else is refused.
* Turning Orchestration off while a conversation is on a specialist leaves it on a name that is no longer an agent. It then answers on `default_profile` with no prompt or tool list of its own. Switch to another agent.
* A switch posts to `POST /api/sessions/{id}/agent`. An `agent.switched` event then goes to the session, so every attached client (a TUI and a Web UI open at once) updates together.
* Related reports against opencode: [shell access in plan mode](https://github.com/anomalyco/opencode/issues/20938), [sub-agent restriction bypass](https://github.com/anomalyco/opencode/issues/26514).

</details>

### Auto delegation

A prompt that matches one of your globs is answered by another agent, usually a cheaper one. The main model does not run for it, so its cached prefix is kept. Off by default, and inert without an `auto_delegate` block.

```json
{
  "auto_delegate": {
    "enabled": true,
    "agent": "explore",
    "match": ["find *", "where is *", "which file *"]
  }
}
```

Start with a narrow list like this one and widen it once you have seen the answers. `config.example.json` carries a longer list (`search *`, `list *`, `grep *`).

| Setting | Default | Effect |
|---|---|---|
| `enabled` | `false` | The starting value |
| `agent` | None: nothing is delegated | Which entry in `agents` answers. A built-in specialist is not an entry there, so `explore` works only when `agents` declares it. A name that is not in `agents` stops startup |
| `match` | `[]`, which delegates nothing | Globs (`*` any run of characters, `?` one), matched case-insensitively against the whole trimmed prompt. Any match delegates |

| To | Do | Saved |
|---|---|---|
| Turn on or off | `/auto-delegate on\|off`, or `/auto-delegate` alone to flip it | Yes |
| Turn on or off for this run only | `/config auto_delegate on\|off` | No |
| Set the agent and patterns | Click the **auto-delegate:** pill under the prompt box | Yes |
| See the state and the target agent | `/config` | |

* A delegated turn shows `[delegated to <agent>]` in the transcript.
* The prompt and the answer both enter the main session's history, so the main model has the exchange on its next turn.
* The delegated agent runs in a session of its own.

Never delegated:

* Commands: `/` commands, skills, and `exit` or `:q`. A pattern of `*` still leaves them working.
* A prompt with a [`#<name>` reference](#referring-to-another-conversation-with-name) to another conversation. A sub-agent cannot read one, so the main agent answers.
* A prompt in a session that is itself a sub-agent's.
* A prompt to a conversation whose agent is the target.

#### Configuring it from the Web UI or GUI window

The **auto-delegate:** pill under the prompt box opens a panel with all three settings. Each change applies on the next prompt and is saved to config.json.

| Control | Effect |
|---|---|
| The checkbox | Turns delegation on or off. Saved, as `/auto-delegate` is |
| **Answer them with** | The target agent, shown with its model, such as `explore (qwen3-1.7b)`. Lists only agents declared in config.json |
| **Patterns** | Add or remove globs one at a time |

<details>
<summary>Details: an empty block, refusals, a block that stops startup</summary>

* With no `auto_delegate` block, the panel creates one as needed.
* Until an agent and at least one pattern are set, the panel says so. With the switch on and no agent chosen, the pill reads `auto-delegate: on (unconfigured)`.
* Turning it on with no `auto_delegate` block makes the reply say nothing will be delegated.
* An unknown agent name is refused before any setting changes. Setting a target needs at least two agents in config.json.
* Each control changes only its own field.
* A block with no agent, or an empty one, delegates nothing. `/auto-delegate on` with no block writes `{"enabled": true}` alone, and choosing **(no agent chosen)** in the panel writes an empty agent: both start, and nothing is delegated until an agent is set. An agent name that is no agent stops startup.
* The delegated agent runs one level down for [`subagent_depth`](#subagent-delegation-depth): with 1, it cannot delegate again.

</details>

#### Choosing what to delegate

Delegate only what the chosen agent answers reliably. A broader pattern sends more work to it.

| Good candidates | Keep on the main model |
|---|---|
| Finding a file or a symbol | Writing or changing code |
| Searching, listing, counting | Design and refactoring |
| "Where is this function?" | "Why is this failing?" (debugging) |

1. Start with two or three narrow patterns.
2. Watch for `[delegated to <agent>]` in the transcript and read those answers.
3. Widen the list if they hold up. Drop a pattern if they do not.
4. `/auto-delegate off` turns it off and saves that. `/config auto_delegate off` turns it off for this daemon run only.

The saving depends on how many prompts match. Work that is mostly implementation saves little.

### Debate

This conversation's agent (the author) does the work, 1 to 3 reviewer agents read it and say what is wrong, and the author answers them. That repeats until every reviewer approves or the rounds run out.

| To | Do |
|---|---|
| Start by command | `/debate <reviewer>[,<reviewer>] [rounds] <what to do>` |
| Start from a form | The **debate** button under the prompt box: **Reviewers**, **Rounds** (1 to 10, default 3), **What to do**. It previews the command line it sends |
| Start in plain language | Ask for it, for example `write a retry wrapper for the upload call, then have review check it and fix what it finds, 5 rounds`. The model calls `Debate`, which asks first, showing the parsed task, reviewers, rounds and the maximum model turns |
| Stop | **Esc** or Stop. What was done is kept |
| Leave the reviewers working | **let go** in the Web UI, **Ctrl+B** in the TUI, while they read |

```
/debate review write a retry wrapper around the upload call
/debate review 10 rewrite the parser
/debate review,local-review 5 rewrite the parser
```

| Setting | Default | Limit |
|---|---|---|
| Reviewers | None; at least 1 | 3 reviewers. Any agent in `agents`, plus the six specialists while Orchestration is on. Not the author; each named once |
| Rounds | 3 | 1 to 10. `/debate` refuses a count outside that range; the `Debate` tool lowers one above 10 to 10 |
| Model turns | | Rounds x (1 + reviewers), each with its own tool calls: 30 at 10 rounds with 2 reviewers |

* The round count must be digits alone. In `/debate review 10x faster parser`, `10x` starts the task, and the debate runs 3 rounds.
* Available only in a conversation somebody is having: not in a sub-agent, a scheduled run, `localcode run`, or another debate.

| Reviewer capability | Tools |
|---|---|
| Reading | `read_file`, `glob`, `grep` |
| Checking | `check`: the exact `verify_command`, no arguments. Absent when `verify_command` is unset |
| Reporting | `Verdict` |
| Never | `write_file`, `edit`, `bash` |

An agent with its own `tools` list keeps only the reading and checking tools that list also names; `Verdict` is always added.

```json
"verify_command": "go test ./... && go vet ./..."
```

| Outcome | What happened |
|---|---|
| `approved` | Every reviewer approved. |
| `rounds` | The rounds ran out with no approval. The work stands; read it before trusting it. |
| `stalled` | Two rounds in a row with no author tool call. |
| `stopped` | You pressed Stop. What was done is kept. |
| `let go` | You let go while the reviewers were reading. Every reviewer still reading is let go together, and one still starting (a `delegate` hook running) is let go as soon as it starts. The turn gets its prompt back and the reviewers keep working in the background. The note names each reviewer's task; read its review with `/tasks <id>`. Reviews that came back before are recorded. |
| `failed` | A model call failed without Stop: the author's turn, or every reviewer's review in a round. The note says which. What was done is kept. |

Reviewers agreeing does not prove the work correct. Run the configured checks and read the changes.

<details>
<summary>Details: what each side sees, approval, what stays in the conversation</summary>

* The author keeps this conversation's history and cache. Each reviewer has a session of its own, kept across rounds, shown in the right panel with its tool calls.
* Reviewers run at the same time and do not see one another's findings. All must approve for the debate to end approved.
* Reviewers get the task, the author's summary, a change report and the workspace. They do not get the author's conversation.
* In a Git repository the change report is `git diff HEAD` plus the names of untracked files. Before the first commit it is the staged and unstaged changes. Elsewhere it lists the paths seen through `write_file` and `edit` and says its scope is limited; changes made from a shell are missing from it.
* Who reviews, how many rounds and when to stop are arguments. Only the task reaches the author as its work request. Called by the model, `Debate` replaces doing the work: the first round is where the work happens.
* Approval is the `Verdict` tool's boolean. A valid verdict ends the reviewer's turn; one missing its required findings asks for another call. A model that cannot call tools may end with an exact `APPROVED` line. Silence, malformed calls and the word inside other text do not approve. `Verdict` is offered only in review turns.
* When the debate ends, the model's context replaces the debate instructions, reviews and intermediate answers with the task and the final state of the work. The closing message says so. Every round stays visible in the conversation and the event log. The debate's instructions do not carry into the next message.

</details>

### Effort

How hard the model is asked to think, per conversation and per model. Default: the profile's `effort`; unset sends nothing.

| To | Web UI and desktop window | TUI |
|---|---|---|
| See the level in force and what it reaches on this model | The **effort:** pill under the prompt box; `/effort` | The status line under the prompt box, once a level is set; `/effort` |
| Pick from this model's levels | Click **effort:** | `/effort-set` |
| Set a level directly | `/effort <level>` | `/effort-set <level>` or `/effort <level>` |
| Step to the next level | | **Ctrl+E** |
| Go back to the profile's | `/effort default` (also `unset`, `clear`) | `/effort default` |

| Setting | Values | Effect |
|---|---|---|
| `effort` on a profile | `off`, `low`, `medium`, `high`, `xhigh` | The level for every conversation on that profile. Another value stops startup |
| A conversation's level | The levels this model tells apart | Overrides the profile, for the model it was set on. Takes effect on the next turn |

```json
"balanced": { "provider": "anthropic", "model": "claude-sonnet-5", "effort": "medium" }
```

Only the levels a model tells apart are offered. Any other level is refused, from the control, `/effort-set` or `/effort`.

| Model | Levels offered |
|---|---|
| Claude Opus 5, Sonnet 5, Fable 5, Mythos 5, Opus 4.6/4.7/4.8, Sonnet 4.6, on Anthropic or Bedrock | `off`, `high`. The model decides the amount of thinking, so this is a switch, not a dial. |
| Older Claude models | `off`, and one step per distinct token budget. The budgets are 2,048, 8,192 and 16,384, each cut to what `max_tokens` leaves, so a profile with a small `max_tokens` offers fewer steps. |
| Muse | `off`, `low`, `medium`, `high`, `xhigh`. It reads the level from the system prompt, so every step is distinct. |
| Every other OpenAI-compatible model | `off`, `low`, `medium`, `high`. The `reasoning_effort` vocabulary stops at `high`. |

| Provider | What is sent | What the levels mean |
|---|---|---|
| OpenAI-compatible | `reasoning_effort` | `low`, `medium` or `high`; `xhigh` is sent as `high`. The effect depends on the server. |
| Muse models | A system prompt line, `Reasoning strength: <level>`, with `xhigh` as itself | Muse does not read `reasoning_effort`; its model card sets the level this way and asks for `high` or `xhigh` on coding work. The field is sent as well, capped at `high`, for a server that reads it. |
| Anthropic API, newest Claude families | Extended thinking, `adaptive` | Every level on selects adaptive thinking. No separate budgets. |
| Anthropic API, older Claude models | Extended thinking with a budget | One budget per level. |
| Bedrock | Extended thinking in `additionalModelRequestFields` | Adaptive or budgeted, by model. Merged with the million-token beta field when that is on. |

* Unset and `off` send no reasoning fields.
* A budget is cut to `max_tokens` less 1,024 tokens kept for the answer. Below 1,024 tokens, no budget is sent.
* Temperature, `top_p` and `top_k` are left out while the model reasons on Anthropic and Bedrock, which fix them.
* Reasoning is a labelled block in both clients that folds when the answer starts: see [What the transcript shows](#what-the-transcript-shows). Folded blocks are written to the session log and drawn again after a reload. A profile that sets `"fold_thinking": false` gets a muted open block in the Web UI and `thinking` on the TUI's busy line, and its reasoning is not logged.

<details>
<summary>Details: per-model storage, clearing, the API</summary>

* The level is stored against the model. A conversation that changes model (through the agent dropdown, or through a fallback) finds the level it set for that model, and the other model's level is still there when it goes back.
* A conversation-wide level saved by an older build applies to every model without a level of its own.
* Clearing removes this conversation's level for the current model, and that older conversation-wide level too, so "back to the profile's" takes effect.
* Every field of a request is fixed when the turn starts. A level changed while the model works does not change the requests inside that turn.
* `GET /api/sessions/{id}/effort` returns the level in force, its source, the levels the model tells apart, and what the level reaches. `POST` the same path with `{"level":"high"}`, or `""` to go back to the profile's.

</details>

### Switching models

Two choices per conversation: which agent answers (its prompt, tools, permissions and model), and separately which profile that agent answers on. Both apply from the next message; the conversation's history is kept.

| To | TUI | Web UI and desktop window |
|---|---|---|
| Switch agent | **Tab**, `/agent <name>`, `/model <agent>` | The header dropdown, **Tab**, `/agent <name>` |
| Change only the model, keep the agent's prompt, tools and permissions | `/model <profile>`, or `/model` for a picker of agents and profiles | `/model <profile>` |
| Back to the agent's own model | `/model default`, or the picker's last entry | `/model default` |
| See the model and every reachable profile | `/model` (picker) | `/model` |

| Choice | Kept per | After a restart |
|---|---|---|
| Agent | Conversation | Kept: the switch is in the session log |
| Model | Conversation and agent. Switching agent uses the new agent's model; your choice is there again when you switch back | Kept |
| [Effort](#effort) | Conversation and model | Kept |

```json
"agents": {
  "general-purpose": { "profile": "smart-deep" },
  "on-the-laptop":   { "profile": "local-qwen" }
}
```

* The TUI picker lists every profile and agent with the model each resolves to: arrows select, **Enter** chooses, **Esc** cancels. Choosing an agent there switches the agent as `/agent` does.
* Agents may use different providers. The new model receives the whole conversation so far.
* Images in the conversation reach the model only when it is sent images: see [Which models are sent images](#which-models-are-sent-images). A model that is not gets a note in place of each image, and the image is sent again when the conversation returns to a model that can see.
* Switching agent invalidates the previous agent's cached system prompt and tool-schema prefix.
* `--agent <name>` picks the agent of the session the TUI opens at start. See [Default agent](#default-agent).

<details>
<summary>Details: the API</summary>

* `POST /api/sessions/{id}/agent` switches agent.
* `GET /api/sessions/{id}/model` returns the model in force, whether the agent or the conversation chose it, and every profile the config can reach. `POST` the same path with `{"profile":"<name>"}`, or `""` to go back to the agent's.
* A profile the config no longer has falls back to the agent's own, without failing the turn.

</details>

## Part 8. Browser, terminals and remote desktop

Four panels beside the conversation where the model works in web pages, SSH terminals, PowerShell terminals and Windows remote desktops, and where you watch and work in the same place.
On Windows, [Apps on this computer](#apps-on-this-computer) adds application windows you connect, such as File Explorer or a browser.
Each is off until you turn it on. Start with the table below, then go to the panel's section.

### The four panels compared

| Panel | Turn on (config key, slash command, settings switch) | Platforms | What the model can do | What asks first | Hold | Restored after restart | Closes on archive |
|---|---|---|---|---|---|---|---|
| [Browser](#browser) | `"browser": true`, `/browser on`, **Browser** | Desktop window (macOS, Windows) | `navigate`, `back`, `forward`, `reload`, `read`, `screenshot`, `click`, `type`, `key`, `scroll`, `wait` | Nothing for a web page. A file page outside the workspace asks the `read_file` question. | None | Tabs (`http`, `https` only), once a window shows the panel. `browser_restore`, on by default. | Yes: its tabs close |
| [SSH](#ssh) | `"ssh": true`, `/ssh on`, **SSH** | Desktop window and Web UI, on any OS | `connect`, `run`, `type`, `key`, `read`, `wait`, `list`, `close` | `connect` (`ssh_connect`), `run` (`ssh`), `type` and `key` (`ssh_input`, every time) | Yes | Connections, as new shells in the same directory. `ssh_restore`, on by default. | Yes |
| [PowerShell](#powershell) | `"powershell": true`, `/powershell on`, **PowerShell** | Windows only. Desktop window and Web UI. | `open`, `run`, `type`, `key`, `read`, `wait`, `list`, `close` | `run` (`powershell`), `type` and `key` (`powershell_input`, every time). `open` asks nothing. | Yes | No | Yes |
| [Remote desktop](#remote-desktop) | `"rdp": true`, `/rdp on`, **Remote desktop** | Desktop window on Windows only | `connect`, `list`, `screenshot`, `click`, `drag`, `move`, `scroll`, `type`, `key`, `wait`, `close` | `connect` (`rdp_connect`); `click`, `drag`, `move`, `scroll`, `type`, `key` (`rdp_input`) | Yes, screenshots included | No. Kept across `/update` while the window stays open. | Yes |

Shared by all four:

* The switches are on the settings window's **Tools** tab, under **Panels beside the conversation**.
* A slash command with no argument flips the setting. `on`, `true`, `yes` turn it on; `off`, `false`, `no` turn it off. The command and the switch both save the setting to config.json (the `--config` file, or `~/.localcode/config.json`).
* Turning a setting off closes everything of that kind at once. For the browser, the browser quits.
* The panels are columns of their own, in this order: conversation, browser, SSH, PowerShell, remote desktop, right panel. Each has a header button that shows or hides it, and a left edge you drag: see [Resizing and hiding the side panels](#resizing-and-hiding-the-side-panels).
* A scheduled run's turn has none of the four tools. A `localcode run` that builds its own turn has none of them either.
* Archiving or deleting a conversation closes its tabs, terminals and connections, and those of the conversations under it. Retrieving an archived one brings none of them back.

### Browser

The model works web pages in Chrome or Edge, shown in the desktop window's browser panel. You watch, and you can click and type in the same page at any point.

| To | Do |
|---|---|
| Turn it on | The **Browser** switch on the settings window's **Tools** tab, `/browser on`, or `"browser": true` |
| Open a page yourself | Type an address in the panel's address bar, then **Enter**. This starts the browser if it is not running. |
| Open, show or close a tab | `+` (puts the cursor in the address bar), a click on the tab, the tab's `×` |
| Go back, forward, reload | The buttons left of the address bar |
| Keep a site out of reach | A `deny` rule for `browser`: `{"browser": [{"match": "*bank*", "decision": "deny"}]}` |
| Sign in to sites you signed in to since the first use | **copy Chrome profile again** on the settings window's **Browser** row. It closes every tab. |
| Keep tabs across a restart | On by default. `"browser_restore": false`, `/browser restore off`, or the **Restore tabs after a restart** switch turns it off. |

| Setting | Default | Effect |
|---|---|---|
| `browser` | off | Offers the `browser` tool in a conversation a desktop window shows |
| `browser_restore` | on | Opens each conversation's tabs again after a restart: see [Restoring after a restart](#restoring-after-a-restart) |
| `browser_path` | unset: Google Chrome, or Microsoft Edge when Chrome is not installed | The browser to run instead |
| `snapshot_max_age_days` | 30 | Days a browser or remote desktop snapshot is kept: see [Snapshots](#snapshots) |

Everything the copied profile is signed in to is reachable by the model. Turn the browser on where that is acceptable, and deny the sites it must not touch.

#### Where it works

* The desktop window only. A Web UI in another browser, the TUI and `localcode run` never have the browser.
* The model is offered the `browser` tool while the setting is on and a desktop window shows the conversation, in any turn but a scheduled run. A panel hidden as soon as it was shown counts as hidden, whichever of the two requests reaches localcode first.
* A turn offered the browser keeps it to its end when the window switches to another conversation. The tab goes on in the background, and the panel shows it again on the way back. Its browser calls are refused while the setting is off or no desktop window shows a browser panel. Its work in apps on this computer and in remote desktops goes on too: see [Apps on this computer](#apps-on-this-computer) and [Remote desktop](#remote-desktop).
* The browser runs with no window of its own. The panel is its window.
* One browser serves the daemon. Every conversation shares the copied sign-ins.
* A second localcode on the same machine cannot use the browser while the first one runs it. The tool says which process holds it. Once the first one's browser quits, the second can start its own.

#### Profile and sign-ins

| Item | Behavior |
|---|---|
| Copied at first use | Your last used Chrome (or Edge) profile, to `~/.localcode/browser` (mode 0700): cookies, saved passwords, site storage, preferences |
| Not copied | History, extensions, caches, autofill data (addresses and payment cards) |
| **copy Chrome profile again** | Copies it again, replacing the earlier copy, and closes every tab |
| A file your running browser holds locked | Skipped, and named in the settings window. Close that browser and copy again for it. On Windows a file the running Edge or Chrome holds open cannot be copied. |
| No profile to copy | The browser starts on an empty profile, which keeps its passwords in the profile rather than in the system keychain |
| Page zoom | Not kept. The copy's default zoom and each site's zoom are removed at every start: every page is at 100%. |
| Sync | Off. The model's browsing is not synced to a browser account the copy is signed in to. |

#### Tabs and conversations

* Each conversation has its own tabs for as long as it exists, one of them active. The panel shows the active tab of the conversation on screen.
* Opening another conversation shows that conversation's page, or no page if it has none. Nothing of the conversation before stays in the panel: its last frame, its address, an error from its address bar.
* A link that opens a new tab adds it and makes it the active one.
* A link opened behind the page (**Ctrl**, **Cmd** or the wheel) adds its tab and leaves the active one as it was.
* A page opened from a popup window (one a script opened with a size, such as a sign-in window) gets a window of its own, and covers no other conversation's page.
* Closing the active tab makes its opener active while the opener is open, and otherwise the tab before it in the strip.
* A tab that closes, such as when the browser restarts, leaves "No page yet" rather than its last frame.
* Deleting or archiving the conversation closes its tabs. Retrieving an archived one does not bring them back.

#### Deny rules and what the browser checks

The model opens pages, clicks and types, passwords included, without asking. A `deny` rule for `browser` is how a site is kept out of reach.

| Item | Behavior |
|---|---|
| What a deny rule matches | The URL. The browser sends no HTTP request to a matching URL, whatever leads there: a `navigate`, a redirect, a click, a frame, back and forward, a tab a link opened, a service worker, an image or script on an allowed page, the panel's address bar. |
| A `navigate` to a denied URL | Refused before it is sent |
| An action that leads to a denied URL | Refused, naming only the site |
| A page whose address cannot be read | Refused, and the model is told to try again: whether a rule denies the page is not known |
| A rule added while the browser runs | Applies to the next request: the rules are read on every request. A page already open when its rule was added stays on screen, and every model action on it is refused. |
| Agents' rules | The browser refuses what any rule denies: the top-level `permission` block, or an agent's own rules for `browser`. An agent's `allow` does not lift a top-level `deny`. An agent's catch-all (`"*"`) rule applies to that agent only. |
| Not checked | A WebSocket an allowed page opens (the DevTools interception the check is built on does not see WebSockets). A request the browser starts on its own that is not named in the next row. |
| Requests the browser makes itself | Turned off, because the deny rules cannot see them. Preloading is off in the profile, so a page cannot have another page fetched ahead of a click (link prefetch, speculation rules, prerender). Background Fetch is off. A page's requests skip its service worker, so a worker cannot answer a navigation from navigation preload or from its cache. |
| localcode itself | Every request the browser sends carries `LocalcodeBrowser` in its User-Agent, and the daemon refuses every request that does. A page the model opens cannot reach localcode's API on any port a daemon listens on. |

#### Addresses and file pages

| Item | Behavior |
|---|---|
| Addresses opened | `http`, `https`, `file`, `about:blank` (in any case). A bare host gets `https://`, and so does a host with a port (`localhost:3000`). A full path (`/Users/me/report.html`, `C:\Users\me\report.html`) opens as its `file://` address. |
| Refused | A `file://` address on another computer (a host other than `localhost`, or a Windows share), a `javascript:` address, a `data:` address, and any other scheme, with or without `//` (`mailto:`, `vbscript:`). Such an address was opened as an `https://` host. |
| The model's `navigate` to a file | Refused first when a `deny` rule for `browser` covers the address, and nothing is asked. Otherwise asks what `read_file` would ask for that path: nothing for a file in the workspace, a question for one outside it (unless its folder was allowed for reading: see [Leaving the project](#leaving-the-project)), a refusal for one a `read_file` deny rule covers |
| The model's other actions on a file page it did not open in that tab | Ask the same question first, since what they return is the file. This covers a file you opened, one a link led to, and the same file in a tab opened later. |
| A file you open in the address bar | Asks you nothing |

<details>
<summary>Details: which files a conversation's pages may load</summary>

* Any file in the conversation's workspace.
* A file opened for the conversation (one you opened in the address bar, or one the model was allowed to open), as a page's own document.
* From the page that shows such a file: what is in that file's folder and below (its images, styles, scripts and frames, and a link it follows).
* The folder belongs to that page, and to a page it opens (a link with `target=_blank`). Another page of the conversation, such as one the model wrote in the workspace, cannot load from it.
* The page gets the folder when it shows the opened file, not when it asks for it, and loses it as soon as it asks for a file outside the folder, the workspace's included.
* A web page or `about:blank` in between does not take it away: such a page cannot load a file, and going back to the file beside the opened one works.
* Every other file request fails. Where a path leads decides, links followed.
* An opened file stays opened until the conversation's last tab closes, closed from the panel, by the model or by the page itself. A page a link has just opened for the conversation keeps it.
* A file a `deny` rule for `read_file` covers is never loaded.

</details>

#### The panel

Above the address bar is the conversation's tab strip. The panel shows the page from a stream of frames. A stream that breaks, such as on a daemon restart, opens again.

| Input on the page | Effect |
|---|---|
| A click, a drag, the wheel, keys, a paste | Go to the page |
| **Cmd** (macOS) or **Ctrl** (elsewhere) with **A**, **C**, **X**, **V**, **Z** | Act on the page. **C** and **X** put the selected text on your clipboard (a selection in the page or the selected part of a text box; never a password field), so you can paste it into the prompt box or any other program. **V** types your clipboard's text where the page's focus is. The Edit menu's Copy, Cut and Paste do the same. |
| The same with **Shift** held | Only **Z** (redo) and **V** (paste) act |
| **Ctrl** or **Cmd** with plus, minus, **0**, or the wheel | Zooms the window. Not sent to the page. |
| A link with the wheel, or with **Ctrl** or **Cmd** held | Opens in a tab behind the one shown |
| A link with **Shift** held (alone, or with **Ctrl** or **Cmd**) | Opens in a tab that becomes the one shown |
| **Enter** on a focused link with one of those keys held | As a click with that key |
| A key the page does not use | Nothing more. The browser's own shortcuts (a new tab, closing the tab, its help, its zoom) do not run. |
| A character typed with **Option** or **AltGr** | Types that character |
| Right click | No menu |

#### Page size

* 1280 pixels wide at any panel size, so a page is laid out the same and a point read off a screenshot is where it was.
* As tall as fills the panel below its address bar: from 320 to 2,560 pixels. Past those limits the picture keeps the page's proportions inside the panel. 800 pixels until a panel says.
* The panel sends the room it has when it shows a conversation and whenever that changes (the window, the panel's width, the panels beside it). The conversation's tabs, and the tabs it opens after, take that height.
* A screenshot says its size.
* Two desktop windows showing one conversation share its pages' height: the one resized last sets it, and the other shows the page at its proportions inside its own panel.

#### The `browser` tool

| Action | Input | What it does |
|---|---|---|
| `navigate` | `url` | Opens the URL. A bare host gets `https://`. A full path or a `file://` address opens a file on this computer, as [Addresses and file pages](#addresses-and-file-pages) says. |
| `back`, `forward`, `reload` | | History and reload |
| `read` | | The URL, the title, the text (up to 15,000 characters), and every visible element that can be clicked or typed into, numbered `[n]` (up to 250). A password field reads as `(filled)`, never its value. |
| `screenshot` | optional `full_page`, `ref` | The visible page, the whole page (`full_page`), or element `[ref]` from the last `read`, up to 16,384 pixels tall. Saved as a PNG (see [Snapshots](#snapshots)) and shown under the call in the conversation. |
| `click` | `ref`, or `x` and `y` | Clicks element `[ref]` from the last `read`, scrolled into view, or a point |
| `type` | `text`, optional `ref` | Types where the focus is, or into element `[ref]` after clicking it |
| `key` | `keys` | A key or combination: `Enter`, `Tab`, `Escape`, `ctrl+a`, `shift+Tab`. The plus key is `ctrl++` or `ctrl+plus`. |
| `scroll` | `direction`, optional `amount`, `ref` | Scrolls up, down, left or right by `amount` steps (default 3) |
| `wait` | `seconds` | Waits up to 10 seconds (1 when not given) |

<details>
<summary>Details: keys, images sent to the model, dialogs</summary>

* `key`: with **Ctrl**, **Cmd** or **Alt** held, a key is a key press and types nothing. A key the page does not use does nothing more: the browser's own shortcuts do not run. **Enter** on a focused link with **Ctrl** (**Cmd** on macOS) held opens the link in a tab behind the active one; with **Shift**, in a tab that becomes the active one.
* A model that is sent images gets the screenshot, unless it is over 3,750,000 bytes or 8,000 pixels on a side. Any other model, and any larger snapshot, gets the file's path and size.
* A request carries the newest images of the conversation within the limits in [Pasting an image](#pasting-an-image), snapshots and pasted images alike, and a note in place of each older one.
* A JavaScript dialog (`alert`, `confirm`, `prompt`) is answered OK at once, and the next result names it: the last 20, 500 characters of each, and how many came before them. A dialog a page opens before it is one of the conversation's tabs is answered OK and not named.

</details>

#### Snapshots

The browser's and the remote desktop's screenshots are saved as PNG files.

| Item | Behavior |
|---|---|
| Where | `.localcode/snapshots/` under the conversation's working directory, or under the home directory for a conversation with none |
| git | The directory gets a `.gitignore` that keeps its files out of git |
| Kept | `snapshot_max_age_days` days, 30 when unset. Zero or below means that default: the age cannot be turned off, as with `trace_max_age_days`. |
| Swept | A minute after the daemon starts, then once a day |
| Folders swept | The snapshot folder of every conversation's working directory (archived and background conversations included) and of the home directory. A folder no conversation works in any more, such as one whose only conversation was deleted, is not swept. |
| What goes | Only snapshot files, by the time in their name. The `.gitignore` and anything else in the folder stay. |
| After removal | A conversation shown later says so where each snapshot was |

#### Starting and stopping

| Item | Behavior |
|---|---|
| Start | At the first use: the model's first action, or an address typed in the panel |
| First start on a machine | Can take over a minute. A request that stops waiting first (the panel waits 45 seconds, the `browser` tool 60) is told the browser is still starting, and the start goes on for the next request. |
| Not listening within 3 minutes | The browser is stopped, and the request says so. On macOS the message names a file in the temporary folder with one second of what the browser was doing (`localcode-browser-stall-*.txt`), taken before it was stopped. |
| A browser a crashed run left on the profile | Closed by the next start |
| A browser whose pages could not be put under the deny rules | Stopped, and the request says so |
| A browser that stops reading localcode's commands | A command fails after 10 seconds, or sooner when its request waits less, and the connection to the browser closes |
| Quits | When the setting is turned off, when the window closes, or when localcode exits. The files that mark the profile in use (`DevToolsActivePort`, and `localcode-owner` when this localcode wrote it) are removed. |
| After a restart | With `browser_restore` on, each conversation's tabs open again: see [Restoring after a restart](#restoring-after-a-restart) |

**Limits**

* Every page renders at 100% zoom. A click is sent as a point in the picture, so a zoomed page would not be where its picture shows it.
* A link to `about:blank` opened in a tab or a window of its own is not added to the conversation's tabs.
* Once a conversation has had a page in a popup window, the browser keeps one blank window of its own for what such a page opens. It is made again after each tab or window that is opened.
* Downloads and file pickers are not handled.
* Some sites refuse a browser with no window.

### SSH

The model opens SSH connections and works in them, in terminals shown in the SSH panel of the desktop window and the Web UI. You type in the same terminals. A terminal stays connected for as long as its conversation exists in the running localcode, between turns and while the panel is hidden, so a shell keeps its directory, its variables and the programs running in it.

| To | Do |
|---|---|
| Turn it on | The **SSH** switch on the settings window's **Tools** tab, `/ssh on`, or `"ssh": true`. Turning it off closes every connection. |
| Open a connection yourself | `+` in the panel's tab strip, then `user@host:port` or a `Host` from `~/.ssh/config`, then **Connect** or **Enter** |
| Answer a host key, password, passphrase or one-time code | The box localcode draws above the terminal in the panel |
| Type in a terminal | Click it |
| Keep the model out of a terminal | **Hold**. **Let go** gives it back. |
| Open an ended terminal again | **Reconnect**, in the ended terminal's tab |
| Close a terminal | Its tab's `×`, or **Close** beside it in the settings window's **SSH** row |
| See every open connection | The settings window's **SSH** row lists each as `target (tN) in <conversation>`, with **Close** |
| Keep connections across a restart | On by default. `"ssh_restore": false`, `/ssh restore off`, or the **Restore SSH after a restart** switch turns it off. |

| Setting | Default | Effect |
|---|---|---|
| `ssh` | off | Offers the `ssh` tool and shows the SSH panel |
| `ssh_restore` | on | Opens each conversation's connections again after a restart: see [Restoring after a restart](#restoring-after-a-restart) |

| Limit | Value |
|---|---|
| Open connections | 8 per conversation, 32 in all |
| Ended terminals kept in the panel | 8 per conversation, the oldest removed first. Each keeps its last screen until it is closed. |
| Connect timeout | 15 seconds, or `ConnectTimeout` from `~/.ssh/config`, for the handshake and again for the start of the terminal and its shell |
| Keepalive | The connection ends after 3 missed keepalives, 30 seconds apart, or `ServerAliveCountMax` and `ServerAliveInterval` |
| A question in the panel | Waits 5 minutes |
| Scrollback | 5,000 lines |
| Terminal size | 40 to 300 columns, 10 to 120 rows. 100 by 30 until a panel says. |
| Idle timeout | None |

#### Where it works and how long a connection lasts

* The panel is in the desktop window and in the Web UI.
* The model is offered the `ssh` tool while the setting is on, in any turn but a scheduled run and a task a scheduled run started (nobody would answer a host key or a password).
* The panel need not be on screen. A turn started from the TUI has the tool; its questions are answered in the panel of a desktop window or Web UI.

#### Tasks and the SSH panel

A task (a sub-agent, a background task, an orchestration stage) opens SSH terminals of its own in the panel of the conversation that started it. It never types in the conversation's terminals, and the conversation's model never types in a task's.

| Item | Behavior |
|---|---|
| Where a task's terminal is | In the SSH panel of the conversation at the top of the task's chain of parents. The tab reads `(task)`; its tooltip and status line name the task. |
| What the task sees | Only the terminals it opened. `list` shows those, and naming another terminal is refused as not found. Its default terminal is the one it used last. |
| What the conversation's model sees | Every terminal in the panel. `list` marks a task's as `opened by task <id>`. `read` and `wait` work in it; `run`, `type`, `key` and `close` are refused. Its default terminal is never a task's. |
| Which turns | The turns the task manager runs in the task's session. A turn started there another way (a message sent to the session through the API after the task ended) is not offered `ssh`. |
| Questions | Host keys and passwords are answered in the panel, as for any terminal. Permission questions appear in the conversation, marked `[background task <id>]`. |
| When the task ends | Done, failed or stopped: its connections end and the tabs stay, ended, with their last screen. Reconnecting one from the panel makes it the conversation's terminal, and not the model's default. |
| Limits | A task's terminals count toward the conversation's 8 open connections. |
| A restart | A task's terminals are not reconnected: no task outlives a restart. |
| Scheduled runs | A scheduled run, and any task it starts, is not offered `ssh`. |
| PowerShell and remote desktop | Unchanged: a sub-agent is not offered `powershell` or `rdp`. |

A connection ends when:

* you close it, or the model closes one it opened;
* the remote shell exits;
* the server misses the keepalives above;
* the conversation is archived or deleted;
* the setting is turned off;
* localcode stops (closing the desktop window stops localcode);
* the remote sends output the terminal cannot draw. That ends that terminal, with the reason, and nothing else.

`/update` and the settings window's Install button, with connections open, name them and update only when asked again within two minutes: see [Checking for updates](#checking-for-updates). Work that must outlive localcode belongs in `tmux` or `screen` on the remote.

#### Connecting

| Item | Behavior |
|---|---|
| Target | `user@host:port`, `host`, or a `Host` alias. Port 22 and your local user name when not given. A host name is printable ASCII: write an international name in its `xn--` form. |
| `~/.ssh/config` | Read on every connect, then `ssh_config` in the system SSH directory (`/etc/ssh`, or `%ProgramData%\ssh` on Windows) |
| Keywords used | `Host`, `Match`, `Include`, `HostName`, `User`, `Port`, `IdentityFile`, `IdentitiesOnly`, `IdentityAgent`, `CertificateFile`, `ProxyJump`, `UserKnownHostsFile`, `GlobalKnownHostsFile`, `HostKeyAlias`, `ServerAliveInterval`, `ServerAliveCountMax`, `ConnectTimeout` |
| `Match` | Criteria `all`, `host`, `originalhost`, `user` and `localuser`. A `Match` with any other criterion never matches. `Match exec` is never run. |
| Authentication | In OpenSSH's order: the keys in your SSH agent (`SSH_AUTH_SOCK`, or the OpenSSH agent on Windows), your key files, keyboard-interactive, then a password |
| Encrypted key file | Asks for its passphrase only when the server accepts its public key |
| Locale | `LANG` and every `LC_*` of localcode's environment are sent, as OpenSSH sends them by default. A server that accepts them (`AcceptEnv`) runs the shell in your locale, which is what lets it read Korean typed into it. |
| Not supported | `ProxyCommand` (it runs a local command; use `ProxyJump`), agent forwarding, X11, port forwarding, keys held by a security key unless your SSH agent holds them |
| `network.egress` | With `"enforced": true`, the first host localcode dials must be on the allow list, or the connect fails with `network.egress does not allow <host>`. The hosts after a jump host are dialed by that host. See [Where localcode may connect](#where-localcode-may-connect). |

| Host key | What happens |
|---|---|
| On record and matching | Connects |
| Differs from the one on record | The connection ends, naming both fingerprints. Fix the file yourself. |
| No key on record | A question in the panel showing the fingerprint, with **Accept** and **Reject**. An accepted key is written to `~/.localcode/ssh/known_hosts`. A host name that file would read as a pattern or a list (`*`, `?`, `!`, `,`, or a leading `\|`) ends the connection with no question. |
| Files read | `ssh_known_hosts` and `ssh_known_hosts2` in the system SSH directory (or `GlobalKnownHostsFile`), `~/.ssh/known_hosts` and `~/.ssh/known_hosts2` (or `UserKnownHostsFile`), then `~/.localcode/ssh/known_hosts`. Hashed names, `@cert-authority` and `@revoked` lines are read. |
| Files written | `~/.localcode/ssh/known_hosts` only. `~/.ssh` is never written. |

**Questions only you answer.** A host key, a password, a passphrase and a server's own prompts (a one-time code) are asked in the panel, in a box localcode draws above the terminal, never in the conversation.

* No action of the `ssh` tool answers them.
* An answer goes from the panel to the connection and nowhere else: not into the conversation, an event, a log or a file.
* A question shows a hidden panel, switches it to the terminal that asks, and marks the conversation as asking in the session list.
* It waits 5 minutes. A server gives up sooner if its own login time runs out (OpenSSH's `LoginGraceTime` is 2 minutes); connect again.

#### What asks first

The `ssh` tool asks inside the tool, before each action, as `bash` does. It asks under three rule keys. `ssh_connect` and `ssh_input` are rule-only keys: they name no tool of their own.

| Action | Rule key | Default | Matched against | "For this session" and "always" |
|---|---|---|---|---|
| `connect` | `ssh_connect` | Asks | The alias as written when it is not the host itself, the target as `user@host:port`, and each jump host: `prod-db deploy@10.0.0.5:22 via me@bastion:22`. Host names are lower case, as OpenSSH lowers them: write these rules in lower case. | Cover that subject exactly |
| `run` | `ssh` | Asks | The command, decided as a `bash` line is: each command of the line on its own | Generalise to the program (`systemctl *`). The question names the host; a grant covers every host. |
| `type`, `key` | `ssh_input` | Asks every time | `type <text>` or `key <keys>` | Not offered. A rule still answers it. |
| `read`, `wait`, `list`, `close` | none | Never asks | | |

* The connection is made only to the route approved. When `~/.ssh/config` changes between the question and the dial, it is refused.
* An allow decided by splitting the line holds only when the terminal's shell is bash or zsh with localcode's integration (see [How `run` works](#how-run-works)). Otherwise it asks, and "for this session" covers another line only when it is made of letters, digits, spaces and ``-_./\:=,+~"'*?@``.
* Each line `type` sends with Enter (in a nested shell or a program) is also checked against the deny rules for `ssh`.
* A deny rule for `ssh_connect` also keeps the model off a terminal you opened to that host: every action on it is refused.
* A deny rule for `ssh` matching `*` refuses every call of the tool.
* `skip_permissions` and `/permission-skip-tools` turn these questions into allows, as they do for `bash`. A remote host is not a path, so the workspace boundary does not apply. A deny still denies.

```json
"permission": {
  "ssh_connect": [{ "match": "*prod*", "decision": "deny" }],
  "ssh": [{ "match": "git *", "decision": "allow" }, { "match": "rm *", "decision": "deny" }]
}
```

#### The panel

| Control | What it does |
|---|---|
| Tab strip | One tab per terminal, labelled with what was asked for (an alias, or `user@host:port`). The tooltip gives the id, the target and the state. |
| `+` | Opens the connect form: `user@host:port, or a Host from ~/.ssh/config` |
| `×` | Closes a live connection. On an ended terminal, removes it. |
| Status line | Where the terminal is connected, the shell, and what is going on: see below |
| **Hold** / **Let go** | Keeps the model out of this terminal, its screen included, until you let go: see [Taking over and Hold](#taking-over-and-hold) |
| **Reconnect** | Shown on an ended terminal. Opens a new connection in its tab. |
| **Paste** | Pastes the clipboard into the terminal |
| "Copied" | Shown beside the status for 1.5 seconds after a copy |

| Tab dot | State |
|---|---|
| Green disc | Connected |
| Grey ring | Connecting |
| Amber ring | Asking you something (a host key, a password) |
| Amber square | Held |
| Flat grey line | Ended |

| Status line | Meaning |
|---|---|
| `<host>: waiting for you` | A question is open in the box above the terminal |
| `connecting to <host>` | Connecting |
| `<host> · <shell>` | Connected: where, and the shell |
| `· a command is running` | Added while a command runs |
| `· held: the model can neither see nor type here` | Added while you hold it |
| `· some input was dropped: the shell was not reading` | Added when more than 1 MiB of input waited for a shell that was not reading |
| `· reconnected after a restart` | Added on a terminal a restart opened again. `; could not go back to <dir>` or `; not back in <dir>` follows when the directory did not come back. |
| `ended: <reason>` | Ended. `ended: closed` when there is no reason. |

| Do | In the terminal |
|---|---|
| Click | Puts the keyboard in the terminal |
| Drag, double click (a word), triple click (a line) | Selects text and copies it at once, as a terminal does |
| Middle click | Pastes |
| Right click | A menu: **Copy** (while text is selected), **Paste**, and **Translate** (while text is selected; into the language set under [Translate](#translate)). **Escape**, a click elsewhere, or the window losing focus closes it. |
| Typing, **Enter**, **Tab**, **Escape**, arrows, **Ctrl**+letter | Go to the shell. While the terminal has the keys, **Escape** does not stop the turn, **Tab** does not change the agent, and **Ctrl+F** does not open find. |
| Korean and other input methods | The composed text is sent when the input method finishes it |
| Copy keys | **Cmd+C** on macOS; **Ctrl+C**, **Ctrl+Shift+C** or **Ctrl+Insert** elsewhere; each with text selected. Without a selection, **Ctrl+C** is the interrupt. |
| Paste keys | **Cmd+V** on macOS; **Ctrl+Shift+V** or **Shift+Insert** elsewhere. **Ctrl+V** alone goes to the shell. |
| **Cmd** shortcuts, **Ctrl+plus**, **Ctrl+minus** | The window's |

<details>
<summary>Details: what is copied, the clipboard, the terminal's size</summary>

* Copied text leaves out each row's trailing blanks and the empty rows at the end.
* A paste is sent as a bracketed paste when the shell asked for one.
* The copy and paste keys are read by their place on the keyboard as well as by what they type, where the key types no Latin letter (a Korean input source, for example).
* Copy and paste use the system clipboard. In the desktop window the window reads and writes it itself, for its own pages only: a page of any other site the window came to show cannot. In a browser it is the browser's clipboard, and the browser may ask once before the page reads it (the **Paste** button, the menu, a middle click). The paste shortcut is the browser's own paste and asks nothing.
* The terminal takes the size of the smallest panel showing it, so no window cuts off what another shows. A hidden panel does not count. Output already on the screen is not reflowed when the size changes.
* What remote output can do is limited to the screen. A remote program's title is shown as text. It cannot write to your clipboard (OSC 52 is ignored) or have its title typed back into the shell.
* Text on the screen is data to the model, as `bash` output is: a file that tells the model to do something is still only a file.

</details>

#### Taking over and Hold

The terminal is shared: what you type goes to the shell at once. The model's `run`, `type` and `key` wait for you as follows.

| Situation | The model's `run`, `type` and `key` |
|---|---|
| You typed in this terminal in the last 10 seconds | Refused, in every shell |
| bash or zsh, and a command line you typed is unsent | Refused until your **Enter**, the prompt your **Ctrl+C** brings, or the line is back as the prompt left it |
| Any other shell | Only the 10 seconds apply |
| You hold the terminal | Refused. `read` and `wait` are refused too, and a `run` already waiting ends refused, with nothing of what came after. |

| Item | Behavior |
|---|---|
| **Hold** | Beside the status line. Keeps the model out of the terminal until you press **Let go**. |
| **Let go** | Gives the model the screen and the scrollback again, what you did included. To keep it from the model, run `clear` before letting go. `clear` clears the scrollback too, and so does any program that sends the same sequence. |
| `close` | The model cannot close a terminal you opened, or one you hold |
| A `run` result | Says when you typed during the command |

<details>
<summary>Details: what counts as your unsent command line (bash and zsh)</summary>

**At the prompt**

* The line is yours from your first key until your **Enter** (**Ctrl+M** and **Ctrl+J** count as Enter, without **Alt**), until the prompt your **Ctrl+C** brings, or until the line is as the prompt left it again. The last is read wherever the prompt is drawn, so **Ctrl+L** is fine.
* Where the cursor is does not matter. After **Ctrl+A** the text is right of the cursor and still counts, and so does the line after a **Ctrl+U** at its start.
* What you type after a **Ctrl+C**, yours or the model's, counts as typed at the prompt it brings.
* A **Ctrl+C** that brings no prompt (a shell with `stty intr undef` reads it as a character) clears nothing, and counts as a key of yours on the line until your Enter.
* Keys that leave something on the screen the terminal cannot tell from typing (a long recalled line, a completion list) keep the model out until your Enter or Ctrl+C.

Three things make the line count as typed on until your Enter, or until the prompt your Ctrl+C brings, whatever the screen shows after them:

* A line break in the line: a bracketed paste with a line end, or **Alt+Enter**, which zsh takes as one.
* **Ctrl+O**. It sends the line and recalls the next one from history. zsh recalls it after a Ctrl+C to the command too, bash 3.2 does not; the line counts either way.
* A terminal made smaller while your text is on the line, when the new size cuts text off or leaves the cursor outside it.

On a new size:

* A new size does not make a line that reads as empty count as typed on.
* A line you typed on and erased reads as empty again once the shell has drawn its prompt again as it was.
* A prompt drawn differently at the new width (a right prompt in zsh, a prompt wider than the terminal) does not read as empty again: the line counts as typed on until your Enter or Ctrl+C.

**Pastes**

* A paste with a line end in it sends the line in a shell that reads a paste as typing (bash 3.2). At a prompt, what follows the line end counts as typed on the next line.
* In a shell with bracketed paste the whole paste stays on the line.

**Typed while a command runs**

* What you type and do not send waits in the terminal if the command does not read it, and the shell draws it right after its next prompt.
* If it is text alone, the terminal reads that line when the prompt is drawn. What of the text is there counts as typed until you erase it, send it or press Ctrl+C. Text the command read (`q` to a pager) is not there, so the line is empty.
* The line reads as empty only where the row ends as the last prompt did (its last two characters). Output drawn since the command ended (a background job's, before the prompt or after it), or a prompt whose end changed, keeps the line yours until your Enter or Ctrl+C, even once you erase the text.
* ASCII spaces alone change nothing a command runs and do not count. A no-break or an ideographic space counts as text.
* **Backspace** on an ASCII character counts as editing the text, unless you pasted where the shell has bracketed paste on.
* **Ctrl+U** in a remote shell counts as clearing the line, after a paste too.
* **Enter** (or **Ctrl+M**, **Ctrl+J**, without Alt) while the command runs leaves nothing waiting.
* **Ctrl+C** while it runs (in a remote shell **Ctrl+\\** and **Ctrl+Z** too) drops what waits: what you type after it starts on an empty line, so **Ctrl+D** then leaves a REPL. With `stty intr undef` the key drops nothing, and what you typed before it is not followed.
* A line that is already yours stays yours past that key, until your Enter or Ctrl+C at a prompt. The terminal cannot tell text after a line you sent while the command ran (which the key dropped) from text after a line the command read (which is on the shell's line).
* Keys other than text, typed while a full-screen program has the screen, are that program's. Text typed there is read as any other.

Anything else typed while a command runs keeps the line yours until your Enter or Ctrl+C, whether the command read it or not:

* A key that is not text: an arrow, **Escape**, the **Tab** key, **Ctrl+D** after text. **Ctrl+D** at the start of a line, which ends a command's input, is not one of them.
* A character no shell draws as typed (a zero-width space, a combining accent: zsh draws `<200b>`), or one that the terminal draws in the cell before it (an emoji's skin tone).
* A Tab or a kept line end in what you paste.
* A bracketed paste where the shell at its prompt has bracketed paste off.
* Text after a line you sent while the command ran.
* A line whose prompt is slow to come, or leaves the cursor at the left edge or in the last column.

</details>

#### How `run` works

`run` types one line and Enter, and waits for the command to end. In bash and zsh, localcode types one integration line into the shell, once, after the first prompt, so the shell reports each command's end and exit status.

| Case | What `run` does |
|---|---|
| bash or zsh | Returns when the command ends, with its output and exit status. In zsh, output that does not end its line is returned without the `%` zsh shows after it (`PROMPT_SP`), but for the cases listed under the integration line below. |
| Another shell (fish, csh, a Windows server's shell) | Returns when output has been quiet for 2 seconds, with no exit status |
| A nested shell (`sudo -i`, `su`, `ssh`, `docker exec`) | The nested shell prints no marks, so from outside the command that started it has not ended. After 3 quiet seconds at a line that ends like a prompt, `run` returns and says so: the command may still be running (a progress line), or a nested shell is waiting. The next `run` is refused until the end is reported. In a nested shell the model works with `type` (with `enter`), `read` and `wait`. The marks come back when the nested shell exits. |
| A full-screen program (an editor, `top`) | Returns at once and says so. The model works it with `read`, `key` and `wait`. |
| The alternate screen left on with no command running (a full-screen program was killed) | `run` is refused until the screen is back: the terminal does not follow a command line there. `type` and `key` still reach it. |
| A command that stops at a question | Output stopped at a line that looks like a password prompt, or for 3 seconds at a line ending in `?`, `]`, `:` or `)`. `run` returns and says the command may be waiting for input. A password is for you, in the panel. |
| The timeout (120 seconds, at most 600) | Returns what came so far. The command goes on running. |
| The turn stopped | **Ctrl+C** goes to the command `run` started, unless you typed in the terminal since |

| What `run` accepts | Rule |
|---|---|
| One line | A line with a control character or a Tab is refused (the shell would complete rather than type) |
| `!` and `^` with integration | The integration line turns history expansion off (`set +H` in bash, `setopt nobanghist` in zsh). `!` and `^` are the characters typed, and the line the shell runs is the line that was approved. `!!` and `^old^new` do not work. |
| `!` and `^` without integration | A `!` outside single quotes, and a `^` starting the line, are refused |

<details>
<summary>Details: the integration line, where the prompt is, the model at the prompt, input while a command runs, known limits</summary>

**The integration line.** ` __lc_n=...; __lc_p(){ ... }; ...`, typed where you can see it.

* It has the shell print an invisible mark before each prompt carrying the exit status, and one as each command starts. Both carry a number only this terminal knows, so output that prints a mark is not taken for one.
* It starts with a space, which keeps it out of the history where `HISTCONTROL=ignorespace` or zsh's `HIST_IGNORE_SPACE` is set.
* It keeps `$?` for prompt commands after it.
* It has the shell report its working directory in a third mark, before the prompt, whenever the directory changed. That is the directory a restart goes back to.
* In zsh, it puts an invisible mark at the front of `PROMPT_EOL_MARK`, again as each command starts, so `run` leaves out what zsh prints after output that does not end its line (`PROMPT_SP`: the `%` and the spaces after it). `PROMPT_EOL_MARK` keeps the mark you set after it. Where you export `PROMPT_EOL_MARK`, the programs the shell starts see it with the mark. Without the mark, zsh's spaces write over the start of such output's last line (`printf abc` returns ` bc%`). That is the case for a command that sets `PROMPT_EOL_MARK` itself, for every command when a function of yours in `preexec_functions` (`add-zsh-hook preexec`) sets it, and for a read-only `PROMPT_EOL_MARK`, which is left as it is.
* It is typed only when the login shell is bash or zsh and the first screen ends in a prompt.

**Where the prompt is.** The mark comes before the prompt, and a shell can take a while between the two (a prompt command of yours, a status line from git on a big tree). The terminal takes the prompt as drawn when something has moved the cursor since the mark, the cursor is not at the start of an empty row, and output has then been quiet for 150 milliseconds. A new size for the terminal does not count as something drawn. `run` waits up to 3 seconds for the prompt before it types.

| Case | What the terminal does |
|---|---|
| A prompt that leaves the cursor where the mark did (`PS1=""`) | Takes it as drawn 2 seconds after the mark. A `run` right after a command waits that long. |
| A prompt that ends in a line break, so the line to type on is empty | Takes it as drawn when nothing more has been drawn for 2 seconds. A `run` right after a command waits that long. |
| A prompt exactly as wide as the screen | Takes it as drawn when nothing more has been drawn for 2 seconds: bash and zsh leave the cursor at the start of the next row, which is empty. A prompt one column wider or narrower is taken as any other. |
| A whole line printed between the mark and the prompt (a notice from a prompt command, a warning of the shell's own) | Waits for the prompt. Takes the line for the prompt only when nothing more is drawn for 2 seconds. |
| A prompt that draws nothing for more than 2 seconds | Takes it as drawn at 2 seconds, before it is. A `run` then is typed before the prompt. |
| A prompt drawn in parts with more than 150 milliseconds between them | Takes the first part for the prompt until the rest arrives |
| Output that does not end its line between the mark and the prompt (a background job) | Takes it for the prompt until the prompt arrives |
| You type before the prompt is drawn | Cannot tell your text from the prompt. The line counts as yours until your Enter, or until the prompt your Ctrl+C brings. |
| You type at a prompt that leaves nothing on its line (`PS1=""`, or one ending in a line break) | Does not judge the line by the screen: an empty row says nothing there. The line counts as yours until your Enter, or until the prompt your Ctrl+C brings. |

**At the prompt, commands go through `run`.** In a bash or zsh shell waiting at its prompt:

* `type` takes text without a line end.
* `key` takes only single characters and line-editing keys: arrows, Home, End, Backspace, Delete, `ctrl+a`, `ctrl+e`, `ctrl+b`, `ctrl+f`, `ctrl+k`, `ctrl+u`, `ctrl+w`, `ctrl+l`, `ctrl+c`.
* Nothing the model types there runs except through `run`, which the rules for commands see.
* Once the model has typed on the prompt's line, `run` is refused until the next prompt: the one a `ctrl+c` from the model brings when the shell takes it as an interrupt (it discards the whole line), or the one after a command.
* Your own **Ctrl+C** at the prompt drops the model's text as well: the key is the line's.
* A `run` that follows a Ctrl+C waits for the prompt it brings, up to 10 seconds from the key, unless something was typed after the key: that is refused at once. When none has come after the model's `ctrl+c`, the refusal says so: the remote may be slow, or the shell did not take the key.
* `ctrl+c` drops what was typed before it and nothing after it. Keys after `ctrl+c` in the same `key` call, and anything typed after it, are on the line of the prompt it brings and keep `run` refused, however late that prompt arrives.
* While a Ctrl+C is unanswered, for 10 seconds at most, no prompt is recorded as where the line starts, so two presses are waited on as two.
* What the screen shows is not taken as proof the line is empty. Text the model typed while a command ran, with nothing waiting for it, is on the next prompt's line and counts the same.
* A key is named (`ctrl+o`, `Escape`). A control character is never a key name.

**While a command runs.** A line end from `type` or `key` (Enter, `ctrl+j`, `ctrl+m`, `ctrl+o`) is sent only when something on the screen waits for input: a full-screen program, or a cursor line that ends like a prompt (a nested shell, a REPL) or a question (`?`, `]`, `:`, `)`, a password prompt). Otherwise it is refused: the terminal would keep the line, and the shell would run it as its next command once the running one ends.

**Known limits**, each with a test in `internal/sshterm`:

* Output drawn after what you typed while a command ran, ending as the prompt does (`$` after your text at a `$ ` prompt), is read as the prompt. A `run` is then typed onto your text and the shell runs both as one line. No lag is needed for this.
* With `stty intr undef`, what you typed before a Ctrl+C while a command ran is not followed, and a `run` can be typed onto it.
* A `run`, or a line of yours, sent before the prompt that answers a Ctrl+C has arrived takes that prompt for its own end. This needs a remote more than 10 seconds behind.
* Text of yours whose echo has not arrived is not seen. The 10 seconds after your last key cover it, except after a second Ctrl+C whose prompt is more than 10 seconds late.

</details>

#### The `ssh` tool

| Action | Input | What it does |
|---|---|---|
| `connect` | `host`, `user`, `port` | Opens a connection and its shell, and waits for the questions you answer in the panel. `host` may be a `~/.ssh/config` alias, and `user@host` and `host:port` are read too. Returns the terminal id (`t1`, `t2`, ...) and the first screen. |
| `run` | `command`, `terminal`, `timeout` | Types the line and Enter and waits for it to end: see [How `run` works](#how-run-works). `timeout` is 120 seconds unless given, at most 600. |
| `type` | `text`, `enter`, `terminal` | Types text into whatever runs in the terminal, then Enter when `enter` is true |
| `key` | `keys`, `terminal` | Presses keys, space-separated: `ctrl+c`, `Enter`, `Escape`, `Up`, `Tab`, `F1` |
| `read` | `terminal`, `scrollback` | The screen as text, with up to 500 earlier lines |
| `wait` | `terminal`, `seconds`, `for` | Waits for text on the screen, or for the running command to end: 10 seconds unless given, at most 300 |
| `list` | | The conversation's terminals and their state |
| `close` | `terminal` | Ends a connection the model opened |

`terminal` defaults to the one the model used or opened last. A terminal you open or reconnect in the panel does not change that. When that one is gone, it is the newest the model opened, and with none of those, the newest.

#### Limits

* The daemon has no authentication. A program running as you on this computer, a command the model runs through `bash` included, can call the SSH panel's routes as the window does. It could also run `ssh` itself with the same keys: the boundary is `bash`'s permission rules. The routes refuse requests from another website and from a name pointed at this computer.
* Connections do not survive localcode stopping, an update, the computer sleeping long enough for the server to drop it, or a network change. `ssh_restore` opens them again when localcode starts, as new shells in the same directories, and nothing that ran in them comes back. Use `tmux` or `screen` on the remote for work that must.
* A key held only by a security key (FIDO) works only through your SSH agent.
* The model's grants for remote commands are not per host. Deny the hosts the model must not reach with `ssh_connect`.
* `ssh_connect` sees the connections localcode makes. An `ssh` the model runs inside a terminal to reach another host is a command: deny it with an `ssh` rule (`{"match": "ssh *", "decision": "deny"}`).
* In a nested shell or a program, a command the model puts together key by key (`type` without Enter, then `key Enter`) is seen only by the `ssh_input` question, not by the deny rules for `ssh`. With `skip_permissions` on, nothing asks it.
* "Something waits for input" is read from the cursor's line. A running command whose output stops at a line ending like a prompt or a question takes a line from the model; if it does not read it, the shell runs it after the command ends.
* The SSH panel answers a daemon reached by an address or `localhost`. Reached by another name (`http://devbox.local:4096`), the panel says it cannot reach its terminals; use the address.
* The terminal is xterm-like. Mouse reporting is not supported.

#### Restoring after a restart

When localcode starts again, each conversation's SSH connections open again, each in the directory its shell was in. Its browser tabs open again when a desktop window shows its browser panel. PowerShell terminals and remote desktop connections are not restored.

| Setting | Default | Turn off with |
|---|---|---|
| `ssh_restore` | on | `"ssh_restore": false`, `/ssh restore off`, or the **Restore SSH after a restart** switch on the settings window's **Tools** tab |
| `browser_restore` | on | `"browser_restore": false`, `/browser restore off`, or the **Restore tabs after a restart** switch (desktop window only) |

`/ssh restore` and `/browser restore` with no argument flip the setting.

SSH:

| Item | Behavior |
|---|---|
| What comes back | Each connection that was open or connecting, under its terminal id (`t1`, `t2`), and which one the model used last. An ended terminal is not restored. |
| What does not | Each is a new connection and a new shell: a command that was running, the shell's variables, and a shell nested in it (`sudo -i`, `ssh`) are gone. `list` and `read` tell the model so, and the panel's status line says `reconnected after a restart`. |
| The directory | The one the shell last reported (see the integration line under [How `run` works](#how-run-works)): bash and zsh only. The restored terminal types `builtin cd -- '<dir>'` at the end of its integration line, so only when that line is typed: bash or zsh, the first screen ending in a prompt, and nobody typing first. |
| Directory names | A name that is not printable ASCII is typed as `$'\xHH...'`, one escape per byte. A name longer than 1024 bytes, or one holding a control character, is not reported, and the shell starts where it starts. |
| A directory that is gone | The shell stays where it starts, with `cd`'s error on the screen. `list` and `read` say whether the shell got back there. |
| A restored connection that fails (the network not up yet) | Goes back to the directory when you press **Reconnect** |
| Permissions | A connection the model opened is not asked about again. It is checked as when it was made: a deny rule for `ssh_connect`, or a `~/.ssh/config` that now sends it somewhere else, refuses it, and the terminal ends with the reason. |
| Questions | Host keys, passwords and passphrases are asked in the SSH panel as on any connect, and wait 5 minutes for you |

Browser:

| Item | Behavior |
|---|---|
| What comes back | Each tab's address, in their order, and which one was in front. Only `http` and `https` pages: a blank tab and a file page are not kept. |
| What does not | Each page loads again from the start. What was typed into a form, and where a page was scrolled, are not kept. Sign-ins are the browser profile's, as always. |
| When | When a desktop window shows the conversation's browser panel, not at startup: the browser is used only from a window, and starting it for every conversation that had a tab would load every page with nobody to look at them. Until then the tabs are kept as this localcode's, so a stop before then keeps them for the next start. |
| A browser still starting | The tabs wait for it as long as the panel is shown. A first start can take over a minute. |
| Rules | A page a deny rule for `browser` covers is not opened |

Both:

| Item | Behavior |
|---|---|
| Where it is written | One file per conversation (mode 0600) in `~/.localcode/restore/ssh` and `~/.localcode/restore/browser`, named for the localcode that wrote it |
| When it is written | While localcode runs, within a second of a change. Kept current rather than written at the end, so a stop that runs nothing (a crash, a quit from the Dock, a terminal tab closed under the TUI) still leaves it. A clean stop writes it once more. |
| What it holds | SSH: each terminal's target, id, opener, the subject a permission question approved, and the directory. Browser: each tab's address. Neither holds a password, a passphrase, a key or a cookie. |
| When it is read | When localcode begins serving |
| Dropped instead of restored | A conversation that was archived or deleted, and everything of a kind when that kind, or its restore setting, is off at that start |
| Two localcodes at once | Each writes its own files, which name the process that wrote them, so neither writes over the other's. A start takes only files no running localcode holds, and a file one start is taking is not taken by another. |
| `/update` | The old version keeps its connections and tabs while its turns finish, since a turn may be working in one, then hands them over: the new version opens them again. Until then the new version's panels do not show them. |
| Turning one off | Removes what this localcode has kept of that kind. Nothing of it is opened again at the next start. |

### PowerShell

On Windows the model opens PowerShell terminals on this computer and works in them, in the PowerShell panel of the desktop window and the Web UI. You type in the same terminals. It is the SSH panel's terminal with a local shell in place of a connection: everything under [SSH](#ssh) about the panel, the tab dots, the status line, the keys, copy and paste, the size, taking over, Hold and `run` holds here too, except what the table below lists.

| To | Do |
|---|---|
| Turn it on | The **PowerShell** switch on the settings window's **Tools** tab (shown on Windows only), `/powershell on`, or `"powershell": true`. Turning it off closes every PowerShell terminal. |
| Start a terminal yourself | `+` in the panel's tab strip. It starts one at once; there is no form. |
| Start an ended terminal again | **Start again**, in the ended terminal's tab |
| Use PowerShell 7 | `"powershell_path": "pwsh.exe"` |
| See every open terminal | The settings window's **PowerShell** row lists each with **Close** |

| Setting | Default | Effect |
|---|---|---|
| `powershell` | off | Offers the `powershell` tool and shows the PowerShell panel. On macOS and Linux the switch is not shown and the setting does nothing. |
| `powershell_path` | `powershell.exe` (Windows PowerShell 5.1) | The shell to start: `pwsh.exe` (PowerShell 7), or a full path to either |

What differs from SSH:

| Item | SSH | PowerShell |
|---|---|---|
| Platforms | Any | Windows only |
| `+` | Opens the connect form | Starts a PowerShell at once |
| The model opens one with | `connect` (asks `ssh_connect`) | `open` (asks nothing) |
| Status while starting | `connecting to <host>` | `starting PowerShell` |
| Ended tab's button | **Reconnect** | **Start again** |
| `×` tooltip on a live tab | "close this connection" | "end this PowerShell" |
| Questions in the panel | Host keys, passwords, passphrases, server prompts | None. A program's own question is on its screen. |
| The shell | The remote login shell | `powershell.exe` or `powershell_path`, in the conversation's working directory, with your profile and localcode's environment, under a Windows pseudo console (ConPTY), with no window of its own |
| How a command's end is known | An integration line typed into bash or zsh | A wrapper the shell is started with; nothing is typed |
| Rule keys | `ssh_connect`, `ssh`, `ssh_input` | `powershell`, `powershell_input` |
| An allow rule for a command | Runs it unasked in bash and zsh with integration | Never runs it unasked: the command still asks |
| **Ctrl+\\** and **Ctrl+Z** | Signals in a remote shell | Keys, not signals |
| Limits | 8 per conversation, 32 in all | 8 per conversation, 32 in all, counted apart from SSH connections |
| After a restart | Restored with `ssh_restore` | Not restored |
| `/update` and Install with terminals open | Named; updates when asked again within two minutes | The same |

A terminal ends when you close it, when the model closes one it opened, when the shell exits (`exit`), when the conversation is archived or deleted, when the setting is turned off, or when localcode stops. An ended terminal stays in the panel with its last screen until it is closed.

The model is offered the `powershell` tool while the setting is on, in any turn but a scheduled run and a delegated sub-agent's (its terminals would be in a session no panel shows).

#### How `run` reads PowerShell output

localcode starts the shell with a script (`-EncodedCommand`) that wraps your `prompt` function and PSReadLine's line reader, after your profile has run. The wrapper prints an invisible mark before each prompt, carrying the exit status and the prompt's text, and one as each command starts. Both carry a number only this terminal knows. Your prompt is drawn as before.

| Case | What `run` returns |
|---|---|
| A command that ends | Its output and its exit status: see the table below |
| A shell that drew no mark within 20 seconds of starting (a profile that replaces `prompt` later, a program in `powershell_path` that is not PowerShell) | Returns when output has been quiet for 2 seconds, with no exit status, as for a shell other than bash or zsh over SSH |
| The timeout (120 seconds, at most 600) | What came so far. The command goes on running. **Ctrl+C** from `key` or the panel stops it. |

| Exit status reported | When |
|---|---|
| The program's own exit code | It set one (`$LASTEXITCODE` changed) |
| 1 | A cmdlet or script failed (`$?` false, a new entry in `$Error`) |
| The program's exit code again | A program that exits as the one before it did |
| 0 | Otherwise |
| A line of several commands | Reported by its last. When that is a program exiting as the one before it did and an earlier command in the line failed, the status is 1. |
| `-ErrorAction Ignore` | A cmdlet failing with it adds nothing to `$Error`, and after a program that failed is reported with that program's code |

<details>
<summary>Details: how output is read off the screen, and long prompts</summary>

* The output is the rows after the command line, up to the prompt. Windows Server 2022 (measured) sends the marks ahead of the text they follow, so the screen is the only reliable record. A run ends only when every row of the prompt the mark named is drawn below the command line.
* A row filled to the last column is joined with the next, so a long line wrapped by the terminal comes back as one line. Colours are dropped.
* Output longer than the 5,000 lines of scrollback starts with a line saying how many earlier lines were lost.
* A command that clears the screen (`Clear-Host`, `cls`) returns what it printed after the clear. The clear is found in what the console sends (the pseudo console sends `ESC[3J`, measured). A clear of a full-screen program's alternate screen does not count.

| Prompt | What the terminal does |
|---|---|
| Up to about 2,250 bytes of UTF-8 (3,000 characters of base64) | Carried in the mark, and looked for on the screen. Colours are ignored. |
| Longer | Not carried. Only the cursor's row is taken for the prompt: its earlier rows come back at the end of the output. |
| Written in part with `Write-Host` by your `prompt` function | The mark carries only what the function returns, so the prompt on the screen is not the one the mark named. Each `run` ends 2 seconds after the command does, and what the function writes comes back at the end of the output. A prompt module that returns its prompt as text (oh-my-posh, Starship, posh-git 1.x) has neither problem. |

</details>

#### What asks first

The `powershell` tool asks inside the tool, before each action. `powershell_input` is a rule-only key: it names no tool of its own.

| Action | Rule key | Default | Matched against | "For this session" and "always" |
|---|---|---|---|---|
| `open` | none | Never asks | | |
| `run` | `powershell` | Asks. An allow rule does not run a command unasked: PowerShell does not split a line as bash does (as [under a shell that is not POSIX](#naming-the-shell)). | The command, in any case (`new-item` is `New-Item`), decided as a `bash` line is. A deny rule is also looked for everywhere PowerShell starts a command: see below. | "For this session" runs the answered line again unasked. It covers another line only when that line is made of letters, digits, spaces and ``-_./\:=,+~"'*?@`` and its program was granted. A dot-sourced script (`. .\helper.ps1`) is granted as written. |
| `type`, `key` | `powershell_input` | Asks every time, as `ssh_input` does | `type <text>` or `key <keys>` | Not offered. A rule still answers it. |
| `read`, `wait`, `list`, `close` | none | Never asks | | |

* Each line `type` sends with Enter is also checked against the deny rules for `powershell`.
* A deny rule for `powershell` with the match `*` keeps the model out of every PowerShell terminal.
* `skip_permissions` and `/permission-skip-tools` turn these questions into allows, as they do for `ssh`, with one exception. While any deny rule applies to `powershell` (its own, the agent's, or one for every tool), a `run` line that is more than one plain command is still asked about, every time, with no answer for the session.
* A deny still denies.

```json
"permission": {
  "powershell": [{ "match": "Remove-Item *", "decision": "deny" }, { "match": "Format-Volume *", "decision": "deny" }]
}
```

<details>
<summary>Details: how a deny rule reads a PowerShell line, and what a plain command is</summary>

A deny rule that names a command (not `*` alone) also denies the line when it matches a command anywhere in it as PowerShell reads it:

* The line is cut at every `;`, `|`, `&`, `(`, `)`, `{`, `}` and line end not escaped with a backtick, inside quotes too.
* Each piece is taken without an assignment (`$x =`), a leading keyword (`return`, `throw`, `-not`), a cast (`[void]`), a `.` or a redirection.
* Each piece is taken as written, without its quote marks, without backticks, with its escapes (`` `n ``) read, and with its program named without a module or directory.
* The text given to `Invoke-Expression` (also piped to it), `powershell` or `pwsh` (`-Command`, `-EncodedCommand`, with `-` or `/`, a space or a `:`) and `cmd /c` is read the same way.

A plain command, for the `skip_permissions` exception above:

* One program by name, not a path or a script.
* Not one that runs or defines other commands (`iex`, `powershell`, `cmd`, `Start-Process`, `Set-Alias`, `Import-Module` and their kind).
* Only letters, digits, spaces and ``-_./\:=,+~"'*?@``, no `function:` or `alias:` path, and no splatted variable (`@args`).

Why the exception: PowerShell is a language, and a command can be reached through a variable, an alias, an escape or a string handed to another interpreter. A reading of the line cannot promise to find every one; a person reading it can.

What it does not cover: the exception holds the line the model sends, not what a plain command can arrange for a later one. A plain command can still write a script and put it on `PATH`, mount the Alias or Function provider as a drive of another name, add to the profile the next terminal loads, or start a program that starts another (WMI's `Invoke-WmiMethod`, `conhost`, a hook in git's configuration). With `skip_permissions` on, the deny rules check what the model writes; they are not a sandbox.

</details>

#### Limits

* The daemon has no authentication. A program running as you on this computer can call the PowerShell panel's routes as the window does. It could also start PowerShell itself: the boundary is the same as for `bash`. The routes refuse requests from another website and from a name pointed at this computer.
* The shell has your rights on this computer. A command the model runs there is not limited to the workspace: the workspace boundary applies to the file tools, not to commands. Deny what the model must not run.
* Terminals do not survive localcode stopping or an update.
* A line exactly as wide as the terminal is joined with the line after it in `run` output.
* The console redraws its screen when the terminal is resized. On Windows Server 2022 (measured, not on 2025) a line that was exactly as wide as the old size is redrawn joined with the line after it, the prompt included. What `run` returned before the resize is not changed.
* **Ctrl+C** reaches the command in the terminal and drops what was typed ahead of it. **Ctrl+\\** and **Ctrl+Z** are keys there, not signals (measured), and text typed ahead stays for the next prompt. A program that ignores Ctrl+C keeps running; close the terminal to end it.
* Cutting a line inside quotes too means a deny rule can match a quoted argument that would not have run (`git commit -m "a; Remove-Item b"` under a rule `Remove-Item *`). The line is denied. That is the direction a deny rule is for.
* A command passed to another program some other way (`Start-Process` with `-ArgumentList`, a script file, a variable) is not seen by the deny rules. Deny the program.
* PowerShell's built-in aliases are read as the commands they name: `ni` is `New-Item`, `rm` and `del` are `Remove-Item`, `mkdir` is `New-Item -ItemType Directory`. An alias or a function defined later is not, and a script on `PATH` is not. A line that defines one is asked about under `skip_permissions` while a deny rule is set, but a plain line that calls one later is not.
* In a nested shell or a program, a command the model puts together key by key (`type` without Enter, then `key Enter`) is seen only by the `powershell_input` question, not by the deny rules for `powershell`, as for SSH. With `skip_permissions` on, nothing asks it.
* A program started in a window of its own (`Start-Process`) outlives the terminal.

### Remote desktop

On Windows, in the desktop window, the model works in other Windows computers through Windows' own Remote Desktop client, in the remote desktop panel. You work in the same desktops with your own mouse and keyboard.

**Your mouse and keyboard work in the desktop, as in `mstsc.exe`.** A click in the desktop reaches the remote computer and puts the keyboard there; keys you type after it go to the remote computer. While you work, the model waits: its actions are refused for 10 seconds after your last key, click or mouse movement in that desktop. **Hold** keeps the model's input and screenshots out of that desktop until you press **Let go**. This needs v0.188.1 or later: earlier builds drew the panel black once signed in.

| To | Do |
|---|---|
| Turn it on | The **Remote desktop** switch on the settings window's **Tools** tab, `/rdp on`, or `"rdp": true`. Turning it off closes every connection. |
| Connect yourself | `+` in the panel's tab strip, then the computer (`computer`, `computer:port` or `[IPv6]:port`) and, optionally, the user, then **Connect**. With no user, Windows asks for one. |
| Sign in | Windows asks for the password in its own Windows Security dialog, which can remember it in Windows Credential Manager. A server certificate Windows cannot verify is a Windows warning you answer. |
| Work in the desktop | Click in it. The keyboard goes there. |
| Keep the model out | **Hold** on the connection shown. **Let go** gives it back. |
| Connect an ended connection again | **Reconnect**: connects to the same computer and user again, in its place |
| Close a connection | Its tab's `×` |

| Setting | Default | Effect |
|---|---|---|
| `rdp` | off | Offers the `rdp` tool and shows the remote desktop panel, in the desktop window on Windows. Anywhere else the switch, the panel and its header button are not shown, and the setting does nothing. |
| `snapshot_max_age_days` | 30 | Days a screenshot is kept: see [Snapshots](#snapshots) |

| Limit | Value |
|---|---|
| Open connections | 8 per conversation, 32 in all |
| Connections kept in the panel | 8 per conversation, open and ended together. Past that the oldest ended ones go. Each ended one shows why it ended until it is closed. |
| Default port | 3389 |
| Sign-in wait (the model's `connect`) | 3 minutes |
| Wait for a connection to come on screen | 5 seconds |
| Quiet after your own input | 10 seconds |
| Smallest view that shows a desktop | 120 pixels a side |
| Remote desktop size | The view's size at the window's display scale, from 200 to 8,192 pixels a side |
| `type` | 4,000 characters per action |
| `scroll` | 1 to 20 notches, 3 unless given |
| `wait` | Up to 10 seconds, 1 unless given |

#### Where it works and how long a connection lasts

* The desktop window on Windows only.
* The model is offered the `rdp` tool while the setting is on and a desktop window shows the conversation, in any turn but a scheduled run and a delegated sub-agent's.
* A turn that started with the `rdp` tool keeps working in the conversation's open connections when the window switches to another conversation, while a desktop window with the remote desktop panel is on screen. Windows draws nothing for a hidden connection, so the window draws each one the model works in out of sight, in a window of its own off every screen. Switching does not close the connections. Showing the conversation again puts the connection back in the panel.
* That window shows a strip above the transcript: the conversation and the connection, with **Hold** (every connection of that conversation) and **Show**.
* Out of sight, a new connection (`connect`) waits for a window to show the conversation again, for up to 30 minutes, since Windows asks you for its password. The strip names the conversation that waits, with **Show**. Stopping the turn ends the wait.
* A desktop window of a localcode before 0.204.0, still open after an update, cannot draw a connection out of sight. Every call there waits the same way until the app is restarted.
* While the desktop window is minimized, a screenshot of a connection drawn out of sight is refused: Windows keeps an old picture then.
* With no such window on screen, every `rdp` call is refused within 4 seconds of the switch. The refusal says the connections stay open, and the model asks you to show the conversation again.
* The client is Windows' Remote Desktop control (`mstscax.dll`, the client `mstsc.exe` uses), hosted in the desktop window. localcode does not implement the protocol.
* localcode never sees the password. The model answers neither Windows dialog.
* Shared with the remote desktop: the clipboard, as `mstsc.exe` shares it. Not drives, printers or other devices. A connection whose control refuses those settings, the port or the certificate warning is not made.
* Windows' own automatic reconnection of a dropped session is on.

A connection belongs to the desktop window. It ends when:

* you close its tab, or the model closes one;
* the remote side ends the session;
* the conversation is archived or deleted;
* the setting is turned off;
* the window closes.

`/update` keeps it: the window stays, and the newer localcode behind the window reaches the same connections. A connection does not come back when the window is opened again.

#### The panel

| Control | What it does |
|---|---|
| Tab strip | One tab per connection, labelled with the computer. The tooltip gives the id and the status. |
| `+` | Opens the connect form: computer (`computer, or computer:port`) and user (`user (Windows asks if empty)`) |
| `×` | Ends a connection. On an ended one, removes it. |
| **Hold** / **Let go** | Keeps the model out of the connection shown, screenshots included, until you let go |
| **Reconnect** | Shown on an ended connection |

| Tab dot | State |
|---|---|
| Green disc | Connected |
| Grey ring | Connecting |
| Flat grey line | Ended |

| Status line | Meaning |
|---|---|
| `connecting to <computer>; Windows asks for the password` | Signing in |
| `<computer>: Windows is asking you something` | A Windows dialog for this connection is open |
| `<computer> · <user>` | Connected. The port is added when it is not 3389. |
| `· held: the model can neither see nor act here` | Added while you hold it |
| `ended: <reason>` | Ended, in Windows' words. `ended: closed` when there is none. |

**Nothing of the page is drawn over a desktop.** The desktop is Windows' own window laid over the panel's view. While something of localcode would be over the panel, the desktop is taken away and a note says why. It comes back when the page is clear.

| Note in the desktop's place | When |
|---|---|
| "Hidden while something of localcode is over this panel." | A dialog, a menu, the settings window |
| "Hidden while the panels are resized." | While you drag a panel edge |
| "The panel is too small to show the desktop. Widen it." | The view is less than 120 pixels a side |
| (no note) | The panel is hidden |

Hiding a connection gives the keyboard back to the desktop window, so the next key is not typed into a desktop nobody sees.

#### When the model may act

Only in a connection on screen in the panel: that is the one you can see, and the only one Windows draws a picture of. The model's action shows the panel if it is hidden and switches it to that connection.

```mermaid
flowchart TD
  A[click, drag, move, scroll, type, key] --> B{"Setting on, window shows the conversation, no rdp_connect deny?"}
  B -- no --> X[Refused]
  B -- yes --> C{rdp_input allowed?}
  C -- no --> X
  C -- yes --> D[Panel brought to the connection]
  D --> E{"On screen within 5 s, signed in, no Windows dialog, not held, no input of yours for 10 s?"}
  E -- no --> X
  E -- "yes, type or key" --> G[Sent to the Windows client]
  E -- "yes, a point action" --> F{Screenshot taken at the current view size?}
  F -- no --> X
  F -- yes --> G
```

| Refused | Why |
|---|---|
| Not on screen after 5 seconds | A localcode dialog over the panel, or the window minimized. The refusal says why. |
| Signing in | Windows may be asking you for the password |
| A Windows dialog for it is open | Windows is asking you something |
| Held | You hold it |
| Within 10 seconds of your own key, click or mouse movement | Counted while the desktop window is in front and the keyboard focus is in that desktop |
| A point before the model's first screenshot of the connection | Coordinates are in the view's pixels, as the screenshot shows them |
| A point after the view changed size since the last screenshot | Until the model takes another |

The question is asked before the panel is brought to the connection, so you answer with your own view in front of you. Whether the setting is on, whether the window shows the conversation and the deny rules are checked again after the answer.

#### The `rdp` tool

| Action | Input | What it does |
|---|---|---|
| `connect` | `host`, optional `port` and `user` | Opens a connection, shows it in the panel, and waits up to 3 minutes for the sign-in, which you complete in Windows' dialogs. `host` can carry the port (`host:port`). `user` is `DOMAIN\user` or `user@domain`. |
| `list` | | The conversation's connections: id, computer, user, state, whether it is on screen, whether you hold it, and who opened it |
| `screenshot` | | A PNG of the connection as the panel shows it, saved with the browser's snapshots (see [Snapshots](#snapshots)) and shown under the call. A model that is sent images gets the image, within the browser's size limits. |
| `click` | `x`, `y`, optional `button` (`left`, `right`, `middle`) and `double` | Clicks the point. A double click is two clicks sent together. |
| `drag` | `x`, `y`, `to_x`, `to_y`, optional `button` | Presses at one point, moves to the other in ten steps, and releases |
| `move` | `x`, `y` | Moves the pointer without clicking |
| `scroll` | `x`, `y`, optional `direction` and `amount` | Turns the wheel over the point, up, down, left or right, 1 to 20 notches (3 unless given) |
| `type` | `text` | Up to 4,000 characters where the focus is. A line break is Enter and a tab is Tab. Every other character arrives as itself, whatever keyboard layout either computer has. |
| `key` | `keys` | A key or combination: `Enter`, `Escape`, `ctrl+a`, `alt+F4`, `win+r`, `shift+Tab`. A key is sent by its place on a US keyboard, and the remote session reads it in its own layout. |
| `wait` | `seconds` | Waits up to 10 seconds (1 unless given) |
| `close` | | Ends the connection. Not one you hold, and not one you opened. |

Every action but `connect`, `list` and `wait` takes `connection`, an id from `list`. Without it, the action works in the connection the panel shows, or else the newest one still open. Coordinates are pixels of the view, as the screenshot shows them, from the top left.

#### What asks first

The `rdp` tool asks inside the tool, before each action. `rdp_connect` and `rdp_input` are rule-only keys: they name no tool of their own.

| Action | Rule key | Default | Matched against | "For this session" |
|---|---|---|---|---|
| `connect` | `rdp_connect` | Asks | `user@computer:port`, or `computer:port` with no user named. The port is always written. | Covers that subject |
| `click`, `drag`, `move`, `scroll`, `type`, `key` | `rdp_input` | Asks | `computer:port` | Covers every action in that desktop for the rest of the conversation |
| `screenshot`, `list`, `wait`, `close` | none | Never asks | | |

* A deny rule for `rdp_connect` also keeps the model out of a connection you opened to a computer it matches. It is checked against `user@computer:port` and against `computer:port`.
* A deny rule for `rdp` with the match `*` keeps the model out of every remote desktop.
* `skip_permissions` and `/permission-skip-tools` turn these questions into allows, as for the other tools. A deny still denies.

```json
"permission": {
  "rdp_connect": [{ "match": "*prod*", "decision": "deny" }],
  "rdp_input": [{ "match": "build-01:3389", "decision": "allow" }]
}
```

#### Limits

* The daemon has no authentication. A program running as you on this computer can call the remote desktop panel's routes as the window does. The window's own connections are reached through a loopback port with a random token, which only the localcode the window starts is given.
* The model cannot `close` a connection you hold or one you opened, as with `ssh` and `powershell` terminals.
* The model's input is posted to Windows' client and does not move your mouse pointer or take the keyboard focus.
* Windows key combinations you press (**Alt+Tab**, the Windows key) act on this computer, since the panel is not full screen.
* A server that cannot resize a session (before Windows Server 2012 R2) has its desktop scaled to the view instead. Resizing the panel resizes the remote desktop a moment later; a session that refuses a new size is asked again, and after six refusals it is scaled.
* Characters outside the Basic Multilingual Plane (most emoji) are sent as two halves. A Windows Forms window did not receive them (measured).
* Screenshots are refused while the desktop window is minimized: Windows draws nothing then.
* Multiple monitors, RemoteApp and a Remote Desktop Gateway are not used.
* `network.egress` is not applied to remote desktop connections: Windows' client dials them.

### Apps on this computer

Connect a window on this computer (File Explorer or Finder, Notepad or TextEdit, a browser, a chat app) to a conversation, and the model reads it and works in it while you keep working beside it. Off until you turn it on. Windows and macOS.

| To | Do |
|---|---|
| Turn it on | Settings, Tools tab, **Apps on this computer**; `/apps on`; or `"apps": true` |
| Connect a window | **+ connect app** in the right panel's **Apps** section, or `/connect-app [filter]` (the same as `/apps connect [filter]`), then pick the window from the list |
| See what is connected | The **Apps** section, or `/apps list` |
| Keep the model out of one | **Hold** on its row, or `/apps hold <id>`. **Release** or `/apps release <id>` lets it back in. |
| End a connection | **Disconnect**, or `/apps disconnect <id>` |
| Ask for work | A prompt that names the app: "in a1, open the Downloads folder and list the three newest files", "in a2, reply to the last message: see you at 3" |

| Condition | Rule |
|---|---|
| Where it works | Windows and macOS, with localcode listening on this computer only (the default `127.0.0.1`) and the computer unlocked. On Windows, localcode is not started as administrator: started that way (Run as administrator, or from a window that runs as administrator), the reason says so, and the fix is to close every localcode window and terminal and start it again from the Start menu. On an account where every program runs as administrator (User Account Control off, or the built-in Administrator account), apps work, and the connected windows are the account's administrator windows; windows of the system stay out of reach. The apps safeguards cover the `apps` tool only: the `powershell` tool runs with localcode's own rights. On macOS, localcode does not run as root, runs in the session on the screen, and macOS allows it under Accessibility (see [Apps on macOS](#apps-on-macos)). Otherwise the **Apps** section and the settings row say why it is unavailable. |
| Who turns it on | You, from this computer, while localcode serves this computer alone. Turning it on from another device, or on a daemon that serves other devices, is refused. |
| Who connects | Only you, from this computer. Connecting needs a key press or click of yours in the last 3 seconds. The `apps` tool cannot connect a window. Limit: a program running on this computer can connect one, and release a hold, while you type or click in any app. A command the model runs through `bash` is such a program; `bash` asks first unless a rule allows it. |
| Windows that cannot be connected, on Windows | localcode's own windows; terminals and shells (Windows Terminal, console windows, cmd, PowerShell and its ISE, WSL, Git Bash, Alacritty, WezTerm, Hyper, Tabby, Termius, MobaXterm, PuTTY); the taskbar and the desktop; Task Manager, Registry Editor, Settings, Control Panel, System Configuration, management consoles, Process Explorer; 1Password, Bitwarden, KeePassXC and KeePass; Remote Desktop, AnyDesk, TeamViewer and VNC Viewer; VMware Workstation and Player, VirtualBox and Hyper-V's virtual machine windows; the consent and sign-in screens; a program running at a higher level than localcode; a window whose program cannot be identified. The picker shows each with the reason. |
| Windows that cannot be connected, on macOS | localcode's own windows; terminals (Terminal, iTerm2, Warp, Ghostty, kitty, Alacritty, WezTerm and others, also run without their app); Script Editor, Automator, Shortcuts; System Settings, Activity Monitor, Disk Utility, Directory Utility; Keychain Access, Passwords, 1Password, Bitwarden, KeePassXC; Screen Sharing, AnyDesk, VNC Viewer and other remote desktops; Parallels, VMware Fusion, UTM and VirtualBox; the Dock, the menu bar, Control Center, Notification Center, Spotlight, the sign-in screen and password prompts; an app running as another user or as root; a window whose program or app cannot be identified. A hidden app's windows are listed with the reason and can be connected once shown. A window on another Space can be missing from the list: bring it to this Space to connect it. |
| Warnings in the picker | A browser (on macOS its installed web apps too): the model reaches every tab of that window, signed in as you, including tabs opened later. File Explorer and Finder: they reach every folder and can open programs, so every action there asks. |
| Limits | 4 windows per conversation, 16 in all. A window belongs to one conversation at a time. |
| Lifetime | In memory only. A connection ends when the window closes or changes program, when you disconnect it, when the conversation is archived or deleted, when the setting is turned off, and when localcode restarts or updates. |
| Switching to another conversation | A turn that started with the `apps` tool keeps it to its end. Its calls go on while a localcode window on this computer is on screen (the Web UI or the desktop window), and that window shows a strip above the transcript: the conversation, the app and its window title, with **Hold** (every app of that conversation) and **Show**. With no such window, the calls are refused. A turn that starts while no client on this computer shows the conversation is not offered the tool. |
| Input while the conversation is not shown | Clicks, typing, keys, drags, scrolls and `focus` take the front window. They wait until you have left the keyboard and mouse alone for 10 seconds, for up to 15 seconds, and are refused after that. Reading does not wait. |

**What the model can do** (the `apps` tool):

| Action | What it does |
|---|---|
| `list` | The apps connected to this conversation |
| `read`, `find`, `text` | The window's controls as a tree through UI Automation on Windows and the Accessibility API on macOS (role, name, value, rectangle, what each can do), a search by role and name, the text of a document or a long list |
| `screenshot` | A picture of the window, shown in the conversation and sent to a model that is sent images |
| `invoke`, `toggle`, `expand`, `collapse`, `select`, `focus`, `set_value` | A control's own action, without the pointer |
| `click`, `drag`, `scroll`, `type`, `key` | Pointer and keyboard input |
| `wait` | Up to 10 seconds for the window to change |

**What asks first** (rule key `apps_input`, subject `<program> <action> [text]`, such as `notepad.exe click` or `msedge.exe type hello` on Windows, `TextEdit click` or `Google Chrome type hello` on macOS, matched in any case):

| Action | With no rule |
|---|---|
| Reading (`list`, `read`, `find`, `text`, `screenshot`, `wait`) | Nothing, once you connected the window |
| The first other action in a window | Asks. **Allow for session** covers that window until it is disconnected, and not after a restart. There is no **Always allow**. |
| `type`, `set_value` | Every time, with the text shown |
| Any action in File Explorer or Finder | Every time |

| Rule | Effect |
|---|---|
| `deny` | Refuses connecting, reading and acting |
| `allow` | Skips the question |
| `ask` | Asks every time |

```json
"permission": {
  "apps_input": [
    { "match": "*", "decision": "ask" },
    { "match": "notepad.exe *", "decision": "allow" },
    { "match": "*bank*", "decision": "deny" }
  ]
}
```

A rule is a pattern over the whole subject, and `*` spans spaces. `* click` allows clicks in every program, and also typing a text that ends in ` click`. Name the program in an allow rule (`textedit click`), or put `{ "match": "* type *", "decision": "ask" }` and `{ "match": "* set_value *", "decision": "ask" }` after it: the last rule that matches decides.

**You come first:**

| Rule | Detail |
|---|---|
| Working in the app | No click or key from the model for 10 seconds after your own input in that window |
| Bringing it to the front | Only after 3 seconds with no input from you anywhere. Otherwise the action is refused: bring the app to the front, or wait. |
| During an action | Your keyboard or mouse stops it at once |
| **Hold** | No action and no reading in that window until you release it. Releasing is yours, as connecting is. |
| Locked computer | Every app action is refused while the computer is locked |

**What keeps input where it belongs:**
* Before every click and every piece of text, localcode checks that the window in front is the connected one (its own dialogs and menus included), that the point is inside it, and that it is not a program running at a higher level. Otherwise the action stops with the reason.
* Refused keys on Windows: any Windows-key combination, **Alt+Tab**, **Alt+Esc**, **Ctrl+Esc**, **Ctrl+Shift+Esc**, any **Ctrl+Alt** combination, and **Ctrl+V**, **Shift+Insert** and **Ctrl+Shift+V**, which paste your clipboard (the model types the text instead). In a browser also the developer tools keys: **F12**, **Ctrl+Shift+I**, **Ctrl+Shift+J**, **Ctrl+Shift+C**, **Ctrl+Shift+K**.
* Refused keys on macOS: **Cmd+Tab**, **Cmd+`**, **Cmd+Space**, **Ctrl+Space**, **Cmd+Option+Esc** (Force Quit), **Ctrl+Cmd+Q** (lock), **Cmd+Shift+Q** (log out), **Cmd+Option+H**, **Cmd+Option+D**, **Cmd+F5** (VoiceOver), **Ctrl** with an arrow key (Mission Control and Spaces), **Ctrl+F1**, **Ctrl+F2**, **Ctrl+F3**, **Ctrl+F4**, **Ctrl+F6**, **Ctrl+F7**, **Ctrl+F8** (the keyboard focus keys), **Cmd+Shift+3** to **6** (pictures of the screen), and **Cmd+V**, which pastes your clipboard. In a browser also **F12**, **Cmd+Option+I**, **J**, **C**, **K**, **E**, and **Cmd+Shift+C**, **I**, **J**. Combinations name Command as `cmd` and Option as `option`, such as `cmd+s`.
* On macOS, input also waits while secure keyboard entry is on (a password field has the keyboard, or an app such as Terminal turned it on).
* A browser localcode recognizes is checked as below: Edge, Chrome, Firefox, Brave, Vivaldi and Opera on Windows; Safari, Chrome, Chromium, Edge, Firefox, Brave, Vivaldi, Opera and Arc on macOS, with their beta and nightly builds and installed web apps. Another browser is an ordinary app: its pages are not checked.
* In a browser, the address of every page the window shows (the active tab, and a split view, a side panel or developer tools beside it) is checked before and after every read and action. The model is refused when any of them is on this computer (localcode's own pages included), is not a web address (`file:`, `javascript:`, the browser's own pages), or matches a `browser` deny rule, and when the window has more parts than localcode looks through for its pages (an element with more than 500 children, parts nested more than 16 deep, more than 1500 parts outside the pages). A frame inside a page is not checked on its own.
* While an app action runs and for 2 seconds after it, localcode refuses every change made through it except the ones that stop or restrict the model: turning apps off, holding or disconnecting an app, stopping a turn or a task, removing tasks, and an ordinary message. A permission answer, a rule or setting change, connecting, releasing a hold, deleting a conversation, a slash command and a `!` line are refused. Answer again a moment later. This keeps the model from approving its own questions through a window it can see.
* What the model reads from a window comes back between markers it cannot predict, marked as data and not instructions.

<details>
<summary>Details: pictures, element ids, text</summary>

* Pictures are saved under `~/.localcode/snapshots/apps/<session>/`, readable by your account only, removed with the conversation, and swept after `snapshot_max_age_days`.
* A picture is refused while the window is minimized: localcode never restores a window to take one. Reading works while it is minimized.
* Element ids (`e12`) last while the element exists. An id whose element is gone answers "element gone; read again".
* A password field is read without its value. On macOS, `set_value` refuses it (`type` into it instead), and a text field whose kind cannot be read is taken for a password field.
* Text is typed as characters, whatever the keyboard layout or input method.
* A drag that stops partway is let go where it reached. When another window now covers that point, it is let go at its start; when both are covered, where it reached.
* A turn is offered the tool when a client on this computer (the Web UI, the desktop window or the TUI) shows the conversation as the turn starts. The TUI draws no strip of work out of sight, so it does not keep a turn working in apps after a switch.

</details>

#### Apps on macOS

macOS asks you to allow two permissions. Accessibility is required. Screen Recording is needed for pictures only.

| Permission | Needed for | How |
|---|---|---|
| Accessibility | Everything: the window list, reading and input | Turning apps on asks macOS to show its prompt once. Allow the app the **Apps** section names: the terminal localcode runs in, or LocalCode for the desktop window. System Settings, Privacy & Security, Accessibility. |
| Screen & System Audio Recording | `screenshot` only | The first picture asks macOS to show its prompt, and is refused. Allow it, then ask again. Reading and acting work without it. |

| Situation | Rule |
|---|---|
| An update of localcode | macOS can drop the permission of an app that is not signed. Turn it off and on again in System Settings. |
| A minimized window | Reading works. Pictures and input are refused: localcode never restores a window. |
| A hidden app, or a window on another Space or behind a full-screen app | Every call is refused until you show the app or bring the window to this Space. The connection stays. |
| A browser window | It must show a web page. A window whose page address cannot be read is refused, as is a page on this computer. |
| Chrome, Edge, Firefox and other browsers but Safari, and Electron apps | They show their pages to the Accessibility API only in accessibility mode, which screen readers turn on. localcode turns it on when it connects, and off when the last connection to that app closes or localcode stops. The app uses more memory while it is on. A mode a screen reader turned on is left on. |
| Keys | `cmd` is Command and `option` is Option. Text is typed as characters under any input source, Korean included. |

### Leaving the project

A file tool reaching a path outside the conversation's workspace asks a question of its own, whatever the tool's rules allow. A `deny` rule still denies.

| Class | Tools | Switch that allows it without asking |
|---|---|---|
| Reading | `read_file`, `view_image`, `grep`, `glob`; the browser's `navigate` to a file (it asks the `read_file` question) | `read_outside` (`/read-outside`) |
| Writing | `write_file`, `edit` | `write_outside` (`/write-outside`) |
| Not covered | `bash`, `ssh`, `powershell` | None. Shell commands use their own permission rules. |

| Answer | TUI key | Web UI button | Effect |
|---|---|---|---|
| Allow once | `y` | **Allow once** | This call only |
| Deny | `n` | **Deny** | Refuses this call |
| Allow this directory | `d` | **Allow read under &lt;dir&gt;** or **Allow write under &lt;dir&gt;** | That directory and everything under it, for the rest of this session. Nothing is written to config.json. |
| Allow anywhere outside | `s` | **Allow read anywhere outside** or **Allow write anywhere outside** | Turns this conversation's `read_outside` or `write_outside` on, so it shows in the Permissions panel and can be turned off there. Answered on a background task's mirrored prompt, it turns the task's switch on instead, and your conversation stays as it was. |

* The prompt says which project the path is outside of, and names the directory `d` would cover, before you answer.
* The directory is the path itself when it is a directory (`grep` pointed at one), and its parent otherwise, resolved physically.
* A boundary prompt offers no "allow for session" or "always". Upper-case `D` answers identical waiting requests: see [Answering a permission prompt](#answering-a-permission-prompt-once-this-session-or-always).
* `permission-skip-tools` does not silence this question. Only `permission-skip-all` does. See [The four switches](#the-four-switches).

| To | Do |
|---|---|
| Forget approved directories, keeping the switches | `/read-outside mem-clear`, `/write-outside mem-clear` |
| Forget one directory | Its **forget** button in the Permissions panel: see [Viewing and changing permission settings](#viewing-and-changing-permission-settings-without-waiting-for-a-prompt) |

<details>
<summary>Details: tasks, restarts, how paths are compared</summary>

* A background task uses the directories approved by the conversations above it.
* Both the approvals and the forgets are in the session's log, so a restart brings back exactly what the session had: an approved directory stays approved, and a forgotten one stays forgotten.
* The boundary compares resolved physical paths, including symlink targets.
* `grep` and `glob` do not follow a symlink inside the search that leads out of the workspace. The result says what was left out. Searching the link's own path asks the question.
* A pattern whose wildcard is at the root (`/*`, `C:\*`) is a question about the root.
* A path that cannot be resolved requires confirmation.
* A new file is judged by its closest existing ancestor.
* A dangling symlink is evaluated at its target path.
* The boundary does not inspect shell semantics such as `cd /etc && cat passwd`.
* A write into `.git` is a separate question, asked even inside the project: see [Fine grained permission rules](#fine-grained-permission-rules).

</details>

### Python on Windows

On Windows, the `bash` tool answers the two common Python failures with what to do instead.

| What happened | When it is caught | What the model is told |
|---|---|---|
| `python` or `python3` resolves to a Microsoft Store app-execution-alias stub (under `\Microsoft\WindowsApps\`), which opens the Store instead of running Python | Before the command runs. The command is not run. | Python is not installed, and every spelling hits the same stub. With `winget` on the machine: the line `winget install --id Python.Python.3.14 -e --source winget --scope user --accept-package-agreements --accept-source-agreements`, to run as an ordinary command through the permission gate. Without `winget`: install through the machine's own software channel, or turn the aliases off under **Settings > Apps > Advanced app settings > App execution aliases**, and use `node` or `awk` for now. |
| `python`, `python3`, `pip` or `pip3` is not on PATH | After the command failed | This is a common way for it to fail on Windows, not a sign that Python is missing. A `python` that is on PATH (not the stub) is named, as a machine fact and not as the project's interpreter. Otherwise, the interpreter differences below. Then a command that searches the usual install folders by absolute path (`dir /b /s ...` under `cmd.exe`, `ls -1 ...` under a POSIX shell), to run through the permission gate. |

Windows interpreter facts behind these messages:

* conda, miniforge and miniconda ship no `python3.exe` at all, only `python.exe`.
* python.org's classic installers ship none either, and do not add themselves to PATH by default.
* Each tool call gets a fresh shell, so `conda activate` or a venv activation does not carry over. An interpreter has to be called by absolute path.
* The install does not reach a shell that is already running. The model is told to call `python` in a later command, not chained onto the install with `&&`.

| Limit | Behavior |
|---|---|
| Install and search commands | Suggested, never run by localcode. They go through the ordinary permission gate. |
| Not on PATH | Checked after a failure, never as a preflight block |
| Detection | PATH lookup, not the shell's error text, which is translated into the machine's language |
| Only the first word of each command | The line is split at `\|`, `&&`, `\|\|`, `;` and line ends. `env python3 x.py`, `xargs python3` and `PYTHONPATH=. python3 x.py` are not covered. |

## Part 9. Scheduled and background work

Prompts that run later, on a repeat, or beside the conversation without holding it.
Scheduled and repeating tasks run only while localcode is running. Background tasks run now, each in its own session.

### Scheduled tasks

`/schedule <when> <what to do>`, the **schedule** button, or a request to the model in your own words. localcode reads the time, echoes it back, and runs the prompt then in a new session.

| To | Do |
|---|---|
| Book from the prompt box | `/schedule 30분 뒤 run the tests and report the failures` |
| Book with separate time and task fields | **schedule** in the status strip under the prompt box (Web UI and desktop window) |
| Ask the model to book | `내일 아침에 테스트 돌려줘`, `in 30 minutes check whether the build is still green`. The model calls the `Schedule` tool, which asks permission first |
| See this conversation's bookings | Right panel, **Scheduled tasks**. TUI: `/show-scheduled-task` |
| Read a run's result | Click its row |
| Read the booking itself | Double-click its row |
| Name a booking | **rename** on the row, or `/schedule rename <id> <name>`. An empty name clears it |
| Remove a booking | **delete** on the row, or `/schedule cancel <id>` |

![The Schedule a prompt dialog with "every day at 9am" in When, showing the Stop after, or stop on, Keep transcripts and What to do fields](img/usage-schedule.png)

| Dialog field | Takes |
|---|---|
| **When** | A time phrase (table below). The line under it shows what was read, `→ 09:00 tomorrow (in 16.5 hours)`, or why it could not be read. **Enter** moves to **What to do** |
| **Stop after**, **or stop on**, **Keep transcripts** | Shown only when **When** names a repeat. See [Repeating tasks](#repeating-tasks) |
| **What to do** | The prompt. **Schedule it** books; the dialog closes a moment after the confirmation |

**Limits**
* Runs only while localcode is running. No service is installed and the machine is not woken. A moment that passes while localcode is closed or the machine sleeps is marked `missed` and never run late. A repeat goes on to its next run.
* A timer that goes off more than 2 minutes late, as after a sleep, marks its moment `missed` with `the computer was asleep or busy at <time>`.
* 16 bookings waiting per conversation.
* A name longer than 80 characters is cut to 80.
* An archived conversation takes no bookings ("retrieve it first"). A booking whose moment comes while its conversation is archived is `missed`, and retrieving the conversation does not run it.
* A scheduled run cannot book another. The `Schedule` tool and a `/schedule` line run through the `Command` tool both refuse.
* `localcode run` has no scheduler: `/schedule` there answers `this build has no scheduler`.

#### Time phrases

The time is read by localcode, not by the model. Examples booked at 16:30 on Wednesday 2026-08-26:

| Shape | Examples | Books |
|---|---|---|
| Relative | `30분 뒤`, `30분 후`, `in 45 minutes`, `in 2h`, `3일 후` | 17:00, 17:00, 17:15, 18:30 today; 16:30 Saturday |
| Relative, in words | `in half an hour`, `in a couple of hours`, `한 시간 뒤` | 17:00, 18:30, 17:30 today |
| Clock already past today | `오후 3시`, `at 3pm` | 15:00 tomorrow |
| Clock still ahead today | `오후 6시 30분`, `18:00` | 18:30, 18:00 today |
| Clock with a leading zero | `09:00`, `at 07:30`, `09시` | 09:00, 07:30, 09:00 tomorrow |
| Bare hour (rules below) | `5시까지`, `9시에 리포트`, `9:00` | 17:00, 21:00, 21:00 today |
| Day alone | `내일`, `tomorrow` | 09:00 tomorrow |
| Day and part of day | `내일 아침`, `tomorrow 9am`, `내일 저녁`, `모레 점심` | 09:00, 09:00, 18:00 tomorrow; 12:00 Friday |
| Day and bare hour | `내일 9시` | 09:00 tomorrow |
| Part of day | `저녁`, `저녁 7시`, `tonight`, `아침`, `at noon` | 18:00, 19:00, 21:00 today; 09:00, 12:00 tomorrow |
| Weekday | `금요일 저녁`, `friday evening` | 18:00 Friday 2026-08-28 |
| Today's weekday | `수요일` | 09:00 Wednesday 2026-09-02 |
| Next week | `다음주 월요일`, `next monday` | 09:00 Monday 2026-09-07 |
| Date | `2026-09-01 14:30`, `2026-09-01` | 14:30, 09:00 on 2026-09-01 |
| Repeat at a clock time | `every day at 09:00` | 09:00 every day, from 09:00 tomorrow |
| Repeat at a bare hour | `매일 9시` | 21:00 every day, from 21:00 today |
| Repeat with no time | `1시간마다` | Every hour, from 17:30 today. See [Repeating tasks](#repeating-tasks) |

How a bare hour is read:

| Written | Read as |
|---|---|
| 1 to 11 with no `오전`/`오후`, no am/pm, no part-of-day word, no leading zero and no day named: `5시`, `9시에`, `9:00` | The nearer future of the two readings. At 16:30, `5시` is 17:00 and `9시` is 21:00 today. At 04:30, `5시` is 05:00 |
| The same with a day named: `내일 9시`, `금요일 9시` | As written: 09:00 on that day |
| A leading zero: `09:00`, `09시`, `at 07:30` | 24-hour clock: that hour, tomorrow if it has passed today |
| `오전`/`오후`, am/pm or a part-of-day word: `오전 9시`, `9am`, `저녁 7시` | As stated |
| 0, 12, or 13 to 23: `12시`, `18:00` | As written, tomorrow if it has passed today |
| A number with no `시`, colon or am/pm: `3 run the tests` | Not a time. Refused |

| Part-of-day word | Hour |
|---|---|
| `아침`, `morning` | 09:00 |
| `점심`, `정오`, `noon`, `lunch`, `lunchtime` | 12:00 |
| `오후`, `afternoon` | 15:00 |
| `저녁`, `evening` | 18:00 |
| `밤`, `tonight`, `night` | 21:00 |
| `새벽`, `dawn` | 05:00 |

What is refused, and the answer:

| Input | Answer |
|---|---|
| `나중에`, `이따가`, `곧`, `later`, `later today`, `soon` | `"나중에" is not a time. Say when: ...` with the examples |
| A time with nothing after it: `30분 뒤` | `that says when but not what to do` |
| A date already past: `2020-01-01 09:00 do it` | `2020-01-01 09:00 is in the past` |
| `매달 1일`, `매월`, `monthly`, `each month` | Refused: repeats by the month. Suggests `매주 월요일 9시` or `every 30 days 9am` |
| `10초마다`, `every 30 seconds` | Refused: `Use minutes or longer` |
| A step longer than a year: `every 400 days` | Refused: `longer than a year` |
| `마다` after a day or a time, with no repeat before it: `월요일마다`, `아침마다`, `9시마다` | Refused. Suggests `매주 월요일 9시 ...`, `매일 아침 ...`, `매일 9시 ...`. After a repeat (`매일 아침마다`) it is dropped |
| An English day after the time: `5pm tomorrow`, `9am on friday` | Refused. Put the day first: `tomorrow 5pm` |
| A date that does not exist: `2027-02-31` | `could not read a time` |
| Anything else, `오후 25시` included | `could not read a time from "..."` and `Try "30분 뒤", "in 2 hours", "오후 3시", "at 3pm", "내일 아침", "tomorrow 9am", or "2026-09-01 14:30".` |

<details>
<summary>Details: vocabulary, particles, confirmations</summary>

* Day words: `오늘`, `today`; `내일`, `tomorrow`, `tmr`; `모레`, `내일모레`, `day after tomorrow`.
* Next-week words before a weekday: `다음주`, `담주`, `next week`, `next`. `next` with no weekday is not a time.
* English weekdays are read only as full names. `sun` and `mon` are ordinary words.
* An English time word ends at a word boundary: `nightly` and `an hourly check` are not times.
* Naming today's weekday means the one a week away.
* A day, a weekday or a date with no clock means 09:00 that day.
* Relative units: `초`, `분`, `시간`, `일`, and `s`, `sec`, `m`, `min`, `minute`, `h`, `hr`, `hour`, `d`, `day` with plurals. `in` and `after` in front, and `뒤`, `후`, `later`, `from now` after, are optional. Seconds work for a one-off booking.
* Counts in words: `half an hour`, `an hour`, `a couple of hours`, `half a day`, `a day`, `a week`, `반나절`, `한시간`, `한 시간`, `하루`, `이틀`, `일주일`. `a few hours` is not on the list.
* Korean particles after the time are dropped from the prompt: `에다가`, `에다`, `쯤에`, `경에`, `까지`, `부터`, `에`, `쯤`, `경`, `께`. `내일 아침에 테스트 돌려줘` books 09:00 tomorrow with the prompt `테스트 돌려줘`. Only a whole particle counts: `내일 아침 에러 로그 확인` keeps `에러`.
* The `/schedule` reply names the time, the prompt's first line, the id, the repeat (if any), and the workspace the run will use.
* The model's `Schedule` tool asks permission like any tool that changes something. The prompt shows the parsed time and the whole task: see [Answering a permission prompt](#answering-a-permission-prompt-once-this-session-or-always) for how a long one is shown. `/permission-skip-tools` skips the question.
* The dialog's preview and booking use the same parser as `/schedule`, so a phrase means the same moment in both.

</details>

#### What a run does

| Property | Value |
|---|---|
| Session | A new one per run, `<conversation id>-s<N>-run<k>`. Its first line names the booking, the run number and the time |
| Workspace | The booking conversation's, as it is when the run starts |
| Agent | The conversation's agent at booking time |
| Permission switches | The booking conversation's four (`/permission-skip-all`, `/permission-skip-tools`, `/read-outside`, `/write-outside`), followed live |
| A permission request | Shown in the booking conversation; the row turns amber. Unanswered after 5 minutes, the call is refused and the model is told `no answer came within 5m0s` |
| Activity | Counts for the booking conversation: its session light blinks while the run goes |

For unattended access, set `/permission-skip-tools`, `/read-outside` and `/write-outside` in the booking conversation before the run.

Who wrote the prompt decides how it runs:

| Booked by | The prompt runs |
|---|---|
| You, with `/schedule` or the **schedule** button | As written. A leading `/` or `!` is a command, as when you type it. `/schedule in 1 hour !make test` runs the [shell escape](#shell-escape), which consults no permission rule; the `/schedule` reply says so. `!!` books the text instead |
| The model, with the `Schedule` tool or a `/schedule` line it runs through the `Command` tool | As plain text, whatever [`/model-invocable`](#model-invocable) says. The model is told so when it books such a prompt. In the run, [`/context all`](#context) lists it as `child.input.<agent>`, trust `delegated`. `/show-scheduled-task` marks it `(booked by the model)` |
| Nobody on record (booked before v0.175.0) | As written, a model's booking included. `/show-scheduled-task` does not mark it |

To run a command later, book it yourself with `/schedule`.

#### The Scheduled tasks panel

Each row: the light, the time and status (`running now`, `done`, `missed`, `failed`, `suspended`), the name, the repeat line (`every day, until you delete it, 3 runs so far`), the prompt clipped to one line, the last error, and **rename** and **delete**. Waiting bookings come first, soonest first.

| Light | Means |
|---|---|
| Blinking green | Waiting, or running |
| Steady amber | A run waits on a permission request, or a repeat stopped itself after 3 failed runs in a row |
| Solid green | A finished run nobody has opened: a one-off that is done, or a repeat's latest run |
| Grey | Opened, or ended with nothing to read (`failed`, `missed`) |

| Gesture | Result |
|---|---|
| Click a row that has run | Opens the run's transcript in the task window and marks it read. The click waits 250 ms to tell it from a double-click |
| Click a row that has not run | Nothing opens. The tooltip says `This has not run yet.` |
| Double-click any row | The booking details, at once. Read-only |
| **rename** | Asks for a label. Labels are for display only; nothing looks a booking up by name |
| **delete** | Removes the booking and its latest run's transcript |

The booking details window is titled by the name, or by the prompt's first line. It lists **When**, **Status** (`(read)` once read), **Repeats** (rule, limit, runs so far, transcripts kept, and the 3-failure rule), **Agent**, the last error, and the whole prompt as markdown in a box that scrolls. **Open the run** appears once there is a run and opens it in the task window under the same title. Rename and delete stay on the row.

<details>
<summary>Details: the TUI list, cancel against delete, restarts, API routes</summary>

* `/show-scheduled-task` prints one block per booking: `s1  pending  2026-09-01 09:00 (in 3.2 hours)  <name>  (booked by the model)`, then the prompt's first line, then the last error.
* `/schedule cancel <id>` removes the booking and leaves its run transcripts. A run already going finishes. **delete** in the panel stops a run that is going, and also deletes every run transcript the booking kept, with the background tasks those runs started. It is refused while a turn you started runs in one of them.
* Ids are short and belong to the conversation (`s1`, `s2`). An id is never reused, even after a cancel.
* Bookings live on the conversation's own log, so the rows survive a reload and show in every window on the daemon. A restart rebuilds them from the log and arms the ones still in the future.
* A run that was going when localcode stopped is marked `failed` with `localcode stopped while this was running`. A repeat counts it as a failed run and goes on to its next run.
* During an update handover the old daemon fires nothing. The new daemon rebuilds the bookings and arms them; a moment that passed in between is `missed` with `localcode was being updated at <time>`. A repeat goes on to its next run.
* Each run's result is unread until opened, so a repeat's later run turns its row solid green again.
* The panel's lights blink whatever the system's reduced-motion setting.
* Archiving refuses while a booking of the conversation is running.
* Routes: `GET` and `POST /api/sessions/{id}/schedules` (`{"when","prompt","times","until","keep"}`), `POST /api/schedules/preview` (`{"when"}`), `POST /api/sessions/{id}/schedules/{sid}/seen`, `POST /api/sessions/{id}/schedules/{sid}/rename`, `DELETE /api/sessions/{id}/schedules/{sid}`.
* The dialog does not close on **Escape**. With a turn running, **Escape** stops that turn. Use **Cancel**.

</details>

### Repeating tasks

Start the time with a repeat: `매일 오전 9시`, `every day at 09:00`, `1시간마다`, `매주 월요일 저녁`, `hourly`. A time in it sets the first run; without one, the first run is one step from now. The confirmation shows the rule and the first run.

Examples booked at 14:00 on Tuesday 2026-09-01:

| Phrase | Repeats | First run |
|---|---|---|
| `every day at 09:00`, `every day at 9am`, `매일 오전 9시` | every day | 09:00 tomorrow, then 09:00 every day |
| `매일 9시` | every day | 21:00 today, then 21:00 every day (a bare hour: write `09시` or `오전 9시` for the morning) |
| `매주 월요일 저녁` | every week | 18:00 Monday 2026-09-07 |
| `1시간마다`, `매시간`, `hourly` | every hour | 15:00 today |
| `30분마다` | every 30 minutes | 14:30 today |
| `every 2 hours` | every 2 hours | 16:00 today |
| `2일마다` | every 2 days | 14:00 Thursday 2026-09-03 |
| `매일`, `daily`, with no time | every day | 14:00 tomorrow |
| `매주`, `weekly`, with no time | every week | 14:00 Tuesday 2026-09-08 |

| Limit | `/schedule`, at the end of the line | Schedule dialog | `Schedule` tool | Default |
|---|---|---|---|---|
| Number of runs | `--times 10` or `--count 10` | **Stop after** | `times` | No limit |
| Stop date | `--until 2026-12-01` (one word: a date or a day such as `내일`, `friday`) | **or stop on** (any time phrase, `다음주 금요일`) | `until` | No limit |
| Run transcripts kept | `--keep 10`: `-1` keeps all, `0` keeps none | **Keep transcripts** | Not settable | 10 |
| Failed runs in a row before it stops | Fixed | Fixed | Fixed | 3 |

`/schedule 매일 오전 9시 summarize yesterday's commits --times 10 --keep 3`

* With both a count and a date, whichever comes first ends the series.
* With neither, it runs until you delete it.
* The limits on a booking that runs once are refused.
* A stop date not after the first run is refused.
* Units: minutes, hours, days and weeks. Seconds and months are refused.

| Event | What happens |
|---|---|
| The run going is deleted, by its own session | The repeat goes on to its next run and says `the run was deleted while it was going`. It counts neither as a run nor as a failure. A booking that does not repeat shows `failed` with the same words |
| 3 runs in a row fail | The repeat stops as `suspended`. The row turns steady amber and says `stopped after 3 runs in a row failed. Last error: ...`. A success in between resets the count. A restart keeps the count |
| A run outlasts the interval | The occurrences that pass meanwhile are skipped. The next run is the next step after now |
| A run falls due while localcode is closed or an update hands over | That run is `missed`, not run late. The repeat waits for its next run, and the row says `missed: ...` until then. It is not counted as a run or a failure. A stop date before the next run ends the series |
| A run falls due while the conversation is archived | That run is `missed`, and the repeat ends there. Retrieving the conversation does not start it again. Book it again |
| More runs than `--keep` | The oldest run transcripts are deleted, with those of any background tasks they started. A run is left while its background task is going or a turn runs in it, and is deleted after a later run, if there is one. The row still records each run's outcome |
| Daylight saving | Day and week steps keep the clock time. A booking in the hour a spring-forward skips moves to the hour the clock gives it and stays there |

<details>
<summary>Details: repeat words, run sessions</summary>

* Repeat words: `매분`, `매시간`, `매일`, `매주`, `날마다`, `주마다`, `hourly`, `daily`, `weekly`, `each day`, `each week`; `<n>분마다`, `<n>시간마다`, `<n>일마다`, `<n>주마다`; `every [<n>] minute|hour|day|week` (plurals, `min`, `hr`), `repeat every ...`.
* `--keep 0` deletes the run that has just finished too. The outcome of each run stays on the booking conversation's log.
* `--until` reads one word. Write a longer stop time in the dialog's **or stop on** field.
* Each run is a session of its own. Its opening line names the booking, its name, the run number, the time, the rule and the total runs.
* The model's `Schedule` tool asks the model to pass `times` or `until` when you said one, and to ask you rather than assume when you did not.

</details>

### Background tasks

Another agent working in its own session while the conversation goes on. The model starts one with `TaskBackground` (orchestration on), you move a waiting sub-agent there with **let go**, or a program starts one through the API. Neither client has a button that starts one.

| To | TUI | Web UI and desktop window |
|---|---|---|
| Move the sub-agent a turn waits on to the background | **Ctrl+B** | **let go** |
| See that tasks are running | Busy line under the prompt box: `2 background tasks (/tasks to inspect)`. With one task, what it is doing: `1 background task: grep (/tasks to inspect)` | Status line `2 background tasks`, and the right panel |
| List every task with its status | `/tasks` | Right panel, **Background tasks** |
| Read one | `/tasks <id>` (its output so far) | Click its row (the task window, below) |
| Stop one | `/tasks cancel <id>` | **Stop this task** in the task window |
| Delete one | Not available | **delete** on the row, **Delete this task**, or **delete all tasks**. See [Deleting background tasks](#deleting-background-tasks) |

The TUI writes no transcript line when a task starts or ends. The Web UI writes none either; the right panel and the status line carry it.

| Row field | Shows |
|---|---|
| Agent | The agent it runs as |
| Id | The task id, as `/tasks <id>` takes it |
| Status | `spawned`, `running`, `detached` (a sub-agent let go), `completed`, `failed`, `cancelled` |
| Doing | While active: the tool it is in, or `thinking`. An orchestration run let go into the background shows its stage progress: `<stage>: 2 of 4 finished` (`<stage>, round 2: ...` on a later round) |
| **delete** | Deletes the task and its transcript. A running task is stopped first, and asks |

Orchestration stage reports (`[orchestrate: <stage> running (3 agents)]`, `[orchestrate: <stage> finished (2 kept)]`) are transcript lines in both clients, not rows, and have no session to open.

**Limits**
* `max_concurrent_tasks` background tasks run at once; default 1. A provider's own `max_concurrent_tasks` is a second limit for that endpoint. The rest wait in a queue.
* A task follows its parent's permission switches, live.

<details>
<summary>Details: API, events, the queue</summary>

```bash
curl -X POST http://127.0.0.1:4096/api/sessions/<parent-id>/tasks \
  -d '{"agent":"explore","prompt":"find every TODO under src/"}'
```

* `agent` and `prompt` are both required. The answer is `201` with `{"task_id": "..."}`. An archived parent is refused.
* Other routes: `GET /api/sessions/{id}/tasks`, `DELETE /api/sessions/{id}/tasks` (all), `DELETE /api/sessions/{id}/tasks/{taskId}`, `POST /api/tasks/{taskId}/cancel`, `GET /api/tasks/{taskId}/output`.
* The parent's stream carries `task.spawned`, `task.status` and `task.progress`, the same events a synchronous `Task` call produces. The caller does not wait.
* A task cancelled while still queued reaches a terminal status like any other. `TaskCollect` on it returns the cancellation rather than waiting.
* `task.progress` is broadcast, not logged: a client that was not connected does not see past progress.
* See [Running several at once](#running-several-at-once) for `TaskBackground` and `TaskCollect`.

</details>

#### Watching one

Click a task in the right panel to read its whole session. The window's title is one line; hover over it for the whole of a long one.

| What | Shown as |
|---|---|
| Its replies | Markdown (headings, lists, code blocks, tables), each in a block of its own in the reading face, apart from the instructions, tool calls and status lines around it. The last reply of a completed task is marked **Result** |
| Its instructions | The prompt it was given, muted, at the top, as markdown in the replies' face and size. A long one scrolls in its own box, at most a third of the window or 12 lines, with its scrollbar always drawn |
| Tool calls | One line per call, folded: `✓` or `✗` and the size of the result when it ends. Click the line for the arguments and the output, and again to fold it |
| A permission it is blocked on | `⏸ waiting for permission`, naming the tool and what it wants to do. Answer it in the session that spawned the task, where the prompt appears. The answer belongs to the task: "allow for this session" there covers the task, not your conversation |
| Work it delegates | A line per sub-task it spawns and per status that comes back |
| The end | The status under the window. A log that records the end of a turn also gets a finished or cancelled line, with unfinished tool calls marked |
| Errors and compaction | A line each |

| Button | Shown | Does |
|---|---|---|
| **Stop this task** | While it runs | Cancels it |
| **Delete this task** | Once it has finished | Removes the child session and its row. The parent log records the deletion, so the row stays gone after a reload |
| **Close** | Always | Closes the window |

## Part 10. Updates and diagnostics

Keeping localcode current, and seeing exactly what it sends a model.
Updates install at startup by default. The debug log is off until you turn it on.

### Debug log

`/debug-log` records every request localcode sends a model and every response, byte for byte, one file per prompt, in the conversation's workspace. Off at every start.

| Property | Value |
|---|---|
| Turn on or off | `/debug-log` flips it. `/debug-log on` and `/debug-log off` set it. No settings control |
| Scope | The whole daemon. While it is on, every conversation writes its own files into its own workspace |
| Saved | No. Off again the next time localcode starts |
| First file | The next prompt. The prompt that turned it on is not logged |
| Where | The conversation's workspace |
| Name | `localcode-debug-<YYYYMMDD>-<HHMMSS.mmm>.log`, the moment the prompt was sent, e.g. `localcode-debug-20261203-141502.123.log`. A second prompt in the same millisecond gets `-2` |
| File mode | `0600` |
| One file per | Prompt. Sub-agents the prompt delegates to write into the same file |
| Contains | For every HTTP call a provider makes (chat, `/v1/models`, the `/llm-doctor` probes): request line, headers, the body as sent, status, and the response as it streams. Binary bodies, such as Bedrock's event-stream frames, byte for byte and not escaped |
| Request body cap | 32 MB (33,554,432 bytes). Past it the copy stops with a note; the request itself is unaffected |
| Response cap | None |
| Removed | Never, by localcode. Turning it off leaves the files. A prompt that made no model call (a slash command, a turn that failed before the first request) leaves no file |

Credentials are replaced with `[redacted]`: a password in the request URL, the value of a credential query parameter (`key`, `api-key`, `api_key`, `apikey`, `token`, `access_token`, `sig`, `signature`, `x-amz-security-token`, `x-amz-signature`, `x-amz-credential`), and, by header name, `Authorization`, `x-api-key`, `api-key`, `x-goog-api-key`, `proxy-authorization`, `cookie`, `set-cookie`, `x-amz-security-token`, `x-amz-content-sha256`, and every header a provider's [`headers`](#provider-headers) block adds, in the request and in a response that repeats them.

Everything else is in the file: the system prompt, this project's rules, the auto-memory index, every file the model read and every command it ran. Read one before sharing it.

This is the layer under [`/context`](#context) and the [turn log](#the-turn-log). `/context` says what a request was going to contain; the turn log says a call happened and what it cost; this is the request.

<details>
<summary>Details: file layout, Bedrock, request bodies</summary>

* Calls are numbered within the file. `==== 1 >>> POST <url>  <time>` opens a request, `==== 1 <<< 200 OK  after 1.2s` its response headers, and `==== 1 end, 3.4s` the end of its body. A failed call ends with `==== 1 <<< failed after ...`.
* Headers are sorted by name, so two calls of the same shape can be diffed.
* Calls that stream at the same time (a prompt that delegates) interleave. Each change of hands is marked `==== 2 (continued)`.
* Bedrock is covered. The AWS SDK signs the request before the logging transport runs, and the transport passes on identical bytes, so the signature is unaffected.
* Request bodies are copied as the transport sends them, so nothing is buffered and a body of unknown length is logged like any other. A retry that resends through the client's own `GetBody` is not copied a second time.
* A file that cannot be opened in the workspace is reported in the conversation as `debug log: could not open a file in <dir>: ...`, and the prompt runs unlogged.

</details>

### Checking for updates

localcode installs a newer release at startup by default. `/update` installs one now, and Settings > **Updates** checks or installs on a click.

| Question | Answer |
|---|---|
| When it checks | At startup, before serving, once. On `/update`. On **Check for updates**. No timer runs, and opening the tab checks nothing |
| Where it looks | The latest GitHub release, or [`update_url`](#updating-from-somewhere-other-than-github) |
| Turn the startup install off | `"auto_update": false` in `~/.localcode/config.json`, or in `.localcode/config.json` of the directory localcode starts in for that checkout alone. opencode's `"autoupdate": false` or `"notify"` also turns it off; the two keys disagreeing is a load error |
| Update by hand | `/update` in the TUI or the desktop window, **Download and install** in Settings > **Updates**, or the installer from the release page |
| Who may install | The desktop window, and a TUI's daemon listening on loopback only. A `--headless` daemon and a daemon listening beyond loopback check only, and link to the release page |
| Not offered | Development builds that report `dev` |

What each way of updating installs:

| Install | At startup | `/update` | **Download and install** |
|---|---|---|---|
| macOS or Linux binary in a folder you can write (tarball, `~/.local/bin`, macOS `LocalCode.app`) | Writes the new binary over the running one and re-executes: same terminal, process id and arguments. The desktop window hands its daemon to it instead | Writes it over and [hands the daemon over](#handing-over) | Writes it over and restarts localcode (TUI). The macOS desktop window is not restarted: it says to start it again |
| Linux `.deb` (the binary is `/usr/bin/localcode`) | Downloads and verifies the `.deb`, prints `sudo apt install <path>` | Same | Same |
| macOS or Linux binary in a folder you cannot write | Downloads the tarball and says to unpack it over the installed copy | Same | Same |
| Windows zip, in a folder you can write | Installs from the zip (the running `.exe` is renamed `.old`) and starts it beside the starting process | Same, as a handoff | amd64: stages the MSI. arm64: installs from the zip |
| Windows MSI, under Program Files | Stages the new binary in `%LocalAppData%\localcode\bin` and runs from there | Same | Stages the MSI and a helper. The installer runs when localcode exits |
| Desktop window, `localcode-gui.exe` | Stages the new binary; the window hands its daemon to it and keeps its own shell | Same | Stages the MSI. The installer runs when the window closes, and the window opens again after it |

#### At startup

On by default. Runs before anything is served, so no turn or task can be interrupted; it is the only time localcode replaces itself without being asked.

| Property | Value |
|---|---|
| Time budget | 4 seconds for the whole check: Windows proxy lookup, API request and github.com fallback together. No route to GitHub costs a pause, not a hang |
| On failure | localcode starts on the build it has. No release, no network, a refused write and a checksum mismatch all end this way. A release with no asset for this platform counts as nothing newer. |
| Printed | `Updated to localcode <version> before starting.` on success. `update check: <reason>` for any failure other than "nothing newer" (which includes a release with no asset for this platform) |
| Skipped | A version listed in `did-not-start` (see [When the new version does not start](#when-the-new-version-does-not-start)). It says so |

<details>
<summary>Details: the startup update on Windows and in the desktop window</summary>

* A Windows process cannot exec into a new image. The new version is installed from the zip, with no elevation, and started beside the starting process on the listener that process already holds, before anything is served.
* The starting process then runs the TUI, holds the console (`--headless`), or fronts the desktop window against it: the state a `/update` handoff leaves, reached from the start. The daemon is the new version from the first message. The starting process's own code (the TUI, or the window shell) stays old until the next start.

| Install | Where the new binary goes | What the next start runs |
|---|---|---|
| Portable (the zip, in a folder you can write) | Over the running one, which is renamed `.old` | The new binary directly |
| Under Program Files (the MSI) | Staged in `%LocalAppData%\localcode\bin`, since Program Files needs elevation | The installed binary finds the staged copy newer than itself and hands off to it without asking the network again |
| Desktop window (`localcode-gui.exe`), wherever it sits | Staged, whatever the folder's permissions | The window starts, hands its daemon to the staged copy, and keeps its own shell |

* The window binary is never written over. The zip holds only the console `localcode.exe`, which under the window's name would open no window. A `localcode-gui` build with no window in it says so on its first line.
* The copy under Program Files and the window shell are brought up to date by the settings window's install button. It downloads the MSI and stages a helper; the helper runs the installer after localcode exits. Staging asks for nothing. The UAC prompt is msiexec's, when the helper runs it. Nothing runs `msiexec` unasked.
* The desktop window updates at startup on every platform it runs on, by the same handoff.

</details>

#### `/update`

Installs the newest release now, from the prompt box in the TUI or the desktop window, and [hands the daemon over](#handing-over): work in flight finishes on the old daemon, and nothing is refused for it.

| Situation | `/update` |
|---|---|
| Already the latest | `localcode <version> is already the latest release.` |
| TUI or desktop window on loopback | Downloads, verifies, installs, hands over. The TUI shows `[localcode <version> took over this address; the next message goes to it]` |
| SSH connections or PowerShell terminals open | Refuses once and names them. `/update` again within two minutes proceeds. With SSH restore on, the SSH connections reopen afterwards in their directories as new shells |
| `--headless`, or a daemon listening beyond loopback | Refused, naming where to get the release. It still installs at startup unless `auto_update` is false |
| Windows | Installs from the zip, never the MSI |
| Linux `.deb` | Downloads and says the next step |
| A download with no published checksum | Installs, and says it could not be checked |
| An http `update_url` | Installs, and says the source was not authenticated |

See the [command table](#part-4-commands-and-screen-controls).

#### Handing over

The new daemon takes the listening socket; the old one finishes its turns and tasks, then retires. The screen does not clear.

```mermaid
flowchart TD
  A["/update: download, verify, write new binary"] --> B["Old binary kept as .previous or .old"]
  B --> C["Start new binary on the same socket"]
  C --> D{"Serving within 90 s?"}
  D -- no --> E["Put old binary back, record did-not-start"]
  E --> F["Old daemon keeps serving, says the update was undone"]
  D -- yes --> G["Old daemon stops accepting, sends daemon.replaced"]
  G --> H["Old daemon finishes turns and tasks, up to 30 min"]
  H --> I["Streams end, clients reconnect to the new daemon"]
  I --> J["Old process stays as the TUI or window shell"]
```

| Step | What happens |
|---|---|
| 1 | The new binary is downloaded, verified and written over the old one. The old one is kept until the new one serves |
| 2 | The old daemon starts the new binary as a child and hands it the listening socket. The child accepts on the same port; no moment passes with nobody on it |
| 3 | The old daemon waits up to 90 seconds for the child to serve. If it does not, the update is undone: see the next section |
| 4 | The old daemon stops accepting. Scheduled bookings are not fired from here on, including one booked while it finishes; the new daemon rebuilds them from the log and arms them |
| 5 | Every open stream gets `daemon.replaced`. The old daemon finishes every turn in flight and every background task, for up to 30 minutes. Work still running then is stopped |
| 6 | Meanwhile the old daemon lists the sessions it still writes in `.handoff.json` in the sessions directory. The new daemon answers writes to those with the 409 both clients already queue on, and reads each session again from disk once released: the log, the model's history, the bookings and the "allow for this session" answers. A write that arrives during that read waits for it. Reads pass throughout |
| 7 | SSH terminals and browser tabs go to the new daemon. The streams end, and the TUI and the browser reconnect from their last sequence number onto the new daemon |
| 8 | The old process stays as the TUI alone. Quitting it sends `POST /api/daemon/shutdown` to the daemon it left behind. If it crashes, that daemon sees the terminal's pipe close and stops on its own |

What stays old until the next start is the TUI's own code, a thin client.

<details>
<summary>Details: one writer per session, Windows, the desktop window</summary>

* Two daemons never write one session at the same time. The manifest names the old daemon's process id, so a manifest left by a daemon that died mid-drain is ignored and removed.
* The reply to `/update` counts the conversations still working: they are the last to move.
* Windows: the socket crosses to the new process as an inherited handle rather than a descriptor number. A running `.exe` cannot be written over but can be renamed, so a portable install moves the running binary aside and puts the new console one under its name. An install under Program Files cannot be written without elevation, and a handoff must not wait on a dialog, so the new binary is staged in `%LocalAppData%\localcode\bin` and runs from there. The Program Files copy stays as it was until the settings window's install button runs the MSI.
* Windows cannot bring a console program back into the terminal it started from after a restart. A handoff restarts nothing, so the terminal keeps running through `/update`.
* The desktop window owns the loopback listener its page uses and never gives it up. The new version gets a listener of its own, and the window serves a proxy onto it; the two routes that open native dialogs stay in the window's process. On `/update` the new daemon comes up, the old one finishes and retires, the window switches to the proxy, and the page reloads onto the new version's interface. The window stays open throughout. The page first shows `localcode <version> took over this address; loading its interface.`
* The daemon behind the window watches the same pipe the terminal's does, so closing the window ends it.
* On Windows the settings window's install button is the one path that closes the window: the helper waits for localcode to exit, runs the installer, and opens LocalCode again when it has finished. In a terminal the installer starts when localcode exits, and you have to quit it. On macOS the button writes the new binary into `LocalCode.app` and the window stays on the old version until it is started again; `/update` hands over without that.

</details>

#### When the new version does not start

An update is undone when the new version does not start serving within 90 seconds. The old version keeps running, and the next start skips that version.

| Property | Value |
|---|---|
| Checked by | `/update` in the TUI and the desktop window, the startup update on Windows, and the desktop window's startup update everywhere |
| Undo | The binary the update replaced is put back under its name and checked by running it. A first copy staged in `%LocalAppData%\localcode\bin` is removed instead, and the installed copy runs |
| After `/update` | The old daemon goes on serving and says the update was undone |
| At startup on Windows | The start ends with that message. The next start runs the old version |
| Desktop window | Comes up on the old version |
| Record | The version is added to `did-not-start` in localcode's cache directory (the last 10 are kept). The startup update passes it over and says so. `/update` installs it anyway. A newer release installs as usual. Delete the file to have the startup update try that version again |
| The new version's output | Copied to `handoff-<pid>.log` in the cache directory, named for the process that started it. The error quotes its last 1,200 bytes |
| Old binary kept until the new one serves | macOS and Linux: `localcode.previous` beside it (`localcode-bin.previous` inside `LocalCode.app`) (a hard link, or a copy where the file system has none), removed once the new version serves. Windows: the `.old` name (or `.old.1` to `.old.9`), removed at the next start once nothing holds it |

Cache directory: `~/.cache/localcode` on Linux (`$XDG_CACHE_HOME/localcode` when set), `~/Library/Caches/localcode` on macOS, `%LocalAppData%\localcode` on Windows.

Not undone:
* The startup update in the terminal and headless on macOS and Linux. It execs into the new version, so nothing is left to see it fail.
* The settings window's install button.
* A new version that fails after it began serving.

#### The settings window

The **Updates** tab checks or installs only when a button is clicked.

| Button | What it does |
|---|---|
| **Check for updates** | Compares this build with the latest GitHub release or `update_url`. Names the source when it is not the public releases page, and marks an http source unverified on every check |
| **Download and install** | Shown only for a newer version this daemon can install. Downloads, verifies and installs: see the table under [Checking for updates](#checking-for-updates) and [What installing does, per platform](#what-installing-does-per-platform) |

* A daemon that may not install answers the check with the release page, and the button with `this localcode cannot install updates for you; download it from <source>`.
* With SSH connections or PowerShell terminals open, the first click is refused and names them; another click (or `/update`) within two minutes proceeds.
* A recorded MSI install is shown on the tab with the version, the installer's exit code and its meaning, and the log path, while its version is newer than the running one. Once the running version catches up, the record is cleared.

#### What installing does, per platform

| Install shape | What happens | Comes back on its own |
|---|---|---|
| A binary in a folder you can write (`~/.local/bin`, macOS `LocalCode.app`, the macOS and Linux tarballs) | The new binary is unpacked beside the running one, checked by running it, and renamed into place. On macOS the `localcode` command links into `LocalCode.app`, and the file inside the app is the one replaced | Yes, in the terminal: it re-executes, so the same terminal, process id and arguments come back. Browser clients reconnect. The macOS desktop window does not: start it again |
| Windows `.msi` | A helper runs `msiexec /i <msi> /qb /l*v <log>` after the localcode that asked exits | The window opens again when the installer has finished. A terminal never comes back: quit localcode to run the installer, then start it again |
| Linux `.deb`, or a binary or Windows `.zip` copy in a folder you cannot write | Downloaded and verified, with the next step to take | No |

What is downloaded:

| Platform | Asset |
|---|---|
| Windows amd64 | `localcode-x.y.z-windows-amd64.msi`, which upgrades in place |
| Windows arm64 | `localcode-x.y.z-windows-arm64.zip` (no installer; where it cannot replace itself, the panel says where the file is) |
| macOS, `LocalCode.app` and the command line | `localcode-x.y.z-darwin-universal.tar.gz`, one binary with the desktop window |
| Linux, installed from the `.deb` (`/usr/bin/localcode`) | `localcode-x.y.z-linux-<arch>.deb`, with the `sudo apt install <path>` line to run |
| Linux, under your home directory (`~/.local/bin`, or any tarball copy) | `localcode-x.y.z-linux-<arch>.tar.gz`, installed for you. See [the Linux user install](INSTALL.md#install-on-linux) |

* Downloads go to `updates` in localcode's cache directory (`%LocalAppData%\localcode\updates` on Windows).
* A download is refused when its first bytes are not the container its name promises, or its checksum or expected size does not match.
* LocalCode does not ask for a password or run a package manager.
* A daemon reached over the network is not restarted for you.

<details>
<summary>Details: the Windows MSI</summary>

* The MSI runs at basic UI with a full log beside it. Full UI needs a dialog the package does not contain.
* The asking process holds nothing when the installer runs. Another localcode still open (a second window, or a terminal) still holds its files, and the installer's own files-in-use dialog names what is open.
* A failed install shows no message box where the window comes back: the helper relaunches the window at once. The next localcode window or terminal to open says the failure once, at the end of the conversation it opens, with the version, the exit code and its meaning, and the log path.
* A message box appears only where nothing else can say it: a terminal parent, or no window binary left to come back to.
* An older MSI installs over a newer one, for every package from 0.133.0 on. Windows Installer would otherwise refuse with "a newer version is already installed". Nothing before 0.133.0 can be installed over something newer.

</details>

#### Proxies and networks that block GitHub

The update check and download use the proxy a browser on the same Windows machine uses. When api.github.com gets no answer at all, the check reads the release from github.com instead. When both fail, the message says how the request was sent and what usually fixes it.

The first source that names a proxy decides:

| Order | Source | How it is read |
|---|---|---|
| 1 | `HTTPS_PROXY`, `HTTP_PROXY`, `NO_PROXY`, either case | As Go reads them. A variable for the request's scheme decides that request, `NO_PROXY` included. `NO_PROXY` alone names exceptions to nothing and does not stop the Windows settings |
| 2 | Windows: the proxy script in Internet Options | "Automatically detect settings" (WPAD) and "Use automatic configuration script", run through WinHTTP, so a script written for browsers gives the browser's answer |
| 3 | Windows: the fixed proxy in Internet Options | "Use a proxy server", per protocol or for all, with its exceptions and "Bypass proxy server for local addresses". Used when no script answered |
| 4 | A direct connection | |

| Not supported | Instead |
|---|---|
| macOS system proxy settings | `HTTPS_PROXY`. macOS and Linux read the environment only |
| Windows integrated sign-in to a proxy (NTLM, Kerberos) | A user name and password in `HTTPS_PROXY`: `http://user:password@proxy.example.com:8080` |
| SOCKS version 4 | SOCKS5. A script's `SOCKS5` answer is used |
| The machine's WinHTTP proxy (`netsh winhttp`) | Browsers do not read it either |

**When the check fails.** The message is Go's error, then `Tried ...` naming how the request was sent, then the likely cause:

| The message says | Meaning | What to do |
|---|---|---|
| `Tried with no proxy (...)` and `did not let a direct connection to api.github.com through` | No proxy was found, and the network refused the direct connection. The parentheses say why no proxy applied | Put the proxy the browser uses in `HTTPS_PROXY` or the Windows proxy settings, or set `update_url` |
| `Tried through proxy proxy.example.com:8080 (from ...)` and `The proxy did not carry the connection` | A proxy was used, and it refused or dropped the connection | Check that it is the proxy the browser uses. `HTTPS_PROXY` overrides the Windows settings |
| `The proxy asked for a sign-in` | The proxy answered 407 | Put a user name and password in `HTTPS_PROXY`, or set `update_url` |
| `is not one this machine trusts` | `x509: certificate signed by unknown authority`, usually a proxy that inspects TLS | Install the proxy's root certificate in the system store |
| `Reading the release from github.com instead failed too` | github.com could not be read either | As for the first failure |
| `HTTPS_PROXY is not a proxy address localcode can read` | The variable is not a URL with a host. Nothing is sent, and github.com is not asked | Write it as `http://host:port`, or unset it |

The proxy is named by host and port only. A proxy variable is named and its value never printed. Credentials in a proxy URL or a proxy script's answer are never printed.

<details>
<summary>Details: proxy rules, certificates, the github.com fallback</summary>

**Proxy rules**
* Loopback addresses never go through a proxy.
* A Windows lookup is given 5 seconds. A request that waits longer goes direct and says so. Until that lookup answers, later requests to the same host go direct at once, and no second lookup starts. Each answer is kept for 5 minutes per host.
* A proxy script's answer is final, as in a browser. `DIRECT`, or an answer naming only a SOCKS version 4 proxy, sends the request direct, and the fixed proxy is not used.
* A bypass entry that is an IP address matches it in any written form: `[2001:db8::1]`, `2001:db8::1` and `2001:0db8:0:0:0:0:0:1` all match `https://[2001:db8::1]/`.
* `update_url` requests follow the same rules. An internal mirror listed in the exceptions, or answered `DIRECT` by the script, is reached directly.
* With `network.egress` enforced, a proxied request is checked against its destination and against the proxy's host. Add both to `network.egress.allow`. See [Where localcode may connect](#where-localcode-may-connect).
* Model provider requests read the environment only.

**Certificates.** On Windows and macOS, certificates are verified with the operating system's store, so a root installed there for the browser is trusted. On Linux, Go reads the system bundle, and `SSL_CERT_FILE` or `SSL_CERT_DIR` when set.

**The github.com fallback.** Tried only when api.github.com gives no HTTP answer: refused, reset, nothing within 30 seconds, a name that did not resolve, a failed TLS handshake, or a proxy that did not carry it. An HTTP status, a rate limit included, is reported as it is. A request refused by `network.egress` is not retried. A check that runs out of its caller's time is reported as that, with no network advice, and github.com is not asked.

| Step | Request | What is read |
|---|---|---|
| 1 | `GET https://github.com/<repo>/releases/latest` | The redirect's `Location`, which must be `/<repo>/releases/tag/<tag>` on github.com itself. Any other `Location` is refused. The redirect is not followed |
| 2 | `GET https://github.com/<repo>/releases/expanded_assets/<tag>` | Each `https://github.com/<repo>/releases/download/<tag>/<name>` link, and the `sha256:` digest after it and before the next link |

* A download from the fallback is checked as one from the API is: the SHA-256 must match, and the first bytes must be the container the name promises. The page gives no exact size; the SHA-256 fixes it.
* A file the page shows no SHA-256 for is not installed. The check still reports the newer version and its release page, and says why. At startup the same sentence is printed.
* Through the API, a release published before GitHub recorded digests is still installed, checked by size, and reported as unverified.
* A download stops one byte past the size the API gives, and is refused there. A file with no size, from the page or from `update_url`, is refused past 1 GiB.
* Release notes are not read from the page.

**Finding the case on Windows.** In `cmd.exe`:

| Command | Shows |
|---|---|
| `reg query "HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings" /v ProxyEnable` | Whether the fixed proxy is on (`0x1`) |
| `reg query "HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings" /v ProxyServer` | The fixed proxy |
| `reg query "HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings" /v ProxyOverride` | Its exceptions |
| `reg query "HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings" /v AutoConfigURL` | The proxy script's address |
| `netsh winhttp show proxy` | The machine's WinHTTP proxy, which localcode does not read |
| `echo %HTTPS_PROXY%` | The environment variable |
| `curl.exe -v https://api.github.com/` | Whether a direct connection to the API works. `curl.exe` does not read the Windows proxy settings |
| `curl.exe -v --proxy http://proxy.example.com:8080 https://api.github.com/` | Whether the API works through that proxy |

* Settings > Network & internet > Proxy shows "Automatically detect settings", which the registry keeps in a binary value.
* Open `https://api.github.com/` in the browser that reaches github.com. JSON there means the browser's proxy carries the API, and localcode reaches it once it uses the same proxy. A failure there means the network blocks the API host for the browser too, and the github.com fallback is the path that works.

</details>

#### Updating from somewhere other than GitHub

`update_url` in config.json replaces GitHub: one address where the current installers are published side by side, named the way localcode names them. http or https, at any host.

```json
{ "update_url": "https://bitbucket.org/acme/localcode-builds/downloads/" }
```

| Property | Value |
|---|---|
| Versions | Read from the asset names: `localcode-1.2.3-darwin-universal.tar.gz`, `localcode-1.2.3-windows-amd64.msi`, `localcode-1.2.3-linux-amd64.deb`. The highest version found wins |
| Source formats | Directory indexes, Bitbucket download listings, artifact-server JSON, git's tree listing (Bitbucket Server `raw`), direct file URLs |
| Checksum | A sibling `<filename>.sha256` in `sha256sum` format, when published: `.sha256` is added to the asset's path, and a query such as `?at=` stays. Without one, the install goes ahead with a **could not be verified** warning |
| Source shown | The panel names the source when it is not the public releases page. The TUI's `/update` reply names it too |
| Plain http | Allowed. Marked unverified on every check and every install offer, and in the `/update` reply |

**A repository on an internal Bitbucket Server.** Point at the `raw` path of the directory holding the installers, not the `browse` path:

```json
{ "update_url": "http://bitbucket.internal:7990/projects/TCAT/repos/ted-mirror/raw/LocalCode/?at=refs/heads/master" }
```

* `browse` serves a file browser drawn by JavaScript, whose links lead to other pages. A browse path downloads a page under an installer name, which is refused before it is renamed into place.
* `raw` on a directory answers with git's own tree listing (mode, type, object id, name), which is read like an index.
* The `at` query names the ref and is carried onto each file, so the download asks for the same ref.

| Situation | What you get |
|---|---|
| The URL cannot be reached | `could not reach update_url <url>: ...` |
| It answers 404, 403, ... | `update_url <url> answered 404 Not Found` |
| Nothing there looks like an installer | A message saying so, with an example filename |
| The download is a page, not an installer | Refused with the asset name, the byte count, the content type and the first bytes, pointing at an `update_url` that names a page rather than the directory |
| Neither http nor https | `update_url must be http or https (it is "<scheme>")` |

Over plain http nothing authenticates the host. Anyone on the path can choose the file that is downloaded and run as an installer, and the `.sha256` sibling travels the same connection: it catches a truncated or corrupted download, not a substituted one. This is stated rather than enforced, because the mirror's operator knows what their network is.

GitHub assets are checked against their published SHA-256.

## Known limitations

| Limitation | Affects | Workaround |
|---|---|---|
| A long conversation loads its end first | Web UI, desktop window | **Load the whole conversation** at the top of the transcript |
| A dead MCP server gets one reconnect, on the next tool call. If that fails, later calls to it keep failing; nothing retries on its own, and the health poller does not re-dial a server it has given up on | MCP tools | `/reset-mcp <server>` reconnects that server alone. `/reset-mcp` reconnects every server, for every conversation |
| An MCP server's light changes only when a dial ends. While a tool call reconnects a server, the light keeps its last state. During `/reset-mcp <server>` a health check can show it disconnected until the dial ends | MCP panel | Wait for the dial to end |
| No auth token. Anyone who can reach the `--listen` address gets the whole API, shell execution included. Requests a web page could make are refused, but a program on the machine is not a web page | A daemon listening beyond loopback | Listen on loopback and use an SSH tunnel: see [Remote daemon over an SSH tunnel](#remote-daemon-over-an-ssh-tunnel) |
| Shell fallback on Windows. Unless [`shell`](#naming-the-shell) names a program, the bash tool uses `sh` on PATH, then Git for Windows' `bash.exe` under `%ProgramFiles%`, `%ProgramFiles(x86)%` or `%LocalAppData%\Programs`, then `%ComSpec%` (`cmd` when unset) with `/c`. Under `cmd`, bash-only syntax fails; the bash tool's description tells the model so | Windows | Install Git for Windows, or set `shell` |
| No desktop window on Linux. It would link a native webview through CGo, which on Linux means WebKitGTK and a build per distribution. The `.deb` and the Linux tarballs carry the `localcode` binary only | Linux | The Web UI in a browser, or the TUI. Both work there, as does the daemon |
| Scheduled tasks run only while localcode runs. Nothing wakes the machine, and a missed moment is not run late | Scheduled and repeating tasks | Keep localcode running at the booked time. A repeat goes on at its next run |
| No monthly repeats, and nothing more often than once a minute | Repeating tasks | A weekly rule (`매주 월요일 9시`) or a day interval (`every 30 days 9am`) |
| A Windows MSI update never brings a terminal back | Windows, `localcode.exe` in a terminal | Quit localcode to run the installer, then start it again. `/update` hands over from the zip and keeps the terminal |
| The update check reads no macOS system proxy, and signs in to no proxy with NTLM or Kerberos | Update check behind a proxy | `HTTPS_PROXY`, with a user name and password if the proxy asks; or `update_url` |
| Debug log files are never removed | `/debug-log` | Delete `localcode-debug-*.log` from the workspace yourself |

## Files and environment

Everything localcode writes for you, and the environment variables it reads. `~` is the home directory (`%USERPROFILE%` on Windows). The cache directory is `~/Library/Caches/localcode` on macOS, `$XDG_CACHE_HOME/localcode` or `~/.cache/localcode` on Linux, and `%LOCALAPPDATA%\localcode` on Windows.

### Files localcode keeps

| Path | What | Kept for |
|---|---|---|
| `~/.localcode/config.json` | Global config. Switches and **Always allow** write to it in place, comments kept. | Until you change it |
| `<start directory>/.localcode/config.json` | Project config, read from the directory the daemon started in | Until you change it |
| `~/.localcode/credentials.json` | The key `localcode login anthropic` stored (mode 0600) | Until you change it |
| `~/.localcode/sessions/<id>.jsonl`, `<id>.meta.json` | Conversations, with their schedule bookings (files 0600, directory 0700) | Until the conversation is deleted. A repeating schedule keeps its last 10 run transcripts unless told otherwise. |
| `~/.localcode/sessions/<id>.checkpoints/` | Copies of files as they were, for `/rewind`. A file over 8 MiB is recorded, not copied. | Removed with the conversation |
| `~/.localcode/sessions/groups.json` | Session groups and their order | Until changed |
| `~/.localcode/uploads/<session>/<file>` | Files dropped on the prompt box (32 MB each) | Removed with the conversation once no remaining conversation's log mentions its session id. The files of a conversation deleted before v0.191.0 stay; delete them by hand. |
| `~/.localcode/memory/` | Notes about you | 60 notes of 4 KB; the archive keeps 300 copies |
| `~/.localcode/projects/<slug>/memory/` | Notes about one project | 150 notes; a note unused for 90 days and 30 conversations moves to the archive (`memory_retire_days`) |
| `~/.localcode/trace/localcode-YYYY-MM-DD.jsonl` | Smart Agent turn log (mode 0644) | 30 days (`trace_max_age_days`); optional size cap `trace_max_total_mb`; today's file is never removed |
| `~/.localcode/manifests/manifests-YYYY-MM-DD.jsonl` | Prompt manifests | The same two limits, applied separately |
| `~/.localcode/doctor/<model>.json` | `/llm-doctor` baseline and last run | One file per model |
| `~/.localcode/mcp-pins.json` | Fingerprints of each MCP server's tools | One entry per server |
| `~/.localcode/browser/` | The browser's profile, copied from Chrome or Edge, logins included (mode 0700) | Replaced on the next copy |
| `~/.localcode/restore/browser/`, `restore/ssh/` | Tabs and terminals to open again after a restart | Rewritten as they change |
| `~/.localcode/ssh/known_hosts` | Host keys accepted in the SSH panel | Until changed |
| `~/.localcode/workflows/*.json`, `<workspace>/.localcode/workflows/` | Saved orchestration plans; the project copy wins | Until deleted |
| `~/.localcode/window-state.json` | Desktop window: zoom, panel widths, panels per conversation, folded groups, faces and text size | Until changed |
| `~/.localcode/window-port` | The desktop window's last port | One line |
| `<workspace>/.localcode/snapshots/` | Browser and remote desktop snapshots (`~/.localcode/snapshots/` without a workspace) | 30 days (`snapshot_max_age_days`), swept at start and daily |
| `~/.localcode/snapshots/apps/<session>/` | Pictures of connected apps (mode 0600) | Removed with the conversation; swept after `snapshot_max_age_days` |
| `<workspace>/localcode-debug-<time>.log` | `/debug-log` output | Not removed. The copy of each request body stops at 32 MB. |
| `<workspace>/session-<last 8 characters of the id>.md` | `/export` with no path | Yours |
| cache `updates/` | Downloaded installers, their `.sha256`, install records and MSI logs | Not pruned |
| cache `did-not-start` | Versions that did not start here and were undone. An update at startup passes them over; `/update` still installs one. | The last 10 |
| cache `handoff-<pid>.log` | What the new version printed while taking over from an old one | Not pruned |
| `%LOCALAPPDATA%\localcode\gui-frame.log` | Windows desktop window diagnostics | Replaced on each launch |
| `~/.aws/config`, `~/.aws/sso/cache/` | Written by `localcode login bedrock` | AWS's own rules |

**Read, never written:** `~/.ssh/config`, `~/.ssh/known_hosts` and keys, `/etc/ssh` (`%ProgramData%\ssh` on Windows), the Chrome or Edge profile it copies from, `./.mcp.json` and `~/.claude.json` (by `localcode mcp import-claude`), skills, commands and rules (see [Where skills, commands and global rules are read from](#where-skills-commands-and-global-rules-are-read-from)).

### Environment variables

| Variable | Used for |
|---|---|
| Any, through `{env:NAME}` or `{env:NAME:-fallback}` in config.json | Keys, URLs, headers, model ids. `ANTHROPIC_API_KEY` is read only this way: the `anthropic` provider does not read it by itself. See [Values from the environment](#values-from-the-environment-envname). |
| `HTTPS_PROXY`, `HTTP_PROXY`, `NO_PROXY` (either case) | Model providers, remote MCP servers and the update check. On Windows the update check also uses the system proxy. |
| `AWS_PROFILE`, `AWS_REGION`, `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, `AWS_SESSION_TOKEN`, `AWS_CA_BUNDLE`, `AWS_CONFIG_FILE` | Bedrock, when the provider's `profile` or `region` is not set |
| `SSL_CERT_FILE`, `SSL_CERT_DIR` | TLS roots on Linux |
| `XDG_CONFIG_HOME` | opencode's global directory for skills and commands; the Linux Chrome profile to copy |
| `XDG_CACHE_HOME` | The Linux cache directory |
| `SSH_AUTH_SOCK`, `LANG`, `LC_*`, `USER` or `USERNAME` | SSH: the agent, the locale sent to the server, the default login user |
| `LOCALCODE_TITLEBAR=1` | Windows desktop window: the standard title bar instead of the page's own |
| `LOCALCODE_TAKEOVER`, `LOCALCODE_MSI_HELPER`, `LOCALCODE_MSI_PARENT`, `LOCALCODE_RDP_HOST`, `LOCALCODE_DIALOG_*` | Set by localcode for its own child processes. Do not set them. |

## Changes from earlier versions

Behaviour that changed in a way an upgrade can notice. The full record is [CHANGELOG.md](CHANGELOG.md).

| Version | Change | See |
|---|---|---|
| v0.194.0 | A desktop window that hides or shows a panel changes that panel of the conversation, and no other. Before, it wrote every panel of the conversation as its own screen showed them, and with the same conversation in two windows the window that wrote last decided all of them. | [Settings](#settings) |
| v0.189.0 | A clock with a leading zero (`09:00`, `09시`) is the 24-hour clock. Before, `every day at 09:00` booked in the afternoon ran at 21:00. | [Scheduled tasks](#scheduled-tasks) |
| v0.189.0 | Permission keys such as `mcp__github__*` and `mcp__*` decide the MCP tools they match. Before, they were accepted and ignored. | [Fine grained permission rules](#fine-grained-permission-rules) |
| v0.189.0 | An `auto_delegate` block with no agent starts and delegates nothing. Before, it stopped the next start. | [Auto delegation](#auto-delegation) |
| v0.189.0 | `general-purpose` is always in the agent list, and a conversation can switch back to it. | [Switching models](#switching-models) |
| v0.188.1 | The remote desktop panel shows the desktop in the desktop window. Before, it was black once signed in. | [Remote desktop](#remote-desktop) |
| v0.184.0 | Find in the TUI on **Ctrl+F**. | [Finding a word in the conversation](#finding-a-word-in-the-conversation) |
| v0.184.0 | The Web UI context bar beside the percentage. | [Context window management](#context-window-management) |
| v0.184.0 | A `write_file` that replaced a file shows the changed lines; the session log keeps the old text for that diff. | [What the transcript shows](#what-the-transcript-shows) |
| v0.182.0 | A change to a config.json without comments edits it in place. Before, the file was rewritten whole with its keys sorted. | [Comments: the file is JSONC](#comments-the-file-is-jsonc) |
| v0.179.0 | A key is added to a config.json with comments. Before, the change was refused and a switch set in the settings window was off after a restart. | [Comments: the file is JSONC](#comments-the-file-is-jsonc) |
| v0.179.0 | The desktop window keeps its settings in `~/.localcode/window-state.json`. Before, a window on a new port started at the defaults. The first start copies the old settings across. | [Settings](#settings) |
| v0.169.3 | Rules for a subject containing `*` or `?` are written with `literal`. Older rules stay globs: review them. | [What each pattern matches](#what-each-pattern-matches) |
| v0.169.0 | A run stopped at the 32-turn ceiling by v0.169.0 is recognised by the last line of its report. | [Resuming a run](#resuming-a-run) |
| v0.154.0 | opencode files are read only when `include` lists them. Before, `~/.config/opencode/opencode.json`, `OPENCODE_CONFIG` and `<project>/opencode.json` were read on every start. | [Reading a config written for opencode or Claude Code](#reading-a-config-written-for-opencode-or-claude-code) |
| v0.130.0 | `update_url` accepts http at any host. Before, http only to private addresses. | [Updating from somewhere other than GitHub](#updating-from-somewhere-other-than-github) |
| v0.117.0 | The model can change without switching agent (`/model <profile>`). | [Switching models](#switching-models) |
