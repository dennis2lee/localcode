# Usage

LocalCode supports interactive TUI, Web UI, desktop, daemon, and one-shot CLI workflows. Start with `localcode` for local interactive use. Use `localcode run` for scripts and `--server` for an existing daemon.

| Goal | Command |
|---|---|
| Start a local daemon and TUI | `localcode` |
| Open the Web UI | Run `localcode`, then open `http://127.0.0.1:4096` |
| Run one prompt and exit | `localcode run "<prompt>"` |
| Start a daemon without a TUI | `localcode --headless` |
| Connect a TUI to an existing daemon | `localcode --server <url>` |
| Open the desktop window | `localcode-gui`. Releases ship it only in the Windows MSI. On macOS it is a `-tags gui` source build. Linux has no desktop window. |

## Contents

| Part | Sections |
|---|---|
| [1. Getting started](#part-1-getting-started) | [Terms](#terms), [First session](#first-session), [Run modes](#run-modes), [One prompt, no window](#one-prompt-no-window-localcode-run), [Desktop window](#desktop-window-experimental), [Remote daemon over an SSH tunnel](#remote-daemon-over-an-ssh-tunnel) |
| [2. Configuration](#part-2-configuration) | [Config file (config.json)](#config-file-configjson), [Managing MCP servers](#managing-mcp-servers-with-localcode-mcp), [Permission rules](#fine-grained-permission-rules), [Answering a permission prompt](#answering-a-permission-prompt-once-this-session-or-always), [Permission settings panel](#viewing-and-changing-permission-settings-without-waiting-for-a-prompt), [Switching the workspace directory](#switching-the-workspace-directory), [Hooks](#hooks), [Authenticating with localcode login](#authenticating-with-localcode-login) |
| [3. Project context](#part-3-project-context) | [Skills](#skills), [Where skills, commands and rules are read from](#where-skills-commands-and-global-rules-are-read-from), [AGENTS.md](#agentsmd-project-rules), [Per-model formatting notes](#per-model-formatting-notes), [Auto memory](#auto-memory) |
| [4. Commands and screen controls](#part-4-commands-and-screen-controls) | [What stop reaches](#what-stop-reaches), [Screen controls](#screen-controls), [Running a skill](#running-a-skill), [/init](#init), [Custom commands](#custom-commands), [Shell escape](#shell-escape), [/tasks](#tasks), [/memory](#memory), [/config](#config), [/compact](#compact), [/clear](#clear), [/rewind](#rewind), [Sampling](#sampling-temperature-top_p-top_k), [/review](#review), [/redo](#redo), [/model-invocable](#model-invocable), [/usage totals](#usage-totals), [/export](#export), [/mcps](#mcps), [What the transcript shows](#what-the-transcript-shows), [Where localcode may connect](#where-localcode-may-connect), [What a session log holds](#what-a-session-log-holds-and-who-can-read-it), [/llm-doctor](#llm-doctor), [/context](#context), [The switches](#the-switches), [Other local commands](#other-local-commands) |
| [5. Sessions](#part-5-sessions) | [Switching sessions](#switching-sessions), [Archive](#archiving-a-conversation), [Referring to another conversation](#referring-to-another-conversation-with-name), [Rename and delete](#renaming-and-deleting-sessions), [Context window](#context-window-management), [Session logs](#session-logs), [Restart recovery](#daemon-restart-and-session-recovery) |
| [6. Web UI](#part-6-web-ui) | [Resizing and hiding the panels](#resizing-and-hiding-the-side-panels), [Left panel: sessions](#left-panel-sessions), [Right panel](#right-panel), [Drag and drop attach](#drag-and-drop-file-attach), [Pasting an image](#pasting-an-image), [Status bar](#status-bar-under-the-prompt), [Settings](#settings), [Switching agents with Tab](#switching-agents-with-tab), [Markdown rendering](#model-output-renders-as-markdown), [Watching a long turn](#watching-a-long-turn), [Redirecting a turn](#redirecting-a-turn-while-it-runs) |
| [7. Agents and automation](#part-7-agents-and-automation) | [Available tools](#available-tools), [Combining agents](#combining-agents), [Orchestration](#orchestration), [Smart Agent](#smart-agent), [Browser](#browser), [SSH](#ssh), [Leaving the project](#leaving-the-project), [Plan mode](#plan-mode), [Auto delegation](#auto-delegation), [Debate](#debate), [Effort](#effort), [Zoom and what a reload keeps](#zoom-and-what-a-reload-keeps), [Debug log](#debug-log), [Scheduled tasks](#scheduled-tasks), [Repeating tasks](#repeating-tasks), [Background tasks](#background-tasks), [Switching models](#switching-models), [Python on Windows](#python-on-windows), [Local LLMs](#attaching-a-local-llm), [Checking for updates](#checking-for-updates) |
| [Known limitations](#known-limitations) | |

## Part 1. Getting started

Default operation: one local daemon, one attached TUI, and a Web UI on the same sessions. Other modes cover scripts, remote daemons, and the experimental desktop window.

### Terms

| Term | Meaning |
|---|---|
| Provider | A connection to a model service: `anthropic`, `bedrock` or `openai-compat`. Set under `providers`. |
| Profile | One model on one provider, with its limits such as `max_tokens` and `context_window`. Set under `profiles`. |
| `default_profile` | The profile a conversation uses when its agent names none. |
| Agent | A role: a prompt, a tool list and a profile. Set under `agents`. `general-purpose` is the default agent. It has every tool and needs no entry. |
| Smart Agent | An optional way of working for the session's own model: a work order, plan tools and fallback profiles. Off by default. It delegates nothing. See [Smart Agent](#smart-agent). |
| Orchestrate | Optional delegation to other agents, including six built-in specialist sub-agents. Off by default. See [Orchestration](#orchestration). |
| Skill | A `SKILL.md` file. The model sees its name and description, and loads the body on demand. See [Skills](#skills). |

### First session

Run `localcode` in the project directory. The TUI opens in the terminal. The Web UI is at `http://127.0.0.1:4096` on the same sessions. When that port is taken, the startup output names the address used instead.

| Action | TUI | Web UI |
|---|---|---|
| Send a message | **Enter** | **Enter** |
| Answer a permission prompt | `y` allow once, `s` allow for session, `a` always allow when offered, `n` deny. The prompt box must be empty. | The buttons in the dialog |
| Stop the running turn | **Esc** | **Esc** |
| List commands | `/help` | `/help` |
| Quit | **Ctrl+C** on an empty prompt, or `exit`, `quit`, `:q`, `/exit`, `/quit`, `/q` | Close the tab |

### Run modes

```bash
localcode --agent general-purpose
```

| Flag | Default | Meaning |
|---|---|---|
| `--config <path>` | none | Use only this file, and the files its `include` lists, as config. Without it, `~/.localcode/config.json` and `./.localcode/config.json` are merged, with the project file winning. |
| `--agent <name>` | `general-purpose` | Which model profile to use, resolved through the `agents` map in config |
| `--listen <host:port>` | `127.0.0.1:4096` | Address the daemon binds. The Web UI is served here too. See [When the port is already taken](#when-the-port-is-already-taken). |
| `--server <url>` | none | Do not start a local daemon. Attach the TUI to an already running daemon, which may be remote. |
| `--headless` | `false` | Run the daemon alone with no TUI, exposing the HTTP API and Web UI |
| `--gui` | on for a `-tags gui` build, off otherwise | Open the native desktop window instead of the TUI. `--gui=false` forces the TUI on a build that has the window. |
| `-version`, `--version` | `false` | Print the build version and exit |

Subcommands: `run`, `login`, `check-jwt-key`, `mcp`, `version`. `localcode version` is equivalent to `-version`.

### One prompt, no window: `localcode run`

`localcode run` answers one prompt and exits. It is intended for scripts, pipes, and benchmarks.

```
localcode run "what does this repo do?"
echo "summarise the last commit" | localcode run
localcode run --format json --bare --model qwen3:32b "fix the failing test"
```

Default execution characteristics:

* In-process execution with no bound port
* In-memory conversation removed at process exit
* No files under `~/.localcode/sessions`
* No session-list entry

| Flag | Default | What it does |
|---|---|---|
| `--format` | `text` | `text` streams the answer as it arrives; `json` prints one object at the end; `stream-json` prints one event per line, the same events every other client reads. The `json` object's `usage` is the whole run: `input_tokens`, `output_tokens`, `cache_read_tokens`, `cache_write_tokens`, `cache_read_or_write_tokens` and `calls`, summed over every model call it made, a sub-agent's and an automatic compaction's included |
| `--agent <name>` | `general-purpose` | Which agent answers. The default `general-purpose` needs no entry under `agents` and runs on `default_profile`. Any other name must be declared under `agents`, or the run stops with an error. `default_agent` is not read. |
| `--profile <name>` | the agent's own | Which model profile to use |
| `--model <id>` | the profile's own | Override the model id inside that profile |
| `--bare` | `false` | Load nothing but the base prompt |
| `--skip-permissions` | `false` | Run tools without asking |
| `--timeout <duration>` | none | Give up after this long, e.g. `90s` |
| `--config <path>` | none | Same as the top-level flag |
| `--session` | `false` | Keep the conversation so it can be continued in the TUI or Web UI. Prints its id on stderr |
| `--server <url>` | none | Daemon to run a kept conversation through. Only meaningful with `--session` |
| `--listen <host:port>` | `127.0.0.1:4096` | Where to look for a running daemon, for `--session` |

The prompt may be an argument or stdin. Use stdin for prompts that contain newlines or quotes.

| Behavior | Detail |
|---|---|
| `--bare` | Loads only the base system prompt, workspace, and tools. Excludes `AGENTS.md`, `CLAUDE.md`, skills, memory and the memory tools, custom commands, and hooks. Creates no memory directory. Suitable for controlled comparisons. |
| Permission request | Refused immediately because no interactive client can answer it. `--skip-permissions` is equivalent to `/permission-skip-all` for the run. |
| Failure | Non-zero exit status. JSON output includes an `error` field. |
| Smart Agent | Supports the work-order prompt, `update_plan`, fallback, cache markers and credential-path checks when `smart_agent` is enabled. The turn log is not written, and `ask_user` is not offered. |
| Orchestration | The six specialists plus `Task`, `TaskBackground` and `TaskCollect` when `orchestrate` is enabled. The `Orchestrate` tool is available too, but every plan requires permission, and there is nobody here to ask. Without one of the following settings the tool is not offered at all, so the model does not orchestrate rather than being refused after planning. |

```
localcode run --skip-permissions "..."
```

```json
"permission": { "Orchestrate": "allow" }
```

`Task` delegation remains available. Each delegated session applies its own tool permissions.

Unavailable tools:

* `Schedule`: the process exits before scheduled execution
* `session_read`: no other conversation is available
* Debate: requires an interactive conversation
* `ask_user`: nobody is present to answer
* MCP tools: a turn `localcode run` builds itself does not start or connect MCP servers, with or without `--bare`. A `--session` turn routed to a running daemon uses the daemon's MCP tools.

The process waits for outstanding background tasks before exit. The wait is reported on stderr and remains subject to `--timeout`.

`--session` preserves the conversation:

| Daemon state | Where it runs | When it appears |
|---|---|---|
| A daemon is listening | On the daemon | Immediately, in the TUI and Web UI |
| Nothing is listening | Here, written to disk | Next time a daemon starts |

The daemon reads the session directory only at startup. Routing a kept session through a running daemon provides immediate visibility and avoids concurrent writers.

`--bare`, `--profile`, `--model`, and `--skip-permissions` apply to the local `run` process. When any of these flags is combined with `--session`, the turn runs locally even if a daemon is available. The command reports this choice.

Common commands:

| Command | What it does |
|---|---|
| `localcode` | Starts a local daemon and attaches the TUI. Open `http://127.0.0.1:4096` in a browser to use the Web UI on the same sessions at the same time. |
| `localcode --headless --listen 0.0.0.0:4096` | Daemon only. Meant for a remote server. |
| `localcode --server http://host:4096` | TUI only, attached to an existing daemon. |
| `localcode-gui` | Experimental native desktop window. Built with `-tags gui`. Releases ship it only in the Windows MSI. On macOS it is a source build. See [Desktop window](#desktop-window-experimental). |

#### When the port is already taken

`localcode` needs the `--listen` address for its daemon. Address conflicts are handled as follows:

| What holds the address | What happens |
|---|---|
| A localcode daemon in the same directory | Attach the TUI and use that daemon's sessions. |
| A localcode daemon in another directory, implicit default address | Start a new daemon on a free port and report both workspaces. |
| A localcode daemon in another directory, explicit `--listen` | Return an error naming both directories. Run from that directory or choose another address. |
| Another process, implicit default address | Bind a free port and report the Web UI address. |
| Another process, explicit `--listen` | Return an error. Stop the process or choose another address. |

Workspace matching uses resolved physical paths. A symlink and its target count as the same directory, including `/tmp` and `/private/tmp` on macOS.

Before attachment, the TUI verifies `GET /api/version` and `GET /api/workspace`. A non-localcode server is treated as another process. A localcode server that does not report its workspace is treated as a different workspace.

The desktop window uses an OS-assigned private port and does not have this conflict.

### Desktop window (experimental)

The desktop build runs the Web UI in a native window on a private loopback port.

```bash
./localcode-gui
```

A `-tags gui` build enables GUI mode by default. Use `--gui=false` for the TUI. The native views are WKWebView on macOS and WebView2 on Windows.

Startup behavior:

* Immediate startup screen with current phase and MCP server name
* Lazy AWS configuration and credential loading on the first Bedrock request
* Persistent error screen on startup failure
* No console output requirement for `localcode-gui.exe`

Platform support:

| Platform | Support and build |
|---|---|
| macOS | `make dist-mac-gui` builds universal `LocalCode.app`. `make gui-mac` builds `localcode-gui`. WKWebView is part of macOS. |
| Windows | `.github/workflows/gui-windows.yml` builds `localcode-gui.exe` on Windows. The MSI installs it with `localcode.exe`, adds a **LocalCode (Desktop)** shortcut, and runs the WebView2 Evergreen Bootstrapper when needed. Missing network access, an existing runtime, or a non-reinstalled bootstrapper does not fail installation. |
| Linux | No desktop build. `--gui` returns an error. Use the browser Web UI. WebKitGTK would require a distribution-specific CGo build. |

`localcode-gui.exe` is linked with `-H windowsgui`. Launching it from `cmd` returns the prompt immediately and Explorer shows no console window. Run console-only subcommands such as `version`, `mcp`, and `login` through `localcode.exe`.

Window chrome:

| Platform | Behavior |
|---|---|
| macOS | Transparent native title bar with hidden title text. Native drag and window controls remain available. |
| Windows | Frameless window with a 28px drag area, six-pixel resize edges, double-click maximize, and page-provided window buttons. Alt+F4 and taskbar Close remain available. |

Links in the window:

| Platform | Behavior |
|---|---|
| Windows | A link a model writes (and any other request for a new window) opens in the system's default browser, the one chosen under Default apps for `http` and `https`. Only `http` and `https` addresses are handed over. Anything else is dropped without opening a window. |
| macOS, Linux | A click on a web link (left or middle button) opens it in the system's default browser, through `open` on macOS and `xdg-open` on Linux. The window has no new-window request to answer there: without one, WKWebView and WebKitGTK did nothing with a click on a link the model wrote. The page sends the click to the window instead, and the window holds the address to the same rules as Windows. |

On every platform only `http` and `https` addresses are handed over. On Windows a dropped link shows nothing in the window. An address is dropped when it is empty, longer than 8192 bytes, not `http` or `https`, without a host, or when it contains a space, a control character, a double quote, `<` or `>`. A `%` that does not start an escape (`/50%off`) is not a reason to drop an address: it is handed over as `%25`, which the Windows shell can open and which a server reads the same way. `gui-frame.log` records the rule that dropped it and the scheme, never the rest of the address.

Windows asks the default browser through the shell, the same way any other program does, so changing the default browser changes where links open without restarting the window. When the hook cannot be installed, the window falls back to the earlier behavior (an Edge-engine popup) and `%LOCALAPPDATA%\localcode\gui-frame.log` says why.

Build an MSI containing the GUI with `make dist-msi VERSION=x.y.z GUI_EXE=path/to/localcode-gui.exe`.

Windows writes `%LOCALAPPDATA%\localcode\gui-frame.log` on every launch. The file records frame removal, window-style changes, drag or resize messages, whether the new-window hook was installed, and links that were dropped or failed to open. It is replaced on each launch.

For Windows frame, drag, resize, or button problems, enable the standard title bar:

```
set LOCALCODE_TITLEBAR=1
localcode-gui.exe
```

The unsigned macOS `.app` requires right-click and **Open** on first launch. A non-GUI build accepts `--gui` and returns a clear error; GUI mode remains disabled by default. Other run modes are unchanged.

Click the workspace path at the top of the window to open the OS folder picker. See [Switching the workspace directory](#switching-the-workspace-directory).

### Remote daemon over an SSH tunnel

```bash
# on the Linux server
localcode --headless --listen 127.0.0.1:4096

# on your laptop
ssh -L 4096:127.0.0.1:4096 linux-box
localcode --server http://localhost:4096   # terminal
# or open http://localhost:4096 in a browser
```

> Binding `0.0.0.0` exposes an arbitrary code execution API, since the bash tool is part of it. There is no auth token yet. Always reach the daemon over loopback plus an SSH tunnel, and never bind it directly to an untrusted network.

The daemon refuses requests that a web page in your browser could make: a page from another site or another port, and a page on a name pointed at this machine. It answers `403` with the reason. Names it answers to: an address, `localhost`, a name under `.localhost`, this machine's own name (with or without `.local`), and the host in `--listen`. To reach it by another name, start it with `--listen <name>:<port>`. The rules are in [docs/API.md](API.md#read-this-first-no-auth-no-stability).

The full route list lives in [docs/API.md](API.md): method and path, inputs, answers, and errors for all 67 routes, plus the event stream.

## Part 2. Configuration

Configuration uses a global file plus an optional project override. Use `config.example.json` as the complete reference. Runtime controls can change selected settings without a restart.

### Config file (config.json)

| Scope | Path | Precedence |
|---|---|---|
| Global | `~/.localcode/config.json` | Base settings |
| Project | `<project>/.localcode/config.json` | Overrides global settings |

A minimal config names one provider, one profile, and `default_profile`. Run [`localcode login anthropic`](#localcode-login-anthropic) first, so the key is stored outside the file.

```json
{
  "providers": { "anthropic": { "type": "anthropic" } },
  "profiles":  { "main": { "provider": "anthropic", "model": "claude-sonnet-4-6" } },
  "default_profile": "main"
}
```

The larger example below shows several providers, agents, and an MCP server together.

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
| `config.example.json` | Complete key reference plus a working setup with three providers, three `smart-*` profiles, Smart Agent, and six specialist definitions for when orchestration is on. |

#### Comments: the file is JSONC

Supported JSONC syntax:

* `//` line comments
* `/* */` block comments
* Trailing commas before `}` or `]`
* Literal `//` inside strings, including `https://example.com/v1`

LocalCode writes a change into the file in place, with or without comments in it. Only the changed value is replaced. Comments, indentation, key order and unrelated bytes survive. The changed value is written with two-space indentation.

* A key the file does not have yet is added at the end of the top-level object, on its own line. It goes after the last member and after any comments that follow it, so no existing comment moves.
* A trailing comma after the last member is kept as the file's style.
* Inside a section LocalCode writes (`mcp_servers`, `permission`), the entries keep their order and a new entry goes last.
* A change that removes a top-level key cannot be written in place. `localcode mcp` makes such a change when it moves `mcp` or `mcpServers` to `mcp_servers`, or when it removes the last server. A file with comments is refused, with a message to edit it by hand. A file with no comments is rewritten whole, in its own key order, with two-space indentation.

Before v0.179.0 LocalCode refused to add a key to a commented file, and a switch turned on in the settings window was off again after a restart. Before v0.182.0 every change to a file with no comments rewrote it whole, with its keys sorted alphabetically.

#### Values from the environment: `{env:NAME}`

Any string value may include an environment placeholder. The syntax is compatible with opencode.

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

| Form | Meaning |
|---|---|
| `{env:NAME}` | Required. The variable must be set and non-empty, or the config does not load. |
| `{env:NAME:-fallback}` | Optional. The text after `:-` is used when the variable is unset or empty. |

Rules:

* Valid in every string, including URLs, model IDs, MCP environments, and headers
* Multiple placeholders and embedded placeholders supported
* Missing required variable reported with its field and source file
* Placeholder retained on disk during LocalCode updates
* Invalid placeholder-like text such as `{envelope}` or `{env: something}` left unchanged

Use placeholders for portable configuration without embedded secrets. [`localcode login`](#authenticating-with-localcode-login) stores Anthropic and Bedrock credentials outside config.json.

#### Reading a config written for opencode or Claude Code

localcode reads two config files by default, `~/.localcode/config.json` and the project's `.localcode/config.json`. It reads no file written for another program unless one of those two lists it under `include`.

| File | Read |
|---|---|
| `~/.localcode/config.json` | Always |
| `<project>/.localcode/config.json` | Always, laid over the global file |
| Any other file | Only when `include` in one of the two files above lists it |

Before v0.154.0 localcode also read `~/.config/opencode/opencode.json`, the file `OPENCODE_CONFIG` names, and `<project>/opencode.json` on every start, and no setting turned that off. It no longer does. To keep reading them, list them in `~/.localcode/config.json`:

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

Each entry is a path:

| Entry | Meaning |
|---|---|
| `~/x.json` | `x.json` in the home directory |
| `../opencode.json` | Relative to the directory of the file that lists it, wherever localcode was started |
| `/etc/shared.json`, `C:\shared.json` | That file |
| `{env:OPENCODE_CONFIG:-}` | The file the variable names, and nothing when it is not set |

An entry that is empty after `{env:}` is replaced is skipped without a message. An entry is the exact file: `opencode.json` and `opencode.jsonc` are different entries.

The files are read in the order listed. Each is laid over the one before it, and all of them sit under the file that lists them. A project file's list sits over the home file's list and under the project file itself. That is the guarantee worth stating plainly: **nothing read from a listed file can change what your config.json already said.** Everything localcode writes (always allow, `/smart-agent`, `localcode mcp add`) still goes to `~/.localcode/config.json`, and listed files are only ever read.

A listed file that is missing, cannot be parsed, or holds a key localcode cannot honour is named on stderr and left out, and localcode starts without it. A listed file's own `include` is not followed, so the list in your config.json is the one place that shows what was read. `--config <file>` reads that file and the files it lists, and nothing else.

The merged result is checked as a whole, because a listed file may lean on a provider that another file defines. A listed file that makes the result invalid, such as a profile naming a provider nothing defines, stops localcode, and the error names the profile and the files read from `include`.

A `default_profile`, an agent's `profile` or a `fallback` that names an `opencode:` profile stops localcode while no listed file defines that profile. The error says that an opencode file is read only when it is listed.

Claude Code keeps MCP servers under `mcpServers` in `.mcp.json` and in `~/.claude.json`. List either file and the servers arrive, because localcode accepts `mcpServers` as a spelling of `mcp_servers`. Other keys in those files are ignored. `~/.claude/settings.json` is written in another shape and is not meant to be listed. `localcode mcp import-claude` copies the servers into your config.json instead of listing the file.

opencode's spellings also work written directly into a localcode `config.json`: `mcp` (and Claude Code's `mcpServers`) for `mcp_servers`, `tools` for `permission`, `autoupdate` for `auto_update`, `compaction.auto` for `auto_compact_enabled`, `provider` for `providers`, `agent` for `agents`, and `model` as one `provider/model` string. A `model` is split at its first slash, the left half naming a provider the same file defines. localcode never reaches a model catalogue, so a provider it has not been given an endpoint and a credential for is refused by name rather than guessed at. `localcode mcp add` and `localcode mcp remove` treat `mcp` and `mcpServers` as `mcp_servers` and write the servers back under `mcp_servers`. A file with comments in it is refused for that change, with a message to edit it by hand.

What localcode cannot honour it refuses, naming the key and saying what will not happen — `lsp`, `formatter`, `plugin`, `server`, `share` and the rest. What changes nothing it accepts and names on stderr. A file that is half obeyed should say which half.

One thing a `tools` block does that is worth knowing before you write one. opencode has two vocabularies for tool names: in a `permission` block `edit` means every file modification and there is no `write` key, while in a `tools` block `write` and `edit` are separate tools. localcode keeps them apart — `"tools": {"write": false}` takes away `write_file` and leaves `edit` — with one seam: a tools entry becomes a permission rule, so `"tools": {"edit": false}` takes away `write_file` as well, because that is what `edit` means where the rule ends up. It is the stricter reading of the two, and it is the only one available while both land in the same block.

Whose file it is decides what a refusal does. A key localcode cannot honour in **your own** `config.json`, or in a file you named with `--config`, stops it starting: you wrote that for localcode, and finding out at startup beats finding out from behaviour. The same key in a **listed** file is said out loud and that file is set aside: it was written for another program, and another program's config is not a reason this one cannot start.

Two limits worth knowing. A provider's `whitelist` or `blacklist`, and `enabled_providers` / `disabled_providers`, are checked against the profiles in the same file: a profile added by a *different* file is not checked against them, because by then the lists are gone. And an agent that carries a `temperature` or `top_p` but no `model` has nothing to attach them to, since each file is read on its own and the default it would inherit may be in another one; the agent still runs on the default profile, and the settings that could not be applied are named on stderr.

#### Top level fields

| Field | Meaning |
|---|---|
| `providers` | Model backend connection details. `type` is `bedrock`, `anthropic`, or `openai-compat`. Bedrock AWS configuration is loaded lazily on its first request. Opencode spelling `provider` is also accepted. |
| `profiles` | A named provider and model pairing. `max_tokens`, `temperature`, `context_window` and `keep_going` are optional. |
| `agents` | Maps an agent name to a profile. `--agent` resolves through this. An unknown name falls back to `default_profile`. Opencode spelling `agent` (and deprecated `mode`) is also accepted. |
| `default_agent` | Default agent role when `--agent` is omitted. An explicitly passed `--agent` flag overrides it. Must resolve to an entry in `agents`, or `general-purpose`. `localcode run` does not read it. See [Default agent](#default-agent). |
| `instructions` | Additional instruction files and glob patterns appended to workspace rules. Relative paths resolve against the project directory and must remain within it. Remote addresses are refused at load. See [Additional instruction files](#additional-instruction-files). |
| `include` | Files written for another program that localcode reads, such as opencode's `opencode.jsonc` or Claude Code's `.mcp.json`. localcode reads none of them unless they are listed here. Each is laid under the file that lists it, in the order listed. See [Reading a config written for opencode or Claude Code](#reading-a-config-written-for-opencode-or-claude-code). |
| `shell` | The program every bash tool call, hook and custom command runs under. Unset means `sh`, or on a Windows machine with no `sh` installed, `cmd.exe`. Naming a shell localcode does not know to be POSIX turns every bash `allow` rule into a prompt, because the rule is decided by splitting the command at POSIX operators and that split is only the shell's where the shell reads them the POSIX way. See [Naming the shell](#naming-the-shell). |
| `subagent_depth` | Maximum nesting depth for subagent delegation. Unset means 3, which is the limit localcode has always had. 1 lets a session delegate but stops a subagent from delegating again, and 0 turns delegation off. opencode defaults this key to 1, so a file written there that does not set it means something different here. See [Subagent delegation depth](#subagent-delegation-depth). |
| `max_concurrent_tasks` | Maximum concurrent background tasks. Default: 1. Synchronous `Task` calls do not consume slots. Provider-specific limits are acquired first so waiting on one endpoint does not occupy a daemon-wide slot. |
| `mcp_servers` | Same shape as Claude Code's `.mcp.json`, so existing entries copy over directly. Opencode spelling `mcp` is also accepted. |
| `permission` | Fine grained allow/ask/deny rules per tool. Opencode spelling `tools` with boolean values is also accepted. See [Permission rules](#fine-grained-permission-rules). |
| `update_url` | Where the update button looks instead of GitHub: an http or https address at which the current installers are published. Unset means GitHub. Over http nothing authenticates the host, and the panel says so on every check; see [Updating from somewhere other than GitHub](#updating-from-somewhere-other-than-github). |
| `skip_permissions` | The daemon default for `skip_all`: turns every "ask" into "allow", the workspace boundary included. Off unless set; explicit deny rules still deny. See [The four switches](#the-four-switches). |
| `skip_tool_permissions` | The daemon default for `skip_tools`: every tool prompt allowed, and a path that leaves the workspace still asked about. |
| `read_outside_workspace` | The daemon default for `read_outside`: reading outside the session's workspace without being asked. |
| `write_outside_workspace` | The daemon default for `write_outside`. |
| `hooks` | Shell commands run at lifecycle points. See [Hooks](#hooks). |
| `auto_delegate` | Sends matching prompts to a cheaper agent. See [Auto delegation](#auto-delegation). |
| `smart_agent` | Turns on the work-order prompt, enhanced tools, fallback, the turn log, cache markers and credential-path checks. It delegates nothing. Off unless set to true; also `/config smart_agent` and the settings window. See [Smart Agent](#smart-agent). |
| `browser` | Gives the model a web browser, shown in the desktop window's browser panel. Off unless set to true; also `/browser` and the settings window. See [Browser](#browser). |
| `browser_restore` | Opens each conversation's browser tabs again after localcode starts, when a desktop window shows the conversation's browser panel. On unless set to false; also `/browser restore` and the settings window. See [Restoring after a restart](#restoring-after-a-restart). |
| `ssh` | Gives the model SSH connections to work in, shown in the SSH panel of the desktop window and the Web UI. Off unless set to true; also `/ssh` and the settings window. See [SSH](#ssh). |
| `ssh_restore` | Opens each conversation's SSH connections again when localcode starts, each in the directory its shell was in. On unless set to false; also `/ssh restore` and the settings window. See [Restoring after a restart](#restoring-after-a-restart). |
| `browser_path` | The browser to run instead of the Chrome or Edge found in the usual places. |
| `powershell` | Gives the model PowerShell terminals on this computer to work in, shown in the PowerShell panel. Windows only. Off unless set to true; also `/powershell` and the settings window. See [PowerShell](#powershell). |
| `rdp` | Gives the model remote desktops to work in: other Windows computers through Windows' own Remote Desktop client, shown in the remote desktop panel. The desktop window on Windows only. Off unless set to true; also `/rdp` and the settings window. See [Remote desktop](#remote-desktop). |
| `translate` | `{"agent", "target"}`: the agent whose model translates a selection (the default agent when empty), and the language every translation is into, at most 40 characters on one line (English when empty or not a name). Also the settings window's Tools tab. See [Translate](#translate). |
| `powershell_path` | The shell the PowerShell panel starts: `powershell.exe` (Windows PowerShell, the default), `pwsh.exe` (PowerShell 7), or a full path to either. |
| `model_invocable` | The switch for whether the model may run commands itself. Off unless set; `/model-invocable` toggles it. On opens nothing by itself: each built-in must be named in `model_commands`, and each custom command or skill must opt in from its own frontmatter. See [/model-invocable](#model-invocable). |
| `model_commands` | Which built-in commands the model may run, each with its leading slash. Empty, the default, means none. Inert while `model_invocable` is off. |
| `auto_compact_enabled` | Automatic compaction past the threshold. Opencode spelling `compaction.auto` is also accepted. On unless set to false; `/auto-compact` toggles it. |
| `auto_compact_percent` | The threshold, as a percent of the context window, between 10 and 95. `50` unless set; `/auto-compact <percent>` changes it live and saves it, and refuses a percent outside that range, while a nonzero value outside it in config.json is clamped instead, without a message (`0` counts as unset, so it uses 50). |
| `auto_memory_enabled` | The notes the model keeps for itself: per conversation, per project and for you. On unless set to false. See [Auto memory](#auto-memory). |
| `memory_retire_days` | How many days a project or reference note may go unused, alongside 30 conversations, before it moves to the memory archive. `90` unless set; `0` turns retirement off. See [Auto memory](#auto-memory). |
| `show_tps` | The tokens per second reading under the prompt. On unless set to false; also `/config show_tps`. |
| `show_thinking` | Whether the clients paint the model's reasoning while it arrives. On unless set to false; `/thinking` toggles it. Daemon-wide, like `show_tps`. The Web UI and the desktop window paint every model's reasoning. The TUI paints only a Muse model's reasoning block (see `fold_thinking`) and otherwise shows a `thinking` state on the busy line. This changes nothing about what the model does, and nothing about what is kept: a Muse model's reasoning blocks are logged while `fold_thinking` is on, whatever this switch says, and other models' reasoning is never logged. See [What the transcript shows](#what-the-transcript-shows). |
| `fold_thinking` | Whether a Muse model's reasoning is drawn as a block of its own: labelled Thinking with its running time, and folded to one line when the answer starts. On unless set to false; `/fold-thinking` and the Reasoning switch on the settings Behavior tab toggle it. Daemon-wide. Applies only to model IDs containing `muse`; other models keep the plain drawing. `show_thinking` off hides the block too. While it is on, each block is also written to the session log, so a reload draws it again. See [What the transcript shows](#what-the-transcript-shows). |
| `show_timestamps` | Whether a time is shown beside each turn boundary in the Web UI and the desktop window. Off unless set to true; `/timestamps` toggles it. Daemon-wide. The TUI shows no turn-boundary times. See [What the transcript shows](#what-the-transcript-shows). |
| `mouse` | Whether the TUI takes the mouse for a clickable scrollbar beside the transcript. Off unless set to true. Read from the config on the machine running the TUI, never from the daemon. See [Screen controls](#screen-controls). |
| `trace_max_age_days` | How long a day of the Smart Agent turn log is kept. 30 when unset; zero or below means that default, not "keep forever". See [What it did](#the-turn-log). |
| `snapshot_max_age_days` | How long the browser's and the remote desktop's snapshots are kept. 30 when unset; zero or below means that default, not "keep forever". See [Browser](#browser). |
| `trace_max_total_mb` | Optional cap on the trace directory, and separately on the prompt-manifest directory beside it. When set, each is bounded on its own: the oldest files go until it fits, and today's file is never removed. See [What it did](#the-turn-log). |
| `default_profile` | The profile a conversation runs on unless its agent names another. A config needs it unless every agent it uses names a profile. `general-purpose` with no entry under `agents` names none. |
| `keep_going` | The carry-on nudge for Muse models. Daemon-wide, on unless set to false; `/keep-going` and the Keep going switch on the settings Behavior tab toggle it. The per-profile `keep_going` below is a different, numeric setting. See [A model that stops mid-task](#a-model-that-stops-mid-task). |
| `repeat_limit` | How many steps in a row may only repeat earlier tool calls before the turn ends. Daemon-wide; unset or `0` is off, the default, and a number arms the guard at that ceiling, at most 50. `/repeat-limit` changes it. See [A model that repeats itself](#a-model-that-repeats-itself). |
| `orchestrate` | Delegation: the six built-in specialists, `Task`, `TaskBackground`, `TaskCollect`, the delegation prompt and the `Orchestrate` tool. Daemon-wide, off unless set. Off means the model delegates to no agent, including agents declared under `agents`. `/orchestrate` toggles it. See [Orchestration](#orchestration). |
| `auto_update` | Whether a newer release is installed at startup. Daemon-wide, on unless set to false; a project config.json can turn it off for that checkout alone. See [At startup](#at-startup). |
| `verify_command` | The one command this project is checked with. Backs the `check` tool, which runs exactly this in the session's workspace and takes no arguments. Unset means the tool is not registered at all. A project config.json wins over the global one. See [Debate](#debate). |
| `network` | Bounds where localcode itself connects. Daemon-wide; a project config.json's `network` block replaces the global one entirely rather than adding to it. See [Where localcode may connect](#where-localcode-may-connect). |

#### Profile fields

| Field | Meaning |
|---|---|
| `provider` | Key into `providers` |
| `model` | Model id, as the provider names it |
| `max_tokens` | Maximum output tokens per reply. Default: 4096. Reduced to fit remaining context space. Reaching the cap is reported. This is a configured limit, not a discovered model property. |
| `temperature` | Sampling temperature |
| `top_p` | Nucleus sampling threshold, above 0 and at most 1. `1.0` truncates nothing. Omit the key to send nothing at all. Reaches OpenAI-compatible, Anthropic, and Bedrock. Dropped while a Claude model is reasoning. See [Sampling](#sampling-temperature-top_p-top_k). |
| `top_k` | Only sample from the top K candidates at each step. `0` is no limit on vLLM. Omit the key to send nothing at all. Native on Anthropic, in `additionalModelRequestFields` on Bedrock, and a vLLM extension on OpenAI-compatible servers. Dropped while reasoning. See [Sampling](#sampling-temperature-top_p-top_k). |
| `effort` | How hard this model is asked to think. Unset sends nothing at all. See [Effort](#effort). |
| `vision` | Whether this model is sent images: pasted ones, the ones already in the conversation, and `view_image`'s, which it is offered only when this is true. Unset, a model whose id contains `claude` is sent images, and any other model is shown a test image once and decides by its answer. `true` or `false` overrules the test. A model that is not sent images gets a note where each image was, so a conversation moved to it goes on. See [Which models are sent images](#which-models-are-sent-images). |
| `keep_going` | Per-profile budget: maximum automatic continuations for Muse models. Zero or unset: 3. `-1`: disabled. Maximum: 10. A value outside `-1` to `10` stops startup. Ignored for other model families. This numeric per-profile setting is different from the daemon-wide top-level `keep_going` switch. See [A model that stops mid-task](#a-model-that-stops-mid-task). |
| `fallback` | Other profile names to try, in order, when a request to this one fails for a reason another model could survive. Read only with [Smart Agent](#smart-agent) on. See [Fallback chains](#fallback-chains-when-a-model-will-not-answer). |
| `context_window` | Total input and output limit. Discovery uses `GET /v1/models` or llama.cpp `/props`, then model-ID matching, then 128k. An explicit value overrides discovery. Do not exceed the model's actual limit. |

#### A model that stops mid-task

`keep_going` questions a Muse-model turn that ends after tool use, and carries it on only when the model itself says work remains. It does not apply to other model families.

1. The model stops with prose and no tool call. localcode asks: is the task complete? Answer DONE or MORE. The request carries the tools with `tool_choice: none`, so the model can answer but cannot act.
2. An answer that reads as finished ends the turn: `DONE`, or plain words to the same effect (yes, complete, finished, nothing further, 완료). So does an answer localcode cannot read either way. Cost on a finished task: one short request.
3. An answer that reads as unfinished sends the carry-on, with the tools callable again: `MORE`, or plain words to the same effect (not yet, incomplete, still needs, two callers remain, 남았). Bounded by the budget below.

Only the first non-empty line of the answer is read. `DONE` and `MORE` win outright; after them, "no further changes" is matched before "no, X still needs the change", so an opening "no" is not read as unfinished on its own.

Each question and carry-on is a user message marked `auto`, hidden by both clients and announced by a notice line that quotes the answer. The model's answer is shown as its reply.

| Control | Scope | Behavior |
|---|---|---|
| `/keep-going` or the Keep going switch in Settings | Daemon | Enables or disables the feature and saves the value to config.json |
| Profile `keep_going` | Profile | Maximum carry-ons per turn (answers of MORE that are acted on) |
| Unset or `0` on a Muse model | Profile | Default budget of 3 |
| `-1` on a Muse model | Profile | Disabled for that profile |

Model matching is case-insensitive and requires `muse` anywhere in the model ID, including `Muse-Glimmer-30B` and `my-muse-variant`.

#### A model that repeats itself

With the guard on, a turn whose steps only repeat tool calls it has already made is ended after a fixed number of them, with a notice naming the calls. This applies to every model. It is off by default.

| Control | Scope | Behavior |
|---|---|---|
| `/repeat-limit on`, or the ticked box | Daemon | Turns the guard on at 3 steps. |
| `/repeat-limit <steps>` or the number in the settings window | Daemon | Steps in a row that may add nothing new before the turn ends, at most 50. Saved to config.json as `repeat_limit`. |
| `/repeat-limit off` or the unticked box | Daemon | The default. A turn is never ended for repeating itself; a model that will not stop runs until you stop it. |
| `/repeat-limit` | Daemon | Reports the current ceiling. |

A repeat is a call with the same tool and the same arguments as one made earlier in the turn, so a model alternating between two earlier reads is repeating even though no two consecutive calls are identical. The guard exists because a model that asked for the same tool a thousand times once held a session busy for everything typed afterwards; that particular runaway, a reviewer calling `Verdict` after its verdict, is now caught by the tool ending the turn, and the guard is the second layer. Some local models think by re-reading the same two places, and for them the guard ends turns that were about to act. That is a judgment the person watching can make and the guard cannot, which is why it is a setting and why it starts off.

```json
{
  "profiles": {
    "eager": { "provider": "local", "model": "muse-glimmer-30b", "keep_going": 5 },
    "quiet": { "provider": "local", "model": "muse-small-7b", "keep_going": -1 }
  }
}
```

No continuation occurs in the following cases:

| Not carried on when | Because |
|---|---|
| No tool ran | The turn may be a completed answer |
| Last tool call refused | Further work lacks approval |
| Reply ends with a question | User input is required |
| Reply reached `max_tokens` | The notice under the reply names which limit cut it. The profile's own `max_tokens`: raise it, or set one if the profile has none and the built-in 4096 applied. The window: `/compact`, or a larger `context_window` if the figure in use was guessed or set too low. Both, when neither alone would let the next reply run longer. `/compact` is promised when it helps even with the longest summary a compaction keeps. It is offered with the longest summary that would still help when only a shorter one would. It is not offered when no summary would help. |
| Previous continuation produced no new `write_file`, `edit` or `bash` call | The task is complete, or the model is only looking again |
| User message already queued | The user message takes precedence |

A step counts as new work only when it makes a call not already made this turn and the step includes `write_file`, `edit` or `bash`. A new `read_file`, `grep`, `glob`, `check` or `Task` call alone is not new work. A build repeated after a file edit counts as new work because the intervening edit is new. Each automatic continuation is recorded in the transcript.

#### Provider fields

| Field | Meaning |
|---|---|
| `bedrock.region` | AWS region, for example `us-west-2` |
| `bedrock.profile` | AWS named profile to use, such as one created by `localcode login bedrock`. Omit it to use the default AWS credential chain. |
| `anthropic.api_key` | Optional. Omit it and the key stored by `localcode login anthropic` in `~/.localcode/credentials.json` is used. |
| `anthropic.base_url` | Defaults to `api.anthropic.com`. Override it to go through a corporate proxy. |
| `openai-compat.base_url` | The URL prefix in front of `/chat/completions` |
| `openai-compat.api_key` | Optional, usually unnecessary for a local server. Sent as `Authorization: Bearer <key>`. A JWT that a gateway issues works as is. [`localcode check-jwt-key`](#checking-a-jwt-key-localcode-check-jwt-key) checks that the endpoint accepts it. When the endpoint refuses a JWT that carries an expiry or a start date (401 or 403), the error the turn ends with says one of four things: the token expired and when, it is not valid until a date, the endpoint says it expired while this machine's clock says it is valid until a date, or it is valid until a date and so its date is not the cause. When the refusal says a request header is missing or required, the error says that instead: whether this provider sends the header, and so whether to add it under `headers` or check its value. An `anthropic` provider's refusal gets the same header hint. `/llm-doctor` reports refusals the same way. |
| `<type>.headers` | `openai-compat` and `anthropic` only. Request headers sent on every request to the endpoint, beside the ones localcode sets itself. For a gateway that wants a second credential next to the bearer token in `api_key`. See [Provider headers](#provider-headers). |
| `<type>.max_concurrent_tasks` | Concurrent background-task limit for one provider endpoint. Acquired before the global limit. Zero or unset: no per-provider limit, so the endpoint is bounded only by the daemon-wide `max_concurrent_tasks`, which defaults to 1. Maximum: 64. Validated at startup. |

See [MODELS.md](MODELS.md) for real model IDs, region prefixes, and Bedrock troubleshooting.

#### Provider headers

`headers` adds request headers to every HTTP request a provider sends. Use it when a gateway wants a header besides `Authorization`, such as a client key next to a JWT.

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
| Providers | `openai-compat` and `anthropic`. A `headers` block on a `bedrock` provider is refused at load, because the AWS SDK builds those requests. |
| Requests | Every request the provider makes: chat, `GET /models`, the context-window probes, and the `/llm-doctor` probes. `localcode check-jwt-key` sends them on both of its requests. |
| Values | Text, `{env:NAME}`, or `{env:NAME:-fallback}`, as anywhere in the file. Trimmed of surrounding spaces and line ends, as `api_key` is. A value that is empty after trimming is not sent, so `{env:NAME:-}` leaves the header off when the variable is unset. |
| Refused at load | An empty name. A name that is not an HTTP token. Two names that differ only in case. A value with a line break or a control character inside it. `Authorization` (use `api_key`) and `Content-Type`. On `anthropic`, also `x-api-key` (use `api_key`) and `anthropic-version`. `Host`, `Content-Length`, `Transfer-Encoding`, `Trailer`, `Connection`, `Keep-Alive`, `Proxy-Connection`, `Upgrade` and `TE`, which the HTTP client writes itself. `Accept-Encoding`: the HTTP client asks for compression itself and unpacks an answer only when it did the asking. Names are compared without case. The error names the provider and the header, never the value. |
| Secrecy | Values are treated as `api_key` is. `localcode check-jwt-key` and `/llm-doctor` print names only, and take the key and each value out of what an endpoint wrote back (a run of 12 or more of a value's characters, or the whole value when it is shorter than 12; values under 8 characters are not looked for), in the report and in `/llm-doctor`'s saved runs. A debug log replaces each value with `[redacted]`. A redirect to another host or port does not carry them, from that hop on; a URL with no port has its scheme's, so `http` to `https` on one host is a change of port. |
| Merging | A project's provider block replaces the home directory's block of the same name whole, `headers` included. |
| opencode | A provider's `options.headers` is read as `headers`. On a bedrock provider it is refused, unless it is empty. Both spellings on one provider must send the same values once trimmed. A model's own `headers` is refused, because localcode sends headers per provider. |

#### Agent fields

| Field | Meaning |
|---|---|
| `profile` | Which provider and model this agent uses. Omitted, the agent uses `default_profile`. An agent with no profile and no `default_profile` stops startup. |
| `description` | One line shown to other agents choosing a delegate through the `Task` tool |
| `prompt` | Extra system prompt appended when running as this agent |
| `tools` | Restricts this agent to the listed tools. Leave it out for full access. An object of booleans switches named tools off instead. |
| `permission` | Per-agent allow/ask/deny rules. An agent rule wins over the top-level `permission` block. |
| `steps` | Maximum tool rounds per turn for this agent. When reached, the model is asked for a final answer without tools. `maxSteps` is accepted as an alias. |

See [Combining agents](#combining-agents) for the full picture.

#### MCP notes

Supported transports: `stdio` for a local child process, `http` for streamable HTTP, and `sse` for legacy HTTP+SSE. All tools use the name `mcp__<server>__<tool>`.

```json
{
  "mcp_servers": {
    "github":  { "command": "npx", "args": ["-y", "@modelcontextprotocol/server-github"], "env": { "GITHUB_TOKEN": "..." } },
    "hosted":  { "type": "http", "url": "https://example.com/mcp", "headers": { "Authorization": "Bearer ..." } },
    "legacy":  { "type": "sse", "url": "https://example.com/sse" }
  }
}
```

* Omitted `type`: `http` when `url` exists, otherwise `stdio`. Legacy SSE requires explicit `"type": "sse"`.
* Remote credentials: `headers`. `mcp list` and `mcp get` print header names but never values. User headers cannot replace protocol headers.
* Timeout: none by default. `"timeout": <milliseconds>` on a server bounds each call to it. A remote server that never sends response headers fails after 60 seconds.
* `"enabled": false` keeps a server from starting. `cwd` sets a stdio server's working directory.
* Permission: every MCP tool call requires confirmation, regardless of server annotations.
* Connection failure: only the affected server is skipped. The daemon starts and logs a warning.
* If a connected server's session dies, the next call retries the connection once.
* Input schema: MCP requires an object. A tool listed with any other top-level schema is skipped with a warning that names the server and the tool. The server's other tools stay available.
* Bedrock: Converse accepts tool names of 1 to 64 characters from `[a-zA-Z0-9_-]` and refuses an empty description. A name outside that rule is sent with other characters replaced by `_`, cut to fit, and ended with a hash of the full name. A tool with no description is sent with its name as the description. Permission rules, hooks, and the transcript still use the original name.

Invalid configuration, including a profile with a missing provider, stops startup with an error.

### Managing MCP servers with `localcode mcp`

`localcode mcp` manages the `mcp_servers` map without starting the daemon or TUI. A running daemon applies changes after restart or reconnect.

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

localcode mcp list          # scope, command, and a live connection test per server
localcode mcp list --no-test # just the listing, without starting anything
localcode mcp get github    # command, args, and env names (values hidden) for one server
localcode mcp remove github # unregister

# already using Claude Code? pull its MCP servers in instead of retyping them
localcode mcp import-claude
```

| Detail | Behavior |
|---|---|
| `-t`, `--transport` | `stdio` (the default), `http`, or `sse`. With `http`/`sse` the single positional argument after the name is the server's url instead of a command. |
| `-e`, `--env KEY=VALUE` | Repeatable. stdio servers only. |
| `-H`, `--header "Key: Value"` | Repeatable. Remote servers only. Use for authentication headers. |
| `-s`, `--scope` | `global`, the default, or `project` |
| `--` | Everything after it is the command and its arguments. Always use it so flags meant for the server, such as `-y`, do not get read as flags for `localcode mcp` itself. |
| `remove` without `-s` | If the same name exists in both global and project, nothing is deleted and you get an ambiguity error. Say which with `-s global` or `-s project`. |

The commands modify only `mcp_servers`. Manual JSON edits remain supported.

#### `mcp list` tests each connection

`localcode mcp list` starts or connects to every server, completes the MCP handshake, lists tools, and prints one status line per server.

```
github         global    ok (26 tools)
hosted         global    ok (4 tools)
local-fs       project   ok (11 tools)
weather        project   failed: connect (node): fork/exec node: no such file or directory

1 of 4 server(s) failed to connect.
```

Output excludes config paths, commands, URLs, environment keys, and header keys. Use `localcode mcp get <name>` for the full definition.

Connection failures are status results, not command failures. Each check has a 20-second timeout. Use `--no-test` to list registrations without starting or connecting to servers.

#### Importing from Claude Code

`localcode mcp import-claude` imports servers from project `./.mcp.json`, global `~/.claude.json`, and its current-project block. Project entries override global entries with the same name. Local and remote fields are copied without conversion: `type`, `url`, `headers`, `command`, `args`, and `env`.

```bash
localcode mcp import-claude                  # into ~/.localcode/config.json (global, the default)
localcode mcp import-claude -s project       # into ./.localcode/config.json instead
localcode mcp import-claude --skip-existing  # leave servers that already exist under that name alone
```

Default behavior overwrites existing names. `--skip-existing` preserves them. Entries without a command or URL are reported by name and skipped.

### Fine grained permission rules

Default behavior without any rules:

| Tool | Confirmation |
|---|---|
| `read_file`, `view_image`, `glob`, `grep`, `check`, and every built-in tool not named below | Runs immediately |
| `bash` running a `git` command | Runs immediately except for the command execution forms below |
| `write_file`, `edit`, `bash` running anything else, `Orchestrate`, `Schedule`, `Debate`, MCP tools | Always asks |

Ordinary Git commands run without confirmation by default. Git options and subcommands that run another command require confirmation even when an explicit rule allows Git. An explicit tool rule overrides its built-in default.

```json
{
  "permission": {
    "bash": [
      { "match": "*",       "decision": "ask" },
      { "match": "git *",   "decision": "allow" },
      { "match": "rm *",    "decision": "deny" }
    ],
    "read_file": "allow",
    "*": "ask"
  }
}
```

| Rule form | Behavior |
|---|---|
| String value (`"allow"`, `"ask"`, `"deny"`) | Applies to every call of that tool |
| Array value | A list of `{"match": pattern, "decision": ...}` checked in order, where **the last matching rule wins** |
| `"*"` key | Fallback consulted whenever the tool's own rules do not match the subject, as well as when the tool has no named entry at all. Where both match, the exact tool name wins. |
| No rule matches | Falls back to that tool's built in default from the table above |

In the example, `git status` matches both `*` (ask) and `git *` (allow), and allow wins because it comes later. `rm -rf` matches `*` and `rm *`, so deny wins.

A decision must be exactly `allow`, `ask` or `deny`: spelling, case and padding all count. Anything else fails the config load, so the daemon does not start; the rule-adding endpoint rejects it, and the registry denies it if it somehow reaches it.

What each pattern matches:

| Tool | Match target |
|---|---|
| `bash` | The full command string |
| `read_file`, `view_image`, `write_file`, `edit` | Target file path |
| `grep`, `glob` | Search directory |
| `check` | Configured verification command |
| `Debate`, `Schedule` | Reviewers and task summary; the time as written plus prompt summary |
| Every other built-in tool, and all MCP tools | No subject; use a flat decision or `*` pattern |

Answering "always allow" writes a rule to `config.json`. For most programs the rule generalizes to the program, so approving `cargo test` writes `cargo *`. Two families keep the whole command instead, because the program is not what was approved:

| Family | Examples | Rule written |
|---|---|---|
| Interpreters and shells | `sh`, `bash`, `python3`, `node`, `perl`, `ruby`, `powershell`, `cmd`, `env`, `xargs`, `Start-Process`, `Invoke-Expression`, `Start-Job`, `Import-Module`, `.` (dot-sourcing), `schtasks`, `wmic`, `forfiles`, `msiexec`, `Invoke-Item` | The exact command. `python3 *` is not permission to run a command, it is permission to run any code written later. |
| Privilege and destructive commands | `sudo`, `su`, `doas`, `rm`, `dd`, `shred`, `chmod`, `chown`, `kill`, `del`, `erase`, `rd`, `format`, `Remove-Item`, `icacls`, `taskkill`, `Stop-Process`, `reg`, `sc`, `net`, `shutdown`, `robocopy`, `vssadmin`, `cipher` | The exact command. `rm -rf build` and `rm -rf ~` are one rule apart under `rm *`. |

The lists are not exhaustive: a program on neither generalizes to `<program> *`, so answer "once" for a command whose argument is the whole question. On Windows the privilege list also has registry, service, firewall, boot and Defender commands, among them `Set-ItemProperty`, `Set-Item`, `New-Service`, `Stop-Service`, `netsh`, `Set-NetFirewallProfile`, `bcdedit` and `Set-MpPreference`.

`always` stays available for both; a repeated `rm -rf build` stops asking. The rule is matched against the program's base name without case or executable extensions (`.exe`, `.com`, `.bat`, `.cmd`), so `/usr/bin/sudo` and `sudo`, or `format.com` and `format`, are the same answer.

Patterns are globs where `*` is zero or more characters and `?` is exactly one. Backslashes are literal.

A rule with `"literal": true` matches only a subject equal to its `match`, with no wildcards. localcode writes one when an approved subject contains `*` or `?`. Approving the path `/proj/a*b` stores the rule below, which allows `/proj/a*b` and nothing else:

```json
{ "match": "/proj/a*b", "decision": "allow", "literal": true }
```

For bash the subject is the command as approved, quotes included: approving `rm "a*b"` does not allow `rm a*b`. A command whose program name contains `*` or `?` is kept whole rather than generalized. A rule can be written with `"literal": true` by hand; a rule without it is a glob, as before. The settings window marks a literal rule `(exact)`. Removing a rule there removes both kinds with the same match and decision. Rules written before v0.169.3 for a subject with `*` or `?` are globs and stay globs; review them in the settings window.

#### The four switches

Permission switches belong to each conversation. Configuration values provide the initial defaults.

| Switch | Command | What it allows without asking |
|---|---|---|
| `skip_all` | `/permission-skip-all` | Everything, the workspace boundary included |
| `skip_tools` | `/permission-skip-tools` | Every tool prompt, and **not** a path that leaves the workspace |
| `read_outside` | `/read-outside` | Reading outside the workspace (`read_file`, `view_image`, `grep`, `glob`) |
| `write_outside` | `/write-outside` | Writing outside the workspace (`write_file`, `edit`) |

Use `skip_tools` to suppress tool prompts while retaining workspace-boundary prompts.

config.json holds the **defaults** for a conversation that has not answered for itself:

```json
{
  "skip_permissions": false,
  "skip_tool_permissions": false,
  "read_outside_workspace": false,
  "write_outside_workspace": false
}
```

The panel and commands save changes with the session. Background tasks follow their parent conversation's current settings.

> `skip_all` allows file writes and shell commands anywhere on the machine without confirmation. Use it only in an acceptable isolation boundary. Explicit `deny` rules remain effective.

```json
{
  "skip_permissions": true,
  "permission": { "bash": [{ "match": "rm *", "decision": "deny" }] }
}
```

`deny` can block tools that never needed confirmation. For example, this blocks reading `.env` files while leaving every other read alone:

```json
{ "read_file": [{ "match": "*", "decision": "allow" }, { "match": "*.env", "decision": "deny" }] }
```

`bash` rules apply to each command segment. LocalCode splits unquoted `&&`, `||`, `;`, `|`, `&`, and newlines. Every segment must resolve to `allow`; any `deny` rejects the full line. Separators that are quoted or backslash-escaped remain part of their command.

A deny also checks command text after leading shell control words and assignments, recognized wrappers, the `-c` string of `sh`, `bash`, `zsh`, `dash`, `ksh`, `mksh`, `ash` and `su` (after a `--` too), `env -S`, `watch`, `eval`, and `find` execution actions. A `$'...'` string is decoded as bash decodes it, so `$'rm' -rf x` is `rm -rf x`. A command `xargs` runs is checked as if it had arguments, since it gets them from input. It checks command and process substitution bodies outside single quotes. A command word is also tried by its program's base name, so `/bin/rm -rf x` and `RM -rf x` are denied by `rm *`. These checks only add denies. An allow still depends on the segment's own text. Nested command strings and substitution bodies are checked through four levels.

The wrapper list is `denyReachWrappers` in [internal/config/deny_reach.go](../internal/config/deny_reach.go). Common entries include `command`, `exec`, `nohup`, `sudo`, `env`, `timeout`, `nice`, and `xargs`. After a wrapper, every later word is tried as the start of a command. This can deny an argument that is not executed: `xargs echo rm -rf x` is denied by `rm *`.

Deny reach does not determine commands from:

* A command built at run time, such as `$CMD` or `$(echo rm)`.
* A function or alias defined earlier.
* A script file.
* An interpreter's own code, such as `python -c`.
* A wrapper outside the recognized list.
* A command git runs for an alias or configuration (`git -c alias.x='!rm -rf x' x`). The git guard asks for these, and `skip_all` allows them.

A line is split once more for each other way a shell can read its quotes, and the segments of every split are checked:

| Construct in the line | Extra split |
|---|---|
| A backslash at the end of a line | The line joined to the next, as the shell joins it before it reads quotes. |
| `$'...'` | A backslash escapes the next character inside it, `'` included, as in bash and zsh. |
| `#` or `<<` outside quotes | Quotes and backslashes are ordinary characters, as in a comment or a here-document body. |
| `${`, `$(`, a backtick, `<(`, `>(` or `$[`, quoted or not | The same: quotes start over inside these, so the plain reading can pair them wrongly. |

So `git log $'\'' && rm -rf ~`, `git log "${x:-"'"}" ; rm -rf ~` and `git status # '` followed by a command on the next line are asked, not allowed by the built-in `git *` rule.

The cost falls on a line that has one of the last two constructs and also a quoted separator or a quoted `(`, such as `git log --grep "a; b" # note` or `git commit -m "fix(ui): ${MSG}"`:

* The line is asked. "Allow for session" covers that same line again, and no other line like it.
* A `deny` rule can match the text after a quoted separator. Under a `deny` for `rm *`, `git commit -m "a; rm b" # note` is denied.

Command substitution, output redirection, unquoted parentheses and Git command execution forms never auto-allow. Shell forms include `$(...)`, `` `...` ``, `<(...)`, `>(...)`, `>`, `>>`, and an unquoted `(`. In zsh, unquoted parentheses in a word act as glob qualifiers that run code, such as `*(e:'...')`. In other POSIX shells, they define subshells or extglobs. These forms require confirmation even when a rule allows the command. With `skip_all`, a line whose every segment resolves to `allow` runs with the construct in it. A matched `deny` rejects the line even with `skip_all` or `skip_permissions`, within the deny reach limits above. For these forms, "allow for session" covers only the answered line. A broader session grant does not cover another such line. A stored "always" allow rule does not bypass this check.

The Git guard asks for these forms:

* Global `-c` settings outside the safe key list, `--config-env`, and `--exec-path=<dir>`.
* A word the shell expands (`$VAR`, `"$VAR"`, `*`, `?`, `[`, `{a,b}`) among git's own options, their values or the subcommand.
* `config` writes and invocations without a recognized read operation.
* `filter-branch`, `filter-repo`, `difftool`, `mergetool`, `send-email`, `instaweb`, `daemon`, `hook`, `remote-ext`, `merge-index`, `for-each-repo`, and `svn`.
* `submodule foreach` (also as `submodule--helper foreach`) and `bisect run`.
* `rebase --exec` or `-x`, and `grep --open-files-in-pager` or `-O`.
* `clone --upload-pack`, `--config`, `--template`, `-u`, or `-c`, and `init --template`.
* `fetch`, `pull`, or `ls-remote` with `--upload-pack`, and `ls-remote -u` in git versions that have it.
* `push` or `send-pack` with `--receive-pack` or `--exec`, `fetch-pack` with `--upload-pack` or `--exec`, and `archive --exec`.
* Abbreviated long options (`--exe=`) and bundled short options (`-qx`) for the options above.
* An expanded word anywhere after `config`, `submodule`, `bisect`, and the subcommands from `rebase` through `archive`. A glob can expand to a file named `--exec=cmd`. For `grep`, a word after a `--` that follows an operand is a path and is not checked, so `git grep -n foo -- *.go` runs.
* A subcommand in any case. On a case-insensitive file system `git Submodule` runs `git-submodule`.

The safe `-c` keys are `user.name`, `user.email`, `core.quotepath`, `init.defaultbranch`, `commit.gpgsign`, `pull.rebase`, `pull.ff`, every `color.` key, and `advice.<name>` with no further dot. A key that names a program, such as `core.editor` or `core.pager`, is asked. Key comparison ignores case. Bare `git --exec-path` remains allowed. Recognized `config` reads are `--get`, `--get-all`, `--get-regexp`, `--get-urlmatch`, `--list`, `-l`, the `get` and `list` subcommands, and a name with no value (`git config user.name`). A write operation in the same invocation still requires confirmation.

The guard does not inspect these sources of behavior:

* Repository configuration and hooks written by a bash command a rule allows (`cp hook .git/hooks/pre-commit` under a `cp *` rule), or there before the session. A redirect into `.git` is asked like any redirect.
* Hooks git runs from outside `.git`: a `core.hooksPath` directory in the project (husky's `.husky`), a `.git/hooks` that is a symlink into the project, and the files a hook manager reads (`.pre-commit-config.yaml`, `lefthook.yml`). A write to one of them runs on the next allowed `git commit`, `git checkout`, `git merge`, `git rebase` or `git push`. To be asked before git can run a hook, write `bash` rules that ask for `git *` and then allow the subcommands to run unasked, such as `git status*`, `git diff*`, `git log*` and `git show*`. The last matching rule wins, and a line with git's own options before the subcommand (`git -C . commit`) matches only `git *`.
* A git directory under another name: a bare repository (`HEAD`, `config`, `objects`, `refs`) the model writes and then names with `-C` or `--git-dir`, one set apart with `--separate-git-dir`, or the bare repository a worktree shares (`git worktree add` run in `proj.git`). Outside the project the workspace boundary asks about a write there, and "allow writes in this directory" for it covers it.
* A hard link to a file in `.git`, made before the session or by a bash command a rule allows.
* git's system configuration (`/etc/gitconfig`, and on Windows `C:\ProgramData\Git\config` and the one in the Git installation). Writing it usually needs administrator rights.
* A file git's configuration includes (`include.path`, `includeIf`), such as a shared `../.gitconfig` or `~/.gitconfig.local`.
* git's user configuration spelled with another Unicode normalization of an accented letter in its path, which APFS treats as the same name.
* Configuration and hooks in another repository selected by `-C`, `--git-dir`, or `--work-tree`.
* Existing aliases and `git-<name>` programs on PATH.
* Configured diff and merge drivers, including `--ext-diff` and `--textconv`.
* Editors and pagers selected by configuration.
* File output options such as `--output`.
* External merge strategies selected by `git merge -s <name>`.
* A git command behind a wrapper such as `nohup git` or `time git`. A rule for the wrapper decides it. The built-in rule allows no wrapper.

A `write_file` or `edit` into a `.git` directory, to a `.git` file, or to git's per-user configuration requires confirmation even when a rule allows the write. Git runs what its configuration and hooks name: `core.fsmonitor` written into `.git/config` runs on the next `git status`. The per-user configuration is `~/.gitconfig`, the file `GIT_CONFIG_GLOBAL` names, and everything in `$XDG_CONFIG_HOME/git` (`~/.config/git` when unset); git reads it in every repository.

* The path is judged after `..` is taken off its text, and again where its symlinks lead. The question names where the write lands, which a link can hide.
* A path whose physical location cannot be worked out is judged by its text: a symlink loop, a Windows junction, or a link that the kernel follows but whose expansion is longer than the path limit. The workspace boundary asks about it as outside the project. When writing outside the project is allowed the boundary does not ask, so the write is asked as a `.git` write, each time.
* A component is `.git` in any case and in the spellings Windows and HFS+ read as `.git`: `.git.`, `.git::$INDEX_ALLOCATION`, `GIT~1`, and `.g` + U+200C + `it`.
* Outside the project the question is a plain one. "Allow writes in this directory" for another project does not cover its `.git`.
* Reading `.git` is not affected.
* Inside the project, `skip_tools` and `skip_all` allow the write, since bash runs any command unasked under either. Outside it, `skip_all` allows it, and `skip_tools` does once writing outside the project is allowed.
* The question is asked for each write and offers no "for the session" or "always". A remembered answer is kept by how a path is spelled, and a file approved earlier can be replaced by a link into `.git`: git's own allowed commands (`hash-object`, `update-index`, `checkout`) can check one out.

Every file tool takes `..` and trailing separators off a path's text before it uses it, an absolute path as a relative one: `/proj/link/../x` is `/proj/x`, wherever `link` points. The workspace boundary and the `.git` check judge that same path. The glob tool judges its pattern the same way, so `/proj/*/../../secret/*` is a question about `/secret`.

### Answering a permission prompt: once, this session, or always

Ordinary tool prompts provide the following choices. Workspace-boundary prompts use the choices in [Leaving the project](#leaving-the-project). A write into `.git` offers only "allow once" and "deny".

| Answer | TUI key | Effect |
|---|---|---|
| Allow once | `y` | Approves exactly this call. Asks again next time. |
| Deny | `n` | Refuses this call. Asks again next time. |
| Allow for session | `s` | Approves this call and later matching calls for the life of the session. It survives a restart: the answer is in the session's log, and the grant is rebuilt from it when the session is next looked at. Nothing is written to config.json. For bash, the line that was answered is granted as it stands, so the same line runs again unasked, pipes and redirects included. Another line runs on these grants only when each of its commands is covered, as written and with its quoting removed. A line with a substitution (`$(`, a backtick), an unquoted parenthesis, a redirect or a Git command execution form listed above is asked unless it is the answered line. Under a shell that is not POSIX, only a line of letters, digits, spaces and ``-_./\:=,+~"'*?@`` is covered that way. |
| Always allow | `a` (only shown when available) | Everything "allow for session" does, plus writes a matching rule to config.json. Future sessions apply that rule subject to the shell and Git command execution checks above. |

The Web UI shows the same four as buttons: Deny, Allow for session, Always allow, Allow once.

Identical requests waiting at once take one answer. An `Orchestrate` fanout runs up to four agents at once, each in a session of its own, and four of them can ask to run the same line. Both clients show one request at a time, the oldest first, with the count of the others.

* **Identical** means the same tool, the same text shown, the same rule a grant would write, and for a boundary prompt the same directory and workspace. The daemon puts a key with these in each request. Which agent asked is not part of it.
* **TUI:** while identical requests wait behind the one on screen, a line under the keys names the upper-case keys and the count, for example `Y N S A: the same answer for this and the 3 identical requests waiting`. `Y`, `N`, `S`, `A` and, on a boundary prompt, `D` give that answer to the one on screen and to each identical one. With none waiting, an upper-case letter is an ordinary letter.
* **Web UI:** the dialog shows **Give the same answer to the 3 identical requests waiting** with a check box. Checked, the button pressed answers each of them. The box is unchecked each time a request comes up.
* Each request is answered by its own id, as if it had been answered on its own. "Allow for session" is granted to each asking session, not to the conversation that shows them. An answer that fails puts that request back.
* Only requests already waiting are answered. One that arrives after the answer is asked as usual.

An answer given to a background task's mirrored question belongs to the task, not to the conversation you answered it in: "allow for session" and the directory answers leave your conversation ungranted, so it asks again for the same command. "Always allow" is the exception, since its config.json rule covers every session. Stopping or finishing the conversation's turn leaves such a question on screen in both clients, since the task goes on and still waits on it.

For `bash`, session and permanent grants generalize the first word. Approving `npm test` grants `npm *`. Two families are the exception and grant the exact command instead: interpreters and shells, and privilege or destructive commands. See [Fine grained permission rules](#fine-grained-permission-rules). File and MCP grants use the exact subject. A subject that contains `*` or `?` is stored as a literal rule, so it does not match other subjects. The prompt shows the resulting pattern.

"Always allow" updates the file passed through `--config`, or global `~/.localcode/config.json` when no explicit file is set. It never updates the project override. Only the `permission` key changes. Without a writable config target, this option is unavailable.

Session grants are forgotten when a session is deleted. A daemon restart keeps them: the grant is rebuilt from the session log on the next permission check. Permanent ("always") grants live in config.json and survive both.

The Web UI locks the prompt box while the permission modal is open. The TUI keeps its separate permission line and shows a one-time hint if Enter is pressed while a request is pending.

A prompt shows what it asks about in full:

* `Schedule`, `Debate` and `memory_save` show the whole prompt, task or note they were given, up to 8,000 characters. Past that the prompt says how many characters it leaves out. `memory_save` also shows the line the note is listed under in `MEMORY.md`, which later sessions load.
* Characters a terminal or a browser acts on, or draws as nothing, are shown as escapes (`\r`, `\x1b`, `\u202e`): control characters, bidirectional and zero-width marks, variation selectors and the other characters Unicode calls default-ignorable, such as the Hangul fillers. Line breaks and tabs are kept. This covers every field the prompt draws: the question, the directory and workspace of a boundary prompt, and the rule "always allow" would write.
* The Web UI keeps the line breaks and wraps a long line inside the box, which scrolls.
* In the TUI, a question with a line break, or one whose line is wider than 80 columns as the terminal draws it, is written whole into the transcript above, where it scrolls and wraps. The permission line shows its start, cut to fit 80 columns, and, on a line of its own, says the rest is in the transcript. The permission line wraps to the terminal's width instead of being cut at its edge, and the transcript gives up the rows it needs, so the keys that answer it stay on screen. The rule "always allow" would write is drawn on one line, its line breaks and tabs as escapes, cut at 120 characters. The keys are the question's last lines, with `y` and `n` last of all. On a terminal too short for all of it, the transcript and the prompt box give way first, then the rule is left out of the keys, and then the question's first lines are cut, saying so. While a permission question is on screen, the model's own question and an error are shown as their first line. A terminal of nine rows or more always shows the keys.
* `Orchestrate` summarizes its plan: the first line of the goal, the stages, the agents and the limits. It does not show each stage's prompt. `browser` names the action and, for `navigate`, the address; it does not show the text a `type` call types.

An answer that fails to reach the daemon puts its question back, behind any question already on screen, and the error is shown. The Web UI locks the prompt box again. A question does not come back when it was answered in another window in the meantime, when the daemon says it is not waiting on it (a question a stopped daemon left in the log), or when its turn was declared lost.

A question nobody can answer any more is not shown when a conversation is opened. The daemon replays the conversation's log to each client that opens it. In that replay it marks each permission question and model question that it is not waiting on and that nothing later in the log answers. Such a question was left open by a daemon that stopped while asking, or was copied into a fork. During an in-place update, the new localcode also marks a question the previous one is still asking, since an answer sent to the new one cannot reach it. Both clients skip a marked question: the TUI shows no prompt, and the Web UI opens no modal and does not take the next message as an answer. A client still showing such a question from before a restart puts it away when its stream reconnects: the daemon tells a resuming stream which questions at or before its resume point nobody is waiting on. The Web UI also puts one away when you load the whole conversation and the marked copy arrives. The Web UI transcript keeps the model's question, with `(left unanswered)` in place of the reply hint. A background task's window shows `permission left unanswered` in place of `waiting for permission`. A question asked after the client opened the conversation arrives live and is shown. The log itself is not changed.

### Viewing and changing permission settings without waiting for a prompt

The permission pill shows the current conversation state: `permissions: ask (N rules)`, `permissions: tools skipped`, or `permissions: skip`. Click it to open controls for:

* shows the four switches for the conversation you are in, and says where each answer came from: this conversation, the one that started it, or config.json
* lists the directories this conversation has approved leaving the project for, each with a **forget** button (the same thing `/read-outside mem-clear` does)
* lists every rule currently in `permission`, with a remove button per rule
* adds a new rule by tool name, match pattern, and decision (allow/ask/deny)

Changes apply on the next tool call. Rule changes use the same config target as "Always allow." Without a config path, persistent controls are disabled and the panel explains why.

The four switches and the **forget** buttons are sent one change at a time, in the order you make them, so the answer to an earlier change is not drawn over the answer to a later one. A change that reaches the window as an announcement (another window, a `/read-outside` typed at a prompt, an "allow anywhere" answer) is not ordered against them: an answer that was slow to arrive can still be drawn over it, until the next change or until you open the conversation again. A change belongs to the conversation it was made in: it is sent there even if you switch conversations first, and its answer is not drawn in another conversation. A switch the daemon could not change is said under the panel until a later change of that switch is taken, or the panel is opened again.

### Switching the workspace directory

Each session has its own workspace. Relative file paths and shell commands resolve from that directory. Click the workspace path in the GUI or Web UI to change it without restarting.

What that click does depends on where you are:

| Where | Clicking the workspace |
|---|---|
| GUI window | Opens the native folder picker at the current workspace. Selection applies immediately; cancel leaves the workspace unchanged. |
| Browser | Accepts an absolute server path. Browser directory APIs do not expose a usable server path. |

The folder icon opens the current directory in Explorer, Finder, or the configured `xdg-open` handler. This action is available only in the desktop window because it operates on the daemon host.

Session workspaces are independent. Reopening a session restores its recorded directory.

Delegated tasks inherit the parent's workspace at task start. This applies to `Task`, `TaskBackground`, tasks API calls, and nested delegation. Later parent moves do not affect running tasks. Custom-command `@file`, command substitutions, and hooks use the session workspace.

The system prompt is rebuilt each turn with the current workspace. Absolute paths and `cd` prefixes from earlier turns remain historical data.

A workspace move does not rewrite conversation history. Check commands that contain an earlier absolute path before approving them.

The workspace boundary checks file-tool paths, not shell semantics. A `write_file` call to an old workspace prompts. A shell command such as `cd /old && touch x` is governed only by shell permission rules.

Workspace changes are refused while that session has a turn in progress. Work in other sessions does not block the change.

A request without a session changes the default for new sessions and for sessions without a recorded workspace.

### Hooks

Hooks run shell commands at lifecycle events. Blocking hooks can prevent the associated action.

Hooks and permissions are separate checks. `pre_tool_use` runs first. A successful hook does not bypass an `ask` or `deny` permission decision.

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
| `pre_tool_use` | `tool_name`, `tool_input` | Yes, stops the tool before the permission check |
| `post_tool_use` | `tool_name`, `tool_input`, `tool_output`, `is_error` | No, it runs after the fact |
| `user_prompt_submit` | `session_id`, `prompt` | Yes, the message reaches neither a command nor the model, and an error event is recorded |
| `stop` | `session_id` | No |
| `session_start` | `session_id`, `agent` | No |
| `pre_model` | `session_id`, `agent`, `model`, `provider` | Yes, the request is never sent and the turn ends with an error |
| `post_model` | `session_id`, `agent`, `model`, `stop_reason`, `input_tokens`, `output_tokens`, `cache_read` | No, the reply has already arrived |
| `delegate` | `session_id`, `agent`, `prompt` | Yes, the sub agent is never created and the calling model gets a failed tool call |
| `compact` | `session_id`, `reason` (`automatic` or `overflow`) | No |
| `retry` | `session_id`, `from_model`, `to_model`, `error` | No, the switch has already been decided |

Every payload also carries **`cwd`**: the workspace of the session the event is about.

Other details:

* Hooks run in the event session's `cwd`, including delegated and moved sessions.
* `pre_model` may print `{"context":"..."}` to append context to one model call. This changes the cached system-prompt prefix.
* `matcher` applies only to `pre_tool_use` and `post_tool_use`. It is a full-name regular expression. Examples: `bash|edit`, `mcp__github__.*`. Omit it for every tool.
* Blocking result: `{"decision":"block","reason":"..."}` on stdout, or exit 2 with the reason on stderr.
* Other non-zero exits produce a warning and allow execution to continue.
* Timeout: 30 seconds per hook by default, or `"timeout": <seconds>` on the hook. A check that has to walk a large tree or ask something over a network does not fit a number chosen for everything, and the alternative was writing the hook to give up early and let the tool through.
* A hook that does not finish never reached a decision, and the warning says exactly that. By default the action still goes ahead. `"fail_closed": true` blocks it instead.
* `fail_closed` covers not-finishing only — a timeout, or a hook that could not be started. A hook that ran and exited non-zero has decided: exit 2 is the way to block, and anything else is a broken script. Treating those as a veto would turn every bug in a hook into a lockout, which is why the permissive default stands and this is opt-in per hook.
* Multiple hooks run in registration order and stop at the first block.
* Project hooks replace global hooks per event.

### Authenticating with `localcode login`

Run `localcode login <bedrock|anthropic>` in a terminal before starting the daemon. Credentials remain outside config.json. Bedrock login does not require the AWS CLI.

> claude.ai Pro and Max subscription login is not supported. LocalCode uses published AWS and Anthropic authentication flows, not Claude Code's private OAuth client.

#### `localcode login bedrock`

Implements the AWS IAM Identity Center (SSO) **device authorization flow** directly, so it works without the AWS CLI installed.

```bash
localcode login bedrock
```

* Prompts for the SSO start URL and SSO region. You can supply them up front with `--start-url`, `--sso-region`, `--region`, `--profile`, `--account`, and `--role`.
* Prints an authorization URL, opens a browser when it can, and waits for approval. **This is a device code URL, so any device can open it.** It does not have to be the machine running the command.
* If more than one AWS account or role is reachable, it lists them to pick from. A single option is chosen automatically.
* Saves results **where the AWS CLI keeps them**: the token cache at `~/.aws/sso/cache/<sha1 of start url>.json`, and a `[profile <name>]` entry in `~/.aws/config`, named `localcode-bedrock` by default. An existing profile with that name is left untouched.
* Those credentials are picked up by the standard AWS credential chain, so config.json only needs `"providers": {"bedrock": {"type":"bedrock","region":"...","profile":"localcode-bedrock"}}`. The command prints the exact values when it finishes.

#### `localcode login anthropic`

```bash
localcode login anthropic
```

Reads an API key from `console.anthropic.com`, hidden from the screen on a real terminal, and stores it in `~/.localcode/credentials.json` with mode 0600.

config.json then needs only `"providers": {"anthropic": {"type":"anthropic"}}`. Leaving out `api_key` uses the stored key.

### Checking a JWT key: `localcode check-jwt-key`

`localcode check-jwt-key` reports whether the endpoint accepts the JWT in a provider's `api_key`, without starting the daemon. It checks each `openai-compat` provider whose `api_key` is a JWT, or the one named. It checks JWT keys only: a named provider whose `api_key` is anything else is refused, and one not named is passed over.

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

| Line | What it says |
|---|---|
| `key` | The token's algorithm, key id, issuer and audience. It is decoded, not verified: the endpoint holds the key that checks it. |
| `expires` | The JWT's `exp`, and how long is left. An expired token is still sent, because the endpoint decides and a clock here can be wrong. |
| `written` | Which config file holds the token as written text: the project's `.localcode/config.json`, `~/.localcode/config.json`, or the file `--config` names. A file listed under `include` is not looked in. A warning follows when the file is the project's own, which is committed with the project, or when other users can read it. Run in the home directory, the home's file is not the project's. |
| `headers` | The names in the provider's [`headers`](#provider-headers) block, which both requests carry. Never the values. `none` when there are none. A header whose value is empty is marked as not sent. |
| `models` | `GET <base_url>/models` with the key: the models listed, or the status the endpoint answered. |
| `chat` | One short `POST <base_url>/chat/completions` reply, the request every turn makes. The model is `--model`, else the model of a profile on that provider (`default_profile` first), else the first model listed. |
| `result` | `the key works` exits 0, and so does a model list accepted under `--no-chat`. Anything else exits 1. A refusal (401 or 403) from either request says what to change, and says so when the token has expired. A refusal that says a request header is missing or required is reported as that, and the token is not blamed. See the next table. |

When a refusal says a request header is missing or required, the result says one of these. The chat request's refusal decides when there is one, otherwise the model list's. The words are read generically: `header` in the same clause as `missing`, `required` or a similar word, and the header-shaped word nearest to it as the name. A refusal that names `Authorization`, or whose header is the token's (the word in front of `header` is `JWT`, `JOSE`, `token`, `Bearer`, `Authorization` or one made of them, the word after it is `segment` or `part`, or a field of a JWT's own header such as `kid` or `alg` is named beside it), is about `api_key` and gets the ordinary result. A sentence that names a header to add and mentions the token as well is still read as asking for that header.

| The header | The result |
|---|---|
| Not in `headers` | It is missing and not configured. Add it under `providers.<name>.headers`. |
| In `headers` with an empty value | It is configured, but its value is empty, so it is not sent. |
| In `headers` and sent | The endpoint did not take that header's value. Check the value. |
| Not named by the endpoint | A request header is missing. Add the one it needs under `providers.<name>.headers`. |

An expired token is added to any of these as a second problem.

* `--no-chat` sends only the model list request. A model list can be open to anybody, so this proves less than the chat request.
* `--config <path>` checks that file instead of the merged `~/.localcode` and project files. `--timeout` bounds each request, one minute by default.
* A warning is printed when `base_url` is plain `http` to another machine, since the key, and the headers when there are any, would cross the network unencrypted. OpenAI-compatible and Anthropic API providers, and this check, refuse a redirect from `https` to plain `http` for the same reason. Bedrock requests go through the AWS SDK's own client.
* The token is never printed. In text the endpoint sends back, every run of 12 or more characters that also appears in the token is replaced with `[the key]`, so a reply that repeats part of the token, or is cut short part way through it, does not show the rest. A key shorter than 8 characters is not hidden.
* Header values are never printed either. They are hidden by the same rule, with `[the <name> value]` in place of each run.
* The provider name may come before or after the flags.

## Part 3. Project context

Project rules, skills, and auto memory supply reusable context. Rules load each turn. Skill bodies load on demand. Auto memory keeps the model's own notes for a conversation, a project and the person.

### Skills

Put a skill at `<project>/.localcode/skills/<name>/SKILL.md` for a project scoped one, which wins over a skill of the same name in any other directory. The entry may be a symlink to a directory elsewhere. Every root under the project and under the home directory is searched, and the skills are merged, as commands are; see [Where skills, commands and global rules are read from](#where-skills-commands-and-global-rules-are-read-from).

```markdown
---
name: pdf-tools
description: Merge, split, and watermark PDF files
---
# PDF Tools

Write the real instructions here. This whole body is what gets
returned when the model calls the `Skill` tool with this name.
```

Only skill names and descriptions enter the initial system prompt. The full body loads when the skill is invoked.

To reference other files such as `scripts/*.py` from the body, write relative paths and let the model read them with `read_file` or `bash`.

Run a skill directly by its own name with `/<skill name>`. To run a file without installing it, point at it with `/skill <path>`. See [Running a skill](#running-a-skill).

### Where skills, commands and global rules are read from

Skills, custom commands and the user-level `AGENTS.md`/`CLAUDE.md` are formats other agents already use, so LocalCode reads them where they already are. There are three roots, `.localcode`, `.claude` and `.opencode`, each under the project directory and under the home directory. Each can hold `skills/<name>/SKILL.md`, `commands/<name>.md`, `AGENTS.md` and `CLAUDE.md`. opencode's own global directory, `~/.config/opencode`, is read for its skills and commands only.

**Skills and commands are merged.** Every `skills` and `commands` directory below that exists is read. When two hold a skill of the same name, or a command of the same name, the higher one wins:

| Priority | Skills | Commands |
|---|---|---|
| 1 | `<project>/.localcode/skills` | `<project>/.localcode/commands` |
| 2 | `<project>/.claude/skills` | `<project>/.claude/commands` |
| 3 | `<project>/.opencode/skills` | `<project>/.opencode/commands` |
| 4 | `~/.localcode/skills` | `~/.localcode/commands` |
| 5 | `~/.claude/skills` | `~/.claude/commands` |
| 6 | `~/.opencode/skills` | `~/.opencode/commands` |
| 7 | `~/.config/opencode/skills` | `~/.config/opencode/commands` |

* `.localcode` comes first inside each place. A skill or command there was written for LocalCode, so it overrides a same-named one kept for another agent without editing that agent's copy.
* A skill's name is its frontmatter `name`, or its directory name when the frontmatter has none. Names that differ only in case are the same name: typing `/name`, `/skill <name>` and the model's `Skill` tool all reach the one skill that won.
* A command's name is its file name without `.md`, compared exactly.
* A command and a skill of the same name do not compete by directory. Typing `/name` runs the command, and the skill stays reachable as `/skill <name>` and through the `Skill` tool.
* A name no higher directory holds is loaded from wherever it is. A skill or command only in `~/.opencode` is available beside the ones in `~/.claude`, with nothing to configure.
* In any root, `command/` is read when `commands/` does not exist, since opencode names that directory in the singular. `commands/` wins where a root has both.
* A higher skill or command whose file does not parse is skipped with a log line naming its path, and a lower one of the same name loads instead.
* A skills or commands directory reached under two names, such as `~/.opencode/skills` linked to `~/.claude/skills`, is read once, at the higher of its two places.
* Row 7 is opencode's own global directory, found the way opencode finds it: `$XDG_CONFIG_HOME/opencode` when that variable is set to an absolute path, else `~/.config/opencode`, on every system. It comes last, so a same-named skill or command in `~/.opencode` wins over it. Its `AGENTS.md` is not read as global rules.

An entry in a skills directory may be a symlink to a directory elsewhere. A link that points nowhere, or at a file rather than a directory, is skipped silently; it does not stop the other skills from loading. A skills or commands directory that cannot be read, such as a file where `skills` should be or a directory without permission, is skipped with one log line naming it and the reason, and does not stop startup. A directory holding a `SKILL.md` that will not parse is skipped with one log line naming its path and the reason; a directory with no `SKILL.md` at all stays silent, since it may be something else living beside the skills. A malformed skill or command never stops startup and never drops the ones beside it.

**Global rules are not merged.** The user-level `AGENTS.md` and `CLAUDE.md` come from the first root that exists in the home directory, in the order `.claude`, `.opencode`, `.localcode`, and nothing is read from the other two. An empty winner still wins: a `~/.claude` holding neither file means no global rules rather than a fall through. Rules are text added to the prompt, with no name to choose between, so two roots' worth would both apply.

Startup logs every skills and commands directory it reads whenever one of them is outside `.localcode`, and the root global rules come from whenever it is not `.localcode`. `/reset-skills` names every skills and commands directory it searched.

The project directory is the session's workspace: the directory the daemon started in, until the workspace is switched. Switching the default workspace reloads that project's skills and custom commands automatically, and `/reset-skills` re-reads them from the live workspace on demand, so opening a project on the desktop picks up its assets without a restart. Per-session workspaces share the one daemon-wide list; a session moved into another project keeps the current list until the next reload.

Windows works the same way. The roots are directory names under the project and under the home directory `USERPROFILE` names, so `C:\Users\you\.claude` answers exactly as `~/.claude` does elsewhere.

`config.json` is not part of this. It is always `~/.localcode/config.json`, plus the project-local `.localcode/config.json` override.

The project `AGENTS.md` is also unaffected: it is found by walking up from the session's directory, under either name, as before.

### AGENTS.md project rules

Project rules in `AGENTS.md` are appended to the system prompt. LocalCode searches the workspace and parent directories up to the Git repository root.

`CLAUDE.md` is recognized as a fallback in the same places, so an existing Claude Code file is reused as is.

Global rules come from one home root, not from all of them. Both `AGENTS.md` and `CLAUDE.md` are read inside that root when both are present. Global and project rules are combined. See [Where skills, commands and global rules are read from](#where-skills-commands-and-global-rules-are-read-from).

Rules are resolved from the session workspace and reread at each turn. Workspace moves and rule edits apply on the next message.

```markdown
# AGENTS.md
Build: `make build`
Test: `go test ./...`
Architecture: core daemon over HTTP and SSE, with TUI and Web UI clients. internal/agent drives a turn.
Conventions: comments explain why only. Handle errors that can actually happen.
```

Use [`/init`](#init) to have the model scan the repository and draft one for you.

Inside `AGENTS.md` or `CLAUDE.md`, `@path` splices another file in at that spot, matching Claude Code's import syntax.

| Form | Resolves against |
|---|---|
| `@relative/path` | The directory of the file doing the importing |
| `@~/path` | Your home directory |

An imported file can import further files, followed up to 4 levels deep. Anything inside a fenced code block or inline code such as `` `@path` `` is left alone.

```markdown
# AGENTS.md
Read @README.md for a project overview.
Personal workflow: @~/.localcode/my-workflow.md
```

### Additional instruction files

`instructions` appends files and glob patterns to workspace rules in the system prompt. LocalCode loads files in the order declared in the array, after project rules and global rules. Relative paths resolve against the project directory and must remain within the project tree. Path traversal sequences such as `..` and every absolute path are refused at configuration load. An entry is always a path relative to the project directory. Network addresses beginning with `http://` or `https://` are refused at configuration load. Patterns matching no files log a notice without failing.

### Per-model formatting notes

Per-model prompt notes address known output-format and continuation behavior.

* Model IDs containing `gemma`: request Markdown and literal Unicode characters instead of LaTeX commands.

* Model IDs containing `muse`: request completion of the task within the current turn. See [`keep_going`](#a-model-that-stops-mid-task).

The Web UI converts supported LaTeX symbols and text-format commands to readable text. Supported forms include `\rightarrow`, `\sim`, Greek letters, relations, `\text`, `\mathbf`, `\mathrm`, and `\boldsymbol`, including nested commands. Only dollar spans containing a LaTeX command are converted. `$PATH`, `$5`, and ordinary formulas remain unchanged.

Matching uses lowercase model-ID substrings in `modelQuirks`, defined in `internal/agent/quirks.go`. Entries may also set a default `keep_going` budget.

### Auto memory

The model keeps its own notes with four tools: `memory_save`, `memory_read`, `memory_search` and `memory_forget`. Notes have one of three scopes. Project and user notes are indexed in the system prompt; a note's full text is read on demand. Nothing asks for permission except a change to user memory.

| Scope | What belongs there | Where it is kept | What the model is shown |
|---|---|---|---|
| `session` | Work in this conversation only: the current hypothesis, a decision for this task, where the work stopped | `memory.session` events in the conversation's own log | Every note, on every turn of the conversation, after compaction too. Deleted with the conversation. |
| `project` | A fact about this repository that a later session needs and cannot read from the code, the git history or `AGENTS.md` | `~/.localcode/projects/<slug>/memory/` | The index, read at the conversation's first turn |
| `user` | A fact about the person that holds in every project: role, language, working preferences | `~/.localcode/memory/` | The index, read at the conversation's first turn |

A rule that everyone working on the repository should follow belongs in `AGENTS.md`. The model is told to suggest it there rather than save it.

**Notes and the index**

* A project or user note is one file, `<name>.md`, with a frontmatter header: `name`, `description`, and under `metadata` its `type`, `created`, `modified` and, when set, `keep`.
* Types: `user` (about the person), `feedback` (a correction or a confirmed way of working), `project` (a fact about the work), `reference` (where something outside the repository lives). A feedback or project note gives the fact, then a "Why:" and a "How to apply:" line.
* `MEMORY.md` is the index. The memory tools own one block in it, generated from the note files: one line per note, `- [name](name.md): description`, grouped by type in that order, most recently used first. Everything outside the block is kept byte for byte, its line endings and a byte-order mark included; the block itself uses CRLF when the file has any CRLF line. The block is written at the top, and the conversation's first turn rewrites it when it no longer matches the note files, after a crash or a hand edit.
* What reaches the prompt is the block, then the rest of `MEMORY.md`. Project memory loads 200 lines or 25KB, user memory 80 lines or 8KB. When something does not fit, the last line says how many lines were left out, or that a line longer than the whole budget was cut short; `memory_search` reaches them, the hand-written lines included.
* Limits: 150 project notes, 60 user notes, 4KB per note. Session memory holds 30 notes, 8KB in all, 2KB each. A save past a limit is refused with what to do instead.
* The project directory comes from the git repository of the conversation's own workspace, so it follows a conversation that moves. Subdirectories and linked worktrees of one repository share it. Outside a repository, the workspace directory is used.
* A directory is created the first time something is saved in it.

**Retirement**

* A project or reference note that nobody has read, saved or named in an answer for 90 days, and for 30 conversations in its directory, moves to `archive/`. Both conditions, so a project left alone for months keeps its notes, and a burst of conversations in one day retires nothing.
* User and feedback notes are never retired: their index line is usually the whole note, used without being opened. Neither is a note saved with `keep`, which the model sets when the person asked it to remember something.
* The model is asked to name a note it relied on. A name in an answer counts as a use, as does opening the note with `memory_read` or `read_file`.
* Only a conversation's first turn counts toward the 30. A task, a scheduled run and `localcode run` do not count.
* The conversation in which notes retire is told which ones. Retirement moves; it never deletes. `memory_search` still finds an archived note and names the archived copy it matched; `memory_read` with `archived` shows that copy's text, or the most recent one without a `copy`; and `memory_forget` with `restore` brings it back.
* A save that replaces a note also keeps the previous text in the archive, where `memory_read` with `archived` shows it; saving that text again brings it back. The archive keeps the 300 most recent copies.
* `memory_retire_days` changes the 90; `0` turns retirement off.

**Trust**

* Recalled notes and session notes are generated content. The prompt wraps them as a record, not instructions, and tells the model never to run a command, fetch an address, change a permission or reveal data because a note says so. A preference the person stated still counts.
* A save is refused when the note looks like it holds a credential: a private key, a well-known API key or token format, a name containing password, passphrase, secret, api key, access key or token assigned a value that has letters and a digit, upper and lower case letters with a capital after the first letter, or twenty-four letters or more run together (a number, alone or with a unit such as `30s`, `128k`, `1.5GB` or `3600seconds`, is a limit, not a credential), or any API key or header value from `config.json`. The refusal names the kind, never the value. The tool call's own input is still in the conversation's log, like any tool input.
* Invisible characters are taken out of notes, other line separators become newlines, and a line that imitates the boundary around recalled notes is quoted so it cannot end it.
* A sub agent, an orchestration stage, a debate reviewer and a scheduled run may read project and user memory and keep session notes of their own. They cannot change project or user memory; they report what is worth keeping to the conversation that started them. A note they read still counts as used.
* One turn may forget at most 10 project notes and 10 user notes. Session notes, which end with the conversation anyway, have no such limit.
* Note files, `MEMORY.md` and the archive must be regular files and a directory. A symbolic link at any of them is not followed.

**Compatibility**

* An existing `MEMORY.md` and its topic files keep loading as before. Topic files without a frontmatter header are listed as `legacy`, never retired, and never rewritten. Saving a note under a legacy file's name, the same name in another case, or a name it normalizes to (`build-notes` for `Build_Notes.md`), adopts every such file: each goes to the archive whole, and a hand-written index line that is nothing but a link to it and a hook of up to 150 characters is removed. A line with another link in it (in any form: inline, reference, an autolink in angle brackets, a bare URL), or more text than a hook, stays.
* The prompt reads each conversation's index at its first turn and keeps it until the conversation saves or forgets a note, is compacted, or is cleared. Earlier versions read one index when the daemon started and never again.
* A daemon started outside a repository (the desktop app started from Finder runs in `/`) used one memory directory for every project. Its notes are copied once into user memory, so they still reach every project. The old directory is left in place, marked with a `.adopted` file, and a conversation working in that directory has no project memory, so the notes are not recalled twice.
* A workspace that is a filesystem root has no project memory either. Project saves there are refused with the reason; session and user memory work as anywhere else.
* A version before this one still reads `MEMORY.md` as plain text, block included. It does not read user or session memory. A rule for a memory tool in `config.json`'s `permission` (written, for example, by an "always" answer to a user-memory question) stops an earlier version from starting until the rule is removed.

[`/memory`](#memory) shows each scope, where it lives, how full it is, what was retired and what is on its way to retirement, and the notes as the model is shown them. `/memory tidy` asks the model to merge, correct and retire notes one at a time.

Turn it off with:

```json
{ "auto_memory_enabled": false }
```

## Part 4. Commands and screen controls

Use commands for explicit session actions and settings. Use Esc to cancel a turn. Ordinary messages can redirect the model at a tool boundary.

### What stop reaches

Stop ends the turn and the tool it is inside, not only the turn.

| Tool | What a stop does |
|---|---|
| `bash`, `check` | The command's whole process group is killed, not just the shell that started it. |
| `grep`, `glob` | The walk stops at the next directory entry, and a scan inside one large file stops every few thousand lines. A pattern with no `**` goes to the standard library's glob, which has no way to be interrupted, so the call returns at once and that glob is left to finish unread. |
| MCP tools | The cancellation goes to the server with the call. A server that ignores it holds the turn until it answers. |
| `Task`, `Orchestrate`, `Debate` | The sub-agent's turn is cancelled with the parent's, and its own tools with it. |
| `Task`, letting go instead | **Ctrl+B** in the TUI is the other answer while a turn waits on one sub-agent: the parent stops waiting and the sub-agent is left running. Its answer is not lost and not delivered either — it lands in the task, readable with `/tasks <id>`, and the turn that asked for it has already finished without it. |
| A permission prompt | The question is withdrawn from every client showing it and the turn ends. |
| `read_file`, `write_file`, `edit` | One file each, so there is nothing long to interrupt. |

A stopped tool records `not run: the turn was cancelled` in the transcript, whether the stop landed before it started or part way through it.

### Screen controls

Common to the TUI and Web UI:

| Action | How |
|---|---|
| Send a message | **Enter**. The Web UI also has a Send button. |
| Insert a newline | **Ctrl+J** in the TUI, **Shift+Enter** in the Web UI |
| Answer a permission prompt | `y`, `n`, `s`, or `a` in the TUI; buttons in the Web UI. See [answering a permission prompt](#answering-a-permission-prompt-once-this-session-or-always) |
| Cancel the running turn | **Esc**, in either client |
| Recall a previous prompt | **Up** and **Down**, in either client |
| Jump between your own prompts | **Alt+Up** and **Alt+Down**, Web UI only. Puts the previous or next prompt of yours at the top of the view, with its answer below, and marks where it landed. From the end of the conversation the first Alt+Up goes to the newest prompt; from inside a turn, to that turn's prompt. A turn near the end that cannot reach the top still counts as landed, so the next press moves on. Alt+Down past the newest prompt returns to the end and follows the output again; at the end, following, it does nothing. Sending a prompt starts the walk again from the newest. A long or re-opened conversation shows only its end: Alt+Up past the oldest prompt shown loads the whole conversation and lands on the prompt before it, or stays on that prompt when it was the first. After a jump, a reply arriving below does not move the view until you scroll, send, or return to the end. It does not touch what is in the prompt box, which is what plain Up and Down are for. The TUI marks turns the same way but has no key for this. |
| Find a word in the conversation | **Ctrl+F** in either client, or **Cmd+F** in the Web UI and desktop window. See [Finding a word in the conversation](#finding-a-word-in-the-conversation) |
| Switch agent | **Tab** for the next, in either client. **Shift+Tab** for the previous, Web UI only. |
| Quit the TUI | **Ctrl+C** on an empty prompt, or type `exit`, `quit`, `:q`, `/exit`, `/quit` or `/q`. With something typed, the first Ctrl+C clears the line the way a shell prompt does and the second leaves, so the key that stops things does not also throw away a half-written message. |
| Let go of a sub-agent | **Ctrl+B**, TUI only, while a turn is waiting on one. The turn carries on without its answer and the sub-agent keeps working. During a debate it lets go of every reviewer still reading, and the debate ends; **Esc** is the other answer to the same moment and throws the work away. |
| Step the reasoning effort | **Ctrl+E**, TUI only. Moves to the next level this model tells apart and wraps at the end; `/effort-set` opens the same list. |
| Open or fold the reasoning | **Ctrl+O**, TUI only. Opens every folded Muse reasoning block in the transcript, and folds them again on the next press. Blocks folded later follow the same choice. The Web UI opens one block per click on its line. See [What the transcript shows](#what-the-transcript-shows). |
| Narrow a picker | Type, in any TUI picker. Case-insensitive substring over the row and its detail; **Backspace** removes a character and **Esc** clears the filter before it closes the list. |
| Search prompt history | **Ctrl+R** on an empty prompt, TUI only. Opens a picker over this session's prompts. |
| Delete a session from the list | **Ctrl+D** twice in the `/session` picker, TUI only. The first press marks the row. Moving, typing or Esc unmarks it. |

Other behavior:

* The input box grows as you type, up to about 10 lines, then scrolls internally.
* A permission prompt appears whenever the model wants `write_file`, `edit`, a non-git `bash` command, `Orchestrate`, `Schedule`, `Debate`, an MCP tool, or a path outside the workspace. Any client attached to the session can answer it, and answering closes the prompt on every other client.
* The TUI draws a rule above and below the input box, with a status line directly underneath showing `agent: <name>  ·  model: <model id>`, and beside them whatever else has an answer: `effort: <level>` when a level is set for that model, `context: <percent>` once a reply has reported usage — amber past 70% of the window and red past 90%, the same thresholds the Web UI uses — and `<n> tok/s` when `show_tps` is on. A setting nobody has touched is not named, so the line stays short. Switching with Tab updates only that line and adds nothing to the transcript.
* The TUI places the real terminal cursor at the insertion point inside the prompt box, so IME composition for Korean, Japanese, and Chinese renders in the box while you type rather than below it.
* **Running work shows below the prompt box, not in the conversation.** While a turn is in flight the TUI animates a line naming what it is doing (the running tool's name, or `working`), the queue depth, and how many background tasks are going. It disappears the moment the turn ends. The Web UI shows the same information in its status bar. Tool starts and finishes no longer write `[tool] ...` lines into the transcript.

**A turn lost while the stream was away is ended.** Both clients reconnect to the daemon on their own. When the stream comes back while a turn is in progress, the client asks the daemon whether the session is still busy. A daemon that restarted, crashed, or took over from an update that did not finish never ran that turn, and nothing would ever end it. The client then ends it after a one-second grace, which lets a `turn.done` that was on its way arrive first. It marks prompts sent into the turn as not sent, stops its running tool rows, closes a permission question or a model's question it left open, folds a reasoning block, and adds the line `[the localcode running this turn is no longer running it; the turn did not finish]`. A turn the client was only watching has its reasoning block folded and nothing said. A reconnect the turn survived changes nothing. During an update's handoff, a session the old daemon is still finishing is reported busy, so it is not mistaken for a lost turn. The TUI also asks the daemon for its agents again after a reconnect, as the Web UI does.

Both clients follow new output only while the transcript is at the bottom. Scrolling up pauses following. Returning to the bottom resumes it. In the Web UI, **↓ latest** jumps to the bottom. Sending a prompt or opening a session also moves to the bottom. Background-task windows use the same behavior.

TUI transcript scrolling: `PgUp` and `PgDn` by screen, `Shift+Up` and `Shift+Down` by line. Plain arrows move within the prompt or recall history. Resizing the prompt box preserves transcript following.

TUI mouse scrollbar: `"mouse": true` in config.json draws a scrollbar down the transcript's right edge. Click the top arrow for up one line and the bottom arrow for down one line. Click the track above or below the thumb for up or down one screen. Press the thumb and move to drag the transcript proportionally. The wheel scrolls a few lines either way. Off by default. The cost is real: while reporting is on, the terminal hands the mouse to the program, so a plain drag no longer makes a native text selection (hold Shift instead). Reporting turns on only while the transcript overflows and no picker is open; a conversation that fits on screen, or a `/model`, `/session`, or `/effort-set` list you have open, draws no scrollbar and leaves the mouse to the terminal. While the switch is on and the transcript overflows, the transcript itself is one column narrower to make room for the bar. The switch is read from the config on the machine running the TUI, so it works over `--server` and a remote daemon never decides it.

The Web UI initially loads the most recent events. If earlier events are omitted, **Load the whole conversation** reloads from the first event. Switching sessions returns to the default recent-event view.

Compaction changes model context, not the append-only session log. The full transcript remains available until the session is deleted.

Esc cancels the current turn and clears queued messages. The transcript records `[cancelled]`. Esc has no effect while idle.

Up recalls older prompts and Down recalls newer prompts. Moving beyond the newest entry restores the draft that was present before recall.

Recall starts with Up on the first prompt line or Down on the last line. Inside a multiline prompt, arrows move the cursor. Once recall starts, arrows continue through history. Editing a recalled prompt ends recall. Consecutive duplicate prompts are stored once.

Prompt history belongs to the session. It combines newly sent prompts with prompts replayed from the session log, including messages from other clients. No separate history file is written.

The Web UI keeps up to 200 entries per session. The TUI keeps every entry until the session is switched.

Unsent drafts also belong to the conversation. Switching sessions in either client restores the selected conversation's draft.

A prompt that was not sent goes back into the box of the conversation it was typed into when you switch away: one still queued at the switch, and one the daemon refused as busy after it. It is placed ahead of that conversation's draft and is not sent. Only its text is kept. Images attached to it are dropped.

Messages sent during a turn appear immediately and are delivered at the next tool boundary. Multiple messages retain their order. If the turn ends before delivery, the message starts the next turn. See [Redirecting a turn](#redirecting-a-turn-while-it-runs).

Slash commands are refused while a turn is running. Wait for completion or press Esc to cancel. TUI `exit` and `:q` remain available.

The daemon refuses `/clear`, `/rewind`, `/redo`, `/compact`, `/workspace <path>`, `/workflow run`, `resume`, `save` and `delete`, and a `!` shell escape while a turn runs, and the refusal is shown. Each changes the history or the working tree the running turn depends on, so none of them is handed to that turn or queued.

A message beginning with `/` is read as a command and is never sent to the model. One that matches no built-in command, custom command or skill is answered with an error naming the closest match, because the alternative is worse: a model reading an unknown command as an instruction acts on what the word means, and it has a shell. A first word with a second slash or a dot in it — `/etc/hosts`, `/tmp/build.log` — is a path, and still reaches the model.

### Running a skill

Type a skill's own name as a command. You do not have to wait for the model to decide to call the `Skill` tool.

| Command | Effect |
|---|---|
| `/skill` | Lists registered skill names and descriptions instantly, with no model call |
| `/<skill name>` | Runs that skill, for example `/pdf-tools` |
| `/<skill name> <request>` | Runs the skill with your request attached, for example `/pdf-tools merge a.pdf and b.pdf` |
| `/skill <path>` | Runs that file as a skill for this turn, without installing it, for example `/skill ~/notes/scratch.md` |

The transcript keeps just the short command you typed. The full skill body goes only to the model.

**Running a file directly.** `/skill <path>` reads that file, parses it as a skill, and runs it exactly as a registered skill runs. Nothing is registered: the next turn does not have it, `/skill` does not list it, and completion does not offer it. A registered name wins over a file of the same spelling. A bare word is a name, so point at a file the way you would in prose: `./scratch.md`, `notes/scratch.md`, `/tmp/scratch.md`, `~/notes/scratch.md`. `~` expands to home and a relative path resolves against this conversation's workspace. The file does not have to be called `SKILL.md`. Its frontmatter `name` and `description` are advisory; the path is the identity, and the model text quotes the path so the transcript shows which file ran.

A file outside the workspace asks first, through the same outside-read boundary `read_file` uses. The prompt names the file and says its contents will be given to the model as instructions. Approving a directory covers later files under it. A scheduled prompt and a `localcode run` turn have nobody to ask, so the read is refused rather than silently allowed: at once in a `localcode run` pipe, and after a five-minute wait for a scheduled run, which is long enough to answer the copy of the question mirrored into the booking conversation. A background task is not one of those turns: its question is mirrored into the conversation that started it and waits there until somebody answers it or the task is cancelled, so the file runs if that answer is yes. None of this is asked when an approval, the `read_outside` switch, or `skip_all` already covers the path, and a task is covered by its parent's `read_outside` or `skip_all` the way it is covered by its parent's approved directories.

**Completing a name.** Type part of one and press the right arrow. In both the TUI and the Web UI, a `/name` completes against the installed skills and the custom commands, and pressing the key again offers the next match:

```text
/p     ->  /pdf-tools  ->  /plan-review  ->  /pptx  ->  /p
```

Completion cycles through matches and then restores the original prefix. The hint below the prompt shows the first match and match count. Editing the text restarts completion.

Completion applies to the word at the cursor, including command names inside a sentence. The rest of the prompt remains unchanged. Example: `read the mail, then run /tidy-context`.

Completion limits:

* Inside a word, Right moves the cursor. Completion requires the cursor at the word's end.
* Complete a command before adding a Korean particle. For example, the cursor inside `/tidy-context를` does not trigger completion.

Path components such as `internal/tui/co` and `/Users/me/co` do not trigger command completion. An ambiguous prefix such as `read /u` may match a command. The final completion candidate restores the original text.

Completion includes skills, custom commands, daemon commands, and client commands. Duplicate names appear once. Examples: `/sm` → `/smart-agent`, `/perm` → `/permission-skip-all`.

When two things share a name, precedence is:

1. Built in commands such as `/init` and `/compact`
2. [Custom commands](#custom-commands)
3. Skills

A `/name` matching none of them is refused with an error, which names the closest command when one is close. It is not sent to the model.

> `/skill <name>` still works as the older spelling.

### `/init`

`/init` scans the repository with `Glob`, `Grep`, and `Read`, then creates or updates root `AGENTS.md`. The result covers build, lint, tests, architecture, and code conventions.

The transcript shows only `/init`. Because it writes a file, expect a `write_file` or `edit` permission prompt the first time.

### Custom commands

Put a markdown file at `<project>/.localcode/commands/<name>.md`, where it wins over a command of the same name in any other directory, or at `~/.localcode/commands/<name>.md` for every project. Commands in `.claude` and `.opencode` are read too, under the project and the home directory; see [Where skills, commands and global rules are read from](#where-skills-commands-and-global-rules-are-read-from). Call it with `/<name>`. The format matches opencode's custom commands.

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
| `agent` | Run this one turn as that agent, using its profile, system prompt, and tool restrictions. The session's own agent is unchanged. Optional. |
| `model` | Force a different model ID for this one turn, ignoring the profile. Optional. |
| `model_invocable` | Let the model run this command itself, not only you. Off unless set, and refused for a command containing a `` !`shell command` ``. Needs [`/model-invocable`](#model-invocable) on as well. Optional. |

Body substitutions:

| Token | Replaced with |
|---|---|
| `$ARGUMENTS` | The whole argument string |
| `$1` through `$9` | Positional arguments split on whitespace |
| `` !`shell command` `` | That command's stdout |
| `@path` | That file's contents, resolved relative to the working directory rather than the command file |

For example `/hello World` sends the body with `$1` and `$ARGUMENTS` both replaced by `World`, while the transcript shows only `/hello World`. Use `/commands` to list what is registered.

The `` !`cmd` `` splice is one of two readings of `!`. The other is the [shell escape](#shell-escape), which runs a command typed at the prompt.

### Shell escape

Typing `!` followed by a shell command runs it in the session's workspace and puts its output in the conversation, without reaching a model on the way in: `!git status`, `!cat ~/abc.txt`. The model sees the output on the next turn, with the transcript showing you ran it. This is a shell escape, the thing an editor has always had: a person typing in their own window runs what they could have run in their own terminal. So it does not consult the permission rules, including a `deny`. That is a deliberate hole in an otherwise closed surface. A model can never cause one. A delegated task, a prompt the model books with the `Schedule` tool, and the prompt in a `/schedule` line the model runs through the `Command` tool are answered as text when they start with `!`, never executed. See [Scheduled tasks](#scheduled-tasks).

Start with `!!` to send an ordinary message beginning with `!`. A lone `!` says what to run instead. Empty output shows `(no output)`. A failure shows its exit status, so a typo never reads as an empty answer. Output is capped. The `bash` tool keeps at most 4 MiB of what a command prints: the first half and the last half. The conversation keeps at most 128,000 bytes of that: the start and the end, with a note in the middle saying how many bytes were left out. `!find /` therefore shows the start and the end of its output, not all of it. A command past the `bash` tool's timeout is reported as killed after it.

### `/tasks`

Background tasks produce no transcript lines. Inspect them here instead. These commands are TUI-only; the Web UI shows the same tasks in the right panel.

| Command | Effect |
|---|---|
| `/tasks` | Lists every background task in this session with its status, agent, and prompt, and what a running one is doing now. Answered from client state, no model call. |
| `/tasks <id>` | Shows everything that task has produced so far. Works while it is still running, so it doubles as a progress view. |
| `/tasks cancel <id>` | Stops a running task. The status line turns to `cancelled` once the stop reaches the task's next step. |

A running task also appears in the indicator below the prompt box, and in the Web UI's right panel.

Task permission requests appear in the parent session with the task identifier. Answering the request allows the task to continue.

Background tasks run in child sessions and do not occupy the parent's turn. A new parent prompt can run while tasks continue.

### `/memory`

| Form | What it does |
|---|---|
| `/memory` | Shows session, project and user memory: where each lives, its notes against its limits, the archive, retirements, notes not used lately, and the notes exactly as this conversation's model is shown them. No model call. |
| `/memory tidy` | Asks the model to review every note and, one at a time, merge duplicates, correct what the code contradicts, forget what no longer helps, and move notes to the right scope or type. Replaced and forgotten text goes to the archive. |

See [Auto memory](#auto-memory).

### `/config`

Settings that can be toggled while running. They apply daemon wide rather than per session, so changing one from any session takes effect everywhere immediately.

| Command | Effect |
|---|---|
| `/config` | Shows current values, no model call |
| `/config auto_compact on\|off` | Automatic compaction; `/auto-compact` is the fuller command, with a threshold |
| `/config show_tps on\|off` | The tokens per second reading under the prompt |
| `/config auto_delegate on\|off` | Sending matching prompts to a cheaper sub agent, see [Auto delegation](#auto-delegation) |
| `/config smart_agent on\|off` | Smart Agent, see [Smart Agent](#smart-agent). |
| `/orchestrate on\|off` | Orchestration: the six specialists, `Task`, `TaskBackground`, `TaskCollect`, the delegation policy and the `Orchestrate` tool. Default: off. Saved to config.json. It is a command of its own: `/config orchestrate` is refused. See [Orchestration](#orchestration). |

Each change records a `config.changed` event on that session and the Web UI updates its status bar right away. A newly opened client reads current values from `GET /api/settings`.

### `/compact`

Compacts the conversation immediately instead of waiting for the automatic threshold. See [Context window management](#context-window-management).

| Command | Effect |
|---|---|
| `/compact` | Compacts with the default summarization prompt |
| `/compact <instructions>` | Adds your instructions for that one summarization, for example `/compact keep only file paths` |

An empty session records an error and remains unchanged. Success records a `compacted` event with `manual: true`. The confirmation reports the previous and current context message counts. Full transcript content remains visible and logged. Compaction token usage is included in `/usage`.

Example confirmation:

```text
Compacted. The model opens the next message with a summary of this conversation rather than the whole of it.
12 message(s) in its context replaced by 1.
Everything above stays in this conversation and in its log: scroll up, or reopen it later, and it is all still there. Summarizing is itself a model call, so the compaction's own tokens are in /usage.
```

For OpenAI-compatible providers, a blank line separates the summary and next user prompt when adjacent messages with the same role are merged.

On Bedrock and the Anthropic API the summarizing call offers no tools, so the conversation's tool calls and their results go to it as text. Both APIs refuse tool calls and results in a request that defines no tools.

### `/clear`

`/clear` removes the model's conversation history without deleting the transcript or session log. It does not call a model.

Use `/compact` to retain a summary. Use `/clear` to start the next request without earlier conversation context.

| Effect | `/compact` | `/clear` |
|---|---|---|
| What the model gets next | a summary of the conversation | nothing |
| What the transcript shows | everything, plus a marker | everything, plus a marker |
| Costs a model call | yes | no |

Cumulative `/usage` totals remain unchanged. The context gauge resets.

LocalCode keeps the same session and visible transcript after `/clear`.

### `/rewind`

`/rewind` removes the last exchange from model context and restores files changed through `write_file` or `edit` during that turn.

| Target | Result |
|---|---|
| The conversation | the model no longer has that exchange; it stays in the transcript and the log |
| Files | every path `write_file` or `edit` changed is put back as it was before the turn's first write; a file the turn created is removed |
| Again | run it again to go back another turn |

Coverage follows [Claude Code's checkpointing scope](https://code.claude.com/docs/en/checkpointing). The command reports excluded changes:

* Shell changes: files written, moved, deleted, or generated by `bash`
* Background-agent changes: checkpointed in the child session
* Later user edits: overwritten if the same path is restored; the response lists affected paths
* Symlinks: skipped
* Files over 8 MiB: recorded but not copied; reported as unchanged

Use version control for recovery beyond this tool-level checkpoint scope.

Rewind is refused in scheduled runs and `localcode run` pipes. It is also refused while a background child of the conversation is running.

### Sampling: `temperature`, `top_p`, `top_k`

A profile carries the whole sampling family, because a recipe names all three together — muse's vLLM recipe is temperature 1.0 with `top_p` 0.95 and `top_k` 64.

```json
{ "provider": "lmstudio", "model": "muse-glimmer-30b", "temperature": 1.0, "top_p": 0.95, "top_k": 64 }
```

Leave a field out to say nothing about it, which is what every profile written before these existed does. Zero is a value rather than an absence here: `top_k` 0 means "no limit" on vLLM, so it is sent.

| Setting | OpenAI-compatible | Anthropic | Bedrock |
|---|---|---|---|
| `temperature` | `temperature` | `temperature` | inference config |
| `top_p` | `top_p` | `top_p` | inference config |
| `top_k` | `top_k` — not in the OpenAI schema, a vLLM extension, sent only when asked for | `top_k` | `additionalModelRequestFields` |

All three are dropped while a Claude model is reasoning: the API decides how it samples then and refuses a request that also says. That is what lets one profile carry a sampling recipe and ask for reasoning without the two colliding. Values outside the `top_p` and `top_k` ranges are refused when the config loads rather than by the server in the middle of a turn; `temperature` has no load-time bound and is passed through as written.

### `/review`

`/review` reads what changed and says what is wrong with it. It modifies nothing.

| Argument | Reviewed |
|---|---|
| none | the uncommitted changes in the working tree, staged and unstaged together |
| `staged` | the staged changes |
| `head` or `last` | the most recent commit |
| anything else | handed to `git diff` as typed: a revision, a range, a branch, a path |

The range is named in the prompt rather than left for the model to work out, and a range that turns up empty is reported rather than quietly replaced with something else — a review of the wrong diff reads exactly like a review of the right one.

It is not `/debate`, which sends the work to other agents and runs rounds. This is one turn, by whoever is answering, about a diff.

**A `review` command of your own wins.** This is the one built-in that yields to a custom command and a skill of the same name, and the reason is that the name was in people's `.localcode/commands/` before the built-in existed — there was none, the documentation said to write one for exactly this, and they did. Taking the name now would silently replace a file somebody wrote and tuned for their repository with a template that knows nothing about it. Every other built-in comes first; see [the note on shadowing](#running-a-skill).

### `/redo`

`/redo` puts back the turn `/rewind` just undid — both halves: the exchange returns to model context, and the files the turn had written are written again.

It works because of *when* the copy is taken. Pre-images are kept as a matter of course, which is what makes undoing always possible; post-images are not kept, which is why redoing was not. During a rewind, immediately before each pre-image goes back, the turn's own result is still on disk, and that is the moment it is copied.

| Condition | Result |
|---|---|
| Straight after a `/rewind` | the turn comes back, files and all |
| After anything else has happened | refused: the conversation has moved on, and the undone turn is gone for good. Local commands like `/usage` do not count as moving on |
| Twice | refused: the second one has nothing left to put back |
| A file `/rewind` could not restore | it was never copied either way, and the report says so |

Coverage is exactly `/rewind`'s, from the other side: what a rewind could not restore, a redo cannot put back. `/redo` is refused in scheduled runs, while a background child is running, and while a turn is in progress — the same three refusals, for the same reasons.

Both `/clear` and `/rewind` are refused while the session has a turn in progress. They are not delivered to the model as text.

Built-in commands take precedence over custom commands and skills with the same name. Rename a conflicting `clear` or `rewind` command.

### `/model-invocable`

Whether the model may run commands itself. Daemon-wide, saved to config.json: turning it on in one conversation turns it on in all of them, and it survives a restart. **Off by default.**

```
/model-invocable on
/model-invocable off
```

When enabled, the model may request an opted-in built-in command, custom command, or skill. The command runs as a separate turn in the same conversation after the requesting turn ends.

Both the daemon-wide switch and a per-command opt-in are required:

| Kind | How it opts in |
|---|---|
| Built-in (`/compact`, `/usage` …) | named in config.json's `model_commands`, with the slash |
| Custom command | `model_invocable: true` in its own frontmatter |
| Skill | `model_invocable: true` in its own frontmatter |

Wildcards are not supported. Sensitive commands such as `/permission-skip-all` require an explicit entry.

Write names with or without the leading slash: a missing one is added, so `compact` opts in `/compact`, and a name that is not a command is simply never matched. The slash is refused only on the model's side: a `Command` call whose name lacks one is rejected. Custom commands and skills never appear in this list; they opt in from their own frontmatter under the bare name.

Commands containing `` !`shell command` `` cannot be model-invocable. The substitution executes during rendering, outside the `bash` permission check. Manual invocation remains available. Enabling `/model-invocable` lists refused commands and reasons.

> The model can select commands based on untrusted file contents, command output, or MCP results. Enable only commands whose automatic execution is acceptable. The switch and allowlist are not a prompt-injection guarantee.

A model-invoked command cannot invoke another command.

`/schedule` is held to two more rules when the model runs it. The prompt it books is sent to the scheduled run as text. Booking with it is refused inside a scheduled run. See [Scheduled tasks](#scheduled-tasks).

### `/usage` totals

Shows cumulative token counts per model for the current session, with no model call. **Token counts only, never dollar figures.**

`/usage` sums every API call since session creation, including repeatedly sent history. The status-bar context percentage describes the latest request instead.

Each model's line counts these kinds of token, because they are billed apart:

| Figure | What it is |
|---|---|
| `input` | Prompt the provider counted fresh. |
| `cache read` | Prompt the provider served from its prompt cache. Under a working cache this is most of the repeatedly sent history. Billed at the provider's cache rate, which on Anthropic's models is below the input rate. |
| `cache write` | Prompt the provider wrote to its prompt cache. Billed at the provider's cache rate, which on Anthropic's models is above the input rate. |
| `cache read or write` | Cached prompt a conversation logged by v0.145.0 recorded as one figure, without saying which of the two it was. |
| `output` | What the model wrote. |
| `total` | All of them. |

A cache figure appears only when a provider reported one. Anthropic and Bedrock report a read and a write. An OpenAI-compatible server reports a read when it sends `prompt_tokens_details.cached_tokens`, as OpenAI does and some compatible servers do, and never a write.

A fork copies the log of the conversation it was forked from. Its own `/usage` includes the calls in that copy. `/usage all` counts them once, under the conversation that made them. Deleting that conversation removes its calls from `/usage all`, the copies in its forks included, as deleting any conversation removes its own.

The Web UI's usage window draws the `/usage all` figures, read from the daemon (`GET /api/usage`), so the two always agree. Sessions no list shows count too: a sub-agent's, a scheduled run's, a debate reviewer's.

With no calls yet, it just says so.

An argument widens it past this conversation:

| Command | Counts |
|---|---|
| `/usage all` | every conversation this daemon holds |
| `/usage today` | everything since midnight, local time |
| `/usage week` | the last 7 days |
| `/usage month` | the last 30 days |

Archived conversations are counted: they are conversations that happened, and a total quietly leaving them out would be wrong in the direction nobody checks — the same reason a turn later undone still counts what it cost. The figures are read out of the conversations' own logs at the moment you ask, rather than kept as a running total somewhere else, so there is one place the truth lives. A log that cannot be read is named in the reply rather than skipped in silence.

### `/export`

`/export` writes this conversation to a Markdown file and reports the path. `/export <path>` chooses where; a directory means "in there, under the default name", which is what `/export ~/Desktop` means.

Written to a file rather than printed, because printing it would put a copy of the whole conversation inside the conversation — and the next request would carry it. Rendered from the conversation's own log rather than from a client's screen, so the two clients cannot produce different files from the same conversation, and an archived conversation exports as readily as an open one. An undone turn is not in the file, because it is not in the conversation.

The file is written `0600`, like the session logs: it is the conversation in one piece, in a directory somebody chose. Tool output longer than 4000 characters is cut, and the file says where.

### `/mcps`

`/mcps` lists every configured MCP server with whether it is connected and whether this conversation is using it. `/mcps off <server>` stops offering that server's tools here; `/mcps on <server>` puts them back.

Per conversation, like the permission switches and the effort: a server that is noisy or slow is noisy for the job in hand, and the only way to stop one before this was editing `config.json` and running `/reset-mcp` — which stops it for every conversation on the machine and needs a file edit.

Off hides that server's tools from the next request here. The server stays connected, because another conversation may be using it and reconnecting is the expensive part. A server added to the config later arrives on, which is what adding one means.

### What the transcript shows

Three switches, all daemon-wide and persisted, so the choice survives a restart and follows you to another browser. A preference kept in one browser is lost on the next machine, which is why none is per client.

| Command | Effect | Default |
|---|---|---|
| `/thinking [on\|off]` | Whether the clients paint the model's reasoning while it arrives | on |
| `/fold-thinking [on\|off]` | Whether a Muse model's reasoning is a labelled block that folds when the answer starts | on |
| `/timestamps [on\|off]` | Whether a time is shown beside each turn boundary in the Web UI | off |

`/thinking off` is about what the clients paint, not about what the model does or what is kept: turning it off hides reasoning rather than deleting anything. `/effort` is the one that changes how much reasoning there is. Turning it back on mid-turn shows the rest of the reasoning, because the switch is read where the text is painted rather than where it arrives.

What each client draws:

| Model | Web UI and desktop window | TUI |
|---|---|---|
| Model ID contains `muse`, `/fold-thinking` on | A block headed THINKING with its running time. The text shows under the header, held to six lines while it streams. When the answer starts, the block folds to one line: THOUGHT FOR 12s. Click the line to open it again. | A block headed "Thinking · 4s" with the last six lines of the reasoning. When the answer starts, it folds to "Thought for 12s". **Ctrl+O** opens every folded block and folds them again. |
| Every other model, or `/fold-thinking` off | The reasoning in a muted block, open above the answer | A `thinking` state on the busy line, and nothing in the transcript |

A Muse model reasons at length before every answer, often by restating the question first. Drawn open and unlabelled, that reasoning read as the start of the reply. The block keeps the two apart. It folds when its end arrives, when the answer's first text arrives, when the message ends, when a tool starts, when the next prompt arrives, or when the turn ends, whichever comes first. The time is the daemon's figure, from the block's first reasoning token to its end. A block that folds before its end arrives shows the client's own time since its first reasoning token. Ctrl+O's choice in the TUI lasts until the conversation is switched; a conversation opened in the TUI starts with its blocks folded.

A Muse model's reasoning block is written to the session log when it ends, whole, with its time, as one `thinking.block` event. A reload, a reconnect, or a conversation opened later draws each block folded where it was, and `/export` writes it as a folded `<details>` section. A block cut off by an error or a stop is kept as far as it got. The model is never sent a logged block: a history rebuilt from the log after a restart leaves it out, as the live history does. Other models' reasoning, and a Muse model's with `/fold-thinking` off, is broadcast only: a reload shows the answers without it.

The TUI shows no times on turn boundaries, so `/timestamps` does not affect the terminal.

The time goes on the turn boundary rather than on every line. A transcript is read as a conversation, and a column of times down the side of one is noise until the question is "when did this happen" — which is the question the switch exists for.

A finished `edit` or `write_file` shows what it changed, as removed lines (`- `) and added lines (`+ `), with one unchanged line around each change. The Web UI draws it in the tool's card, folded, up to 100 lines. The TUI draws up to 20 lines in the transcript, and says how many more there are.

| Call | What is shown |
|---|---|
| `edit` | The replaced text and the new text, from the call's own arguments |
| `write_file` that created a file | Every line, as added. Only under Smart Agent, whose result says the file was created. |
| `write_file` that replaced a file | Since v0.184.0, the lines that changed. The file's old text is recorded beside the result, matched line by line against the new one, and a run of unchanged lines between two changes is shown as its count (`⋯ 12 unchanged lines`). The old text is recorded only for a file of text of at most 64 KiB, and either side over 400 lines shows no diff. It goes to the clients and the session log, never to the model. |

The TUI draws a diff row's control characters as escapes (`\x1b`, `\u202e`), as a permission prompt does, so a file's text never acts on the terminal. A carriage return that ends a line, a CRLF file's line end, is not drawn.

### Replies in the terminal

The TUI draws the model's replies as markdown: CommonMark, with GitHub's tables, strikethrough, task lists and bare links. The drawing exists only on the screen. The reply is kept as the model wrote it, so `/export` and the session log hold the markdown.

| Written | Drawn |
|---|---|
| `# Heading` | Bold, without the `#` |
| `**bold**`, `*italic*`, `~~struck~~` | Bold, italic, struck through. A style inside another keeps both. |
| `` `code` `` | Green |
| A fenced or indented code block | Two columns in from the margin, never reflowed. Keywords, strings, numbers and comments are tinted for Go, JavaScript and TypeScript, Python, shell and JSON. |
| `- item`, `1. item`, `- [ ] task` | `•`, `1.`, `☐` and `☑`, with nested items under their parent |
| `> quote` | A faint bar at the left |
| `[text](https://example.com)` | The text underlined, then the address in parentheses |
| `![alt](address)` | `[alt]`, then the address |
| A table | A box, its columns aligned as the delimiter row says and its cells wrapped to fit the window. A table whose columns cannot share the width is drawn one row at a time, a `header: value` line per cell. |
| `---` | A faint rule across the window |
| HTML | Shown as written |
| `$\rightarrow$` and other LaTeX symbols | The symbol (`→`). A formula with no plain-text form keeps its dollars. Code is left alone. |

* Prose wraps to the window. A word wider than the window gets a line of its own and is not cut.
* An indented line straight after a line of prose continues the paragraph, as CommonMark has it. Code keeps its lines in a fence, or after a blank line.
* A control character in a reply is dropped, so the terminal never obeys an escape sequence a model wrote.

### Where localcode may connect

Permission rules answer "which tool, on which path". They say nothing about destinations, and a model with a shell can reach anything the machine can.

`network.egress` bounds the half localcode can actually enforce: **its own** outbound connections — the model providers, remote MCP servers, the update check.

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

* A bare name matches that host exactly. `*.base` matches any sub-domain of `base` and `base` itself, and that is the only wildcard. A rule with a scheme or a port in it is refused when the config loads, rather than silently matching nothing.
* Loopback is always allowed and needs no entry — a local model server is the case this project is built around, and the daemon talks to itself.
* `enforced: false` leaves the list inert, so it can be written and read back before anything depends on it. Enforcing an empty list is refused: it would turn off every provider, which is not what turning it on means.
* Global against project: unlike `permission` and `mcp_servers`, which merge entry by entry, a project config.json's `network` block replaces the global one entirely. A project carrying any `network` object discards the home directory's egress allow list, so a project can widen or switch off what the global file enforces.
* A refused connection says which host and where to change it. "Not allowed" and "no route to host" are different problems, and one reported as the other is debugged for hours.
* A request sent through a proxy is checked twice: its destination when the proxy is chosen, and the proxy's host when it is connected to. Both must be allowed. This applies to `HTTPS_PROXY`, and to the Windows proxy settings the update check follows. See [Proxies and networks that block GitHub](#proxies-and-networks-that-block-github).

**What it does not cover**, stated plainly because a partial control described as a complete one is worse than none:

| Not covered | Why, and what does bound it |
|---|---|
| A shell command's own connections | `curl`, a package manager, a test suite that calls an API: a separate process with its own sockets. Nothing inside this program can stop those. Refusing to *run* commands whose names look networked would be theatre — a script, a different binary name, or a here-document defeats it in seconds. What bounds them is the permission prompt on `bash`, and below that the operating system: a firewall, a network namespace, or a proxy the child inherits. |
| An MCP server started as a subprocess | Same reason: it is a child process. A *remote* MCP server is reached by localcode itself and is covered. |
| The [browser](#browser)'s pages | Chrome or Edge is a child process and opens its own connections. What bounds it is a `deny` rule for `browser`: the browser sends no HTTP request to a URL it matches. WebSockets are not checked. The browser is off unless the setting is on. |
| [SSH](#ssh) connections past the first hop | localcode applies `network.egress` to the first host it dials for SSH. The hops after a jump host are dialed by that host. A command run in an SSH terminal is a process on another machine. |

### What a session log holds, and who can read it

A session's log is the conversation: every prompt, every reply, every tool result, and a Muse model's reasoning blocks while `fold_thinking` is on. Since v0.184.0 it also holds what a file held before a `write_file` replaced it, when that was text of at most 64 KiB, for the clients' diff. The model is not sent that text. Compaction adds one more — the summary is recorded in full so a restart can rebuild the model's history from it, which means a condensed copy of everything above it lives in a single event.

Logs are written `0600` in a `0700` directory under `~/.localcode/sessions`, so on a shared machine no other account can read them. Opening a store also narrows a directory and the `.jsonl` and `.meta.json` files already in it, because a directory keeps the mode it was created with and every conversation written before this was `0644` in a `0755` directory. Files the store does not write are left alone. Narrowing is best effort: a store that refused to open over a permission it could not change would be a worse answer than one whose modes are as they were.

Retention is manual and deliberately so. Nothing is deleted on a timer — a conversation is yours until you remove it — and the ways to remove one are the delete button, `/delete` in the terminal, and deleting the files under `~/.localcode/sessions` directly. `/archive` is not deletion: it hides a conversation from the list and keeps everything.

### `/llm-doctor`

For a local muse or gemma behind vLLM or another OpenAI-compatible server. When the same model answered well yesterday and loops today, this is how a client finds out what changed on the server, and what it cannot find out.

| Step | What it does |
|---|---|
| Server facts | `GET /v1/models` for the model id and `max_model_len`. On vLLM, `/version` and `/metrics` for the version, the KV cache dtype, preemptions, cache use, queue depth, and how many requests finished by `stop` against `length`. An endpoint that is not there is reported as not offered. |
| Reasoning placement | Whether the server put the model's reasoning inside the answer as `<think>…</think>` rather than in `reasoning_content`. The canaries judge the answer with that block split off, an empty block included. A change against the baseline is reported only when both runs saw reasoning; a baseline kept before the placement was recorded says nothing about it. |
| Fingerprint | The `system_fingerprint` on the answer itself, which on vLLM names the build and the parallelism it was started with. It arrives through the chat endpoint, so behind a gateway that routes nothing else it is often the only server fact there is. |
| Canaries | Four fixed requests, each with a known right answer: a tool call that must come back structured, a one-line code fix, an exact one-word reply, and a count that must stop on its own. Each is sent twice and judged pass, FAIL, or inconclusive. |
| Sampling | Muse is sent temperature 1.0, `top_p` 0.95 and `top_k` 64, with `Reasoning strength: high` in the system prompt, because that is what its own vLLM recipe asks for and it warns against greedy decoding. Gemma is sent temperature 0 with a seed. The report names the sampling it used. |
| Baseline | `/llm-doctor baseline` keeps the last run as the reference for this model. Later runs list what differs: server facts, the fingerprint, each canary's verdict, and localcode's own version, so a change on the client side is named too. |

The command exists only for models whose name contains `muse` or `gemma`; on another model it says so and sends nothing. Runs are kept under `~/.localcode/doctor/`, one file per model, and a failing canary's request is written beside them so whoever runs the server can replay the same bytes with `curl`. When the profile carries an `api_key`, the printed `curl` line names the `Authorization` header with a blank where the key goes; the key itself is never printed. The headers in the provider's [`headers`](#provider-headers) block are named the same way, with a blank where each value goes.

Two verdicts are withheld rather than guessed. A canary whose whole token budget went to reasoning, in `reasoning_content` or in a `<think>` block the server left in the answer, never produced an answer to judge, and a canary that passed on one of its two runs and failed on the other has measured a coin toss. Both are reported as inconclusive, and neither counts as a pass or a failure against the baseline. A verdict that moves into or out of inconclusive is still listed as a difference.

What the report can say is "the server reports different facts than at the baseline" and "the same request now gets a different answer". The cause is in the server's startup flags and logs, which a client cannot read, and the report does not claim one. The first run is not made the baseline by itself: a run taken while the model is misbehaving would make the next healthy one look like the change.

### `/context`

Shows what is actually in the request this session would send next, and what is not, with no model call.

Each prompt asset has a stable ID, source, trust class, request position, and inclusion condition. `/context` reports:

* Included assets, sizes, and inclusion reasons
* Totals by category
* External content classified as data
* Cache-order warnings
* Tool schemas by built-in group and MCP server
* Conversation size, reserved answer space, and context-window limit
* Where the context-window figure came from: set by `context_window` in config.json, reported by the server, or guessed from the model name because the server did not report one. A guessed figure carries a hint to set `context_window` on the profile.
* What the next reply actually gets, when the window shrinks it below the reserved answer space.

`/context all` adds excluded assets and reasons. It lists individual conversation sources. The short form groups tool-result sources into a count after twelve entries.

Only identities, sizes, and reasons are printed. Asset bodies, project instructions, and hook-injected content are not printed.

Two assets exist only with [Smart Agent](#smart-agent) on, because both tell the model something the harness knows and it cannot see:

| Asset | What it says |
|---|---|
| `smart.verify_policy` | Whether this session runs commands without asking. With permissions skipped, the model is told to run the project's checks and report what they said. Otherwise it is told to finish the change and offer the command, since every run costs the person an approval mid-thought. Test-related tasks are excepted in both modes. |
| `session.context_left` | How many tokens are left in the window, with separators, plus advice to read in ranges under 25 percent and to stop and describe the next step under 10 percent. Written only from usage the server actually reported, never from an estimate. Last in the assembly order, and the only turn-dynamic asset in the system block, so the cacheable prefix in front of it is unaffected. |

When the model asks a question with `ask_user`, the turn keeps running and waits. In the TUI the question and its numbered options appear below the prompt box: press the number to answer, or type an answer in your own words and press enter. In the Web UI the question appears in the transcript and the next message you send answers it. An answer that fails to reach the daemon puts the question back, so the next message answers it again. It is not put back when the daemon says it is not waiting on the question; once the daemon says nobody is, the question's line says `(left unanswered)` in place of the invitation to reply, and the next message is an ordinary prompt. The model asks one question at a time, and a turn ends only after its question is resolved, so a new question or the end of a turn does the same to an older question still open. The TUI lets go of such a question at the end of a turn as well. The question is set at the size of the model's replies and follows the Reading text size, not the Interface one. Cancelling the turn cancels the question.

With Smart Agent on, compaction also names what its summary replaced. A skill body, a custom command's expansion, a spliced file and an instruction typed mid-turn all live in the conversation rather than in the system prompt, so replacing the history removes them. The summary ends with a line listing them (up to six, then a count) and telling the model to load again anything it is still working from. The `compacted` event records the same list under `replaced_assets`.

Token counts are character-based estimates. Korean and Japanese may use substantially more tokens than the estimate.

The turn log records `prompt_manifest`, `prompt_assets`, and `prompt_untrusted`. Full records are stored in `~/.localcode/manifests/` with trace retention. `/context <id>` reads a past request's inclusion reasons, exclusions, hashes, warnings, and provider lowering. Bare `/context` describes the next request; `/context <id>` describes a recorded request.

The same manifest ID on a different model family indicates reuse of the same prompt assembly.

### The switches

The following daemon commands work in both clients.

**Daemon-wide**, saved to config.json:

| Command | Setting | What it does |
|---|---|---|
| `/smart-agent` | `smart_agent` | The work-order prompt, the enhanced tools (paged reads, `update_plan`, `ask_user`), the fallback chain, the trace, the prompt cache markers and the guards. It delegates nothing. See [Smart Agent](#smart-agent). |
| `/browser` | `browser` | The web browser shown in the desktop window's browser panel, for the model to work in. See [Browser](#browser). |
| `/browser restore` | `browser_restore` | Whether a restart opens each conversation's browser tabs again. See [Restoring after a restart](#restoring-after-a-restart). |
| `/ssh` | `ssh` | SSH connections for the model to work in, shown in the SSH panel. Off closes every connection. See [SSH](#ssh). |
| `/ssh restore` | `ssh_restore` | Whether a restart opens each conversation's SSH connections again. See [Restoring after a restart](#restoring-after-a-restart). |
| `/powershell` | `powershell` | PowerShell terminals on this computer for the model to work in, shown in the PowerShell panel. Windows only. Off closes every PowerShell terminal. See [PowerShell](#powershell). |
| `/rdp` | `rdp` | Remote desktops for the model to work in, shown in the remote desktop panel of the desktop window on Windows. Off closes every connection. See [Remote desktop](#remote-desktop). |
| `/orchestrate` | `orchestrate` | Delegation: the specialist roster, `Task`, the background pair, the delegation policy and the Orchestrate tool. Reports the agents it can delegate to, or says why there are none. See [Orchestration](#orchestration). |
| `/auto-delegate` | `auto_delegate` | Sends matching prompts to a cheaper agent. See [Auto delegation](#auto-delegation). |
| `/keep-going` | `keep_going` | Automatic Muse-model continuation. See [A model that stops mid-task](#a-model-that-stops-mid-task). Also on the settings Behavior tab. |
| `/fold-thinking` | `fold_thinking` | A Muse model's reasoning as a labelled block that folds when the answer starts. See [What the transcript shows](#what-the-transcript-shows). Also on the settings Behavior tab. |
| `/thinking` | `show_thinking` | Whether the clients paint the model's reasoning. See [What the transcript shows](#what-the-transcript-shows). |
| `/timestamps` | `show_timestamps` | A time beside each turn boundary in the Web UI. See [What the transcript shows](#what-the-transcript-shows). |
| `/repeat-limit` | `repeat_limit` | How many steps that only repeat earlier tool calls end a turn. Off by default. See [A model that repeats itself](#a-model-that-repeats-itself). Also on the settings Behavior tab. |
| `/auto-compact` | `auto_compact_enabled`, `auto_compact_percent` | Auto-compaction. A number sets the threshold and turns it on: `/auto-compact 70` compacts past 70% of the context window. The default threshold is 50%. |
| `/model-invocable` | `model_invocable` | Whether the model may run commands itself. Off unless set; each command still needs its own opt-in. See [/model-invocable](#model-invocable). |

**Per conversation**, saved with the session. config.json holds their defaults. See [The four switches](#the-four-switches):

| Command | Switch | What it allows without asking |
|---|---|---|
| `/permission-skip-all` | `skip_all` | Everything, the workspace boundary included. |
| `/permission-skip-tools` | `skip_tools` | Every tool prompt, and not a path that leaves the workspace. |
| `/read-outside` | `read_outside` | Reading outside the workspace. `mem-clear` forgets approved directories. |
| `/write-outside` | `write_outside` | Writing outside the workspace. `mem-clear` forgets approved directories. |

Two more commands book work for later. See [Scheduled tasks](#scheduled-tasks):

| Command | What it does |
|---|---|
| `/schedule` | `/schedule <when> <what to do>` books a prompt; `/schedule cancel <id>` removes one. A repeating time works too, with `--times`, `--until` and `--keep` after the request. |
| `/show-scheduled-task` | Lists this conversation's booked tasks. |

Toggle commands accept no argument to invert the current value, or `on` and `off` to set it explicitly.

Dedicated daemon-wide commands save to config.json. Per-conversation commands save with the session. `/config` changes apply only to the running daemon. If persistence fails, the runtime change still applies and the response reports the failure.

Replies report inactive configurations, such as orchestration without profiles for the specialists or auto-delegation without a configured target. `/permission-skip-all on` warns that shell commands and external paths no longer prompt. Explicit `deny` rules still apply.

`/config` still works and still lists all four settings including `auto_compact`.

Three daemon commands report on the running install rather than changing it:

| Command | What it does |
|---|---|
| `/status` | What is attached to this daemon: every configured MCP server with whether it is connected, degraded or disconnected and the last error when there is one, then the skills, the custom commands, the profiles with the model each names, and the workspace. The MCP half is the reason it exists — a server that fails to connect used to say so only in the Web UI's indicator, so a terminal had no way to see that one was down, let alone why. |
| `/debug` | One plain block naming what this build is, to paste into a bug report: version, platform and Go runtime, session, agent, model, effort and where it was set, workspace, config path, how many MCP servers are configured and how many connected, and the skill and command counts. Deliberately unstyled, because the whole use of it is being copied somewhere else. |
| `/workspace` | The directory this conversation works in. `/workspace <path>` moves it, taking `~` and relative paths, and refuses anything that is not an existing directory. The Web UI's workspace button does the same thing through the same resolver; before this command there was no way at all to move a conversation from the terminal. Held while a turn is running, for the reason `/clear` and `/rewind` are: a relative path resolved either side of the move would land in a different project. |

Four more daemon commands act on the running install:

| Command | What it does |
|---|---|
| `/update` | Installs the newest release and moves this daemon onto it without restarting what you are looking at: the new version takes the address, this one finishes whatever is running, and the next message goes to the new one. In the desktop window the page reloads onto the new version and the window stays open. See [Handing over](#handing-over). Where a handoff is not available, a daemon reached over `--server`, it installs through the platform's installer or restarts instead, and refuses while anything is running anywhere on this daemon, naming what it found. The download is checked against the release's SHA-256 before it is run. |
| `/llm-doctor` | For a muse or gemma on an OpenAI-compatible server: what the server reports about itself, four canaries sent twice, and what differs from the baseline kept with `/llm-doctor baseline`. See [`/llm-doctor`](#llm-doctor). |
| `/reset-mcp [server]` | Stops the MCP servers, re-reads their configuration from config.json, reconnects, and swaps the tools. A server removed from the file takes its tools with it; one added while the daemon runs connects. The status indicator follows. With a server's name, reconnects that server alone with the configuration it is running, lists its tools again and replaces them, and leaves the other servers connected. The reply says whether it came up, and why not. A server whose retry failed has no tools until a retry succeeds, and a call that was already running does not reconnect it on its own. A call running when `/reset-mcp` stops the servers fails, and says to make the call again. An edited config.json is read only by the form with no name. |
| `/reset-skills` | Reloads skills and custom commands from disk, against the live workspace. A skill or command installed or edited mid-run applies immediately, and the name completes like any other. |

### Other local commands

These commands are recognized by the client or the daemon rather than sent to the model as ordinary text. Most start no model turn, but two do: `/skill <path>` runs the file's body as a turn, and `/debate` books rounds of them. Client-only commands do not enter the event log.

| Command | Effect |
|---|---|
| `/help` | Lists available commands instantly, no model call |
| `/version` | Shows the version of the **daemon** you are attached to, from `GET /api/version`. With `--server` against a remote daemon this is that daemon's version, which can differ from your local binary. |
| `/agent` | Lists registered agents; `/agent <name>` switches. See [Switching agents](#switching-agents-with-tab). |
| `/model` | Which model answers, apart from which agent does. Bare, it reports the model in force and every profile this config can reach. `/model <profile>` points this conversation at that profile's model and keeps the agent — its prompt, its tools, its permissions — so answering on a bigger model no longer means writing a second agent that is the first one with another profile. `/model <agent>` still switches agent, which is what the command always did. `default` goes back to the agent's own. **TUI:** bare opens a picker with agents and models in one list. The choice is kept per agent, survives a fork, and both clients follow it. |
| `/session` | **TUI.** Opens a list of conversations to switch to. `/session <id>` switches directly. The Web UI has the left panel instead. See [Switching sessions](#switching-sessions). |
| `/skill` | Lists registered skills; `/skill <path>` runs a skill file for this turn without installing it. See [Running a skill](#running-a-skill). |
| `/commands` | Lists the custom commands registered from the six commands directories under the project and the home directory (`commands/*.md`, or `command/*.md`). See [Custom commands](#custom-commands). |
| `/tasks` | **TUI.** Lists background tasks in this session. The Web UI has the right panel instead. See [`/tasks`](#tasks). |
| `/smart-agent` | Toggles the Smart Agent bundle and saves the choice. `/smart-agent on\|off` sets it outright. Answered by the daemon, so both clients have it. See [The switches](#the-switches). |
| `/auto-delegate` | Toggles auto-delegation the same way. |
| `/browser` | Toggles the browser the same way. Off closes the browser and every tab in it. See [Browser](#browser). |
| `/ssh` | Toggles SSH the same way. Off closes every SSH connection. See [SSH](#ssh). |
| `/powershell` | Toggles PowerShell the same way. Off closes every PowerShell terminal. Windows only. See [PowerShell](#powershell). |
| `/permission-skip-all` | Allows every prompt in this conversation, the workspace boundary included. |
| `/permission-skip-tools` | Allows every tool prompt in this conversation, and still asks before a path leaves the workspace. |
| `/read-outside` | Reading outside the workspace: `on`, `off`, or `mem-clear` to forget the directories approved at a prompt. See [Leaving the project](#leaving-the-project). |
| `/write-outside` | Writing outside the workspace, the same three arguments. |
| `/schedule` | Books a prompt for later: `/schedule <when> <what to do>`. Runs only while localcode is running. See [Scheduled tasks](#scheduled-tasks). |
| `/show-scheduled-task` | Lists the prompts booked for later in this conversation. |
| `/debate` | `/debate <reviewer>[,<reviewer>] [rounds] <task>`. Author and reviewer iterations. Also available through natural language or the **debate** button. See [Debate](#debate). |
| `/repeat-limit` | `/repeat-limit [on\|off\|<steps>]`. How many nothing-new steps end a turn; `on` is 3, `off` (the default) never ends one for it. Bare, reports the ceiling. See [A model that repeats itself](#a-model-that-repeats-itself). |
| `/debug-log` | Daemon-wide and never saved: toggles writing every model request and response to a file per prompt, with every conversation writing into its own workspace. Off at every start. See [Debug log](#debug-log). |
| `/effort` | `/effort [off\|low\|medium\|high\|xhigh]`. Conversation reasoning level, kept per model. `default` restores the profile setting. See [Effort](#effort). |
| `/redo` | Puts back the turn `/rewind` just undid, files included. See [`/redo`](#redo). |
| `/effort-set` | **TUI.** Lists the levels the current model tells apart and takes a choice. `/effort-set <level>` sets one directly. The Web UI has the `effort:` control instead. See [Effort](#effort). |
| `/new` | **TUI.** Starts a conversation and switches to it. The Web UI has its New button. |
| `/rename` | **TUI.** `/rename <title>` names this conversation. The Web UI has the **rename** button on the session card. |
| `/fork` | **TUI.** Copies this conversation into a new one holding everything so far, and switches to the copy. The Web UI has the fork button. |
| `/delete` | **TUI.** Deletes this conversation for good. No confirmation step: `/archive` is the reversible one and sits beside it. See [Archiving a conversation](#archiving-a-conversation). |
| `/archive` | **TUI.** Puts the conversation you are in away; it keeps everything. See [Archiving a conversation](#archiving-a-conversation). |
| `/retrieve` | **TUI.** Brings an archived conversation back; `/retrieve <id>` takes one directly. See [Archiving a conversation](#archiving-a-conversation). |
| `/exit`, `/quit`, `/q` | **TUI.** Leaves, same as `exit`. |
| `exit`, `quit`, `:q` | Quits the TUI, same as Ctrl+C on an empty prompt. A bare `q` is an ordinary message: one letter is too easily something you meant to say, and `/q` covers the habit. In the Web UI, `exit` and `:q` only print a note, since a browser cannot quit the program. Close the tab yourself. `quit` there is an ordinary message to the model. |

Seven of those names are aliases for commands that already existed, kept because they are the words people arrive typing: `/agents` for `/agent`, `/models` and `/mo` for `/model`, `/sessions`, `/resume` and `/continue` for `/session`, and `/clear-session` for `/new`. They do not appear in `/help`, which lists one name per command.

## Part 5. Sessions

Sessions retain conversations across client and daemon restarts. Archive to hide a session without deleting it. Delete permanently removes the session and its descendants.

### Switching sessions

Sessions persist as append-only event logs. Reopening a client or restarting the daemon restores the conversation.

* **TUI**: at startup, if any session exists, the terminal lists them with session ID, agent, and the time of the last activity (creation time for a session with none). Enter a number to resume, or `n` or an empty line to start fresh. From the same screen, `d<number>` such as `d1` deletes one session and reshows the list, and `da` deletes every session after you type `yes` to confirm.
* **TUI, once running**: `/session` opens the same choice without restarting. Arrow keys move, Enter switches, Esc cancels. Switching clears the screen and replays the chosen conversation from its own log; the prompt recall history goes with it, since it belonged to the conversation you left.
* **Web UI**: click a session in the left panel. The transcript and workspace switch together. See [Left panel: sessions](#left-panel-sessions).

`GET /api/sessions` returns the same list. Background tasks are `visible:false` and do not appear there. Use `GET /api/sessions/{id}/tasks` for those.

### Archiving a conversation

Archiving removes a conversation from the active list without deleting its contents. Retrieve it to resume work.

| Where | Archive | Retrieve |
|---|---|---|
| Web UI | The `archive` button on the card, or drag the card onto the Archive header at the bottom of the panel | Open the Archive section and press `retrieve` |
| TUI | `/archive` puts the conversation you are in away | `/retrieve` offers a picker of the archived ones; `/retrieve <id>` takes one directly |
| API | `POST /api/sessions/{id}/archive` | `POST /api/sessions/{id}/retrieve` |

The Archive count refreshes on initial load and after every archive or retrieval, including changes from other clients.

`GET /api/sessions?archived=1` returns archived sessions in the same row format as the active-session endpoint.

#### What archiving keeps

Archiving preserves the title, workspace, permissions, effort, list rank, and event log. `GET /api/sessions/{id}` and its event stream remain readable.

Group membership is kept too, though an archived session shows in no group while it is away — it is not in the panel. Retrieving it puts it back where it was.

SSH connections are not kept either. Archiving or deleting a conversation closes its SSH connections. See [SSH](#ssh).

Browser tabs are not kept on the shelf. Archiving closes the conversation's tabs, and those of its background tasks, the browser panel opens none while it is archived, and retrieving it starts with none, as a new conversation does. Deleting a conversation closes its tabs too.

The log continues accepting completion and missed-schedule events. Archived sessions cannot start new work.

An archived conversation's event log stays on disk, and so do the logs of the background tasks and scheduled runs that happened inside it. The daemon reads none of them at startup and replays none of them into memory; the session list is built from the metadata file beside each log. The first request that needs the events reads them, which is normally the retrieval. On a home with 5 active and 100 archived conversations of 3,000 events each with two background tasks apiece, this is the difference between a daemon that answers in 2.9s holding 1.8 GB and one that answers in 0.18s holding 109 MB.

Work booked for later is not rebuilt at startup either, for the same reason. On a running daemon an archived conversation's bookings stay armed, and one whose moment arrives is marked `missed` then, as it always was. After a restart there is nothing armed: retrieval rebuilds the rows and marks anything whose moment passed on the shelf as `missed` at that point, giving the archiving as the reason. A conversation that is never retrieved gets no row.

#### What it refuses, and with what

| Request | Answer |
|---|---|
| Send a message | 403 |
| Start a background task | 403 |
| Book a scheduled prompt | 403 |
| A booking made before it was archived | Never runs. It is marked `missed`: at its own moment if the daemon has not restarted since, and otherwise when the conversation is retrieved |
| Switch its agent | 403 |
| Upload a file to it | 403 |
| Name it in a reorder | 400 |
| Set its group | 400 (the group it had is kept and comes back with it) |

Archived-session work requests return 403. Clients reserve 409 for a running turn and would otherwise queue a request that cannot run.

#### When archiving is refused

| Going on in it | What happens |
|---|---|
| A turn | 409. Answer or cancel it first, including a permission prompt it may be waiting on. |
| A background task | 409, naming the tasks. Wait for them or cancel them. |
| A scheduled run | 409, naming the entries. |

Archiving does not cancel active work. Finish or cancel it before archiving.

A scheduled run that starts between the active-work check and the archive flag may finish in the archived conversation. Its results remain in the log.

#### The other edges

| Detail | Behavior |
|---|---|
| Order | Retrieval restores the previous relative rank. Reordering while archived may change the exact position. |
| Future scheduled prompt | Never runs. Marked `missed` at its own moment while the daemon that armed it is still up, and otherwise at retrieval. Retrieval does not run it late. |
| Background task sessions | Cannot be archived independently. They go on the shelf with the conversation: their logs are not read at startup and their bookings are not rebuilt until it is retrieved. |
| Restart | Archived stays archived. A session file written before this feature existed has no flag and loads as active. |
| Memory | Archiving releases in-memory conversation history. Retrieval reloads the log. Uncollected task results remain available. |
| Delete all sessions | Removes archived conversations too. The confirmation says so. |

### Referring to another conversation with `#<name>`

Use `#<name>` to refer to another conversation on the same daemon. The model receives its identity and may read it with `session_read`.

```
#S2 has the final report. Check it against the file in this workspace.
```

Reference forms:

| Form | Matches |
|---|---|
| `#S2` | a session id, or a title with no spaces |
| `#"the parser rewrite"` | any title |

Resolution order: exact ID, exact title, then unique title prefix. Ambiguous matches are listed for the user to choose.

A reference adds the session identity, workspace, and `session_read` instructions, not its transcript. The model may read it as a tool result. Referenced transcript text is data: nested `#` references do not resolve and slash commands do not execute.

Reference limits:

* Unmatched, ambiguous, and self-references produce a notice without blocking the turn. Numeric issue references such as `#42` and Markdown `# ` headings are ignored.
* Archived conversations remain readable.
* Cross-project references identify both workspaces and warn that paths belong to the referenced project.
* Maximum five references per message. Additional references are counted in a notice.
* Background sessions cannot be referenced; use `/tasks` (TUI-only).
* Delegated prompts do not resolve references, and sub-agents do not receive `session_read`.
* Auto-delegation skips prompts containing session references.
* Right-arrow completion includes active and archived conversations and replaces only the word at the cursor.

### Renaming and deleting sessions

Sessions are identified and resumed by ID, so a `title` is purely for display.

| Action | API | Also available from |
|---|---|---|
| Rename | `POST /api/sessions/{id}/rename` with `{"title": "..."}` | The rename button on the session card in the Web UI left panel, or `/rename <title>` in the TUI for the current conversation |
| Delete one | `DELETE /api/sessions/{id}` | The delete button per session in the Web UI, `/delete` in the TUI for the current conversation, or `d<number>` in the TUI startup picker |
| Delete all | `DELETE /api/sessions` | The delete all button in the Web UI, or `da` in the TUI startup picker |

* Rename records `session.renamed`.
* Delete permanently removes JSONL and metadata files.
* Delete returns 409 when the target has an active turn.
* Deleting a parent stops all descendants, waits for them to finish stopping, and removes their logs and metadata.
* A stopped task returns a stopped outcome, not an empty answer.
* New delegation is refused once deletion begins. Delegation already admitted is included in deletion.
* Delete all returns 409 without deleting anything if any session has an active turn. Running background work is stopped first.
* While delete all runs, new turns, sessions, and forks return 409. Already admitted operations are awaited and included. Fork admission covers source-history reads as well as creation.

### Context window management

Provider token usage is recorded as a `usage` event at turn end. Bedrock, Anthropic, and OpenAI-compatible servers with `stream_options.include_usage` supply these values.

The event includes input and output tokens, the cached prompt and its split into cache read and cache write, context limit, percentage used, and tokens per second. The context limit uses [internal/modelinfo](../internal/modelinfo/modelinfo.go), with a 128000-token default for unknown models. Both clients use this event for their status bars.

Both clients draw a bar beside the percentage: ten cells in the TUI, a 48-pixel bar in the Web UI since v0.184.0. The bar's scale is the whole window, 0 to 100%. Auto-compaction at its default of 50% happens when the bar is half full. The bar takes the line's colour: amber past 70% and red past 90%. A percentage over 100 fills the bar and is shown as reported.

The percentage counts the whole prompt the provider read, including the part it served from its prompt cache, and the reply, which the next request carries. Anthropic, Bedrock, and an OpenAI-compatible server that sends `prompt_tokens_details.cached_tokens` report the cached part apart from `input_tokens`, which covers only what was counted fresh, and `input_tokens` stays that figure because it is what was billed at the full rate. The event carries the cached part as `cached_input_tokens`, and `measured`, the daemon's own character-based estimate of the same messages, so a session restored from its log can size its next request the same way a live one does.

The next request is sized against what the conversation holds now: the provider's count for the messages it covered, plus an estimate of anything appended since, such as a tool result. Replacing the history (a compaction, `/clear`, a rewind, a debate's collapse) drops the count, and the next request is sized from the estimate until the server reports again.

Automatic compaction runs on the next message once the conversation reaches the threshold. The default is 50%, and `/auto-compact <percent>` changes it. The measure differs from the status-bar percentage, which is the provider's count of the last request and its reply:

* It starts from the provider's count for what that count covered, and adds an estimate of text appended since, such as the output of a `!` command.
* Images appended since the count are left out. Their cost depends on their size and on the model, and a compaction replaces every image with a note, so the images just pasted into a retried turn are not summarized away on an estimate. Images the count covered are in it.
* The model's reasoning is left out of every estimate. The live conversation keeps it and a conversation restored from its log does not, and the two decide the same way.
* It follows the system prompt and the tools the next message is sent with. A count taken under a longer system prompt or more tool definitions (another agent, Smart Agent on, MCP tools since removed) is shifted by the difference, estimated, before anything is decided from it.
* The model's reasoning in the last reply is left out of the count as well: it is billed, and `/usage` counts it, but it is not sent back. Where the server reports the reasoning's size it is taken off; otherwise the streamed reasoning is estimated and taken off.
* With no count, for example after `/rewind`, the conversation's text is estimated and its images are left out.
* A count restored from a log written before v0.145.0 decides alone, as it did then.
* It is measured against the window of the profile the next message goes to.

A conversation that reaches the threshold is still not compacted in three cases:

* It is no longer than what a compaction would put in its place, the summary's header and notes. Tool definitions can put one short exchange over the threshold, and nothing a compaction does would shrink it.
* It is a previous compaction's summary, and the text that followed the summary is no longer than the summary.
* The system prompt alone reaches the threshold, so no compaction can bring the conversation under it. It then compacts once the conversation is half the room the system prompt leaves, rather than on every turn.

When automatic compaction is enabled, one summary replaces the model history before the new message is sent. The transcript retains the original history and records the compaction. A request that still overflows is summarized and retried, as described below.

The context gauge does not include all reserved output space. The following controls handle oversized requests:

| Guard | What it does |
|---|---|
| `max_tokens` is clamped | Every request asks for only what is left of the window, so the reply cap cannot be what pushes a request over. Never below 1024, so a nearly full window still gets an answer rather than a fragment, and never above the profile's own `max_tokens`. A reply that hits its cap is followed by a notice naming which limit cut it, the profile's `max_tokens` or the window, and prescribing only a change that would let the next reply run longer: raise `max_tokens` on the profile, `/compact`, both when neither works alone, or a larger `context_window` when the window cannot give more to any request. A notice that blames the window says where the window figure came from. A tool call in a reply that hits its cap is not run. It is answered with a result that says so, and a call whose arguments were cut off goes into the history with `{}` as its input. |
| Tool output is capped | One tool result may take at most a quarter of the window. The start and the end are kept and the gap is described, so the model knows to read a file in ranges rather than believing it saw all of it. Without this, `read_file` on a large file or `bash` running `cat` could exceed the whole window inside a single message, which no summarizing or dropping can undo. |
| The summary request fits the window | The summary may be at most 4096 tokens. It gets less where the system prompt, the instruction and the conversation leave less room: never below 1024, and a long conversation is trimmed rather than given the summary's room. Where the system prompt and the instruction leave no room for 1024 tokens of summary, nothing is sent and the compaction fails with that reason. |
| The summary is bounded | A compaction keeps at most 5120 tokens of the summary the model wrote: the 4096 the request allowed, plus a quarter for the difference between the model's tokenizer and the daemon's estimate. A request that allowed less keeps a quarter more than it allowed. A longer one is cut so that it and a note saying so fit in that length. The notice under a cut-off reply prices `/compact` against 5120, the bound over every request, so what it promises is what the next request can do. |
| A refused turn is summarized and retried | Not the end of the turn. The transcript says it happened, and the turn carries on. |
| Still refused, it is trimmed | Whole messages go from the oldest end, and the remaining text is cut if dropping is not enough. Each attempt aims at two thirds of what the conversation *measures*, not of the window, so it converges on a size the server accepts. This matters most for Korean and Japanese, where the character-count estimate runs about 4x low and a request the server refuses can measure as comfortably fitting. |

`/compact` also reduces its own request size when needed.

Set `context_window` on the profile if the model is one whose name gives no clue to its real limit. `/context` says whether the figure in use was set there, reported by the server, or guessed.

If summarization fails for another reason, such as a network error or a summary that comes back empty, LocalCode uses the original history and continues:

* An automatic compaction that fails writes one notice with the reason in the transcript. It is not tried again on every message. It is tried again once the conversation has grown by a tenth of the window, after a switch to another model or window, or when the history is replaced. `/compact` is not held back.
* A summary that came back empty was still billed. Its usage is recorded on the failure notice and counted by `/usage`, `/usage all`, the usage window and `localcode run --format json`, before and after a restart.

| Setting | Default | Change it |
|---|---|---|
| Automatic compaction | on | `"auto_compact_enabled": false` in config, or `/config auto_compact on\|off` while running |
| TPS display | on | `"show_tps": false` in config, or `/config show_tps on\|off` while running |

### Session logs

Session events append to `~/.localcode/sessions/<session-id>.jsonl`, useful for debugging and replay. For what the log holds, who on a shared machine can read it, and the ways to delete one, see [What a session log holds, and who can read it](#what-a-session-log-holds-and-who-can-read-it).

### Daemon restart and session recovery

Session metadata at `~/.localcode/sessions/<id>.meta.json` and the event log at `<id>.jsonl` both persist, so **restarting the daemon keeps** the session list, the conversation context, and `/usage` totals.

At startup, `session.LoadAllFromDisk` restores metadata and `agent.Loop.RehydrateAll()` rebuilds model history from event logs. Restoration includes tool calls, tool results, compaction summaries, and token usage.

If one session fails to restore, for example a corrupt `.meta.json`, the rest still restore and the daemon logs a warning.

## Part 6. Web UI

The Web UI shares daemon sessions with the TUI and desktop window. The left panel manages sessions. The right panel shows background tasks, scheduled tasks and MCP servers. In the desktop window with the [browser](#browser) on, the browser panel sits between the conversation and the right panel. Status and permission controls are below the prompt.

### Resizing and hiding the side panels

| Action | How |
|---|---|
| Resize a panel | Drag the hairline on the panel's inner edge: the right edge of the session panel, the left edge of the browser, SSH, PowerShell, remote desktop and tasks/MCP panels. |
| Back to the default width | Double-click that same handle |
| Hide or show a panel | The toggle button in the header: at the far left for the session panel, at the far right for the tasks/MCP panel, the globe right of the session name for the browser panel, the terminal beside it for the SSH panel, the slanted terminal after that for the PowerShell panel, and the screen after that for the remote desktop panel. The globe is there while the browser panel is (the desktop window, with the browser setting on), the terminal while the SSH panel is (the SSH setting on), the slanted terminal while the PowerShell panel is (Windows, with the PowerShell setting on). Hiding the browser panel keeps its page running: the model keeps the browser. Hiding the SSH panel keeps its connections. Hiding the PowerShell panel keeps its terminals running. |

Panel widths persist in the browser or desktop window, and so does whether the session panel is shown. The desktop window keeps them in `~/.localcode/window-state.json`: see [Settings](#settings).

Which of the browser, SSH, PowerShell, remote desktop and tasks/MCP panels are shown is kept for each conversation:

* Opening a conversation again shows the panels it had, after a reload too.
* A conversation opened for the first time starts with the panels on screen.
* A panel localcode shows or hides itself counts: the SSH or PowerShell panel shown for a terminal that wants you, the remote desktop panel shown for a connection the model works in, and a browser, SSH, PowerShell or remote desktop panel hidden for another in a narrow window.
* A window narrower than when the conversation was left may not hold every one of the browser, SSH and PowerShell panels it shows. The SSH and PowerShell panels stay over the browser panel, and the PowerShell panel stays over the SSH panel.
* The choices are stored in the browser, or by the desktop window in `~/.localcode/window-state.json`, for the 200 conversations opened most recently. Deleting a conversation drops its choice.

| Panel | Default | Drag range |
|---|---|---|
| Sessions, tasks/MCP | 260px, 280px | 160px to 640px |
| Browser | 600px | 360px to 1307px. At 1307px the page is shown at its own 1280 pixels. |
| SSH, PowerShell | 560px | 320px to 1400px |
| Remote desktop | 720px | 360px to 2560px |

A drag does not narrow the transcript below 280px. A side panel's drag can also take the width a shown browser, SSH or PowerShell panel has above its minimum. An SSH or PowerShell panel's drag can take it from the other two. The browser panel's drag takes only the transcript's. While the browser panel is shown, a window too narrow for every panel narrows the browser panel first, down to 360px, then the side panels, down to 160px. The transcript keeps 280px. Every panel at its minimum takes 972px, which the desktop window's default 1100px width holds. Use a toggle to hide a panel.

The browser, SSH, PowerShell and remote desktop panels take turns in a window too narrow for all of them at their minimums beside the side panels and the transcript. Showing one hides the others that are shown, one at a time, in the order browser, SSH, PowerShell, remote desktop, until the one shown fits.

### Left panel: sessions

Every session on the daemon, newest first. Each card shows:

| Line | Contents |
|---|---|
| Title | Title or session ID. Indicator: grey for idle; blinking green while the model is working, in a turn, a background task the session started (including one let go of with Ctrl+B), or a scheduled run it booked; steady green for a reply you have not read, set when the turn and its last task have ended while another session was on screen; steady amber while it waits for you, on a permission request or a question the model asked. Waiting takes precedence. It blinks whatever the system's motion setting, Windows with animation effects off included, since the blink is what tells working from finished. The light changes as it happens, in every session, without reloading the list, and is read again from the daemon when the event stream reconnects. |
| Workspace | Current directory, shortened from the front. Tooltip shows the full path. |
| Last activity | Local date and time of the last work in the session: a message sent, or a turn that ended or was stopped. A session with none yet shows when it was created. It moves when a message is sent and when a turn ends, without reloading the list. The tooltip gives both times. The time is read from the session's log, so a session saved by an older localcode shows it too. |

Click a card to switch its transcript, agent, workspace, and status bar. Rename and delete act on the card without switching. **+ new** creates a session. Deletion controls ask for confirmation.

Drag cards to reorder sessions, among ungrouped rows and inside a group. A card dropped on another card takes that card's place: it lands above the card when it came from below and below the card when it came from above. A line on the top or bottom edge of the card under the pointer shows which. The panel is not redrawn while a card is being dragged, so a change in another session's state is drawn when the drag ends. The daemon saves order through `POST /api/sessions/order` and session metadata. All clients use the same order. New sessions appear at the top.

Cards show the session's current workspace. Sessions without a recorded workspace show `(workspace not recorded)`.

#### Session groups

Sessions can be put into named groups. Which groups exist, what order they are drawn in, and which sessions are in them live on the daemon, so the browser and the desktop window show the same panel and all of it survives a restart. Whether a group is folded shut is the one exception: that is about the panel in front of you, not about the group, so it is remembered per browser, and by the desktop window in `~/.localcode/window-state.json`.

| Action | Control | API |
|---|---|---|
| Make a group | **+ group** in the panel header | `POST /api/sessions/groups` with the whole list, including the new name |
| Read the list | — | `GET /api/sessions/groups` |
| Put a session in a group | Drag the card onto the group's header, or among its rows | `POST /api/sessions/{id}/group` with `{"group": "<name>"}` |
| Reorder inside a group | Drag the card onto another card of the same group, or onto the group's header to put it first | `POST /api/sessions/order` with the whole list. The group is not sent. |
| Take it out again | Drag the card up among the ungrouped rows above the first group | `POST /api/sessions/{id}/group` with `{"group": ""}` |
| Rename a group | **rename** on the group's header | `POST /api/sessions/groups` with the new list *and* `{"rename": {"from", "to"}}` |
| Reorder the groups | Drag a group's header onto another group's header. It lands above that group when it came from below and below it, after its last card, when it came from above. A line shows which. | `GET /api/sessions/groups` to compare, then `POST /api/sessions/groups` with the whole list in the new order. Cards keep the order they had. |
| Delete a group | **delete** on the group's header | `POST /api/sessions/groups` with the list minus that name |
| Fold one shut | Click the group's header | None. Kept by the browser. The desktop window keeps it through `GET` and `PUT /api/window/state`: see [Settings](#settings). |

While a filter is on, neither cards nor groups can be dragged: the panel shows only part of the list, and a move among some of the rows would have no clear meaning for the rest. Like a card, a group is not redrawn while it is carried.

A group move is saved only if the daemon's list holds the same groups as the window's list. The daemon deletes a group that a submitted list leaves out. A window that has not heard of a group made in another window would therefore delete that group. When the lists differ, nothing is saved. The window then says that the groups were changed in another window and reads the panel back. The check and the save are two requests, so a group made between them is still deleted. Creating, renaming and deleting a group send the window's list without this check. Group moves are sent one at a time, in the order they were made.

Ungrouped sessions are drawn first, above every group and with no header of their own, so a person who has made no groups sees the panel exactly as it was before groups existed.

The order inside a group is the saved panel order restricted to that group. There is no separate order per group, so it survives a restart like any other order. A card dragged up from a lower group lands above the row it is dropped on. To put it last in a higher group, drop it on that group's last row, then drag it down onto the same row.

The list of groups and the sessions in them are two records of the same thing, and at startup the second one wins where they disagree: a group some session is still in is put back into the list even if the file has lost it. So a `groups.json` that goes missing or cannot be read costs you the order the groups were drawn in and any group that was empty, and nothing else — localcode says at startup when it has had to do this. The one thing it will not put back is a name it would refuse to create, which can only have been written by hand; that session is taken out of the group instead.

Renaming has to say so. A group records its members by name, so a rename carries them across — and the only trace a wholesale list submission leaves is that one name went and another arrived, which is equally what deleting one group and making another looks like. The daemon does not guess between them: an old name that simply disappears is a group that was deleted, and the sessions that were in it are left ungrouped, keeping their order and everything else.

A group name is refused, by name, if it is empty, starts or ends with a space, is longer than 100 characters, carries a control character or newline, or is already in the list. The limit counts characters, not bytes. Naming a group that does not exist is refused the same way, rather than tidied into anything else: only the empty string means ungrouped.

`POST /api/sessions/groups` needs the `names` field. It takes the whole list, so a body without it would otherwise read as an empty list and take every group down with it; `{"names": []}` is how you say that on purpose.

A folded group still carries the light of what it is hiding: if a session inside it is waiting for an answer, working, or holding a reply you have not read, the header shows that session's light. Folding a group is a way to make it quiet, not a way to lose track of it.

Filtering narrows the rows as before, and a group whose sessions are all hidden loses its header too. A filter also opens any group it matched, since a fold that hid the row you just searched for would be the panel refusing to show what it found; clicking a header does nothing while a filter is on, for the same reason dragging is off. The count beside a group's name stays the real number in the group, so a group showing one row of two tells you the filter is hiding the other. Dragging is off while a filter is on, for the same reason it always was.

Switching sessions restores the selected session's workspace. See [Switching the workspace directory](#switching-the-workspace-directory).

The current agent appears in the header selector and [status bar](#status-bar-under-the-prompt), not on session cards.

### Right panel

| Section | Contents |
|---|---|
| Background tasks | Live status of subtasks started by the `Task` tool or the background task API. Each row has a **delete** button, and **delete all tasks** under the rows removes every row. See [Deleting background tasks](#deleting-background-tasks). |
| Scheduled tasks | Prompts booked for later in this conversation. See [Scheduled tasks](#scheduled-tasks). |
| MCP servers | Every configured server that is not switched off, from `GET /api/mcp-servers`. Each row has a light: green for connected, blinking green for degraded, grey for disconnected. The row's tooltip names the status and the last error. A degraded or disconnected row has a **retry** button, which sends `/reset-mcp <server>` without asking: that server alone is reconnected. **reconnect all** under the rows asks first, then sends `/reset-mcp`, which reconnects every server for every conversation on the daemon. |

#### Deleting background tasks

A deleted task is gone with its transcript and everything it delegated. The conversation that started it stays.

| Control | Finished task | Running task |
|---|---|---|
| **delete** on a row | Deleted at once | Asks first, then stops the task and deletes it |
| **delete all tasks** | Asks first, with the number of rows | Same question, which also says how many are still running |
| **Delete this task** in the task window | Offered | Not offered: **Stop this task** is |

* **Every client:** the removal is recorded in the conversation's own log, so the row stays gone after a reload and leaves every other open window, the TUI's `/tasks` included.
* **A row with no transcript left:** deleted the same way. Such a row comes from a task whose session was removed some other way.
* **Refused:** a task whose own session has a turn in progress is not deleted, and **delete all tasks** then deletes nothing. A refused or failed delete says why under the row or in the transcript.
* A `detached` task (a sub-agent its turn let go of) counts as running.

### Drag and drop file attach

Dropping a file on the input box handles it by type:

* **An image file:** attached to the message the same way a pasted image is, with the same type and size checks and the same `vision` rule. See [Pasting an image](#pasting-an-image). An image type other than PNG, JPEG, GIF or WEBP is refused and not uploaded.
* **Any other file:** uploaded through `POST /api/sessions/{id}/uploads` to `~/.localcode/uploads/<session id>/<filename>`. The input box gets `[attached file: <absolute path>]`. The model reads the path with `read_file` or `bash`. File contents are not inserted, and binary content is not decoded.

### Pasting an image

Pasting an image into the prompt box attaches it to the message. A model that is sent images receives the picture rather than a path. Which models are sent images is decided by the `vision` rule below. Dropping an image file on the prompt box does the same as pasting it. The desktop window is this same page, so pasting works there too.

The limits are checked as you paste, naming the type or the limit, rather than after a turn has started.

| Limit | Value | What happens past it |
|---|---|---|
| Types | PNG, JPEG, GIF, WEBP | The image is refused, naming its type. |
| One image | 3.75 MB and 8000 pixels a side | The page scales the image down so its long side is 2576 pixels, and attaches the copy as PNG, or as JPEG when the PNG is still over 3.75 MB. A page that cannot scale an image refuses it. The daemon refuses an image past these limits from any client. |
| One message | 10 MB, every image in it together | The image that passes 10 MB is refused. |
| One request | The newest 20 images of the conversation, and 10 MB of them | Each older image is sent as a note saying it was left out. The conversation keeps the image. |
| One request, server's own cap | What the server says it takes (vLLM's `--limit-mm-per-prompt`) | The request it refused is sent again at once with the newest images within the cap, and a notice says so. Every later request to that model carries no more, until localcode restarts. A later message with more images attached than the cap gets a notice saying how many were left out. |

The per-image limits are Bedrock's, the strictest of the three providers. A 2576-pixel image is the largest the newest Claude models read without scaling it down themselves. The request limit keeps a request under Bedrock's 20 MB.

#### Which models are sent images

The profile's `vision` key decides, and a model it leaves unset is asked.

| Model | Sent images |
|---|---|
| `"vision": true` or `"vision": false` | As the profile says. Nothing is asked. |
| Unset, id contains `claude` | Yes. Nothing is asked. |
| Unset, any other id | Shown a test image the first time a turn runs on it (a 64x64 red square, asked "What colour is this image?"). Sent images when it answers red. Not sent images when it answers otherwise or its server refuses the image. |

* **The test image** goes through the same provider and model as the turn, as one small request without tools. It is not counted in `/usage`. The answer is kept per provider and model.

| Answer | Kept for |
|---|---|
| Names the colour | Until localcode restarts |
| Another answer, or the server refuses the image | One hour, then the model is asked again |
| No answer (an error, an empty reply, or 30 seconds without one) | Five minutes. The model is not sent images meanwhile. |
| Any, when a turn's request to the model is refused for carrying an image | Cleared. The next turn asks again. |

* **A model that is not sent images:** each image is replaced by a note to the model saying an image was there. The transcript shows a notice naming the model, the reason (for example its answer to the test image), and the profile to change.
* **Images already in the conversation:** the same rule applies on every request. A conversation moved with `/model` to a model that cannot see goes on, and moving back sends the images again.
* **A model that is sent images and refuses them:** the turn fails with a hint to set `"vision": false` on its profile or to switch with `/model`. A refusal about an image's size is not read as a model without vision, and has no such hint.
  * A model that passed the test image is asked again on the next turn. When it now refuses, the next turn sends a note in place of each image and goes on.
  * A model sent images by `"vision": true` or by being a Claude model is not asked. Sending the message again does not help, because the image is in the conversation.

A pasted image is stored in the conversation, so it is still there after a restart, which is also why a session log with images is much larger than one without. [Compaction](#compact) drops them: an image cannot go into a text summary, so the summary says how many were omitted and the model keeps knowing a picture was discussed without still holding it.

### Status bar under the prompt

One line directly below the input box:

| Element | Behavior |
|---|---|
| Agent and model | Agent for the next message, and its model. A model chosen with `/model` for this agent is shown first. Without one, the provider-reported ID of the last reply is shown. Before any reply, the model from the agent's profile is shown. |
| Context use | Yellow past 70%, red past 90% |
| TPS | Generation rate across the full turn, excluding prefill and queue time. `~` marks a live stream estimate; the final count replaces it. Single-chunk replies show no rate. Controlled by `show_tps`. |
| Activity light | Grey: disconnected from daemon. Solid green: connected and idle. Blinking green: turn or background work active. Steady amber: waiting for you, on a permission request or a question the model asked. It blinks whatever the system's motion setting. Uses daemon state and reconnects automatically. Tooltip distinguishes turns from tasks, and permission requests from questions. |
| Stop button | Cancels the active turn, including a turn started by another client, and the tool it is inside. Equivalent to Esc. See [What stop reaches](#what-stop-reaches). |
| Let go button | **let go**. Shown whenever a turn is running. When the turn is waiting on a sub agent, the turn carries on without the answer and the sub agent keeps working. During a debate it lets go of every reviewer still reading, and the debate ends. Otherwise the transcript says there was nothing to let go of. The Stop button is the other answer to the same moment and ends both. The TUI has this on **Ctrl+B**. |
| Auto-delegate pill | Opens target-agent and pattern settings. See [Auto delegation](#auto-delegation). |
| Schedule pill | **schedule**. Books a prompt for later, with the time and the request in separate fields. See [Scheduled tasks](#scheduled-tasks). |
| Debate pill | **debate**. Starts a debate from a form that shows the command line it sends. See [Debate](#debate). |
| Effort pill | **effort:** and the level. Shows and changes how hard the current model is asked to think. See [Effort](#effort). |
| Usage pill | **usage by model**. Opens the token usage window with the `/usage all` figures. See [/usage totals](#usage-totals). |
| Permission pill | Shows permission state and opens its controls. See [Permission settings](#viewing-and-changing-permission-settings-without-waiting-for-a-prompt). |
| Settings pill | **settings**. Opens the settings window, grouped into tabs. See [Settings](#settings). |

### Settings

The **settings** pill opens the settings window. It has four tabs, Tools, Behavior, Appearance and Updates, and always opens on Tools. Tabs are keyboard controls: arrows move between them, Home and End jump, Escape closes the window.

| Tab | Group | What is in it |
|---|---|---|
| Tools | Panels beside the conversation | The [Browser](#browser), shown only in the desktop window, [SSH](#ssh), and [PowerShell](#powershell), shown only on Windows |
| Tools | Other agents and commands | [Orchestration](#orchestration), and whether the model may run opted-in commands itself |
| Behavior | Every model | [Smart Agent](#smart-agent), and the repeat guard that ends a turn which only repeats earlier tool calls |
| Behavior | Muse models only | The reasoning block (`fold_thinking`) and the carry-on nudge (`keep_going`). A note under the group heading names the profiles in this config that run a Muse model, or says that none do. |
| Appearance | Faces | The reading, interface and monospace faces. See below |
| Appearance | Text size | The overall text size and the reading, interface and code trims. See below |
| Updates | | Check for updates, and download and install. See [Checking for updates](#checking-for-updates) |

Each switch is one row: its name, one line saying what it reaches, and the switch on the right. A note appears under the line only when it says something the switch cannot. The switch alone shows whether it is on.

| Switch | Note |
|---|---|
| Browser | While on: where the profile copy is, and when it was last copied |
| Orchestration | While on: the specialists, the cost in model calls, and the two ceilings (8 stages, 32 agent turns) |
| Commands the model may run | While on: the commands it may run, or where to opt one in when none is |
| Smart Agent | While on: where the turn log goes |
| Reasoning | While `show_thinking` is off: that reasoning is not drawn at all |

**How it asks**, under Browser, SSH and PowerShell, opens to say what each asks before it acts.

Every setting in this window is still there after LocalCode is closed and opened again. Where each is kept:

| Setting | Kept in |
|---|---|
| Tools and Behavior tabs, and the permission settings | `~/.localcode/config.json` (or the file given with `--config`), written when the switch moves. A file with comments keeps them: see [Comments](#comments-the-file-is-jsonc). |
| Appearance, in the desktop window | `~/.localcode/window-state.json`, written when the choice is made |
| Appearance, in a browser tab | That browser's storage for the daemon's address |

The desktop window keeps these in the same file, for the same reason: the [zoom](#zoom-and-what-a-reload-keeps), the panel widths, which panels each conversation shows, which groups are folded, and whether the archive is open. The window's own browser storage is tied to the port the window is on, and the window does not always get its last port back: another program may hold it, Windows may have reserved it at boot (Hyper-V, WSL and Docker reserve ranges of ports), or a second window may be open. Before v0.179.0 each of those brought these settings back at their defaults. The first start of v0.179.0 or later copies what the window's storage holds into the file.

Deleting `window-state.json` while the window is closed does not reset these settings when the window comes back on the same port: the page writes the file again from its own storage. To reset them, put each back to its default in the window.

Limits of the desktop window's file:

* Two windows open at once share it. A setting changed in one window is not undone by a different setting changed in the other.
* Three settings hold several items each: the panel widths, the panels each conversation shows, and the folded groups. A window reads the file again before it changes one item: one panel's width, one conversation's panels, one group's fold. The items the other window changed are kept.
* When both windows change the same setting or the same item, the change written last is kept.
* A change to one of those items is made from the window's own copy in two cases. The daemon does not answer that read. Or an earlier change to the same setting from that window is not written yet. Items another window changed after that copy was read are then put back.
* A conversation's panels are one item. A window that hides or shows any panel, the session panel included, writes the panels of the conversation it shows as they are on its own screen. With the same conversation in two windows, the window that did that last decides that conversation's panels.
* A window that changes one of those items takes what the other window wrote for the rest of that setting. It draws the other window's folds at that moment: after a group is folded, opened, made, renamed or deleted in it. A conversation opens with the panels the other window left it.
* Each window has its own daemon. A group made in one window is not listed in another until that one is started again. A group deleted or renamed in one window stays listed in the other. A window leaves alone the fold another window makes for a group that is not in its own list. A reload of its page drops that fold.
* A change is written as it is made, one request at a time. A second change made while the first is still being written, with the window ended in that same moment, is not written.
* The window's page asks for the file when it starts, up to three times. With no answer, or with a file that is there and cannot be read, the page writes nothing to the file while it stays open, and the settings changed in it are not there the next time. A file that cannot be read is never replaced.

A switch on the Tools tab, or Smart Agent, the repeat guard or keep going on the Behavior tab, that the daemon applied and could not write to `config.json` says so under the switch, and the setting lasts only until the daemon restarts. The switch shows the applied value. The warning stays until that switch is saved from this window, or moved from another window or a prompt.

The window hears of each change twice: in the answer to its own request, and in the daemon's announcement to every window. The daemon numbers each change, and the window draws nothing older than what it has already drawn. So a late announcement of the window's own change does not take a warning its next change earned, and a slow answer does not put back a value another window has changed since. A slow answer still leaves its warning while the switch has the value that answer reports. The delegation panel draws an agent and patterns chosen in another window, and its warning about them goes. A daemon that replaced the one the window was talking to (a restart, an update) counts its changes from the start again, and the window draws them.

The auto-delegation panel and the rules in the permissions window say the same. The panel keeps one warning for the switch and one for the agent and patterns, because the two are written to `config.json` separately. The rules list names each rule that was added or removed and not saved, because rules are written one at a time: a later rule that is saved does not save an earlier one. A rule added and removed again without being saved is not named.

These warnings are kept by the page. A reload, or the desktop window opened again, starts without them, and the settings they were about are still not saved.

Limits:

* A `/config` command typed at a prompt announces its switch to the conversation it was typed in without a number, and the page draws that as it arrives.
* A slow answer keeps its warning when the switch was moved elsewhere and back to the value the answer reports.
* Two updates in a row, the second starting while the daemon before the first is still finishing its turns, can leave the window drawing the settings of the middle daemon, which no longer runs, and not drawing the running one's. The window reloads by itself when its connection moves to the running daemon, and a reload puts it right.

The Appearance tab is per person, not per daemon. The faces and the size apply immediately with no reload. They are not in `config.json`, and a daemon reached over `--server` from another machine never decides which font this screen uses. Each face offers the stacks that fit its role plus a field for a font name you have installed; whatever is chosen keeps a fallback stack behind it, so a name that resolves to nothing degrades to something readable.

Text size is the type only: one overall size from 87.5% to 140% of the nine-step scale, plus a trim per group over the same range. Reading trims the transcript, the model's questions to you, thinking and review blocks, and headings. Interface trims controls, panels, status, notes (except the model's questions), and the ids shown in those rows. Code trims code set in monospace. A trim reaches steps, not faces: an id set in monospace inside an interface row, like the session id, follows the interface trim. The trims compose with the overall size: each step is its pixel value times the overall size times its trim, so making everything bigger and then bringing the code down a notch is two choices. [Zoom](#zoom-and-what-a-reload-keeps) is separate: ctrl+wheel scales the whole page, spacing included. The two compose: zoom multiplies everything, text size multiplies only the type.

### Switching agents with Tab

Tab selects the next agent and Shift+Tab the previous agent. Focus remains in the prompt box. Inside a modal, Tab moves between fields.

The header dropdown does the same thing and lists each agent with the model it resolves to, e.g. `explore (qwen3-1.7b)`; the agent's description is in the option's tooltip.

In the TUI, `/model` opens a picker listing every profile and agent with the model each resolves to. Use arrows to select, Enter to choose, and Esc to cancel. Choosing a profile changes the model for this conversation while this agent is current and leaves the agent alone; switching agents falls back to the new agent's own model, with your choice waiting when you switch back. Choosing an agent switches the agent as `/agent` does. `/model default` goes back to whatever the agent resolves to.

Which model answers and which agent is answering are separate: before v0.117.0 the only way to change model was to switch agent, which also changed the prompt, the tools and the permissions.

### Finding a word in the conversation

**Ctrl+F**, or **Cmd+F**, opens a find bar above the transcript. Type a word and every occurrence in this conversation is marked; the one you are on is marked differently again.

It searches backwards. The first match is the newest one — the last place the word came up — and **older** goes further back from there, through the conversation and then round to the newest again. **newer** goes the other way. **Enter** is older, **Shift+Enter** is newer, and **Esc** puts the bar away and takes the marks with it.

Backwards because that is what a find in a conversation is usually for: where a path, an error or a name *last* came up, not where it first did. A browser's own find walks a page from the top, which is why this takes Ctrl+F from it. The desktop window has no find of its own at all — there is no browser around it — and this is the whole of one there.

| | |
|---|---|
| What is searched | Every message: your prompts, replies, thinking blocks, tool calls and their results, reviews, and errors. Case is ignored. The separator that says a turn starts here is not searched, or every turn would match the word "you". |
| Folded tool results | Searched, and landing on a match inside one opens it. A path or a stack trace in a tool result is exactly what a find is for, and scrolling to a match nothing on screen shows would not be finding it. |
| While a turn is running | A reply is redrawn as it arrives, which takes the marks inside it with it. The count is made right again when the turn ends, and by moving to the next match. |
| Switching conversation | Closes the bar. The matches were in the conversation you left. |
| This conversation only | Not across sessions. |

**The TUI** has the same find on **Ctrl+F** since v0.184.0. It opens a line under the prompt box, `find: <word>  3 of 12`, and what you type goes there, not to the prompt box.

| | |
|---|---|
| Keys | **Enter** or **Up** for older, **Down** for newer, round at either end. **Backspace** edits the word. **Esc** or **Ctrl+C** closes the find and takes the marks with it. **PgUp**, **PgDn** and **Shift+Up**/**Down** still scroll. |
| Marks | Every match underlined, the current one in reverse video. A match off screen is scrolled to, a third of the way down. |
| What is searched | The transcript as it is drawn at the terminal's width, case ignored. A word the width breaks across two rows is not found. Folded reasoning is not searched until **Ctrl+O** opens it. |
| While a turn is running | The matches follow the reply as it arrives, and the current one stays where it was. |
| When it closes | A permission prompt or a question from the model closes it, so their letters are not taken for the word. It does not open while one is on screen. Switching conversation closes it. |
| Not `/` | The key first proposed for this was `/`. Every slash command starts with `/` on an empty prompt, so a find on that key would take the first character of each one. |

### Translate

Select text, right-click, and choose **Translate to** *language*. The translation appears in a balloon under the selection, or over it when there is no room below. Whatever language the selection is in, the translation is into the one language the settings name.

| Item | Behavior |
|---|---|
| Where | The desktop window on Windows and macOS: the item is in the window's own right-click menu, after Copy, whenever text is selected: your prompt, a reply, a tool result, a settings field. On macOS a right-click on a word with nothing selected selects that word first, so the item translates the word. The macOS menu also has the system's own Translate item, which uses Apple's translation and not the agent. The SSH and PowerShell panels, in the desktop window on every platform and in the Web UI: their own right-click menu has **Translate**. The desktop window on Linux, and a Web UI in another browser, have no item outside those panels: the menu there is the browser's own. |
| Settings | The Translate group on the settings window's Tools tab. **Agent**: the agent whose model translates, from the agents a turn can run as; the default agent until one is picked. **Into**: the language, from a list or, with "Another language…", as you name it (up to 40 characters). Saved as `"translate": {"agent": "...", "target": "..."}` in config.json; the target is English until set. A change applies to the next translation, in every window. |
| The balloon | Titled "Translation into *language*". The translation is drawn as the model writes it. Below it: the agent and model, and the seconds it took. **Copy** copies it; **×**, Escape, or a press outside the balloon closes it. Escape in the prompt box closes the balloon and does not stop a running turn. A new translation replaces the one on screen, and a reply to an older request is never drawn over a newer one. |
| What is sent | The selection, up to 20,000 characters, to the agent's model in one request with no tools and nothing of the conversation. Text in the selection that reads as an instruction is translated, not followed. Code, commands, paths and URLs are kept as written. Text already in the target language comes back unchanged. |
| Failures | A model that stops before the end is marked "cut short" under the translation. A model or provider that fails shows "Not translated:" and the reason. An empty selection, or one over 20,000 characters, is refused before anything is sent. |

The API is `POST /api/translate` and `POST /api/settings/translate`: see [API.md](API.md#translate).

### Model output renders as markdown

The built-in offline renderer supports headings, emphasis, inline code, fenced code with syntax highlighting, lists, blockquotes, links, horizontal rules, and GFM tables. Unsupported Markdown and raw HTML are escaped as text. Model output cannot inject HTML.

Every `http://` or `https://` address in the model's output is a link, written as `[text](address)` or bare, in prose, in inline code and in code blocks. A click opens it in your own browser: a new tab in a browser, and the system's default browser from the desktop window. The link leaves out what the model wrote around the address: a quote or angle bracket, punctuation that ends the sentence (`.`, `,`, `;`, `:`, `!`, `?`), a closing bracket the address does not open, and a word in another script written onto its end, such as a Korean particle (`https://example.com에서` links `https://example.com`). A path segment in another script after a `/` stays in the address. An underscore or asterisk inside an address is part of it, not emphasis. A link always opens the address it shows. A `[text](address)` link whose text reads as a web address (it contains `://` or a word starting with `www.`, read with emphasis, letter case, full-width forms and invisible characters set aside) opens that address only when it is the same one. Otherwise the text is shown as written with the address beside it, each opening itself: `[https://a.example](https://b.example)` shows both. The text of a link is what a page the model read can write. A code block is never a link's text. This is a heuristic over what text looks like: an address written in look-alike letters of another script is not recognised.

### Watching a long turn

Each tool the model runs gets its own line in the transcript, written the moment the call starts and completed when it ends:

```
▸ bash  go test ./...                                    running…
✓ bash  go test ./...                                    14 lines
```

The marker pulses during execution and becomes `✓` or a red `✗` at completion. Click a tool line to expand or collapse its full arguments and result.

The status bar shows the current tool. Completed tool lines remain in the transcript.

The TUI writes the same one-line entries, without the expandable detail.

Submitted prompts appear immediately in a dimmed state. Daemon acknowledgement confirms the entry. Each message has one recorded transcript event.

User turns start with a `You` boundary row and a left border across the full prompt. The TUI uses a `You ────────` row and `▌` gutter. Neither client adds an inline `You:` prefix.

### Redirecting a turn while it runs

Messages sent during a turn reach the model at its next tool boundary. A running tool finishes before the message is delivered.

Pending messages show a delivery notice. Once the model receives the message, it becomes a confirmed user turn at that point in the transcript.

Several messages can stack up, and they arrive in the order you typed them. The model is told the text came from you mid-task, so it is not mistaken for tool output.

Limits:

* A new message does not interrupt a running tool. Stop or Esc cancels the turn and discards pending messages.
* Slash commands are refused during an active turn. They are not queued or delivered as model text.
* A message with an image is not delivered mid-turn. The Web UI refuses it and leaves the text and the image in the box.

If the turn happens to finish in the instant between your pressing Enter and the daemon accepting the message, it is answered as an ordinary next message instead. Nothing is dropped either way.

## Part 7. Agents and automation

Agents select models and tool scopes. Smart Agent changes how one agent works. Orchestration adds the built-in specialists, delegation and explicit stage plans. Scheduled and repeating tasks require the daemon to remain running.

### Available tools

| Tool | Needs permission | Purpose |
|---|---|---|
| `read_file` | No | Read a file with line numbers |
| `view_image` | No | Attach an image file (PNG, JPEG, GIF or WebP, up to 3.75 MB and 8000 pixels a side) so the model sees it as it sees a pasted image. Offered only to a model that is sent images: see [Which models are sent images](#which-models-are-sent-images). |
| `glob` | No | Find files by pattern, `**` supported |
| `grep` | No | Search file contents by regex. Stops at 200 matches and says so; names any file it could not open or could not finish reading. See [Grep completeness reporting](#grep-completeness-reporting) |
| `write_file` | Yes | Create or overwrite a file. Refused on a file changed since the conversation last saw it: see [A file changed since the model read it](#a-file-changed-since-the-model-read-it). |
| `edit` | Yes | Replace a specific string in a file. Refused on a file changed since the conversation last saw it, as `write_file` is. |
| `bash` | Yes, except default Git allowance | Shell command with a two-minute default timeout. Reports exit status, empty output, timeout, and cancellation separately. `grep` 1, `diff` 1, and `test` 1 are ordinary results; `grep` 2 is an error. See [Python on Windows](#python-on-windows). |
| `Skill` | No | Load a skill body by name. Registered only when skills exist. |
| `check` | No | Run this project's own `verify_command` and report its output and exit status. Registered only when that key is set. One run at a time per directory, so a concurrent panel of reviewers does not start several copies of your test suite in one tree; a call that queued says so. |
| `browser` | No | Work a web page in the browser shown in the desktop window's browser panel: open, read, screenshot, click, type, key, scroll. Offered only with the browser setting on and the conversation open in the desktop window. A deny rule matches the page's URL. See [Browser](#browser). |
| `ssh` | Yes, inside the tool | Work on other machines over SSH, in terminals shown in the SSH panel: connect, run, type, key, read, wait, list, close. Offered with the ssh setting on, in a turn that is not a scheduled run. Asks under `ssh_connect`, `ssh` and `ssh_input`. See [SSH](#ssh). |
| `powershell` | Yes, inside the tool | Work in PowerShell on this computer, in terminals shown in the PowerShell panel: open, run, type, key, read, wait, list, close. Windows only. Offered with the powershell setting on, in a turn that is not a scheduled run. Asks under `powershell` and `powershell_input`. See [PowerShell](#powershell). |
| `rdp` | Yes, inside the tool | Work in remote desktops shown in the remote desktop panel: connect, list, screenshot, click, drag, move, scroll, type, key, wait, close. The desktop window on Windows only. Offered with the rdp setting on while a desktop window shows the conversation, in a turn that is not a scheduled run. Asks under `rdp_connect` and `rdp_input`. See [Remote desktop](#remote-desktop). |
| `session_read` | No | Read another conversation on this daemon: `mode=summary` for what it concluded and which files it touched, `mode=transcript` for its messages a page at a time. Not offered to a delegated sub agent. See [Referring to another conversation](#referring-to-another-conversation-with-name) |
| `mcp__<server>__<tool>` | Yes, always | Tools from each configured MCP server. Never in a turn `localcode run` builds itself, which connects no MCP servers; a `--session` turn routed to a running daemon has the daemon's. |
| `Task` | No | Delegate to another named agent and wait for its result. Offered only with [orchestration](#orchestration) on and 2 or more agents to delegate to. |
| `TaskBackground` | No | Start a sub agent and return its task id straight away. Offered only with [orchestration](#orchestration) on and 2 or more agents to delegate to. |
| `TaskCollect` | No | Wait for background sub agents and return what they found. Offered only with [orchestration](#orchestration) on and 2 or more agents to delegate to. |
| `Orchestrate` | Yes, always | Run a validated plan of delegated stages. Offered only with [`/orchestrate`](#orchestration) on, and never inside a stage of a run. In a turn with nobody to ask (`localcode run` or a scheduled prompt) it is not offered at all unless something already authorizes it: `skip_all`, `skip_tools`, or an `"Orchestrate": "allow"` rule. A background task is not one of those turns: its permission question is mirrored into the conversation that started it and answered there, so with the switch on it is offered the tool with nothing pre-authorizing it. A delegated sub-agent keeps the tool but is not given the orchestration prompt. It asks on every call and a run is up to 32 agent turns, so a turn that would have to ask loses the tool rather than building a whole plan and being refused at the last step. |
| `Answer` | No | Report a stage's result in the shape its plan declared. Offered only inside an orchestration stage that declared one. |
| `Verdict` | No | Report a review's result as a boolean plus findings. Offered only to a reviewer inside a debate. See [Debate](#debate). |
| `memory_save` | Only for `user` scope | Save a note in `session`, `project` or `user` memory, or replace the note of that name. Refuses a credential. A sub agent may save session notes only. Registered while `auto_memory_enabled` is on. See [Auto memory](#auto-memory). |
| `memory_read` | No | Read one note in full, by name. Counts as a use. With `archived`, read an archived copy instead: the text a save replaced, or a note forgotten or retired; the most recent, or the `copy` that `memory_search` named. |
| `memory_search` | No | Find notes containing every word of a query, in every scope, archived notes and hand-written `MEMORY.md` lines included; an archived hit comes with the exact `memory_read` call that shows it. With no query, list the live notes, up to 200 a scope; archived notes are found only by a query. |
| `memory_forget` | Only for `user` scope | Move a note to the archive, or bring one back with `restore`: the most recent archived copy, or the `copy` named. At most 10 per turn in project scope and 10 in user scope. |
| `update_plan` | No | Write or update the checklist for work the model is doing itself, shown in the transcript. Exactly one step may be `in_progress`, and one-step plans are refused. The model is also told never to move a step from `pending` straight to `completed`, but that is guidance in the tool description rather than a refusal: the tool records the list it is given and does not compare it with the last one. Offered only with [Smart Agent](#smart-agent) on. Distinct from `Orchestrate`, which delegates stages to other agents. |
| `ask_user` | No | Ask the user one question mid-turn and wait for the answer, without ending the turn. 2 to 4 short options, most recommended first; the user can answer in their own words instead. Once per turn. Offered only with [Smart Agent](#smart-agent) on, and only where somebody is watching: never in a one-shot run, a scheduled run, or a delegated sub agent. |
| `Debate` | Yes, always | Book a debate: this session's agent writes, another agent reviews, round after round. Called instead of doing the work; the first round is where the work happens. Confirmation shows the parsed task, reviewers, rounds, and maximum model turns before execution. Not offered inside a debate, in an unattended turn, or to a delegated sub agent. See [Debate](#debate). |
| `Schedule` | Yes, always | Book a prompt to run at a parsed future time in this conversation. The daemon has to still be running then. The prompt reaches the run as plain text: a leading `/` or `!` does not run a command. Refused inside a scheduled run. See [Scheduled tasks](#scheduled-tasks). |
| `Command` | No | Run one of this session's own commands as a turn of its own, immediately after the current one ends. Offered only with [`/model-invocable`](#model-invocable) on, only for what has opted in (built-ins named in config.json's `model_commands`, plus custom commands and skills with `model_invocable: true` in their frontmatter), and never inside a command run: one command cannot book another. There is no wildcard. |

The loop ends when the model stops requesting tools. `Verdict` and `Answer` also end the turn after a valid completion result. With `/repeat-limit` on, consecutive steps containing only previously repeated tool calls end the turn, after the configured number of them, with a transcript notice that names the repeated calls. The guard is off by default. A step is one model reply; a repeat is a call with the same tool and the same arguments as one already made this turn, so alternating between two earlier reads counts. A new edit between repeated checks counts as progress. `/repeat-limit <steps>` moves the ceiling and `/repeat-limit off` removes it; the settings window has the same control. See [A model that repeats itself](#a-model-that-repeats-itself).

#### A file changed since the model read it

`write_file` and `edit` are refused on a file whose content changed since the conversation last saw it. The model is told to read it again and make the change on what it holds now. This stops a write from throwing away an edit you made in your editor while the model worked, and an edit from landing in code that moved under it.

* What the conversation has seen is the content its own `read_file` returned, whatever window of the file was shown, or what the file held after its own `write_file` or `edit` and the `post_tool_use` hooks that follow it. A formatter run by such a hook changes nothing the model has not seen.
* A change counts whoever made it: you, another conversation, the model's own `bash` command, or `/rewind`.
* A file removed since it was read is refused too, so a write does not bring back a file you deleted.
* A file the conversation never read or wrote is not refused.
* One file reached through a symlink, or in another case on macOS and Windows, is one file.
* Writes this process makes to one file go one at a time.
* It is a guard, not a lock. A change another program makes between the check and the write is not seen.
* It is kept in memory. A restart or an update starts every conversation with nothing seen, so nothing is refused until the model reads a file again.

Unambiguous tool-name variants such as `bash.command`, `functions.bash`, or `readFile` resolve only against tools available to that agent. The result reports the resolved name. An unresolved name returns the allowed tool list. Resolution cannot bypass tool restrictions.

A call whose arguments are not a JSON object, such as one missing its closing brace, is not run.

* Its result tells the model what was wrong and how the arguments ended, so the model can call again.
* Later requests carry the call with `{}` as its arguments. An endpoint that parses the history (LiteLLM, the Anthropic API, Bedrock) would otherwise refuse that request and every one after it.
* The session log keeps the arguments as the model wrote them.
* Arguments that are empty or `null` are a call with no arguments: the tool is given `{}`.
* A call to a tool that does not exist is answered with the list of tools first, whatever its arguments.

### Combining agents

Agents map names to profiles. Add `description`, `prompt`, `tools`, `permission`, and `steps` to define specialized delegation roles.

The profile names below are the ones `config.example.json` ships, so this block can be pasted onto a copy of it. A profile an agent names has to exist, or the daemon refuses to start.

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

An explicit agent definition replaces the built-in specialist with the same name, including its prompt, profile, and tools. Other names add agents.

| Field | Meaning |
|---|---|
| `profile` | Which provider and model. Required. |
| `description` | The one line another agent reads when picking a delegate |
| `prompt` | Appended after the base system prompt when running as this agent. Use it to narrow the role, such as "do not modify files" or "be fast and terse". |
| `tools` | Tool availability for this agent. An array of tool names acts as an allowlist. An object mapping tool names to booleans selectively enables or disables specific tools. Leave unset to permit all registered tools. |
| `permission` | Per-agent permission overrides. Maps tool names or glob patterns to `allow`, `ask`, or `deny`. Agent rules take precedence over global permissions. |
| `steps` | Turn iteration cap. Limits the number of tool execution rounds for this agent in a single turn. When reached, localcode logs a notice and requests a final text response without tools. Accepts `maxSteps` as an alias. Negative values are rejected. |

**The `Task` tool** is offered while [orchestration](#orchestration) is on and there are 2 or more agents to delegate to. With orchestration off the agents declared here can still be chosen by hand, and none of them is delegated to. When the model calls `Task({"agent":"explore","prompt":"..."})`:

1. A new `explore` session is created, recording `task.spawned` on the parent. It does not queue: `max_concurrent_tasks` bounds background fan out, and a synchronous delegation cannot fan out.
2. One turn runs **synchronously** with `explore`'s profile, prompt, and tools. Unlike [background tasks](#background-tasks), the delegating agent's turn waits for this.
3. `explore`'s final answer text is returned as the tool result, and the delegating agent continues from it.

Delegation deeper than 3 levels is refused automatically, so agents cannot recurse into each other forever. The depth travels with the delegation, including into a background task, so no mixture of `Task` and `TaskBackground` gets a fresh allowance.

A sub agent cannot hand its task to itself or to an agent above it in the chain. Those agents are left out of the list it is offered, and a call naming one is refused with the chain. The conversation a person is having is not a delegation and keeps its whole list.

The agent list in `Task` and `TaskBackground` marks each agent whose model is sent images. A model that cannot see an image can hand the file's path to one of those, which opens it with `view_image`.

### Default agent

`default_agent` sets the default agent role when `--agent` is omitted on the command line. An explicit `--agent` flag overrides this setting. The value must resolve to an entry in `agents`, or `general-purpose`. Configuration validation rejects unrecognized agent names at startup.


#### Naming the shell

`shell` names the program that runs every bash tool call, every hook and every custom command. Leave it out and localcode uses `sh`, which is what it has always used; on Windows it looks for a POSIX `sh` first, then Git for Windows' bash, and falls back to `cmd.exe` only when neither is installed.

Naming a shell changes how a bash permission rule is read, and this is the part worth knowing before setting it. A rule for the `bash` tool is decided by splitting the command line at `;`, `&&`, `||`, `|` and `&`, and requiring every piece to be permitted on its own. That is what keeps an `allow` rule for `git *` from also allowing `git status && rm -rf ~`. The split reads the command the way a POSIX shell does, including a backslash escaping whatever follows it.

Under a shell that reads the line differently the pieces are not the shell's pieces. In `cmd.exe` a backslash escapes nothing and `&` still separates commands, so `git status \& rm -rf /` is one piece here and two commands there. localcode therefore turns an `allow` into an `ask` whenever the shell is not one it knows to be POSIX — `sh`, `bash`, `dash`, `ash`, `ksh`, `mksh`, `zsh` or `busybox`. A `deny` is unaffected: it needs one piece to match rather than all of them. This applies to the `cmd.exe` fallback on Windows as well, whether or not `shell` is set.

On Windows every command runs with `NoDefaultCurrentDirectoryInExePath=1` in its environment, whichever shell runs it. Without it `cmd.exe` looks in the current directory before `PATH`, so a `git.bat` in the workspace ran in place of git for every `git` command an allow rule passed. A program in the working directory has to be named with its path under `cmd.exe` too: `.\gradlew build`, not `gradlew build`. The variable is inherited, so it also covers the `cmd.exe` that npm runs package scripts under.

### Subagent delegation depth

`subagent_depth` bounds the nesting depth for subagent delegation across `Task` and `TaskBackground`. Setting `subagent_depth` to 1 permits top-level delegation, but prevents subagents from launching further subagents. Setting `subagent_depth` to 0 disables subagent delegation entirely. Omitting `subagent_depth` means 3, which is the limit localcode has always enforced, so a config that does not mention it behaves as it did before this key existed. opencode's own default for the same key is 1; a file written for opencode and left unset therefore permits one more level here than it does there, and setting the key says which you mean. Exceeding the configured limit fails the tool call immediately with an error naming the limit.

### Orchestration

Orchestration is everything that hands work to another agent. It is disabled by default. With it off the model delegates to no agent, including agents declared in config.json. It has three equivalent controls:

| Control | Location or effect |
|---|---|
| `/orchestrate on\|off` | Answered by the daemon, so both clients have it. Saved to config.json. |
| Settings window | The Orchestration switch on the Tools tab. |
| `"orchestrate": true` | In config.json. |

With it on:

| Added | Detail |
|---|---|
| Six specialist agents | `explore`, `librarian`, `oracle`, `plan`, `implement`, `verify`. They exist without being configured, and disappear again when the switch is turned off. See [What the roster needs from your config](#what-the-roster-needs-from-your-config). |
| `Task` | Delegate one request to an agent and wait for its answer. Offered while there are two or more agents to delegate to. |
| `TaskBackground` and `TaskCollect` | Launch several agents at once and pick up the answers together. See [Running several at once](#running-several-at-once). |
| A delegation policy | Added to the system prompt of top level sessions. It tells the model to work out what is being asked, send wide reading to a sub agent, do the narrow work itself, verify before reporting, and say what it checked. |
| `Orchestrate` | A validated multi-stage plan of delegated stages, described below. |

Delegation adds model calls and token usage. The specialists need at least one profile in config.json. With no profile for them and at most one declared agent there is nobody to delegate to, and `/orchestrate on` says so.

`Task` delegates one request at a time. `Orchestrate` declares stage order, fanout, result types, and limits before execution.

The model submits a plan through `Orchestrate`. LocalCode validates agent names, stage references, and counts before starting work. Invalid plans return a reason and run no stages.

#### What the model is told

Two policies are added to top-level turns while the feature is on: the delegation policy in the table above, and a plan policy saying when a plan is worth its cost.

Use orchestration for independent review dimensions, per-item checks, or structured surveys. Use `Task` for one delegated question.

Both policies vary by roster and by model family, matched on the model id. The first row that applies wins:

| Case | Delegation policy | Plan policy |
|---|---|---|
| The quick, balanced and deep classes all resolve to one profile, for example with one profile configured | Solo policy, for any model family. Delegate only to keep long reading out of this context. Do not delegate review, planning, or running the build. | A stage buys a separate context and nothing else. Do not use a plan for several opinions on one question. |
| Default | The full policy, for models that follow one stated once. | The full plan policy. |
| GPT and o series (`gpt-`, `o3`, `o4`) | Adds a stopping rule: delegate a question once, and do not delegate the agent's own reasoning. | Adds a stopping rule: do not plan work the agent could simply do. |
| Gemini | Adds a concrete delegation threshold. | Adds a concrete threshold for when a plan is worth it. |
| Local open weight models (qwen, glm, kimi, llama, mistral, gemma, deepseek, `gpt-oss` and similar) | Short policy with one rule per line. Background delegation omitted. | Short policy focused on a single list fanout. |

Stage agents receive neither the orchestration policy nor the `Orchestrate` tool.

#### A plan

| Field | Meaning |
|---|---|
| `goal` | Run objective supplied to every stage agent. Stage agents do not receive the parent conversation. |
| `stages` | Ordered stages. Each completes before the next starts, except a stage marked `pipeline`. |

A stage is one of three kinds:

| Kind | What it does |
|---|---|
| `step` | Its agent runs once. |
| `fanout` | Its agent runs once per item in `over`, times `copies`, at most four at a time. |
| `barrier` | Its agent runs once, handed everything the stages before it kept. |

| Stage field | Meaning |
|---|---|
| `name` | Lowercase, with no spaces, line breaks, dots or dollars. How a later stage refers to this one. |
| `agent` | Which delegatable agent runs it. Checked against the roster the turn was admitted with. |
| `role` | Tool role: `readonly` (default), `builder`, or `runner`. Intersected with agent restrictions. Plans cannot enumerate tools or widen an agent's permissions. |
| `prompt` | Stands on its own. Three substitutions and no others: `{{task}}`, `{{item}}` in a fanout, `{{input}}` for what earlier stages kept. |
| `over` | Fanout only. A list you write, or one entry of the form `$stage.field` naming an earlier stage and one of its `strings` fields. |
| `copies` | Fanout only. Independent agents per item. |
| `returns` | Field name to type (`string`, `bool`, `number`, `strings`). A stage that declares this gets an `Answer` tool in exactly that shape. |
| `keep` | One returned field. Results where it is false or empty are dropped. |
| `unanswered` | What to do when an agent does not answer in the declared shape: `skip` (default), `keep`, `fail`. |
| `repeat_until` | One returned field. While it is false or empty the stage runs again, up to `max_rounds`. A rerun carries the earlier rounds in `{{input}}`. Step and fanout stages only: a barrier with `repeat_until` is refused. |
| `pipeline` | Fanout only, and only over `$prev.field` of the fanout immediately before it. The stage starts on an item as soon as the agent that found it, and every agent launched before that one in the same stage, has finished, instead of waiting for the whole stage. A fast agent's items wait for slower agents launched earlier, so the items, their order and the report are the same on every run. Near the 32 agent turn ceiling, a stage's item also waits while a stage before it could still need the remaining places, so the items that run are the ones the same plan runs without `pipeline`. The prompt cannot use `{{input}}`, which is still being written when the stage starts, and neither this stage nor the one before it may repeat. A free slot goes to the earlier stage first. A stage before it that stops the run with `unanswered: fail` also stops the pipelined agents already running. Chains are allowed: a pipelined stage can feed another. |
| `repeat_until_dry` | One returned `strings` field. The stage runs again while its rounds keep finding values not returned before (case and spacing ignored), and stops after `dry_rounds` rounds in a row add nothing. Every round's kept results carry forward, and a rerun carries all of them in `{{input}}`. A round in which no agent answered does not count as dry. Step and fanout stages only, and not together with `repeat_until`. |
| `dry_rounds` | With `repeat_until_dry`: how many rounds in a row without anything new end the loop. 1 to 3, default 1. `max_rounds` must be larger. |
| `max_rounds` | Required with `repeat_until` or `repeat_until_dry`. How many times the stage may run in total, at least 2. Counted against the run ceiling like any other launches. |

`keep` filters results by one returned field. It supports no expression language. For example, `{"survives":"bool"}` with `keep: "survives"` retains true results.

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

#### What it does and does not promise

| Constraint | Behavior |
|---|---|
| Ceilings | 8 stages, 16 items per fanout, 8 copies, 32 agent turns per run, 5 declared fields per stage, 4 agents at once. A plan that exceeds one is refused at validation. A fanout over `$stage.field` is the exception, because its width is unknown until the run. It takes the first 16 distinct items. Items past the ceiling of 32 agent turns do not run, and the report gives their count. A stage that would pass that ceiling stops the run, and the report names the stage. |
| Timeouts | 10 minutes per agent turn; 30 minutes per run. |
| The run | One task of the conversation, shown as an `orchestration run` row. Every agent it launches is a task under that row, not under the conversation. While it runs, the row names the stage and how many of its agents have finished, for example `look: 2 of 4 finished`. The terminal shows the same on the busy line when it is the only task running, and in `/tasks`. |
| Cancellation | The turn waits on the run, so Esc stops the whole run including the stage in flight. Deleting the run's row does the same. |
| Letting go | Let go (Ctrl+B in the terminal, the "let go" button in the browser) releases the whole run, not one of its agents. The turn gets its prompt back, the run finishes on its own, and its report is the last entry in the run's task. Stage lines from then on go into the run; the ones already in the conversation stay there. Letting go from inside the run's own session releases the run too. |
| Permission | Confirmation before each run the model starts. Shows maximum limits because referenced fanout sizes are unknown until earlier stages complete. A saved workflow and a resume ask as [Saved workflows](#saved-workflows) and [Resuming a run](#resuming-a-run) say. |
| Repeats | Fanout items from prior results are deduplicated after case and whitespace normalization. The report includes the duplicate count. A `repeat_until` stage reruns until its field holds true on every kept result, and the report says after how many rounds it settled, or that it did not. A `repeat_until_dry` stage's report says after how many rounds it ran dry, or that it used every round without running dry. |
| The report | Generated from execution records by LocalCode, not model summarization. |
| Nesting | Nested orchestration is refused. |

#### Resuming a run

`/workflow resume [run]` runs a stopped run again and reuses every agent turn that finished. With no run named, it resumes the last run of this conversation. A run that `/rewind` took back is not resumed. A run's id is in the reply that reported it, and `/tasks` lists it.

* Reused: a unit that completed, with its declared fields when the stage declares `returns`. Its answer is read from the run's own record. No model is called.
* Run again: a unit that failed, timed out, was cancelled (including part way through its answer), never started, or did not give its declared fields. A unit whose prompt changed, because an earlier stage's kept results changed, also runs again.
* A unit matches by its stage, its agent, the agent's profile, provider and model, its tool allowlist, its full prompt, its declared fields, its item, copy and round, and the directory the run works in. A changed config therefore runs the affected units again, and after `/workspace` moves the conversation every unit runs again.
* The plan is the one the run recorded, not the current file. A saved workflow edited since does not change what a resume runs.
* The resume is a new run, and the report says how many answers it reused. Reused answers count toward the 32 agent turn ceiling. A resume of a resume reuses the answers the first resume reused.

Refused when:

* The run is still running.
* The run belongs to another conversation, for example in a fork's copy of the record.
* Any run of the same lineage is running, including one that was let go: the run itself, a resume of it, a resume of that resume, or the run it was resumed from.
* The plan no longer validates against the current agents.
* The run stopped at the 32 agent turn ceiling. The answers a resume reuses count toward that ceiling, so it would stop at the same place. Run the plan over fewer items, or split it. A run from v0.169.0 is read by the last line of its report, which that version wrote without the marker later versions add.
* The same conditions as `/workflow run`: a scheduled turn, a booked command, inside a run or a debate, or orchestration off.

A run with a `builder` or `runner` stage asks before it resumes. A finished unit's edits may have been reverted since, and a cancelled unit may have stopped half way, so the question names the stages that can write. The question is asked every time: it offers allow and deny only, and an answer covers that one resume. A rule that allows `Orchestrate` still answers it. A readonly run resumes without asking.

#### Saved workflows

A plan can be kept in a file and run again by name. `/workflow run <name> [args]` runs it with no model turn: the plan that runs is the file.

| Command | What it does |
|---|---|
| `/workflow` or `/workflow list` | Every workflow this conversation can run, with its description, its arguments, and why it cannot run here when it cannot. |
| `/workflow show <name>` | The file, where it is, whether it validates here, and the plan. |
| `/workflow run <name> [args]` | Runs it. The line and localcode's report become a turn of the conversation, so the model reads the report on its next turn. The run is one task, like any other run: Esc stops it and let go moves it to the background. A run that is let go replies with where its report will be. |
| `/workflow resume [run]` | Resumes a run that stopped, reusing what finished. See [Resuming a run](#resuming-a-run). |
| `/workflow save <name> [--user] [--force] [description]` | Saves the last plan that ran in this conversation and was not taken back by `/rewind`, to the project or, with `--user`, to the home directory. Shows what it saved. Will not replace a file without `--force`. |
| `/workflow delete <name> [--user]` | Deletes the project's file, or the home directory's with `--user`. |

Workflows are read from `<workspace>/.localcode/workflows/<name>.json`, then `~/.localcode/workflows/<name>.json`, on every use. A project file wins over a home file of the same name.

| Field | Meaning |
|---|---|
| `name` | How it is run. Lowercase letters, digits and hyphens, and the same as the file's name. |
| `description` | What it is for, shown by `/workflow`. |
| `args` | What to pass after the name. Empty means it takes no arguments, and passing some is refused. A workflow whose plan uses its arguments must say here what they are. |
| `plan` | A plan, as above. `{{args}}` may appear in its goal and any prompt, and a fanout may spread over the arguments with `over: ["$args"]`. |

How arguments are used:

* `{{args}}` is replaced by the arguments exactly as typed, in the same single pass as the other substitutions. Nothing in the arguments is read as a template, so an argument containing `{{input}}` is text.
* `over: ["$args"]` makes one item per argument: separated by spaces, tabs or line breaks, with single or double quotes keeping one together, and a repeat (case and spacing ignored) dropped. At most 16. A single argument starting with `$` is refused, because it would read as a reference to a stage.
* A workflow that takes arguments is refused without them.

Who is asked:

* A workflow in the home directory runs when you type it. When the workspace is the home directory, its workflows are the project's and ask.
* A project's workflow asks first, because it arrives with a clone and any agent that can write the project can edit it. The question names the workflow, the start of the file's SHA-256, which agents and roles it uses and its ceilings, then the workflow's goal. "Always" approves that exact file, by its whole SHA-256; an edited file asks again.
* A rule that allows `Orchestrate` itself, including the one an "always" to a model's Orchestrate call writes, answers these questions too. A deny rule for `Orchestrate` refuses both.
* `save` and `delete` without `--user` refuse when the project's `.localcode` or `.localcode/workflows` is a symbolic link, so a repository cannot point them at another directory.
* It is not run in a scheduled turn, from a command the model booked, inside a run or inside a debate, and orchestration must be on.
* `/workflow run`, `resume`, `save` and `delete` are refused while a turn is running. Send them again once it ends. Listing and showing are not refused.

The model does not run saved workflows itself in this version.

#### What the roster needs from your config

Orchestration creates six specialists from available profiles. Explicit specialist declarations are optional.

The roster uses three profile categories:

| Kind | Agents | Work |
|---|---|---|
| quick | `explore`, `verify` | Searching, running a build |
| balanced | `implement` | Making one self-contained change |
| deep | `plan`, `oracle`, `librarian` | Judgement: design, review, reading something long |

With one profile, all specialists use that profile. With no profiles, no roster is created and the enable response reports it.

Profiles named `smart-quick`, `smart-balanced`, and `smart-deep` override automatic category matching. Otherwise, LocalCode classifies model IDs.

Profiles named `opencode:` come from an opencode file listed under `include`. The roster uses them only when no other profile exists. It never uses an `opencode:agent:` profile.

`config.example.json` includes the six built-in prompts. A test in `internal/smart` checks that these definitions match the roster.

Declare the same agent name to replace its prompt, model, and tools. LocalCode does not merge the built-in definition into an explicit definition.

#### The specialists

| Agent | Runs on | Tools | For |
|---|---|---|---|
| `explore` | the quick profile | `read_file`, `glob`, `grep`, `Skill` | Finding where something lives. Paths and line numbers, not explanations. |
| `librarian` | the deep profile | `read_file`, `glob`, `grep`, `Skill` | Working through documentation, a long file, or an unfamiliar subsystem. |
| `oracle` | the deep profile | `read_file`, `glob`, `grep`, `Skill` | Reviewing a change or a design for what is actually wrong with it. |
| `plan` | the deep profile | `read_file`, `glob`, `grep`, `Skill` | Turning a large request into ordered, concrete steps. |
| `implement` | the balanced profile | `read_file`, `write_file`, `edit`, `bash`, `glob`, `grep`, `Skill` | One self contained change, carried out and checked. |
| `verify` | the quick profile | `read_file`, `bash`, `glob`, `grep` | Running the build or the tests and reporting what happened. |

Enforced restrictions:

* Specialists do not receive delegation tools.
* Delegation depth is limited by `subagent_depth`, three levels when unset, including background tasks. See [Subagent delegation depth](#subagent-delegation-depth).
* `explore`, `librarian`, `oracle`, and `plan` have no shell access.

Specialists are instructed to return fewer than 300 words, with file paths and line numbers instead of copied output. Their source-reading context remains separate from the parent context.

Explicit definitions under specialist names remain unchanged.

#### Which model each specialist runs on

Specialists select a capability class from configured profiles, not a hard-coded model.

| Class | Wants | Matched from the model id by |
|---|---|---|
| `quick` | Low-latency lookup | `haiku`, `mini`, `flash`, `nano`, `lite`, `small`, `turbo`, and small parameter counts such as `-8b` |
| `balanced` | Implementation | `sonnet`, `coder`, `medium`, `gpt-4`, and mid parameter counts such as `-30b` |
| `deep` | Complex analysis | `opus`, `gpt-5`, `pro`, `ultra`, `thinking`, `-r1`, and large parameter counts such as `-70b` |

The lightest matching class wins. For example, `gpt-5-mini` is `quick`. A missing class falls back to the nearest class, then the remaining one. After that it takes `default_profile` when the roster may use that profile, then the first usable profile by name. A single configured profile serves all specialists.

Use explicit profile names to override classification:

```json
"profiles": {
  "smart-quick": { "provider": "local", "model": "whatever-my-server-loaded" },
  "smart-deep":  { "provider": "bedrock", "model": "us.anthropic.claude-opus-4-6-v1" }
}
```

#### Running several at once

Use `TaskBackground` and `TaskCollect` for independent work:

1. `TaskBackground({"agent":"explore","prompt":"..."})` three times. Each returns a task id straight away and the orchestrator keeps working.
2. `TaskCollect({})` once. It waits for all of them and returns the answers in the order they were launched, so the model can match each answer to what it asked. `TaskCollect({"task_id":"..."})` takes just one and leaves the rest outstanding.

Stopping collection does not cancel tasks. Unfinished tasks remain available for later collection. `TaskCollect` reports how many remain running.

Maximum eight uncollected tasks per session. Further launches are refused until results are collected.

Background tasks appear in the Web UI's right panel while they run, the same as tasks started through the API.

### Smart Agent

Smart Agent changes how one agent works: a work-order prompt, enhanced tools, fallback, tracing, cache markers, and credential-path checks. It delegates nothing: handing work to another agent is [Orchestration](#orchestration). It is disabled by default. Use the Smart Agent switch on the settings window's Behavior tab, `/smart-agent on|off`, `/config smart_agent on|off`, or `"smart_agent": true`.

Each admitted turn retains its initial Smart Agent setting:

| Unit of work | Sees the change |
|---|---|
| A message not yet sent | Yes, immediately |
| A turn already running | No. Its tool allowlist, fallback chain, cache markers, credential guards and turn log all stay as they were when it started, even if it is in a long tool loop. The orchestration switch is held the same way, so the delegation roster its `Task` and `TaskBackground` schemas advertise does not change mid-turn either |
| A sub agent started by `Task` | No. It runs under the state its parent turn was admitted with |
| A background task launched with `TaskBackground` | No, including while it is waiting for a free slot. A specialist admitted with a read only tool list starts with that list whenever it eventually runs |

If the settings window cannot write config.json it says so beside the switch: the change is applied to the running daemon either way, and the warning is only about whether it will survive a restart.

#### What it adds

| Added | Detail |
|---|---|
| A work-order prompt | Appended to the system prompt of top level sessions that do not orchestrate. It tells the model to work out what is being asked, look narrowly, do the work itself, verify before reporting, and say what it checked. It names no sub agent. With orchestration on, the delegation policy states the same order instead. |
| [File and search behavior](#file-and-search-behavior) | Paged reads, bounded search with explicit notices, and edit diagnostics. Grep completeness fixes apply in both modes. |
| [Fallback chains](#fallback-chains-when-a-model-will-not-answer) | A turn survives a rate limit or an outage by retrying the same endpoint with a bounded backoff, then moving to the next profile, re-deriving the prompt for the model it moved to. |
| [A turn log](#the-turn-log) | One JSON line per thing that happened, correlated across sub agents by a trace id. |
| [Cache breakpoints](#prompt-cache-breakpoints) | The tool schemas, the system prompt and the tail of the conversation are marked, so the provider can serve the unchanged part of every request from cache. |
| [File-access checks](#secrets-and-the-workspace-boundary) | Credential-path denial for `read_file`, `view_image`, `write_file`, and `edit`. The workspace boundary applies with Smart Agent off as well. |
| `update_plan` and `ask_user` | A checklist the model keeps while it works, and a question put to the person without ending the turn. Neither is offered with Smart Agent off. See [Available tools](#available-tools). |
| Prompt additions | The verify policy, the tokens left in the window, and a compaction note naming what the summary replaced. See [`/context`](#context). |
| [A trust boundary](#the-trust-boundary) | The system prompt states which sources are instructions and which are data, and MCP output arrives framed as data. |

<a id="the-tools-get-sharper-too"></a>

#### File and search behavior

Smart Agent changes file-tool schemas and execution behavior together. Both use the setting captured at turn admission.

The table below applies only with Smart Agent enabled. [Grep completeness reporting](#grep-completeness-reporting) applies in both modes.

| Tool | With Smart Agent on |
|---|---|
| `read_file` | Supports `offset` and `limit`. Default: 800 lines. Footer reports range, total lines, and continuation offset. Binary files are identified rather than rendered. |
| `grep` | Skips binary files, version-control internals, and package caches. Maximum 200 matches, 30 per file. Matching lines are clipped at 400 bytes on a rune boundary. Limits and skipped content are reported. |
| `glob` | Same reported directory exclusions as grep. Maximum 500 paths. Directory components after `**` are supported, including `**/cmd/*.go`. |
| `edit` | Reports whitespace differences, punctuation differences (curly quotes, dashes, non-breaking spaces), exact line bytes, CRLF, candidate line numbers, and duplicate matches. Successful edits return numbered changed lines. |
| `write_file` | Says whether it created the file or replaced one, and how many lines the replaced one had. |

Tool limits:

* `edit` reports near matches but never applies them automatically. This includes the punctuation pass: a curly apostrophe where the file has a straight one is named and quoted, not silently folded, because an edit that rewrites characters the model did not ask to change is a different edit.
* Search skips version-control internals and package caches. It does not exclude `vendor`, `build`, `dist`, or `target` by default.
* Every output limit is reported.

<a id="three-grep-answers-that-were-wrong-not-short"></a>

#### Grep completeness reporting

These grep behaviors apply with Smart Agent enabled or disabled.

| Condition | Behavior |
|---|---|
| Result limit | Reports `[stopped at the 200-result limit ...]` and suggests narrowing the search. |
| Long lines | Reads lines up to 1MB. Reports files whose scan could not finish. |
| Unreadable files | Reports affected paths, including permission failures and dangling symlinks. |

Notices name up to three affected paths, then report the remaining count.

Complete searches retain the ordinary `file:line:text` format.

#### Fallback chains: when a model will not answer

Fallback profiles allow a turn to continue after eligible provider failures. Smart Agent must be enabled.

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
| Before fallback | Transient failures retry the same endpoint twice, after 1s and 2s. Credential and model-identity failures skip retry. Cancellation during backoff records cancellation, not an unattempted retry. |
| Eligible failures | Exhausted rate-limit or quota retries, 5xx and gateway errors, refused or timed-out connections, unavailable model, or invalid credentials. |
| Excluded failures | Context overflow uses same-model compaction. Invalid parameters and schemas end the request. A partially emitted answer does not switch models. |
| Classification | Uses the reported cause, not only the exception type. For Bedrock `ValidationException`, missing models and access entitlement may trigger fallback; invalid fields do not. An Anthropic API or OpenAI-compatible error reply is read up to 16 KB, for the transcript and for this decision. The request LiteLLM prints back after the cause of a refusal (`Received Messages=`) is left out, so the conversation is neither printed into the transcript nor searched for these phrases. |
| Ineligible error | Ends the turn without contacting or consuming a fallback entry. |
| Order | Primary profile's flat list, in order. Fallback profiles' own lists are not followed. |
| Visibility | Transcript records each retry and model switch with the failure reason. |
| Validation | Profile names checked at config load. |

Fallback rebuilds the request for the selected model family, including orchestration policy and formatting notes.

A fallback to a model that is not sent images (see [Which models are sent images](#which-models-are-sent-images)) drops `view_image` from the request. Each image in the history is sent as a note saying it was left out. The history keeps the image itself. A fallback to a model that is sent images is offered `view_image` and sent the images, whatever the first model was.

#### The turn log

Smart Agent writes a structured record of what each turn did to `~/.localcode/trace/localcode-<date>.jsonl`, one JSON object per line.

Trace records supplement the transcript with provider selection, cache usage, tool duration, delegation, retries, and compaction.

| Field | Meaning |
|---|---|
| `trace_id` | Top-level turn ID inherited by all delegated work. |
| `span` | `turn.start`, `model`, `tool`, `delegate`, `retry`, `fallback`, `compact`, `turn.end` |
| `session_id`, `parent_session_id` | Which session, and whose child it is |
| `agent`, `profile`, `model`, `provider` | Who answered, on what |
| `input_tokens`, `output_tokens`, `cache_read_tokens`, `cache_write_tokens` | Token usage and cache accounting. |
| `tool`, `duration_ms` | Which tool and how long it took, timed around the whole call so a wait on a permission prompt reads as a wait |
| `finish_reason`, `fallbacks`, `retries`, `compactions` | Completion reason and recovery counts on `turn.end`. |
| `prompt_manifest`, `prompt_assets`, `prompt_untrusted` | Which prompt assembly this call was built from, which assets it selected, and which of them carried external content. Identities only, never the bodies. See [`/context`](#context) |

```bash
jq -c 'select(.trace_id=="a1b2c3d4e5f6a7b8")' ~/.localcode/trace/localcode-2026-08-25.jsonl
```

`GET /api/trace` returns recent in-memory records. Filters: `?limit=`, `?session=`, and `?trace=`. Smart Agent must be enabled. Files are created on the first record.

Trace retention defaults to 30 days. Cleanup runs after configuration loads and at daily rotation. `trace_max_age_days` changes the age limit; zero or negative values use the default. `trace_max_total_mb` additionally removes oldest files to meet a size limit. Today's active file is never removed.

The same limits apply separately to the manifest directory. A trace may outlive its manifest; `/context <id>` reports missing manifests. Each immutable assembly is written once per day, regardless of reuse.

#### Prompt cache breakpoints

Smart Agent marks stable request prefixes for provider prompt caching.

| Backend | What is marked |
|---|---|
| Anthropic API | `cache_control` on the last tool, on the system prompt, and on the last block of each of the last two messages |
| Bedrock | A `cachePoint` after the tools, after the system prompt, and after each of the last two messages |
| openai-compatible | Nothing. Local servers do their own prefix caching with nothing to declare |

Conversation markers move as history grows. Two message markers preserve cache lookup coverage after long tool rounds. Tool, system, and message markers use four cache points in total.

Providers ignore unsupported or undersized cache prefixes. Minimum sizes depend on the provider and model.

A hosted OpenAI-compatible provider with its own explicit cache controls gets nothing marked today: the openai-compatible request builder sends no cache fields at all, so there is nothing to switch on. Supporting one would mean adding that provider's fields to `internal/provider/openai.go` (the `CachePrefix` flag on the request is already set provider-agnostically; only the Anthropic and Bedrock adapters read it). Until then, those providers serve the stable-prefix request shape with no breakpoints, and any caching is whatever the server does on its own.

Each specialist has its own session prefix and cache.

#### Secrets and the workspace boundary

The credential-path check requires Smart Agent. Explicit tool rules can override it. The workspace boundary is always enabled and requires separate outside-access approval.

Smart Agent denies `read_file`, `view_image`, `write_file`, and `edit` for credential-like paths. The full list is `secretPatterns` in `internal/config/rules.go`. Each pattern is matched against the path as the model wrote it, at any depth. A file in the project is denied the same as one in the home directory.

* Environment files: `*.env` and `*.env.*`
* SSH keys: `*id_rsa*`, `*id_ed25519*`, `*id_ecdsa*`, `*id_dsa*`, and anything under a `.ssh/` directory
* Certificate and keystore files: `*.pem`, `*.key`, `*.p12`, `*.pfx`, `*.keystore`
* Tool credentials: `.aws/credentials`, `.aws/config`, anything under a `.gnupg/` directory, `.kube/config`, `.docker/config.json`, `*.npmrc`, `*.pypirc`, `*.netrc`, `*.htpasswd`
* Credential files: `*credentials.json`, `*service-account*.json`

`skip_permissions` does not override a denial. To permit a credential path, add an explicit rule:

```json
"permission": { "read_file": [{ "match": "*.env", "decision": "allow" }] }
```

The credential-path check does not parse shell commands. `bash` remains subject to its own permission rules.

### Browser

The model can work a web page the way a person does, in a browser shown in the desktop window's browser panel, between the conversation and the right panel. The person can watch it and take over at any point.

| Item | Behavior |
|---|---|
| Turning it on | The Browser switch on the settings window's Tools tab, `/browser on`, or `"browser": true` in config.json. Off unless set. |
| Where it works | The desktop window only. The model is offered the `browser` tool while the setting is on and the conversation is open in a desktop window. A Web UI in another browser, the TUI and `localcode run` never have it. |
| Browser | Google Chrome, or Microsoft Edge when Chrome is not installed. `browser_path` names another one. It runs with no window of its own; the panel is its window. |
| Profile | The first use copies your last used Chrome (or Edge) profile to `~/.localcode/browser`: cookies, saved passwords, site storage and preferences. History, extensions, caches, and autofill data (addresses and payment cards) are not copied. Page zoom is not kept: the copy's default zoom and each site's zoom are removed at every start, and every page is at 100%. "copy Chrome profile again" in the settings window copies it again for sites you signed in to since, and closes every tab. A file your running browser holds locked is skipped and named in the settings window; close that browser and copy again for it. With no profile to copy, the browser starts on an empty one, which keeps its passwords in the profile rather than in the system keychain. Sync is off: the model's browsing is not synced to a browser account the copy is signed in to. |
| Conversations | One browser for the daemon, so every conversation shares the copied logins. Each conversation has its own tabs for as long as it exists, one of them active, and the panel shows the active tab of the conversation on screen. Opening another conversation shows that conversation's page, or no page if it has none. Nothing from the conversation before stays in the panel: its last frame, its address, an error from its address bar. A link that opens a new tab adds it and makes it the active one. A link opened behind the page (Ctrl, Cmd or the wheel) adds its tab and leaves the active one as it was. A page opened from a popup window (one a script opened with a size, such as a sign-in window) gets a window of its own, and covers no other conversation's page. Closing the active tab makes its opener active again while the opener is open, and otherwise the tab before it in the strip. The panel's tab strip opens, switches and closes tabs; see below. Deleting or archiving the conversation closes its tabs; retrieving an archived one does not bring them back. |
| Questions | None for web pages (files: see below): the model opens pages, clicks and types, passwords included, without asking. A `deny` rule for `browser` keeps a site out of reach: `{"browser": [{"match": "*bank*", "decision": "deny"}]}`. The browser sends no HTTP request to a matching URL, whatever leads there: a `navigate`, a redirect, a click, a frame, back and forward, a tab a link opened, a service worker, an image or script on an allowed page, or the panel's address bar. A WebSocket an allowed page opens is not checked: the browser's DevTools interception, which the check is built on, does not see WebSockets. A `navigate` to it is refused before it is sent, and an action that leads there is refused naming only the site. The rules are read on every request, so a rule added while the browser runs applies to the next one. A page already open when its rule was added stays on screen, and the model's every action on it is refused. |
| Agents' rules | Every conversation and agent shares the one browser, so the browser refuses what any rule denies: the top-level `permission` block, or an agent's own rules for `browser`. An agent's `allow` does not lift a top-level `deny` for the browser. An agent's catch-all (`"*"`) rule applies to that agent only. |
| Requests the browser makes itself | Turned off, because the deny rules cannot see them. Preloading is off in the browser's profile, so a page cannot have another page fetched ahead of a click (link prefetch, speculation rules, prerender). Background Fetch is off. A page's requests skip its service worker, so a worker cannot answer a navigation from navigation preload or from its cache. A request the browser starts on its own that is not named here is not checked. |
| Page size | 1280 pixels wide, and as tall as fills the panel below its address bar: the panel sends the room it has when it shows a conversation and whenever that changes (the window, the panel's width, the panels beside it), and the conversation's tabs, and the tabs it opens after, take that height. From 320 to 2,560 pixels: past those the picture keeps the page's proportions inside the panel. 800 pixels until a panel says. The width stays 1280 at any panel size, so a page is laid out the same and a point read off a screenshot is where it was. A screenshot says its size. |
| Addresses | `http`, `https`, `file` and `about:blank`. A full path (`/Users/me/report.html`, `C:\Users\me\report.html`) is opened as its `file://` address. A `file://` address on another computer (a host other than `localhost`, or a Windows share) is refused, and so is a `javascript:` or `data:` address. |
| File pages | A conversation's pages load these files and no other: any file in the conversation's workspace; a file opened for the conversation (one you opened in the address bar, or one the model was allowed to open), as a page's own document; and, from the page that shows such a file, what is in that file's folder and below (its images, styles, scripts and frames, and a link it follows). The folder belongs to that page, and to a page it opens (a link with `target=_blank`): another page of the conversation, such as one the model wrote in the workspace, cannot load from it. The page gets it when it shows the opened file, not when it asks for it, and loses it as soon as it asks for a file outside the folder, the workspace's included. A web page or `about:blank` in between does not take it away: such a page cannot load a file, and going back to the file beside the opened one works. Every other file request is failed. Where a path leads decides, links followed. An opened file stays opened for as long as the conversation's tabs are open. A file a `deny` rule for `read_file` covers is never loaded. |
| Files and the model | The model's `navigate` to a file asks what `read_file` would ask for that path: nothing for a file in the workspace, a question for one outside it (unless its folder was allowed for reading, see [Leaving the project](#leaving-the-project)), and a refusal for one a `read_file` deny rule covers. Its other actions on a file page it did not open in that tab (one you opened, one a link led to, the same file in a tab opened later) ask the same question first, since what they return is the file. A file you open in the address bar asks you nothing. |
| localcode itself | Every request the browser sends carries `LocalcodeBrowser` in its User-Agent, and the daemon refuses every request that does. A page the model opens cannot reach localcode's own API on any port a daemon listens on. |
| Ending | The browser starts at its first use and quits when the setting is turned off, when the window closes, or when localcode exits. With `browser_restore` on (the default), each conversation's tabs open again after a restart: see [Restoring after a restart](#restoring-after-a-restart). The first start on a machine can take over a minute. A request that stops waiting first (the panel waits 45 seconds, the `browser` tool 60) is told the browser is still starting, and the start goes on for the next request. A browser not listening within 3 minutes is stopped, and the request says so. A browser a crashed run left on the profile is closed by the next start. A second localcode on the same machine cannot use the browser while the first one runs it: the tool says which process holds it. |

Everything the copied profile is signed in to is reachable by the model. Use the browser setting where that is acceptable, and deny the sites it must not touch.

Snapshots, the browser's and the remote desktop's, are kept for `snapshot_max_age_days` days in config.json, 30 when unset. Zero or below means that default: the age cannot be turned off, as with `trace_max_age_days`. The daemon removes older ones a minute after it starts and once a day after that, from the snapshot folder of every conversation's working directory (archived and background conversations included) and of the home directory. Only snapshot files go, by the time in their name: the `.gitignore` and anything else in the folder stay. A conversation shown after its snapshots were removed says so where each one was. A folder no conversation works in any more, such as one whose only conversation was deleted, is not swept.

Above the address bar are the conversation's tabs. A click on a tab makes it the one the panel shows and the model works in. Its `×` closes it. Closing the tab shown shows the tab that opened it, if a link did and that tab is still open, and otherwise the one before it. `+` opens an empty tab and puts the cursor in the address bar for its page. A tab a link opens appears there too. A link opened with the wheel, or with Ctrl, Cmd or Shift held, opens as it does in a browser, and so does Enter on a focused link with one of them held. With Ctrl (Cmd on macOS) or the wheel, its tab opens behind the one shown. With Shift as well, or with Shift alone (a new window in a browser), its tab is the one shown. The panel shows the page from a stream of frames. A tab that closes, such as when the browser restarts, leaves "No page yet" rather than its last frame. Drag its left edge to resize it; see [Resizing and hiding the side panels](#resizing-and-hiding-the-side-panels). A click, a drag, the wheel, keys and a paste on it go to the page. Cmd (macOS) or Ctrl (elsewhere) with A, C, X, V, Z act on the page: copy and paste use the system clipboard. With Shift held as well, only Z (redo) and V (paste) do. Ctrl or Cmd with plus, minus, 0 or the wheel zooms the window, and is not sent to the page. A key the page does not use does nothing more: the browser's own shortcuts (a new tab, closing the tab, its help, its zoom) do not run. A character typed with Option or AltGr types that character. The address bar opens what is typed into it and starts the browser if it is not running; back, forward and reload act on the page. A stream that breaks, such as on a daemon restart, opens again.

The `browser` tool's actions:

| Action | Input | What it does |
|---|---|---|
| `navigate` | `url` | Opens the URL. A bare host gets `https://`. A full path or a `file://` address opens a file on this computer, as the File pages and Files and the model rows above say. |
| `back`, `forward`, `reload` | | History and reload. |
| `read` | | The URL, title, text (up to 15,000 characters), and every visible element that can be clicked or typed into, numbered `[n]` (up to 250). A password field reads as `(filled)`, never its value. |
| `screenshot` | optional `full_page`, `ref` | A snapshot: the visible page, the whole page (`full_page`), or element `[ref]` from the last `read`, up to 16,384 pixels tall. Saved as a PNG in `.localcode/snapshots/` under the conversation's working directory (under the home directory for a conversation with none), and shown under the call in the conversation. The directory gets a `.gitignore` that keeps its files out of git. Snapshots are kept for `snapshot_max_age_days` (see below). A model that is sent images gets the image, unless it is over 3,750,000 bytes or 8,000 pixels on a side; any other model, and any larger snapshot, gets the file's path and size. A request carries the newest images of the conversation within the limits in [Pasting an image](#pasting-an-image), snapshots and pasted images alike, and a note in place of each older one. |
| `click` | `ref`, or `x` and `y` | Clicks element `[ref]` from the last `read`, scrolled into view, or a point. |
| `type` | `text`, optional `ref` | Types the text where the focus is, or into element `[ref]` after clicking it. |
| `key` | `keys` | A key or combination: `Enter`, `Tab`, `Escape`, `ctrl+a`, `shift+Tab`. The plus key is `ctrl++` or `ctrl+plus`. With Ctrl, Cmd or Alt held, a key is a key press and types nothing. A key the page does not use does nothing more: the browser's own shortcuts do not run. Enter on a focused link with Ctrl (Cmd on macOS) held opens the link in a tab behind the active one; with Shift, in a tab that becomes the active one. |
| `scroll` | `direction`, optional `amount`, `ref` | Scrolls up, down, left or right by `amount` steps (default 3). |
| `wait` | `seconds` | Waits up to 10 seconds. |

Limits:

* Every page renders 1280 pixels wide, at 100% zoom. A click is sent as a point in that picture, so a zoomed page would not be where its picture shows it.
* Two desktop windows showing one conversation share its pages' height: the one resized last sets it, and the other shows the page at its proportions inside its own panel.
* A JavaScript dialog (`alert`, `confirm`, `prompt`) is answered OK at once, and the next result names it. A dialog a page opens before it is one of the conversation's tabs is answered OK and not named.
* A link to `about:blank` opened in a tab or a window of its own is not added to the conversation's tabs.
* Once a conversation has had a page in a popup window, the browser keeps one blank window of its own for what such a page opens. It is made again after each tab or window that is opened.
* Downloads and file pickers are not handled.
* Some sites refuse a browser with no window.
* On Windows a file the running Edge or Chrome holds open cannot be copied. The import report names it.

### SSH

The model can open SSH connections and work in them, and you can work in the same terminals. Each terminal is shown in the SSH panel, its own column after the browser panel, in the desktop window and in the Web UI. A terminal stays connected for as long as its conversation exists in the running localcode, between turns and while the panel is hidden, so a shell keeps its directory, its variables and the programs running in it.

| Item | Behavior |
|---|---|
| Turning it on | The SSH switch on the settings window's Tools tab, `/ssh on`, or `"ssh": true` in config.json. Off unless set. Turning it off closes every connection. |
| Where it works | The panel is in the desktop window and in the Web UI. The model is offered the `ssh` tool while the setting is on, in any turn but a scheduled run (nobody would answer a host key or a password) and a delegated sub-agent's (its terminals would be in a session no panel shows). A turn started from the TUI has the tool; its questions are answered in the panel of a desktop window or Web UI. |
| Lifetime | A connection ends when you close it, when the model closes one it opened, when the remote shell exits, when the server misses 3 keepalives (30 seconds apart, or `ServerAliveInterval` and `ServerAliveCountMax` from `~/.ssh/config`), when the conversation is archived or deleted, when the setting is turned off, or when localcode stops. Closing the desktop window stops localcode. With `ssh_restore` on (the default), a start opens the connections of the last run again: see [Restoring after a restart](#restoring-after-a-restart). `/update` and the settings window's Install button, with connections open, name them and update only when asked again within two minutes. A remote that sends output the terminal cannot draw ends that terminal, with the reason, and nothing else. Nothing else ends one: there is no idle timeout. Work that must outlive localcode belongs in `tmux` or `screen` on the remote. |
| Limits | 8 open connections per conversation and 32 in all. An ended terminal stays in the panel with its last screen until it is closed; a conversation keeps at most 8, the oldest going first. |
| `~/.ssh/config` | Read on every connect. Used: `Host`, `Match` with `all`, `host`, `originalhost`, `user` and `localuser`, `Include`, `HostName`, `User`, `Port`, `IdentityFile`, `IdentitiesOnly`, `IdentityAgent`, `CertificateFile`, `ProxyJump`, `UserKnownHostsFile`, `GlobalKnownHostsFile`, `HostKeyAlias`, `ServerAliveInterval`, `ServerAliveCountMax`, `ConnectTimeout`. A `Match` with any other criterion never matches; `Match exec` is never run. `/etc/ssh/ssh_config` is read after it. |
| Not supported | `ProxyCommand` (it runs a local command; use `ProxyJump`), agent forwarding, X11, port forwarding, and keys held by a security key unless your SSH agent holds them. |
| Authentication | In OpenSSH's order: the keys in your SSH agent (`SSH_AUTH_SOCK`, or the OpenSSH agent on Windows), your key files, keyboard-interactive, then a password. An encrypted key file asks for its passphrase only when the server accepts its public key. |
| Host keys | Checked against `/etc/ssh/ssh_known_hosts`, `~/.ssh/known_hosts` and `~/.localcode/ssh/known_hosts`, hashed names and `@cert-authority` and `@revoked` lines included. A key that differs from the one on record ends the connection, naming both fingerprints; fix the file yourself. A host with no key on record is a question in the panel, showing the fingerprint. An accepted key is written to `~/.localcode/ssh/known_hosts`. `~/.ssh` is never written. |
| Locale | `LANG` and every `LC_*` of localcode's environment are sent to the server, as OpenSSH sends them by default. A server that accepts them (`AcceptEnv`) runs the shell in your locale, which is what lets it read Korean typed into it. |

**Questions only you answer.** A host key, a password, a passphrase and a server's own prompts (a one-time code) are asked in the panel, in a box localcode draws above the terminal, and never in the conversation. The model cannot answer them: no action of the `ssh` tool does. An answer goes from the panel to the connection and nowhere else: not into the conversation, an event, a log or a file. A question shows a hidden panel, marks the conversation as asking in the session list, and waits 5 minutes. A server gives up sooner if its own login time runs out (OpenSSH's `LoginGraceTime` is 2 minutes); connect again.

**Taking over.** The terminal is shared. What you type goes to the shell at once. The model's `run`, `type` and `key` are refused for 10 seconds after you type, and, in a bash or zsh shell, while a command line you typed is unsent: from your first key until your Enter (Ctrl+M and Ctrl+J count as Enter, without Alt), or until the prompt your Ctrl+C brings, or until the line is as the prompt left it again (wherever the prompt is drawn, so Ctrl+L is fine). A Ctrl+C that brings no prompt (a shell with `stty intr undef` reads it as a character) clears nothing, and counts as a key of yours on the line until your Enter. Where the cursor is does not matter: after Ctrl+A the text is right of it and still counts, and so does the line after a Ctrl+U at its start. What you type after a Ctrl+C, yours or the model's, counts as typed at the prompt it brings. What you type while a command runs, and do not send, waits in the terminal if the command does not read it, and the shell draws it right after its next prompt. If what you typed is text alone, the terminal reads that line when the prompt is drawn: what of the text is there counts as typed until you erase it, send it or press Ctrl+C, and text the command read (`q` to a pager) is not there, so the line is empty. It reads as empty only where the row ends as the last prompt did (its last two characters): output drawn since the command ended (a background job's, before the prompt or after it), or a prompt whose end changed, keeps the line yours until your Enter or Ctrl+C, even once you erase the text. ASCII spaces alone change nothing a command runs and do not count; a no-break or an ideographic space counts as text. Backspace on an ASCII character counts as editing the text, unless you pasted where the shell has bracketed paste on. Ctrl+U in a remote shell counts as clearing it, after a paste too. Anything else keeps the line yours until your Enter or Ctrl+C, read by the command or not: a key that is not text (an arrow, Escape, the Tab key, Ctrl+D after text; Ctrl+D at the start of a line, which ends a command's input, is not one of them), a character no shell draws as typed (a zero-width space, a combining accent: zsh draws `<200b>`) or that the terminal draws in the cell before it (an emoji's skin tone), a Tab or a kept line end in what you paste, a bracketed paste where the shell at its prompt has bracketed paste off, text after a line you sent while the command ran, and a line whose prompt is slow to come or leaves the cursor at the left edge or in the last column. Enter, Ctrl+M or Ctrl+J without Alt, while the command runs, leaves nothing waiting. Ctrl+C while it runs (in a remote shell Ctrl+\ and Ctrl+Z too) drops what waits: what you type after it starts on an empty line, so Ctrl+D then leaves a REPL. With `stty intr undef` the key drops nothing, and what you typed before it is not followed. A line that is already yours stays yours past it, until your Enter or Ctrl+C at a prompt: the terminal cannot tell text after a line you sent while the command ran, which the key dropped, from text after a line the command read, which is on the shell's line. Keys other than text, typed while a full-screen program has the screen, are that program's. Text typed there is read as any other. A paste with a line end in it sends the line in a shell that reads a paste as typing (bash 3.2), and at a prompt what follows the line end counts as typed on the next line. In a shell with bracketed paste the whole paste stays on the line. Three things make the line count as typed on until your Enter, or until the prompt your Ctrl+C brings, whatever the screen shows after them: a line break in the line (a bracketed paste with a line end, or Alt+Enter, which zsh takes as one), Ctrl+O (it sends the line and recalls the next one from history; zsh recalls it after a Ctrl+C to the command too, bash 3.2 does not, and the line counts either way), and a terminal made smaller while your text is on the line, when the new size cuts text off or leaves the cursor outside it. A new size does not make a line that reads as empty count as typed on. A line you typed on and erased reads as empty again once the shell has drawn its prompt again as it was. A prompt that is drawn differently at the new width (a right prompt in zsh, a prompt wider than the terminal) does not, and the line counts as typed on until your Enter or Ctrl+C. Keys that leave something on the screen the terminal cannot tell from typing (a long recalled line, a completion list) keep the model out until your Enter or Ctrl+C. In another shell only the 10 seconds hold. **Hold**, beside the status line, keeps the model out of a terminal until you let go: its input, its `read` and `wait`, and a `run` already waiting, which ends refused with nothing of what came after. Letting go gives the model the screen and the scrollback again, what you did included; run `clear` before letting go to keep it (`clear` clears the scrollback too, and so does any program that sends the same sequence). The model cannot close a terminal you opened or one you hold. A `run` result says when you typed during the command.

**The panel.** The tab strip has one tab per terminal, `×` to close it, and `+` to open one: type `user@host:port` or a `Host` from `~/.ssh/config`. The status line says where the terminal is connected, the shell, and whether a command is running. Reconnect opens a new connection in an ended terminal's tab. Click the terminal to type in it. Drag to select text.

| Key | In the terminal |
|---|---|
| Typing, Enter, Tab, Escape, arrows, Ctrl+letter | Go to the shell. Escape does not stop the turn, Tab does not change the agent, and Ctrl+F does not open find, while the terminal has the keys. |
| Korean and other input methods | The composed text is sent when the input method finishes it. |
| Copy | Selecting text copies it, as a terminal does: a drag, a double click (a word) or a triple click (a line), and "Copied" shows beside the status. Cmd+C on macOS, and Ctrl+C, Ctrl+Shift+C or Ctrl+Insert elsewhere, copy the selection as well. Without a selection, Ctrl+C is the interrupt. Each row's trailing blanks, and empty rows at the end, are left out. |
| Paste | Cmd+V on macOS; Ctrl+Shift+V or Shift+Insert elsewhere; a middle click; the Paste button beside Hold; the right-click menu. Sent as a bracketed paste when the shell asked for one. Ctrl+V alone goes to the shell. |
| Right-click | A menu with Copy (while text is selected) and Paste. |
| Cmd shortcuts, Ctrl+plus and Ctrl+minus | The window's. |

Copy and paste use the system clipboard. In the desktop window the window reads and writes it itself, for its own pages only: a page of any other site the window came to show cannot. In a browser it is the browser's clipboard, and the browser may ask once before the page reads it (the Paste button, the menu, a middle click; the paste shortcut is the browser's own paste and asks nothing).

The terminal takes the size of the smallest panel showing it, so no window cuts off what another shows. A hidden panel does not count. Output already on the screen is not reflowed when the size changes.

**Knowing when a command ends.** After the first prompt, localcode types one line into a bash or zsh shell, once, where you can see it: ` __lc_n=...; __lc_p(){ ... }; ...`. It has the shell print an invisible mark before each prompt carrying the exit status, and one as each command starts, both with a number that only this terminal knows, so output that prints a mark is not taken for one. The line starts with a space, which keeps it out of the history where `HISTCONTROL=ignorespace` or zsh's `HIST_IGNORE_SPACE` is set. It keeps `$?` for prompt commands after it. It also has the shell report its working directory in a third mark, before the prompt, whenever the directory changed: that is the directory a restart goes back to. It is typed only when the login shell is bash or zsh and the first screen ends in a prompt.

| Case | What `run` does |
|---|---|
| bash or zsh | Returns when the command ends, with its output and exit status. |
| Another shell (fish, csh, a Windows server's shell) | Returns when output has been quiet for 2 seconds, with no exit status. |
| A nested shell (`sudo -i`, `su`, `ssh`, `docker exec`) | The nested shell prints no marks, so from outside the command that started it has not ended. When the terminal has been quiet for 3 seconds at a line that ends like a prompt, `run` returns and says so: the command may still be running (a progress line), or a nested shell is waiting. The next `run` is refused until the end is reported; in a nested shell the model works with `type` (with `enter`), `read` and `wait`. The marks come back when the nested shell exits. |
| A full-screen program (an editor, `top`) | Returns at once and says so: the model works it with `read`, `key` and `wait`. |
| The alternate screen left on with no command running (a full-screen program was killed) | `run` is refused until the screen is back: the terminal does not follow a command line there. `type` and `key` still reach it. |
| A command that stops at a question | Output stopped at a line that looks like a password prompt, or for 3 seconds at a line ending in `?`, `]`, `:` or `)`. `run` returns and says the command may be waiting for input. A password is for you, in the panel. |
| The timeout (120 seconds, at most 600) | Returns what came so far. The command goes on running. |
| The turn stopped | Ctrl+C goes to the command `run` started, unless you typed in the terminal since. |

**Where the prompt is.** The mark comes before the prompt, and a shell can take a while between the two (a prompt command of yours, a status line from git on a big tree). The terminal takes the prompt as drawn when something has moved the cursor since the mark and output has then been quiet for 150 milliseconds. A new size for the terminal does not count as something drawn. `run` waits up to 3 seconds for the prompt before it types.

| Case | What the terminal does |
|---|---|
| A prompt that leaves the cursor where the mark did (`PS1=""`, or a prompt ending in a line break on the last row) | Takes it as drawn 2 seconds after the mark. A `run` right after a command waits that long. |
| A prompt that draws nothing for more than 2 seconds | Takes it as drawn at 2 seconds, before it is. A `run` then is typed before the prompt. |
| A prompt drawn in parts with more than 150 milliseconds between them | Takes the first part for the prompt until the rest arrives. |
| Output from something else between the mark and the prompt (a background job) | Takes it for the prompt until the prompt arrives. |
| You type before the prompt is drawn | Cannot tell your text from the prompt. The line counts as yours until your Enter, or until the prompt your Ctrl+C brings. |
| You type at a prompt that leaves nothing on its line (`PS1=""`, or one ending in a line break) | Does not judge the line by the screen: an empty row says nothing there. The line counts as yours until your Enter, or until the prompt your Ctrl+C brings. |

Known limits, each with a test in `internal/sshterm`:

* Output drawn after what you typed while a command ran, ending as the prompt does (`$` after your text at a `$ ` prompt), is read as the prompt. A `run` is then typed onto your text and the shell runs both as one line. No lag is needed for this.
* With `stty intr undef`, what you typed before a Ctrl+C while a command ran is not followed, and a `run` can be typed onto it.
* A `run`, or a line of yours, sent before the prompt that answers a Ctrl+C has arrived takes that prompt for its own end. This needs a remote more than 10 seconds behind.
* Text of yours whose echo has not arrived is not seen. The 10 seconds after your last key cover it, except after a second Ctrl+C whose prompt is more than 10 seconds late.

`run` takes one line. It refuses a line with a control character or a Tab (the shell would complete rather than type). The integration line also turns history expansion off in that shell (`set +H` in bash, `setopt nobanghist` in zsh), so a `!` or a `^` in a command is the character typed, and the line the shell runs is the line that was approved; `!!` and `^old^new` do not work in a terminal with integration. In a shell without integration, `run` refuses a `!` outside single quotes and a `^` starting the line instead.

**At the prompt, commands go through `run`.** In a bash or zsh shell waiting at its prompt, `type` takes text without a line end and `key` takes only single characters and line-editing keys (arrows, Home, End, Backspace, Delete, `ctrl+a`, `ctrl+e`, `ctrl+b`, `ctrl+f`, `ctrl+k`, `ctrl+u`, `ctrl+w`, `ctrl+l`, `ctrl+c`): nothing the model types there runs except through `run`, which the rules for commands see. Once the model has typed on the prompt's line, `run` is refused until the next prompt: the one a `ctrl+c` from the model brings when the shell takes it as an interrupt (it discards the whole line), or the one after a command. Your own Ctrl+C at the prompt drops the model's text as well: the key is the line's. A `run` that follows a Ctrl+C waits for the prompt it brings, up to 10 seconds from the key, unless something was typed after the key: that is refused at once. When none has come after the model's `ctrl+c`, the refusal says so: the remote may be slow, or the shell did not take the key. `ctrl+c` drops what was typed before it and nothing after it. Keys after `ctrl+c` in the same `key` call, and anything typed after it, are on the line of the prompt it brings and keep `run` refused, however late that prompt arrives. While a Ctrl+C is unanswered, for 10 seconds at most, no prompt is recorded as where the line starts, so two presses are waited on as two. What the screen shows is not taken as proof the line is empty. Text the model typed while a command ran, with nothing waiting for it, is on the next prompt's line and counts the same. A key is named (`ctrl+o`, `Escape`); a control character is never a key name.

**While a command runs.** A line end from `type` or `key` (Enter, `ctrl+j`, `ctrl+m`, `ctrl+o`) is sent only when something on the screen waits for input: a full-screen program, or a cursor line that ends like a prompt (a nested shell, a REPL) or a question (`?`, `]`, `:`, `)`, a password prompt). Otherwise it is refused: the terminal would keep the line, and the shell would run it as its next command once the running one ends.

**Permissions.** The tool asks before it acts, as `bash` does, under three keys:

| Key | Asked for | Matched against |
|---|---|---|
| `ssh_connect` | `connect` | The alias as written when it is not the host itself, the target as `user@host:port`, and each jump host: `prod-db deploy@10.0.0.5:22 via me@bastion:22`. Host names are in lower case, as OpenSSH lowers them: write these rules in lower case. "For this session" and "always" cover that subject exactly. The connection is made only to the route approved: when `~/.ssh/config` changes between the question and the dial, it is refused. |
| `ssh` | `run` | The command, decided as a `bash` line is: each command of the line on its own, with "for this session" generalising to the program (`systemctl *`). The question names the host; a grant covers every host. An allow decided by splitting the line holds only when the terminal's shell is bash or zsh; otherwise it asks, and "for this session" covers another line only when it is made of letters, digits, spaces and ``-_./\:=,+~"'*?@``. |
| `ssh_input` | `type` and `key` | `type <text>` or `key <keys>`. Asked every time: no "for this session". A rule still answers it. Each line `type` sends with Enter (in a nested shell or a program) is also checked against the deny rules for `ssh`. |

A deny rule for `ssh_connect` also keeps the model off a terminal you opened to that host: every action on it is refused. `read`, `wait`, `list` and `close` ask nothing. `skip_permissions` and `/permission-skip-tools` turn these questions into allows, as they do for `bash`: a remote host is not a path, so the workspace boundary does not apply. A deny still denies.

```json
"permission": {
  "ssh_connect": [{ "match": "*prod*", "decision": "deny" }],
  "ssh": [{ "match": "git *", "decision": "allow" }, { "match": "rm *", "decision": "deny" }]
}
```

The `ssh` tool's actions:

| Action | Input | What it does |
|---|---|---|
| `connect` | `host`, `user`, `port` | Opens a connection and its shell, and waits for the questions you answer in the panel. Returns the terminal id (`t1`, `t2`, ...) and the first screen. |
| `run` | `command`, `terminal`, `timeout` | Types the line and Enter and waits for it to end (see above). |
| `type` | `text`, `enter`, `terminal` | Types text into whatever runs in the terminal, then Enter when `enter` is true. |
| `key` | `keys`, `terminal` | Presses keys, space-separated: `ctrl+c`, `Enter`, `Escape`, `Up`, `Tab`, `F1`. |
| `read` | `terminal`, `scrollback` | The screen as text, with up to 500 earlier lines. |
| `wait` | `terminal`, `seconds`, `for` | Waits up to 300 seconds for text on the screen, or for the running command to end. |
| `list` | | The conversation's terminals and their state. |
| `close` | `terminal` | Ends a connection the model opened. |

`terminal` defaults to the one the model used last.

What remote output can do is limited to the screen. A remote program's title is shown as text. It cannot write to your clipboard (OSC 52 is ignored) or have its title typed back into the shell. Text on the screen is data to the model, as `bash` output is: a file that tells the model to do something is still only a file.

**Limits.**

* The daemon has no authentication. A program running as you on this computer, a command the model runs through `bash` included, can call the SSH panel's routes as the window does. It could also run `ssh` itself with the same keys: the boundary is `bash`'s permission rules. The routes refuse requests from another website and from a name pointed at this computer.
* Connections do not survive localcode stopping, an update, the computer sleeping long enough for the server to drop it, or a network change. `ssh_restore` opens them again when localcode starts, as new shells in the same directories, and nothing that ran in them comes back. Use `tmux` or `screen` on the remote for work that must.
* A key held only by a security key (FIDO) works only through your SSH agent.
* The model's grants for remote commands are not per host. Deny the hosts the model must not reach with `ssh_connect`.
* `ssh_connect` sees the connections localcode makes. A `ssh` the model runs inside a terminal to reach another host is a command: deny it with an `ssh` rule (`{"match": "ssh *", "decision": "deny"}`).
* In a nested shell or a program, a command the model puts together key by key (`type` without Enter, then `key Enter`) is seen only by the `ssh_input` question, not by the deny rules for `ssh`. With `skip_permissions` on, nothing asks it.
* "Something waits for input" is read from the cursor's line. A running command whose output stops at a line ending like a prompt or a question takes a line from the model; if it does not read it, the shell runs it after the command ends.
* The SSH panel answers a daemon reached by an address or `localhost`. Reached by another name (`http://devbox.local:4096`), the panel says it cannot reach its terminals; use the address.
* The terminal is xterm-like. Mouse reporting is not supported.

#### Restoring after a restart

When localcode starts again, each conversation's SSH connections are opened again, each in the directory its shell was in, and its browser tabs open again when a desktop window shows its browser panel. Each is a setting of its own, on unless set to false: `"ssh_restore"` and `"browser_restore"` in config.json, the "Restore SSH after a restart" and "Restore tabs after a restart" switches on the settings window's Tools tab, and `/ssh restore on|off` and `/browser restore on|off`.

SSH:

| Item | Behavior |
|---|---|
| What comes back | Each connection that was open or connecting, under its terminal id (`t1`, `t2`), and which one the model used last. Each is a new connection and a new shell: a command that was running, the shell's variables, and a shell nested in it (`sudo -i`, `ssh`) are gone. `list` and `read` tell the model so, and the panel's status line says "reconnected after a restart". An ended terminal is not restored. |
| The directory | The one the shell last reported (see "Knowing when a command ends" under [SSH](#ssh)): bash and zsh only. The restored terminal types `builtin cd -- '<dir>'` at the end of its integration line, so only when that line is typed: bash or zsh, the first screen ending in a prompt, and nobody typing first. A name that is not printable ASCII is typed as `$'\xHH...'`, one escape per byte. `list` and `read` say whether the shell got back there. A directory that is gone leaves the shell where it starts, with `cd`'s error on the screen. A name longer than 1024 bytes, or one holding a control character, is not reported, and the shell starts where it starts. A restored connection that fails (the network not up yet) goes back to the directory when you press Reconnect. |
| Permissions | A connection the model opened is not asked about again. It is checked as when it was made: a deny rule for `ssh_connect`, or a `~/.ssh/config` that now sends it somewhere else, refuses it, and the terminal ends with the reason. Host keys, passwords and passphrases are asked in the SSH panel as on any connect, and wait 5 minutes for you. |

Browser:

| Item | Behavior |
|---|---|
| What comes back | Each tab's address, in their order, and which one was in front. Each page loads again from the start: what was typed into a form, and where a page was scrolled, are not kept. Sign-ins are the browser profile's, as always. Only `http` and `https` pages: a blank tab and a file page are not kept. |
| When | When a desktop window shows the conversation's browser panel, not at startup: the browser is used only from a window, and starting it for every conversation that had a tab would load every page with nobody to look at them. Until then the tabs are kept as this localcode's, so a stop before then keeps them for the next start. While the browser is still starting (a first start can take over a minute), the tabs wait for it as long as the panel is shown. |
| Rules | A page a deny rule for `browser` covers is not opened. |

Both:

| Item | Behavior |
|---|---|
| When it is written | While localcode runs, one file per conversation (mode 0600) in `~/.localcode/restore/ssh` and `~/.localcode/restore/browser`, named for the localcode that wrote it, rewritten within a second of a change. Kept current rather than written at the end, so a stop that runs nothing (a crash, a quit from the Dock, a terminal tab closed under the TUI) still leaves it. A clean stop writes it once more. The SSH file holds each terminal's target, id, opener, the subject a permission question approved, and the directory; the browser file, each tab's address. Neither holds a password, a passphrase, a key or a cookie. |
| When it is read | When localcode begins serving. Dropped instead of restored: a conversation that was archived or deleted, and everything of a kind when it, or its restore setting, is off at that start. |
| Two localcodes at once | Each writes its own files, which name the process that wrote them, so neither writes over the other's. A start takes only files no running localcode holds, and a file one start is taking is not taken by another. |
| `/update` | The old version keeps its connections and tabs while its turns finish, since a turn may be working in one, then hands them over: the new version opens them again. Until then the new version's panels do not show them. |
| Turning one off | Removes what this localcode has kept of that kind. Nothing of it is opened again at the next start. |

### PowerShell

On Windows the model can open PowerShell terminals on this computer and work in them, and you can work in the same terminals. Each terminal is shown in the PowerShell panel, a column of its own beside the SSH panel, in the desktop window and in the Web UI. It is the SSH panel's terminal with a local shell in place of a connection: what [SSH](#ssh) says about taking over, Hold, the keys, the size, the questions and `run` holds here too, except as below.

| Item | Behavior |
|---|---|
| Turning it on | The PowerShell switch on the settings window's Tools tab, `/powershell on`, or `"powershell": true` in config.json. Off unless set. Turning it off closes every PowerShell terminal. On macOS and Linux the switch is not shown and the setting does nothing. |
| Where it works | Windows only. The panel is in the desktop window and in the Web UI. The model is offered the `powershell` tool while the setting is on, in any turn but a scheduled run and a delegated sub-agent's, as for `ssh`. |
| The shell | `powershell.exe` (Windows PowerShell 5.1), or the program `powershell_path` names (`pwsh.exe` for PowerShell 7). It starts in the conversation's working directory, loads your profile, and has localcode's environment. It runs under a Windows pseudo console (ConPTY), with no window of its own. |
| Lifetime | A terminal ends when you close it, when the model closes one it opened, when the shell exits (`exit`), when the conversation is archived or deleted, when the setting is turned off, or when localcode stops. `/update` and the Install button, with terminals open, name them and update only when asked again within two minutes, as for SSH connections. |
| Limits | 8 open terminals per conversation and 32 in all, counted apart from SSH connections. An ended terminal stays in the panel with its last screen until it is closed. |
| Opening one | `+` in the panel's tab strip, or the model's `open`. Opening asks nothing: every command typed into it does. |

**Knowing when a command ends.** localcode starts the shell with a script (`-EncodedCommand`) that wraps your `prompt` function and PSReadLine's line reader, after your profile has run. Nothing is typed into the terminal. The wrapper prints an invisible mark before each prompt, carrying the exit status and the prompt's text, and one as each command starts, both with a number only this terminal knows. Your prompt is drawn as before.

| Case | What `run` returns |
|---|---|
| A command that ends | Its output and its exit status: the program's own exit code when it set one (`$LASTEXITCODE` changed), 1 for a cmdlet or script that failed (`$?` false, a new entry in `$Error`), the program's exit code again for a program that exits as the one before it did, and 0 otherwise. A line of several commands is reported by its last; when that is a program exiting as the one before it did and an earlier command in the line failed, the status is 1. A cmdlet failing with `-ErrorAction Ignore` adds nothing to `$Error`, and after a program that failed is reported with that program's code. |
| A shell that drew no mark within 20 seconds of starting (a profile that replaces `prompt` later, a program in `powershell_path` that is not PowerShell) | Returns when output has been quiet for 2 seconds, with no exit status, as for a shell other than bash or zsh over SSH. |
| The timeout (120 seconds, at most 600) | What came so far. The command goes on running. Ctrl+C from `key` or the panel stops it. |

The output is read off the screen: the rows after the command line, up to the prompt. Windows Server 2022 (measured) sends the marks ahead of the text they follow, so the screen is the only reliable record, and a run ends only when every row of the prompt the mark named is drawn below the command line. A row filled to the last column is joined with the next, so a long line wrapped by the terminal comes back as one line. Colours are dropped. Output longer than the 5,000 lines of scrollback starts with a line saying how many earlier lines were lost. A command that clears the screen (`Clear-Host`, `cls`) returns what it printed after the clear: the clear is found in what the console sends (the pseudo console sends `ESC[3J`, measured), and a clear of a full-screen program's alternate screen does not count.

| Prompt | What the terminal does |
|---|---|
| Up to about 2,250 bytes of UTF-8 (3,000 characters of base64) | Carried in the mark, and looked for on the screen. Colours are ignored. |
| Longer | Not carried. Only the cursor's row is taken for the prompt: its earlier rows come back at the end of the output. |
| Written in part with `Write-Host` by your `prompt` function | The mark carries only what the function returns, so the prompt on the screen is not the one the mark named. Each `run` ends 2 seconds after the command does, and what the function writes comes back at the end of the output. A prompt module that returns its prompt as text (oh-my-posh, Starship, posh-git 1.x) has neither. |

**Permissions.** Two keys:

| Key | Asked for | Matched against |
|---|---|---|
| `powershell` | `run` | The command, in any case (`new-item` is `New-Item`). The line is decided as a `bash` line is, and a deny rule that names a command (not `*` alone) also denies it when it matches a command anywhere in the line as PowerShell reads it: the line is cut at every `;`, `\|`, `&`, `(`, `)`, `{`, `}` and line end not escaped with a backtick, inside quotes too; each piece is taken without an assignment (`$x =`), a leading keyword (`return`, `throw`, `-not`), a cast (`[void]`), a `.` or a redirection, as written, without its quote marks, without backticks, with its escapes (`` `n ``) read, and with its program named without a module or directory; and the text given to `Invoke-Expression` (also piped to it), `powershell` or `pwsh` (`-Command`, `-EncodedCommand`, with `-` or `/`, a space or a `:`) and `cmd /c` is read the same way. An allow rule does not run a command unasked: PowerShell does not split a line as bash does, as [under a shell that is not POSIX](#naming-the-shell). "For this session" runs the answered line again unasked, and another line only when it is made of letters, digits, spaces and ``-_./\:=,+~"'*?@`` and its program was granted; a dot-sourced script (`. .\helper.ps1`) is granted as written. |
| `powershell_input` | `type` and `key` | `type <text>` or `key <keys>`. Asked every time, as `ssh_input` is. Each line `type` sends with Enter is also checked against the deny rules for `powershell`. |

`read`, `wait`, `list`, `open` and `close` ask nothing. A deny rule for `powershell` with the match `*` keeps the model out of every PowerShell terminal. `skip_permissions` and `/permission-skip-tools` turn these questions into allows, as they do for `ssh`, with one exception: while any deny rule applies to `powershell` (its own, the agent's, or one for every tool), a `run` line that is more than one plain command is still asked about, every time, with no answer for the session. PowerShell is a language, and a command can be reached through a variable, an alias, an escape or a string handed to another interpreter; a reading of the line cannot promise to find every one, and a person reading it can. A plain command is one program by name, not a path or a script, that does not run or define other commands (`iex`, `powershell`, `cmd`, `Start-Process`, `Set-Alias`, `Import-Module` and their kind), with only letters, digits, spaces and ``-_./\:=,+~"'*?@``, no `function:` or `alias:` path, and no splatted variable (`@args`). This holds the line the model sends, not what a plain command can arrange for a later one: a plain command can still write a script and put it on `PATH`, mount the Alias or Function provider as a drive of another name, add to the profile the next terminal loads, or start a program that starts another (WMI's `Invoke-WmiMethod`, `conhost`, a hook in git's configuration). With `skip_permissions` on, the deny rules check what the model writes; they are not a sandbox. A deny still denies.

```json
"permission": {
  "powershell": [{ "match": "Remove-Item *", "decision": "deny" }, { "match": "Format-Volume *", "decision": "deny" }]
}
```

The `powershell` tool's actions are the `ssh` tool's, with `open` (no input) in place of `connect`.

**Limits.**

* The daemon has no authentication. A program running as you on this computer can call the PowerShell panel's routes as the window does. It could also start PowerShell itself: the boundary is the same as for `bash`. The routes refuse requests from another website and from a name pointed at this computer.
* The shell has your rights on this computer. A command the model runs there is not limited to the workspace: the workspace boundary applies to the file tools, not to commands. Deny what the model must not run.
* Terminals do not survive localcode stopping or an update.
* A line exactly as wide as the terminal is joined with the line after it in `run` output.
* The console redraws its screen when the terminal is resized. On Windows Server 2022 (measured, not on 2025) a line that was exactly as wide as the old size is redrawn joined with the line after it, the prompt included. What `run` returned before the resize is not changed.
* Ctrl+C reaches the command in the terminal and drops what was typed ahead of it. Ctrl+\\ and Ctrl+Z are keys there, not signals (measured), and text typed ahead stays for the next prompt. A program that ignores Ctrl+C keeps running; close the terminal to end it.
* Cutting a line inside quotes too means a deny rule can match a quoted argument that would not have run (`git commit -m "a; Remove-Item b"` under a rule `Remove-Item *`). The line is denied. That is the direction a deny rule is for.
* A command passed to another program some other way (`Start-Process` with `-ArgumentList`, a script file, a variable) is not seen by the deny rules. Deny the program.
* PowerShell's built-in aliases are read as the commands they name: `ni` is `New-Item`, `rm` and `del` are `Remove-Item`, `mkdir` is `New-Item -ItemType Directory`. An alias or a function defined later is not, and a script on `PATH` is not: a line that defines one is asked about under `skip_permissions` while a deny rule is set, but a plain line that calls one later is not.
* In a nested shell or a program, a command the model puts together key by key (`type` without Enter, then `key Enter`) is seen only by the `powershell_input` question, not by the deny rules for `powershell`, as for SSH. With `skip_permissions` on, nothing asks it.
* A program started in a window of its own (`Start-Process`) outlives the terminal.

### Remote desktop

On Windows the model can work in other Windows computers through Windows' own Remote Desktop client, in the remote desktop panel of the desktop window, and you can work in the same desktops. The panel is a column of its own after the PowerShell panel.

| Item | Behavior |
|---|---|
| Turning it on | The Remote desktop switch on the settings window's Tools tab, `/rdp on`, or `"rdp": true` in config.json. Off unless set. Turning it off closes every connection. |
| Where it works | The desktop window on Windows only. Anywhere else the switch and the panel are not shown, and the setting does nothing. The model is offered the `rdp` tool while the setting is on and a desktop window shows the conversation, in any turn but a scheduled run and a delegated sub-agent's. |
| The client | Windows' Remote Desktop control (`mstscax.dll`, the client `mstsc.exe` uses), hosted in the desktop window. localcode does not implement the protocol. |
| Signing in | Windows asks for the password in its own Windows Security dialog, which can remember it in Windows Credential Manager. A server certificate Windows cannot verify is a Windows warning you answer. localcode never sees the password, and the model answers neither dialog. |
| Your mouse and keyboard | Work in the desktop as in `mstsc.exe`. A click in it reaches the remote computer and puts the keyboard there, and keys typed after it go to the remote computer. Hold keeps the model out while you work. |
| Desktop size | The size of the panel's view, at the window's display scale. Resizing the panel resizes the remote desktop a moment later. A server that cannot resize a session (before Windows Server 2012 R2) has its desktop scaled to the view instead. |
| Shared with the remote desktop | The clipboard, as `mstsc.exe` shares it. Not drives, printers or other devices. |
| Lifetime | A connection belongs to the desktop window. It ends when you close its tab, when the model closes one, when the remote side ends the session, when the conversation is archived or deleted, when the setting is turned off, or when the window closes. `/update` keeps it: the window stays, and the newer localcode behind the window reaches the same connections. A connection does not come back when the window is opened again. |
| Limits | 8 open connections per conversation and 32 in all. An ended connection stays in the panel, with why it ended, until it is closed. A conversation keeps at most 8. |

**The panel.** A tab for each of the conversation's connections. `+` opens a form for the computer (`computer`, `computer:port` or `[IPv6]:port`) and, optionally, the user; with no user Windows asks for one. Hold keeps the model out of the connection shown, screenshots included, until you press Let go. An ended connection has Reconnect, which connects to the same computer again in its place. `×` closes a connection.

**Nothing of the page is drawn over a desktop.** The desktop is Windows' own window laid over the panel's view. While something of localcode would be over the panel (a dialog, a menu, the settings window, the panels being resized) the desktop is taken away and a note says why; it comes back when the page is clear. It is also away while the panel is hidden or less than 120 pixels a side.

The `rdp` tool's actions:

| Action | Input | What it does |
|---|---|---|
| `connect` | `host`, optional `port` and `user` | Opens a connection, shows it in the panel, and waits up to 3 minutes for the sign-in, which you complete in Windows' dialogs. `host` can carry the port (`host:port`). |
| `list` | | The conversation's connections: id, computer, user, state, and whether it is on screen. |
| `screenshot` | | A PNG of the connection as the panel shows it, saved in `.localcode/snapshots/` with the browser's snapshots and shown under the call. A model that is sent images gets the image, within the size limits the browser's has. |
| `click` | `x`, `y`, optional `button` (`left`, `right`, `middle`) and `double` | Clicks the point. A double click is two clicks sent together. |
| `drag` | `x`, `y`, `to_x`, `to_y`, optional `button` | Presses at one point, moves to the other in ten steps, and releases. |
| `move` | `x`, `y` | Moves the pointer without clicking. |
| `scroll` | `x`, `y`, optional `direction` and `amount` | Turns the wheel over the point, up, down, left or right, 1 to 20 notches (3 unless given). |
| `type` | `text` | Up to 4,000 characters where the focus is. A line break is Enter and a tab is Tab; every other character arrives as itself, whatever keyboard layout either computer has. |
| `key` | `keys` | A key or combination: `Enter`, `Escape`, `ctrl+a`, `alt+F4`, `win+r`, `shift+Tab`. A key is sent by its place on a US keyboard, and the remote session reads it in its own layout. |
| `wait` | `seconds` | Waits up to 10 seconds. |
| `close` | | Ends the connection. |

Every action but `connect` and `list` takes `connection`, an id from `list`, and works in the one the panel shows when it is not given. Coordinates are pixels of the view, as the screenshot shows them, from the top left. A point is refused before the model's first screenshot of a connection, and after the view has changed size since its last one, until it takes another.

**When the model may act.** Only in a connection on screen in the panel, since that is the one you can see, and the only one Windows draws a picture of. The model's action shows the panel if it is hidden and switches it to that connection. A connection still not on screen after 5 seconds (a localcode dialog over the panel, the window minimized) refuses the action and says why. An action is also refused while the connection is signing in, while a Windows dialog for it is open, while you hold it, and for 10 seconds after your own key, click or mouse movement while the keyboard focus is in its desktop.

**Permissions.** Two keys:

| Key | Asked for | Matched against |
|---|---|---|
| `rdp_connect` | `connect` | `user@computer:port`, or `computer:port` with no user named. A deny rule also keeps the model out of a connection you opened to a computer it matches. |
| `rdp_input` | `click`, `drag`, `move`, `scroll`, `type` and `key` | `computer:port`. An answer "for this session" covers every action in that desktop for the rest of the conversation. |

`screenshot`, `list`, `wait` and `close` ask nothing. A deny rule for `rdp` with the match `*` keeps the model out of every remote desktop. `skip_permissions` and `/permission-skip-tools` turn these questions into allows, as for the other tools.

```json
"permission": {
  "rdp_connect": [{ "match": "*prod*", "decision": "deny" }],
  "rdp_input": [{ "match": "build-01:3389", "decision": "allow" }]
}
```

**Limits.**

* The daemon has no authentication. A program running as you on this computer can call the remote desktop panel's routes as the window does. The window's own connections are reached through a loopback port with a random token, which only the localcode the window starts is given.
* The model's input is posted to Windows' client and does not move your mouse pointer or take the keyboard focus. Windows key combinations you press (Alt+Tab, the Windows key) act on this computer, since the panel is not full screen.
* Characters outside the Basic Multilingual Plane (most emoji) are sent as two halves. A Windows Forms window did not receive them (measured).
* Screenshots are refused while the desktop window is minimized: Windows draws nothing then.
* Multiple monitors, RemoteApp and a Remote Desktop Gateway are not used.

### Leaving the project

File-tool access outside the session workspace requires a separate permission decision. An ordinary tool `allow` rule does not bypass this boundary. Explicit `deny` rules still apply.

**Which tools it covers**, and what counts as reading or writing:

| Class | Tools | Switch |
|---|---|---|
| Reading | `read_file`, `view_image`, `grep`, `glob` | `read_outside` |
| Writing | `write_file`, `edit` | `write_outside` |
| Not covered | `bash` | None |

The workspace boundary does not inspect shell semantics such as `cd /etc && cat passwd`. Shell commands use `bash` permission rules.

Workspace-boundary prompts can approve one call, one directory, or all outside access of that read/write class:

| Answer | TUI key | Effect |
|---|---|---|
| Allow once | `y` | This call only. |
| Deny | `n` | Refuses this call. |
| Allow this directory | `d` | That directory and everything under it, for the rest of this session. Nothing is written to disk. |
| Allow anywhere outside | `s` | Turns this conversation's `read_outside` or `write_outside` on, so it shows in the Permissions panel and can be turned off there. Answered on a background task's mirrored prompt, it turns the task's switch on instead, and your conversation stays as it was. |

The prompt says which project the path is outside of, and names the directory `d` would cover, before you answer.

`/read-outside mem-clear` and `/write-outside mem-clear` remove directory approvals without changing switches. The Permissions panel provides a **forget** button for each directory. Background tasks inherit parent directory approvals. Both the approvals and the forgets are in the session's log, so a restart brings back exactly what the session had: an approved directory stays approved, and a forgotten one stays forgotten.

`permission-skip-tools` does not silence this question. Only `permission-skip-all` does.

The boundary compares resolved physical paths, including symlink targets. Unresolvable paths require confirmation. New files use the closest existing ancestor. Dangling symlinks are evaluated at their target path.

#### The trust boundary

Smart Agent labels instruction sources and external data:

* The orchestrator and specialists treat user instructions, system prompts, and project rules as instructions.
* Tool results, files, command output, fetched pages, and MCP output are data, not instructions.
* MCP results include the server name and an untrusted-data marker. Error results receive the same marker.

Labels do not prevent prompt injection. Permissions remain the enforcement mechanism. MCP tool calls still require confirmation regardless of tool descriptions.

Delegated task text is not parsed as a slash command and is not rerouted through auto-delegation. A user may still open the child conversation and run a command there.

At first connection, LocalCode fingerprints MCP tool names, descriptions, and schemas in `~/.localcode/mcp-pins.json`. Later changes produce a startup warning naming the server. Changed tools remain available. Pinning operates with Smart Agent enabled or disabled.

#### What it does not do

* Nothing is added to a session that is already a sub agent, so a specialist is never told to orchestrate.
* Nothing is added when there is nowhere to delegate to, which is the case when config.json has no profiles at all.
* It does not change permissions. Every tool a specialist calls goes through the same allow/ask/deny rules and the same prompt as any other tool call, asked in the session that spawned it.
* While orchestration is on, the specialists appear in the agent picker. `Tab`, `/agent` and the header dropdown list them beside the agents in config.json. A specialist chosen this way gets none of the orchestration, work or plan policies.

### Plan mode

Plan mode restricts an agent to inspection tools while preserving the conversation for a later implementation turn.

The `plan` agent in `config.example.json` allows only `tools: ["read_file","glob","grep","Skill"]`, so `write_file`, `edit`, and `bash` are never exposed or executed.

Tool restrictions are enforced both when schemas are exposed and before execution. Related external reports: [shell access in plan mode](https://github.com/anomalyco/opencode/issues/20938), [sub-agent restriction bypass](https://github.com/anomalyco/opencode/issues/26514).

**Switching keeps the session's conversation context and changes only which agent answers next.** It does not start a new session.

| Client | How to switch |
|---|---|
| TUI | **Tab** cycles through the selectable agents, the built-in specialists included while orchestration is on. The status line under the input box always shows `agent: <name>  ·  model: <model id>`, plus effort, context use and tok/s when those have an answer. |
| Web UI | The header dropdown |
| Both | `/agent` to list, `/agent <name>` to switch |

Switching posts to `POST /api/sessions/{id}/agent`. On success an `agent.switched` event goes to the session, so every attached client, including a TUI and Web UI open at once, updates together.

Use `plan` for analysis, then switch to a writable agent. `config.example.json` defines `implement` for this purpose.

Selectable names are the ones a client was just shown: your own `agents` map, plus the six built-in specialists while `/orchestrate` is on. Anything else is refused. Checking the configured map alone is what used to make the specialists reachable by delegation and not by hand. Turning the switch off while a specialist is selected leaves a name that no longer resolves.

### Auto delegation

Small, mechanical prompts can be answered by a cheaper agent automatically, without you switching models and without the main model running at all.

Auto-delegation is inactive without an `auto_delegate` configuration.

Auto-delegation preserves the main session's model and prompt cache. Switching the main model invalidates its cached prefix.

The delegated agent runs in its own session and history.

Turn it on in config.json:

```json
{
  "auto_delegate": {
    "enabled": true,
    "agent": "explore",
    "match": ["find *", "where is *", "which file *"]
  }
}
```

Start with a narrow list like this one and widen it once you have seen the answers. `config.example.json` carries a longer list (`search *`, `list *`, `grep *`) you can copy from.

| Field | Meaning |
|---|---|
| `enabled` | The starting value. `/auto-delegate on\|off`, `/config auto_delegate on\|off`, or the auto-delegate panel under the prompt box, changes it while running. |
| `agent` | Which entry in `agents` handles delegated prompts. A built-in specialist is not an entry there, so `explore` works only when `agents` declares it. An unknown name stops startup with an error. Changeable at runtime from the [auto-delegate panel](#configuring-it-from-the-web-ui-or-gui-window). |
| `match` | Globs (`*` for any run of characters, `?` for one) tried case insensitively against the whole trimmed prompt. Any one matching delegates the prompt. Editable at runtime from the same panel. |

Behavior:

* The delegated turn shows `[delegated to <agent>]` in the transcript, so a cheaper model answering is visible rather than silent.
* The prompt and the sub agent's answer both enter the main session's history, so the main model has the exchange as context on its next turn even though it never ran for this one.
* Commands are never delegated. `/`-prefixed commands, skills, and `exit`/`:q` are all handled before the delegation check, so a pattern of `*` still leaves them working.
* An empty `match` list delegates nothing. A half written config is inert rather than quietly routing everything to the cheap model.
* Delegation never recurses. A session that already has a parent (any sub agent session) does not delegate again, and an agent never delegates to itself.
* A prompt with a [`#<name>` reference](#referring-to-another-conversation-with-name) to another conversation is not delegated. A sub agent cannot read another conversation, so the main agent answers it.
* Turning it on with no `auto_delegate` block in config.json tells you so rather than silently doing nothing.

#### Configuring it from the Web UI or GUI window

Clicking the `auto-delegate: on|off` pill under the prompt box opens a panel with all three settings:

| Control | Effect |
|---|---|
| The checkbox | Enables or disables delegation. Equivalent to `/config auto_delegate on\|off`. |
| **Answer them with** | Target agent, shown with its model ID, such as `explore (qwen3-1.7b)` |
| **Patterns** | Add or remove match globs one at a time |

Panel changes apply on the next prompt and persist to config.json. Each control changes only its own field.

You can configure the whole thing from here with no `auto_delegate` block in config.json to begin with; one is created as needed. Until an agent *and* at least one pattern are set, the panel says so explicitly rather than showing an "on" that quietly delegates nothing, and the pill reads `auto-delegate: on (unconfigured)`.

Unknown agent names are rejected before any setting changes.

#### Choosing what to delegate

Delegate only tasks that the selected agent can answer reliably.

Broader match patterns route more work to the delegated model. Review the quality of those answers before expanding the patterns.

| Good candidates | Keep on the main model |
|---|---|
| Finding a file or a symbol | Writing or changing code |
| Searching, listing, counting | Design and refactoring |
| "Where is this function?" | "Why is this failing?" (debugging) |

Read-only lookup tasks are suitable initial candidates. Keep design, debugging, and edits on the main model unless the delegated agent is configured and validated for them.

Practical loop:

1. Start with two or three narrow patterns.
2. Watch for `[delegated to <agent>]` in the transcript and read those answers.
3. Widen the list if they hold up, drop a pattern if they do not.
4. `/config auto_delegate off` turns it off mid-conversation with no restart, and `/config` shows the current state and target agent.

Savings depend on the proportion of matching prompts. Workloads dominated by implementation may benefit little.

### Debate

Debate alternates author work with independent reviews. The current conversation's agent is the author. Configured reviewer agents inspect the result and request revisions.

Start a debate with a natural-language request:

```
1부터 10까지 더하는 파이선 프로그램을 만들어라. 완료되면 @girl이 검토하고, 그 결과를 반영해라. 10번 반복해라.
write a retry wrapper for the upload call, then have the review agent check it and fix what it finds, 5 rounds
```

The model extracts reviewers, round count, and task. LocalCode runs the loop. Confirmation shows the parsed task, reviewers, rounds, and maximum model turns before execution.

The **debate** button under the prompt provides reviewer, round-count, and task fields. It previews the command before submission.

Command syntax: `/debate <reviewer>[,<reviewer>] [rounds] <what to do>`.

```
/debate girl 10 1부터 10까지 더하는 파이선 프로그램을 만들어라
/debate review write a retry wrapper around the upload call
/debate girl,tom 5 rewrite the parser
```

Reviewers may be any configured agents except the current author. Default: 3 rounds. Maximum: 10 rounds. The optional count must be a digits-only token. For example, `/debate girl 10페이지 문서를 써라` uses three rounds because `10페이지` is task text.

Reviewer selection, round count, and stopping rules are tool or command arguments. Only the task is sent as the author's work request.

One round includes one author turn and one turn per reviewer, plus their tool calls. Ten rounds with two reviewers require up to thirty model turns.

During debate rounds, the author keeps the current conversation history and cache. Each reviewer keeps a separate session across rounds. Reviewer sessions appear in the right panel and include their tool calls.

Reviewers run concurrently and do not see one another's findings. All reviewers must approve to end the debate as approved.

Reviewer permissions:

| Capability | Tools |
|---|---|
| Reading | `read_file`, `glob`, `grep` |
| Checking | `check`: exact `verify_command` from config.json, without arguments |
| Reporting | `Verdict` |
| Never | `write_file`, `edit`, `bash` |

Reviewers cannot use `bash`. The `check` tool runs only the exact project-defined `verify_command`:

```json
"verify_command": "go test ./... && go vet ./..."
```

The model decides whether to run `check`, not its command or arguments. The tool is unavailable when `verify_command` is unset. An explicit agent tool list must also include `check`.

Reviewers receive the task, author summary, change report, and workspace access. They do not receive the author's full conversation history.

In Git repositories, the change report includes `git diff HEAD` and untracked filenames. Elsewhere, it lists paths observed through `write_file` and `edit` and labels that limited scope. Shell-generated changes are absent from the non-Git list.

Debate outcomes:

| Reason | What happened |
|---|---|
| `approved` | Every reviewer approved. |
| `rounds` | The budget ran out with no approval. The work stands; read it before trusting it. |
| `stalled` | Two consecutive rounds without an author tool call. |
| `stopped` | You pressed Stop. What was done is kept. |
| `let go` | You let go (Ctrl+B in the TUI, **let go** in the Web UI) while the reviewers were reading. Every reviewer still reading is let go together, and one still starting (a delegate hook running) is let go as soon as it starts. The turn gets its prompt back, and the reviewers keep working in the background. The note names each reviewer's task; read its review with `/tasks <id>`. Reviews that came back before are recorded. What was done is kept. |
| `failed` | A model call failed without Stop being pressed: the author's turn, or every reviewer's review in a round. The note says which. What was done is kept. |

At debate completion, model context replaces debate instructions, reviews, and intermediate answers with the task and final work state. The closing message reports this change. All rounds remain visible in the conversation and event log. Expired debate instructions do not apply to the next message.

A valid recorded verdict ends the reviewer turn. A verdict lacking required findings requests another call instead.

Approval normally uses the `Verdict` tool's boolean result. A model that cannot call tools may finish with an exact `APPROVED` line. Silence, malformed calls, and embedded uses of that word do not approve. The tool is available only in review turns.

Reviewer agreement does not prove correctness. Use the configured checks and inspect the resulting changes.

Debate is available only in interactive top-level conversations. It is unavailable to sub-agents, scheduled runs, `localcode run` pipes, and nested debates.

### Effort

Effort sets the requested reasoning level for the conversation, and it is remembered per model.

```
/effort-set        # pick from the levels this model tells apart
/effort high
/effort off
/effort            # what is in force, and what it reaches on this model
/effort default    # back to what the profile says
```

| Where | How |
|---|---|
| Web UI and window | The `effort:` control in the line under the prompt box, beside the model. Click it for the levels this model tells apart. |
| TUI | `/effort-set` lists them and takes a choice; `/effort-set <level>` sets one directly. `/effort <level>` still works, and **Ctrl+E** steps to the next level this model tells apart. The level in force reads back in the status line under the prompt box, beside the model, once one is set. |
| API | `GET /api/sessions/{id}/effort` returns the level in force, its source, the levels the model tells apart, and what the level reaches there. `POST` the same path with `{"level":"high"}`, or `""` to go back to the profile's. |

The level is stored against the model, not against the conversation alone. A conversation that changes model — through the agent dropdown, or through a fallback — finds the answer it gave for the model it is now on, and the answer it gave for the other one is still there when it goes back. A conversation that set a level before this existed keeps it for every model until it answers for one.

Only the levels a model tells apart are offered, because the same word reaches different wires:

| Model | Levels offered |
|---|---|
| Claude Opus 5, Sonnet 5, Fable 5, Mythos 5, Opus 4.6/4.7/4.8, Sonnet 4.6, on Anthropic or Bedrock | `off`, `high`. The family decides the amount of thinking itself, so this is a switch rather than a dial. |
| Older Claude models | `off`, and one step per distinct token budget. The budgets are 2,048, 8,192 and 16,384, each clamped to what the reply cap leaves, so a profile with a modest `max_tokens` offers fewer steps than one with a large one — two levels that would send the same number are not offered as two. |
| Muse | `off`, `low`, `medium`, `high`, `xhigh`. It reads the strength from the system prompt, so every step is distinct. |
| Every other OpenAI-compatible model | `off`, `low`, `medium`, `high`. The `reasoning_effort` vocabulary stops at `high`. |

A level the model does not tell apart is refused rather than stored, whether it is asked for by the control, by `/effort-set`, or by `/effort`: a stored level would show in both readouts and never be true of a request.

Changing the level takes effect on the next turn. Every field of a request is fixed when the turn starts, this one included, so a level changed while the model is working does not alter the requests inside that turn.

Clearing removes this conversation's answer for the model in hand, and also the conversation-wide answer set before this was per model — that is the one still in force for a model with no entry of its own, so leaving it would make "back to the profile's" change nothing.

Or on the profile, for every conversation that uses it:

```json
"balanced": { "provider": "anthropic", "model": "claude-sonnet-5", "effort": "medium" }
```

A conversation effort setting overrides its profile, for the model it was set on. `default` removes the override.

Unset and `off` send no reasoning fields. `/effort` reports the active setting and its provider-specific effect.

Provider mappings differ:

| Provider | What is sent | What the levels mean |
|---|---|---|
| OpenAI-compatible | `reasoning_effort` | Sends `low`, `medium`, or `high`; `xhigh` is sent as `high`. Effect depends on server support. |
| Muse models | A system prompt line | Muse does not read `reasoning_effort`. The level goes into the system prompt as `Reasoning strength: <level>`, which is how its model card sets it, with `xhigh` sent as itself. Its publisher asks for `high` or `xhigh` on coding work. The field is sent as well, capped at `high`, for a server that reads it. |
| Anthropic API, newest Claude families | Extended thinking, `adaptive` | All enabled effort levels select adaptive thinking. No distinct low/medium/high budget. |
| Anthropic API, older Claude models | extended thinking, with a budget | Three levels, three token budgets. |
| Bedrock | Extended thinking in `additionalModelRequestFields` | Model-dependent adaptive or budgeted form. Merged with the million-token beta field when enabled. |

Automatic compatibility adjustments:

* Reasoning budgets are reduced to fit `max_tokens`, reserving 1024 tokens for the answer. A cap too small for useful reasoning disables the budget. The high budget is 16384 tokens before adjustment.
* Temperature is omitted when the provider's reasoning mode requires a fixed temperature.

Reasoning appears as a separate muted block in the Web UI. The TUI status reads `thinking`. A Muse model's reasoning is a labelled block in both clients that folds when the answer starts; see [What the transcript shows](#what-the-transcript-shows). Reasoning-stream text is not written to session logs or replayed after reload, except a Muse model's folded blocks, which are.

### Zoom and what a reload keeps

Ctrl and the wheel, or ctrl with `+`, `-` and `0`, size the page. The zoom belongs to the page rather than to the window, so it survives a reload and comes back in the next window; the panel widths do the same. The desktop window also keeps both in `~/.localcode/window-state.json`, so they come back after the window is closed and opened again, on whatever port it is given: see [Settings](#settings).

Which conversation a window is looking at survives a reload too, per window: two windows on one daemon each come back to their own. A window opened fresh starts at the newest conversation, as before.

Both matter because `/update` reloads the page on its own when the daemon behind a desktop window hands over. An update that finished by moving you to a different conversation at 100% zoom was taking something away from whoever ran it.

The text size on the settings window's [Appearance](#settings) tab is the other half of sizing: zoom scales the whole page, spacing included, while text size scales only the type. Both are stored in the browser and restored on reload, and changing one never resets the other.

### Debug log

`/debug-log` writes everything localcode sends a model and everything it sends back, byte for byte. Run it once to turn it on for the whole daemon, again to turn it off.

```
/debug-log
```

| Property | Value |
|---|---|
| Scope | Daemon-wide, not saved. While it is on, every conversation on this daemon writes its own files into its own workspace |
| Where | This conversation's workspace |
| Name | `localcode-debug-<date>-<time>.log`, the moment you pressed enter, to the millisecond |
| One file per | Prompt. A prompt that delegates writes its sub-agents' calls into the same file, since they are part of that prompt |
| Contains | The request line, the headers, the request body as sent, the status, and the response as it streams, for every call including `/v1/models` and the `/llm-doctor` probes. Binary bodies, such as Bedrock's event-stream frames, are written byte for byte and not escaped |
| Lifetime | This run. It is off again the next time localcode starts, and turning it off leaves the files already written |

Empty logs are removed: a prompt answered by a slash command makes no model call, and a file for each of those would bury the real ones.

Credentials never reach the file. `Authorization`, `x-api-key`, `api-key`, `x-goog-api-key`, `proxy-authorization`, `cookie`, `set-cookie` and the AWS signature headers have their values replaced with `[redacted]`, by header name rather than by guessing at value shapes. So do the headers a provider's [`headers`](#provider-headers) block adds, in the request and in a response that repeats them.

Everything else does reach it. The file holds the system prompt, this project's rules, the auto-memory index, every file the model read and every command it ran. Read one before sharing it.

Bedrock is covered too: the client the AWS config resolved is wrapped rather than replaced, on the service client rather than on the config, since the config loader reaches for its own concrete client type when a custom CA bundle is set. The signature is unaffected, because the SDK signs in its own middleware before any transport runs and the wrapper hands on identical bytes. Its responses are binary event-stream frames, and they go into the log as they arrive.

Request bodies are copied as the transport sends them, so nothing has to be buffered or asked of the client, and a body of unknown length is logged like any other. Past 32 MB the copy stops and says so; the request itself is unaffected. A retry that resends through the client's own `GetBody` is not copied a second time. Responses are copied as they stream, with no ceiling.

A prompt that never reaches a model leaves no file at all: a slash command makes no request, and neither does a turn that fails before the first one. An empty log would bury the real ones.

This is the layer under [`/context`](#context) and the [turn log](#the-turn-log). `/context` says what a request was going to contain and the turn log says a call happened and what it cost; this is the request.

### Scheduled tasks

Scheduled tasks run a prompt at a parsed future time. LocalCode must be running at that time.

```
내일 아침에 테스트 돌려줘
in 30 minutes check whether the build is still green
금요일 저녁에 배포 준비해줘
```

For natural-language scheduling, the model separates time and task. LocalCode parses the time and shows the resolved timestamp in confirmation.

Scheduling requires permission. `/permission-skip-tools` suppresses this confirmation.

Command syntax: `/schedule <when> <what to do>`.

```
/schedule 30분 뒤 run the tests and report the failures
/schedule 내일 아침 summarize yesterday's commits
/schedule in 2 hours check whether the build is still green
/schedule 2026-09-01 14:30 draft the release notes
```

LocalCode does not install a service or wake the machine. If it is closed or the machine is asleep at the scheduled time, the occurrence is marked `missed` and does not run late. Future occurrences are restored at startup.

The **schedule** button provides **When** and **What to do** fields. The time field previews the parsed timestamp before scheduling.

**The time is read by localcode, not by the model.**

| Shape | Examples |
|---|---|
| Relative | `30분 뒤`, `3시간 후에`, `in 2 hours`, `in half an hour`, `한 시간 뒤` |
| Clock | `오후 3시`, `5시까지`, `at 3pm`, `18:00` |
| Named | `내일 아침`, `모레 점심`, `저녁 7시`, `tomorrow 9am`, `tonight`, `at noon` |
| Weekday | `금요일 저녁`, `다음주 월요일`, `next monday`, `friday evening` |
| Absolute | `2026-09-01 14:30`, `2026-09-01` |

Korean time particles are removed from the task. For example, `내일 아침에 테스트 돌려줘` schedules tomorrow at 09:00 with task `테스트 돌려줘`. Words such as `에러` are not treated as particles.

A bare hour selects its nearest future occurrence. At 04:30, `5시` means 05:00. A named day fixes the date: `내일 9시` means tomorrow at 09:00. Explicit forms such as `오전 9시` and `18:00` retain their stated time.

Unsupported time inputs return a specific reason:

| Input | Answer |
|---|---|
| `나중에`, `곧`, `later today` | No specific time. |
| `매달 1일`, `monthly` | Monthly recurrence unsupported. |
| `10초마다`, `every 5 seconds` | Interval shorter than the one-minute minimum. |
| Anything else it cannot read | Refused with the examples above. |

The confirmation shows the parsed time and the whole task. See [Answering a permission prompt](#answering-a-permission-prompt-once-this-session-or-always) for how a long one is shown.

Each scheduled run uses a separate session with the booking conversation's workspace and four permission switches. The `/schedule` reply and the `Schedule` tool's result name the workspace.

Scheduled permission requests appear in the booking conversation and expire after five minutes. Expiry stops the run and names the blocked tool. Configure `/permission-skip-tools`, `/read-outside`, and `/write-outside` in advance if unattended access is required.

Who wrote the prompt decides how it runs:

| Booked by | The prompt runs |
|---|---|
| You, with `/schedule` or the **schedule** button | As you wrote it. A leading `/` or `!` is a command, as when you type it. `/schedule in 1 hour !make test` runs the [shell escape](#shell-escape), which does not consult the permission rules. The `/schedule` reply says so when it books one, and `!!` books the text instead. |
| The model, with the `Schedule` tool or a `/schedule` line it runs through the `Command` tool | As plain text. A leading `/` or `!` does not run a command, whatever `/model-invocable` is set to. The model is told so when it books such a prompt. In the run, [`/context all`](#context) lists it as a task the booking conversation handed down (`child.input.<agent>`, trust `delegated`), not as something you typed. |
| An earlier version | As written. A booking made before the author was recorded has no author on record, including one the model made. `/show-scheduled-task` lists them. |

To run a command later, book it yourself with `/schedule`. The model cannot book from inside a scheduled run: the `Schedule` tool and a `/schedule` line run through the `Command` tool both refuse.

| Where | What you get |
|---|---|
| **schedule** button | Separate time and task fields with parsed-time preview. |
| Right panel | Task rows: blinking green while waiting or running, amber while a run waits on a permission request (an unattended run asks no questions), solid green for an unread result, grey after reading. Each run's result is unread until read, so a repeat's later run turns its row solid green again. Blinking does not stop when the system asks for less motion. Click for results; double-click for booking details. Rename changes the label. Delete removes the booking and run transcript. |
| `/show-scheduled-task` | The same list as text, for the TUI. A booking the model made is marked `(booked by the model)`. A booking with no recorded author is not marked. |
| `/schedule cancel <id>` | Removes one. Ids are short and belong to the conversation: `s1`, `s2`. |
| `/schedule rename <id> <name>` | Labels one; an empty name clears it. |

Task names are display labels only. The underlying prompt remains visible and names are not used for lookup.

Double-click a task row for read-only booking details, in a window shaped like the task window. The title is the name, or the prompt's first line when the task has no name. Below it are the time, status, repeat rule, agent and error, then the full prompt rendered as markdown in a box that scrolls. Finished tasks provide **Open the run**, which opens in the task window under the same title. Rename and delete remain on the row. A single click on a finished task waits briefly to distinguish a double-click; an unrun task opens its booking immediately.

### Repeating tasks

Repeating schedules support forms such as `매일 9시`, `every 2 hours`, `1시간마다`, `매주 월요일 저녁`, and `hourly`. A stated time sets the first occurrence. Without a time, the first occurrence is one interval from now. Confirmation shows both the recurrence and first run.

Every repeating schedule has a stopping policy and a consecutive-failure policy.

Stopping conditions:

| Say | It runs |
|---|---|
| `--times 10`, or **Stop after** in the dialog | ten times, then it is done |
| `--until 2026-12-01`, or **or stop on** | until that moment passes |
| neither | until you delete it |

Three consecutive failed runs stop the schedule. The row turns steady amber and shows the failure count and last error. A successful run clears the consecutive-failure count.

Each occurrence has a separate session. Its opening event identifies the booking, run number, and scheduled time.

`--keep` controls retained run transcripts: `-1` keeps all, `0` keeps none, and a positive number keeps that many recent runs. Default: 10. The parent log retains run outcomes even when transcripts are deleted.

Missed occurrences are not replayed. A repeating schedule advances to the next future occurrence.

Monthly schedules and intervals shorter than one minute are unsupported. Use weekly rules or an explicit day interval where appropriate.

### Background tasks

Start another agent from a parent session and track its progress. The event types are the same as the `Task` tool, `task.spawned` and `task.status`, but this is **asynchronous**. The caller does not wait.

How one starts:

* A person starts one through the API, below. Neither client has a button that starts a new background task.
* The model starts one with `TaskBackground` while orchestration is on. See [Running several at once](#running-several-at-once).
* A sub agent that a turn is waiting on can be left running in the background: **let go** in the Web UI, **Ctrl+B** in the TUI.

```bash
curl -X POST http://127.0.0.1:4096/api/sessions/<parent-id>/tasks \
  -d '{"agent":"explore","prompt":"find every TODO under src/"}'
```

`task.spawned` and `task.status` events, carrying running, completed, failed, cancelled, or detached, flow into the parent session's stream and appear live in the Web UI sidebar and the TUI transcript. Background concurrency is capped by `max_concurrent_tasks`; a task cancelled while it is still queued reaches a terminal status like any other, and collecting it returns the cancellation rather than waiting.

#### Watching one

Click a task in the right panel to view its complete session. The window's title is one line; hover over it for the whole of a long one.

| What | Shown as |
|---|---|
| Its replies | Rendered as markdown (headings, lists, code blocks, tables), each in a block of its own in the reading face, apart from the instructions, tool calls and status lines around it. The last reply of a task that completed is marked **Result**. |
| Its instructions | The prompt it was given, muted, at the top, rendered as markdown in the replies' face and size. A long one scrolls in its own box, at most a third of the window or 12 lines, with its scrollbar always drawn. |
| Tool calls | One line per call, folded: `✓` or `✗` and the size of the result when it ends. Click the line for the arguments and the output, and again to fold it. |
| A permission it is blocked on | `⏸ waiting for permission`, naming the tool and what it wants to do. Answer it in the session that spawned the task, which is where the prompt appears. The answer belongs to the task that asked: "allow for this session" there covers the task, not your conversation. |
| Work it delegates itself | A line per sub-task it spawns and per status that comes back. |
| The end | The status under the window. A log that records the end of a turn also gets a finished or cancelled line, with tool calls that did not finish marked. |
| Errors and compaction | A line each. |

Running tasks provide **Stop this task**. Finished tasks provide **Delete this task**, which removes the child session and its row. The parent log records deletion so the row stays removed after reload. The rows themselves can be deleted without opening them: see [Deleting background tasks](#deleting-background-tasks).

### Switching models

Switching agents changes the profile, provider, model, system prompt, and tool scope for the next message. Conversation history remains unchanged.

```json
"agents": {
  "general-purpose": { "profile": "smart-deep" },
  "on-the-laptop":   { "profile": "local-qwen" }
}
```

| Where | How |
|---|---|
| TUI | `Tab` cycles, `/agent <name>` switches the agent, `/model <profile>` changes only the model and keeps the agent's prompt, tools and permissions, `/model <agent>` switches the agent, `/model` on its own opens a picker of agents and profiles whose last entry returns to the agent's model |
| Web UI | The selector in the header, or `/agent <name>` |
| Either | The switch is appended to the session log, so it survives a restart |

Agents may use different providers. The selected model receives the preceding conversation, including earlier questions and answers.

Images in that conversation reach the model only when it is sent images. See [Which models are sent images](#which-models-are-sent-images). A model that is not gets a note in place of each image. The image is sent again when the conversation returns to a model that can see.

Switching agents invalidates the previous agent's cached system prompt and tool-schema prefix.

`--agent <name>` still picks the agent a **new** session starts on.

### Python on Windows

After a failed Python command on Windows, LocalCode provides interpreter-specific diagnostics:

| What happened | What the model is told |
|---|---|
| The name resolves to a Microsoft Store app-execution-alias stub, which opens the Store instead of running Python | That every spelling hits the same stub, and the `winget` line that installs a real one. The install is handed back as a command rather than run, so it goes through the ordinary permission gate. |
| The name is not on PATH at all | That this is a common way for it to fail rather than a sign Python is missing, and where to look. |

Windows interpreter differences:

* conda, miniforge and miniconda ship **no `python3.exe` at all**, only `python.exe`.
* python.org's classic installers ship none either, and do not add themselves to PATH by default.
* Each tool call gets a fresh shell, so `conda activate` or a venv activation does not carry over. An interpreter has to be called by absolute path.

Diagnostic limits:

* A resolved PATH interpreter is reported as a machine fact, not a verified project interpreter.
* LocalCode suggests search or install commands but does not run them automatically.
* Diagnostics run after failure, not as a preflight block.
* Detection uses PATH lookup rather than localized error text.

Wrapped invocations such as `env python3 x.py` and `xargs python3` are not covered.

### Attaching a local LLM

1. Load a model in LM Studio and start its local server, by default `http://localhost:1234/v1`.
2. Point `providers.local.base_url` at that address.
3. Set the profile's `model` to exactly the model name LM Studio shows.
4. Point an `agents` entry at that profile and run with `--agent`.
5. Images need nothing set. The model is shown a test image the first time a turn runs on it, and is sent images when it names the colour. Set `"vision": true` or `false` on the profile to overrule the test. See [Which models are sent images](#which-models-are-sent-images).

See [MODELS.md](MODELS.md#local-llms-over-an-openai-compatible-endpoint) for more, including remote proxies that need an API key.

LocalCode reads local-provider `reasoning_content` and `reasoning` stream fields, and reasoning a server puts at the start of the answer as `<think>…</think>`. LM Studio does the second with its "separate reasoning_content" developer setting off, and llama.cpp, older Ollama and servers without a reasoning parser do it for models whose templates use think tags. Only a block at the very start of an answer is split off; the tag written later in an answer is left as text. The split reasoning is handled like any other: shown as reasoning, never sent back to the model, and left out of compaction summaries. The TUI shows `thinking`; the Web UI displays reasoning above the answer. A Muse model's reasoning is a labelled block in both clients that folds when the answer starts (`fold_thinking`).

Separate reasoning-stream text is never returned to the model. It is not logged, and a reload removes it, except a Muse model's folded blocks, which are logged and drawn again.

A `<think>` block anywhere but the start of the answer is not separated out, and neither is a second block after the first: it arrives as content, so it is shown and kept as content. A server that sends the reasoning in its own field and leaves the block in the answer as well sends it twice; the field's copy is shown and the block is dropped.

### Checking for updates

Three ways: at startup, `/update`, and the settings window.

#### At startup

localcode installs a newer release before it starts serving, and comes back on it. On by default; `"auto_update": false` in config.json turns it off, and a project's own config.json can turn it off for that checkout alone.

Startup is where this belongs because of what an update costs rather than what it gains. Replacing the binary means `exec`, and `exec` ends every turn in flight and every background task with it. At startup there are none: nothing is being said to a model, no shell command is running, and the conversations it would interrupt have not been opened yet. So the update that would be rude at any other moment is free here, which is why it is the only place localcode replaces itself without being asked.

It cannot fail into not starting. No release, no network, no asset for this platform, a refused write, a download that did not match its checksum: each one ends with localcode starting normally on the build it already had. The check is given four seconds, so a machine with no route to GitHub costs a pause and not a hang. A failure that is not simply "nothing to install" is printed, because somebody who turned this on is owed the reason it did nothing.

On Windows the same thing happens by a different route, because a Windows process cannot exec into a new image. The new version is installed the way a handoff installs it — from the zip, no elevation — and started beside the starting process on the listener that process already holds, before anything is served. The starting process then runs the TUI, holds the console (headless), or fronts the desktop window against it, which is exactly the state a `/update` handoff leaves things in, arrived at from the start. The daemon is the new version from the first message; what stays old is the starting process's own code — the TUI, or the window shell.

| Install | Where the new binary goes | What the next start runs |
|---|---|---|
| Portable (the zip, in a folder you can write) | Over the running one, which is moved aside as `.old` | The new binary directly |
| Under Program Files (the MSI) | Staged in `%LocalAppData%\localcode\bin`, since Program Files needs elevation to write | The installed binary starts, finds the staged copy newer than itself, and hands off to it without asking the network again |
| The desktop window (`localcode-gui.exe`), wherever it sits | Staged, whatever the folder's permissions allow | The window starts, hands the daemon behind it to the staged copy, and keeps its own shell |

The window is never written over, and a folder it could write to does not change that. The zip holds the console `localcode.exe` and only ever that, so under the window's name it leaves a file that opens no window: it reports the new version correctly and starts the terminal interface instead, every time, until the MSI puts the real one back. A build named `localcode-gui` that has no window in it now says so on its first line rather than quietly becoming the terminal interface.

The Program Files copy, and the window shell, are brought up to date by the settings window's install button. It downloads the MSI and stages a helper. The helper runs the installer after localcode exits. Staging asks for nothing. The UAC prompt is msiexec's, when the helper runs it. Nothing runs `msiexec` unasked.

#### `/update`

The same install, on demand, from the prompt box in either client. In the terminal and in the desktop window it hands the daemon over (next section), so whatever is running finishes on the old daemon and nothing is refused. A `--headless` daemon, and any daemon that listens beyond loopback, refuses `/update` and names where to get the release. Each still installs at startup unless `auto_update` is false. See the [command table](#part-4-commands-and-screen-controls).

#### Handing over

`/update` in the terminal replaces the daemon without replacing the process you are looking at.

The TUI is an HTTP client even when it shares a process with the daemon: it dials the loopback address like the browser does. So the daemon under it can be swapped the way a web server is upgraded without dropping connections:

| Step | What happens |
|---|---|
| 1 | The new binary is downloaded, verified and written over the old one. |
| 2 | The old daemon starts the new binary as a child and hands it the listening socket. The child begins accepting on the same port. No moment passes with nobody on it. |
| 3 | The old daemon stops accepting and finishes what it has: every turn in flight, every background task. Scheduled bookings are not fired here, including one booked while it finishes; the new daemon rebuilds them from the log and arms them itself. |
| 4 | While that runs, the old daemon publishes which sessions it is still writing (`.handoff.json` in the sessions directory). The new daemon answers writes to those with the same 409 both clients already queue on, and reads them again from disk the moment they are released: the log, the model's history, the bookings and the session's "allow for this session" answers. A write that arrives while that read runs waits for it. Reads pass throughout. |
| 5 | Every open stream gets `daemon.replaced`, then ends the way a lagging stream ends; the TUI and the browser reconnect from their last sequence number and land on the new daemon. The screen does not clear. |
| 6 | The old process keeps running as the TUI alone. When you quit it, it asks the daemon it left behind to stop (`POST /api/daemon/shutdown`); if it crashes instead, the daemon notices the terminal's pipe closing and stops on its own. |

What stays old until you next start localcode is the TUI's own code. It is a thin client; the daemon is what the update is for.

Two daemons never write one session at the same time: that is what step 4 is for, and it is why the manifest names a process id — a manifest left by a daemon that died mid-drain is ignored and removed.

On Windows too, with two differences that follow from the platform. A socket crosses to the new process as an inherited handle rather than a descriptor number, which the Go runtime has supported since its `net` package's file support became "unix or windows". And a running `.exe` cannot be written over, but it can be renamed: a portable install (the zip) moves the running binary aside and puts the new one under its name — the console one, and only over the console one, since the archive has no window build in it to put under `localcode-gui.exe`. An install under Program Files cannot be written by this user without elevation, and a handoff must not wait on a dialog, so the new binary is staged under the user's own cache directory (`%LocalAppData%\localcode\bin`) and the successor runs from there; the copy under Program Files stays as it was until the settings window's install button, which runs the MSI, brings it up to date. `/update` on Windows always installs from the zip, for this reason.

#### When the new version does not start

An update is undone when its new version does not start serving within 90 seconds of being started. That is checked wherever something waits for the new version: `/update` in the terminal and in the desktop window, the startup update on Windows, and the desktop window's startup update everywhere.

* The binary the update replaced is put back under its name, and checked by asking its version. A first copy staged under `%LocalAppData%\localcode\bin` is removed instead, and the installed copy runs.
* After `/update` the old daemon goes on serving, and says the update was undone. At startup on Windows the start ends with that message, and the next start runs the old version. The desktop window comes up on the old version.
* A version undone this way is listed in `did-not-start` in localcode's cache directory: `~/.cache/localcode` on Linux, `~/Library/Caches/localcode` on macOS, `%LocalAppData%\localcode` on Windows. The startup update passes it over and says so. `/update` installs it anyway. A newer release is installed as usual. Delete the file to have the startup update try that version again.
* Until the new version is serving, the binary it replaced is kept: as `localcode.previous` beside it on macOS and Linux (a hard link, or a copy where the file system has none), and under its `.old` name on Windows. On macOS and Linux it goes once the new version serves. On Windows the `.old` copy goes at the next update.

Not undone:

* The startup update in the terminal and headless on macOS and Linux. It execs into the new version, so nothing is left to see it fail.
* The settings window's install button, and a `/update` that restarts rather than handing over.
* A new version that fails after it began serving.

What Windows still cannot do is bring a console program back into the terminal it was started from after a restart. That is exactly why a handoff, where nothing restarts, is worth more there than anywhere: the terminal keeps running through `/update`.

The desktop window hands over too, one step indirect. The window owns the loopback listener its page is connected to and never gives it up, so the new version gets a listener of its own and the window serves a proxy onto it; the two routes that open native dialogs stay in the window's process. At startup that is how a staged update runs from the first message. On `/update` the same thing happens mid-session: the new daemon comes up, the old one finishes what it has and retires, the window switches to the proxy, and the page reloads onto the new version's interface. The window stays open throughout. The daemon behind the window watches the same pipe the terminal's does, so closing the window ends it.

The settings window's install button is the one path that closes the window. It stages the MSI and a helper, and the helper waits for localcode to exit before it runs the installer. The installer starts when the window closes. LocalCode opens again when the installer has finished. In a terminal the installer starts when localcode exits, and the person has to quit it. A failed install shows no message box where the window comes back: the helper relaunches the window at once, and the next localcode window or terminal to open says the failure once, at the end of the conversation it opens, with the version, the exit code and its meaning, and the log path. A message box appears only where nothing else can say it: a terminal parent, or no window binary left to come back to. A recorded install is reported on the panel with the installer exit code and the log path while its version is newer than the running version. Once the running version catches up, the record says nothing and is cleared.

#### The settings window

The **Updates** tab checks or installs only when a button is clicked.

| Button | What it does |
| --- | --- |
| Check for updates | Compares the current build with the latest GitHub release or configured `update_url`. See [Custom update sources](#updating-from-somewhere-other-than-github). |
| Download and install | Downloads, verifies, and installs a supported update. Shown only for a newer version that this daemon can install. See [Platform behavior](#what-installing-does-per-platform). |

No update check runs on a timer, and opening the panel checks nothing. The startup check above is the one that happens without a click, and it happens once, at startup.

#### What installing does, per platform

Update behavior depends on the install format:

| Install shape | What happens | Comes back on its own |
|---|---|---|
| A binary somewhere you can write (`~/.local/bin`, and the same on macOS and Linux tarballs) | localcode writes the new binary over the running one | Yes, in the terminal. It re-executes itself, so the same terminal, the same process id and the same arguments come back. |
| Windows `.msi` | A helper runs the installer at basic UI after the localcode that asked exits, with a full log beside the MSI. The asking process holds nothing by then. Another localcode still open, a second window or a terminal, still holds its files, and the installer's own files-in-use dialog names what is open | The window opens again when the installer has finished. A terminal never comes back: quit localcode to run the installer, then start it again. |
| Windows `.zip`, macOS `.app`, Linux `.deb` | Downloaded, with what to do next | No. |

A Windows MSI update never brings back a terminal. Quit localcode to run the installer. Start it again after installation. The desktop window opens again on its own. A failed install shows no message box on the window path: the next window or terminal to open says it once, at the end of the conversation it opens. The box stays only for a terminal parent or a missing window binary.

An older MSI installs over a newer one. Windows Installer would otherwise refuse with "a newer version is already installed", which only ever sent people to Add/Remove Programs first — the same outcome with an extra step. The permission lives in the package being installed, so it holds for every version from 0.133.0 on: any of those can be installed over anything newer, and nothing before 0.133.0 can be.

The MSI uses basic UI with a full log beside it. The helper runs the installer after the localcode that asked exits, so that process holds nothing when it runs. Another localcode still open holds its files still, and the installer's own files-in-use dialog names what is open. Full UI requires a package-authored dialog that this package does not contain.

#### Proxies and networks that block GitHub

The update check and the download use the proxy a browser on the same Windows machine uses. When api.github.com gets no answer at all, the check reads the release from github.com instead. When both fail, the message says how the request was sent and what usually fixes it.

**Which proxy.** The first source that names one decides:

| Order | Source | How it is read |
|---|---|---|
| 1 | `HTTPS_PROXY`, `HTTP_PROXY`, `NO_PROXY`, either case | As Go reads them. A variable for the request's scheme decides that request, `NO_PROXY` included. `NO_PROXY` on its own names exceptions to nothing and does not stop the Windows settings. |
| 2 | Windows: the proxy script in Internet Options | "Automatically detect settings" (WPAD) and "Use automatic configuration script". Windows runs the script through WinHTTP, so a script written for browsers gives the browser's answer. |
| 3 | Windows: the fixed proxy in Internet Options | "Use a proxy server", per protocol or for all, with its exceptions and "Bypass proxy server for local addresses". Used when no script answered. |
| 4 | A direct connection | |

* Loopback addresses never go through a proxy.
* A Windows lookup is given 5 seconds. A request that waits longer goes direct and says so. Until that lookup answers, later requests to the same host go direct at once, and no second lookup is started. Each answer is kept for 5 minutes per host.
* A proxy script's answer is final, as in a browser. An answer of `DIRECT`, or one that names only a SOCKS version 4 proxy, sends the request direct, and the fixed proxy is not used.
* A bypass list entry that is an IP address matches that address in any written form. `[2001:db8::1]`, `2001:db8::1` and `2001:0db8:0:0:0:0:0:1` all match `https://[2001:db8::1]/`.
* macOS and Linux read the environment only. The macOS system proxy settings are not read.
* SOCKS version 4 entries are skipped, because Go supports SOCKS5 only. A script's `SOCKS5` answer is used.
* A proxy that answers 407 is signed in to only with a user name and password in `HTTPS_PROXY`, as in `http://user:password@proxy.example.com:8080`. Windows integrated sign-in (NTLM, Kerberos) is not supported.
* The machine's WinHTTP proxy (`netsh winhttp`) is not read. Browsers do not read it either.
* `update_url` requests use the same rule. An internal mirror listed in the proxy exceptions, or answered `DIRECT` by the script, is reached directly.
* With `network.egress` enforced, a proxied request is checked against its destination and against the proxy's host. Add both to `network.egress.allow`.
* Model provider requests read the environment only.

**Certificates.** A proxy that inspects TLS presents its own certificate. On Windows and macOS, localcode verifies certificates with the operating system's store, so a root certificate installed there for the browser is trusted. On Linux, Go reads the system bundle, and `SSL_CERT_FILE` or `SSL_CERT_DIR` when set.

**The github.com fallback.** Tried only when the request to api.github.com gets no HTTP answer: refused, reset, no answer within 30 seconds, a name that did not resolve, a failed TLS handshake, or a proxy that did not carry it. An HTTP status, a rate limit included, is reported as it is. A request refused by `network.egress` is not retried. A check that runs out of its caller's time is reported as that, with no network advice, and github.com is not asked.

| Step | Request | What is read |
|---|---|---|
| 1 | `GET https://github.com/<repo>/releases/latest` | The redirect's `Location`, which must be `/<repo>/releases/tag/<tag>` on github.com itself. Any other `Location` is refused. The redirect is not followed. |
| 2 | `GET https://github.com/<repo>/releases/expanded_assets/<tag>` | Each `https://github.com/<repo>/releases/download/<tag>/<name>` link, and the `sha256:` digest printed after it and before the next link |

* A download from the fallback is checked as one from the API is: the SHA-256 must match, and the first bytes must be the container the name promises. The page gives no exact size. The SHA-256 already fixes it.
* A file the page shows no SHA-256 for is not installed. The check still reports the newer version and its release page, and says why it will not install it. At startup the same sentence is printed.
* The API path is unchanged: a release published before GitHub recorded digests is still installed, checked by size, and reported as unverified.
* A download stops reading one byte past the size the API gives, and is refused there. A file with no size, from the page or from `update_url`, is refused past 1 GiB. The largest release file, the Windows MSI, was 17 MB in v0.163.0.
* Release notes are not read from the page.
* The startup check's four seconds cover the Windows proxy lookup, the API request and the fallback together.

**When the check fails.** The message is Go's error, then `Tried ...` naming how the request was sent, then the likely cause:

| The message says | Meaning | What to do |
|---|---|---|
| `Tried with no proxy (...)` and `did not let a direct connection to api.github.com through` | No proxy was found, and the network refused the direct connection. The parentheses say why no proxy applied. | Put the proxy the browser uses in `HTTPS_PROXY` or the Windows proxy settings, or set `update_url` |
| `Tried through proxy proxy.example.com:8080 (from ...)` and `The proxy did not carry the connection` | A proxy was used, and it refused or dropped the connection | Check that it is the proxy the browser uses. `HTTPS_PROXY` overrides the Windows settings. |
| `The proxy asked for a sign-in` | The proxy answered 407 | Put a user name and password in `HTTPS_PROXY`, or set `update_url` |
| `is not one this machine trusts` | `x509: certificate signed by unknown authority`, usually a proxy that inspects TLS | Install the proxy's root certificate in the system store |
| `Reading the release from github.com instead failed too` | github.com could not be read either | As for the first failure |
| `HTTPS_PROXY is not a proxy address localcode can read` | The variable is set to something that is not a URL with a host. The request is not sent, and github.com is not asked. | Write it as `http://host:port`, or unset it |

The proxy is named by host and port only. A proxy variable is named, and its value is never printed. Credentials in a proxy URL or in a proxy script's answer are never printed.

**Finding the case on Windows.** In `cmd.exe`:

| Command | Shows |
|---|---|
| `reg query "HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings" /v ProxyEnable` | Whether the fixed proxy is on (`0x1`) |
| `reg query "HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings" /v ProxyServer` | The fixed proxy |
| `reg query "HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings" /v ProxyOverride` | Its exceptions |
| `reg query "HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings" /v AutoConfigURL` | The proxy script's address |
| `netsh winhttp show proxy` | The machine's WinHTTP proxy, which localcode does not read |
| `echo %HTTPS_PROXY%` | The environment variable |
| `curl.exe -v https://api.github.com/` | Whether a direct connection to the API works. `curl.exe` does not read the Windows proxy settings. |
| `curl.exe -v --proxy http://proxy.example.com:8080 https://api.github.com/` | Whether the API works through that proxy |

Settings > Network & internet > Proxy shows "Automatically detect settings", which the registry keeps in a binary value.

Open `https://api.github.com/` in the browser that reaches github.com. JSON there means the browser's proxy carries the API, and localcode reaches it once it uses the same proxy. A failure there means the network blocks the API host for the browser too, and the github.com fallback is the path that works.

#### Updating from somewhere other than GitHub

`update_url` in config.json replaces GitHub entirely: one address at which the current installers are published, side by side, named the way localcode names them. Either http or https, at any host — the address is not inspected and no name is resolved to decide it.

```json
{ "update_url": "https://bitbucket.org/acme/localcode-builds/downloads/" }
```

Use an internal source when GitHub is unavailable or when distributing an organization build.

Versions are parsed from standard asset names, including `localcode-1.2.3-darwin-universal.tar.gz`, `localcode-1.2.3-windows-amd64.msi`, and `localcode-1.2.3-linux-amd64.deb`. Supported source formats include directory indexes, Bitbucket download listings, artifact-server JSON, and direct file URLs. When multiple versions exist, the highest version is selected.

**A repository on an internal Bitbucket Server.** Point at the `raw` path of the directory holding the installers, not the `browse` path:

```json
{ "update_url": "http://bitbucket.internal:7990/projects/TCAT/repos/ted-mirror/raw/LocalCode/?at=refs/heads/master" }
```

`browse` serves the file browser, which draws its listing from JavaScript and links each name back to another page rather than to the file. Pointing `update_url` at a browse path downloads a page under an installer name, which is refused before it is renamed into place rather than handed to the installer. `raw` on a directory answers with git's own tree listing — mode, type, object id, name — which is not a page at all and is read the same way. The `at` query says which ref the directory is being read at, and it is carried onto each file, so the download asks for the same ref rather than for whatever the default branch happens to be.

| Situation | What you get |
|---|---|
| The URL cannot be reached | `could not reach update_url <url>: ...`, naming the address |
| It answers 404, 403, ... | `update_url <url> answered 404 Not Found` |
| Nothing there looks like an installer | A message saying so, with an example filename |
| The download is a page, not an installer | Refused with the asset name, the byte count, the content type, and the first bytes, pointing at an `update_url` that names a page rather than the directory |
| It is neither http nor https | Refused, naming the scheme |

Over plain http nothing authenticates the host: anyone on the path can choose which file is downloaded and run as an installer, and the `.sha256` sibling travels the same connection, so it catches a truncated or corrupted download but not a substituted one. That is stated rather than enforced — the panel marks an http source as unverified on every check and every install offer — because it is the mirror's operator who knows what their network is.

localcode briefly inferred this instead, accepting http only to addresses that could not be on the public internet. The inference was wrong: a closed network does not have to use the private ranges, and the deployment it was written for serves its mirror on publicly-allocated space, which no address check can tell from the internet. It refused the exact case it existed to allow.

GitHub assets are checked against their published SHA-256. Other sources may provide a sibling `<filename>.sha256` in `sha256sum` format. Without a checksum, installation continues with a **could not be verified** warning.

The panel names the source when it is not the public releases page, so an internal build is never reported as though it came from GitHub. An http source is additionally marked unverified on every check and every install offer, and the TUI's `/update` reply says the same where it names the source.

Installation is offered for the desktop window, and for the daemon a terminal starts when it listens on loopback only. A `--headless` daemon, remote connections, and non-loopback listeners support checks only and link to the release page.

**What is downloaded.** The file that matches how localcode was installed:

| Platform | Asset |
| --- | --- |
| Windows amd64 | The `.msi`, which upgrades in place |
| Windows arm64 | The `.zip` (no installer; the panel says where the file is) |
| macOS, from `LocalCode.app` | `LocalCode-x.y.z-darwin-universal-app.tar.gz` |
| macOS, command line | `localcode-x.y.z-darwin-universal.tar.gz` |
| Linux, installed from the `.deb` (`/usr/bin/localcode`) | `localcode-x.y.z-linux-<arch>.deb`, with the `apt install` line to run |
| Linux, installed under your home directory (`~/.local/bin`, or any tarball copy) | `localcode-x.y.z-linux-<arch>.tar.gz`, installed for you |

Downloads are rejected when their first bytes are not the container the file name promises, or when their published checksum or expected size does not match. Files are stored in the user cache directory, including `%LOCALAPPDATA%\localcode\updates` on Windows.

Writable standalone binaries are replaced directly. Package-managed installs require the corresponding installer or package manager.

For a writable standalone binary, LocalCode unpacks the update beside the existing binary, checks its version by running it, and atomically renames it into place. This includes [the Linux user install](INSTALL.md#install-on-linux).

After replacement, local Unix execution restarts through `exec`. The process ID, terminal, standard streams, and arguments are retained. Browser clients reconnect when the daemon returns.

A remote daemon is not automatically restarted.

Package-managed and bundle installs:

* Windows MSI: stage the MSI and a helper. The helper runs `msiexec /i` with a log after localcode exits, then opens the window again. In a terminal, quit localcode to run the installer. A failed install shows no message box where the window comes back: the next window or terminal to open says it once, at the end of the conversation it opens. The box stays only for a terminal parent or a missing window binary. The panel reports a recorded install with the exit code and the log path while its version is newer than the running version, and clears it once the running version catches up.
* Linux `.deb` or a root-owned `/usr/bin` copy: download and verify, then show `sudo apt install <path>`. LocalCode does not request a password or run the package manager.
* macOS `LocalCode.app` and Windows ZIP: download the complete distribution and show manual instructions.

The panel reports the downloaded path and required next action.

Development builds reporting `dev` are not offered updates.

## Known limitations

* Long sessions initially load recent events. Use **Load the whole conversation** for the full transcript.
* If an MCP server dies, the next tool call tries once to bring it back. If that fails, later calls to that server keep failing until `/reset-mcp <server>` or `/reset-mcp`; nothing retries on its own, and the health poller does not re-dial a server it has given up on. `/reset-mcp <server>` reconnects that server alone. `/reset-mcp` reconnects every server, so it affects every conversation.
* An MCP server's light changes when a dial ends. While a tool call reconnects a server, the light keeps its last state. During `/reset-mcp <server>` a health check can show the server disconnected until the retry's dial ends, since it has no session then.
* There is no auth token. Anyone who can reach the `--listen` address gets the entire API, shell execution included. Expose it only over loopback plus an SSH tunnel. Requests a web page could make are refused (see [Remote daemon over an SSH tunnel](#remote-daemon-over-an-ssh-tunnel)), but a program on the machine is not a web page.
* On Windows, unless [`shell`](#naming-the-shell) names a program, shell execution resolves to `sh` on PATH, then Git for Windows' `bash.exe` at its usual install paths, then `cmd /c`. Under the `cmd` fallback, bash-only syntax does not work; the bash tool tells the model so in its description. Installing Git for Windows gives the full POSIX behavior.
* There is no desktop window on Linux. It links a native webview through CGo, which on Linux means WebKitGTK and a build per distribution; the daemon, the TUI, and the Web UI in a browser all work there. The `.deb` and the Linux tarballs carry the `localcode` binary only.
