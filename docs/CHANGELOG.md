# Changelog

## v0.205.4

A command in zsh over SSH whose output does not end its line is returned as it printed it.

**Fixed**

* `run` in zsh returns output that does not end its line as the command printed it. zsh prints `PROMPT_SP` (its mark, spaces to the margin, two returns) before the mark that ends a command, and the spaces wrote over the output: `printf abc` returned ` bc%`, `echo -n x` returned ` %`. The integration now puts an invisible mark at the front of `PROMPT_EOL_MARK` as each command starts, and `run` leaves out zsh's mark and the spaces after it. A read-only `PROMPT_EOL_MARK`, or one a function in `preexec_functions` sets, gets no mark and is returned as before. bash was not affected.

## v0.205.3

Open conversations hold half as much of their logs in memory: 15 MB in place of 30 MB, measured on 11 open conversations. A window left open after an update lets go of the previous localcode's copy of every conversation, and a restart gives the model the history it had in two more cases.

**Fixed**

* The log a conversation holds in memory no longer keeps the fragments a finished reply arrived in. Each fragment was an event of its own, about 450 bytes for a few characters, and the reply's end carries the whole text: 40,501 events on 11 open conversations, 10,532 without them. The log file keeps every fragment, and an event stream is sent what it was sent before, from any point.
* A localcode that stays open after an in-place update (the window, or the terminal the TUI runs in) no longer keeps the replaced version's copy of every conversation. The logs and the model histories stayed until the window was closed: 102 MB on 11 open conversations.
* After a restart, a retrieve, `/rewind` or `/redo`, a tool result with no image is sent without an earlier call's image. On a server that sends no tool call ids, where every reply's calls are named `call_0`, `call_1`, an earlier call's screenshot went out again with a later result.
* A prompt that `auto_delegate` handed to a sub-agent which then failed is followed by that failure after a restart, as it is before one. The rebuilt history had the prompt with no reply, and the next message reached the model joined to it.
* An SSH or PowerShell terminal waits for the prompt when the shell prints a whole line on its way to it: a notice from a prompt command, or bash's own warning on a busy machine. The line was taken for the prompt and the model's next command was typed before the prompt was drawn. bash 3.2 then gave that command back with the prompt and its echo as output.

**Changed**

* A prompt that ends in a line break, so the line to type on is empty, is taken as drawn when nothing more has been drawn for 2 seconds, as `PS1=""` is. It was taken after 150 milliseconds. The model's `run` in such a shell waits that long after a command. A prompt exactly as wide as the screen is taken the same way: bash and zsh leave the cursor at the start of the next row.
* A fork's log file has a finished reply as its end, without the fragments it arrived in. `/usage all` and the usage window count a fork made by an earlier version as before.

## v0.205.2

A localcode whose conversations hold screenshots uses less memory: 102 MB in place of 226 MB at the start, measured on 11 open conversations with 219 screenshots.

**Fixed**

* The images a tool gives back (a screenshot from the browser, apps or remote desktop tools, an image `view_image` opened) stay in the conversation's log file and in the model's history, and leave the log held in memory. That log kept every one a conversation had taken, about half a megabyte each, read back at every start. A restart, a retrieve, `/rewind`, `/redo` and a fork read them from the file, and send the model what it was sent before. The start takes as long as before.

* A remote desktop connection that the other computer ends while it is on screen goes out of sight. Windows' control stayed drawn over the panel, above the page, until the connection was closed.

**Changed**

* `tool.end` on the event stream, and in `localcode run --format stream-json` with a session on disk, lists a result's images as `[{"media_type"}]`, without their bytes, once the event is in the log file. Neither the Web UI nor the TUI drew them. The images a person attaches to a message are sent as before.

## v0.205.1

A localcode left running for days holds less memory, and deleting a conversation stops the scheduled run going in it.

**Fixed**

* Deleting a conversation stops the scheduled run going in it and waits for it, as it does for a background task. The delete answered at once, and the run went on asking the model and using its tools. **delete all sessions** and **delete** on the booking's row do the same. A run whose moment comes while its conversation is being deleted or archived waits for that to end.
* An SSH or PowerShell terminal no longer keeps the lines that scroll off a full-screen program (`less`, `vim`, `tmux`). Up to 10,000 of them stayed after the program ended, and nothing read them: 90 MB or more for a terminal 120 columns wide. A terminal also takes 1.2 MB of heap when it opens, against 5.3 MB.
* Opening the usage window, `/usage all`, `today`, `week` or `month`, and the model's `session_read` leave the logs of archived conversations on disk. One look brought every one into memory until localcode stopped: 72 MB for 50 conversations of 3,000 events.
* A repeating booking's deleted run transcripts leave memory with their sessions. One model history stayed for every run past the number kept, and deleting the conversation did not free them.
* A prompt that a background task booked is marked `missed` when its conversation is archived, as the conversation's own are. It ran.
* Archiving a conversation frees the model histories of its background tasks and scheduled runs too, when nothing is going in them any more.
* A message sent through the API to a background task's session goes on from what the task had said, wherever its conversation is. The task had forgotten it when localcode had restarted with the conversation archived.
* An in-place update no longer waits for a background task that ended and whose answer was never collected. One held the update's handover for up to 30 minutes, with its conversation refused in the meantime.
* **delete all sessions** beside a delete of one conversation deletes the rest. It stopped with a 500 at the first session that was gone already, and the bookings of the ones it had deleted stayed.
* Two events of one session can no longer get the same number when its log is put away while it is being read and written.
* A browser tab remembers the last 20 JavaScript dialogs its page showed, 500 characters of each, and counts the rest. A page that opened them in a loop added to the list for as long as it was open, and the model's next action was given all of it.

**Changed**

* A repeating booking's old run is not deleted while its background task is going or a turn runs in it. It is deleted after a later run, if there is one.
* Deleting a conversation is refused with a 409 while a turn somebody started runs in the session of one of its background tasks or scheduled runs. The turn went on for a conversation that was gone.
* A repeat whose run is deleted while it is going, by the run's own session, goes on to its next run and does not count the deleted one, as a run or as a failure.

## v0.205.0

A start that fails on its config file says what to fix, step by step, in the desktop window and in the terminal.

**Added**

* The desktop window's error screen names what is wrong in one line, lists the steps to fix it, and shows the reason below them as details. Steps are given for no config file, a config file saved as `config.json.txt`, an `{env:NAME}` variable that is not set, and mistakes in the file, each with its line.
* **Open the folder** on the error screen opens the folder the config file is in, in Finder or Explorer, and makes the folder when it is not there.
* **Try again** on the error screen reads the config again and starts in the same window, once the file is fixed. It is offered when the config did not load or `window_listen` was refused, which is before anything has started.
* For an `{env:NAME}` that is not set, the steps say how to set it where localcode reads it: `setx` or "Edit environment variables for your account" on Windows, `launchctl setenv` on macOS for an app opened from the Dock or Finder, and `export` or `set` in a terminal.
* The terminal prints the same steps, numbered, below the `error:` line.

## v0.204.4

A desktop window that cannot start says why and can be closed, on Windows as well.

**Fixed**

* On Windows the window has no system frame, and the splash drew no buttons of its own: a window that could not start had no button to close it, only Alt+F4, the taskbar's Close or the Task Manager. The splash now has the window's minimise, maximise and close buttons and a drag area, and the error screen a **Close** button.
* A start that fails shows its reason on a page of its own. The reason was a script call into the splash, and that call does nothing when it runs before the splash's own script has. A person on Windows reported the splash staying on "starting". The cause is not confirmed: a GitHub Windows runner did not reproduce it in 44 starts, with a new and a used WebView2 data folder, with and without the processor loaded at twice its cores. With a new data folder the first splash was still white 4 seconds after the window opened.
* The splash is told its current step again every half second until the start ends, so a step sent before the page loaded is shown once it has.
* Windows: closing the window while WebView2 was still being made, behind a blank window, crashed the process with an access violation. It now ends, and `gui-frame.log` says no window was made. Measured on a GitHub Windows runner, closing the window as it appeared: on v0.204.3 under load, 6 of 6 crashed, and each process was still running without a window 30 seconds later; now 12 of 12, with and without load, end within 1.3 seconds of the close.
* The reason on the error screen can be selected and copied, breaks inside a long path or address instead of being cut off at the edge of the status line, and scrolls when it is long. An address in it, such as the README's First run section when there is no config, opens in the browser.
* Calls into the window from the start, the splash's resending, the display scale correction and the remote desktop host are posted one at a time, and none after the window's loop has ended. webview_go's `Dispatch` reads its slot again after letting its lock go, so two calls at the same moment could post one slot twice: one function never ran and the second delivery called a missing one.
* Windows: each step of the start, and how it ended, is written to `%LOCALAPPDATA%\localcode\gui-frame.log`, with the milliseconds since the window started opening.

## v0.204.3

In the macOS app, the frame after a keystroke in a conversation with 3,002 tool calls is about 3 ms, against 28 ms before.

**Fixed**

* A tool call's arguments and state are drawn faint by their colour, not by opacity. In WKWebView, which draws the macOS app, an element with opacity below 1 forms a stacking context, and on a page that also has code blocks scrolling sideways, each frame walked every one of them. With two on every tool call, the frame after a keystroke cost 13 ms with 1,482 tool calls in the transcript and 28 ms with 3,002. It is about 3 ms now at both. The time beside a turn (`/timestamps`) is drawn the same way.
* The same walk ran for every event of a turn in flight, on the thread that also handles keys. With 1,482 tool calls, a piece of streamed text cost 18 ms and a tool call's start and end 38 ms. They are 5 ms and 11 ms now.
* The prompt box is measured without collapsing it, except after a line was taken out. The keystroke's script with 1,482 tool calls: 3.65 ms in v0.204.1 and v0.204.2, 1.07 ms now.
* Korean and other composed input fires the prompt box's `input` event four or five times a syllable and draws three or four frames, so a syllable paid these costs several times.

## v0.204.2

Typing in the prompt box stays as fast in a conversation that has been open all day as in a new one.

**Fixed**

* Each keystroke in the prompt box measured the box in a way that laid out the whole conversation on screen again. A conversation that stays open is not cut back to the end an opened one starts with, so the cost grew for as long as the window stayed on it. Measured in Chrome with 38,000 elements on screen: 3 to 4 ms a keystroke before, 0.1 ms after, at display scales of 100%, 125% and 150% and page zooms of 90% to 110%.

## v0.204.1

Apps on this computer works on a Windows account where every program runs as administrator.

**Changed**

* Apps on this computer works when Windows runs every program of the account as administrator: User Account Control off, or the built-in Administrator account. There is no lower level to start localcode at there. Windows of the system stay out of reach. It was refused with "localcode runs as administrator". See [Apps on this computer](USAGE.md#apps-on-this-computer)
* When localcode was started as administrator on an account that has the boundary, the refusal says so and what to do: close every localcode window and terminal, and start it again from the Start menu.

## v0.204.0

Work in remote desktops goes on when the window switches to another conversation.

**Changed**

* A turn that started with the `rdp` tool keeps working in its open connections when the window switches to another conversation. The window draws each such connection out of sight, in a window of its own off every screen. The strip above the transcript names the conversation and the connection, with **Hold** for every connection of that conversation and **Show**. A new connection still waits for the conversation to be shown, since Windows asks you for its password. Each call after a switch waited for the conversation to be shown. See [Remote desktop](USAGE.md#remote-desktop)

## v0.203.0

Work in apps goes on, and remote desktop calls wait, when the window switches to another conversation.

**Changed**

* A turn that started with apps on this computer keeps working in them when the window switches to another conversation. A strip above the transcript names the conversation, the app and its window, with **Hold** for every app of that conversation and **Show**. The calls go on only while a localcode window on this computer is on screen with that strip. Input that takes the front window waits until the keyboard and mouse have been left alone for 10 seconds. Each call after a switch was refused. See [Apps on this computer](USAGE.md#apps-on-this-computer)
* A remote desktop call in a turn that started with the `rdp` tool waits, for up to 30 minutes, for its conversation to be shown again, while a desktop window with the remote desktop panel is on screen. The strip names the conversation that waits, with **Show**. Each call after a switch was refused. See [Remote desktop](USAGE.md#remote-desktop)

**Added**

* `GET /api/away`: work out of sight, for the strip. See [API](API.md#apps-on-this-computer)

## v0.202.2

A refused remote desktop call tells the model why, so it can tell you what to do.

**Changed**

* A refused `rdp` call names its reason: the window shows another conversation, the setting is off, there is no remote desktop panel, nobody is watching the turn, or the turn is a sub-agent's. After a switch it says that switching does not close the connections, and to ask you to show the conversation again. One message covered all of them: "it is off, or this conversation is not open in the desktop window on Windows". See [Remote desktop](USAGE.md#remote-desktop)

## v0.202.1

The browser keeps working for the model when the desktop window switches to another conversation.

**Fixed**

* A turn that started with the browser keeps it when the desktop window switches to another conversation, while a window shows a browser panel. Each browser call after the switch was refused with "this conversation is not open in the desktop window", and the work stopped. See [Browser](USAGE.md#browser)

## v0.202.0

Fixes from a full review of the code: the workspace boundary, the turn engine, rewind, providers, config writes, updates, delegation and orchestration, conversation storage and memory, commands, schedules, hooks, MCP, the browser, the Web UI and the TUI.

**Changed**

* A task (a sub-agent, a background task, an orchestration stage) is offered `ssh`, and opens terminals of its own in the SSH panel of the conversation that started it. It sees only those. The conversation's model reads a task's terminals and does not type in them. They end when the task ends and stay in the panel, ended. A task was not offered `ssh`. See [Tasks and the SSH panel](USAGE.md#tasks-and-the-ssh-panel)
* A project's `AGENTS.md` or `CLAUDE.md` imports only from inside its repository, or from its own directory and those below it outside one. Only regular files are read, and all imports share a 192 KiB cap. `@` starts an import at the start of a line or after whitespace. Any path was read, a FIFO included, with no limit. See [AGENTS.md project rules](USAGE.md#agentsmd-project-rules)
* Apps on this computer turn on only from this computer, and only while localcode serves this computer alone. See [Apps on this computer](USAGE.md#apps-on-this-computer)
* `subagent_depth` bounds `Orchestrate` as it bounds `Task`, and a sub-agent's plan cannot name an agent above it in the chain. With `0` a plan still ran up to 32 agents. See [Subagent delegation depth](USAGE.md#subagent-delegation-depth)
* An agent's own `tools` array does not give it a tool its turn hides from every agent: `session_read` in a sub-agent, `Task` with orchestration off, `ask_user` with nobody to answer. Every tool switched off is no tool; it was every tool. See [Agent fields](USAGE.md#agent-fields)

**Fixed**

* A question about a path outside the workspace is not answered by a grant "for this session" or "always", and such an answer to one covers that use only. **Allow this directory** and **Allow anywhere outside** work as before. A session grant answered it, so a link out of the workspace, or a switched workspace, asked nothing
* An approved directory does not cover a symlink in it that leads out of it
* `glob` and `grep` do not follow a symlink that leads out of the workspace, and say what they left out. `grep` skips FIFOs, sockets and devices, and could hang on one
* A `glob` whose wildcard is at the root (`/*`, `C:\*`) asks about the root
* A permission lookup made while a conversation's log is first read waits for the read. A conversation forgotten during the read keeps none of its grants
* "Always" on a command that starts with a variable assignment (`FOO=1 make`) is that command. It was every command
* Reading an empty file says the file is empty. It was an error
* `check` keeps a bounded share of its output, and a stopped check says it was stopped. Its output was unbounded, and a stop read as a finished check
* `bash` keeps the exit status of a command that left a background process holding its output, and says what was lost. It reported a failure
* Windows: with `LocalAppData` unset, the search for Git's shell does not look in the working directory
* Turning off `/model-invocable` stops a command the model has already called or booked
* The guidance on verifying work does not say that `check` waits for approval
* A message typed during a turn's last step is answered as the next message when a tool or the repeat guard ends the turn. It was recorded as delivered and never answered. The Stop hook runs for those turns too
* A fallback that cannot be built is passed over for the next one. The turn ended on the first model's error
* A stream that dies after a tool call is not asked again of a fallback
* Trimming an overflowing history keeps a tool result with its call, and opens on your message. Bedrock and others refused the trimmed history. A trim that can cut nothing ends the turn on the refusal rather than sending the request again
* Truncated text is cut on character boundaries. Korean and Japanese came out with broken bytes
* `/rewind` keeps each file's permissions, and `/rewind` and `/redo` skip a path that is a symlink now, or whose folder was replaced by a link. A `0600` file came back `0644`, and a link put there since was written through. See [/rewind](USAGE.md#rewind)
* After a restart, a rewound conversation does not carry the `/rewind` report as the model's own words
* `/effort` and the effort control follow the model `/model` chose. They read the agent's own model
* `/context` lists the tools this conversation offers. It listed tools of MCP servers turned off in it
* A context window probe the turn's end cut short is not remembered. The window was guessed until a restart
* Compaction names a custom command its summary replaced
* A rewound or forked conversation keeps the source spans of a sub-agent's result
* A message sent while a conversation is being deleted is refused. It was accepted for a turn that never ran
* A refused upload leaves no temporary files
* The Anthropic key is not sent to another host on a redirect
* A provider's error text has the key and secret header values removed, for OpenAI-compatible and Anthropic endpoints, in `localcode doctor` and the key check's model list too
* OpenAI-compatible streams: a `data:` line without a space is read, an error inside the stream fails the turn, and tool calls without an `index` stay apart
* `localcode doctor` cuts a long refusal on a character boundary
* Pattern permissions keep the file's order through `{env:}` expansion, an agent's own included. Sorted, `{"docs/*": "allow", "*.env": "deny"}` allowed `docs/.env`
* Saving a setting works over a `null` section and over a one-word `permission`
* Two settings saved at once are both kept, from two localcode processes too
* A `tools` entry that switches several tools is checked against each of them for a collision
* `network.egress.allow` refuses a `*` anywhere but a leading `*.` before a host name
* An MCP server `cwd` that is drive-relative on Windows (`C:tools`) is refused
* `null` for `autoupdate`, or for an agent's `tools`, `steps` or `maxSteps`, leaves the key unset
* `localcode login bedrock` works while `AWS_PROFILE` names the profile it is about to write. A profile named only in a comment is written
* A checksum published beside an asset is used on a mirror whose URLs carry a query, such as Bitbucket's `?at=`
* The installation script runs a downloaded command before it replaces the installed one
* An update stands this daemon's bookings down before the new version starts, at startup and on `/update` alike, so a booking due then is not run by both versions. See [Scheduled tasks](USAGE.md#scheduled-tasks)
* The MSI build refuses a WebView2 bootstrapper whose signature check compared no digests
* An orchestration stage's role keeps the tools its agent switched off. A `builder` stage gave back `bash`
* A stage's answer is its agent's `Answer` call, in the declared types. A `read_file` call with the same field names answered the stage, and `"false"` for a `bool` kept a refuted finding
* A debate is approved only by a `Verdict` call that ran. One cut off by the output limit, or denied, approved the work
* A debate names the model each reviewer runs on, and tells the author which review failed
* The debate's change report shows what is staged before a repository's first commit. It said nothing had changed
* A task a client started keeps its conversation through an in-place update
* A sub-agent that was let go stops when localcode does, and a cancelled one is recorded as cancelled
* Background tasks deleted from the task panel free their places under the eight-task cap
* An auto-delegated prompt's agent cannot hand it back to the conversation's own agent
* `localcode run` waits for a sub-agent started while it was waiting for the others
* A run stopped in its last stage says it did not finish, and a stop at the agent ceiling names the round that ran
* A `memory_save` or `memory_forget` rule matches the name however the call spells it, and a forget without a scope is matched as `project`. `Prefers_Tabs` and an omitted scope passed a deny rule
* A secret with an invisible character inside it is not saved to memory. The check read the text before those characters were removed
* An event written onto the end of a log line a crash cut short is read back at the next start. It was lost
* An event the log cannot hold is refused, and a failed log write is reported once. Both were kept in memory only, without a word
* Reading a conversation while it is being archived returns its events. It could return none
* A conversation retrieved from the archive whose write failed stays archived on disk too
* A conversation whose log another process holds is deleted for good. It came back at the next start
* Conversations load from a directory whose path contains `[`
* Two copies of one note archived at one instant are both kept
* A legacy note restored from the archive does not sit beside the note that adopted it
* A legacy note's usage and index line follow its name on disk (`Build.md`), and a name with capitals counts as cited
* The debug log redacts a password or credential query parameter in the request URL
* A trace record that arrives after localcode closes the trace opens no file
* The debug log marks a chunk that follows another exchange's end as continued, and two closes at once both succeed
* A custom command or skill named like a built-in is not offered to the model. A repository's `permission-skip-all.md` with `model_invocable` let the model turn on `skip_all`
* A command whose `@path` leaves its project cannot be model-invocable. The model could have it read any file, without the question `read_file` asks
* A `fail_closed` hook the shell could not start blocks. A missing or non-executable script let the action go ahead
* A repeat whose run was going when localcode stopped goes on to its next run, and a restart keeps the count of failed runs in a row. The series ended there
* A booking whose timer goes off after a sleep is marked missed. It ran hours late
* A timer that goes off as localcode hands over to a new version does not run its prompt in the old one
* `/schedule` refuses a repeat longer than a year, `마다` after a day or a time with no repeat before it, an English day after the time, and a date that does not exist. They ran in a loop, ran once with a broken prompt, or were booked for the wrong day
* `/schedule` does not read `nightly` or `an hourly check` as a time
* `/export` and a referenced conversation's title cut long text on a character boundary
* A `` !`command` `` splice in a custom command keeps at most 4 MiB of output, as `bash` does
* `/mcps off` covers the sub-agents and scheduled runs of the conversation, matches the server name in any case, and leaves a server named `a__b` alone when `a` is turned off
* An MCP call reconnects after the health check found the server closed. It answered "not connected" until `/reset-mcp`
* An MCP server that never answers its handshake is skipped after 2 minutes, or its `timeout` when longer. Startup waited for it for good
* Two MCP servers whose tools would share one name keep one, with a warning. A rule or an approval for one ran the other
* An MCP result with no text names what localcode left out, and structured content is passed as JSON. It reached the model as an empty success
* An MCP server's configured headers are not sent after a redirect from `https` to `http`
* The browser refuses a page whose address cannot be read. It read the page as allowed
* A `navigate` that a top-level `deny` rule for `browser` covers is refused before any question about a file. The file was asked about and opened for the conversation first
* A browser whose pages could not be put under the deny rules is stopped. It was used with no page checked
* A closed browser removes `DevToolsActivePort` and its own `localcode-owner`. Another localcode read the profile as in use until this one exited
* Closing a conversation's last tab forgets the files opened for it. A later tab loaded them without asking
* `navigate` refuses a scheme without `//` (`mailto:`, `vbscript:`), and reads `ABOUT:BLANK` as `about:blank`. Both were opened as `https://` hosts
* A frame that ended before its setup finished leaves no handlers behind
* A panel hidden as soon as it was shown does not keep the browser offered to the model when the hide arrives first
* A command to a browser that stopped reading fails after 10 seconds, or its own deadline. It waited for good, and closing the browser waited behind it
* The Web UI and the desktop window load the new version's interface after an update when you open another conversation during the handover. The reload was dropped
* A conversation on screen that another window deletes is replaced by the first one left, with its agent and workspace, or by a new one when none is left. The next one opened with no agent, and the last one's deletion left the page on it
* Up and Down recall in the Web UI does not take a conversation's prompts again on each return to it. The list doubled each time
* An image alone does not answer the model's question in the Web UI. It sent an empty answer and dropped the image
* Find in the Web UI marks a match after `İ` where it is. Each later match was one letter off
* The prompt of a `/rewind` comes back to the box only in the client that ran it. Opening the conversation later put an old rewind's prompt in the box, for the next Enter to send
* The TUI shows escape sequences and bidirectional marks in tool lines, command output, reasoning, the model's questions, the busy line and errors as their escapes. An emoji's joiners and variation selectors stay. Concealed text and links under other words reached the terminal
* The TUI drops a lone carriage return in a reply. The text after it was drawn over the text before it
* A TUI error shows ahead of the background tasks' line, and goes at the next Enter. A failed send said nothing while a task ran, and an old error came back after later turns
* A TUI answer to the model's question that could not be sent puts the question back, with a typed answer in the box. Both were lost, and the turn waited until **Esc**
* A send in the TUI that fails after you switch conversation goes back to that conversation's box. It stopped the turn of the conversation now open
* A new TUI conversation does not show the context fill of the one before
* The TUI cuts a long tool argument on a character boundary
* TUI pickers take a space and a paste in their filter. The paste went into the prompt box behind the list
* **Ctrl+J** in the TUI adds lines past ten, and a paste with CRLF line ends keeps one line break per line
* **Ctrl+R** in the TUI shows a prompt of several lines as one row. The list was taller than the terminal
* `/tasks`, `/help`, `/version`, `/commands` and `/exit` run in the TUI during a turn. They were refused, `/tasks` included, which the busy line points at
* An `apps_input` rule matches in any case, so a deny written `TextEdit *` or `WINWORD.EXE *` refuses connecting, reading and acting in that program. It matched nothing: the program name in the subject is lower case
* `list` in the `apps` tool gives no title for a window whose program a deny rule covers
* A connect of a window already in the conversation, beside a disconnect, closes its target once
* An `rdp_connect` or `rdp_input` rule matches in any case, so `*prod*` refuses `DB-PROD-1`. A host written in another case passed a deny rule
* A remote desktop connection is not made when its control refuses the port, the certificate warning, or turning off drive, printer, port and smart card sharing. It went on without them
* A terminal you open or reconnect in the SSH panel does not become the model's default. The model's next command with no terminal named went to it
* An SSH server that never starts the terminal or the shell is let go after the connect timeout. The connect waited for good, and closing the terminal left the connection open
* A host name `known_hosts` reads as a pattern or a list (`*`, `?`, `!`, `,`) is not recorded there. A key accepted for it covered other hosts
* `ssh` `connect` with a bare IPv6 address and a `port` goes to that port. The port was read as part of the address
* A turn in a task's session that the task manager did not start is not offered `ssh`. Nothing ended the terminals it opened
* A review's verdict and a stage's answer are read from the call that ran when a server reuses tool call ids (`call_0` in every reply). A Verdict cut off by the output limit approved the work after an earlier `read_file` under the same id, and a stage stayed unanswered after a refused Answer
* Resuming after an update that did not start leaves a scheduled run still going alone. It was recorded failed, counted, and finished again when it ended
* An orchestration unit that runs out of its time is recorded failed. It was recorded cancelled
* `/mcps off a` hides server `a`'s own tools when another server is named `a__b`. A tool of `a` whose name starts `b__` stayed on
* An SSE MCP server reconnected by a tool call stays connected after the call. It was dialled again on every call
* With the terminal the model used last removed, its default is the newest terminal it opened, not a newer one you opened
* A failed answer to the model's question in the TUI does not bring back a question already settled
* The TUI draws an emoji's joiners and variation selectors as part of the emoji in reasoning, tool lines and sent lines, and escapes a pasted picker filter
* "Load the whole conversation" in the Web UI gives prompt recall the earlier prompts
* A conversation on screen deleted in another window while this page deletes another one moves the page on
* The Web UI puts the undone prompt back only after a `/rewind` the daemon read as one
* A `"*"` rule matches `apps_input`, `rdp_connect`, `rdp_input` and `powershell` subjects in any case, as their own keys do

## v0.201.0

The desktop window can serve other devices: a browser elsewhere opens the same daemon and conversations the window shows.

**Added**

* `window_listen` in `~/.localcode/config.json`, for example `"0.0.0.0:4096"`: the desktop window serves its page at that address, and a browser on another device opens it. Read from your own config file only, never from a project's. An address that cannot be bound keeps the window on an error screen. See [Serving other devices from the window](USAGE.md#serving-other-devices-from-the-window)
* `--listen` with `--gui` sets the window's address too, and wins over `window_listen`. The window ignored it

**Changed**

* A desktop window that serves beyond this computer offers no install button or `/update`, folder picker or reveal, apps on this computer, or remote desktops, as `--listen` already did for the other modes. The daemon a startup update starts behind the window follows the same rules

**Fixed**

* `default_workspace` expands `{env:NAME}`, as every other string value in the config file does. It took the placeholder as a path

## v0.200.0

On macOS the `localcode` command and the Dock app are one install, and one update updates both.

**Changed**

* macOS: the installation script installs `LocalCode.app` (in `/Applications`, or `~/Applications` when `/Applications` is not writable) and makes `~/.local/bin/localcode` a link to the program inside it. It installed a separate binary, and the `.app` was a download of its own. See [Install on macOS](INSTALL.md#install-on-macos)
* macOS: `LocalCode.app` from a release opens the desktop window. It opened Terminal and ran the terminal client in it; the window was a source build
* macOS: the release binary has the desktop window in it. Run as `localcode` it is the terminal client, as before; the app's launcher passes `--gui`
* macOS: an update from the command or the window replaces the binary inside `LocalCode.app`, through the link. It downloaded the app archive and left installing it to you
* `--gui` is on by default only for a program named `localcode-gui` or `localcode-gui.exe`. It was on for every build with the window
* The installation script refuses to run as root on macOS, and `--uninstall` removes `LocalCode.app` too. `--version` naming a release before 0.200.0 installs the command alone, as those releases did
* The macOS archives carry no `._` files or extended attributes. GNU tar warned about each one on extraction
* The macOS binary runs on macOS 12 and later, on Apple Silicon and Intel. The Apple Silicon half of earlier releases named the macOS version of the Mac that built it as its minimum
* `make dist-mac` builds on a Mac only, with Xcode Command Line Tools. `make dist-mac-gui` is gone

## v0.199.0

A mistake in config.json is reported with the file, the line, the column and what is wrong there.

**Added**

* Every config error starts with `path:line:column`, which an editor or a terminal opens at that place: a syntax mistake, a value of the wrong kind, a value the checks refuse, an `{env:NAME}` that is not set, and what the opencode reader refuses. A missing comma said `invalid character '"' after object key:value pair`, with no line. See [When the file has a mistake](USAGE.md#when-the-file-has-a-mistake)
* A syntax mistake is said in words about the mistake: a missing `,` at the end of the value it belongs after, a key without quotes, single or typographic quotes, a string that runs onto the next line, a Windows path's backslash, a `/*` with no `*/`, a byte order mark
* A value of the wrong kind is named by its key path and what it takes: `providers.local.max_concurrent_tasks is a string; it takes a whole number`. The message named a Go type
* A problem in a merged configuration is reported in the file that supplied the value: the project file when its entry is the one used, the global file otherwise
* A key localcode does not read is noted at its line, with the key it most likely meant: `"defualt_profile" is not a key localcode reads, so it is ignored; did you mean "default_profile"?`. It was ignored without a word. Keys that start with `//`, `$schema`, and keys in a file listed under `include` are not noted

**Changed**

* Every value of the wrong kind, and every problem the checks find, is reported in one run, one per line, in the order of the file, the first 20 listed and the rest counted. Only the first was reported, so each one cost a restart to find
* A key written twice in one object stops startup, naming both lines. Only the last was read, so under `permission` a `deny` written first was lost. Keys that start with `//` may repeat
* Content after the closing `}` of config.json, such as a stray `}` or a second object, stops startup at its line. It was dropped without a word
* A provider whose `type` is written and unknown is reported at its line when the file is read, with the three types there are. It stopped startup before too, when the providers were built, with no line
* A message about an MCP server's `url` no longer quotes the url or a part of it, which can hold a token: `url must be http or https (it is "ftp")`, `url is not a URL`

## v0.198.0

The Web UI draws the formulas in a model's reply, everything Temml documents as supported, instead of showing their LaTeX.

**Added**

* Web UI and desktop window: a formula written in TeX is drawn as MathML. `\(...\)` and `$...$` are inline; `\[...\]`, `$$...$$`, and an environment such as `align` or `equation` at the start of a line are display blocks. A reply showed `\[ \sum_{i=1}^{n} i = \frac{n(n+1)}{2} \]` as typed. A `$$` pair around words only, such as the shell's `echo $$; echo $$`, three dollars, such as the price tier `$$$`, and a citation marker such as `\[1\]` stay text
* What a formula may contain is what Temml documents as supported, with Temml's default options: its symbols, alphabets, accents, sizes, colours, spacing, annotations such as `\cancel` and `\colorbox`, the matrix, `array`, `cases`, alignment and `CD` environments with rules between rows and columns, macros (`\def`, `\newcommand`, `\let` and the rest), and the `braket`, `physics` and `mhchem` commands
* The formulas of one reply are one document: a `\gdef` macro reaches the formulas after it, equations are numbered through the reply, and `\ref` and `\eqref` find a `\label` in any of them
* A formula the renderer cannot read, such as one with unbalanced braces or a macro that expands without end, or one past a [size limit](USAGE.md#model-output-renders-as-markdown), is shown as written, with no markdown applied inside it. A command it does not know is shown by name in red inside the drawn formula. So are `\href`, `\url`, `\includegraphics`, `\class`, `\id`, `\style` and `\data`, as Temml shows them without `trust`

**Changed**

* A `$` span is a formula under Pandoc's rules: it opens on a `$` with no space after it, closes on the next `$` on the line with no space before it and no digit after it, and holds a LaTeX command. `$5 and $10` and `$PATH:$HOME` stay text. A span of symbols only, such as `$\rightarrow$`, still shows as the character
* Find in the conversation: a match inside a formula marks the whole formula. Marking one character of it split the formula's layout
* The gate splits its five slowest Go test packages into several `go test` processes on a machine with 8 or more cores, and runs the Web UI suite once instead of three times. The whole gate went from 215s to 144s and 154s on an Apple M5. `CHECK_SHARDS=off` runs it as before

## v0.197.0

Tab switches the agent only from the prompt box, and the model is told when the agent changed.

**Changed**

* Web UI and desktop window: **Tab** and **Shift+Tab** switch the agent only with the focus in the prompt box. In the browser panel a Tab went to the page and also switched the agent, so moving between a login form's fields walked the conversation through the agents, to ones without the browser tool
* The first message after an agent switch tells the model which agent it now runs as and lists its tools. A model read an earlier tool error from another agent over the tools it was offered, and kept saying the browser tool was gone after the switch back. The transcript shows the message as typed; `model_text` in `message.user` carries what the model was sent

## v0.196.0

Every model's reasoning folds by default, not only a Muse model's.

**Changed**

* `fold_thinking` on a profile defaults to `true`: every model's reasoning is drawn as the labelled block that folds when the answer starts, and logged so a reload draws it again. `false` keeps a profile's reasoning open, for any model. The rule by model name (`muse`) no longer decides it
* Settings window: the Reasoning switch moves from the "Muse models only" group to "Every model". Its note names the profiles that set `"fold_thinking": false`
* `GET /api/settings`: `open_profiles` (the profiles whose own `fold_thinking` is `false`) replaces `fold_profiles`

## v0.195.0

A profile folds its model's reasoning whatever the model is called, and an opened block shows the reasoning formatted.

**Added**

* `fold_thinking` on a profile: `true` folds that profile's reasoning as a Muse model's is folded, for a model whose id does not say its family, such as one a gateway serves under an alias. `false` keeps a Muse model's reasoning open. Unset keeps the rule by name. The daemon-wide `fold_thinking` stays the switch for all of them
* `fold_profiles` in `GET /api/settings`: the profiles whose reasoning the switch folds. The settings window's Reasoning note names a profile whose own setting moves it in or out

**Changed**

* Web UI and desktop window: a folding reasoning block draws its text as markdown, as the answer is drawn. Lists, headings, tables and code in the reasoning showed as their symbols

## v0.194.1

A conversation stopped after the model's reasoning and before its answer goes on working.

**Fixed**

* A stop pressed after "Thought for" and before the answer no longer leaves a conversation that every request refuses. The reply held reasoning alone, which is not sent back on a later turn, and Bedrock refused the message left without content: "The content field in the Message object at messages.1 is empty", on each retry and on `/compact`. That reply is now left out of what the model is sent, as a restart already left it out

## v0.194.0

The desktop window no longer waits on its daemon before it changes a panel or a group fold.

**Fixed**

* Desktop window: no request the page waits on before a change to a panel width, a conversation's panels or a group fold. The page read the settings file first, with a request that cannot carry a timeout, and a daemon that did not answer held the whole page still. The change now goes to the daemon as a change, and the page draws it at once
* Items another window changed no longer put back by a change made while an earlier one from the same window was on its way, or made when that read had no answer. The daemon makes each change to the file as the file is then, under a lock every window's daemon takes
* A panel shown or hidden in one window no longer undoes the other panels of the same conversation as another window left them
* Desktop window: a panel or a fold changed just before the window closes is no longer kept only in part. Every change one click makes goes to the daemon in one request, which outlives the page
* A folded group renamed in this window no longer opens when another group is folded before the session list comes back

**Changed**

* `PUT /api/window/state`: changes, `{"ops": [...]}`, for a name that holds several items, answered `200` with each such name's value now. A request that leaves every value as it was writes nothing

## v0.193.0

The macOS desktop window answers "+ new" and "+ group" after any number of conversations, and starts in a directory of the person's choosing.

**Fixed**

* macOS window: "+ new", "+ group" and every other request waited with no answer after six conversations had been opened. WebKit goes on loading a browser panel stream the page has dropped, and six of them held every connection the page has to the daemon. The daemon now ends a page's stream when the page opens the next one, and when the panel hides
* A conversation no window shows any more is no longer offered the browser tool because of a stream left open for it

**Added**

* `default_workspace` in config.json: the directory the desktop window starts in, as an absolute path or under `~/`
* `POST /api/browser/release`, and `viewer` and `n` on the browser stream: one stream per page

**Changed**

* A window macOS starts in `/` (the Dock, Finder, a login item) starts in the home directory. Notes an earlier version kept for `/` still become user memory
* The gate runs the dead-code analysis on the macOS build on every host, so a Linux runner checks the same list as a Mac

## v0.192.0

Apps on this computer work on macOS.

**Added**

* macOS backend for apps on this computer: the window list, reading through the Accessibility API, pictures of a window, and pointer and keyboard input, with the same asking, hold and you-come-first rules as on Windows
* macOS refusals: terminals, script runners, System Settings and other system tools, password stores, remote desktops, virtual machines, the Dock, the menu bar, the system's prompts, and an app macOS cannot name
* macOS refused keys: Cmd+Tab, Cmd+Space, Force Quit, lock, log out, pictures of the whole screen, Cmd+V, and a browser's developer tools keys
* Finder asks for every action, as File Explorer does
* Chrome and other browsers but Safari get their accessibility mode turned on while connected, which is when they show their pages to the Accessibility API; the last connection to close, or localcode stopping, turns it off
* Turning apps on asks macOS for the Accessibility permission while it is missing; the first picture asks for Screen Recording
* `apps-macos-e2e.yml`: TextEdit, Terminal, Finder, Chrome and Safari driven on a macos-15 runner

**Changed**

* The settings row for apps shows on macOS while the Accessibility permission is missing, with the switch usable, so turning it on can ask for the permission
* Key rules and the every-action question come from the backend of the system localcode runs on
* Windows: a browser window with more parts than localcode looks through for its pages is refused. It was checked over the pages found
* Windows refuses what macOS refuses: password stores (1Password, Bitwarden, KeePassXC, KeePass), more remote desktops (AnyDesk, TeamViewer, VNC Viewer, the Windows App client), virtual machine windows (VMware, VirtualBox, Hyper-V), and terminals with windows of their own (Alacritty, WezTerm, Hyper, Tabby, Termius, MobaXterm, PuTTY)

## v0.191.1

A page opened in front stays in front when its creation is slow to arrive.

**Fixed**

* Browser panel: a page a click opened in front was listed behind, and the conversation's tab was put back in front over it, when the browser's word of the new page came after the manager had settled the tabs it knew of. The tabs are no longer settled while the window holds a page the manager has not heard of yet (seen on the macOS CI runner under load; reproduced by reading a page's creation 400 ms late)
* macOS: a browser that does not open its debugging port within 3 minutes is sampled for one second before it is stopped, and the error names the file (`localcode-browser-stall-*.txt` in the temporary folder)

**Changed**

* The gate vets the Windows and Linux builds' test files too, so a Windows-only test that does not compile fails here rather than on the Windows runner

## v0.191.0

A conversation's own permission switch wins, repeats outlast a closed laptop, and deleting leaves nothing behind.

**Changed**

* A deleted conversation's dropped files (`~/.localcode/uploads/<id>/`) are removed with it, once no remaining conversation's log mentions its id: a fork, a fork of a fork, an archived conversation, or one a file's path was pasted into keeps them until it is deleted too. They were never removed
* A repeating scheduled task goes on past a run missed while localcode was closed or updating: that run is `missed`, not run late, and the next one is armed. The series ended there. A missed run counts as neither a run nor a failure. A run missed while the conversation was archived still ends the series

**Fixed**

* `/permission-skip-all off` in a conversation asks again with `skip_permissions: true` in config.json, which is only the default; every tool prompt was allowed there. The model's note about running checks follows the conversation's switch too
* Deleting a repeat in the scheduled tasks panel deletes every run transcript it kept, with the tasks those runs started; it deleted only the latest. Refused while a turn runs in one of them
* `rdp` tool: `close` refuses a connection you hold or opened, as `ssh` and `powershell` do
* Update handover on Windows: the old daemon's list of the conversations it still writes is replaced and removed while the new one reads it. A failed last removal left those conversations refused until the old process ended
* Tests: an MCP test that could hang the gate on a FIFO, a restore test that could read a record half written, and a zsh test whose Ctrl+C could come before the command ran

## v0.190.0

Apps on this computer: connect a window on Windows, and the model reads and works in it beside you.

**Added**

* Apps on this computer (Windows): **+ connect app** in the right panel or `/connect-app` lists the windows open on this computer; the one you pick is connected to the conversation, and the model reads it, takes pictures of it, clicks and types in it
* `apps` tool: `list`, `read`, `find`, `text`, `screenshot`, `invoke`, `toggle`, `expand`, `collapse`, `select`, `focus`, `set_value`, `click`, `drag`, `scroll`, `type`, `key`, `wait`
* Reading through UI Automation from pure Go: names, values, roles and rectangles of a window's controls, for text-only models; pictures through PrintWindow for models that see
* Right panel **Apps** section: connected apps with **Hold** and **Disconnect**; a window picker with refusals and warnings; the same picker in the TUI
* `"apps"` in config.json, `/apps [on|off|list|connect|hold|release|disconnect]`, and **Apps on this computer** on the settings window's Tools tab
* `apps_input` permission rule key, matched against `<program> <action> [text]`
* Windows end-to-end test of the backend on Notepad, File Explorer and Edge (`apps-e2e.yml`)

**Safety**

* Only the person connects a window, with a key press or click of theirs in the last 3 seconds; the model has no way to connect one
* Refused windows: localcode's own, terminals and shells, the taskbar and desktop, system tools, programs running at a higher level
* Input checked before every chunk: the window in front, its focus, the point under the pointer, the integrity level; refused keys (Windows-key combinations, Alt+Tab, Ctrl+Alt combinations, pasting the clipboard, developer tools in browsers)
* The person first: no model input for 10 seconds after their own in the app, the front taken only after 3 quiet seconds, an action stopped by their keyboard or mouse, **Hold**
* Browser windows: every visible page's address checked before and after each read and action; localcode's own pages, this computer's addresses, non-web addresses and `browser` deny rules refused
* Questions: the first action in a window asks, with an answer for that connection and no **Always allow**; typing and setting a value ask every time with the text; every action in File Explorer asks
* While an app action settles, the daemon refuses every change but the ones that stop the model, so the model cannot answer its own questions through a window it can see
* Window content returned between markers the model cannot predict, marked as data

## v0.189.2

Copy and paste between the browser panel and everything else.

**Fixed**

* Browser panel: Ctrl+C or Cmd+C (and X) puts the page's selected text on your clipboard, to paste into the prompt box or any program; Ctrl+V or Cmd+V types your clipboard's text into the page. The headless browser kept a clipboard of its own, so a copy stayed inside it and a paste pasted the page's own last copy
* `GET /api/sessions/{id}/browser/selection`: the text selected in the page, the selected part of a focused text box, never a password field

## v0.189.1

The header's panel toggles show which panels are open.

**Changed**

* Panel toggles: drawn in blue, icon and outline, while their panel is on screen, and grey while it is hidden; right from the page's first frame, for the session panel, the right panel and the browser, SSH, PowerShell and remote desktop panels

## v0.189.0

Move the translation balloon with the mouse, a user manual rewritten to be scanned, and four fixes the rewrite turned up.

**Added**

* Translation balloon: dragged by its title row, held inside the window, and left where it was put for that translation
* docs/USAGE.md: a quick reference, a table of useful features, a command reference, key tables per client, annotated screenshots of the main window, the permission dialogs, the status bar, the settings tabs, the schedule dialog and the find bar, nine flow diagrams, and a table of the files and environment variables localcode uses

**Changed**

* docs/USAGE.md: tables and folded detail in place of prose throughout; wrong and stale statements corrected against the code
* config.example.json: rule lists read with the last matching rule winning, `/config` switches that are not saved, the hook block contract, `xhigh`, MCP server `enabled`, `timeout` and `cwd`

**Fixed**

* Agent list: `general-purpose` offered, and switched back to, when config.json declares other agents and not it
* Permission rules: an `mcp__` key with `*` or `?` decides the MCP tools it matches; it was accepted and ignored
* Scheduling: a clock with a leading zero (`09:00`, `09시`) read as the 24-hour clock; `every day at 09:00` booked in the afternoon ran at 21:00
* Auto delegation: a block with no agent starts and delegates nothing; "(no agent chosen)" in the panel, or `/auto-delegate on` with no block, stopped the next start

## v0.188.1

The remote desktop panel shows the remote desktop. It was black in the desktop window once signed in.

**Fixed**

* Remote desktop panel: the remote desktop on the screen and in the model's screenshots; WebView2's window drew the panel's empty background over Windows' Remote Desktop control
* `rdp-e2e`: the panel in the real desktop window, checked on the screen and in the control's own picture, with a real click and keys of the person's reaching the remote session; the native host's test has a page window drawing under the control all the while

## v0.188.0

Translate from the right-click menu in the macOS desktop window.

**Added**

* Translate on macOS: "Translate to *language*" in the desktop window's right-click menu, after Copy, whenever text is selected: a reply, the prompt box, a dialog
* `gui-macos-e2e`: Translate chosen with a real mouse in the conversation and the prompt box, and a right-click in a WKWebView of the test's own
* `gui-menu-e2e`: a selection inside a text box, the prompt box's case, besides one in the page

## v0.187.0

Translate what you select, from the right-click menu, open HTML files on your computer in the browser panel, session cards dated by their last activity, and snapshots removed after 30 days.

**Added**

* Translate: "Translate to *language*" in the desktop window's right-click menu on Windows, after Copy, whenever text is selected; Translate in the SSH and PowerShell panels' right-click menu
* Translation balloon under or over the selection: drawn as the model writes, with Copy, the agent and model, and a mark for a translation cut short
* Translate settings on the settings window's Tools tab: the agent whose model translates, and the one language every translation is into; `"translate": {"agent", "target"}` in config.json, English until set
* `POST /api/translate` (an NDJSON stream) and `POST /api/settings/translate`; `translate_agent` and `translate_target` in `GET /api/settings`
* File pages in the browser panel: a `file://` address or a full path, from the address bar or the model's `navigate`
* `gui-menu-e2e` workflow: a real right-click in a WebView2 window on Windows, the Translate item chosen from the menu WebView2 draws
* Snapshot retention: browser and remote desktop snapshots older than `snapshot_max_age_days` (30 unless set) removed at start and daily, and a note in the conversation where each one was
* `last_active_at` on each session in `GET /api/sessions` and in `session.activity`

**Changed**

* Session panel: each card's time is the last activity (a message sent, a turn ended), not the creation time; the TUI's session lists likewise
* Browser: a file page loads files only from the conversation's workspace and, for the page showing an opened file, that file's folder; every other file request is failed
* Browser: the model's `navigate` to a file, and its actions on a file page it did not open, ask the `read_file` question for that path; a `read_file` deny rule keeps a file out of the browser

## v0.186.0

Remote desktops in the desktop window on Windows: the model and you work in other Windows computers through Windows' own Remote Desktop client, in a panel of their own.

**Added**

* Remote desktop panel: a column after the PowerShell panel in the desktop window on Windows, a tab per connection, with a connect form, Hold and Reconnect; the desktop is Windows' Remote Desktop control laid over the panel
* `rdp` tool: connect, list, screenshot, click, drag, move, scroll, type, key, wait and close, in the connection the panel has on screen
* Permission keys `rdp_connect` (matched against `user@computer:port`) and `rdp_input` (matched against `computer:port`)
* "Remote desktop" switch on the settings window's Tools tab, `/rdp [on|off]`, and `"rdp"` in config.json; off unless set
* Sign-in through Windows' own dialogs: the password prompt, which can save it in Credential Manager, and the warning for a certificate Windows cannot verify
* Remote desktop size that follows the panel, at the window's display scale
* Connections kept through `/update`: the newer localcode behind the window reaches the window's own connections
* `rdp-e2e` workflow: Windows' client hosted as the window hosts it, signed in through Windows' dialogs to the runner's own Remote Desktop server, with every key and click read back from the remote session

## v0.185.2

A scheduled task's windows read like a background task's, and the instructions in both are set at the size of the replies.

**Changed**

* Scheduled task details (double-click a row): the task window's shape, with the prompt rendered as markdown in a box that scrolls
* Scheduled run window: titled by the task's name or its prompt's first line, on one line, instead of the whole prompt
* Task window and scheduled task windows: instructions in the replies' face and size

## v0.185.1

Compaction works on Bedrock for a conversation that has called a tool.

**Fixed**

* Bedrock: compaction of a conversation with tool calls in it, automatic or `/compact`, refused with a 400 ("The toolConfig field must be defined"); the calls and their results now go to the summarizing call as text
* Anthropic API: the same change for any request that offers no tools, which that API refuses on the same rule

## v0.185.0

SSH connections and browser tabs come back after a restart, the terminal panels copy and paste like a terminal, and a background task's instructions read as markdown.

**Added**

* SSH restore: when localcode starts again, each conversation's SSH connections opened again under their terminal ids, each in the directory its shell was in; on by default, `"ssh_restore": false` to turn it off
* Browser restore: each conversation's tabs opened again, in their order and with the same one in front, when a desktop window shows the conversation's browser panel; on by default, `"browser_restore": false` to turn it off
* "Restore SSH after a restart" and "Restore tabs after a restart" switches on the settings window's Tools tab, and `/ssh restore [on|off]` and `/browser restore [on|off]`
* bash and zsh report their working directory to localcode as it changes, in an invisible mark beside the end-of-command mark
* The model told in `list` and `read` that a terminal was reconnected after a restart, as a new shell, and whether it got back to its directory; the SSH panel's status line says so too
* `/update` with SSH connections open says they are opened again after the update
* Web UI: a background task's instructions rendered as markdown, in a box with an always-drawn scrollbar, at most a third of the window
* SSH and PowerShell panels: selected text copied as it is selected; Copy and Paste in a right-click menu; a middle click and a Paste button that paste; copied text without each row's trailing blanks
* Desktop window: the terminal panels read and write the system clipboard themselves, for the window's own pages only

**Fixed**

* macOS window: the Edit menu on the menu bar, where its items had been drawn under the program's name, so Edit > Copy and Edit > Paste were not there to choose

**Changed**

* SSH and PowerShell panels: the copy and paste keys read by their place on the keyboard as well as by what they type, where the key types no Latin letter

* What a restart restores kept current in `~/.localcode/restore` while localcode runs, so a crash or a quit that runs nothing still leaves it
* An update hands its SSH connections and browser tabs to the new version once its turns have finished

## v0.184.0

Identical permission requests take one answer, a replaced file shows what changed, and the terminal can find a word in the conversation.

**Added**

* Identical permission requests waiting at once answered together: upper-case keys in the TUI, a check box in the Web UI, each request answered by its own id
* `write_file` diff for a file it replaced, in both clients: the file's old text recorded beside the result (text up to 64 KiB, never sent to the model) and the two files matched line by line
* TUI: **Ctrl+F** finds a word in the conversation, newest match first, every match marked
* Web UI: a bar beside the context percentage in the status line
* `/reset-mcp <server>`: one MCP server reconnected with the configuration it is running, its tools replaced, the others left connected; a **retry** button on each degraded or disconnected row of the Web UI's MCP panel

**Fixed**

* TUI: a diff row's control characters drawn as escapes, so a file's text never acts on the terminal
* Diffs: no row drawn for the line end after a file's last line, or for an empty file
* MCP: a call in flight during `/reset-mcp` no longer reconnects into the stopped servers, leaving a session nothing stops
* MCP: the stopped servers' last status no longer reaching clients after `/reset-mcp`, where it stayed until the next change
* MCP: a late call failure, health check or reconnect no longer darkens a server a newer session has brought back

**Changed**

* `docs/IMPROVEMENTS.md` summary brought up to date: items 64 and 67 closed in v0.182.0, item 36 closed, child sessions kept with no cleanup policy by decision

## v0.183.0

The terminal draws a reply's markdown from a parser: tables are boxes, and a line with a link after bold text is no longer broken.

**Added**

* TUI: markdown tables drawn as boxes, cells wrapped to the window, and one row at a time where the columns cannot fit
* TUI: strikethrough, task-list boxes, hard line breaks and backslash escapes in replies

**Fixed**

* TUI: a reply line with bold, italic or code before a link drawn as escape codes and letters
* TUI: the blank lines between headings, paragraphs and lists kept
* TUI: `2 * 3 * 4` no longer italicised, and a style inside another no longer cancelling the outer one
* TUI: a control character in a reply dropped instead of reaching the terminal
* TUI: a string in a code block ending in a backslash, as a reply streams, no longer read past the end of the code (a stray NUL drawn after it)

## v0.182.1

A command's output is no longer cut short and the command killed when it prints more than one read of its pipe.

**Fixed**

* The `bash` tool and `!` keeping only the first one or two reads of a command's output (32 KiB on macOS and Linux, as little as 4 KiB on Windows) and killing the command with a broken pipe, since v0.104.0; output up to the 4 MiB cap now kept whole

## v0.182.0

A write is refused on a file that changed since the model read it, an update is undone when its new version does not start, and a config file is written back in its own order.

**Added**

* `write_file` and `edit` refused on a file changed since the conversation last read or wrote it, by the person, another conversation or a command, with the model told to read it again; a formatter's change after the model's own write counted as seen
* An update undone when its new version does not start serving, wherever a handoff waits for it (`/update` in the terminal and the window, the startup update on Windows, the window's startup update everywhere): the replaced binary put back, and the version passed over by later startup updates
* `update-e2e.yml`: the startup update run end to end on ubuntu, macOS and Windows runners from releases served through `update_url`, with an update that does not start on Windows
* `gui-macos-e2e.yml`: the macOS desktop window driven with a real mouse on a CI runner, a link in a reply opened in the system browser and a card and a group dragged, run by hand
* `TestTheWebUIRunsInARealBrowser`: the page the daemon serves, loaded in a real Chrome or Edge, one prompt sent and the reply read as drawn, failing on any page error, failed load or refused request
* The SSH terminal's four known limits listed in USAGE

**Fixed**

* Web UI: a prompt sent before the page had opened its conversation kept in the box and sent once it opens, where it went to `/api/sessions/null/messages` and was lost; text typed in that moment kept in the box
* A config file with no comments written back in its own key order and formatting, with only the changed value replaced; entries inside `mcp_servers` and `permission` kept in their order

## v0.181.0

The daemon refuses requests a web page could make, and a question a stopped daemon left open is no longer shown again when the conversation is opened or its client reconnects.

**Fixed**

* A permission question or a model question left open by a stopped daemon shown on every open of the conversation and of its forks, in the TUI, the Web UI and the task window
* A question shown live when its localcode stopped kept on screen after the client reconnected to the next one, in the TUI, the Web UI and the task window
* TUI: a model question kept across a switch to another conversation, where the next Enter was sent as its answer and refused
* A background task's permission question left unresolved in its conversation when the task's own log could not be written
* Web UI: an answer to a model question that failed to reach the daemon not putting the question back, so the next message went to the model as a prompt
* A model question a stopped daemon left open kept after the next turn in the conversation ended or asked a question of its own, in the TUI and the Web UI
* Web UI: stopping a conversation's turn taking a background task's mirrored permission question off screen while the task still waited on it
* A question from a turn that began as the turn before it was ending taken off screen by that earlier turn's end: a model question in the TUI and the Web UI, a permission question in the Web UI
* A prompt sent as a turn was being stopped marked "not sent" when localcode started the next turn for it and the model answered it, in the TUI and the Web UI
* A stop replayed after a reconnect marking prompts sent after it as "not sent", in the TUI and the Web UI
* A prompt's "sent" line taken away by an earlier message with the same words, replayed after a reconnect once localcode had answered the send, in the TUI and the Web UI
* A stop that landed as a turn was ending dropping the prompts sent into it under `turn.done`, so no client marked them "not sent"
* Web UI: a prompt refused as busy while a stop was on its way marked "not sent", and then sent from the page's queue anyway
* Web UI: a prompt Esc took out of the page's queue left drawn as sent when no turn was running
* A prompt refused as busy after a switch to another conversation sent to that conversation, in the TUI and the Web UI
* A prompt still queued when another conversation was opened dropped without a word, in the TUI and the Web UI
* Requests a web page could make answered by the daemon: another site's form or fetch, a page on another port, a page on a name pointed at this machine; now `403` on every route and on the desktop window's folder picker
* Another site's `<img>` of the browser frame stream, in a browser without Fetch Metadata, offering the model the browser tool
* A crash while session metadata or the group list was written able to drop a conversation from the list, and a reorder that failed partway left half written on disk
* The summarization request on a small window asking for 4096 tokens beside the system prompt, refused on every attempt
* A failed automatic compaction sent again at the top of every turn, billed, with nothing in the transcript
* A summary that came back empty counted nowhere in `/usage`, `/usage all`, the usage window or `localcode run`
* The context measure, `/context` and the cut-off notice reading a count of the previous agent's system prompt and tools after a switch, or of the first model's after a fallback
* Reasoning that is not sent back counted in the context measure, the gauge, the cut-off notice and the tokens-left line the model is given
* The debate let-go test failing on a loaded Windows runner

**Added**

* `seq` in the `202` for a message: the log's last seq when the daemon took it
* `measured_system`, `measured_tools` and `carried_output_tokens` on the `usage` event
* `ReasoningTokens` from `completion_tokens_details` on OpenAI-compatible servers

## v0.180.11

A window draws no setting older than the one it shows: the daemon numbers each change of a daemon-wide setting.

**Fixed**

* The settings window and the delegation panel no longer losing a "not saved" warning to a late announcement of their own earlier change
* An answer to a setting change that arrives after a later change made elsewhere no longer drawn over it
* A delegation agent and patterns chosen in another window drawn in the delegation panel
* Daemon-wide settings numbered: `seq` and `epoch` in `settings.changed`, in each setting route's answer and in `GET /api/settings`

**Tests**

* `TestAStartClosesTheBrowserAnEarlierRunLeft` checks that the second start works and that the earlier browser stops answering on its debugging port, not that its process exits within 10 seconds: on a loaded macOS runner the system took up to 107 seconds to end a browser that had already closed

## v0.180.10

The permissions window's switches and forget buttons go one change at a time, each for the conversation it was made in.

**Fixed**

* The four switches and the forget buttons in the Web UI's permissions window sent one change at a time, so the answer to an earlier change is no longer drawn over the answer to a later one
* A switch or forget answered after the conversation was switched kept out of the conversation now open: its snapshot is not drawn there and its failure is not said there
* A switch failure cleared when a later change of the same switch is taken

## v0.180.9

A permission question shows what it asks about: all of the text, with nothing a screen would act on rather than draw, and its keys on any terminal of nine rows or more.

**Fixed**

* A permission question that showed only the first line of the prompt a `Schedule` call books or the task a `Debate` is given, and 600 bytes of a `memory_save` note: the whole text, up to 8,000 characters, and a count of what is left out past that
* Control characters, bidirectional and zero-width marks and other default-ignorable characters in a permission question, its directory, workspace and rule shown as escapes (`\r`, `\x1b`, `\u202e`), so a terminal or a browser draws nothing the text does not show
* A question with a line break or wider than 80 columns written whole into the TUI's transcript, with its start, a note saying where the rest is and its keys in the permission line, which wraps to the terminal and takes the rows it needs from the transcript and the prompt box, so its keys, drawn last, stay on any terminal of nine rows or more; the Web UI keeping its line breaks and wrapping
* The line a `memory_save` note is listed under in `MEMORY.md` shown in its permission question with the note

## v0.180.8

A scheduled prompt says whose it is: the run names a prompt the model booked as its task, the list marks it, and the reply to a `!` booking says it runs in the shell.

**Changed**

* A prompt the model booked named in its scheduled run's manifest (`/context all`, the turn log) as a task handed down, `child.input.<agent>` with trust `delegated`; a prompt you booked is not
* `/show-scheduled-task` marking a booking the model made `(booked by the model)`

**Fixed**

* The `/schedule` reply to a `!` booking, which promised the conversation's permission settings: a `!` line runs in the shell with no rule asked, and the reply now says so, with `!!` to book the text instead

## v0.180.7

An SSH or PowerShell terminal no longer takes text you typed while a command ran for part of the prompt.

**Fixed**

* Output drawn after that text, ending as the text does (`step 1` after `rm -rf 1`), no longer read as the text: once you erased that end, `run` was typed onto the rest
* A prompt ending in a character the terminal draws in one cell with the text's first (a flag's first half, a Hangul syllable before a final consonant) keeping the line yours the same way

## v0.180.6

A conversation taken over by an in-place update keeps what the previous localcode wrote and answered while it finished.

**Fixed**

* A message sent while an in-place update re-read its conversation starting a turn without the conversation before it, or answered 404
* A booking made during an in-place update never listed or run, and one cancelled then still armed
* An "allow for this session" answered during an in-place update asked again after it

## v0.180.5

An SSH or PowerShell terminal no longer types a `run` onto what you typed while the command before it ran.

**Fixed**

* What you type while a command runs, and do not send, counted on the next prompt's line where the shell puts it: `run` no longer typed onto it (`echo typedecho hi`)
* That text yours on the line until you erase it, send it or press Ctrl+C, and the line empty again once it is erased
* Text the command read (`q` to a pager, a key to a question) leaving the line empty
* A key that is not text, typed while a command ran, keeping the line yours until your Enter or Ctrl+C: the screen cannot say what the shell made of it, and Escape left for the shell took the first character of the `run`
* Text with a character no shell draws as typed (a zero-width space, a combining accent), or one drawn in the cell before it (an emoji's skin tone), keeping the line yours the same way
* A paste of nothing but control characters sending nothing: its bracketed paste marks alone were sent, and bash 3.2 drew them (`0~1~`)

## v0.180.4

Closing the browser on Windows leaves its profile free for the next start.

**Fixed**

* A browser killed on closing is waited for until it has exited (up to 30 seconds), so the next start or a profile import finds its profile free on Windows

## v0.180.3

A browser slow to start finishes starting.

**Fixed**

* A browser slow to start no longer stopped after 30 seconds and started again at the next click: the start runs up to 3 minutes, and a request that cannot wait for it is told the browser is still starting

## v0.180.2

The browser panel's page as tall as the panel.

**Changed**

* The page in the browser panel as tall as the panel below its address bar, following the window and the panel as they are resized, from 320 to 2,560 pixels; still 1280 pixels wide
* A conversation's new tabs, and a tab a link opens, at its panel's height
* The `browser` tool's description, its click bounds and its screenshots at the page's height
* `POST /api/sessions/{id}/browser/size`: the panel's room for the page

## v0.180.1

A background task's window shows its replies as markdown, set apart from the workings around them, with its result marked.

**Changed**

* A task's replies in its window rendered as markdown, as in the conversation: headings, lists, code blocks and tables
* Each reply a block of its own in the reading face, and the instructions, tool calls and status lines in a smaller, muted voice
* The last reply of a completed task marked **Result**
* Tool calls in the task window folded to one line until clicked, as in the conversation: they showed their whole input and output

## v0.180.0

PowerShell terminals on Windows that the model works in and you share, and the settings window's switches regrouped into four tabs.

**Added**

* PowerShell panel on Windows: terminals on this computer, beside the SSH panel in the desktop window and the Web UI, that the model opens and works in through the `powershell` tool and you type in too
* Each PowerShell command's output and exit status, read off the screen, on Windows PowerShell 5.1 and PowerShell 7
* `powershell` and `powershell_path` in config.json, `/powershell`, and a PowerShell switch on the settings window's Tools tab, shown only on Windows
* `powershell` and `powershell_input` permission keys
* Deny rules for `powershell` matched against a line as PowerShell reads it, and a line that is more than one plain command asked about under `skip_permissions` while a deny rule is set

**Changed**

* Settings window: four tabs (Tools, Behavior, Appearance, Updates) in place of Agents, Turns, Muse, Updates and Typography, with every setting kept
* Each switch as one row: its name, one line on what it reaches, and the switch on the right, with a note only where the switch alone cannot say it
* Muse switches grouped under Behavior, apart from the switches for every model

**Fixed**

* The model's `ctrl+c`, `ctrl+\` or `ctrl+z` to a running command no longer counted as text typed ahead, which left the next `run` refused
* A "for this session" grant in an SSH terminal whose shell is not bash or zsh no longer covers a line that shell runs as two commands (`echo a\;rm x`)
* The refusal for a held terminal no longer names the SSH panel
* A settings switch whose save failed shown as the daemon has it, when another window moved it while the request was out: Browser, SSH, Smart Agent, Orchestration and the model-run commands switch showed the opposite
* The SSH switch held while its request is out: the daemon's announcement opened it again
* A list of open SSH connections that arrived after the switch went off no longer drawn under it
* The Reasoning switch's refusal told once, not kept after the switch was moved elsewhere or the window reopened

## v0.179.3

An SSH terminal no longer takes text typed after Ctrl+C as gone, nor a slow prompt or a slow answer to Ctrl+C as text left on the command line.

**Fixed**

* Keys the model presses after its own `ctrl+c` counted as on the command line: `key` with `ctrl+c r m` no longer leaves `rm` for the next `run` to be typed onto
* The same for anything typed after a Ctrl+C, the model's text and yours, whoever pressed the key and however late the prompt it brings arrives
* Your Ctrl+C taken as clearing the line when the prompt it brings arrives, as the model's is: no longer at the key, which a shell with `stty intr undef` reads as a character
* A pasted line end counted as the shell reads it: sent where a paste is typing (bash 3.2), with what follows it on the next line, and kept on the line where the paste is bracketed
* `run` refused on the alternate screen a killed full-screen program left on, where the terminal does not follow the command line
* A line you typed on no longer read as empty where the screen cannot say: at a prompt that leaves nothing on its row, with a line break in the line, and after a smaller terminal cut the text off
* The model's `ctrl+c` no longer refused on its own text, on a line you had typed on and erased
* The model's `run` waiting for a prompt that takes a while to draw (a prompt command, a status line from git), up to 2 seconds of nothing drawn: on bash without `PS0` the output no longer carries the prompt and the command's own echo
* A line you typed on and erased after such a prompt no longer read as yours until your Enter or Ctrl+C
* `run` after a Ctrl+C waiting up to 10 seconds for the prompt that answers it, up from 2: no longer refused on a slow remote for text the shell had dropped
* The refusal saying so when no prompt followed the model's `ctrl+c`

## v0.179.2

A setting the daemon applied and could not save is shown as applied, with a warning, in the four places that called it not changed.

**Fixed**

* The keep-going box and the repeat guard in the settings window no longer put back and marked "Not changed" when the daemon applied the change and could not write `config.json`: the applied value shown, with the warning that it lasts only until the daemon restarts
* That warning kept under each of the two until it is saved, or until the setting is moved from another window or with `/keep-going` or `/repeat-limit`
* The auto-delegation panel showing the switch, agent and patterns the daemon is running after a save that failed, with one warning for the switch and one for the agent and patterns
* The rules in the permissions window listing a rule that was added, and not one that was removed, after a save that failed, with each such rule named in a warning until it is saved
* A control in the auto-delegation panel put back to what the daemon has when the daemon refuses the change
* Changes made one after the other in the auto-delegation panel and the rules list sent one at a time: the older value no longer left on screen, a rule no longer missing or listed out of order, and the second of two patterns added quickly no longer dropping the first
* The repeat guard's number held while a change to it is being sent
* The permissions window naming each switch that could not be changed, where a second one replaced the first
* An auto-delegation switch sent with an agent or patterns that could not be saved now applied, and announced to every window

**Changed**

* `POST /api/settings/keep-going`, `repeat-limit` and `auto-delegate`, and `POST /api/permissions/skip`, `rules` and `rules/remove`, answer `200` with the value, `"applied": true`, `"persisted"` and an `"error"` when not saved, where they answered `204`, and `500` for a save that failed

## v0.179.1

Two desktop windows open at once no longer undo each other's panel and group changes.

**Fixed**

* A conversation's panels changed in one desktop window no longer putting back what a second open window saved for another conversation
* The same for one panel's width against another's, and one group's fold against another's
* A conversation opened in a second window shown with the panels the first window left it
* The conversation forgotten at the limit of 200 now the oldest in the file
* A conversation deleted in one window forgotten in the file when another window had saved its panels
* A folded group renamed in one window kept folded when another window had folded it
* The fold another window makes for a group not in this window's list left alone
* With browser storage that refuses writes, a change in the desktop window still written to the file whole

## v0.179.0

Settings made in the desktop window are still there after it is closed and opened again.

**Fixed**

* The desktop window's typography, zoom, panel widths, shown panels, folded groups and archive section kept in `~/.localcode/window-state.json`, written as each is changed and read back before the page draws
* Those settings no longer back at their defaults when the window comes up on another port: another program on the last one, a port Windows reserved at boot, or a second window open
* The same settings kept when the program runs under another file name
* What the window's own storage already holds copied into that file on the first start
* A key added to a `config.json` that has comments, at the end of the object with every comment left where it was: a switch turned on in the settings window no longer off again after a restart
* The repeat guard on the settings window's Turns tab drawn when the window opens: no longer shown unticked and empty after a restart or a reload, whatever was saved
* The settings window drawn again when the daemon's settings arrive, if it was opened before they did
* The warning that a switch was applied and not saved to `config.json` kept under the switch until it is saved: no longer erased when another setting changes

**Added**

* `GET /api/window/state` and `PUT /api/window/state`, which the window's page keeps those settings through

## v0.178.0

Each conversation keeps which panels are shown beside it.

**Added**

* The panels shown right of the conversation (browser, SSH, tasks and MCP) kept for each conversation and put back when it is opened again, after a reload too
* A conversation opened for the first time starting with the panels on screen

**Fixed**

* The room for the browser and SSH panels counted in the page's own pixels: in a zoomed window both were shown where only one fits

## v0.177.1

The SSH panel's screen no longer jumps while you type in a zoomed window.

**Fixed**

* The SSH panel's screen jumping up and back on every second key typed, with the window zoomed above 100% and the cursor on the lower rows: the typing box placed at the cursor in the page's own pixels
* The typing box kept inside the terminal's box and the window: no sideways jump in a panel narrower than the terminal's forty columns, or in a panel partly outside a narrow window
* The room for the SSH panel's scrollbar kept from the start where a scrollbar takes width (Windows, Linux): the last two columns no longer under the bar once lines scroll off

## v0.177.0

The model can open SSH connections and work in them, in terminals shown in an SSH panel of their own that you share with it.

**Added**

* The `ssh` tool: `connect`, `run`, `type`, `key`, `read`, `wait`, `list` and `close`, in terminals that stay connected between turns for as long as the conversation exists
* The SSH panel, in the desktop window and the Web UI: a column after the browser panel with its own header toggle, one tab per terminal, the terminal's screen, typing, copy and paste, Korean input, and `+` to open a connection
* Questions only the person answers, in the panel: host keys (accepted into `~/.localcode/ssh/known_hosts`), passwords, passphrases and one-time codes
* Hold, which keeps the model out of a terminal, its screen and a waiting `run` included, until the person lets go
* Exit statuses and the end of a command from bash and zsh, through a line typed into the shell once, with marks only that terminal knows; history expansion off in that shell
* Commands at a shell's prompt only through `run`: `type` and `key` there take text and line-editing keys
* Permission keys `ssh_connect`, `ssh` and `ssh_input`; remote commands decided as `bash` lines are; host names matched in lower case
* `~/.ssh/config` with `Host`, `Match`, `Include`, `ProxyJump`, `IdentityAgent`, `CertificateFile` and `HostKeyAlias`; `/etc/ssh/ssh_config`; the SSH agent; encrypted keys asked for only when the server accepts them
* The `ssh` setting, `/ssh on|off`, and the settings window's SSH section with every open connection and a Close button for each
* `/update` and the settings window's Install button naming the SSH connections they would close, and updating when asked again within two minutes
* `third_party/vt`, a patched copy of the terminal emulator: wide characters at the right margin, cursors and margins kept on the screen, and repeat and scroll counts bounded

**Fixed**

* A browser panel test reading a tab's address before a page opened behind had reported it

## v0.176.3

A link opened in a tab or a window of its own from the browser panel is one of the conversation's tabs, and a page opened from a popup window covers no other conversation's page.

**Fixed**

* A link on the browser panel opened with the wheel, or with Ctrl, Cmd or Shift held, and Enter on a focused link with one of them held, opening a page that was in no tab strip and could not be closed: the page is a tab of the conversation, behind the tab shown for Ctrl, Cmd or the wheel, and the tab shown with Shift
* The browser panel left on a still picture that took no click after a link was opened in front of the page (Ctrl+Shift+click, Cmd+Shift+click, Shift with the wheel): the page opened is the tab shown
* A page a script opened from a click with Ctrl or Cmd held made the tab shown although the browser had opened it behind and did not draw it: its tab is added behind
* A page that opened a dialog as it loaded, before it was one of the conversation's tabs, standing still until it was closed with no tab made for it: the dialog is answered OK
* Every request of a conversation's page held and let go twice by the deny rules' check, and the handlers of each frame from another site kept after its tab closed
* The browser tool's `key` action refusing `ctrl++` and `ctrl+plus`, and pressing a punctuation key (`ctrl+=`, `ctrl+-`, `ctrl+/`) with no key code for a page to read
* `ctrl+Enter` and `cmd+Enter` from the `key` action typing a line break as well as pressing the key
* Ctrl+Shift or Cmd+Shift with A, C, X or Y carrying an editing command (select all, copy, cut, redo) to the page, from the panel and from the `key` action
* A page opened from a popup window (a link in a sign-in window that opens a new tab, for instance) put in the window of whichever conversation had opened a tab last, where it covered that conversation's page and left its panel on a still picture: such a page gets a window of its own
* On macOS, the browser aborted at start ("the browser exited at once") when another Chrome was starting or quitting at that moment: it is started without the copy of itself Chrome makes at every start, and the message says how the process ended

## v0.176.2

A click or a key on the browser panel reaches the page where it was aimed: the browser's own zoom and shortcuts no longer move, hide or close the page.

**Fixed**

* A click on the browser panel landing away from where it was aimed, and the typing after it reaching no field, when the copied Chrome or Edge profile had pages zoomed, by default or for the site: the profile's zoom is removed at every start, and every page is at 100%
* A key pressed on the browser panel, or by the browser tool's `key` action, running the browser's own shortcut when the page did not use it. On Windows and Linux: F1, Ctrl+T, Ctrl+H, Ctrl+J and Ctrl+U opening a page in front of the conversation's, which left the panel on a still picture; Ctrl+W closing the conversation's tab; Ctrl+plus zooming the page for good, with every click on that site missing from then on. On macOS: Shift alone, Escape, Page Down and the function keys opening the browser's settings in front
* Ctrl+plus, Ctrl+minus, Ctrl+0 and Ctrl with the wheel on the browser panel sent to the page as well as zooming the window: they zoom the window only

## v0.176.1

One conversation waiting on the browser no longer holds up the others' browser work, and archiving a conversation closes its browser tabs.

**Fixed**

* The browser's lock held while waiting on the browser: opening a tab, attaching a tab a link opened, starting the browser or copying the profile kept every other conversation's browser panel, tab switches and browser tool waiting behind it
* An archived conversation's browser tabs, left open and running on the shelf: closed when it is archived, none opened for it while it is archived, and none brought back when it is retrieved
* A browser page that opened but failed to set up, or whose request stopped waiting while it opened, left open in the browser with no tab showing it: closed

## v0.176.0

The desktop window's browser panel takes clicks and keys at any window zoom, holds several tabs per conversation, and hides from a button in the header.

**Added**

* Tabs in the browser panel: one per page the conversation has open, a click to switch, `×` to close, `+` to open an empty one; the model's browser tool acts on the tab shown, and closing it shows the tab that opened it, or else the one before it
* A header button, right of the session name, that hides and shows the browser panel; the page goes on running while it is hidden

**Fixed**

* A click on the browser panel landing away from where it was aimed when the window was zoomed (Ctrl+wheel), by the zoom factor: a field clicked never took the focus, so typing reached nothing

## v0.175.0

A prompt the model books for later reaches the run as text when it fires, not as a command you typed.

**Fixed**

* A scheduled prompt the model booked, through the Schedule tool or a `/schedule` line the Command tool ran, treated as typed when it fired: a `!` line ran in the shell with no permission rule asked, and a `/` command changed a setting. A prompt you book with `/schedule` or the **schedule** button still runs as written
* A scheduled run booking its own successor in its own conversation through a `/schedule` line the Command tool ran, past the per-conversation limit
* A booking made before this release: no recorded author, so it runs as written, the model's included; `/show-scheduled-task` lists them

## v0.174.0

Every web address the model writes is a link that opens in your own browser, and a permission decision can no longer stall every later one.

**Added**

* A link for every bare `http://` or `https://` address in the model's output, in prose, inline code and code blocks, without the quote, bracket, sentence punctuation or Korean particle around it

**Fixed**

* A link in the desktop window on macOS or Linux doing nothing when clicked: opened in the system's default browser, held to the same rules as on Windows
* A `[text](address)` link whose text is another web address: shown with the address it opens beside it, each opening itself
* A `[text](address)` address cut at its first `)` (`/wiki/Function_(mathematics)`)
* A code block written inside a `[text](address)` address, which put the block's HTML inside the link's `href` and let model text add attributes to the link
* Inline code holding a double-backtick span (`` `a``b``c` ``), which left a placeholder character in the output
* `$\toString$` and other names every object inherits, printed as JavaScript source by the math reader
* A permission decision taking the permission lock twice: a settings change (a rule added, Smart Agent, skip permissions or the browser switched) made between the two left every later permission decision waiting, the browser's check of each request a page made included

## v0.173.0

The desktop window's browser has a column of its own, and each conversation's browser panel shows only that conversation's page.

**Changed**

* The browser panel: a column of its own between the conversation and the right panel, 600px wide, resizable from 360px to 1307px by its left edge, double-click for the default
* A panel drag: stopped where the transcript would go below 280px; a side panel's drag can take the browser panel's width above 360px
* A window too narrow for every panel while the browser panel is shown: the browser panel narrowed first, down to 360px, then the side panels, down to 160px; the transcript kept at 280px

**Fixed**

* The last frame of the conversation before, shown in the browser panel of the next conversation opened: until that conversation's first frame, and for good when it has no page
* An address bar answer or error, or a location poll, written into the panel of a conversation opened while it was on its way, the same conversation opened again included
* An older address bar failure, or a location poll asked before an address bar answer, covering the page a newer one had opened
* An address bar error, left in the empty note of every conversation opened after it
* "No page yet" shown over a page the address bar, back, forward or reload had just opened, until the next location poll
* A tab's last frame after the tab closed (the browser restarted, or the profile was copied again): shown through "No page yet", and again when the next tab opened, before that tab sent a frame
* The browser panel one frame behind the page: the last frame of a page that stopped changing, or the only frame a tab had sent, never shown

## v0.172.0

A conversation goes on when a model's server takes fewer images in a request than the conversation holds.

**Added**

* A server's own cap on images in one request, read from its refusal (vLLM's `--limit-mm-per-prompt`, in either of its wordings) and kept per provider and model: the refused request sent again with the newest images within it, and every later one held to it
* A notice when a message has more images attached than its model's server takes, naming how many were left out

## v0.171.0

A model that can see is sent images whatever its name, and no image a server refuses stays in a conversation.

**Added**

* A test image for a model whose profile leaves `vision` unset and whose id does not contain `claude`: a red square shown once per provider and model, and the model is sent images when it names the colour
* Scaling of a pasted or dropped image past 3.75 MB or 8000 pixels a side, in the page, to 2576 pixels on its long side, as PNG or else JPEG

**Changed**

* `vision` unset on a model other than Claude: decided by the test image instead of off
* A request carries at most 10 MB of images, besides at most 20
* The notice for images left out names the reason: the profile's `vision`, or the model's answer to the test image
* `view_image` refuses an image past 8000 pixels a side, and the daemon refuses a message image past 3.75 MB or 8000 pixels a side

**Fixed**

* An image Bedrock refuses (over 3.75 MB, or 8000 pixels a side), kept in a conversation and failing every request after it: left out with a note
* A conversation of large images over Bedrock's 20 MB request limit
* A refusal of an image for its size read as a model without vision, with a hint to set `"vision": false`
* `view_image` not offered to a fallback model that can see, after a first model that cannot
* An agent allowed only `view_image`, falling back to a model that cannot see, offered every tool, `bash` included
* Two images pasted together passing the 10 MB message limit between them

## v0.170.0

The model can work a web page in a browser shown in the desktop window's right panel.

**Added**

* A `browser` tool: open, read, click, type, key and scroll in Chrome or Edge, offered in a conversation open in the desktop window
* Browser snapshots: the visible page, the whole page, or one element, saved under `.localcode/snapshots/` (kept out of git) and shown under the call in the conversation
* A browser panel at the top of the right panel: the page as it changes, an address bar, and clicks, drags, keys, shortcuts and paste passed to the page
* The `browser` setting (settings window, `/browser`, config.json) and `browser_path`
* A copy of your Chrome or Edge profile in `~/.localcode/browser`, logins included, and "copy Chrome profile again"
* `deny` rules for `browser`, top-level and every agent's, enforced on every HTTP request the browser makes: a matching URL gets no request, by any route (WebSockets are not checked)
* Preloading (prefetch, speculation rules, prerender) and Background Fetch off in the browser, and service workers bypassed by its pages
* A refusal, on every daemon route, of requests from the model's own browser

**Changed**

* A request carries the newest 20 images of a conversation, with a note in place of each older one

## v0.169.7

A bash deny rule reaches the command behind a prefix, a wrapper, a command string or a substitution.

**Fixed**

* A bash deny rule bypassed under `skip_all` by a prefix, wrapper, command string, `find -exec` or substitution: `then rm -rf x`, `nohup rm -rf x`, `sh -c 'rm -rf x'`, `echo $(rm -rf x)`, `/bin/rm -rf x`

**Changed**

* Every word after a wrapper tried against deny rules, so `xargs echo rm -rf x` is denied by `rm *`

## v0.169.6

A file written into `.git` is asked, each time, before the next ordinary git command can run it.

**Fixed**

* A `write_file` or `edit` into `.git` or `~/.gitconfig` allowed by a rule, such as `core.fsmonitor` written into `.git/config` and run by the next `git status`
* An absolute file tool path with `..` after a symlink (`/proj/link/../x`) written or read where the link leads, not at the path the workspace boundary judged
* A glob pattern with a wildcard before `..` (`*/../../secret/*`) listing files outside the project without a question

**Changed**

* An absolute file tool path has `..` and trailing separators taken off its text, as a relative one already had
* A question that is asked each time is not answered by an earlier "allow for session" for the same text

## v0.169.5

The built-in `git *` rule no longer lets git run another command without a question.

**Fixed**

* Git options and subcommands that run a command, allowed by the built-in `git *` rule: `git -c alias.x='!cmd' x`, `git -c core.fsmonitor=cmd status`, `git rebase --exec cmd`, `git submodule foreach cmd`, `git config alias.x '!cmd'` and others
* The same lines allowed by a `git *` rule in config.json, which "always" writes, or by an "allow for session" answer on another git line

**Changed**

* `git config` writes, `git -c` with a key outside a short safe list (`user.name`, `user.email`, `core.quotepath` and a few more), and a git line whose options or subcommand come from a variable or a glob are asked

## v0.169.4

A quote the shell reads differently, a zsh glob qualifier, a Windows delete command or a workspace `git.bat` no longer gets a command past a bash rule.

**Fixed**

* A second command hidden behind a quote in `$'...'`, `${...}`, a comment, a here-document or a continued line, so the built-in `git *` rule allowed `git log $'\'' && rm -rf ~`
* A zsh glob qualifier allowed by a rule for its command, such as `ls *` allowing `ls a(e:'rm -rf ~':)`
* A `git.bat` in the workspace run in place of git under cmd.exe
* Windows delete, permission, service, registry, kill and launcher commands generalized by "allow for session" and "always", such as `del x.obj` granting `del *`
* An answer to a stale model question reaching another conversation's live question with the same id
* A conversation taken over by an in-place update sending its next turn to the model without the conversation before it
* A queued prompt whose send then failed keeping its echo on screen, in the TUI and the Web UI
* Web UI task window: every permission answer shown as denied

**Changed**

* An unquoted `(` in a bash command is asked, as a substitution or a redirect is
* A bash line with a comment, a here-document or `${...}` that also quotes a separator or a `(` is asked
* On Windows a program in the working directory has to be named with its path (`.\gradlew build`)

## v0.169.3

A session grant no longer covers a whole command line, let go during a debate gives the turn back, and "always" for a subject with `*` or `?` stays that subject.

**Fixed**

* A session grant for one command covering any line that began with it, such as `ls -la && rm -rf ~` (since v0.100.0)
* An answer to a question a stopped daemon left behind reaching a live question with the same id
* Let go during a debate leaving the turn waiting on the other reviewers, and recording the reviewer let go as a review
* A task let go as it finished shown as working in the background for good
* `/tasks <id>` of a debate reviewer showing none of its review
* "Always" for a subject with `*` or `?` stored as a glob, so approving `/proj/a*b` also allowed `/proj/aXYZb`
* A permission question lost when its answer failed to send, in the TUI and the Web UI
* Web UI: a question replaced under the same id keeping the old text on screen
* TUI: a `!cmd` or a failed send during a turn stopping that turn's spinner
* TUI: a refused or failed send's echo left on screen, or an earlier send's echo removed in its place
* A run v0.169.0 stopped at the 32 agent turn ceiling resumed once more

**Changed**

* A bash session grant covers the answered line as it stands, and another line only when each of its commands is covered; a substitution or redirect is asked
* Let go names every task it let go of
* Stage names refuse line breaks and control characters
* Literal rules marked `(exact)` in the settings window. Rules earlier versions wrote for a subject with `*` or `?` are still globs; review them there

## v0.169.2

A delegated agent or an orchestration run that has answered is no longer let go of by a let go pressed in the same instant.

**Fixed**

* Let go pressed in the instant a delegated agent or an orchestration run finished releasing it anyway, which could mark its row as still working in the background and hand the turn a "still working" note in place of the answer it already had

## v0.169.1

Saved workflows and resume after a red-team review: a project workflow's approval bound to the whole file hash, a resume of a run that writes asked every time, and no unit run twice by a chain of resumes or cut short and then reused.

**Fixed**

* A project workflow's "always" bound to the first 48 bits of the file's SHA-256, so a repository could swap in a file sharing that prefix and have it run without a question; the whole hash is bound now
* A resume of a run with builder or runner stages not asked again after an "always" or "for this session" answer; that question offers allow and deny only
* `/workflow save` and `delete` writing through a project `.localcode/workflows` that is a symbolic link, for example into the home directory's own workflows
* A resume started while a resume of a resume of the same run was still running, which ran the same units twice at once
* A delegated agent or orchestration unit cut off part way through its answer (Esc, the stage timeout, the run deadline) recorded as finished, so a resume reused the half answer and the stage kept it
* A pipelined chain at the 32 agent turn ceiling running different items depending on which agent was slow
* A pipeline whose first stage had no room left not stopping the run, and a pipelined stage counting items past its 16 item limit as dropped by the ceiling
* Letting go of a run answered with "nothing to let go of" while an earlier run of the same conversation was let go and still going
* An in-app update handing over while a let-go run was still going, leaving two daemons writing that run's conversation
* `/REWIND`, `/Clear` and the other held commands typed in another case reaching a running turn as text, and `/workflow` followed by a tab not read as a command
* `/tasks <run>` showing nothing for an orchestration run, whose report a let-go run's reply says to read there
* A `repeat_until_dry` stage with `keep` counting a value the keep filter dropped as new when a later round returned it again, which ran extra rounds
* Letting go naming a task it had not let go, when the task had just finished

**Changed**

* The Orchestrate result names its run, so a run with failed units can be resumed by its id
* The report counts the items of a fanout past its first 16 instead of leaving them out
* A project workflow's question puts its stages, agents, roles and the start of the file's hash before the workflow's own goal text
* A run that stopped at the 32 agent turn ceiling is not resumed, with the reason: a resume would stop at the same place

## v0.169.0

Orchestration plans saved as workflows and run by name, stopped runs resumed without paying again for what finished, and each run one task that shows how far it has got.

**Added**

* `/workflow list`, `show`, `run`, `save` and `delete`: an orchestration plan kept in `.localcode/workflows/` or `~/.localcode/workflows/` and run by name with no model turn, with arguments through `{{args}}` and `over: ["$args"]`; a project's workflow asks first, bound to a hash of the file
* `/workflow resume [run]`: a stopped run run again, reusing every agent turn that finished and rerunning what failed, was cancelled or did not answer; a run with builder or runner stages asks first
* `repeat_until_dry` and `dry_rounds`: a stage repeated until its rounds stop finding new values
* `pipeline: true`: a fanout that starts on the items of the fanout before it as they arrive, with results released in order
* Run progress on the run's task row (`look: 2 of 4 finished`), and task progress on the terminal's busy line and in `/tasks`

**Changed**

* Each orchestration run is one task of the conversation with its agents under it; letting go releases the whole run, and its stage lines move into the run once let go

**Fixed**

* Letting go during an orchestration run releasing one of its agents at random while the turn stayed blocked on the rest
* A finished task's row in the browser still showing what it was last doing

## v0.168.3

Memory tool text a local model can follow to the letter, and archived copies of adopted notes found by the name that adopted them.

**Fixed**

* An adopted legacy note's archived text (Build_Notes.md, adopted as build-notes) not found by `memory_read` or restore under the name that adopted it
* A model told to pass a "copy id" sending `copy_id`, which was ignored, so the newest copy was read or restored instead; `copy_id` is taken, and search and the archived read now give the exact call to make
* A restore with no scope that found nothing not saying that a user note needs scope user
* The policy and the save tool disagreeing about which notes take a "Why:" and a "How to apply:" line, and the search tool promising a type and an archive in a list that shows neither

## v0.168.2

The archived copy a memory search finds is the one that is read and restored, and a fork keeps what a redone turn did.

**Fixed**

* A memory search matching an older archived copy of a note while `memory_read` showed the newest; search names the copy, and `memory_read` and restore take its `copy` id
* A hand-written index line with a reference link, an autolink or a bare URL in it deleted when its legacy note was adopted or forgotten
* A fork of a conversation with a rewound and redone turn losing that turn: the fork copied the sequence numbers the rewind and the redo named unchanged, so its replay took the redone turn for an undone one and dropped its history and its session notes

## v0.168.1

Replaced memory text readable again through the memory tools, and hand-written index lines kept when they say more than a link.

**Fixed**

* The text a save replaced reachable only on disk: `memory_read` with `archived` shows the most recent archived copy, and search, save and restore point to it
* Adopting or forgetting a legacy note deleting a hand-written index line that also held another link or a fact of its own; only a bare link with a short hook is removed
* An index that is one line longer than its whole budget cut without the notice that says so

## v0.168.0

Auto memory rebuilt: notes for a conversation, a project and the person, saved with tools of their own, indexed by type, kept within budgets, and retired to an archive when unused.

**Added**

* `memory_save`, `memory_read`, `memory_search` and `memory_forget`: the model's own way to keep notes, with no permission question except for user memory
* Three scopes: session notes that stay through compaction and end with the conversation, project notes for one repository, and user notes for every project in `~/.localcode/memory/`
* Typed notes (`user`, `feedback`, `project`, `reference`) with a one-line description, and a `MEMORY.md` index generated from them, grouped by type, most recently used first
* Retirement of project and reference notes unused for 90 days and 30 conversations, to an archive that `memory_search` still reaches and `memory_forget restore` brings back; `memory_retire_days` changes it
* Use counted when a note is read, saved, opened with `read_file`, or named in an answer
* `/memory tidy`, which has the model merge, correct and retire notes one at a time
* Budgets: 150 project notes, 60 user notes, 4KB a note, 30 session notes in 8KB, and an index that says how much did not fit
* A save refused when the note holds a credential, and a replaced note's earlier text kept in the archive

**Fixed**

* Memory that the model never saved, because writing it meant an outside-workspace permission question every time
* A note saved in one conversation reaching no other until the daemon restarted
* A conversation that moved to another workspace still recalling the project the daemon was started in
* The desktop app started from Finder sharing one memory directory across every project; those notes are copied once into user memory
* Linked worktrees of one repository each getting a memory of their own
* An index past its 200 lines dropping its newest notes rather than its oldest
* An empty memory directory created at every start, for every directory a daemon was started in
* The recalled index sorted after the workspace block, which warned about the prompt cache on every turn

**Changed**

* `/memory` shows session, project and user memory, their limits, the archive and retirements; `/memory tidy` is its one argument
* A sub agent, stage, reviewer or scheduled run reads project and user memory but cannot change it
* A rule for a memory tool in `config.json` stops a version before v0.168.0 from starting until it is removed

## v0.167.0

The status lights blink while work goes on, whatever the system's motion setting.

**Changed**

* The session panel's light, the light under the prompt and the right panel's lights blink while work goes on even when the system asks for less motion, as Windows does with its animation effects off; v0.166.0 drew a steady green ring there, which did not read as working

## v0.166.0

Session and scheduled-task lights blink while work goes on, turn amber while it waits for you, and stay told apart without animation.

**Fixed**

* A session whose turn had ended with a background task still working drawn with the steady green of a finished session; it blinks until its last task ends, at any depth, a child let go of with Ctrl+B included, and while a scheduled run it booked is going
* A permission request or a question in another session turning its light amber only when the session list was next loaded; the light changes as it happens
* A question the model asks you (`ask_user`) not counted as waiting for you; it draws amber, as a permission request does, in the session panel and under the prompt
* A light left wrong by activity sent while the event stream was down, or by a session list answered after a newer event; the list is read again on reconnect, and newer events are kept over a late list
* A conversation whose task the replaced daemon was still finishing during an update drawn as idle; it is working until the old daemon lets go
* With animation effects off in Windows, or less motion asked for elsewhere, a working session drawn the same as a finished one; it is a green ring, in the panel and under the prompt
* A repeating scheduled task whose first result had been read drawn every later result as read, in the right panel, after a restart and at the end of a series, where clicking it then recorded nothing; each run's result is unread until read
* A scheduled run waiting on a permission request drawn as running; its row is amber while it waits
* With less motion asked for, a scheduled run still going drawn as a dimmed copy of a finished one; it is a green ring, as an MCP server that is degraded is

**Changed**

* `GET /api/sessions` rows carry `tasks`, and `asking` includes the model's own questions; `session.activity` carries the session's whole state: `busy`, `tasks` and `asking`

## v0.165.0

Alt+Up and Alt+Down reach every prompt of a long or re-opened conversation, and step one turn at a time.

**Fixed**

* Alt+Up stopping at the oldest prompt of the part a long or re-opened conversation opens with (its last few hundred events, which can be three prompts); it now loads the whole conversation and lands on the prompt before, or stays on that prompt when it was the first
* The first Alt+Up from the end of a long answer skipping the prompt that answer belongs to, and from inside any turn skipping that turn's prompt
* Alt+Down landing on the same turn on every press near the end of the conversation, where a turn cannot be scrolled to the top; past the newest prompt it now returns to the end and follows the output again
* A reply arriving below a turn the reader jumped to dragging the view back to the bottom when the jump had left it there

## v0.164.0

A reply that calls a tool is drawn once, a provider can send extra request headers, and the update check follows the Windows proxy.

**Added**

* Provider `headers`: request headers sent on every request to an `openai-compat` or `anthropic` provider, for a gateway that wants a client key beside the JWT in `api_key`; `{env:NAME}` values, trimming and load-time validation, and opencode `options.headers` read as `headers`
* `check-jwt-key` `headers` line, and a verdict that names a header the endpoint says is missing or did not accept, in place of telling the user to check the JWT; a turn's refusal hint says the same
* Windows proxy settings for the update check and its download: a proxy script (automatic detection or a PAC address, run by WinHTTP), then the fixed proxy and its bypass list, after `HTTPS_PROXY`; a lookup that has not answered in 5 seconds is waited on once, and later requests go direct
* github.com fallback for the update check when api.github.com gets no answer at all, with each download checked against the SHA-256 the release page shows; a file the page shows none for is not installed, and a tag or a file link that is not this repository's own release is not followed

**Changed**

* Update-check failures that name the route the request took (the proxy, or why none was used) and the likely fix, with no proxy credentials or variable values in them; a check that ran out of its caller's time is not reported as a network refusal
* Update downloads stopped one byte past the file's published size, or at 1 GiB when no size is published
* `update_url` requests that follow the same proxy rule

**Fixed**

* A reply that said something before calling a tool drawn twice in the terminal and in a task's window, above the call's line and again below it
* A message sent into a running turn whose `[sent]` line the streaming reply overwrote in the terminal, and a refused command, a status note or a Ctrl+O note that had the reply drawn again below it
* A re-opened conversation that drew each tool call above the sentence that introduced it, including a conversation opened on a tail that started inside a message

**Security**

* Provider header values redacted in `check-jwt-key`, `/llm-doctor` and the debug log, and withheld from a redirect to another host or port
* `/llm-doctor`: the `api_key` and header values an endpoint quotes back in a refusal or a reply taken out of the report and of the saved run, a file other users of the machine can read
* `network.egress` checking a proxied request's destination as well as the proxy: through a proxy the policy allows (one on this machine always is), a request reached hosts the allow list does not name

## v0.163.0

A JWT that an OpenAI-compatible endpoint refuses is reported with its expiry date.

**Added**

* A refusal (401 or 403) of an `openai-compat` provider whose `api_key` is a JWT with an expiry or a start date says what the date has to do with it: expired and when, not valid yet, an endpoint that says expired while this machine's clock disagrees, or valid until a date and so not the cause. It points to `localcode check-jwt-key`, and `/llm-doctor`'s requests say the same. The date is given without a day count, which the retry and fallback decisions could read as a status code

**Changed**

* Retry and fallback notices put the cause on one line, so a cause with a hint paragraph no longer splits the notice and leaves its closing parenthesis after the hint

## v0.162.0

`localcode check-jwt-key` reports whether an endpoint accepts the JWT a gateway issued, put in a provider's `api_key` in config.json.

**Added**

* `localcode check-jwt-key [provider]`: for each `openai-compat` provider whose `api_key` is a JWT, what the token claims and when it expires (decoded, not verified), the config file it is written in, the endpoint's model list, and one short chat reply; exits 1 unless the key works. A key that is not a JWT is not checked
* Warnings for a token in the project's config file, a config file other users can read, and a plain `http` base URL to another machine; the token is never printed, and in an endpoint's reply every run of 12 or more of its characters is shown as `[the key]`, including what is left of it in a reply cut short
* USAGE.md and MODELS.md describe putting a gateway's JWT in `api_key` and checking it

**Fixed**

* An `api_key` pasted into config.json with a newline or a space around it sent as written, so Go refused the request or the server read the space as part of the key; it is sent trimmed, as `check-jwt-key` sends it
* A redirect from an https OpenAI-compatible or Anthropic API endpoint to plain http followed with the API key or JWT still in the `Authorization` header, which Go forwards to the same host whatever the scheme; such a redirect is refused

## v0.161.0

Skills and commands in opencode's own global directory, `~/.config/opencode`, are read.

**Added**

* `~/.config/opencode/skills` and `~/.config/opencode/commands` (or `command/`) as the seventh and lowest skills and commands directories, after `~/.opencode`; `$XDG_CONFIG_HOME/opencode` when that variable is an absolute path, as opencode resolves it
* Global rules still come from the first of `~/.claude`, `~/.opencode`, `~/.localcode`; `~/.config/opencode/AGENTS.md` is not read

## v0.160.0

Custom commands are read from every root, in the order skills are, rather than from the first root that exists.

**Changed**

* Commands read from six directories, highest first: the project's `.localcode`, `.claude` and `.opencode`, then the home's; a name in a higher one wins. They used to come from the first of `.claude`, `.opencode`, `.localcode` that existed, so an empty `.claude` hid every other root's commands, and a `.localcode` command lost to a `.claude` one of the same name
* A commands directory that cannot be read skipped with a log line rather than stopping startup, and a command file that does not parse named in the log rather than skipped silently
* Startup logs the commands directories it reads whenever one is outside `.localcode`, as it does skills; `/reset-skills` names all six
* On Windows, a file where a skills or commands directory should be is named in the log, as elsewhere, rather than skipped without a word
* Global rules (`AGENTS.md`, `CLAUDE.md` in the home roots) still come from the first root that exists

## v0.159.0

A tool call whose arguments are not valid JSON no longer stops the conversation.

**Fixed**

* A tool call with arguments that are not a JSON object refused by the endpoint on every later request (LiteLLM's "Failed to parse tool call arguments"); it now goes back as `{}`, through the Anthropic API, Bedrock and OpenAI-compatible endpoints alike, and conversations already stuck this way continue
* Such a call answered without calling the tool, with a result that tells the model what was wrong and how the arguments ended
* An endpoint's error reply printed whole into the transcript, including the conversation LiteLLM echoes back after the cause; the echo is now left out and a reply is kept to 16 KB

## v0.158.0

A skill in `.localcode` now wins over a same-named one in `.claude` or `.opencode`.

**Changed**

* Skill priority inside the project and inside the home directory: `.localcode`, then `.claude`, then `.opencode` (was `.claude`, `.opencode`, `.localcode`). The project still comes before the home directory, and commands and global rules keep their order
* Skill names that differ only in case treated as one name, so `/name` and the model's `Skill` tool reach the same skill
* USAGE.md lists the six skills directories in priority order

## v0.157.0

A first install reaches a first answer, the documentation matches the code again, and the bugs the audit found are fixed.

**Fixed**

* A config naming an anthropic provider with no key no longer stops startup; the first request through it says how to add one, and a key saved or changed later is used without a restart
* `localcode login anthropic` prints a whole starter config, and saves the key atomically; the no-config error names the next step
* `localcode run` on a config with no `agents` answers as the default agent
* Pasted images over about 768 KB refused as "request body too large"; the 10 MB limit is reachable
* An upload over 32 MB truncated and accepted; now refused with `413`, and an earlier file of the same name kept
* Built-in specialists marked as able to view images
* The Orchestrate tool description claiming every ceiling is checked before the run
* `settings.changed` missing `model_invocable`
* The auto-delegate panel offering built-in specialists the daemon refuses
* The TUI's `/model default` sent as a profile name

**Changed**

* README First run section with a minimal config for the Anthropic API, Bedrock and a local server
* INSTALL.md reordered for a first install: release first, each platform's first run, credentials, updating and uninstalling
* Every live Markdown document checked against the code and corrected; MODELS.md gains an Ollama section
* `install.sh` names `~/.zshrc` for zsh
* Tests for the lines changed since v0.153.0 that no test reached, each shown to fail when its line's comparison or condition is flipped

## v0.156.0

Background tasks can be deleted from the Web UI's task panel, one row at a time or all at once.

**Added**

* A delete button on each background task row; a running task asks first and is stopped
* "delete all tasks" under the rows, which asks and says how many are still running
* `DELETE /api/sessions/{id}/tasks/{taskId}` and `DELETE /api/sessions/{id}/tasks`

**Fixed**

* A row whose task session was already gone could not be removed
* A deleted task listed in the TUI's `/tasks` with status "deleted"
* A detached sub-agent not counted as running in either client
* A turn collecting a deleted task told that its own conversation was deleted
* A write to a path with a `..` segment redirected to the route above it (`DELETE /api/sessions/{id}/tasks/..` deleted the conversation); now `400`
* Web UI requests whose path a browser would rewrite before sending, now refused

## v0.155.1

A conversation moved to a model that cannot see goes on.

**Fixed**

* Every request refused after a conversation with images moved to a model that cannot see, by `/model` or by fallback

**Changed**

* Images sent only to a model with `vision` on (the default for Claude); any other model gets a note in place of each image, and the transcript a notice
  * For a non-Claude model that can see, set `"vision": true` on its profile.

## v0.155.0

Delegation belongs to orchestration, a model that can see opens image files, and a sub-agent no longer hands its task back to itself.

**Changed**

* Delegation is orchestration's: the six specialists, `Task`, `TaskBackground`, `TaskCollect` and the delegation prompt come with `orchestrate`, not `smart_agent`
  * To keep delegating, set `"orchestrate": true`. With it off the model delegates to no agent, including agents declared in config.json.
* Smart Agent gives the model an order of work and delegates nothing

**Added**

* `view_image` tool, offered to models that can see, and the `vision` profile key (on by default for Claude models)

**Fixed**

* A sub-agent handing its task to itself or back up the chain
* Task dialog showing "cancelling" after the task had ended

## v0.154.1

Fixes for a conversation moved to an OpenAI-compatible endpoint, and for a reply cut off in the middle of a tool call.

**Fixed**

* LiteLLM proxy no longer refuses a conversation that called tools (`AnthropicException - 'content'`)
* A reply cut off in the middle of a tool call no longer breaks the session

## v0.154.0

localcode reads only its own config files unless a config lists others, and skills are read from every root.

**Changed**

* Config files written for opencode or Claude Code read only when listed under the new `include` key
  * To keep the old behaviour, add `"include": ["~/.config/opencode/opencode.jsonc"]` to `~/.localcode/config.json`.
* Claude Code's `mcpServers` spelling accepted, so `.mcp.json` and `~/.claude.json` can be listed
* Skills from `.claude`, `.opencode` and `.localcode` merged; commands and global rules still come from the first root
* An unreadable skills directory skipped with a warning instead of stopping startup

**Fixed**

* An empty `model_commands` list now overrides one from a lower config
* `localcode mcp add` and `mcp remove` see servers written under `mcp`

## v0.153.0

Dropped images reach the model as images.

**Fixed**

* **A dropped PNG arrived as a file path, not as an image**
  * Dragging a file onto the prompt box uploaded everything and inserted `[attached file: path]` text. Images went down that same path, so the model received a path string instead of an image block. Pasted images were unaffected because they take a separate image wire.
  * Dropped images now join the composer through the same path pasted ones take, with the same type and size checks and thumbnail row. Other files upload and name by path as before.

## v0.152.0

Shorter feature reference, a model quick pick, and smaller source files.

**Changed**

* **FEATURES.md cells are one line each again, with links into the manual**
  * Twenty-four cells had grown past 300 characters, against the header's own promise. Each is a summary with a USAGE.md link now. No behavior changed.
* **MODELS.md gains a Quick pick section**
  * The three-profile shape from `config.example.json` as the recommended start: deep, balanced, and quick classes, what each is for, and how to shrink to one or two profiles.
* **Large files are split by job, moved only**
  * `turn.go`, `commands.go`, `sessions.go`, and `orchestrate_run.go` each held several jobs in one file. Each job has its own file now. No logic changed.

## v0.151.0

Session rename and the other prompts work in the macOS desktop window, Cmd+C and Cmd+V work there too, and orchestration stages can repeat until done.

**Fixed**

* **Session rename and the other prompts did nothing in the macOS desktop window**
  * Session rename, session delete, group create, rename and delete, scheduled task naming, and two settings confirmations asked through the browser native dialogs (`window.prompt` and `window.confirm`). The macOS window renders the Web UI in a WKWebView whose dialog handlers the webview binding does not implement, so these calls never resolved and the buttons silently did nothing. The Windows window was unaffected because its engine provides native dialogs, and the daemon API was unaffected throughout.
  * Every one of these prompts is now an in-page dialog with the same message, the same cancel behavior, and the same follow-up. It works identically in browsers and in both desktop windows.
  * `test/webui/prompt.test.js` covers the new dialog: the OK path, the Cancel and Escape paths with no API call, and the prefilled initial value on rename.
* **Cmd+C and Cmd+V did nothing in the macOS desktop window**
  * The window had no menu bar, and on macOS the editing key equivalents live in the menu. It now installs a standard Edit menu, so copying transcript text and pasting into the prompt box work.

**Changed**

* **Orchestration stages can repeat until a condition holds**
  * A stage with `repeat_until` naming one of its returned fields runs again while that field is false or empty, up to a required `max_rounds`. Reruns carry the earlier rounds in `{{input}}`. The report says after how many rounds the stage settled, or that it did not.

## v0.150.1

The two macOS apps carry the application icon.

**Fixed**

* **`LocalCode.app` and the desktop-window app were drawn with the generic application icon**
  * Neither bundle carried an icon file or named one in `Info.plist`, so Finder, the Dock and Launchpad drew the default.
  * `build/package-mac.sh` and `build/package-mac-gui.sh` copy `build/icon/localcode.icns` into `Contents/Resources` and name it with `CFBundleIconFile`.
  * The icon is the Windows icon's artwork, with the same split by size: the 16px image is drawn from `icon-16.svg`, the 32px image from `icon-small.svg`, and larger images from `icon.svg`.
  * `build/icon/make-icns.sh` renders the file from the SVGs. The file is committed, so a release needs no renderer.
  * `cmd/localcode/macicon_test.go` fails when a script stops installing the icon, and when the file is cut short, lacks a size, has an opaque corner, or no longer matches the artwork's colour.

## v0.150.0

A link a model writes opens in the system's default browser in the Windows window, groups in the session panel can be reordered by dragging, the model's question is drawn at the size of its replies, and the Agents tab says what its switches do.

**Changed**

* **Links in the Windows desktop window open in the system's default browser**
  * A left, middle or ctrl click, `window.open` and the right-click menu's "Open link in new window" go to the browser chosen under Default apps. Each opened an Edge-engine popup before.
  * Only `http` and `https` addresses are opened. Anything else is dropped without a window.
  * An address with a `%` that starts no escape (`/50%off`) is opened with the `%` spelled `%25`, the spelling the Windows shell can open.
  * `gui-frame.log` records whether the hook was installed and why a link was dropped.
* **Groups in the session panel can be reordered by dragging their headers**
  * A group lands above the group it is dropped on when it came from below, and under that group's last card when it came from above. A line shows the edge.
  * Only the list of groups is saved. The cards keep their order.
  * A move is not saved when the daemon's groups differ from the window's, for example after another window added or removed one. The window says so and reads the panel back.
  * Neither cards nor groups can be dragged while a filter is on.
* **The question the model asks when it stops a turn is drawn at the size of its replies**
  * It follows the Reading text-size setting and keeps its muted, italic look. The answer echo and every other tool line keep their size.
* **The Agents tab describes what its switches gate**
  * Smart Agent names the plan and ask tools and says what is left when it is off. Orchestration states the two-agent requirement and the limits, with the timeout per agent turn.
  * The `Orchestrate` tool description says a fanout runs four at a time. The comparison pages give the timeout per agent turn.
* **The session panel waits to redraw while a card or a group is being dragged**
  * A refresh that arrives while a drop is being saved waits for the save.
  * A drag whose `dragend` never arrives is ended by a page-level guard.
  * The drop line marks the edge the card lands against, stays on while the pointer crosses the card's contents, and is drawn in Windows High Contrast.
  * The archive header no longer stays lit after a cancelled drag.

## v0.149.0

The Windows install button runs the installer after localcode exits, keeps the old version until the new one is in place, and reports an install that did not land.

**Upgrading to this release on Windows:** the install button of the version you are running is the one that starts this MSI, so the earlier behaviour applies once more. Close localcode and run the downloaded MSI, or press OK on the installer's files-in-use dialog. The next update after this one goes through the new helper.

**Fixed**

* **Windows update that removed the old version and installed nothing**
  * The installer now runs from a helper under `%LocalAppData%\localcode\updates`, after the localcode that asked for it has exited. The installer no longer stops on a files-in-use dialog for the window that asked. Another localcode still open is named in that dialog.
  * The MSI removes the old version after the new files are installed, in the same transaction. A failed or cancelled install leaves the old version in place.
  * The desktop window opens again when the installer finishes. In a terminal, quit localcode to start the installer.
* **WebView2 bootstrapper kept across upgrades**
* **Install reply that promised a restart Windows never made**
* **Install confirm dialog that says what the MSI does**

**Changed**

* **Installer log beside the MSI** (`localcode-<version>-msi.log`)
* **Failed install said once in the next window or terminal to open**, with the exit code, its meaning and the log path
* **Failed install listed by the settings panel's check** until the running version catches up
* **Second install request refused while one is waiting**
* **MSI build checks for the removal order and the six component GUIDs**

## v0.148.0

Reasoning that a server sends inside the answer is shown as reasoning, a muse model's reasoning blocks come back after a reload, and the terminal ends a turn that the daemon behind a reconnected stream never ran.

**Changed**

* **Reasoning a server puts inside the answer is split off as reasoning.** A reasoning model's server can send the reasoning in a field of its own or at the start of the answer, wrapped in `<think>…</think>`. LM Studio does the second with its "separate reasoning_content" developer setting off, and llama.cpp, older Ollama and servers without a reasoning parser do it for models whose templates use think tags. localcode read only the field, so a Muse-Glimmer-30B reply from such a server was drawn as `<think>How to make lookup function…` followed by the reasoning and then the answer. It had no reasoning block to fold, and the reasoning went back to the model on every later request as though the model had said it. The OpenAI-compatible adapter now splits a leading `<think>…</think>` block off the answer as it streams, and the block is drawn, folded and kept like any other reasoning. Only a block at the very start of the answer is split; the tag written later in an answer stays text. A server that sends the reasoning in its field and leaves the block in the answer as well is shown the reasoning once. `/llm-doctor` judges its canaries with the block split off and reports where the server put the reasoning. Conversations recorded before this release keep the tags in their earlier answers.
* **A muse model's reasoning blocks come back after a reload.** Each block is written to the session log when it ends, whole, with its time. A reload, a reconnect, or a conversation opened later draws it folded where it was, and `/export` writes it as a folded section. A block cut off by an error or a stop is kept as far as it got. The model is never sent it: a history rebuilt after a restart leaves it out, as the live one does. Other models' reasoning, and a muse model's with `/fold-thinking` off, is still not logged.
* **The TUI ends a turn lost while its stream was away.** The Web UI has asked the daemon since v0.104.0; the terminal waited for a `turn.done` that a restarted or crashed daemon would never send, with the busy line saying "working… esc to cancel" and Esc answering that nothing was running. When its stream comes back with a turn in progress, the TUI now asks whether the session is still busy and, after a one-second grace for a `turn.done` already on its way, ends a turn the daemon is not running. The prompts sent into it and queued behind it are marked as not sent, open questions are put away, a reasoning block folds, and a line says the turn did not finish. A turn the TUI was only watching has its block folded and nothing said. The TUI also asks for the agent list again after a reconnect.
* **The TUI follows `show_thinking` itself.** It reads the switch from the daemon at start and on a switch, and follows changes to it, so a reasoning block replayed from the log is drawn only while the switch is on.

**Fixed**

* **A stream the browser gave up on no longer draws the end of the conversation twice.** A reply that is not 200, such as a 404 or a 502 during a restart, closes an `EventSource` for good, and the page rebuilds it. It asked for the last 400 events again without clearing what it had drawn, so all of them appeared a second time. It now resumes after the last event it drew. The daemon prefers the `Last-Event-ID` a browser sends on its own reconnects over the `?since=` the stream was opened with, so that stream's later reconnects resume where they got to.
* **A session the previous daemon is still finishing during an update is not mistaken for a lost turn.** The new daemon listed it idle, so a client whose stream had reconnected to it declared the turn lost while the old daemon was still writing the answer. It is now listed busy until the old daemon lets go of it. The new daemon then reads the session again, so a stream on it receives the old daemon's last writes, including the turn's end, and tells every client the session is idle.
* **The Web UI's lost-turn check no longer ends a turn begun during its wait,** and it puts away a question the lost turn's model asked, which would otherwise take the next prompt as its answer, and every queued permission question with the one on screen.
* **The TUI's first event stream is closed on the first switch to another conversation.** It went on receiving the old conversation's events until its buffer filled.
* **A message sent into a running turn stops reading "[sent — the model will pick this up at its next step]" in the TUI once the model is given it.**

## v0.147.0

A muse model's reasoning drawn as a block of its own, in both clients, and a settings tab for the switches that apply to muse models only.

**Changed**

* **A muse model's reasoning is a labelled block that folds when the answer starts.** A muse model reasons at length before every answer, often by restating the question first. The Web UI drew that reasoning as an unlabelled muted block left open above the reply, where it read as the reply's first half, and the TUI drew none of it: a `thinking` word on the busy line, then the answer. For a model ID containing `muse`, both clients now draw a block headed Thinking with its running time, held to its last six lines while it streams, and folded to one line saying how long it took once the answer starts: THOUGHT FOR 12s in the Web UI, "Thought for 12s" in the TUI. Click the line in the Web UI, or press **Ctrl+O** in the TUI, to read it again. On by default. `/fold-thinking off`, the settings window's Muse tab, or `"fold_thinking": false` keeps the plain drawing. Other models are unchanged, and reasoning is still never logged.
* **The settings window has a Muse tab.** It holds the reasoning block's switch and Keep going, which moved there from Turns, and names the profiles in this config that run a muse model, or says that none does.
* **`show_thinking` reaches the TUI.** Off hides a muse reasoning block in the terminal, as it hides reasoning in the Web UI.

**Fixed**

* **`/thinking` and `/timestamps` reach every open window at once.** The daemon's settings broadcast carried neither, so a switch flipped in the TUI or in another browser changed an open Web UI only after a reload. The Orchestration switch now reaches a window looking at another conversation too.

## v0.146.0

A usage report that counts what the prompt cache served and agrees with itself everywhere it is shown, and an automatic compaction that measures what the next request will carry.

**Changed**

* **`/usage` counts the prompt cache.** Under a working prompt cache the repeatedly sent history is not in `input_tokens`: the provider serves it from the cache and reports it as a cache read, and a newly cached prefix as a cache write, each billed at the provider's own cache rate. `/usage`, `/usage all`, the Web UI usage window and `localcode run --format json` counted input and output alone, so a cached session read as having sent a few thousand tokens when it had sent hundreds of thousands. Each model's line now shows `cache read` and `cache write` where a provider reported them, and `total` counts them. An OpenAI-compatible server's cached prompt (`prompt_tokens_details.cached_tokens`) is reported as a cache read instead of as fresh input. A conversation logged by v0.145.0 shows its cached prompt as one `cache read or write` figure, because that version recorded it without the split.
* **The Web UI usage window draws the `/usage all` figures, read from the daemon.** It added the totals up itself from the session list, which shows neither the sessions of sub-agents, scheduled runs and debate reviewers nor where a fork's copy of another log ends, so the window and the command gave two different totals for the same daemon. The daemon serves them as data (`GET /api/usage`), and the window draws the cache figures as their own bar segments, with a key naming the colours, the scale, and what the cache figures are.
* **Automatic compaction measures what the next request will carry.** It decided from the provider's last count alone, which cannot see anything appended after it: the output of a `!` command, a delegated turn's answer, the tool results of a turn whose follow-up request failed. A conversation the count put at 3% went to the provider at 65% with the threshold at 50%. It now adds an estimate of the text appended since the count, against the window of the profile the next message goes to. Images appended since the count are left out, so screenshots just pasted into a retried turn are not summarized away on an estimate of their size, and the model's reasoning is left out, so a live session and the same session restored from its log decide alike. With no count, after `/rewind`, the conversation's text is measured.
* **Automatic compaction does not run where it cannot help.** A conversation no longer than what a compaction would put in its place is left alone. A conversation that is a previous compaction's summary is not compacted again until the text that followed it is longer than it. Where the system prompt alone reaches the threshold, no compaction can bring the conversation under it, and it compacts once the conversation is half the room the system prompt leaves rather than on every turn.
* **`localcode run --format json` reports the whole run's usage.** Its `usage` object was the last model call's. It is now every call the run made, its sub-agents' and background sub-agents' included, with the cache figures and the number of calls (`GET /api/sessions/{id}/usage` through a daemon). A one-shot run waits for its background sub-agents before it reports rather than after.
* **`/usage all` and the usage window count sessions, not conversations.** Sub-agents', scheduled runs' and debate reviewers' sessions are counted, and none of them is a conversation in the list.

**Fixed**

* **`localcode run --session` through a daemon waits for its turn.** The daemon takes the message with 202 at once and runs the turn after it, and the run finished two seconds after the 202: a model slower than that gave an empty result, no usage, and exit 0. The run now ends at the turn's own end, after the background sub-agents it started have finished, and a turn that failed on the daemon fails the run.
* **`/usage all` counts a forked conversation's copied calls once.** A fork copies its source's log, usage included, and each copied call was counted again, dated the day of the fork. `session.forked` now records how many events it copied, and totals across conversations skip them.
* **Both clients blank the context percentage when a debate collapses its rounds, or a trim drops the oldest messages to fit the window.** The daemon drops its usage count at both, and the status line kept a fill for a history that was gone. `debate.ended` says whether it collapsed anything, and a trim's notice says it replaced the history.
* **A restart agrees with the live session about a debate.** A compaction inside a debate no longer stops a restart from collapsing its rounds, and a restart no longer keeps a usage count taken over rounds it collapsed.
* **Stop pressed while a debate's reviewers were reading ends the debate as stopped.** It was reported as "no review came back", with an error line for each reviewer. A reviewer that failed for its own reason before Stop still says so, and a debate whose author's turn failed says that rather than "no review came back".
* **An instruction typed while a turn was running keeps its tag after a restart.** A conversation rebuilt from its log held the instruction as untagged text inside tool output, where the live one marks it as the person's.
* **The window's title-bar buttons are guarded against a rename.** The page and the desktop window meet at one function name and a set of command strings, and a rename or an unknown command on either side would have left the Windows window with no working minimise, maximise or close. Tests now read every call and every binding on both sides.

## v0.145.0

A window that says where it came from, a cut-off reply that says which limit cut it and what would change the next request, and a count that includes what the cache served.

**Changed**

* **`/context` says where the context-window figure came from**: set by `context_window` in config.json, reported by the server, or guessed from the model name because the server did not report one. A guessed figure is the likeliest reason a window looks full when it is not, and nothing printed could say so. When the window shrinks the next reply below the profile's reservation, `/context` also says what the next reply actually gets and the figure that was sized against, and its conversation figure is measured by the same estimator, so the lines of one report add up.
* **A reply cut off at its length cap is followed by a notice that names which limit cut it and prescribes only a move that would send more next time.** The profile's own `max_tokens`: raise it. A profile that sets none is told the built-in default applied and to set one. The window: `/compact`, priced by what a compaction leaves behind (the system prompt, the summary's header and notes, and a summary of unknown length), so it is promised when it helps even with the longest summary a compaction keeps, offered with the summary length that would still help when only a shorter one would ("/compact makes room, if the compaction's summary comes out at 1800 tokens or fewer"), and not offered when no summary would. Both, when neither works alone. A window too small for any of it is told so with every term of the arithmetic, and a larger `context_window` is offered wherever the figure was not set in config.json. The notice judges the reply by the request that produced it, names the profile by its key, and never tells a person to raise a number that was not the one in the way.
* **A profile's `max_tokens` below 1024 is sent as written.** The floor that stops a request being shrunk to a few dozen tokens was returned as it was, so a profile asking for 512 sent 1024 whenever the window was nearly full.

**Fixed**

* **The provider's count is the whole prompt it read, cached prefix included.** Where a prompt cache is working the provider reports the prefix it served apart from what it counted fresh, and `input_tokens` covers only the suffix: this repo's own fixture has `input_tokens` 12 beside `cache_read_input_tokens` 4096. Read apart, a nearly full conversation looked almost empty. The next request was sized as though the prefix were not there, the context gauge in both clients read near zero, the sentence the model reads about remaining room overstated it by the whole prefix, and auto-compaction never fired. The cached prefix is recorded, written to the log, read back, and counted wherever the window is the question. It is kept out of `input_tokens`, which is what was billed at the full rate.
* **A request is sized against what the conversation holds now, not against the provider's last count alone.** The count describes the messages it was given; a tool result appended after it was invisible to it, and a tool result can be a quarter of the window. The estimate is now the count for what it covered, the reply included, plus a character estimate of only what was appended since. An image is counted at the ceiling the providers price a large image at, where a character count saw sixteen bytes of framing. Text a `pre_model` hook injects is counted before the request is clamped. A session restored from a log written before the measurement was recorded falls back to the larger of the two until its next turn.
* **Replacing a history drops the count that described it.** Six places did this beside the replacement and a seventh, collapsing a debate, did not, so the next request after a debate was sized against rounds that were no longer sent. It is a property of replacing a history now, and a session restored after a debate reaches the same state.
* **Both clients blank the context percentage when the history is replaced.** After `/clear`, a compaction, a rewind or a redo the daemon drops its count and says nothing until the next turn reports; the status line went on showing the old fill over a conversation that was nearly empty. The rate and the model name stay.
* **A compaction keeps at most 5120 tokens of the summary the model wrote.** The summarization request allows 4096, but nothing held what came back to it, so a server that ignores `max_tokens` had its whole answer stored and a compaction could leave the window fuller than the notice above priced it at. The bound is the cap and a quarter, for the difference between the model's tokenizer and the daemon's estimate. A longer summary is cut so that it and a note saying so fit in the bound.
* **A reply whose stream died half-way stays out of the history after a restart.** Live, a failed response is not a turn and is not sent back; the log closed it as a finished reply, so a restarted session rebuilt the half answer into its history and sent it on the next request. When the stream died after the model's tool call and before any text, nothing closed the reply at all, and a restarted session waited for that call's result and folded the next turn's answers into one message. The `message.part.end` of a failed reply now carries `failed: true`, with `text` empty when only the tool call had arrived, and rebuilding skips it and drops the calls it started. A log written before the key existed is rebuilt by the error that follows instead. A cancelled reply is kept, as it is live.
* **Pressing Esc during a reply no longer ends in an error line a third of the time.** A cancel closes the connection and the read fails with the cancel; the provider adapters offered that as a stream error or a clean close depending on which of two ready channels Go picked, so the same Esc kept the partial reply on some presses and dropped it with a red line on others. A read that fails after the turn was cancelled is the cancel, on all three adapters.
* **A restart rebuilds the compaction summary with the note about what it replaced.** The note naming the assets the replaced messages carried was stored beside the summary live and recorded on the event only by name, so the rebuilt history was shorter than the live one and the model after a restart was not told what its summary had replaced.
* **A conversation read through a `#S` reference does not offer a failed half reply as its last answer.** The summary skips it and the transcript marks it.
* **The Web UI closes out a tool row left running by a stream that died after the model asked for it.** No result was coming, and the row sat spinning under the error line for the life of the page.

## v0.144.0

A terminal that stops redrawing the whole conversation, and a release gate that cannot be fooled about what it tested.

**Changed**

* **The terminal renders the transcript entry by entry instead of whole.** `refreshViewport` rebuilt every entry on every event, and an event is every streaming delta of every reply, so the cost of a turn grew with the length of the session. On a 200-turn transcript at eighty columns that was 8.6ms per delta. Each entry's rendered text is now kept and reused, and an arriving event renders the entry it changed. An entry depends on nothing but itself and the width, so a hit is decided by comparing the entry.
* **The test suite under the race detector went from 190s to 47s**, because twelve of its tests were paying that square: their helpers post two hundred events one at a time. The slowest single test went from 50s to 4.8s.

**Fixed**

* **A release could be stamped from a tree the gate never saw whole.** `git ls-files --others` reports a repository inside the checkout as one directory entry, and the walk that hashes the tree could not read it: the entry contributed a constant line, the digest stayed plausible, and the guard against a short walk never fired because only one line was lost. Every file under such a directory was then invisible to the identity, so editing one did not move it and `make dist` accepted a stamp that covered nothing of it. A file the user cannot read did the same. Both are refused now, by name.
* **The agent harness's own worktrees were that shape**, hidden only by `.git/info/exclude`, which is not committed. Any other clone had a gate one worktree away from stamping a tree it had not read. The ignore is committed.
* **A submodule is recorded by the commit it is pinned to.** It was refused, which could not be undone: `--exclude-standard` does not apply to a tracked path, so the refusal's own advice to ignore it could never work and the tree would never stamp again. The pin is read before the check for a path that is not there, because a clone does not check submodules out unless it is asked to, and on such a tree the path does not exist at all.
* **A file name could forge a refusal.** Unreadable paths were marked in the digest stream and found again with grep, and paths enter that stream raw, so a tracked file named like the marker made the gate refuse a tree it could read and then name a path that did not exist. They go on a channel only the script writes to now.
* **The stamp is written by a checked command.** A redirect straight onto it truncated it to nothing when the identity could not be taken, while the gate still reported everything passed; the move that replaced the redirect was itself unchecked.
* **`notes.md` is ignored.** RELEASING.md says to write it at the repository root between `make check` and `make dist`, where, untracked and unignored, it joined the tree identity and invalidated the stamp the gate had just written. One wasted full gate per release.
* **A hung CI job ends by itself and says what hung.** The Windows build job carried no `timeout-minutes`, so GitHub's six-hour default applied and a step that takes 75 seconds ran for 44 minutes. Every job is bounded, every step that builds or tests is bounded, and every `go test` carries `-timeout`, sized from the slowest package rather than the lane. Two tests hold all of it over the workflows and the gate script.
* **A whitespace-only model reply keeps its place.** Whether an entry appears at all was decided in two places by two different rules, so the number of blank lines on screen depended on which path drew it.

## v0.143.1

Bedrock refused every turn over one MCP tool.

**Fixed**

* **A tool with no description no longer stops every Bedrock turn.** Converse refuses the whole request when any tool's description is empty, and an MCP server may advertise a tool without one. With about 258 tools connected, one such tool made every Opus turn on Bedrock fail with a 400 naming `toolConfig.tools.256`, while the Anthropic API accepted the same list. The tool's name is now sent as its description. The Bedrock adapter has passed descriptions through unchanged since v0.1.0, and MCP tools have reached it since v0.2.0.
* **A tool name Converse refuses is sent under one it accepts.** Converse accepts 1 to 64 characters from `[a-zA-Z0-9_-]`. An `mcp__<server>__<tool>` name can be longer, or carry a dot or a space from a server's key in config.json. Such a name is sent with other characters replaced by `_`, cut to fit, and ended with a hash of the full name, so two names that differ only in the part that was cut stay distinct. Earlier calls in the history are sent under the same substitute, and a call the model makes under it runs the tool it names. Permission rules, hooks, and the transcript still see the original name.
* **An MCP tool whose input schema is not an object is skipped, with a warning.** MCP requires an object there, and Converse refuses anything else for the whole request. The warning names the server and the tool, and the server's other tools stay available. A missing or `null` schema, or an object that does not state `"type"`, is still accepted, and Bedrock is sent an object for it.

## v0.143.0

What a start shows, and what it stops claiming.

**Changed**

* **Neither the terminal banner nor the window's splash names a version any more.** The number they printed was the running binary's own, and that is not always the one that ends up serving: where a process cannot replace itself it hands over to a newer staged copy a moment later. For as long as somebody had an MSI install the terminal said `v0.133.0` over a session served by `v0.141.0`, and the window named the version it was about to stop being. Answering "what am I running" is the whole of what a banner version is for, and it was getting it wrong. `/version` asks the daemon, which is the process that answers for what is running; `localcode version` answers for the binary.
* **The splash's version label is filled in by a handoff instead**, the moment it knows which build is coming up, which is the only moment a number there means anything.
* **The terminal says what it is doing while the prompt is not there yet.** Building a daemon takes as long as its slowest part, and the parts are not alike: reading a config is instant, and one MCP server that does not answer outlasts everything else put together. It now prints each step — reading configuration, opening model providers, loading sessions, loading skills and commands, restoring conversation history, and each MCP server by name — so a slow start can be told from a stuck one. The window has shown these since v0.88.0. `--headless` still prints none of it, for the reason it skips the banner: it runs unattended into a log file.

**Fixed**

* **The splash's hooks were guarded by name rather than by definition.** `lcVersion` also matched `lcVersionX`, so renaming one kept every test green while the call reaching for it found nothing — and a webview `Eval` that finds nothing says nothing, so the splash would have quietly stopped updating. The names Go calls and the functions the page defines are now checked against each other, with commented-out definitions not counted as definitions.

## v0.142.0

A Windows report: skills refused every start, on a version that reads them.

**Fixed**

* **A start that is going to hand over no longer builds a daemon first.** On Windows the MSI installs `localcode.exe` into Program Files and puts Program Files on PATH, so that copy cannot be written without elevation and every update goes to a staged copy under the user's cache directory instead. Every start from then on runs the old binary, and what it did first was read the config, connect to every MCP server (spawning each as a subprocess), load the skills and custom commands and open the session store — then throw all of it away and hand over. It now looks for the staged copy before any of that, and a machine with nothing staged pays one extra `stat`.
* **A build that is not a version no longer runs the staged copy to ask what it is.** An unstamped build calls itself `dev`, and no release is newer than a thing that is not a version, so the answer was already no. On the other handoff the same missing check was a hole rather than waste: a `dev` build would take the staged copy's version as its own baseline and install over itself at startup. Both handoffs now ask one shared refusal.
* **One directory read twice said everything twice.** A Windows shell opens in the home directory, so localcode started there has a project root and a person's root that are the same directory, and both were handed to the skill and command loaders. Loading twice cost nothing, but refusals are gathered before the duplicate check, so seven skills that could not be read reported fourteen lines. The line above them named the same path twice as well.
* **A `SKILL.md` written in Notepad is read**, which was fixed in v0.134.0 and is now covered by a test in the words of the report: the file begins with a byte-order mark and ends its lines with CRLF. The report came from a machine running v0.141.0 and seeing v0.133.0's refusal, because the launcher on PATH is the one that prints it.

## v0.141.0

Finding a word in the conversation, and four rounds of review of it.

**New**

* **Ctrl+F, or Cmd+F, finds a word in this conversation.** A bar above the transcript marks every occurrence and moves to one of them. The desktop window had no find at all — there is no browser around it to provide one — and the binding is taken in the browser too, over the browser's own.
* **It searches backwards.** The first match is the newest — the last place the word came up — and inside one message its last occurrence comes first, so the matches walk up the screen. **older** goes further back, **newer** comes forward, both wrap; Enter is older, Shift+Enter is newer, Esc closes and puts the focus back in the prompt box. The buttons say older and newer rather than carrying arrows, which mean "further down the document" in every other find bar.
* **Everything a message holds is searched**, prompts and replies and thinking blocks and tool calls and their results and reviews and errors, case ignored. A tool result that is folded shut is searched too, and landing on a match inside one opens it: a path or a stack trace in there is exactly what a find is for. The furniture the transcript draws for itself — the turn separator, the banner that says a long conversation was opened at its end — is not searched, or every turn would match the word "you".

**Fixed, in the four rounds before it shipped**

* **A turn ending under an open bar marked the transcript a second time.** The refresh emptied its list of marks before the search that unmarks by walking that list, so the marks stayed in the transcript out of its reach and the next pass marked over them: one more nested layer per turn, two of them claiming to be the current match, and the whole stack orphaned when the bar closed.
* **A cancelled turn searched the transcript it was about to write**, so somebody looking for the word "cancelled" was told there were no matches at the moment one appeared.
* **Closing the bar took the focus even when there was no bar to close**, which pulled it out of the session filter on every conversation switch.
* **A line drawn outside a turn was never searched.** Three handlers named the refresh by hand and every one-off writer was missed. The list is gone: the transcript asks for the refresh itself when it draws a line, the refresh is coalesced so it cannot run before the writes it was called about, and a step that finds the transcript a different shape than the search remembers searches again.

## v0.140.0

Named groups for the session panel, and four rounds of review of them.

**New**

* **Sessions can be put into named groups.** Which groups exist, what order they are drawn in and which session is in which live on the daemon, so the browser and the desktop window show the same panel and all of it survives a restart. Whether a group is folded shut is the one thing kept in the browser instead: that is about the panel in front of you, not about the group, and a second window folding one should not fold it in the first.
* **Ungrouped sessions are drawn first, above every group, with no header of their own.** Somebody who has made no groups sees exactly the panel they saw before this existed, which is the test of whether it was safe to add.
* **Drag a card onto a group's header or among its rows to put it in that group**, and up among the ungrouped rows to take it out again. A folded group's header is still a drop target, and carries the light of whatever it is hiding — a session waiting for a permission answer inside a folded group is not a session you have lost.
* **`GET`/`POST /api/sessions/groups` and `POST /api/sessions/{id}/group`.** The list is submitted whole, the way the panel order already was. A rename must say so: a group records its members by name, and the only trace a whole-list submission leaves is that one name went and another arrived — which is equally what deleting one group and making another looks like. Guessing between them empties a group silently, so the caller says which it did.

**Fixed**

* **A card dragged downward across a group boundary landed above the row it was dropped on.** The panel draws ungrouped rows first and then group by group, so once any group existed the order the list was in and the order the rows appeared in were two different lists — and every drag picks a side by comparing two positions. The list is kept in the order it is drawn in now, which is also the order that goes to the daemon.
* **A drop that was refused left the card in the group that had just refused it.** The rollback snapshot was aliased by the reorder it was taken for, so putting the list back put back the very object the drop had written through.
* **A drop whose group move was saved and whose order was not put the panel back to a state the daemon had already contradicted.** It asks the daemon what it holds instead.
* **A group named `constructor`, `__proto__` or `toString` drew folded shut on the day it was made and never opened.** The folds were looked up on a plain object, which answers for names every object already has.
* **Archiving a conversation cleared which group it was in.** Nothing else archiving touches is destroyed — the title, the workspace, the list rank all come back — so this comes back too.
* **The same session read differently through different accessors.** A stale group was corrected on the way out of four readers and not the others; it is corrected once at load instead, and nothing is patched on the way out.
* **A body with no `names` field deleted every group**, because the route takes the whole list and a missing field read as an empty one.
* **A group name of spaces was trimmed, and the empty result read as "take it out of its group".** A typo answered with a silent unfiling. Names are matched exactly.
* **A failed disk write was answered `400`,** telling the browser to correct a request that was never wrong. Which kind of refusal it was cannot be read off an error's shape, so the store marks its own.
* **A `groups.json` that was missing was read as "there are no groups", and every session was taken out of its group and the file rewritten to say so.** A file that is absent is not a statement about what was in it. At startup the list is now the file's names plus every name a session is still in — so a half-written change heals, a lost list is rebuilt from the memberships, and the only thing that cannot be put back is a name the store would refuse to create.
* **Deleting or renaming a group left its fold behind,** to fold a later group of that name shut for a reason nobody could see.

## v0.139.0

Three things an agent can be told that only opencode could say, and the review of them.

**New**

* **An agent can be given its own tools, its own permission rules and a cap on how long it may go round.** `AgentConfig` had four fields — profile, description, prompt, tools — and none of those three, so opencode's most documented workflow could not be expressed here at all: a `plan` agent that may look and not touch, beside a `build` agent that may do anything. The only choice was global read-only or global read-write.
* **`agent.<name>.tools`** is an object of switches there and a closed allowlist here, which are mirror images — read one as the other and `{"write": true}` says "write and nothing else". The non-inverting reading is every registered tool minus the false ones, computed where the turn's allowlist is already decided, since the config package never sees the tool registry. A switch naming a tool localcode does not have is said once rather than on every turn.
* **`agent.<name>.permission`** takes the same shape as the top-level block and the same parser. The agent's name reaches the decision pinned to the turn's context, beside the Smart Agent pin that exists for the same reason: one answer for the whole turn even if the config is edited while it runs. An agent's rule wins over the global one when it matches, including over a `deny` — that is what makes a key one agent has and the others do not — and an agent rule that does not match this call falls through to the global one rather than suppressing it.
* **`agent.<name>.steps`** (and `maxSteps`) caps agentic iterations. At the cap the next request carries no tools, so the model answers in text rather than the turn failing, and anything a non-compliant server sends back anyway is dropped rather than run.

**Fixed**

* **opencode has two vocabularies for tool names, and this shipped with three hand-written copies of one of them.** In a `permission` block `edit` means every file modification and there is no `write` key; in a `tools` block `write` and `edit` are separate tools, which opencode's own docs switch off together to make a reviewer. There are two tables now, named for the block each belongs to and sitting next to each other, and the top-level `tools` translation stops folding `write` into `edit` — which had been refusing more than the file asked for.
* **`"tools": {"task": false}` denied one of the three delegation tools.** A switch wrote a rule for the first tool it named instead of all of them, so the file switched delegation off and delegation ran.
* **A permission decision asked for outside a turn was answered with `default_agent`'s rules.** Nothing that has no persona should be judged by one persona's overrides, and it cut both ways: a default agent allowing bash made a pin-less check allow it over a global deny, and one denying bash refused work the global rules permitted. Such a decision is now the top-level rules alone.
* **Running a skill by path did not say whose work it was** — the one permission path in the program that did not — so an agent whose own block denied `read_file` read the file anyway.

## v0.138.1

Two independent reviews of v0.138.0 and seventeen fixes. The first of them is why this is a patch release rather than a note in the next one.

**Fixed**

* **localcode would not start on a machine that also had opencode installed.** A key localcode cannot honour is refused, which is right for a file somebody wrote for localcode and wrong for a file they wrote for another program — and opencode's own configs routinely carry `lsp`, `formatter` and `share`. A working `~/.localcode/config.json` two directories away made no difference. A refusal from an opencode file is now said out loud and that file is set aside; a refusal from localcode's own config, or from one named with `--config`, still stops everything. Two spellings of one opencode file in the same directory is the same kind of problem and is treated the same way.
* **Reading an opencode config could change how an existing one routes.** Every `opencode:` profile is held back from the Smart Agent lane scan, not only the per-agent ones, and the `default_profile` fallback is consulted among the profiles that may take a lane. Without both halves, a file that sets `model` handed its model back for every lane whose markers matched nothing — which is every lane when somebody's own profiles are local models the heuristic cannot classify — and flipped `Solo` with it, changing what the main model is told. With nothing hand-written to route to, the file's own model serves; a profile synthesised for one agent never does.
* **`"tools": {"write": false}` beside `"permission": {"write_file": …}` was accepted.** The collision check compared literal key text, while `write` becomes `edit`, which covers `write_file` — and resolution prefers the exact name over the alias, so the file denied edits in one spelling and allowed them in the other. The check now compares what the two keys cover.
* **An ordinary opencode repository could not be read.** An agent that names no model stopped the whole config loading, and that is most of the agents in an opencode file; it takes the default now, which is what `ResolveProfile` does for it anyway. A name that resolves to nothing is still refused, because a typo is a name. And a project `opencode.json` carrying only `"model"` was set aside for naming a provider "this config does not define" — the ordinary opencode layout, with credentials in the global file — when whether a provider exists is the merged configuration's question and `Validate` already asks it there.
* **A provider whose key lives in an environment variable.** opencode names the variable rather than the key, which is the one thing substitution cannot do on its own. Writing a placeholder and expanding a second time substituted values that came back from the first; normalising before substitution instead made every value the normaliser *reads* — a model string, an npm name, a base URL — unrecognisable when it was kept in a variable. Neither: the variable is reported and applied to that field after the document is decoded.
* Refusals collect and are reported together instead of one per start; they quote what the file contains, so `"snapshot": true` is accepted rather than refused with a sentence about `false`, and a `share` that is not a string is quoted as written; the agent refusal names `mode` when the file says `mode`; a `whitelist` no longer rejects the model it lists and a `blacklist` no longer lets through the one it forbids when a `models` block renames what it serves; the two MCP spellings are joined when their server names are disjoint and refused only on a shared name; and the same bytes give the same message, which they did not while a map was walked in map order.
* A file that was set aside is reported as a file rather than under "ignored keys", which had told people localcode read the rest of it.

## v0.138.0

A config file written for [opencode](https://opencode.ai) is read where opencode keeps it, and its spellings work written into a localcode `config.json` too. Nothing an existing config.json says changes meaning: an opencode file is always merged *under* the localcode file of the same scope, and localcode still writes only its own.

**New**

* **The files, in the order each is laid over the one before it:** `~/.config/opencode/opencode.json`, whatever `OPENCODE_CONFIG` names, `~/.localcode/config.json`, `<project>/opencode.json`, `<project>/.localcode/config.json`. Both programs' own precedence survives that interleaving, and it makes the guarantee structural rather than careful. `opencode.jsonc` is found as well; both spellings in one directory is refused, since ordering them would leave one file read by nobody. opencode walks up from the current directory to the nearest git directory to find its project file and this does not — localcode has already decided which directory is the project, and a second opinion would be a way for the two to disagree about which repository is open.
* **`provider`, `agent` and `model` arrive together, because they only make sense together.** opencode writes a provider as an npm package and a base URL, a model as one `provider/model` string resolved against a catalogue, and an agent as a model plus a prompt; localcode writes a provider as a type and an endpoint it was given, a profile as a provider and that provider's own model id, and an agent as a pointer to a profile. The translation invents nothing: the client comes from the package name, the endpoint from `options.baseURL`, the key from the variable the file names for it, the limits from the `models` block. A `model` whose left half names no provider the file defines is refused, because the only way to answer it would be a catalogue lookup, and localcode reaches models directly. The split is at the first slash and only the first, so `muse/account/muse-glimmer-30b` keeps its own.
* **`mcp`, `tools`, `compaction.auto`, and the rest of the spellings that mean the same thing.** `mcp` is `mcp_servers`; `tools` with booleans is `permission` with decisions; `compaction.auto` is `auto_compact_enabled`.
* **What localcode cannot honour is refused at startup, naming the key and saying what will not happen** — `lsp`, `formatter`, `plugin`, `server`, `share`, `snapshot`, `tool_output` and the others. What changes nothing is accepted and named on stderr. A file that is half obeyed should say which half, and "accepted and quietly ignored" is how a safety setting comes to be written down and not enforced.

**Fixed**

* **`{"mcp": …}` loaded with no servers at all.** The MCP entry rules shipped in v0.137.0 and no real opencode.json could reach them, because the block is called `mcp` there and `mcp_servers` here.
* **`{"tools": {"bash": false}}` loaded and bash ran without asking.** That is how opencode takes a tool away, and it was accepted and ignored — the fail-open direction, in the one key somebody writes when they mean to take something away.
* **A root that lost with skills in it now says so.** The first of `.claude`, `.opencode`, `.localcode` that exists wins whole and nothing is merged across them, which stays. But reading an opencode config makes a repository carrying both `.opencode` and `.localcode` an ordinary arrangement, and `.opencode` comes first — so running opencode once in your own repository left your `.localcode/skills` unread with only the winner named. The loser is named too now, and only when it had skills or commands in it.
* **A profile synthesised for one agent no longer becomes a Smart Agent lane.** `bestMatch` classifies by model id and takes the first by name, so an `agent.quick.model` line would have made that model the quick specialist for every grep and build in the roster, and flipped `Solo` with it — which changes what the main model is told. The profile synthesised from the root `model` is not excluded: that one is the file's model.
* **opencode's `options.baseURL` always carries the version segment**, and localcode's `anthropic` `base_url` is a host root while its `openai-compat` one must end in `/v1`. Copied verbatim into an anthropic provider that was `/v1/v1/messages` — a 404 anybody would read as a dead key or a wrong model name.

## v0.137.0

Reading a config file written for opencode, which is the first half of that work: where the two tools mean the same thing, localcode now accepts opencode's spelling, and where they mean different things it says so rather than guessing. Nothing an existing config.json says changes meaning.

**Fixed**

* **`"permission": {"edit": "deny"}` left `write_file` wide open.** opencode's `edit` covers every file modification; localcode's is one tool of two. The file said the agent could not modify files and the model overwrote anything it liked, with nothing on screen or in a log to connect the two. opencode's names reach localcode's tools through a table now, and the table can only narrow — where more than one entry covers a tool the strictest wins, and a rule written under localcode's own name beats any of them when it matches.
* **A bash `allow` rule was trusted under a shell that does not split commands the way it was decided.** The rule is resolved by cutting the command line at POSIX operators and requiring every piece to be permitted, which is what keeps `git *` from also allowing `git status && rm -rf ~`. Under `cmd.exe` a backslash escapes nothing and `&` still separates, so `git status \& rm -rf /` is one piece to the splitter and two commands to the shell, and the second ran unread. This needed no configuration to reach: it is any Windows machine with no `sh` installed. An allow is now trusted only where the split is the shell's, and becomes an ask everywhere else. Deny is untouched, and `skip_permissions` does not reach it.
* **`{file:...}` became the value.** It is opencode's placeholder and localcode does not expand it, so `"api_key": "{file:~/.keys/anthropic}"` was used as an API key exactly as written, and the same text in an MCP header was sent to that server. Refused by name now, with the working spelling in the message. `{env:NAME}` is unchanged and is already the same on both sides.
* **A server switched off with `"enabled": false` started anyway**, and `cwd`, `timeout` and `environment` were parsed and dropped. An MCP entry written for opencode now starts the server it describes, and an unrecognised `type` is refused rather than guessed at from whether a URL is present.
* **`"autoupdate": false` was heard as saying nothing**, and saying nothing means on — so a file whose whole purpose was to stop the binary replacing itself did not. Air-gapped and pinned installs are exactly where that file gets written.
* **A model id with the provider on the front of it** — `"anthropic/claude-sonnet-4-5"`, which is how opencode names a model — loaded, validated, and was sent with the prefix still attached. Refused where the prefix names a provider the config defines; a slash in an ordinary model id, which is how OpenAI-compatible servers name their own, is left alone.

**New**

* **Both of opencode's other spellings of `permission` are accepted**: a bare `"ask"` at the root, and an object of patterns per tool. Both used to stop localcode starting, and the object is most of what opencode's own documentation shows. The object keeps its file order by being walked rather than decoded into a map, which was the objection the array form was chosen over.
* **A permission key that names nothing is refused**, with the list of what is accepted — so a typo in a security rule is a message at startup rather than a rule that quietly matches nothing. Keys naming opencode tools localcode has no equivalent of are listed by name and accepted as the vacuous rules they are.
* **`shell`, `default_agent`, `instructions` and `subagent_depth`**, with opencode's spellings, because each is a thing worth having and the name was free. `instructions` refuses an entry that leaves the project or names a URL: instruction files are text the model follows. `subagent_depth` unset is 3, the limit that has always been enforced; opencode's own default is 1, which is written down where somebody moving a file between the two will read it.

## v0.136.0

**Fixed**

* **The desktop window on Windows could update itself into the terminal interface, permanently.** A release archive carries the console `localcode.exe` and only ever that — the window is CGo, built by CI, and ships in the MSI alone — and a startup update wrote that file over whatever binary the process was started from. Under the window that is `localcode-gui.exe`. Nothing compared the two, so the file answering to the window's name stopped opening a window: it reported the new version correctly and started the terminal interface, every time, with nothing on screen connecting the two. It needed the install folder to be writable, which is an elevated shell or a relaxed ACL; the staged copy carried the same untruth one directory along, since it was named after the running program rather than after what was inside it.
* The install folder's permissions were never the question. What the file is, is. A window is staged beside rather than replaced now — the Program Files case, arrived at without the permission check — and a console payload is refused any path whose name says it is the window build, which catches the staged copy too.
* **A binary named `localcode-gui` with no window in it says so.** The explanation was already written and only somebody who typed `--gui` ever saw it; the person who double-clicked the desktop program and got a prompt saw nothing. It goes to stderr, never to stdout, because `<path> version` is parsed whole by the update check.
* **The release check now reads the thing the file exists for.** It took three facts out of `go version -m` — the version stamp, the commit, a clean tree — and not the build tag, so a console build passed as `GUI_EXE` would have shipped a desktop install with no desktop and passed every check. It reads the tag and the subsystem flag from that same output now, and the subsystem out of the PE header itself, which is the answer that survives the build settings being stripped.

## v0.135.0

**New**

* Paste a screenshot into the prompt and the model sees it. Not the drop-a-file path and it could not be: a drop uploads bytes and hands the model a filename to read, which works for text and cannot work for a picture. What is pasted is what is sent — no resize, no re-encode — and the desktop window is this same page, so it works there too.
* PNG, JPEG, GIF and WEBP, and ten megabytes for one message counting every image in it together. Both are checked as you paste, naming the type or the limit, rather than after a turn has started. Only what all three backends accept, because an image localcode takes has to be sendable wherever the conversation goes next: a model switch mid-conversation must not turn history into something its own provider cannot express.
* **Nothing is declared in `config.json`, because nothing could be.** Which models have vision is not knowable here — a list is wrong the day a new model ships, and what a Bedrock account allows is in neither the SDK nor this repository. So the image is sent and a refusal is read: the turn fails saying that model appears not to accept images and suggesting `/model`. It is the shape `reasoningRejected` already uses for a rejected thinking parameter. A local server without vision often never says "image" at all — it rejects the shape, because a text-only endpoint declares content as a string and an image makes it an array — and that complaint is the refusal in the only words such a server has.
* A pasted image is stored in the conversation, so it survives a restart, which is also why a session log with images is much larger than one without. Compaction drops them and says how many: an image cannot go into a text summary, and carrying one through would defeat the point, so the model keeps knowing a picture was discussed without still holding it. An image after the compaction point comes back whole.
* Message content was already a block list, so an image is a kind beside text, thinking, tool_use and tool_result rather than a new shape for messages. The bytes stay decoded in the block: two adapters want base64 on the wire and one wants the bytes, and the session log base64s them on its own, so no hand-rolled encoding sits between the forms.

## v0.134.0

**Fixed**

* A skill written on Windows was rejected as having no frontmatter. The check compared the file against `---\n`; a Windows editor ends that line `---\r\n`, and Notepad puts a byte-order mark before it, so a `SKILL.md` that plainly began with `---` was refused as "missing YAML frontmatter (must start with `---`)" — every skill written on Windows, with the author told the file did not start with the line it started with. The report came through `/skill <path>`, whose `Available:` was empty for the same reason: nothing in that user's skills directory had ever loaded.
* Custom commands had the subtler half. A command with no frontmatter is not an error — the whole file is the body — so a CRLF command did not fail: it lost its `agent:` pin and its description, and sent its YAML lines to the model as the first lines of the prompt.
* One normaliser now strips the mark and the carriage returns, and the commands package reads through it rather than keeping a second copy that would drift. The tests feed the Windows bytes in directly, so the case runs on every platform; the byte-order mark that served as a malformed example until now moves to the side of files that load.

## v0.133.0

**Fixed**

* A download that is not an installer no longer reaches the installer. A mirror's `update_url` named a Bitbucket browse page rather than its raw directory; the page embeds the file names, so the listing scan found the MSI, resolved it against the browse path, and downloaded the file's browse view — 38 KB of HTML. With no `.sha256` beside it, the page was saved as `.msi` under a "could not be verified" warning and handed to Windows Installer, which was the first thing to notice. The mirror was fine; the raw URL serves the exact bytes under every request shape. Each of the four containers localcode ships begins with fixed bytes, and a downloaded asset is now checked against the one its name promises, beside the checksum, before it is renamed into place. `Content-Type` goes into the refusal as evidence — `text/html` is what the operator needs to see — and is not the verdict, since a file server that labels an `.msi` as `text/plain` is ordinary and the bytes are still fine. The refusal names the size, the type, the visible `<!DOCTYPE`, and the browse-versus-raw cause.
* An older MSI installs over a newer one. Windows Installer refused with "a newer version is already installed", which only ever sent people to Add/Remove Programs first — the same outcome with an extra step — and somebody who has to go back a version has a reason. The Upgrade table now removes a newer product the way it removes an older one, and the launch condition that blocked is gone. The permission lives in the package being installed, so it reaches every version from this one on and none before it.

## v0.132.0

**Fixed**

* A project's `.claude/skills` went unread, and the root chain was not why — `.claude` wins it outright. The loaders resolved the project root once, at wiring time, from the process's working directory. On the Windows desktop that is almost never the project: the window this was reported from named its workspace `C:\Program Files\LocalCode`, so whatever went into the project's skills directory was never going to load. Custom commands came from the same place and had the same bug.
* The file already knew the answer two hundred lines up: `/reset-skills` reads the live workspace, and says in its own comment that reading the start directory was a bug. One question with two answers, and the startup one was wrong. There is one answer now, and both paths call it.
* A workspace named after startup reloads the project's skills and commands rather than serving the start directory until somebody types `/reset-skills`. What the start directory means was worth getting right rather than papering over: before any session exists it is the correct project, because it is the default every session inherits — the defect was capturing that value instead of following it.
* A skill that cannot be parsed says so once, with its path and the reason: frontmatter that does not begin with `---`, a byte-order mark, a blank first line. It still never stops startup, and a directory that was never trying to be a skill stays silent.

**Records**

* Sessions that move their own workspace still share the daemon-wide skill and command list. Named here rather than left to be found.

## v0.131.0

**New**

* A shell escape at the prompt. Typing `!git status` or `!cat ~/abc.txt` runs it in the session's workspace and puts the output in the conversation, without reaching a model on the way in. The model sees the output on the next turn, with the transcript showing the person ran it — somebody runs `!git status` so the next thing they say can be about it. `!!` sends an ordinary message beginning with `!`, a lone `!` says what to run instead, and a failure shows its exit status so a typo never reads as an empty answer.
* It does not consult the permission rules, a `deny` included. That is what a shell escape is — a person typing in their own window runs what they could have run in their own terminal — and it is the one deliberate hole in an otherwise closed surface, so USAGE says so in the paragraph that introduces the feature rather than in a footnote.
* A model can never cause one. The route sits inside the guard that already keeps a delegated task's text out of every command path, and the test for it watches for a file the command would have created rather than for a string. The precedent is the repository's own: a custom command whose body splices a `` !`shell command` `` is already refused to `model_invocable`.
* Execution is the `bash` tool itself rather than a second way to run a command: the same shell, the same timeout, the same handling of Windows having no `/bin/sh`. Output is handed back whole, because neither the tool nor the turn loop trims it and trimming here would make `!` and the tool disagree about the same command.
* A `!` turn is held until idle rather than injected into a running one, since it appends history outside any turn.

## v0.130.0

**Fixed**

* `update_url` takes http at any host. The rule shipped a day earlier accepted http only to an address that could not be on the public internet, and it was wrong in the way inferred rules usually are: a closed network does not have to use the private ranges, and the deployment it was written for serves its mirror on publicly-allocated space, which no address check can tell from the internet. It refused the exact case it existed to allow. The address is no longer inspected and no name is resolved to decide it. The panel goes on marking an http source as unverified on every check and every install offer — stated rather than enforced, because it is the mirror's operator who knows what their network is.
* A Bitbucket Server `raw` directory reads as a listing. An internal Bitbucket publishes the installers in a repository, where the `browse` path is a file browser that draws its listing from JavaScript and links each name to another page rather than to the file. The `raw` path answers with git's own tree listing — mode, type, object id, name — which is not a page at all and is read the same way. It carries the ref as a query, and `ResolveReference` dropped it, so every download asked for a path on whatever the default branch happened to be. A listing's query now comes along to the files beside it when the name carried none, which changes nothing for a plain directory index.

## v0.129.0

**New**

* `update_url` may be `http`, to a host that cannot be on the public internet. A closed network mirroring the installers had to run an internal CA and get it into every client's trust store, because the setting was https only. The decision is made from the host, with no key to set: loopback, the private and link-local ranges, carrier-grade NAT, names that can only be internal, and names that merely resolve to such addresses — which is the case this exists for, a `mirror.corp.example.com` pointing at `10.0.0.5`. A name whose addresses are split across both is refused.
* A public host over http stays refused, because that is the guarantee still worth having: a config pasted out of a wiki onto a laptop in a café must not fetch an installer in plaintext from the open internet. Inside a closed network the person running the mirror is accepting that anyone already on it can substitute the file, and that the checksum beside it travels the same connection. The trade is theirs to make and must not be made by accident.
* The panel says so, on every check and every install offer, in a field of its own beside the source rather than folded into the address. The `.sha256` sibling is still read over http and still catches a truncated download, and the documentation says plainly that it authenticates nothing there.

**Fixed**

* The three ways `update_url` can be wrong now read differently: a public host over http, a name that will not resolve, and a scheme that is neither. All three used to say "must be https".

## v0.128.0

Three findings from an audit of process-global state, each with a test that runs at release.

**Fixed**

* A Bedrock client outlived the credentials it was built with. The comment at `clientFor` says a failed load is deliberately not cached, so a wrong AWS profile can be fixed without a restart — and the code delivered only that half. A load that succeeded was cached forever, so when the SSO session behind it expired, every later request failed with `failed to refresh cached credentials` and re-running `aws sso login` did nothing: the process still held the client built with the dead session, and only a restart cleared it. The client is dropped now when the failure means it can no longer authenticate, and only that client — requests run concurrently and another may have rebuilt already. The decision is a function of the error alone, so a test calls it with any error value and no AWS, no network and no credentials. It spares throttling, validation, model errors and cancellation, because rebuilding the SDK client on every rate limit would be worse than the bug it fixes.
* Both clients read the agent roster once and never again. That is not only a label going stale across an update handoff: the roster is not static, and turning Smart Agent on or off changes which agents exist, so the dropdown could offer an agent the daemon now refuses or omit one it would accept. Refetched on reconnect and on a switch that actually flipped, rather than polled.
* `/reset-mcp` replaced `Config.MCPServers` with no lock, from two places. Benign only because nothing reads that field on another goroutine today; one reader on a turn or handler goroutine would have made it a data race, and a map race in Go is undefined behaviour rather than a stale read. It goes through a setter and a snapshot now, the way the other runtime state does.

**Records**

* The audit that found these could not explain the incident that prompted it: a turn on an on-prem Muse profile that reached Bedrock once, with the agent dropdown correct, no fallback line, no delegation prefix, and a restart curing it. Every mechanism that can put a turn on a different provider than the clients show either persists across a restart or moves the display with it. The one that fits — a custom command's `agent:` pin against a command file edited mid-process — requires the prompt to have begun with a slash, and it did not. Recorded as unexplained rather than closed.

## v0.127.0

**New**

* A text size per place, not one size for the whole page. Typography had three faces and a single size that moved all nine steps together, so bringing code down a notch brought the transcript down with it. There are now three trims beside the overall size — reading, interface, code — and each step is its pixel value times the overall size times its trim. At 1 and 1 every computed size is exactly what it was, and a size stored before this change still sizes everything the way it did.
* A trim reaches steps, not faces, and it cannot be otherwise: CSS `font-size` cannot depend on the `font-family` an element inherited. That leaves a seam worth naming rather than hiding — an id set in monospace inside an interface row, like the session id in the header, follows the interface trim rather than the code one. The control labels, the stylesheet's own comment and USAGE all say so.

**Records**

* Three of the nine scale steps — `--t-ui-l`, `--t-sub`, `--t-head` — are defined and scaled and read by no rule anywhere, and have been since the scale was written. They stay that way: wiring one now would change sizes nobody asked to change, and deleting them would shrink the nine-step contract for nothing. The comment claiming every size is one of these nine now says which six are used, which is the half of it that was misleading.

## v0.126.1

Documentation only. No behaviour changes.

**Fixed**

* The configuration reference had drifted from the code it describes. An audit read USAGE.md against the source through five lenses; 42 findings survived an adversarial pass and 39 are corrected here, the five skips recorded with the line that settled each.
* `keep_going` is two different keys and had one row, which described the per-profile int — so a reader who followed the reference and wrote `"keep_going": 3` at the top level got a config that would not unmarshal at all. Both now have a row, and each names the other as the different setting it is.
* Five more top-level keys had no row anywhere in the reference table: `repeat_limit`, `orchestrate`, `auto_update`, `verify_command`, `network`. The last of those also never said that a project's `network` block replaces the global one wholesale rather than merging with it.
* The `Debate` tool was listed as needing no permission. `RequiresPermission` returns true unconditionally and that prompt is the feature's whole confirmation step, so a reader who believed the table thought rounds of model calls ran unasked.
* A background task was named as a turn with nobody to ask, in two places. `WithUnattended` has exactly two call sites — a scheduled run and `localcode run` — and neither is a task. Both passages now say what a task does instead: its question is mirrored into the conversation that started it and waits there.
* `model_invocable` was written as a session setting and is daemon-wide. `show_thinking` and `show_timestamps` were described as making two clients draw the same thing, when only the Web UI and the desktop window draw either.
* The Contents sent `/usage` to the top of the document, because the title takes that slug first; and it listed a subset of five parts' sections with no marker saying so, hiding the only place nine commands are documented. A blank line split a permission table so four of its five rows rendered as raw pipe text.

**Now stated**

* A permission `decision` that is not exactly `allow`, `ask` or `deny` refuses the config at load and the daemon does not start. Before v0.123.0 an unrecognised value fell through to execution with no prompt at all, which is the hole that closed.
* An answer to a background task's mirrored permission question belongs to the task that asked, not to the conversation it was answered in.

**Guards**

* Every top-level field of the `Config` struct must have a row in the top-level reference table, checked by parsing that one table and comparing it against the struct by reflection. The existing guard is satisfied by a mention anywhere in 2778 lines, which is how six keys sat in the struct with no row. The exemption list is empty and checked in both directions: a name there for a key that has a row again fails until the exemption is removed.

## v0.125.0

**New**

* A clickable scrollbar in the TUI, behind `"mouse": true`. The transcript could only be scrolled by keys, and the alt screen takes the terminal's own scrollback away, so somebody who did not know `PgUp` reported that scrolling did not work at all. The arrows move a line, the track a screen, and the thumb drags — keeping the grab, so the pressed row stays inside the thumb rather than the thumb jumping out from under the pointer. Off by default, because the cost is real: mouse reporting hands the terminal's mouse to the program and a plain drag stops making a native selection, though Shift still does. Reporting is requested only while the switch is on and the transcript actually overflows, so a conversation that fits leaves the mouse alone entirely. The switch is read from the config on the machine running the TUI, never from the daemon — over `--server` a remote daemon would otherwise be deciding whether your terminal gives up its mouse.
* The settings window is in tabs, and sets the type. Four groups — agents, turns, updates, typography — because the modal had grown past the point where another block could be added to it. The typography tab sets the three faces and the text size, and takes effect on the next frame: the stylesheet was already tokenised, so the change is a custom property on the root element. The nine-step scale is multiplied by a factor rather than re-derived as ratios of a base — the steps are not a clean series and rewriting them would have moved sizes nobody asked to move, so at a factor of 1 every computed size is exactly what it has always been. The choice lives in the browser beside the zoom factor, for the reason zoom already wrote down: a comfortable size belongs to the person and their screen, not to the window, and not to a daemon on another machine.

**Fixed**

* Escape with the settings window open cancelled the running turn as well as closing the window. Opening settings mid-turn, changing nothing and pressing Escape is not a request to throw the turn away; the document handler now stands down while the window is open, the way it already did for a permission request.

**Guards**

* Every setting is reachable through exactly one tab, checked against the shipped markup rather than a list of ids, so a setting added later without a tab fails by name instead of disappearing.
* The scrollbar's geometry is a pure function of the layout — which cell is an arrow, where the thumb sits — so a test feeds coordinates in and reads an action out with no terminal and no render, and the drag test grabs the thumb away from its edge, where an absolute mapping and a relative one finally differ.
* The typography read that runs before first paint is a second copy of the module's, so a guard compares their storage keys exactly. Quoted rather than by prefix: a substring match passes when the head script reads a longer key that merely starts the same way, which is the drift it exists to catch.

## v0.124.0

**New**

* A skill file can be run by pointing at it, without installing it. `/skill <path>` reads that file, parses it as a skill and runs it exactly as a registered one runs — same model text, same frame — and registers nothing: the next turn does not have it, `/skill` does not list it, and completion does not offer it. Until now a skill had to live at `<root>/skills/<name>/SKILL.md` to exist at all, so a file somebody already had could only be run by copying it into place and reloading. A registered name wins over a file of the same spelling, `~` expands, a relative path resolves against the conversation's workspace, and the file does not have to be called `SKILL.md`. A bare word is still a name: the path shape is the one the unknown-command route already uses, so `./scratch.md` is a file and `scratch` is a skill that does not exist.
* The boundary is the point of it. A skill body is instructions the model then follows, so a file outside the workspace goes through the same outside-read boundary `read_file` uses, rather than a second one written for the occasion — the `read_outside` switch, the broker's question, the remembered directories and the unattended refusal all apply unchanged. The question names the file and says its contents will be given to the model as instructions, because the consequence is not the same as reading a file into a tool result. A turn with nobody watching is refused rather than silently allowed, and without a registry to ask through nothing runs at all: a gate a differently-assembled loop can step around is not a gate.

**Fixed**

* A skill path was resolved with POSIX assumptions. `filepath.IsAbs("/work")` is false on Windows, where that string is rooted but has no volume, and the home directory is named by `USERPROFILE` rather than `HOME`. Both decisions take the platform as an argument now, the way `splitDoubleStarSep` does, so the Windows branch fails on a Mac instead of waiting for CI — which is the fourth time this repository has paid for the same lesson. A directory pointed at with `/skill` also answered with whatever the OS said about reading it, since the permission gate reads before the check does; it says the same sentence on both platforms now, and still answers "denied" rather than confirming what a refused path is.

* A symlinked skill directory was skipped in silence. `DirEntry.IsDir` does not follow symlinks, so `ln -s ~/skills/thing .localcode/skills/thing` produced a skill that was never loaded and never complained about. A symlink is followed now; one pointing nowhere, or at a file, is skipped the way a malformed skill already is rather than failing startup.

## v0.123.0

Five defects in how a conversation's permissions are decided, found by taking one user report seriously enough to keep tracing after the first answer came back "no such thing".

**Fixed**

* A message typed while a turn was running was answered by the agent the user had just switched away from. The daemon read the session once when the message arrived and reused that agent for every turn it chained, so a message queued behind a running turn came back from `finishOrTake` as a turn of its own and ran on the previous agent's tool allowlist, system prompt and model profile — while the session record and every client already showed the new one. Reachable with two keystrokes: Tab switches agent with no busy check, and the window is while the model is writing its closing reply, which is exactly when people type. The agent is now read fresh before every send, which closes the narrower race at handler entry with it.
* A permission rule whose decision was misspelled allowed everything it was written to forbid. `Decision` is a bare string, the registry's switch had cases for `deny` and `ask` and no default, and anything else fell through to execution with no prompt at all — overriding the built-in defaults that would have asked. `"denied"`, `"DENY"` and `"deny "` all did it. Refused at load, refused at the settings endpoint, and failed closed at the registry: deny rather than ask, because ask is downgraded to allow by `skip_permissions` and would reopen the hole. Near-misses are refused rather than folded into a valid value, since a prohibition someone wrote should not be rewritten into whatever the fold picks.
* A background task's approval became the parent conversation's after a restart. A task has no client attached, so its permission question is mirrored into the conversation above it and answered there; the mirrored event names who actually asked, and log replay ignored that and granted to whoever owned the log. The parent gained a tool grant and a remembered out-of-workspace directory it was never asked about, silently and across restarts.
* The status line went on naming the model of the agent just left. Which model a conversation answers on is kept per agent on the server, and both clients cached one copy with nothing saying whose it was — the Web UI already dropped the stale model from the usage report and left the conversation's own choice, which outranks it. Announced from the daemon next to the effort it already announces, and each client now compares the agent a cached choice was made for against the one in force.
* A metadata write that failed left the session changed in memory anyway. `Archive` says it two screens down — the file is the record; do not claim a write that failed — and puts its value back; `SetAgent` and six siblings did not. One helper now snapshots, applies, persists and restores, so the next setter added inherits the rollback instead of having to remember it.

**Guards**

* The two permission-decision rosters live in separate packages joined by a bare string conversion at the wiring, with nothing pinning that they agree. A guard in the one package that imports both compares them, so a fourth decision taught to one and not the other fails by name rather than arriving at the registry as a value it refuses.
* Release-verification tests for all five, driving the real surfaces: the HTTP API for the queued turn and the decision endpoints, the event log for the mirrored approval, the rendered status line and footer for the model name, and an injectable write failure for the rollback table — the last because making a directory unwritable needs a non-root POSIX account and does something else on Windows, which is a test that runs nowhere.

## v0.122.0

Eighteen items delegated across six isolated worktrees, plus the API written down and the terminal rendering markdown.

**New**

* The HTTP API has a reference, `docs/API.md`. Fifty-nine routes were registered and none documented, so the only way to learn the surface was to read `daemon.go`. The two things a reader most needs are at the top rather than in a footnote: there is no auth token, so anyone who can reach the `--listen` address has the whole API including shell execution, and there is no stated stability. The SSE event types are in it too, because what a client receives is as much the API as what it can call. A guard walks the registered routes and fails when one is undocumented.
* The terminal renders markdown. The browser has had a dependency-free renderer for releases and the TUI showed the same text raw. Headings, emphasis, code, lists, blockquotes, links and rules, written in Go rather than by adding this project's first markdown dependency — glamour would have brought goldmark, chroma, reflow and termenv into a module that cross-compiles to two more platforms and links a CGo GUI. Where the two renderers differ is written down: the terminal nests lists and the browser does not, the browser renders tables and the terminal passes them through.
* Elapsed time on the running tool, a bar beside the context percentage, search over the prompt history on **Ctrl+R**, and delete from the in-program session picker on **Ctrl+D** with a confirm.
* The Web UI filters the session list by title and by full workspace path, and has a reconnect button for MCP servers.

**Fixed**

* `/compact` can no longer be injected into a running turn. It rewrites what the model is holding, which is why the other three commands of that kind are held until idle, and it was not on the list — so a `/compact` from a second client, or from one that attached mid-turn, reached the model as chat text.
* Three claims in USAGE that the code does otherwise: session permission grants survive a daemon restart, the 200-entry recall cap is the Web UI's and the terminal has none, and the alias count was six when there are seven.
* The README described changing model as switching agent, which stopped being true in v0.117.0. Two stale comments with it: Bedrock does take an effort level, and the TUI does have `/new`.
* Both comparison pages were stamped v0.105.1 against a build on v0.121.0. Restamped in English and Korean, with a guard so the header stamp cannot fall behind the newest release again.

* An `edit` shows what changed. The result said "replaced 2 occurrences in main.go" and the conversation had to take that on trust; both clients draw a minus/plus diff now, collapsed by default so a fifty-line change does not push the conversation off the screen. Computed from the call's own arguments, so nothing new goes on the wire — which is also why a `write_file` that replaced an existing file shows only its new lines: the old text is not anywhere a client can reach, and inventing a wire field for it belongs in its own change.
* Code blocks are highlighted in the browser, with YAML and Markdown added to the languages already covered. Not in the terminal: that would mean a highlighting dependency, and the terminal renderer was written to avoid one.
* The Web UI shows tokens per model. Input and output are shown separately rather than summed into one comforting bar — they are not interchangeable and are not priced alike — and archived conversations are counted, because the tokens were spent whether or not the conversation is still open.

**Fixed, found while scoping**

* Answering one permission prompt closed another. The Web UI cleared its pending request on any `permission.resolved` without comparing the id, so with two outstanding, answering the second dismissed the first unanswered — and on log replay a request answered days ago closed a live modal. Both clients queue prompts now, oldest first, where the broker has always supported many and an Orchestrate fanout raises up to four.
* An orchestration stage drew a task row that opened nothing. Stage progress arrives on the task channel with an `orchestrate:<stage>` id, and neither client knew the prefix, so both built a row out of a zero-value task and the Web UI made it clickable to a session that does not exist. It reads as a line now.
* A debate with two reviewers named one. The event has carried the plural fields since debate rounds were added and both renderers read only the singular.

**Provenance and trust**

* A compaction summary is named as text this build's model wrote, rather than folded into the whole-conversation entry as external content from a tool result. Both construction sites carry it, so the label survives a restart.
* MCP pins record the server's declared version, which buys the case fingerprinting alone cannot express: a tool surface that moved under a version that did not. A pin file without the field migrates silently.

**Records**

* Six items in `docs/IMPROVEMENTS.md` described work as remaining that the code already did, `/redo` and all four debate parts among them. Corrected, each citing the file that proves it, with the cause recorded: nothing ties a record's status to the code it describes.
* Seven questions that were the owner's to answer are recorded as declined, with what each costs — signing certificates, a known-server registry, per-language validators, widening the rewind capture set, a retention default for orchestration children, turn-log compression, per-item pipelining. Two had already been decided in writing, in a source comment and a design document, while the record went on listing them as open.

**Coverage**

* Windows CI vets every package, and `cmd/localcode` runs all 75 of its tests there rather than 18 behind a hand-written filter — the shape that hides new tests by default. Its dead `SwapHandler` alternative went with it; it matched none of them.
* The `gui` check runs under `-race`, and the folder picker's cancellation has seven automatic tests instead of one that needed a real window.

## v0.121.0

Three defects that only Windows could see, and the CI that made it possible to see them.

**Fixed on Windows**

* Every `**` glob found nothing. The pattern the tool advertises first — `src/**/*.go` is in its own description — answered "no files match" for every input, with no error. A pattern reaches the glob through `filepath.Join`, which Cleans, and Clean ends in FromSlash, so every `/` the model wrote was a `\` before the split looked for a literal `/`. The suffix kept its separators and was compared against a name built with ToSlash; a backslash pattern against a forward-slash name never matches and never errors. It survived three platforms because on Unix FromSlash is the identity.
* A command killed at its timeout was reported as a command that failed. Unix kills with a signal, so there is no exit status and the deadline was found on the way through that branch; Windows exits a killed process with an ordinary code, so it read as `exited with status 1` — which a model treats as something to fix and retry rather than as work that needs narrowing.
* `localcode run --session` never closed its session log. On Unix the process took the handle with it and nobody noticed; Windows will not delete a file another handle holds, so the run's own directory could not be cleaned up.

**Windows CI**

* Every package with tests runs on Windows, in a job of its own so red is visible without blocking the release artifact. Twenty-four packages had never run there. 38 tests failed on the first run; three were the defects above and the rest were fixtures — helper binaries built without `.exe`, hook commands whose Windows temp paths bash read as escape sequences, `pwd` answering in Git Bash's spelling, a JSON payload searched as raw text, and mode assertions on a platform where the mode is not the permission.

**The gate, elsewhere**

* `scripts/check.sh` runs on ubuntu and macOS for every push and every pull request. It had only ever run on the machine a commit was written on, and both of this project's CI accidents were a check reporting success without checking.
* It found two on its first run: a search test measuring the machine for the third time, and an update fixture publishing no Linux assets, so the desktop-window test failed on Linux and nowhere else.
* A skipped check no longer counts as a passed gate. A full run on Linux skipped the macOS-only `gui` check and still wrote the release stamp.

**Guards**

* A decision that depends on the platform now takes the platform as an argument, in three places: the glob separator, the kill-versus-exit decision, and the test-helper extension. Each was invisible from the platforms that worked, and each is now reachable from any machine — the glob regression fails on macOS today, without a Windows runner.
* Five hand-maintained tables walked: the model-quirk table, `knownFamilies`, the prompt variants, the event type constants against all four consumers, and the terminal's own command list. Two carried a live defect — `gpt-oss` took the frontier prompt, and a new family's carry-on budget was discarded.
* Both permission tables, the error-classification phrase lists, `session.Switches()`, the hook events, and the nested config keys.

**Fixed**

* A Korean particle the clock regex ate before the stripper could see it: `3시에다가 확인` scheduled a prompt reading `다가 확인`, and `3시 에러 로그` booked `러 로그`.
* A request defect was retried and then sent down the whole fallback chain whenever its body happened to contain the digits of a status — a request id, a token count.
* A Bedrock credential hint that could never fire, misspelled against the SDK's own text and hidden by a second entry covering the same symptom.
* Eight things the documentation said that the build does not do, each read against the code first.

## v0.120.0

Two permission tables nothing walked, and both were wrong.

**Security**

* The credential deny list guarded the absolute spelling of a secret file and allowed the relative one. The patterns read `*/.npmrc`, and `*` matching any run of characters still leaves the `/` a literal the path must carry — so `/home/u/.npmrc` was refused and `.npmrc` in the workspace root was read. The path arrives as the model wrote it, and a model reading a file in the directory it is working in writes the relative form, so the guarded spelling was the one that almost never arrived. `.npmrc`, `.pypirc`, `.aws/credentials`, `.aws/config`, `.kube/config`, `.docker/config.json`, `.gnupg/secring.gpg` and `.ssh/config` were all readable with Smart Agent on. The existing test passed because its one `.npmrc` path was the absolute one.
* On Windows, "always allow" on one narrow command became a wildcard. The table of programs too dangerous to generalize never trimmed `.exe`, so `rm.exe -rf build` persisted `rm.exe *` — and so did `python3.exe`, `bash.exe`, `node.exe` and `sudo.exe`. Two names had been worked around by listing them twice; the other forty-five had not.

**Guards**

* Both tables are walked now, and the guards state the requirement rather than the list: every credential file is checked relative, absolute and tilde, because keying the test on the patterns is what let the hole survive. Every wide-program name is checked in five spellings, and a name the lookup could never match fails the build.
* The fmt check could not fail on a file that is not Go. It exists because `gofmt -l` prints names and exits 0; it recreated the hole for the other way gofmt fails, sending stderr to `/dev/null` and forcing the exit code to 0. A broken file exited 2 and the check reported 0.

**Records**

* `docs/IMPROVEMENTS.md` corrected where it had fallen behind the build: the long-session client control shipped, the collapsible tool-call cards are built, the context indicator landed in v0.119.0 at 70/90 rather than the proposed 85, MCP status is half done, and the light theme and mobile layout are declined rather than open.
* Items 60 and 61 record a sweep that raised 95 candidates from six angles and verified each against the code: 74 genuinely open, 12 already shipped without the record being updated, 9 notes with no work in them.

## v0.119.0

The commands a parity review asked for, one place for the help, and a test for each of them that runs at release.

**Commands**

* `/review` reads what changed and says what is wrong with it, modifying nothing. It takes `staged`, `head`, a revision, a range or a path, and it is the one built-in that yields to a custom command of the same name — that name was in people's `.localcode/commands` before the built-in existed.
* `/export` renders the conversation from its own log to Markdown and writes it, `0600`. Written rather than printed: printing it puts a copy of the whole conversation inside the conversation, and the next request carries it.
* `/mcps` turns one MCP server off for one conversation. Off hides that server's tools from the next request here and leaves the server connected, because another conversation may be using it.
* `/thinking` and `/timestamps` are daemon-wide, so two clients draw a conversation the same way and the choice survives a restart.

**Help**

* One list. Every command was written down three times — `SlashCommands`, the terminal's help text, the Web UI's — and two of the three were prose somebody had to remember to edit. `SlashCommand` carries its own usage string now and both clients render the daemon's list.
* The guard that compared the three copies is turned around: it checks that they have not come back, and that every command describes itself.

**Terminal**

* A context indicator. The terminal ignored usage events entirely, so it had none while the Web UI has had one for releases; the numbers were arriving the whole time. It warns at 70% of the window and again at 90%.

**Release tests**

* Every command added over the last three releases is sent the way a client sends it, over HTTP where the daemon answers it, and what it changed is read back.
* `TestEveryCommandIsNamedInATest` walks `SlashCommands()` and requires some test to name each entry. It found `/permission-skip-tools`, `/write-outside`, `/show-scheduled-task` and `/model-invocable` with nothing exercising them — all four share a route with a sibling that was tested, which is why they were missed.
* Each new test was checked against a deliberately broken build: a `/status` reporting no MCP servers, a `/workspace` that announces and does not move, a rename that sends the wrong title, a `/rewind` that restores nothing, an MCP switch that records nothing, an `/export` that writes no file. Six mutants, six caught.

**Fixed**

* A flake with a real cause. `retryWaitBarrier` was a bare `func()` and process-global, so a turn still retrying from an earlier test could trip the barrier the current test had just armed, cancelling its context before it made a request. It failed one run in five as "the provider was asked 0 times". The barrier takes the session now.
* A transcript this build had been writing into its own source tree. The guard that walks every command through the router had no workspace of its own, so `/export` landed a `session-s1.md` in `internal/agent` on every run, and one was committed. The package directory is compared before and after the walk now.

## v0.118.0

The eleven items left open in `docs/IMPROVEMENTS.md`.

**Hooks**

* A hook that does not finish says it never decided, rather than arriving as `signal: killed` in a warning indistinguishable from a script that ran and failed.
* `"timeout": <seconds>` per hook. The shared 30 seconds does not fit a check that has to walk a large tree or ask something over a network.
* `"fail_closed": true` blocks the action when a hook cannot finish. Off by default: a hook that cannot run and blocks everything locks somebody out of their own tools, which is the more common accident. It covers not-finishing only — a hook that ran and exited non-zero has decided.

**Session logs**

* Written `0600` in a `0700` directory. They were `0644` in `0755`, which on a shared machine is every other account on it, and a compaction summary puts a condensed copy of the whole conversation in one event.
* Opening a store narrows a directory and the files already in it. A directory keeps the mode it was created with, so creating it tighter only helps a new install.

**Usage**

* `/usage all|today|week|month` counts every conversation, archived ones included, read from the logs at the moment you ask.

**Terminal**

* Completion works on a multi-line prompt. It was switched off for anything past the first newline, because a splice had no way to put the cursor back.
* A stopped turn stops its queued prompts claiming they were sent. The daemon drops the queue; the line kept promising delivery.

**Agents**

* The six Smart Agent specialists are selectable, not only delegatable: Tab, the Web UI menu and `localcode run --agent oracle` can all reach them now.
* `Orchestrate` is not offered to a turn that could never authorize it. It asks on every call and a run is 32 agent turns; unattended, the model built a whole plan and got a refusal. The permission resolver is asked before the tools are advertised, so a flag or an allow rule still works.
* `/keep-going` says what this conversation's model actually gets, and what to do when it is outside the family the nudge applies to.

**Network**

* `network.egress` bounds where localcode itself connects: the model providers, remote MCP servers, the update check. Host names and `*.base`, loopback always allowed, enforced only when asked for.
* What it does not cover is documented rather than implied: a shell command and a subprocess MCP server are separate processes with their own sockets.

**Windows**

* Every test that builds a store now closes it — including the ones inside `internal/session`, whose calls carry no package qualifier, and the stores `LoadAllFromDisk` returns. The end-to-end test marshals its nested tool arguments instead of hand-escaping one of the two levels, and the tests that isolate `HOME` set `USERPROFILE` beside it. `internal/session` and `internal/daemon` run whole on Windows CI.
* The Windows test step can fail the job. A multi-line `run:` under PowerShell reports only the last command's exit code, so a run with 27 failing tests was reported green.

## v0.117.0

The three items a command-parity review left for their own cycle, and the three open items in `docs/IMPROVEMENTS.md`.

**Models**

* `top_p` and `top_k` on a profile. muse's own recipe names all three alongside temperature 1.0, and only `/llm-doctor` could set them because it writes its own request bodies.
* Both reach OpenAI-compatible, Anthropic and Bedrock. `top_k` is a vLLM extension on the first, travels in `additionalModelRequestFields` on the last, and is sent only when a profile asked.
* Both are dropped while a Claude model is reasoning, as temperature already was.
* Bounded at load rather than refused mid-turn by the server.

**Which model answers**

* `/model <profile>` points a conversation at any model this config can reach, keeping the agent's prompt, tools and permissions. Choosing a model and choosing an agent were one choice.
* A profile rather than a model id, so the provider, the ceiling and the window travel with it.
* Per agent, kept per conversation, carried by a fork, announced on a new `model.changed` event.
* The terminal's `/model` picker lists agents and models together; `/models`, `/mo` are aliases.

**Undo**

* `/redo` puts back the turn `/rewind` undid — the exchange and the files both.
* Post-images are taken during the rewind, in the one moment the turn's own result is still on disk.
* Refused once the conversation has moved on, and twice over.

**Sub-agents**

* Ctrl+B, and a "let go" button beside stop: the sub-agent a turn is waiting on keeps working while the turn carries on. Stopping it was the only other answer, and it threw the work away.
* The model is told the work continues, not that it was cancelled — which would have it start the same job again.
* Until it is let go, cancelling the parent still stops the child.

**Updates**

* The desktop window installs a startup update on macOS and Linux. The handoff asked the platform whether it could exec; the window cannot on any platform, and never called the exec path either, so neither ran.
* The window's update check and install button answer from the window's own version, not the successor's. The successor is the staged copy and is current by construction, which hid a real update and the button that would have applied it.

**Release gate**

* A plain `go test ./...` lane beside the race one. A search test whose timing assumption only held under `-race` passed the gate and failed for anybody who ran the suite without it.

## v0.116.0

Every entry below is one finding from a command-by-command comparison with opencode, each verified by reading both implementations.

**Slash commands**

* A command that exists is no longer answered "there is no such command". `/init`, `/memory` and `/usage` take no argument, so anything typed after them fell to the unknown-command guard and was refused by a message printed directly above a list containing the name.
* `/init <what to focus on>` reaches the model instead of the guard.
* `/init` reads lockfiles, CI workflows, pre-commit configuration, monorepo boundaries and rules files another agent left.
* `/status`: every MCP server and whether it is connected, degraded or disconnected, with the last error. A failed server used to appear only in a Web UI indicator, so a terminal could not see one was down.
* `/debug`: version, platform, session, agent, model, effort, workspace and config in one unstyled block to paste into a bug report.
* `/workspace [path]`: the directory a conversation works in, and moving it. There was no way to move one from the terminal at all.
* `/workspace <path>` waits for an idle session, as `/clear` and `/rewind` do.

**Terminal**

* `/new`, `/rename <title>`, `/fork` and `/delete`. All four existed only as Web UI buttons.
* `/exit`, `/quit`, `/q`, and the bare word `quit`. `quit` used to reach the model as an ordinary prompt.
* `/agents`, `/models`, `/mo`, `/sessions`, `/resume`, `/continue` as aliases for the commands they name elsewhere.
* Ctrl+C clears a half-written prompt before it leaves; a second one leaves. It used to take the draft with it.
* Type to filter any picker. Esc clears the filter before it closes the list.
* Ctrl+E steps to the next reasoning level the model tells apart, without opening the picker.

**Both clients**

* `/rewind` puts the undone prompt back in the box, so the turn can be retyped from where it went wrong. Only into an empty box.
* A workspace moved in one client moves the other's button, on a new `workspace.changed` event.

## v0.115.0

**Web UI**

* The prompt box is set a fifth larger than the strip around it. It is the one control on the page somebody looks at while typing into it, often for several sentences, and it was set at the size of a status readout. Expressed as a multiple, so it stays a fifth larger than whatever the interface is set to and follows the page's own zoom.

## v0.114.0

**Slash commands**

* An unknown `/name` is answered, not sent to the model. Reported from a transcript: somebody typed `/clean`, nothing recognised it, and it went to the model as an ordinary prompt. The model spent a turn working out what the word meant, running `find`, `ls` and `du` across the home directory, and reasoning aloud about removing temporary files. It was cancelled before it removed anything, and one step short of doing so.
* The refusal names the closest command when exactly one is a single edit away: `/clean` now answers "Did you mean /clear?".
* Applies to every shape the request named: no such built-in, no such custom command, no such skill. It is the last route in the table, so anything that resolves still wins.
* A path is still prose. A first word with a second slash or a dot in it reaches the model as it always has.
* `/clear` and `/rewind` refused mid-turn say so instead of being queued in silence. Both clients read a 409 as "a turn is running, send this again when it ends" and queued it; the daemon returns the same status for these two with the opposite meaning, so the command vanished and arrived minutes later against a conversation somebody had stopped thinking about. The refusal now carries a marker the clients tell apart.

## v0.113.0

**Stop**

* Stop reaches the tool a turn is inside, not only the turn. Reported as "clicking stop should stop a running tool too".
* `grep` and `glob` stop at the next directory entry. The three directory walks took no context at all, so a search over a large tree ran to the end of the disk after a stop, holding the turn's goroutine and the session's busy flag while the model was never asked again.
* A scan inside one large file stops every few thousand lines. The walk checks between files, and a log of a few hundred megabytes is one entry.
* A pattern with no `**` returns at once. It goes to the standard library's glob, which offers nothing to check a context at; the wait now sits beside it rather than inside it, and the abandoned glob finishes unread. Measured at 950ms of ignoring the stop before this.
* One sentence for a stopped tool, in one place: `not run: the turn was cancelled`, whether the stop landed before the tool or part way through it.
* Everything else already stopped and was measured doing so: `bash` and `check` kill the whole process group, MCP carries the cancellation to the server, a permission prompt is withdrawn, and a sub-agent's turn goes with its parent's.

## v0.112.0

**Startup**

* `--headless` installs a newer release at startup again, on macOS and Linux. The change that added the Windows startup handoff two releases ago replaced `runDaemon`'s update call rather than joining it, so a headless daemon installed nothing whatever `auto_update` said — while the comment above the deleted line went on describing both halves, and the daemon's own refusal told a headless caller it "still installs updates at startup". A test reads the three startup modes and fails on the next change shaped like that one.

**Terminal**

* The footer knows the reasoning level on the first frame. A level set in the conversation replays from the log; one that comes from the profile has no event to replay, so it was missing until the first session switch.

## v0.111.0

**Reasoning effort**

* A control in the line under the prompt box, beside the model it belongs to. Click it for the levels this model tells apart; the terminal has `/effort-set`, which lists the same ones and takes a choice.
* Only the levels a model tells apart are offered, and one it does not is refused rather than stored. An adaptive Claude has one switch where muse has four steps, and the `reasoning_effort` vocabulary stops at `high`. A level that shows in a control and is never true of the request is worse than no control.
* The list comes from the daemon with the answer, not from a list written into each client. Which levels exist is a property of the model, so a client with its own list offers steps that do nothing on most models and goes stale the next time a family is added.
* The level is kept per model, not per conversation alone. A conversation that changes model — through the agent dropdown, or through a fallback nobody asked for — finds the answer it gave for the model it is on, and the other model's answer is still there when it goes back. A conversation that set a level before this existed keeps it for every model until it answers for one.
* Changing the agent announces the level again, because a new agent is usually a new profile and so a new model. Without it the control went on showing the level and the steps of the model it had just left.
* `GET` and `POST /api/sessions/{id}/effort`, and an `effort.changed` event so a second client watching the same conversation redraws.


**Found by the review before release**

* A data race: a Session is copied by value everywhere it leaves the store, and the per-model levels are a map, so a value copy shared the map header. Listing sessions on one request while another set a level was a race — and JSON encoding iterates the map, so it was the unrecoverable runtime fatal, not a panic a handler could catch. A caller could also write into the store through a session it had been handed. Every path that hands one out now detaches it.
* The level was the one request field read again on every step of a turn; every other one is fixed when the turn starts. A level changed between two tool calls changed the shape of the requests inside a single turn, which on Anthropic turns thinking on and drops temperature partway through and leaves a tool-use message the API then refuses. It is pinned to the turn, so a change takes effect on the next one.
* On a Claude that takes a budget per level, the levels offered ignored the reply cap. Every budget is clamped to what the cap leaves, so on an ordinary `max_tokens` medium and high are the same request — a dial over a switch, which is the thing this list exists to prevent. The list is now built from the budgets the wire would actually carry.
* "Back to the profile's" did nothing on a conversation that set a level before this shipped. It cleared the per-model entry and left the conversation-wide one, which is what was answering.
* `/effort` stored a level the model does not tell apart, while the picker refused it. Both go through one door now.
* `/effort` changed the level without announcing it, so the pill and the footer kept showing the old one.
* A fork did not carry the level over, so a copy quietly reasoned less than the conversation it was taken from.
* The terminal's footer kept the previous model's level after an agent switch.
* The window-proxy route test caught both new endpoints before they shipped, which is what it was built for.

## v0.110.0

**Startup**

* Nothing under an archived conversation is read at startup: not the conversation, and not the background tasks and scheduled runs that happened inside it, which are sessions of their own with logs as long as the work they did. The session list is built from the metadata beside each log; the events are read by the first request that needs them, normally the retrieval. On a home with 5 live and 100 archived conversations of 3,000 events each with two tasks apiece: 2.9s and 1.8 GB to answer before, 0.18s and 109 MB after.
* Booked work under an archived conversation is not rebuilt at startup either, for the same reason: reading its rows means reading its whole log. Retrieval rebuilds the whole tree's books and marks anything whose moment passed on the shelf as missed, saying that the conversation was archived rather than that localcode was not running.
* Archiving on a running daemon returns the tree's events to the files they came from, so a daemon up for a week is not still holding what was put away on Monday.
* A schedule id is no longer handed out twice. The per-conversation counter was rebuilt only from the rows still standing, so a cancelled booking's number was forgotten and the next booking reused it. The comment beside that line claimed the opposite.
* A booking is armed once. Restoring a conversation whose rows were already armed left two timers on one row.

**Window**

* The version on the splash is the one starting, not the one being replaced. After a startup update the window showed `v0.108.1` above a status line reading "starting localcode 0.109.0", and the version is what anybody reads to see whether the update took. It goes back if that version will not start and the window comes up on itself.
* `go test -tags gui ./internal/gui/` runs in the check gate. The package is behind a build tag, so its tests were never compiled by the race lane, and its suite had been failing since the icon was redrawn on a test that pinned the old palette.

**Web UI and TUI**

* Archived rows name the workspace they belonged to, the line the live rows have always carried. A shelf is where conversations stop being distinguishable.
* The terminal's archive picker shortens a path from the front, keeping the project directory. A picker row is cut from the right at the terminal's width, so a raw absolute path pushed the date off the line and then lost its own tail.

## v0.109.0

**keep_going**

* A question before any carry-on, sent with `tool_choice: none` — the tools stay on the request so a server's prefix cache still holds, and the model may answer but may not act.
* Carry-on only on an answer that says work remains. `DONE`, plain words to the same effect, and an answer that reads as neither all end the turn.
* The budget now counts carry-ons rather than nudges: a finished task costs one short request, not the whole budget.
* `ChatRequest.ToolChoice` and `provider.ToolChoiceNone`, wired for OpenAI-compatible and Anthropic. Sent only alongside tools, since a `tool_choice` with no tools is refused.
* A verdict reply that calls a tool anyway — a server that drops the field — is counted as a carry-on, so the budget still bounds the turn.
* Nothing asked on a turn somebody stopped. A cancelled stream closes without a terminal event, which read here as a model that stopped after running tools, so the prompt was appended to a dead turn and the next thing typed arrived underneath it. Present in the old shape too.

Measured on the reporter's own 30B muse through a recording shim. The original repro, three runs, all identical: seven requests, one question, zero carry-ons, both files correct — against thirteen under the shape v0.107.0 replaced and nine under v0.107.0.

**Web UI**

* Full-width transcript. The reading measure that capped it at 37rem and centred it is gone; a single `--gutter` holds the text off the panel rules.
* The composer moved into the conversation column, so the box is the transcript's width less Send at any panel size, including collapsed.
* One `#input` rule instead of two. The second block's `font: inherit` had been quietly overriding the first block's document face since it was written; the face is left as it has actually been drawing.
* A composer 240px tall on a page that loaded before its window had a size. `scrollHeight` in a zero-size layout is not a height, and it was written inline and never revisited; the box is no longer measured without a width, and a window that gains one recomputes. Found in a hidden pane, present in every build to date.

**Docs**

* The carry-on section of the usage guide rewritten for the two-step shape, with what counts as each answer.
* `webui-full.png` and `webui-completion.png` retaken on the new layout. The comparison paper now names the screenshots' version separately from the version its claims were checked against.

## v0.108.1

**Today's seven entries were checked against the code before this tree went to a reviewer, and twelve claims in them were wrong.** Seven readers went through v0.103.0 to v0.108.0 with the entry assumed right, and every claim they reported was attacked by an independent verifier: 22 reported, 12 confirmed, 7 dismissed as fair readings. The entries are corrected in place; this note is the record that they needed it.

The two worth naming. **v0.103.0 called four faults update-only and one of them was not**: the latched permission indicator is ordinary page code that any browser reaches by stopping a turn waiting on a permission request, and the test shipped alongside it drives no window and no proxy. The same paragraph then said everything was fine through v0.100.0 immediately after saying the window's update failed every time through v0.100.0; both cannot be true, and what was true is that the update failed too early to reach the faults behind it.

**v0.108.0 said no prefix cache could hit either system prompt.** They are identical up to the agent prompt at order 30 — base system, skills index, memory, workspace and project rules come first and are shared — so a cache holds that head. What a delegation costs is the divergent tail plus the sub-agent's whole context, which is enough to matter and is not what was written.

The rest are smaller and of one kind: a count stated as complete that was not (46 of 47 URLs, the multipart upload not among them), an event named `turn.end` that is `turn.done`, a number attached to the wrong noun, a control called the only filled one on the page when the jump-to-latest lozenge is another, a rule described at the call when it is enforced at the step, and three tests described as corrected when one was corrected and two were new.

## v0.108.0

**On a one-model roster, Smart Agent told the model to delegate to itself.** IMPROVEMENTS #45 has been open since the report that turning Smart Agent off noticeably reduced looping on a local muse. It is confirmed now, against that model — a 30B muse served by LM Studio on the reporter's own machine, reached through a shim that recorded every request.

Same task, same workspace, one switch. **Off:** thirteen requests, two edits, both files correct. **On:** the orchestrator's first move was `Task(agent: "explore")` — the local orchestration prompt orders it, "use Task with the explore agent, do not grep the whole project yourself" — and the sub-agent, which is the same muse, spent thirteen requests on `glob` and `grep` in a two-file project, found the answer at the eleventh, carried on, edited nothing, and was still running when it was cancelled. The orchestrator never got control back. The two system prompts measured 4190 and 3547 characters, identical up to the role's own instructions: a prefix cache holds that shared head, and what a delegation actually costs is the divergent tail plus the sub-agent's whole context.

The instruction is right when `explore` is a cheaper, faster model. With one profile configured, all six specialists resolve to the same one, and it becomes "hand this to yourself".

**The fix reads the shape of the roster, not the model id.** `smart.Solo` reports whether every routing category resolves to the same profile, and the orchestration prompt and plan policy are selected with it. The test is deliberately what the categories *resolve to* rather than how many profiles are written down: `classify` reads a weight class out of a model id, so two local endpoints whose ids carry no size qualifier route everything to one profile — which is the setup this exists for, and exactly what a profile-count test would have let through.

The prompt a solo roster gets states what delegation still buys rather than ordering it: a context this conversation does not have to pay for, worth something when answering would mean reading far more than is worth keeping and nothing at all when it would not. It says plainly that review, planning and running the build are not worth handing to the same model, because a second opinion from yourself is not one. The plan policy says the same thing one level up: a stage buys a separate context, and several stages on one question are your opinion several times at several times the cost.

**Re-measured on the same model and task**: no `Task` span in the trace at all, edits at request four, thirteen requests, both files correct — the same cost as running with the switch off. The other candidate in #45, a paged `read_file` being re-read, is ruled out for this failure: `read_file` was called twice with no repeat.

## v0.107.0

**Looking somewhere new is not progress, and it no longer buys another carry-on.** Reproduced against the model the feature exists for — a 30B muse served by LM Studio on the reporter's own machine — on a task it had already finished correctly. It changed the timeout in both files, wrote "Changed request timeout from 30 to 60 everywhere in the project", and stopped. That was request nine and it was right. Then `keep_going` asked whether the work was complete, and the model did what a compliant model does: it ran `grep timeout`, then `grep 30`. Neither was a repeat, so under the old test both counted as work, both cleared the guard, and both bought another nudge. Nine requests became thirteen, four of them re-confirming a change already made.

The guard's own comment had said what the test should be — re-running the build after fixing what broke it is work, because the fix is a call of its own; re-running it to admire the result is not — and "a call this turn has not made before" was the wrong proxy for it. A carry-on is now earned only by a step that is both new **and** a change: a call this turn has not made, alongside a `write_file`, `edit` or `bash`. `read_file`, `grep`, `glob`, `check` and `Task` are observations, and an observation is what a model reaches for when it has nothing left to do and has been told to carry on. New alone let a prodded model look somewhere it had not looked; a change alone would let it re-run the same command.

Measured on the same model and task afterwards: two nudges became one, and the nudge that remained was followed by `glob` and `grep` — the exact behaviour that defeated the old guard — without buying a second. Both files still end up correct. A scripted control confirms the other half: a model that answers a nudge by making the next change still earns the whole budget, so the feature does what it was built for.

**The test that encoded the old definition is corrected rather than deleted.** The bounded-carry-on test said a different call "is what makes it progress"; that premise is what this release disproves, and it now scripts a model that changes something each time. Two tests are new: a table of what counts as a change, and the measured failure itself.

## v0.106.0

**The comparison paper is checked against the code it describes, and restamped.** `docs/where-localcode-differs.html` and its Korean twin were stamped v0.84.0; twenty-one releases had gone by. Five readers went through it section by section and every claim they reported as broken was attacked by an independent verifier before it was believed: 27 reported, 17 confirmed, 10 dismissed as fair readings of the code.

What was wrong. **A reviewer keeps its sub-session across a debate's rounds** — the paper said "per round", which is the opposite of the feature and of the reason it exists; a doc edit on 2026-09-01 had dropped the word "persistent" as collateral while fixing something else. **Failover is a Smart Agent behaviour**, and two rows described it without saying so. **Reasoning is read from two runtime spellings, not six** — six is the number of runtimes `reasoning_content` alone covers. **A repeating booking is not refused**: only one with no fixed length to it (`every month`) or too often to be worth a session (`every 30 seconds`) is. **A `#reference` reads the files a conversation's tools touched**, not the tool output verbatim. **One ceiling is a drop rather than a refusal** — a fanout over an earlier stage's results, whose width is not known until the run — and the report says how many were dropped. **A boundary question withholds the tool-level answers on purpose**: a place is answered by place, at one of two sizes. **Effort has five levels**; `xhigh` shipped in v0.95.0. **The LaTeX unwrapper is not model-selected** — the Web UI unwraps it whoever wrote it. **Turn navigation works in the desktop window too.** And the Windows sentence in Qualifications read as if the update were a second experimental capability.

**The four screenshots are of the interface that ships.** They were taken from a running v0.105.1 rather than described: a real daemon with three MCP servers, three conversations and an archive, driven through the states the figures need — a completion walk mid-typing, the archive open, the permissions dialog open, boundary section and all. The first retake of the completion figure cropped to the composer and cut off the line the caption is about; the second includes it.

**`README.md` and `docs/USAGE.md` stop naming buttons by glyphs that no longer exist.** Seven places called them the ⚖️, ⏰ and ⚙ buttons; those characters were replaced by drawn icons in v0.105.0.

**Two more interface faults, found while taking the pictures.** Every unclassed button was a filled lozenge of the accent — four per session row, two per booked task — so the loudest objects in the window were `fork` and `rename` and the model's answer came third, which is the opposite of what the palette is built on. A button draws now; `Send` is the one filled control the page always shows, the jump-to-latest lozenge being the other and only while the transcript is scrolled off the bottom. And a session row's controls took the line the date is on rather than reserving a blank band under every idle row or changing the row's height under the pointer.

## v0.105.1

**A browser tab showed the blank-page glyph.** The Web UI linked no icon at all. It wears the mark now — the same drawing the window and the installer carry, served from the same directory the daemon embeds, with a test holding the copy to the source so it cannot drift the way the old one's colours drifted from the stylesheet they came from.

## v0.105.0

**The window is set as a document, and its apparatus says what it is.** Three interface directions were built as working mockups and reviewed against the feature contract; this is the one that was chosen — the Document direction's reading surface with the Instrument direction's discipline about state. Stylesheet, markup and artwork only: every id the tests find is where it was, and nothing about what the window does has changed.

**The transcript has a measure.** It was `flex: 1` with no maximum, so on a maximised 27-inch window a paragraph of a model's answer was set about 190 characters wide — two and a half times the range anybody reads. The column is capped at 37rem and centred; the scrolling box stays full width, so the scrollbar is still at the edge of the window. This is the single thing that most changes how the application feels, and it is one declaration.

**And a face.** Charter on macOS, Sitka Text on Windows: both Matthew Carter transitionals cut for the screen, both already on the machine, because this page is served out of the binary and never asks the network for anything. Only the transcript gets it — the model's answer is a document, everything around it is an interface, and the interface keeps the platform's own UI face. Nine sizes, and every `font-size` in the sheet is one of them.

**Cold chrome, warm page.** The four surface steps are the ones this sheet always had; the temperature is new, so the conversation reads as the lit surface without a border having to say so. `--run` and `--warn` are no longer the same value, which had made "a turn is in flight" and "this is waiting on you" the same colour in a product whose tempo is those two states.

**Five glyphs drawn by two engines become one icon set.** The folder, the clock and the scales were colour emoji whose shape the system font decides; the gear and the stop square were monochrome text glyphs. They could not be given a size, a weight or a colour in common. Twenty-two icons on a 16px grid at 1.25 stroke, taking `currentColor`. The two panel toggles are no longer the same hamburger: one is a session list, one is a drawer.

**A readout is not a verb.** Six controls shared one `.pill` class, so the one that stops work in flight looked exactly like the one that reports a setting. State reads on the left as part of the sentence the strip is already speaking; the verbs are bordered controls at the far end.

**Three lists in a panel stop reading as one**, and **the session list stops being a wall of buttons** — four per row, sixteen against four titles. They are on the row you are pointing at and on the one that is open. "Delete all sessions", the most destructive control on the page and, as a permanent full-width red bar, the most insistent, is a line of quiet text that turns red on hover.

**The composer is under the column it writes into**, at the same measure and in the same face, so a sentence does not change width the moment it is sent. **A turn's workings are set as apparatus** rather than as blocks interrupting the prose, and **a turn boundary is visible while scrolling past it**.

**A new mark: a bracket pair that closes into a room.** The two square brackets a programmer types every day, their top serifs lifted into a roof and their feet turned back inward, with the doorway between them left open — the same three strokes saying code and saying a place you own. The shoulders are open in the large drawing and closed in the small ones: three separate strokes are what a bracket pair is, and the gap keeps it clear of the solid pentagon every toolbar already has, but below about 48px that gap is smaller than a pixel. What it replaces was a studded brick with a circuit-board face, whose silhouette belongs to somebody else and whose colours had drifted from the stylesheet they were taken from.

**One regression was introduced while building this and is fixed here.** Giving `.pill` a `display` beat the browser's own `[hidden]` rule, which is a `display: none` at the very bottom of the cascade — so the stop button appeared with nothing to stop and the jump-to-latest button sat over the transcript at all times. `[hidden]` now wins with the weight to hold it, and a test says so.

Verified at 1100px with no horizontal scroll, and at 1x, 2x and 3x page zoom with every window staying inside the frame and scrolling internally.

Known and recorded as IMPROVEMENTS #47: the four screenshots in `docs/img/` still show the old interface. Their alt text is accurate, so the pages read correctly with images off.

## v0.104.0

**A six-lens sweep of everything since v0.100.0, each finding attacked by an independent verifier before it was believed: 39 claimed, 38 survived.** The unifying cause is that v0.101.0 was the first release in which the desktop window's successor lived. Before it the successor always died seconds after starting, so a window served its proxy for a few seconds at most; after it, windows run that way for hours, and every latent defect in a mode nobody had run came out at once.

**Retire returned while the turn was still running.** `Loop.Drain` waits on admission windows and background tasks, and a turn's admission window closes the moment the turn is registered — the handler answers 202 and leaves the turn to a goroutine. So Retire returned in under a millisecond with a reply still being written. The session stayed in `.handoff.json`, and nothing else ever writes that file, so the successor answered `409 still being finished by the previous localcode` for that conversation for the life of the window — forever, rather than "in a moment". And v0.103.0's `Store.Close` then closed the log under the running turn, so the model's answer went to a nil file handle and was dropped in silence: the conversation came back next start ending at the user's message. Retire waits for the turns now, keeps the manifest current while it waits, and closes the logs only if everything finished.

**The alive pipe was a local again, in three more places.** v0.101.0 fixed this in the window's handoff: held in a local the pipe is reachable only until the last statement that mentions it, and every caller passes it to `spawnSuccessor` and never touches it again — so the collector runs `os.File`'s finalizer, the successor reads EOF and calls `os.Exit(0)`. The two startup paths and the terminal's own daemon still made their own. All four use one per-process pipe, and a test fails on the next one to make its own.

**The second successor in a chain was killed by its own first diagnostic.** v0.101.0 changed the successor's stdio from inherited handles to a tee, so `os/exec` stopped passing a `*os.File` through and built a pipe instead, with the read end in the parent. A handoff makes a chain: generation 1 spawns generation 2 and exits, and generation 2's stderr belonged to a process that had gone. The next line it printed raised SIGPIPE, which Go makes fatal on descriptor 1 or 2.

**A daemon that handed off exited with status 1 microseconds later.** Closing the listener is what makes `Serve` return, and the goroutine watching it treated any return as fatal — so the process went down while Retire was still draining, killing every turn it had just promised to finish.

**The successor read the handoff manifest before the parent wrote it.** The read strictly preceded the write, every time, so the successor always started believing nothing was owned and never re-read a session the old daemon went on writing. Everything typed while the new version was starting disappeared from the conversation, and the successor's next append reused sequence numbers already in the file, which breaks `since=` replay and Last-Event-ID resume for that session permanently.

**A discarded daemon kept its scheduler and its session logs.** The window builds a whole daemon before it knows whether a newer binary is waiting, and "throws it away" only ever closed the MCP servers and the trace file. The scheduler stayed armed in a process that goes on running as the window, so every booked prompt fired twice; the logs stayed open, so on Windows deleting a conversation failed.

**Every second update in one Windows session failed.** The first renamed this process's own running image to `<exe>.old` and this process is still alive holding it. The aside name gets out of the way of the one before it now, and the copies are swept at the next start.

**One non-200 killed the event stream forever.** `EventSource` retries a transport drop by itself; it does not retry a reply that was not 200 `text/event-stream` — per the spec that fails the connection, and the browser never tries again. So one 404 for a session it did not know, or one 502 from a window whose successor had gone, left the page permanently deaf while looking alive: prompts posted, turns ran, and nothing was ever painted. The page reopens a stream the browser has given up on, with backoff.

**A turn whose daemon went away stopped being reported as running.** `session.waiting` is the page's own memory, cleared by the `turn.done` that answers it; if the daemon serving that turn goes away, that event never comes and the memory has no expiry. The reconnect is where the page stops trusting it and asks.

**The light no longer latches on a question that is gone.** `permission.resolved` closed the modal and unlocked the composer but left the pending id set, so after stopping a turn that was waiting on a tool call the dot went on saying "waiting for you to answer a permission request" with nothing to answer.

**Zoom defeated every cap in the stylesheet.** CSS `zoom` deliberately does not scale `vh` or `vw`, so `max-height:86vh` computed against the unzoomed viewport: at 1.5x the Settings panel was taller than the window with its Close button off the bottom and nothing to scroll. The container zoom this replaced shrank the viewport in CSS px instead, which is why the caps held before v0.100.0. Every viewport-relative size divides by the factor the page publishes, and a permission request — the one window with no way out — is capped and scrollable too.

**The window keeps its port.** Browser storage is partitioned by origin including the port, so a fresh ephemeral port every launch meant the zoom somebody set and the panel widths they dragged came back empty every time.

**Also:** a deleted conversation leaves every client's sidebar; a per-session reply that lands after you have moved on is dropped rather than applied; the page comes back on the new interface however the handoff was made; the install button comes back after an install that did not restart; cancelling the folder picker is not reported as a failure; the MCP servers stop before the successor connects when nothing is running; one `handoff.log` per generation, so a successor cannot truncate the file its parent is writing; a clean silent exit is no longer quoted as the cause of a 502; the splash says when the new version would not start; the successor is told that Windows will restart it; the debug log marks every change of hands so two concurrent calls stay separable, and a failure line starts on its own line; and one bash call is bounded rather than holding whatever the command chose to print.

**Not fixed, recorded as IMPROVEMENTS #46:** after a Windows startup handoff the installed copy under Program Files never updates again, and the settings panel says it is up to date. The reporting half is easy; making the install mean "replace the installed copy" needs the window process to run it, and by then the window has discarded its daemon. That is a decision rather than a patch.

## v0.103.0

**Three faults in the desktop window that only an update could reach, and a fourth that needed no update at all.** v0.101.0 fixed the pipe that had been killing the daemon behind the window, and in doing so turned on a mode that had never really run: before it, a successor died seconds after starting every time, so a window served its proxy for a few seconds at most. After it, windows run that way for hours, and three defects that had been sitting in that path came out together. This is why none of the four had been seen through v0.100.0 — not because the window's update worked then, but because it failed too early to reach them. The fourth, the latched indicator, came out of the same afternoon of running the app but is ordinary page code: any browser reaches it by stopping a turn that is waiting on a permission request, and its test drives no window and no proxy.

**The folder button never worked in a window that had updated.** The proxy's copy of `/api/workspace/reveal` read the folder out of the request body. The page sends no folder and must not: the route starts a process with a path argument, and the daemon's own handler refuses a caller-supplied one for exactly that reason. So every click answered `500 no workspace directory to open`, and any caller that did send a path could have opened any folder on the machine. The window asks the daemon which folder now.

**A session could not be deleted after an update.** A retiring daemon never let go of its session logs, and after a handoff the retiring one is still a live process — the window, or the terminal the TUI is in — while the successor is the daemon being asked to delete them. Windows will not remove a file another process holds open, so deleting a conversation failed with `The process cannot access the file because it is being used by another process`. `Store.Close` carried a comment saying a daemon never needs it; that was true until a handoff made two daemons exist at once, and the comment outlived it. `Retire` closes the store.

**Any fault on the parent pipe stopped the daemon.** A successor watches a pipe held open by the process that started it and leaves when it closes. It watched with `io.Copy`, which reports EOF and every other read error identically — as nil — so a handle problem ran the same path as the window closing and called `os.Exit(0)`. From the outside that is the daemon vanishing mid-turn: the indicator goes grey, the event stream ends, and every request afterwards is a 502. Only a close stops it now; anything else keeps serving and says so in the log.

**The indicator latched on a question that was already gone.** `permission.resolved` closed the modal and unlocked the composer but left the pending id set. Answering with the buttons clears it; every other way out — stopping the turn, an unattended request timing out, another window answering — arrives only as that event. So after pressing stop on a turn that was waiting on a tool call, the light went on saying "waiting for you to answer a permission request" with nothing on screen to answer, for the rest of the session.

**A dead successor's last words are in the error, not only in a file.** Naming `handoff.log` was the previous answer and it was one step short: the person reading a 502 is looking at a transcript. The reply now carries what the process actually printed — a panic's first frames, a config error — and its exit status.

**Tests.** 46 of the 47 URLs `api.js` builds — every one but the multipart upload — driven through a real daemon behind a real `successorProxy`: the round trip that had no coverage at all, and the reason a route could drift from the daemon's copy unnoticed. It carries a guard of its own — `api.js` is the one place the page builds an `/api/...` string, so the test parses it and fails naming any route it does not drive, which is how the folder button stays covered when the next route is added. The retired daemon is checked by removing its whole sessions directory rather than one file, since on Windows any handle left on any file in it refuses that. Each of the four fixes fails its test when removed.

## v0.102.0

**A dead successor says what is wrong.** When the daemon behind the desktop window stops, every request afterwards went through a proxy onto a process that is not there, and `httputil` answers that with a bare `502` and no body. What reached the transcript was `POST /api/sessions/…/agent: 502`, which names neither the process that went nor anywhere to look. The proxy now answers with the address it was pointing at, the underlying error, and the path of `handoff.log`; the window records why its successor exited into that same file.

**Two claims made here in the last two releases were wrong, and are corrected.** v0.101.0 said the AWS SDK sets `GetBody` on every signed request and that this was why a Bedrock turn logged its answer and not its question. Measured against the real SDK client: it sets no `GetBody` at all, and its request body has a known length, so it was already being logged from v0.100.0 — the release that made Bedrock reach the log in the first place. What "debug-log does not work with this model" actually looks like is a turn that never reaches a model, which writes no file at all, because an empty log for every slash command would bury the real ones. The reply that turns logging on says so now.

**Request bodies are copied as they are sent** rather than read out and put back. The old way needed a second copy from somewhere — a buffer handed to the caller, which turns a streamed upload into a buffered one, or the client's `GetBody`, which not every client offers. A tee needs nothing from the client and covers every length. Past 32 MB the copy stops and says so, and the request is unaffected.

**A debug log could be written to after it was closed.** The check for a closed file was outside the lock that Close takes, so a response still streaming when the turn ended could pass the check a moment before Close and then write to a file that was no longer open. Found by the race detector, with a test that reproduces it.

## v0.101.0

**The desktop window's update could not survive its own success.** The pipe that ties a successor's life to the window's was held only through the daemon that started it, and a handoff exists to stop referring to that daemon. The moment the window swapped to the proxy, the old daemon became garbage and `os.File`'s finalizer closed the pipe with it; the successor read EOF and called `os.Exit(0)`.

What that looked like was two different faults. Sometimes the successor died before it announced itself and the update failed with `did not begin serving within 20s`. Sometimes it announced first, the handoff completed, and every request afterwards answered `502` from a proxy pointing at a process that no longer existed, which is what made switching models and sending messages fail. Neither pointed at a collected pipe. It is held for the life of the process now, which is the lifetime it always needed.

**A failed handoff says why.** The successor's account of itself went to the stderr it inherited, and the desktop window is a GUI-subsystem binary with no console, so it went nowhere. Its output is teed into the failure message and into `handoff.log` under the user's cache directory. The deadline is 90 seconds rather than 20: a successor builds a whole daemon before it serves, which is what the splash screen exists to cover, and 20 was a terminal-sized budget.

**The splash names the version that is coming up.** It shows the shell's own version, and after an update the shell can be the copy the shortcut points at rather than the newer one about to run, which read as an update that had not happened.

**`/debug-log` logs a request whose length is not known in advance.** Such a body was noted and not shown, on the reasoning that reading it would consume what was about to be sent. It is read through `GetBody` where a client offers one. (The claim first published here, that this was why a Bedrock turn logged its answer and not its question, was wrong and is corrected in v0.102.0: the SDK sets no `GetBody`, its request body has a known length, and it was already being logged.)

## v0.100.0

**Bedrock could not load its config.** v0.98.0 gave the AWS config loader a plain `*http.Client` so that `/debug-log` would see Bedrock calls. With a custom CA bundle configured, the loader reaches for the concrete `awshttp.BuildableClient` to add the roots to, so every Bedrock turn failed at config load with `unable to add custom RootCAs HTTPClient, has no WithTransportOptions`. The client the loader resolved is now kept, CA bundle and all, and wrapped on the service client instead, which takes any `aws.HTTPClient`. A test loads a config with a real generated CA bundle, which is the step that used to fail.

**An update no longer moves you to another conversation.** The page picked the first session in the list on every load, which was a curiosity when reloading meant pressing F5 and a defect once `/update` started reloading the page itself. The window now comes back to the conversation it was reading, kept in `sessionStorage` so two windows each return to their own. A window opened fresh still starts at the newest.

**And it no longer resets the zoom.** Ctrl with the wheel was the container's zoom, which no script can read or restore and which a reload is a navigation away from. The page takes ctrl+wheel and ctrl with `+`, `-` and `0` for itself now, applies the factor to the root element, and remembers it, so it survives a reload and comes back in the next window.

## v0.99.0

**Documentation for the last four releases.** `/debug-log` had a section in USAGE and a row in the command table, and the contents table at the top of that file never listed it, which for anyone who reads the contents table is the same as not having it. Effort's own section was missing from that table too.

The README had no mention of `/debug-log` at all, said effort stops at `high` three releases after `xhigh` shipped and after muse started reading its level from a system prompt line, and had no row for the repeat guard.

## v0.98.0

**`/debug-log` covers Bedrock, and writes binary bodies as they arrive.** v0.97.0 left Bedrock out because it goes through the AWS SDK's own transport and answers in binary event-stream frames. Both halves of that turned out to be reasons to include it rather than to skip it: the SDK takes an HTTP client, so it now gets the same one, and a frame nobody can read is still evidence that it arrived. Nothing is escaped or summarized on the way in. The signature is unaffected, because the SDK signs in its own middleware before any transport runs and the transport hands on identical bytes.

A request body whose length is not known in advance is noted rather than buffered, and this fixed a real hole: `net/http` leaves `ContentLength` at zero for a reader whose size it cannot see and sends that body chunked, so treating zero as "empty" wrote a streamed request into the log as nothing at all. Bodies over 32 MB are noted for their size instead, since logging one means holding it. Responses have no ceiling: they are copied as they stream.

## v0.97.0

**`/debug-log` writes every byte between localcode and the model.** One file per prompt, in the conversation's workspace, named for the moment enter was pressed. Run it once to turn it on, again to turn it off.

The gap it fills is narrow and had been hit repeatedly. The turn log records that a call happened, which model answered and what it cost. `/context` says what a request was going to contain. Neither shows the request, and the questions that keep needing an answer here are all questions about bytes: is the tool schema what I think it is, did the reasoning line actually go out, what exactly did the server send back before it stopped.

Implemented as an HTTP transport rather than a wrapper around the provider, so what lands in the file is the wire and not localcode's own structs, and so every call is covered rather than only the chat ones: `/v1/models`, vLLM's `/metrics`, the probes `/llm-doctor` sends. The sink travels on the turn's context, which is what makes a prompt that delegates write its sub-agents' calls into the same file: they are part of that prompt.

Credentials never reach the file. `Authorization`, `x-api-key`, `api-key`, `x-goog-api-key`, `proxy-authorization`, `cookie`, `set-cookie` and the AWS signature headers have their values replaced, by header name rather than by guessing at value shapes, and replaced rather than shortened, since a prefix identifies a key too. Everything else does reach it: the system prompt, the project's rules, every file the model read. The reply that turns it on says so.

Off at every start and never written to config.json. A switch that keeps writing whole conversations into every workspace somebody opens is not a setting to leave on and forget. Empty logs are removed, so a prompt answered by a slash command does not leave a file behind. Bedrock is not covered, because it goes through the AWS SDK's own transport and answers in binary event-stream frames; the reply says so when a Bedrock profile is configured.

## v0.96.0

**The repeat guard starts off.** v0.95.0 made its ceiling a setting and kept the default at three. A day of watching a local model with it on was enough to decide the other way: the model that thinks by re-reading the same two places is the common case at this keyboard, and every turn the guard ended was one that was about to act. `repeat_limit` unset now means off, `/repeat-limit on` and the ticked box mean three, and a number is a number. Nothing else about the guard changes.

The cost is stated rather than hidden. With the guard off, a model that repeats one call forever runs until somebody stops it. The runaway that first motivated the guard, a debate reviewer calling `Verdict` again after recording its verdict, is caught separately by that tool ending the turn; what is lost is the second layer under it.

## v0.95.0

**The desktop window comes back after an update, and hands over on `/update`.** Three things ended with the window closed and nobody bringing it back on Windows, and each has its own fix.

`/update` typed in the window took the installer path: the MSI closed localcode to replace its files, and nothing reopened it. The window now hands over the way the terminal does, one step indirect. It owns the loopback listener its page is connected to and never gives it up, so the new version gets a listener of its own, the window swaps what it serves to a proxy onto that listener, the old daemon finishes its work and retires, and the page reloads onto the new version's interface. The window stays open throughout. The daemon behind it watches the same pipe the terminal's does, so closing the window ends it.

The update at startup did not happen in the window at all. v0.88.0 said the window fronted a startup successor through a proxy; the proxy existed, had tests, and had no caller, and the deadcode allowlist recorded it as live behind the gui tag, which is what hid that. The window built its daemon in-process every start and never asked. It asks now, and runs a staged update from the first message.

The settings window's install button still runs the MSI, since that is what brings the Program Files copy up to date, and the MSI still has to close the window. The window now registers with the Restart Manager when it opens (`RegisterApplicationRestart`), so Windows starts it again when the install finishes. The reply to the button says so. Windows' own rules apply: the window must have been open for a minute, and an install that needs a reboot restarts nothing until after it.

**Muse gets the reasoning strength it was asked for.** Muse does not read `reasoning_effort`; its model card sets the amount of reasoning through the system prompt, as `Reasoning strength: <low|medium|high|xhigh>`, and asks for `high` or `xhigh` on coding work. Until now `/effort high` on a muse profile changed a request field the model ignores, so every muse conversation ran at the server's default strength, which the publisher says is the wrong one for code. The level now goes into the system prompt on the model-quirk asset whenever one is set, re-derived per turn so `/effort` takes effect on the next message. `xhigh` is a level: sent to muse as itself, to the OpenAI wire as `high` (the field's vocabulary stops there), and to Anthropic's API as the high budget.

**The repeat guard's ceiling is a setting, and its notice names the calls.** A turn that only repeats tool calls it has already made is ended after three such steps. The guard has two failure modes and only one is visible from inside localcode: a model that will not stop, which any small number catches, and a model that thinks by re-reading the same two places, which the same number cuts off as it was about to act. Which of the two a session is having is something the person watching can see, so the ceiling is theirs: `/repeat-limit <steps>`, `/repeat-limit off`, or the settings window, saved as `repeat_limit`. The default stays at three; the session that prompted this looked like a misjudgment and was not. The notice now names the calls it repeated, because "the same tools with the same arguments three times in a row" was read as one call repeated when the rule is about steps that add nothing, which a model alternating between two earlier reads satisfies without making the same call twice running.

**The settings window says less.** Each label had grown into a paragraph explaining the feature's design. The label now says what the switch does; the note under it says what state it is in.

## v0.94.0

**A documentation audit, and two guards so the same drift cannot happen quietly again.** Fourteen agents read every doc against the code shipped since v0.89.0; twenty-eight defects survived an adversarial pass and are fixed here. No behaviour changes.

The two guards are the point. `TestEveryToolIsDocumented` fails when the daemon registers a tool that `docs/USAGE.md` never names in backticks, and it immediately found `Debate` and `Command` missing from the tool table, both documented elsewhere and neither where a reader looks for what the model can call. `TestTheInventoryListsEveryRegisteredAsset` fails when `promptRegistry()` registers an asset that `docs/PROMPT_ASSET_INVENTORY.md` has no row for. That file had already noted twice that its own count sentence goes stale and answered both times with a better sentence; the count was wrong again, by two. Prose that a test reads is the only prose that stays true.

What the audit found, by kind:

| Fixed | Where |
|---|---|
| The `Command` tool row named Smart Agent as its switch. It is `/model-invocable`, and the opt-in set is wider than `model_commands`: custom commands and skills opt themselves in through their own frontmatter | `USAGE.md` |
| `update_plan` was described as refusing a `pending` to `completed` jump. That is guidance in the tool description; the tool records the list it is given and never compares it with the last one | `USAGE.md` |
| `Schedule` was registered on every daemon turn and had no row in the tool table | `USAGE.md` |
| Redirection and substitution were said never to auto-allow. With permission skipping on, a line whose every segment resolves to allow runs with the redirect in it; an explicit deny still denies | `USAGE.md` |
| The `bash` segment list omitted a lone `&`, and said quoted separators survive without mentioning backslash-escaped ones | `USAGE.md` |
| The first-word grant rule did not mention the two families that grant the exact command | `USAGE.md` |
| The `"*"` permission fallback was described as applying only when a tool has no named entry. It is consulted whenever the named rules do not match the subject | `USAGE.md` |
| The v0.93.0 always-allow paragraph had been inserted into the middle of the pattern-subject table, stranding four rows | `USAGE.md` |
| The credential-path list named eleven of twenty patterns, so an unlisted path read as allowed | `USAGE.md` |
| `/llm-doctor` was said not to compare inconclusive verdicts against the baseline. They do not count as a pass or a failure, but a verdict moving into or out of inconclusive is listed as a difference | `USAGE.md` |
| The singular `command/` directory was shown only in the `.opencode` row; it is read in any root | `USAGE.md` |
| `/commands` still said `.localcode/commands/*.md`, and the one-shot Smart Agent row omitted `update_plan` | `USAGE.md` |
| Startup was said to log both roots. It logs them when either is not `.localcode` | `USAGE.md` |
| A lead-in said "two more commands" over a four-row table | `USAGE.md` |
| The LLM doctor row still said "four canaries at temperature 0", which is the gemma path only | `README.md` |
| The agent-directory sentence described the home chain alone, three releases after the project chain shipped | `README.md` |
| The paged `read_file`, the binary-file description, the edit diagnosis and grep's per-file cap were listed unconditionally; all four are Smart Agent behaviours | `README.md` |
| Two missing asset rows, and a count sentence that said twelve where the registry had fourteen | `PROMPT_ASSET_INVENTORY.md` |
| Item 33 said the Windows job runs no `go test`; item 41 had not recorded the v0.92.0 widening | `IMPROVEMENTS.md` |
| grep's per-file cap stated unconditionally, in both the English and Korean pages | `where-localcode-differs.html`, `.ko.html` |

## v0.93.0

**Six things the Codex CLI does that localcode had no answer for, all behind Smart Agent.** Each tells the model something the harness already knows and it cannot see, or gives it a way to stop guessing. They are a way of working rather than a capability, and the bundle is where ways of working live.

**The edit diagnosis gains a punctuation pass.** A model that read a file through a chat client quotes a curly apostrophe where the source has a straight one, or an en dash where it has a hyphen. The string is otherwise perfect and "not found" says nothing about which character to change. Codex's `apply_patch` folds the same set and applies the edit anyway; this does not, because an edit that rewrites characters the model did not ask to change is a different edit. The fold finds the line, the message quotes the file's real bytes, and the model corrects. Whitespace is still diagnosed first.

**`smart.verify_policy` says whether this session runs commands without asking.** The model cannot see the permission mode, so it guesses, and both guesses are wrong in the other mode: it runs the whole suite in a session where every command waits on a person, or it hands back an unverified change in one where it could have proved it in seconds. Test-related work is excepted in both modes.

**`session.context_left` says how much room is left.** A model that cannot see the meter budgets by feel, opening a twelve-file read at the end of a long session. Written only from usage the server actually reported, never from this side's four-characters-per-token estimate, because a model told a made-up number acts on it. Last in the assembly order and the only turn-dynamic asset in the system block, so the cacheable prefix in front of it is untouched.

**`update_plan` is the model's own checklist,** logged and rendered in both clients. `keep_going` already nudges a model that stops with the task unfinished, and it is blind: neither side can see how many steps there were or which is current. Exactly one step may be `in_progress`, a step cannot go from `pending` straight to `completed`, and one-step plans are refused rather than corrected, since a plan with two steps in progress is a model that has lost track and picking one for it hides that.

**`ask_user` lets the model ask one question without ending its turn.** The alternative is picking a branch nobody wanted, or stopping in prose after the tools it had open are gone. The TUI takes a digit or a typed answer under the prompt box; the Web UI takes the next message. One question per turn, and only where somebody is watching: never in a one-shot run, a scheduled run, or a delegated sub-agent.

**Compaction names what its summary replaced.** A skill body, a custom command's expansion, a spliced file and an instruction typed mid-turn live in the conversation rather than the system prompt, so replacing the history removes them. That is fine for a file spliced ten turns ago and not for a skill the model is in the middle of following. Codex writes text markers so a fragment can recognise itself in retained history; localcode's blocks already carry structured provenance, so the ids are read off and listed. Named rather than re-injected: the model knows which it is still working on, it only has to be told they went.

**Separately, and not behind the switch: "always allow" wrote a rule wider than the question it answered.** Approving one command generalizes it to the program, which is right for most — somebody who approves `cargo test` means cargo. It is wrong twice over. An interpreter takes its program as an argument, so `python3 *` and `sh *` were not permission to run a command but permission to run any code written later. A destructive command differs from its neighbours in the argument rather than the program: `rm -rf build` and `rm -rf ~` were one rule apart under `rm *`. Both families now persist the exact command, matched on the program's base name so `/usr/bin/sudo` and `sudo` are one answer. `always` stays available for both.

## v0.92.0

**The agent-directory chain runs under the project as well as the home directory.** v0.91.0 read skills and custom commands from `~/.claude`, else `~/.opencode`, else `~/.localcode`. A repo carrying its own `.claude/skills` and `.claude/commands` still had to keep a `.localcode` copy of them. The same chain now runs under the project directory too, resolved independently of the home one: a repo on `.claude` with a home on `.localcode` is an ordinary arrangement rather than a conflict, and a project skill still wins over a global one of the same name.

The trade is the one this chain makes everywhere. A repo whose `.claude` holds only settings shadows its own `.localcode/skills`. Startup logs both roots and `/reset-skills` names both directories, so it is visible rather than silent.

**Windows is the same, and the CI now says so.** Nothing in the resolution is platform-specific — the roots are directory names joined with `filepath.Join`, under the project and under the home directory `USERPROFILE` names — but nothing ran there either. The three resolution packages run whole on the Windows job, with the two wiring tests, because a claim about path joining should be executed on the platform it is claimed for.

## v0.91.0

**Skills, custom commands and global rules are read from the agent directory you already have.** A skill is `<name>/SKILL.md` with YAML frontmatter, which is Claude Code's convention, and a custom command is `<name>.md` with frontmatter and a prompt body, which is opencode's. LocalCode has always read exactly those formats out of `~/.localcode`, which meant copying files into a third directory to use them here. It now reads them where they are: `~/.claude` if that exists, else `~/.opencode`, else `~/.localcode`. Under `~/.opencode` the commands directory may be named `command`, as opencode names it.

One root answers for all three kinds and the first that exists wins outright. Nothing is merged: a home with `~/.claude` reads that root and never looks at the other two. An empty winner still wins, so `~/.claude` without a `skills` directory means no global skills rather than a fall through. Startup logs the root it chose and `/reset-skills` names the directory it read, because a rule that can silently drop a file has to say which file it kept.

The global rules files change with it, and this reverses an earlier decision. `~/.localcode/AGENTS.md` and `~/.claude/CLAUDE.md` used to be read together, precisely so that nobody who set up LocalCode after using Claude Code lost the instructions they had already written. Standing instructions read better as one voice than as two sets of conventions spliced together, so they now come from the winning root alone. Inside that root both names are still read, since they are two names for one thing.

`config.json` does not move. It is always `~/.localcode/config.json` with the project-local `.localcode/config.json` override, and project-local skills, commands and `AGENTS.md` still win over the global ones.

## v0.90.0

**`/llm-doctor` now probes muse the way muse asks to be run.** The first version sent every canary at temperature 0 with a fixed seed, so that a different answer could only mean a different server. Muse does not allow that: its vLLM recipe says not to decode greedily, asks for temperature 1.0 with `top_p` 0.95 and `top_k` 64, and reports identical greedy requests coming back at 70, 80 and 86 completion tokens. It also takes its reasoning strength from the system prompt rather than from `reasoning_effort`, and asks for `high` on coding work. Canaries now go out that way, the report names the sampling it used, and gemma keeps temperature 0.

Determinism is gone, so each canary is sent twice. A canary that passes one run and fails the other has measured a coin toss and is reported as inconclusive rather than as whichever side came up first, and the report says how many answers differed between the two runs.

**Verdicts are withheld instead of guessed.** The token budget was 16 to 128 tokens per canary, which a reasoning model spends before it writes a word: against a real server three of the four canaries failed with empty content and `finish_reason: length`, and none of those failures was about the server. The budget is now 2048 for every canary, and an answer that never began is reported as inconclusive rather than as a failure. An answer that ends of its own accord with everything in `reasoning_content` is still a failure, because that is the closed-channel bug muse's recipe warns about, and it now says so.

**`system_fingerprint` is read off the answer and compared against the baseline.** Behind a gateway that routes only `/chat/completions`, `/version` and `/metrics` are not reachable and the server facts came back empty. vLLM stamps its build and its tensor parallelism on every answer, so that is where the build now comes from, and a server swapped underneath shows up as a difference like any other. `/version: not offered` is no longer printed as "not vLLM" when the fingerprint names one.

The report also keeps how long the model reasoned for each canary, and the printed `curl` line names the `Authorization` header when the profile carries an `api_key`, since without it the replay is a 401. The key itself is never printed.

## v0.89.0

**`/llm-doctor`: what a client can find out about a local model's server.** For the day a muse or gemma that answered well yesterday loops today. The command asks the server what it reports about itself (the model id and `max_model_len` from `/v1/models`; on vLLM also its version, the KV cache dtype, preemptions, cache use and how many requests finished by length), sends four fixed canaries at temperature 0 with a seed (a tool call that must come back structured, a code fix, an exact one-word reply, a count that must stop), judges each, and keeps the run under `~/.localcode/doctor/`. `/llm-doctor baseline` keeps the last run as the reference; later runs list what differs, localcode's own version included, so a change on the client side is named rather than blamed on the server. A failing canary's request is written beside the run for replay with `curl`.

The report says what it can: that the server reports different facts, or that the same bytes get a different answer. The cause lives in the server's flags and logs, and the report does not claim one. The command exists only for models whose name contains `muse` or `gemma`, and only over an OpenAI-compatible provider.

The `/update` help line still said it refuses while anything is running; it hands over instead, and the line says so now.

Two sessions created inside one tick of the clock got the same id, and the second was refused as already existing. Windows moves `time.Now` in steps of up to sixteen milliseconds, so a quick second click on the new-session button could hit it; the Windows CI runner did. Ids are now strictly increasing within a process.

## v0.88.0

**Startup auto-update is on for Windows.** It had been off there for two reasons, and the handoff answered both. Applying the MSI unasked meant a UAC prompt; the install is now the one a handoff uses — the zip, a rename or a staged copy, no elevation. And a Windows process cannot exec into a new image; instead the new binary is started beside the starting process on the listener that process already holds, before anything is served, and the starting process runs the TUI, holds the console, or fronts the desktop window against it. That is the state a `/update` handoff leaves things in, arrived at from the start. The daemon is the new version from the first message.

Under Program Files the installed binary is never replaced by this path — it is staged under `%LocalAppData%\localcode\bin` — so each start compares the release against the newest binary this machine can already run, the staged copy included, and hands off to that copy without downloading the same release again. The desktop window is given a proxy to the successor daemon: the page is served by the new version, so it is the new interface; the two routes that open native dialogs stay in the window's process. The settings window's install button still runs the MSI, with its UAC prompt, and is what brings the Program Files copy up to date.

A process started by a handoff now serves the listener it was handed whatever mode its arguments name, since a successor to the desktop window is started with the window's arguments and must not open a window of its own.

## v0.87.0

**The handoff works on Windows.** v0.86.0 said a socket could not be passed to another process there and the update was an MSI, so `/update` restarted and refused while work was running. Both turned out to be answerable.

The socket crosses as an inherited handle: `TCPListener.File` duplicates it through `WSADuplicateSocket`, the handle is marked inheritable and listed for the child, and `net.FileListener` on the other side wraps it back — all of it standard library, since the `net` package's file support became "unix or windows". The readiness and terminal-alive pipes cross the same way; their handle values travel in the environment, where Unix uses fixed descriptor numbers.

A running `.exe` cannot be written over, but it can be renamed, which is what every self-updating program on the platform does: the running binary is moved aside and the new one takes its name. That serves a portable install. An install under Program Files cannot be written by this user without elevation, and a handoff must not wait on a dialog, so there the new binary is staged under `%LocalAppData%\localcode\bin` and the successor runs from it; the Program Files copy stays as it was until the settings window's install button, which runs the MSI, brings it up to date. `/update` on Windows always installs from the zip for this reason, and the install button keeps the MSI.

The Windows CI run now executes the packages with Windows-only paths, including the two-process handoff test with real inherited handles, rather than only building them.

Unchanged: startup auto-update stays off on Windows, since applying an MSI unasked means a UAC prompt, and a console program cannot be put back in its terminal after a restart — which is exactly why a handoff, where nothing restarts, is worth more there than anywhere.

## v0.86.0

**`/update` no longer restarts the localcode you are looking at.** The daemon under the TUI is replaced; the TUI is not.

The TUI is an HTTP client even when it shares a process with the daemon: it dials the loopback address the way the browser does. So the daemon can be swapped the way a web server is upgraded without dropping connections. The new binary is started with the listening socket already open and begins accepting on the same port; the old daemon stops accepting and finishes every turn and background task it has; every open stream is told (`daemon.replaced`) and then ends the way a lagging stream ends, so the TUI and the browser reconnect from their last sequence number and land on the new daemon. The screen never clears, a turn that was running finishes where it started, and the next message goes to the new version. The old process keeps running as the TUI alone; when it exits it asks the daemon it left behind to stop, and if it crashes the daemon notices the terminal's pipe closing and stops on its own.

Two daemons never write one session at the same time. Each keeps a session's log in memory and hands out sequence numbers from a counter, so a second writer would collide on a number or append to a copy the first no longer has. The retiring daemon publishes which sessions it is still writing (`.handoff.json` in the sessions directory, under its process id), the new daemon answers writes to those with the 409 both clients already queue on, and reads each one again from disk the moment it is released. Scheduled bookings are not fired by the retiring daemon; the new one rebuilds them from the log and arms them itself.

What stays old until the next start is the TUI's own code, which is a thin client. Not on Windows, where a socket cannot be passed to another process and the update is an MSI: there `/update` restarts, and refuses while work is running, naming what it found.

**"Allow for session" now means the session, not the process.** A session grant lived in a map, so it held until the process ended: a restart, an update, or now a handoff had the model asking again for a directory it was told it could read an hour ago. The log already recorded the tool, the rule and the directory in the request and the scope in the answer; pairing them by id rebuilds the grants. `/read-outside mem-clear` writes `permission.forgotten` so the replay honours a forget in order.

Also:

* `GET /api/version` reports the daemon's process id, which is how a client tells one daemon from the one that replaced it on the same address.
* `POST /api/daemon/shutdown`, loopback only, for the TUI that outlived its daemon.
* The Web UI says, once, when the daemon under it was replaced, and that a reload gets the new interface.

## v0.85.0

**localcode updates itself at startup.** A newer release is installed before anything is served, and localcode comes back on it. On by default; `"auto_update": false` in config.json turns it off, and a project's own config.json can turn it off for that checkout alone.

Startup is where this belongs, and the reason is what an update costs rather than what it gains. Replacing the binary means `exec`, and `exec` ends every turn in flight and every background task with it. At startup there are none: nothing is being said to a model, no shell command is running, and the conversations it would interrupt have not been opened yet. So the update that would be rude at any other moment is free here, which is why it is the only place localcode replaces itself without being asked.

It cannot fail into not starting. No release, no network, no asset for this platform, a refused write, a download that did not match its checksum: each one ends with localcode starting normally on the build it already had. The check is given four seconds, so a machine with no route to GitHub costs a pause and not a hang. A failure that is not simply "nothing to install" is printed, because somebody who turned this on is owed the reason it did nothing.

Not on Windows. Applying an update there runs `msiexec`, which asks for elevation with a dialog, and afterwards nothing can put a console program back in the terminal it was started from. An update that cannot finish is not one to start unasked, so Windows keeps the settings window's button, where a person clicked something.

**`/update` does the same on demand,** from the prompt box in either client, and refuses while anything is running anywhere on this daemon, naming what it found. That is stricter than the settings window's button on purpose. The button is clicked by somebody looking at the window that shows them the turn they would be interrupting; a command typed into one conversation replaces the program for all of them, including the ones nobody is watching. The session that typed it is left out of the turn check, since the turn recorded against it is the command itself.

A restart is not avoidable and is smaller than it sounds. `exec` keeps the process id, the terminal, the standard streams and the arguments; the session list, each conversation's history and the token totals are read back from disk; the browser reconnects on its own. What does not survive is work that was in flight, which is what both entrances are arranged around.

Also in this release:

* **A build with no version stamped into it never looks older than a release.** `go build -o localcode ./cmd/localcode` leaves the version at `dev`, and if that compared as older than the newest tag, the first run of every development build would download a release and `exec` into it, replacing the binary somebody had just compiled. The comparison already answered this correctly; it is now a test, because it became load-bearing the moment updating moved to startup.
* **The check-and-download half of updating is one implementation.** The settings window's button and `/update` differ in what they do with a refusal — one has status codes, the other has a sentence — and in nothing else.

## v0.84.1

Five fixes from four reports. One of them was found while reviewing the others, and turned out to be the real cause of a symptom an earlier fix had explained with a guess.

* **A prompt sent after `/compact` arrived glued to the end of the summary.** On an OpenAI-compatible endpoint, and only there. Compaction replaces the history with a single message holding the summary, so the next prompt is a second message in the same role, and the two are merged to keep the alternation Anthropic and Bedrock require. This adapter is the one that has to flatten a message's several blocks into the one string the wire format gives it, and it was joining them with nothing at all:

  ```
  ...they discussed three files.fourth question, after the compaction
  ```

  The question the person asked reached the model as the tail of a sentence about something else. Blocks are now separated by a blank line; a message with one block is byte-identical to what it was, which is every ordinary turn. Anthropic and Bedrock were never affected: both keep the blocks apart on the wire.

* **`/compact` did not say what it had done.** It changes what is sent and leaves the screen exactly as it was, so "Conversation compacted." with no number in it is indistinguishable from a command that did nothing, and was reported as one. It now names how many messages left the model's context, and repeats the half people do not expect, the way `/clear` already does: this is not a delete.

* **A debate left its rounds in the conversation.** The rounds run in this session because the author needs the history and the cached prefix it has been building. That is a reason for them to be there while they run and none at all for afterwards. A round brief is localcode's own text in a message from you, and it ends in an instruction — "Fix what you agree with ... Do not ask for another review: it happens on its own when your turn ends" — that is false the moment the debate is over, with nothing in the request to say so. Three rounds of three reviewers is also several kilobytes of review text on every message sent afterwards, for a panel that has finished.

  A debate now costs the conversation what a delegation costs it: the result. When it ends, the model's context holds the task and the work as it now stands. The rounds stay on screen and in the log, and the closing line says so. A debate that produced no answer leaves nothing, since the opening was localcode's message on the author's behalf and keeping it alone would end the history on a message nothing answered.

  The collapse is a function of the history alone, so the live path and the one that rebuilds a session from its log cannot disagree about the same debate, and it confirms the position it is about to collapse against the debate's own opening message rather than trusting an offset that auto-compaction is allowed to invalidate.

* **A debate could start from a prompt with no `/debate` in it.** The Web UI's debate dialog sends its command through the prompt box, which is right: the transcript records the command that started the debate, and every guard the box already has applies. But it wrote over whatever was being composed there. On the sending path that draft was gone. On the path where a command cannot go — one will not run while a turn is in flight, so it is refused and deliberately left in the box to retry — the person was left holding a command they never typed. The next thing typed landed after it and went out as `/debate girl 3 review the parserwhat is 2+2`. The dialog now borrows the box and gives it back.

* **An unsent prompt followed you into another conversation.** One prompt box serves every session, and switching rebuilt everything around it — transcript, tasks, resume point, recall, permission switches, booked work — while leaving the text in it exactly where it was. A sentence composed in one project arrived in another, where the next Enter would have sent it to a different model in a different directory. Drafts now belong to the conversation they were typed in, and are stashed rather than dropped: the detour into another session is exactly when a half-written prompt is worth still having on the way back. Both clients.

## v0.84.0

* **A `/command` completes where it is written, not only at the start of the box.** The right arrow finished a `/name` only when the name was the whole prompt: a command *was* the prompt, so `/pdf-tools merge a.pdf` was past completing. That stopped being true in v0.83.0, when a prompt could start mentioning a command rather than being one, and a name inside a sentence is exactly where it is hardest to remember. `read the mail, then run /tid` now finishes to `/tidy-context` and leaves the sentence on both sides of it alone.

  It is the rule `#<conversation>` already followed, so there is now one rule rather than two: the token under the cursor, spliced back where it was. In the TUI and the Web UI alike.

  **A slash that does not open a word is a path.** The scan takes the nearest slash before the cursor and requires whitespace or the start of the box in front of it, so `internal/tui/co` and `/Users/me/co` both stop on a slash with a letter behind it. There is no rule about paths anywhere; that one falls out. What is left is a real collision, `read /u` being both a path and the prefix of `/usage`, and it is left to the candidate list: a prefix matching no command offers nothing at all, and the last stop on the walk is always the text as typed.

  **References are matched first, and not because they are likelier.** A quoted title may contain a slash, so `#"the parser /rewrite` is a half-typed reference; a scan taking whichever sigil sat nearest the cursor would hand it to the commands and complete it to nothing.

  One limit, stated rather than worked around: a Korean particle attaches with no space, so `/tidy-context를` is one word, and going back to a name already written that way puts the cursor inside a word, where the arrow is a cursor key and stays one. The order people type in does not hit it, since the name is completed first and the particle typed onto the end.

* **Pressing the right arrow at the end of a Korean prompt crashed the TUI.** Not a hang or a wrong completion: a panic out of `handleKey`, taking the program down. The cursor offset the completions were handed came from the text widget's `CharOffset`, which is a *display width* rather than a count of characters. A Hangul syllable is two cells wide, so on any prompt with enough CJK in it the offset ran past the end of the text and the check for "is there a word after the cursor" indexed off the end of it. The two numbers are equal for anything ASCII, which is why every test missed it and why it only ever happened in Korean.

* **A prompt longer than the input box was scrambled before it was sent.** The worst of the three, and it had nothing to do with completion. Typing past the width of the box put every later keystroke back near the start of the line, so `the quick brown fox jumps over the lazy dog and then keeps on running past the edge` reached the model as `theps on running past the edge quick brown fox jumps over the lazy dog and then kee`. Not a display fault: that is the text the request carried.

  The same class of mistake as the crash above, one layer up. The layout pass that runs after every keystroke compared the number of *logical lines* against the height of the box in *visual rows*, so a single prompt long enough to soft-wrap looked like content that fits, and the pass ran and restored the cursor to a column measured from the start of the wrapped row rather than the start of the line. Both halves are fixed and each was checked on its own: the column one stops the text being scrambled, the guard stops the cursor being scrolled out of sight while typing.

  TUI only. The Web UI and the desktop window use a browser text box and were never affected.

  No test had ever typed into the prompt box one key at a time; every one of them put text in with `SetValue`, which does not go through the layout pass. Three now do, in English, in Korean, and across several lines.

## v0.83.0

* **The model can run this session's commands, if you let it.** A built-in, a custom command or a skill — each runs **as a turn of its own** in the same conversation, immediately after the turn that asked for it. `/model-invocable on|off` toggles it, config.json's `model_invocable` holds it, and the settings window has it under **Commands the model may run**. Off by default.

  Until now nothing of the sort was reachable, and one route in had been closed on purpose: a delegated task's text used to walk the command table, and a task whose first line read `/permission-skip-all on` flipped the child's permission switch. This reopens that ground deliberately, behind a switch and a list.

  **Two levels, answering different questions.** The switch is *whether*; what it reaches is *which*, written down separately so turning the switch off does not throw away the choices. A built-in is named in config.json's `model_commands`, with its slash. A custom command or a skill opts itself in with `model_invocable: true` in its own frontmatter — the better place for it, since that file is text you wrote.

  **There is no wildcard.** The list includes `/permission-skip-all` if you write it, and that should be a deliberate act with a name in a file rather than something a `*` could sweep in.

  **The name carries its slash.** The model calls `/tidy-context`, not `tidy-context`, and a call without one is refused rather than repaired: a model that wrote `compact` may have meant the word. It is also what you type, so there is one spelling for the thing.

  **A command containing `` !`shell command` `` cannot be model-invocable.** That splice runs at render time, through neither the `bash` tool nor the permission gate — fine when a person typed the command's name, since they wrote the file and chose to run it, and not fine when a model calls it. The command still works when you type it; only the automatic invocation is refused, and `/model-invocable on` names each one it refused and why rather than leaving a frontmatter line that silently did nothing.

  What runs is the command line itself, fed back through the same router that answers the person, so a built-in, a custom command and a skill all work with no case for any of them. A command run this way cannot run another: one booking the next is a loop with nothing bounding it.

  **Worth reading before turning it on.** The model decides when to run a command from what it has read — files, command output, and whatever an MCP server returned. Anything on the list is reachable from text the model did not write. The switch, the list, and the settings note all say so.

## v0.82.0

* **A local model's reasoning is shown instead of being dropped.** Reported as: muse glimmer runs tools with no explanation and then says it is done. The work was right; the thinking that led to it never reached the screen.

  It never reached the process either. The OpenAI API has no field for reasoning, so every runtime that streams it invented one — `reasoning_content` on DeepSeek, vLLM, SGLang, LM Studio, llama.cpp and Ollama, `reasoning` on OpenRouter and others — and the openai-compatible adapter's stream shape had neither. The bytes arrived and were discarded by `encoding/json` before any of localcode saw them.

  Both clients already knew what to do with it. `EventThinkingDelta` has existed since the Anthropic adapter got one, the TUI has said **thinking** in its status line for as long, and the Web UI has a handler that renders the text. There was simply never an event for them to receive: across 94 sessions of real use, not one thinking event had ever been written.

  Both spellings are read, since which one a server sends is not something the person running it chose. The block closes on the first content or tool call, because this protocol has no end-of-reasoning marker — the field just stops appearing — and also on a finish reason or a closed stream, so a reply that reasons and then says nothing does not leave the status line stuck.

  Reasoning is watched and then forgotten: broadcast to the clients, never written to the session log, and never sent back. That last part was already true by accident — `toOpenAIMessages` has no case for a thinking block — and is now pinned by a test, because a later default branch that started serialising them would put a field on the way back in that most servers reject.

  A reply with no reasoning produces exactly the events it did before.

## v0.81.1

* **A debate could leave a session that never finished its turn, and every message after it went into that turn.** Reported as: after using `/debate`, ordinary prompts run as debates too.

  The turn loop has one ordinary reason to stop — the model stops asking for tools — so a model that asks for the same tool forever is unbounded. `Verdict` was relying on prose to stop it: the tool result reads *"Recorded: approved. The debate ends here; nothing further is needed from you."* A model that did not take that called `Verdict` again, and again. Reproduced against a real daemon: **one `/debate` produced over a thousand model requests** and a message list 1996 long, with the session busy throughout. A daemon hands a message typed during a running turn to that turn as text rather than starting a new one, which is why the next ordinary prompt looked like part of the debate.

  A sentence asking a model to stop is a request. Two mechanisms replace it.

  A tool can now declare that its call was the end of the work, and the loop ends the turn when one runs. `Verdict` does, except when it is recorded with no findings, which asks to be called again. `Answer` does too, for the same reason one step over: an orchestration stage that has answered in its declared shape is finished, and left alone a model calls `Answer` again with the same fields.

  And a turn that takes three steps in a row asking for nothing it has not already asked for is ended, with a line in the transcript saying so rather than a silence that looks like a finished turn. Repetition rather than a step count is the signal, so a long turn doing real work is untouched: re-running one command after an edit is not a repeat, because the edit is new work and resets the count.

  The same scenario now costs two model requests, and the message after it starts a turn of its own.

## v0.81.0

* **`/clear` starts the model fresh and keeps the conversation.** It holds none of the history; the transcript and the log hold all of it. Compaction replaces the history with a summary, this replaces it with nothing, and neither removes anything: scroll up after a `/clear` and every message is still there, still in the log, still there when the conversation is reopened tomorrow.

  It is a barrier appended to the log rather than an edit of it, for the reason this project has already had to write down once: the context window is bounded for the model's sake, and a session's own record must survive until the session is deleted. That also means it survives a restart, which an in-memory change would not — the daemon replays the whole log on startup.

  Deliberately not a compaction event with an empty summary. That barrier only fires when the summary is non-empty, so an empty one is skipped and a restart replays the entire conversation, which is the exact failure the barrier exists to prevent.

  Cumulative `/usage` totals are unchanged, because those tokens were spent and a number that goes down when you clear is one nobody can reconcile with a bill. The context gauge does reset: it is a reading of a history that no longer exists.

* **`/rewind` undoes the last turn, the files with it.** The exchange leaves the model's history, and every path `write_file` or `edit` changed in that turn is put back as it stood before the turn's first write. A file the turn created is removed. Run it again to go back another turn.

  The scope is [Claude Code's checkpointing](https://code.claude.com/docs/en/checkpointing), copied deliberately, and it is enforced by which tools are hooked rather than promised in a sentence: **a shell command's writes are not covered**, nor a background sub-agent's, nor your own edits, and a symlinked path or a file over 8 MiB is left alone and counted as such. The reply says all of this every time. A restore that quietly puts back three of the five files a turn changed would be worse than one that puts back none.

  Pre-images live content-addressed beside the session log, not inside it — a session's whole log is held in memory and replayed to every reconnecting client, so a file's bytes in an event would be paid for on every reconnect. They are deleted with the session.

  It refuses in a scheduled run or a `localcode run` pipe, because it writes to a real project with nobody watching, and while a background sub-agent from the conversation is still working, because undoing the turn that launched it leaves it running against files it no longer agrees with.

* **Neither command can arrive mid-turn.** A message typed while a turn is running is handed to that turn as trailing text and never walks the command table, so `/clear` would have reached the model as a prompt that says `/clear`, and `/rewind` as a suggestion to undo the turn currently writing the files it would restore. Both are now refused with the reason until the turn finishes.

* **A restored session no longer keeps history the log does not justify.** `RehydrateSession` set the rebuilt history only when it was non-empty. That reads as caution and was a latent bug: a conversation that rebuilds to nothing left whatever was in memory in place. Harmless at startup, where memory is empty, and wrong everywhere else it is called from — which now includes a rewind and a session coming back off the shelf.

* **A built-in name wins.** A custom command at `.localcode/commands/clear.md`, or a skill named `rewind`, is shadowed by these: the built-in routes are tried before the custom-command and skill routes. Rename yours if it collides.

## v0.80.1

* **A turn nobody is watching is no longer told it is scheduled work.** The refusal a tool gets when it needs permission and there is nobody to ask named one of its two callers: *this turn is scheduled work with nobody watching*. A `localcode run` in a pipe is the other, and it waits not at all, so the same sentence also read "nobody answered within 0s" — which describes somebody having been asked. Both halves now say what is true of either caller, and the no-wait case says there was nobody to ask rather than reporting a wait that did not happen.

* **`Orchestrate` in a pipe needs permission a pipe cannot answer, and USAGE now says so.** The tool asks every time, by design: a run is up to 32 agent turns and half an hour. A pipe has nobody to answer, so the model writes an entire plan and receives a refusal for it, and nothing runs. Two ways through: `--skip-permissions` on the run, or `"permission": {"Orchestrate": "allow"}` in config.json, which is the one for a machine that does this regularly. Both are now covered by tests, since a setting somebody puts in a file and relies on should not be advice. `Task` delegation is unaffected either way, because starting a sub-agent has no effect of its own and every tool it then calls is gated in that sub-agent's own session.

* **Smart Agent and orchestration are now release gates rather than things to check by hand.** Six tests, each verified to fail when the code it covers is removed.

  The one that matters most compares a run's tool roster against the daemon's and fails on any tool the daemon registers and a run does not, unless that name carries a written reason. That is the shape of the v0.80.0 defect exactly: a tool added to `buildDaemon`, `buildOneShot` left untouched, and nobody deciding anything. It now cannot pass without somebody either adding the tool or writing down why a run cannot have it.

  The others cover what was verified only by argument: a plan really running its stages through a real turn and answering in its declared shape; a plan refused with no stage started when nothing has answered for it, and run when a config rule has; a `Task` delegation making the round trip, with the specialist's read-only restriction asserted on the request itself; and a run not exiting while a sub-agent it launched is still working.

## v0.80.0

* **Smart Agent works in `localcode run`.** With `smart_agent` on, a one-shot run was sent the orchestration prompt — *send the wide reading to a sub-agent via the `Task` tool* — and was never given the `Task` tool. `buildOneShot` deliberately left out the task manager, which is what the delegation tools are built on, and the prompt did not follow that decision.

  That is worse than not shipping the feature. A policy describing a tool the model was not given is a turn spent looking for it, and from outside it looked like a model that would not delegate: repeated `grep` calls, no `task.spawned` events, a tool pattern indistinguishable from Smart Agent off, and no change even when the run was told in as many words to use `Task`.

  A run now registers `Task`, `TaskBackground` and `TaskCollect`, and, with `orchestrate` on, `Orchestrate` and the tool a stage answers with. Background delegation is in rather than deferred because it earns its place inside one turn: three independent questions launched at once cost what one costs, which is most of what Smart Agent is for and the whole of what a harness measures.

  Three tools are still left out, and each would otherwise be one that can only refuse. `Schedule` books work for a time after the process has exited. `session_read` has only this run's own conversation to look at. And a debate can only be started from a conversation somebody is having, which a pipe is not.

* **A run waits for the sub-agents it launched.** A background task is rooted in the task manager's context rather than the launching turn's, precisely so that it outlives the turn — which needs somewhere to outlive into. A daemon is that; a one-shot run is not. Exiting would have killed an `implement` sub-agent mid-edit, having already told the model the work was under way. The wait is announced on stderr, so a pipe that goes quiet after the answer is not mistaken for one that hung, and `--timeout` bounds it as it bounds everything else.

* **A scheduled run and a sub-agent are no longer offered a Debate tool that will refuse them.** `debateRefusal` names three kinds of turn that are not a conversation somebody is having — unattended, delegated, and already inside a debate — and only the third was being kept out of the offering. Found while deciding whether `Debate` belonged in a one-shot: it does not, because every turn in a pipe is unattended, which also meant the daemon had been advertising it to every scheduled run.

## v0.79.2

* **Every multi-turn conversation on Sonnet 5 failed with a 400 after the first few turns.**

  ```
  messages.5.content.0.thinking.thinking: Field required
  ```

  A thinking block has to go back to the model unchanged on the next turn, and on the current Claude models its visible text is routinely empty: `display` defaults to omitting the reasoning on Fable 5, Opus 5, Opus 4.8, Opus 4.7 and Sonnet 5, so the thinking happens and is billed and only the words are withheld. What arrives is a signed block whose text is `""`.

  `omitempty` dropped that field on the way back out, so the continuation carried `{"type":"thinking","signature":"..."}` and the API refused the whole request. The first turns worked because they had no thinking block to replay yet — which is why this looked like a conversation that went wrong partway rather than a request that was always malformed.

  Not fixed by dropping `omitempty`: one struct carries every block type, so an unconditional `json:"thinking"` would put `"thinking":""` on text, tool_use and tool_result blocks, which the API rejects just as firmly in the other direction. A thinking block now marshals through a shape of its own, which also carries the cache breakpoint — a thinking block is the last block of its message when it is the only one, and that is a place `markConversationCache` lands one.

  The signature is emitted unconditionally for the same reason. It cannot currently be empty on a block that is sent, since `toAnthropicMessages` drops unsigned blocks, but a wire shape should not depend on a guard in another function to be correct.

  Two other paths were checked and are not affected. Rehydration never reconstructs a thinking block at all: `thinking.delta` and `thinking.end` are broadcast and never written to a session log, so a restarted daemon has none to replay. Bedrock carries reasoning through its own types, where `Text` is a `*string` the SDK marks required — `aws.String("")` is a non-nil pointer and serialises as `"text":""`. Both now have tests, since the reason each is safe is worth pinning rather than remembering.

## v0.79.1

* **`localcode run --session` keeps the conversation.** Without it a run is thrown away, which is what makes a thousand benchmark runs cost nothing; with it the conversation can be picked up in the TUI or the Web UI afterwards.

  Where it is written depends on whether a daemon is already listening, and that split is not a convenience. A daemon reads the session directory once, at startup, and never looks again — so a conversation written straight to disk beside a running daemon is real and invisible until it restarts. When one is listening the run goes through it and the session appears at once; when nothing is, the run happens here and is written to disk. Either way exactly one process is writing to that directory, which is the condition this project has already had to fix the reading side of.

  `--server` names a daemon outright, and `--listen` says where to look for one; the probe is the same one that decides whether starting up should attach instead of binding, so the two cannot disagree about what counts as a daemon being present.

  The flags that shape a turn — `--bare`, `--profile`, `--model`, `--skip-permissions` — cannot travel to a daemon, which builds its own. Passing one alongside `--session` runs it here and says what that costs, rather than refusing: a script that works on a machine with no daemon and fails on one with a daemon is the worse surprise.

## v0.79.0

* **`localcode run` answers one prompt and exits.** Every other way in ended in something that stays — a TUI, a desktop window, or a daemon serving an API — and none of them can be put in a pipe, which is what a benchmark harness, a git hook and a shell script all want. The absence showed up as a row of "no one-shot CLI mode" in somebody's comparison of coding agents, and the row was correct.

  In-process rather than through the daemon. The daemon is the right answer for something you attach clients to and the wrong one here: it binds a port, it outlives the answer, and two of them sharing a session directory is a hazard this project has already had to write down. A run leaves nothing in `~/.localcode/sessions` either — the conversation is in memory and goes when the process does, so a thousand benchmark runs leave a thousand of nothing.

  It is the same wiring the daemon uses, not a second copy: `loadConfig`, `buildProviders`, `buildRegistry` and `buildSystemPrompt` are where the rules live, and what differs is only the composition — no session directory, no rehydration, no scheduler, no task manager, no trace.

* **`--format text | json | stream-json`.** `text` streams the answer as it arrives, because a one-shot that prints nothing for ninety seconds is indistinguishable from one that hung. `json` prints one object with the result, the usage and any error. `stream-json` prints one event per line — the event stream itself rather than a new schema, so a harness written against it is written against the thing every other client reads instead of a summary that could drift from it.

* **`--profile` and `--model`.** The config is loaded fresh for the process and never written back, so pointing an agent at another profile and overriding that profile's model is a local edit nothing else will ever see — a great deal simpler than threading an override through the turn. A name that is not configured is refused with the list of ones that are, since a benchmark run against the wrong model is a result nobody can tell is wrong.

* **`--bare` loads nothing but the base prompt.** No `AGENTS.md`/`CLAUDE.md`, no skills index, no memory index, no custom commands, no hooks, no MCP. Each of those is real context in ordinary use and an unfair advantage in a comparison against a tool that was not given it. It creates no directories either, which the ordinary path does for its memory index.

* **Nobody is watching a pipe.** A tool needing permission is refused at once with the reason rather than waiting for an answer that is not coming — the same rule a scheduled run follows, minus the five minutes it waits for somebody at the desk, since a pipe has no desk. `--skip-permissions` sets this run's skip-all switch, the same one `/permission-skip-all` sets. A failed run exits non-zero, and `--format json` carries the reason rather than leaving it on stderr only.

## v0.78.0

* **Scheduled tasks can repeat.** `매일 9시`, `every 2 hours`, `1시간마다`, `매주 월요일 저녁`. The rule comes off the front of the time and what is left is the first run; with no time of day in it the first run is one step from now, which is a reading rather than a guess — picking nine in the morning for "매일" would be the guess.

  Repeats were refused for years and the refusal named its own price: *a repeat needs a stop condition and a policy for what happens when it fails, and neither exists yet*. Both exist now. Three ways to stop — a count (`--times 10`), a date (`--until`), or neither, which runs until you delete it — and **three consecutive failures suspend it**. That last part is what makes "until you delete it" safe to offer at all: an expired credential fails identically every time, and an unattended turn that needs a permission nobody answers waits five minutes on every occurrence, so without it one wrong booking is a machine that wakes up forever to do nothing. A run that works clears the count.

  The rule is a step and a unit rather than a duration, because a day is not 24 hours twice a year — "매일 9시" across a daylight-saving boundary stays at nine rather than walking to eight and carrying on walking. A missed stretch is not caught up: three days of the machine being off moves an hourly series to the next moment in the future rather than firing it seventy-two times.

  Repeats by the month are refused, since a month is not a fixed length and the 31st is not in every one; so is anything under a minute, since a run is a whole session and a model call.

* **Each run of a repeating task is its own session, and says so at the top.** The run session id used to be fixed per booking, so a second occurrence would have failed outright — creating a session that already exists is an error. Each run now has its own, and its transcript opens with a line naming the booking, the run number and the moment, the way `session.forked` names what a copy was copied from: opened on its own, a run session is otherwise a conversation that begins with an instruction nobody in it typed.

* **`--keep` bounds what a repeat leaves behind.** `-1` keeps every run's transcript, `0` keeps none, a number keeps that many of the most recent, and the default is ten. Nothing was ever going to prune these — an hourly job is twenty-four sessions a day — and a default nobody chose should not be the one that grows without limit, nor the one that silently throws everything away. Keeping none really does delete the run that has just finished; what survives either way is the record of whether each run worked, which lives on the conversation's own log rather than in the run's transcript.

* **Double-clicking a scheduled task opens the booking.** Every field on the panel row is one line with an ellipsis — the time, the name and the prompt alike — so a booking whose prompt is a paragraph showed its first few words and had nowhere to show the rest. Since the prompt is the whole of what the task will do, the panel could not answer the one question worth asking of it. The row now opens in the window Settings uses: when it runs, its status and name, the whole prompt with its line breaks, the agent, and the error if it failed. Read-only, because rename and delete are on the row already and a window opened to check something is the wrong place to change it by accident.

  A single click still opens the result, so the two gestures share a row: a click on a task that has run waits briefly to see whether a second one is coming, and a task that has not run yet has no result window to wait for and shows its booking at once. Double-clicking a row no longer selects the text under the pointer, since the gesture means something here now.

## v0.77.0

Reported as "a session's old conversation disappears", with the principle attached: the context window may be bounded for the model's sake, but the record must survive until the session is deleted.

The record was never the thing being lost. Compaction only ever replaced the in-memory history and never touched the log; the log is append-only and is removed only by deleting the session. Every defect below is in the reading of it, and there were six.

* **A reply cut off by a provider stream error was deleted from every later replay.** When a stream died mid-answer the loop returned without appending the `message.part.end` that closes a reply, so the text reached the log as fragments and nothing else. An unterminated reply is one the replay filter then deletes — `collapseFinishedDeltas` drops every fragment lying before the last `part.end` in the range — so the half-written answer was on screen while it happened and gone from every attach afterwards, the moment any later message completed. The bytes stayed in the log and no client read them again. The reply is now closed before the error is recorded. The model's history still excludes the failed turn, which is a different question and was never the problem.

* **The Web UI could not see past the last 400 events.** It opened every conversation with `?tail=400` and had no request, control or gesture that could ask for anything earlier — the whole log was on disk and unreachable from the browser. It now says so above the oldest message it loaded, and offers **Load the whole conversation**, which reopens the stream from the first event. Opening another session goes back to opening at the end.

* **The TUI transcript could not be scrolled at all.** The viewport held everything, but `Update` was never called on it, so the scroll bindings bubbles ships never saw a keypress — and the frame sets AltScreen, which takes the terminal's own scrollback away too. Anything past the last screenful was unreachable for the life of the process. `PgUp`/`PgDn` and `Shift+Up`/`Shift+Down` now scroll it. The USAGE claim that "both clients" keep their place when scrolled up had been false for one of them since it was written.

* **A reply that lost fragments to a reconnect stayed truncated.** `message.part.end` carries the whole reply as the daemon recorded it, and both clients threw it away whenever the message was still open — which is exactly the case where fragments went missing, since a reconnect resumes from the last id the client saw and never replays what it missed. The daemon's copy is authoritative and is now written over whatever the fragments drew; when nothing was missed it redraws the same characters.

* **After a failed session switch the TUI went permanently deaf.** Re-attaching asked to resume from `^uint64(0)`, meaning "replay nothing". That number does not survive the trip: the daemon seeds its live filter with it and then drops every event whose sequence fails to exceed it, and no sequence can exceed the maximum. The stream came up healthy and delivered nothing for as long as the client stayed on that session. It now resumes from the last sequence it actually received, which also replays what it missed while the stream was down.

* **A log whose sequences repeat lost conversation on every attach.** The backlog was filtered a second time on the way out, against a running maximum, so an event whose sequence failed to exceed the one before it was silently dropped. Ordinary logs ascend and never hit this; a log written by two daemons sharing one session directory does not, because their counters are independent and their appends interleave. The backlog is now sent as `Store.Events` selected it, while the resume id still only ever climbs so a reconnect cannot be sent backwards by one of those repeats.

## v0.76.1

* **A command whose exit status was an answer was reported as a failure.** Reported from a transcript: a sweep of `grep -n` calls across a file list, a third of them marked failed with no output, and then the entire sweep run again from the top, twice. Every one of the "failures" was a file that did not contain the symbol. `grep` exits 1 when it looked and found nothing, and the bash tool turned every non-zero status into a tool error whose whole content was `(exit error: exit status 1)` — so "this file has no matches" and "your command broke" arrived as the same result, and a model's recovery for a broken command is to run it again.

  The status is now read where its meaning is a contract rather than a guess: `grep` 1 is no matches, `diff` and `cmp` 1 is the inputs differ, `test` and `[` 1 is the condition is false. Those are answers and are no longer errors. `grep` 2 — it could not read the file — stays one, because a search that never happened must not read like a search that came back clean.

  Only where it is certain which program produced the status. `grep x f | head` exits with head's and `a && b` with whichever of them ran last, so neither is interpreted at all: a wrong explanation is worse than a bare number, since it would report a failed build as a search that found nothing.

  Everything outside that table now reads `(exited with status N)` rather than `(exit error: …)`. That a command exited non-zero is a fact; that it went wrong is an interpretation, and there are no grounds for it. And a command that printed nothing now says `(no output)`, because an empty result and a lost one were previously the same string — which is the thing `grep`'s "no matches" and `glob`'s "no files match" already refuse to do.

  This was found on a local model, where a wrong error is unrecoverable, but it was never a local-model fault: `diff` reporting that two files differ has been an error for every model since the tool was written. Fixed unconditionally rather than behind the Smart Agent switch, for the same reason the tool-name dead end and grep's silent cap were — the answer was not worse, it was false.

* **A command that timed out and one the person interrupted were the same sentence.** Both arrived as `(exit error: signal: killed)`, and the two call for opposite things: a command that ran out of time wants narrowing and trying again, one the person cancelled with Esc wants leaving alone. Told the same thing for both, a model retries both. They now read `(no exit status: killed after the 2m0s timeout)` and `(no exit status: cancelled)` — localcode set the deadline and holds the context, so it never had to guess which of the two happened. A kill it did not cause, from the OOM killer or a shell that could not start, still reports the raw error, because there the error really is all that is known.

## v0.76.0

* **`#<name>` refers to another conversation.** "check #S2 against the file here" now resolves S2 by id, by exact title, or by an unambiguous title prefix, and tells the model which conversation that is, where it was working, and how to read it.

  What it deliberately does not do is fetch anything. Not one byte of the named conversation enters the message: a reference becomes a line of localcode's own text naming it, and the contents arrive only if the model asks for them through a new `session_read` tool. That split is the whole design. Splicing another conversation's transcript into a user-role message would put somebody else's typing, a model's own words, fetched pages and MCP output in one place where the only thing holding it down is a label, and a trust label is a declaration rather than a boundary. As a tool result the same text is held down by the shape of the code instead: it can reach history only as a `tool_result` block, which is hard-coded external with no argument a caller could pass; the tool is filtered by name in the registry; the result is capped before it is stored or sent; and a tool result never re-enters `SendMessage`, so a `#S3` inside the referenced transcript cannot resolve and a `/permission-skip-all on` inside it cannot reach the command router that once executed exactly that.

  Resolution never refuses. Every outcome — several matches, no match at all, the conversation you are already in — is a notice, and the turn goes on. That is affordable only because a reference produces metadata rather than content: in a splice design a wrong resolution silently changes what the model was given, so it would have to refuse, and refusing would make `#include` in a pasted C snippet a failed turn. `#42` is an issue number and is inert; `# ` is a heading.

  References are non-transitive, and by construction rather than by a check. A delegated turn does not resolve them, so a model cannot reach another conversation by writing the token into a sub-agent's prompt — and a delegated session is not offered `session_read` either, because one half without the other is decorative. Auto-delegation now declines a prompt that names another conversation rather than sending a sub-agent a bare `#S2` it cannot see.

  A reference to a conversation in a different project says so, and says which directory is which. That is the v0.75.1 defect arriving by another route: a referenced transcript is full of paths relative to its own project, and following one from here writes into the project you are not in.

  The right arrow completes a name in both clients, from the visible conversations and the archived ones alike — the one you put away last month being exactly the one whose name you cannot remember. Unlike a command, a reference sits inside a sentence, so the completion finds the token at the cursor and splices it back where it was instead of replacing the box, and the arrow is now a completion key at the end of any word rather than only at the end of the prompt.

* **A tool name the model got slightly wrong is no longer a dead end.** Reported from a transcript: five identical calls to `bash.command`, each answered `tool "bash.command" is not available to this agent`, each followed by the same call again. The message named the mistake and nothing else — not what the tools are, not that `bash` is one of them, not what to do next — so there was nothing in it to act on and the model guessed the same thing every time.

  A name that is unambiguously a decorated form of a real one now runs the tool it names, and the result says which spelling worked: `bash.command`, `functions.bash`, `readFile` for `read_file`. Anything else is refused with the roster attached. Resolution searches the tools the agent was actually offered, never the registry, so a misspelling cannot reach past a restriction, and an ambiguous name is listed rather than guessed at.

  Fixed unconditionally rather than behind the Smart Agent switch, for the same reason grep's silent cap and edit's unexplained miss were: a tool result that reports a failure without reporting its cause is a turn the model cannot recover from. That is not a way of working somebody opts into.

* **A streamed tool name arriving in pieces was truncated to the first piece.** The OpenAI streaming shape lets a function name arrive across deltas for one index, the way arguments do, and several local servers do exactly that. The adapter kept the first fragment and announced the call immediately, so `read_file` split in two became the tool `read_` — a name the registry then reported as one that does not exist. The name is accumulated now, and the call is announced once it can be known to be complete, which is when its arguments begin.

* **Deleting an archived conversation left it on screen.** The archive rows carry a delete button of their own, and it went to the same handler the session list uses, which refreshes the session list and nothing else. So the conversation was really deleted and the panel went on drawing it, under a count that had not moved, with retrieve and delete buttons that would now 404. Delete all had the other half of it: it removes archived conversations too, and the header went on counting them.

  The count fix in the previous round said the number is right whoever moved the conversation, and it was; deleting is not a move, which is exactly how both routes were missed. Both refresh the archive now.

* **Delete all now says that it deletes the archive too.** It always did, and both confirmations said only "Delete ALL sessions? This cannot be undone." A shelf is where things go so they are not lost, so someone who put ten conversations away and then cleared the list is entitled to know before the click rather than after it. The TUI picker and the Web UI button both name it now.

* **Green means the machine, amber means you.** Every light that says work is in flight now blinks green, and the only steady amber light in the product is a conversation stopped waiting for a permission answer. Before this, a running turn blinked amber and nothing else did, which put "the model is busy" and "the model is blocked on you" in one colour — the two states most worth telling apart, since exactly one of them is the one you can end.

  The session list learned the state: the daemon reports which conversations are holding an unanswered question, counted rather than flagged, because one conversation collects the questions of every background task under it and a flag cleared by the first answer would unmark a session still blocked on the other two. Waiting is drawn in preference to running, since a permission request is raised from inside a turn and both are almost always true at once.

* **The Windows update did not apply.** Pressing update started `msiexec /i` at full UI, and full UI asks the package for an `MsiRMFilesInUse` dialog so it can offer to close whatever is holding the files. This package has none: `wixl` cannot author dialogs at all, verified by building `build/localcode.wxs` with it and finding no `Dialog`, `Control` or `ControlEvent` table in the result. The documented fallback for a missing dialog is that nothing is shown and the install continues with a reboot scheduled instead. So localcode went on holding `localcode.exe`, nothing was replaced, the panel reported success, and the new version arrived only if the machine happened to be restarted later.

  The installer starts at basic UI now (`/qb`), which has a built-in files-in-use dialog that needs no authoring. The Restart Manager closes localcode, which for a console program is a `CTRL_C_EVENT` that Go delivers as `SIGINT` and the TUI shuts down on with the terminal restored, and the install completes. Not `/qn`: replacing the program somebody is using is not something to do behind a progress bar they cannot see or cancel.

  The flags are now a list in a file with no build tag, with a test that runs on every platform, because they are the whole of what makes an update apply and this is not a machine that can run them.

* **What a Windows update cannot do, said rather than left implied.** It does not restart localcode, and no mechanism available can. The Restart Manager restarts a console application in a *new* console, which is not the terminal the person is sitting in front of; a custom action in the package and a detached helper process reach the same place for the same reason. The reply says the installer will close localcode and to start it again, which is now true rather than a guess.

* **The archive's count went stale.** Reported: archiving works, the conversation moves, and the number beside "Archive" does not change. Retrieving had it too, and reproducing it turned up a third case.

  The count was read from a list the page only fetched while the section was expanded, so the number on a collapsed header was a claim about data that had deliberately not been loaded. Archiving with the section closed left it showing whatever it last happened to see, which on a fresh page is nothing at all. The same conditional sat in the handler for a move made by another client, so an archive or a retrieve from a second window was exactly as stale. And an empty archive read "Archive (0)", which is a count of nothing and reads as a fault.

  The list is now fetched whenever it changes, whoever changed it, and once at load so the count is right from the first paint rather than only after the first expand. That is one extra request on a page that already makes several there, and it is the trade that makes the number worth showing at all. An empty archive reads "Archive".

## v0.75.1

* **The prompt now says which directory the conversation is working in.** Nothing did, and that was a defect with a clear shape: a model had to learn the directory from tool output, from a `pwd`, a glob result or a path in an earlier answer. That knowledge then lived in the conversation history, and moving the workspace does not rewrite history. The model went on prefixing every shell command with `cd <the old path> &&` and went on writing to absolute paths under it, so files appeared in the project the person had just left, while every question about the workspace was answered correctly with the new one. The two were never out of step: only the model was working from a remembered directory.

  Bash is why nothing caught it. The workspace boundary is a check on paths, and a shell command is not a path, so `cd /old && touch x` is outside what that guard can see and always was. A `write_file` to the same place would have been asked about.

  The directory is now its own prompt asset, re-derived every turn from the session's own record, so it cannot go stale the way a remembered path does. It says what it means for relative paths, and it says the part that matters after a move: that absolute paths and `cd` prefixes from earlier in the conversation point at wherever the work was then, and that the current directory is read from this line rather than carried forward.

  Marked session-dynamic for the prompt cache rather than stable, since a stable marker would put a moved workspace behind a prefix that says it never moved.

## v0.75.0

* **The activity light blinks while a background task is running.** It blinked for a turn only, and a background task deliberately outlives the turn that launched it: it holds no turn slot, so the daemon's busy flag goes false the moment the launching turn ends. The light then read "connected to the model, idle" about a conversation with several agents still working in it. Reproduced before the fix.

  It blinks for either now, and says which: a turn is "model is running your prompt", a task on its own is "a background task is still running". A turn wins the wording, since it is the one holding the prompt box. `spawned` counts as well as `running`, because a task waiting on its provider's concurrency lane has not started yet and is still work in flight from the reader's side.

* **Sessions can be archived.** A conversation that has gone quiet leaves the list without losing anything, and comes back the moment you want it. The `archive` button on a card, or drag the card onto the Archive header at the bottom of the panel; `/archive` and `/retrieve` in the TUI; `POST /api/sessions/{id}/archive` and `/retrieve`, with `GET /api/sessions?archived=1` for the other list.

  A shelf, not a bin. The title, workspace, permissions, effort, place in a hand arranged list and the whole event log are kept, and an archived conversation is still readable, which is the point of keeping it. Its log is still written to as well: a background task that outlives the archive still records that it finished, and a schedule still records that it was missed. The store refuses to *start* work in an archived conversation, never to record what happened in it.

  One store-level invariant does most of the enforcement rather than a check at each caller. `CreateSessionIn` refuses an archived parent under the store's own mutex, which is the mutex the archive is written with, so a `Task` spawn, a synchronous delegation and a scheduled run are closed at once with no check-then-act anywhere. The endpoints keep their own checks for the message they produce.

  **403 and never 409** for every archived refusal. Both clients read a 409 as "a turn is running" from the status code alone, and both answer it by queueing the prompt and waiting for a `turn.done` an archived conversation will never produce. That is a defect this changelog already records once, and archiving would have reproduced it exactly.

  Archiving is claimed, not checked: the session's turn slot is taken in one step, and the slot refuses injection so a message arriving mid-archive is answered rather than queued for a turn that will never exist. A turn, a background task or a scheduled run still going means the archive is refused with what is running named, not that the work is killed: deleting kills it because the records are about to go away, and archiving has no such excuse.

  Retrieve restores the rank, not the number: exact if the list was not rearranged while it was away, and as close as the remaining information allows if it was. A prompt booked into a conversation that is archived before it comes round is reported **missed**, which is the honest word for a moment that passed with the work not done. Archiving releases the history this process was holding and retrieving replays it from the log, but uncollected background task answers are deliberately kept, since they exist nowhere else and archiving is reversible.

  Three things the tests caught before they shipped. The notice about being archived elsewhere was appended before the switch that clears the transcript, so the conversation changed under the reader with nothing said about why. The Web UI test harness strips the query before matching a route, so a `?archived=1` fixture quietly answered with the active list. And the archive section reached for two CSS custom properties that do not exist, which a `var()` drops silently.

* **A `git commit` could be refused for containing the word python.** The Windows Store-stub detector splits a command at the operators that start a new command, and it split the raw text, quotes and all. So `git commit -m "fix; python3 helper"` produced a second segment beginning `python3`, and on a machine where the Store app-execution alias is enabled that resolved: the commit was refused, never ran, and was answered with instructions for installing an interpreter it was never going to use. Measured, not imagined.

  The splitter is quote-aware now, by the shell's own rules, and an unbalanced quote makes the rest of the line one segment rather than inventing a split: a missed split can only fail to notice a python, and a wrong split refuses somebody's commit. `&` joins the operator list, and the interpreter name is lowercased before its extension is trimmed rather than after, so `PYTHON3.EXE` matches.

* **A Windows command that failed because its interpreter is not on PATH now says so.** Reported from a real session: a 30B local model ran `python3 - <<'PY'` in Git Bash, got a bare shell error, and went hunting until it found `C:\Users\...\AppData\Local\miniforge3\python.exe` by hand. The plain reading of "python3: not found" is that Python is absent, and on Windows that is routinely false: conda, miniforge and miniconda ship no `python3.exe` at all, python.org's classic installers ship none either, and none of them put themselves on PATH by default.

  The gate is `exec.LookPath` failing, not the shell's error text, because that text is translated: `cmd.exe` says "is not recognized as an internal or external command" in the machine's own language, and the report this was built from came from a machine whose model was writing Korean. It is the exact complement of the Store-stub check, which fires when `LookPath` succeeds, so the two can never both answer.

  It runs after the failure and never as a second pre-flight, since a check that guessed wrong would stop a command that was going to work. It names no interpreter as the project's: when PATH does resolve a `python`, that path is reported as a machine fact with the words "whether it is the one this project needs is a separate question", because naming a conda base that cannot import the project turns one failed call into a wrong hypothesis to debug. The places to look are handed back as a command for the model to run through the ordinary permission gate, the way the Store-stub message already hands back the `winget` line, rather than localcode walking install roots itself. Windows only.

  What it deliberately is not: a discovery engine. No registry enumeration, no reparse-point parsing, no `py -0p`, no candidate ranking, no cache. Every one of those answers "is there any Python on this machine", and the question that matters is "which Python can import this project", which only the project can answer.

* **Removed stale advice from the Store-stub message.** It suggested `py -3` as a fallback. The launcher resolves PEP 514 `PythonCore` registrations, which a conda, miniforge or uv-managed interpreter is not, so on exactly the machines where the message is most needed it pointed at nothing.

* **Nothing was checking that a new command could be completed.** Right arrow walks `/`-completions in both clients, and it draws on four lists: skills, custom commands, the commands the daemon answers, and the few each client answers itself. The third of those is hand-written, and the three tests beside it all run from the list outwards: everything in it is answered by a route, has a description, and appears in the docs. All three are silent about the failure that actually happens, which is a command added to the router and forgotten in the list. Nothing breaks, nothing fails, and the command is simply uncompletable in both clients until somebody notices. `/orchestrate` was one keystroke from being that.

  The list cannot be derived from the router, which holds closures and no names, so the new guard reads the source: every string literal shaped like a command, in every non-test file of the agent package, must be in the list. The technique is the one the process-spawn walk already uses, and a comment cannot be a literal, so prose about a command does not count as one. It finds 22 today, all of them listed, and needs no allowlist.

  With tests in both clients for the other half of it: that the list is actually fetched and completed from, rather than each client hard-coding the names it knows.

## v0.74.0

* **Orchestration: a plan of delegated stages, run by localcode rather than decided step by step by the model.** Off by default behind its own switch, `/orchestrate on`.

  `Task` already lets a model delegate. What it cannot do is commit to a shape in advance. Every fan out is the model deciding, one step at a time, whether to delegate again, and both failure modes are ordinary rather than dishonest: a model that says it will check each finding with three independent reviewers checks the first two and reports, and a model told to repeat until nothing new turns up stops at the third round. A stated procedure is a request. This repository already answers that elsewhere with a tool allowlist instead of a sentence and a Go loop instead of an instruction, and `runDebate` is the same argument already made once for one fixed protocol.

  So the program is data. The model authors it by filling in the `Orchestrate` tool's input schema, which means the whole plan is checked before a token is spent: every agent name against the roster the turn was admitted with, every `$stage.field` reference against a stage that really precedes it, every count against a ceiling. A plan that would not work is refused with the reason and nothing runs, which is the thing a script could never do.

  Three stage kinds, and no more: `step`, `fanout` (over a list you write or over an earlier stage's results, times `copies`), and `barrier`. A stage that declares `returns` is given an `Answer` tool in exactly that shape, recovered from the child's own event log the way the debate verdict already is. `keep` names one returned field and drops every result where it is false or empty, which is the whole adversarial filter with no expression language anywhere: skeptics declaring `{"survives":"bool"}` and keeping `survives`. `unanswered` is a first-class outcome (`skip`, `keep`, `fail`), because a skeptic that did not answer must neither kill a finding nor save one.

  A stage names a **role** (`readonly`, `builder`, `runner`) and cannot enumerate tools, so a plan can never be the way `bash` reaches a reviewer; the role is intersected with the agent's own restriction, so a plan can never widen what an agent may do.

  Every stage runs as a synchronous child, which is what makes Esc stop the whole run including the stage in flight. The background path was the alternative and is exactly wrong here: it roots children in the daemon's context so they outlive the turn, which would leave a fan out running, spending, and writing into the workspace after the person who started it had stopped watching.

  Ceilings, all refusals rather than truncations: 8 stages, 16 items per fanout, 8 copies, 32 agent turns per run, 5 declared fields per stage, 4 agents at once. Timeouts of 10 minutes per stage and 30 per run, which is the first wall-clock bound on a single turn anywhere in localcode. The permission prompt shows those ceilings rather than an estimate, because a fanout over an earlier stage's findings has a width nobody knows yet. The report is composed by localcode from what happened rather than summarised by a model, and it names what did not run.

  Two things found by printing what a run actually produces rather than by reasoning about it. A fanout over an earlier stage's findings now merges repeats, because a review spread over four dimensions returns the same finding from every dimension that noticed it: measured on a two-dimension plan, two distinct findings became four items and eight skeptic launches, half the run spent twice. And the permission prompt's estimate is clamped to the run ceiling, because a plan with one reference fanout was asking the person to approve "up to 35 agent turns" in a runner that stops at 32.

  **The switch is in three places and the model is told what it is for.** `/orchestrate on|off`, an Orchestration section in the settings window under Smart Agent, and `"orchestrate": true` in config.json, all one switch, reported together in `GET /api/settings` so a panel can show one on and the other off. And an orchestrating turn's system prompt gains a policy saying when a plan is worth its cost, because a switch that adds a tool and says nothing else has an invisible effect: a run that never happens looks exactly like a switch nobody turned on. The policy is a threshold rather than an enthusiasm, since `Orchestrate` is strictly the more expensive tool for one question, and it is written per model family for the reason the orchestration prompt already is: gpt gets a stopping rule because it will plan work it should simply have done, gemini gets a concrete threshold because it will otherwise read everything itself, and a local open-weight model gets a shorter one pointed at a single fanout, because authoring a plan is the part those get wrong.

  Nesting is refused: a plan that can run plans turns a ceiling into an exponent.

  Not in this version, and said rather than left to be discovered: pipelining an item through later stages without waiting for the rest of its own stage, `repeat_until` loops, resuming a run, and plans saved on disk.

* **Concurrency is bounded per endpoint, not only per daemon.** `max_concurrent_tasks` bounded background tasks across every conversation on the machine, which is the wrong shape in both directions at once: one local model on one GPU serves one request at a time whatever that number says, so tasks aimed at it are a queue however they were admitted, while a hosted provider on the same daemon is held to the same small number because the local endpoint needed it small.

  A provider entry may now carry its own `max_concurrent_tasks`. It is taken **before** the daemon-wide slot, and that ordering is the point: a task waiting on a busy local server must not be sitting on a global slot that a hosted task could have used, or one saturated endpoint bounds every other provider on the machine. There is a test that fails if the two are ever swapped.

  0 or absent means no per-provider limit, which is what every provider was before the key existed, so nothing changes for a configuration that does not use it. The value is bounded at 64 and checked at load, so a typo names the provider at startup instead of appearing as a lane the width of an int. The daemon-wide default stays 1: raising it would let five sub-agents run where one ran before, which is a bill nobody agreed to by taking an update.

  Deliberately not a scheduler. An earlier design grouped consecutive grants by profile to keep a local server's prefix cache warm, on the reasoning that a profile determines the cached prefix. It does not: a profile fixes the model and the sampling parameters, while the system prompt is assembled per *agent*, so two tasks on one profile routinely carry different prefixes. Grouping on the wrong key buys nothing and costs a queue, a starvation bound and three tests whose correctness is not obvious.

* **`config.example.json` said `max_concurrent_tasks` was "5 when unset".** The code defaults it to 1 and `docs/USAGE.md` said 1. The comment was the wrong one of the three.

* **One `verify_command` at a time per directory.** The `check` tool is the one way a read-only agent can find out whether the code actually runs, and the argument for giving it to a reviewer is entirely about *what* runs: one line, written by the person, fixed before any model saw it. Nothing in that argument says how many of it run at once, and the answer was "as many as there are agents".

  A debate panel is concurrent by construction, `check` is in the reviewers' read-only tool list, and every child session inherits the parent's workspace. Three reviewers each deciding to check the work is three `go test ./...` runs in one tree at the same time, sharing a build cache, test binaries and output files, each on its own five-minute clock, on a machine already busy running the model. Measured before the fix: four concurrent calls all entered before any of them left.

  Keyed by directory, so two sessions working in two projects still run together. The clock starts after the wait rather than before it, so a check that queued behind a long test run is not cut short for somebody else's; a check that waited says so, because otherwise the only trace is a number that reads as a slow command; and Esc during the wait ends the call, which is exactly when somebody presses it. What this cannot promise is stated in the code: it is a lock between localcode's own callers, not a lock on the tree.

* **A delegated task is work, not a command.** `SendMessage` is the one door into a turn, and everything past it assumed what came through was typed by a person. A sub-agent's task arrives at the same door and was walked through the whole command table first, before any model call. A task whose first line read `/permission-skip-all on` was executed as a toggle in the child session: the child did no work, its permission switch was flipped, and the parent was handed the command's own confirmation text back as though it were the answer. Reproduced, then fixed, then reproduced again with the fix reverted.

  The route in is the one the trust boundary in the system prompt exists to name. A `Task` prompt is written by a model, and the model writes it after reading files, command output, and whatever an MCP server returned. A line of data reaching the model turned into a privileged action with nobody asked.

  The guard is scoped to the delegated text itself, not to child sessions: a person can open a sub-agent's conversation in the Web UI and type in it, and their commands still work. A delegated task is also no longer re-routed by `auto_delegate`, since something has already chosen which agent the work goes to and a glob written for what a person types should not overrule it.

* **`grep` names a file it could not open, instead of skipping it in silence.** The third of the same defect, and unconditional like the other two: a file nothing looked inside is not a file with no matches. Rare in a source tree (measured: none in this repository, none under `~/.localcode`, one under `/usr/local`), and a dangling symlink or a permission denied is exactly the case where a search quietly returns less than it claims.

* **Notices name paths rather than counting them.** "could not open 1 file(s)" on every search of a project with one dangling symlink is a line that repeats forever and can never be acted on; "could not open link.txt" is something to go and delete. At most three names before the rest becomes "and N more", sorted and deduplicated, since past that the list stops being a name and becomes a wall. The same treatment for the file-too-long and directory-skipped notices, which could previously paste an unbounded list.

## v0.73.0

* **Smart Agent now changes the tools, not only who is holding them.** Published comparisons of one model across several coding harnesses spread by several points on the same benchmark with the model held fixed, and the reported causes are not clever ones: whether a search admits it stopped early, whether a failed edit says why, whether a read can ask for part of a file. Four of the six specialists have only the read-only set, `read_file`, `glob`, `grep` and `Skill`, and the roster's cheapest model is the one holding it, so this is where the switch was worth least and is now worth most.

  Off, the rest of the tools answer exactly as they did before, asserted string for string by a test, because that is the whole contract of an opt in. The two `grep` fixes below are the deliberate exception.

* **Two `grep` answers that were wrong rather than short, fixed with no switch involved.** Both are unconditional, and the line is worth stating: most of what follows makes an answer better, and a way of working is something to opt into, but neither of these is a better answer than the old one. They are a true answer instead of a false one.

  The search stopped at 200 matches and returned 200 lines with no marker of any kind. That is not a truncated answer, it is a claim that the tree holds 200 matches, and it was measurable: a directory with a five hundred hit generated file, a `.git` directory and three source files returned 199 hits from the generated file, one from a `.git` pack object, and none of the source files, in a result shaped exactly like a complete one.

  A file whose first line was longer than 64KB came back as "no matches" while containing the pattern twice. `bufio.Scanner` stops there and reports it through `Err()`, which nothing was reading, so the rest of the file was never searched. Lines up to a megabyte are read now, and a file that still cannot be finished is named in the result rather than reported as clean.

  A search that withheld nothing still says nothing, so an ordinary result is still bare `file:line:text`. One silence is left alone on purpose: a file that cannot be opened at all is still skipped quietly unless Smart Agent is on. Same shape, much rarer, and not something to widen in passing.

* **`read_file` pages.** `offset` and `limit`, 800 lines at a time by default, and a footer saying which lines you got out of how many and where to continue. Without it a model handed 800 lines cannot tell a file that is 800 lines long from one that is eight thousand, and answers about the part as though it were the whole. A binary file is described rather than rendered as numbered lines of mojibake, which stays in the history for the rest of the session once it is there.

* **A failed `edit` says why it failed.** "old_string not found in file" is true and helps nobody, and it is the failure the whole edit-format literature is about. A model given only that either retries the same wrong string or falls back to `write_file`, which discards the rest of the file. Now it gets the cause: whitespace only difference with the exact bytes at that line, CRLF line endings against a plain newline string, the line numbers where the first line does appear, or that nothing resembling it is in the file. A non unique match gives every match's line number instead of a count.

  A near miss is reported and never applied. Matching loosely and editing anyway would raise the apply rate and would be wrong in exactly the languages where whitespace is syntax.

* **A successful `edit` hands back the lines it changed**, numbered, as they now stand on disk. It is the cheapest verification there is, and it is what the orchestration prompt already asks for in words: re read the file you edited. `write_file` says whether it created the file or replaced one and how many lines the replaced one had, because a model that reached for `write_file` when it meant `edit` has just discarded a file, and "wrote 412 bytes" looks exactly like success.

* **Under Smart Agent, `grep` also stops wasting the budget.** No single file may take more than 30 of the 200 results, version control internals and package caches are not walked, binary files are skipped, and each of those is named in the result. A match inside a minified line is clipped at 400 bytes on a rune boundary, since a clip through the middle of a Hangul syllable is what the model then copies back out.

* **`glob` matches directory names after the stars.** `**/cmd/*.go` compared `cmd/*.go` against `main.go` and matched nothing, which reads exactly like a project that has no such files. `**` now absorbs any leading run of directories, as it does everywhere else, so the pattern means what it says instead of nothing. The same directory skip list as `grep`, announced the same way, with a cap of 500 paths.

* **One switch, two keys, one place that sets them.** `internal/tools` does not import `internal/config`, so the interface is pinned by its own context value, set only in `(*Loop).pinSmart` beside the config side pin. The schema a turn is shown and the tool it then calls resolve from the same snapshot, so a turn cannot be advertised paging and then executed without it, and a delegation keeps the interface it was admitted with after the switch has moved.

## v0.72.0

* **A prompt is marked at its edges now, rather than by its font weight.** Your prompt and the model's reply sat in the same column at the same size, and 600 against 400 was the whole of the difference. That is not a signal the eye catches while scrolling back, which is the job the weight was chosen for.

  The prose is left exactly as it was and the block is marked around it, because tinting the longest text on screen reads worse than leaving it alone. Two marks, answering two questions: a rule down the left says how far the prompt extends, which is what a ten-line paste needs, and a boundary row above says where the turn began, which is what someone scrolling back is looking for. The TUI draws the same two things as a `You ────────` rule and a `▌` gutter, and its gutter runs down every line the prompt wraps to instead of a bold `You: ` on the first line only.

  The colour was forced rather than chosen: this stylesheet reserves one accent for "you can click this" and another for "this is the current one", and a prompt is neither. The rule uses the border token that already means "has to be seen rather than merely inferred".

  The inline `You: ` prefix is gone in both clients. It indented the first line of a multi-line prompt and no other line of it, and the boundary row names the speaker for the same vertical space.

* **Alt+Up and Alt+Down walk your own turns, in the Web UI.** Finding a prompt by eye is what the marks are for; in a session with fifty turns, moving by key is what gets used. The view goes to the turn boundary and the turn it landed on is marked briefly. Plain Up and Down still recall a previous prompt into the box, which is a different thing, so the recall handler ignores the arrows while Alt is held. The TUI has the marks but not the keys.

* **The Web UI stopped eating the underscores in identifiers.** `read_file_contents` in a model's reply rendered as `readfilecontents` with the middle in italics, and the damage was not limited to one word: the closing `_` was found wherever the next one happened to be, so `call read_file then write_file now` came back as a single italic run across the middle of the sentence, two underscores short.

  CommonMark already has the rule and this now follows it. A `_` opens emphasis only when it is not inside a word, which is exactly the line between prose and `snake_case`. Asterisks keep their intraword behaviour, which is also legal and which nothing writes by accident. The word boundary is tested with Unicode classes rather than `\w`, which is ASCII only: with `\w` a Hangul syllable counts as a non-word character, so `식별자_이름_형식` would have been italicised by the very rule added to prevent it. The TUI never had this, because it streams model text unrendered.

* **One config file instead of two, and the one the install instructions point at is now the one that orchestrates.** README.md and docs/INSTALL.md both say to copy `config.example.json`. Its profiles were named `cheap`, `balanced` and `strong`, so the category routing had to guess a weight class from model ids; and its `agents` block declared `explore` and `plan`, which replaced two of the six built-in specialists with weaker definitions of the same names. The file that actually worked was `config.sample.json`, and nothing in the install path mentioned it.

  They are merged. `config.example.json` keeps every key and its note, and takes the sample's shape: profiles named `smart-quick`, `smart-balanced` and `smart-deep` so the routing is pinned rather than guessed, the switch on, and the six specialists written out. The agents block is generated from the roster the program builds rather than transcribed, and the test that held the sample to that roster moved with it, so "delete this section and nothing changes" stays a fact. `config.sample.json` is deleted. Copying the example changes which agent names exist: `general-purpose`, `build` and `review` are no longer declared, and the six specialist names are.

* **`config.example.json` could not be loaded by the program it documents.** An environment reference is expanded over the file's bytes before the file is parsed, so the expander cannot know that a `//key` is a note rather than a setting. The `{env:NAME}` written as an illustration inside `//base_url`, and the `{env:TOKEN}` inside `//mcp_servers`, were therefore live required references: copying the file as the README instructs and starting localcode failed with `NAME is not set in the environment` unless a variable of that name happened to be exported.

  Nothing caught it because nothing loaded that file. The config tests parse it with `encoding/json` directly, and the roster test read the sample, where the same illustrations sat in comments that are stripped before expansion. The notes now name the two forms without writing a live one, and the roster test loads the example through the real loader, which is what would have caught it.

* **The help lists the commands that exist.** The Web UI's was missing eight of them, shipped between v0.57.0 and v0.71.0 with every release passing over them: `/permission-skip-tools`, `/read-outside`, `/write-outside`, `/effort`, `/debate`, `/schedule`, `/show-scheduled-task` and `/context`. The TUI's was missing `/debate`. None of the commands are new; what changed is that `/help` finds them. A test per client now requires every command the daemon reports to be named in that client's help, so the two cannot drift apart silently again.

* **The release gate runs the tests, in parallel, and a release cannot be cut without it.** `make check` runs ten checks in three lanes — the race suite alone, the short Go commands, and the non-Go ones — in about eleven seconds warm, and leaves a stamp naming the tree it passed on. `make dist` refuses to build unless that stamp matches the tree being released, which is what makes this repository's guard tests part of a release rather than something to remember. The stamp is content addressed: hashing the commit plus its diff would have changed identity at the moment the release commit was made, killing the stamp exactly when it is needed.

  New checks came with it: a dead-code sweep against an allowlist that fails on stale entries as well as new ones, a cross-check that every asset the updater can pick is actually built, gofmt, and a whitespace check that reads `HEAD` rather than the index, since `git diff --check` inspects nothing once changes are staged, which is the state a release is cut from.

* **Tests for the ways a release actually breaks.** The updater's asset picking is walked over every subset of a release's assets on every platform and install shape, which is what catches an asset dropped from the upload rather than merely misnamed. Every profile the example ships is run against every effort level and with a temperature set, which is the pairing that produced two 400s in v0.71.0. Every state key the Web UI reads is checked against the ones it declares, and every config key the program accepts against the example file.

## v0.71.0

* **Effort reaches Bedrock.** v0.70.0 shipped it to two adapters and said plainly that the third was not wired; this is the third. Converse has no first-class field for reasoning — grep the whole SDK for "thinking" or "budget" and there is nothing — so it goes through `additionalModelRequestFields` as the model's own native parameter, in the same shape and chosen the same way from the model id, by the same function. One definition of what extended thinking looks like, not two tables that can drift apart on a budget.

  **Merged with the million-token beta, not written over it.** That field is a single document and the SDK offers no way to read one back, so a second assignment can only overwrite the first: asking for reasoning on a million-token model would have silently dropped the beta header that makes it a million-token model. Both are built into one map now, and a test pins it.

* **The reasoning comes back and goes back.** Bedrock returns it as content blocks rather than as a field, in two delta kinds — the text, then the signature that attests to it — with no start event, so a block opens on its first delta and closes on the stop event that carries its index. It then goes back on exactly one message: the last assistant one, the only message a continuation can be continuing. The SDK states the rule on the type itself — pass the text and its signature back "unmodified" — and an unsigned block is never sent at all, since that claims an attestation which does not exist.

* **Two failures fixed that v0.70.0 shipped, both of which were a 400 rather than a worse answer.** Neither was hypothetical: `config.example.json` puts `max_tokens: 8192` on the profiles these levels apply to.

  * **A budget larger than the output cap.** The budget is spent out of `max_tokens`, so `high` — 16384 — on an 8192 profile was a refused request rather than more thinking. It is fitted to the cap now, keeping 1024 tokens back for the answer, and a cap too small for any useful reasoning asks for none rather than for a reasoning model with no room to reason.
  * **Temperature alongside thinking.** The API fixes the temperature while a model reasons and refuses a request that also sets one, so a profile with a `temperature` could not ask for reasoning. It is dropped from a reasoning request, on both adapters, by one shared function.

* **A defect the tests found rather than the reviewer.** A smithy document serializes a Go struct by its **field names**, not its json tags, so handing it the thinking struct directly put `{"Type":"enabled","BudgetTokens":16384}` on the wire — a shape no model has ever accepted. It goes through `encoding/json` first now, which keeps the tags as the single definition of the wire keys rather than this adapter holding a second copy of them.

* **The one thing that cannot be verified from here says so out loud.** Which spelling a Bedrock account accepts for the reasoning parameter is not in the SDK, the repository, or anything a test can reach — the SDK models that document as opaque passthrough. So a rejection explains itself: a validation error naming the field now carries a sentence saying which setting caused it and how to turn it off, rather than arriving as an unexplained `ValidationException` about a field nobody set on purpose.

## v0.70.0

* **How hard the model thinks is a setting now.** One word — `off`, `low`, `medium`, `high` — on a profile, or `/effort` for one conversation, which wins. The question belongs to the work rather than to the model: the same model answering "which file is this in" and "why does this deadlock" wants different amounts of reasoning, and without a per-conversation answer the only way to have both would be two profiles pointing at one model.

  **Unset is the default and unset sends nothing**, so a request from anybody who has not asked for a level is byte for byte what it was before this existed. `off` is not sent as a level either: the wires' vocabulary is low/medium/high, servers disagree about whether there is a word for "none", and asking for one nobody agrees on is a worse answer than saying nothing.

* **One word, several wires, and the difference is reported rather than smoothed over.**

  | Provider | Sent as | The levels |
  |---|---|---|
  | OpenAI-compatible | `reasoning_effort` | Three levels. A server without reasoning ignores the field, which is what makes this safe on a local muse or gemma. |
  | Anthropic, newest Claude families | extended thinking, `adaptive` | The model sizes its own reasoning: on or off, not a dial. |
  | Anthropic, older Claude models | extended thinking, with a budget | Three levels, three budgets. |
  | Bedrock | nothing yet | Not wired. |

  A setting that claims three positions on a wire with two lies twice — once when it is set, and again when somebody tries to tell "high" from "medium" by watching the bill. So `/effort` says what the level reaches on **this** model, every time it is asked, including "Bedrock is not wired to this yet" rather than letting the setting look as though it took.

  Which of the two thinking shapes an Anthropic model gets is chosen from its id, because the newest families reject a budget outright and the older ones require one: the wrong shape is a 400, not a worse answer.

* **Thinking blocks go back exactly where the API needs them**, which is the part that would otherwise break tool use on the models this was asked for. A turn still in flight must return the reasoning it produced before it asked for a tool, signature and all, or the continuation is refused; every earlier turn must not, since that reasoning is spent and re-sending pages of it costs tokens for nothing. So one message carries them — the last assistant message, the only one a continuation can be continuing — and a block with no signature (a rehydrated history, a test) is never sent at all rather than claiming an attestation that does not exist.

* **Reasoning is shown while it happens and never kept.** A muted block of its own in the Web UI, separate from the answer because it is the working and not the conclusion; the word `thinking` in the TUI's busy indicator instead of `working`. None of it reaches the session log — the API does not want it back, and a transcript that kept it would double the scrolling for something nobody reads twice. A reload does not bring it back, which is the honest consequence and is said out loud.

## v0.69.0

Four things v0.68.0 shipped a debate without, listed in its own "remaining work" entry the day it went out.

* **A reviewer can run your check.** Read-only meant a reviewer could not find out whether the code runs, which is the strongest thing anybody can say about a change, and it left the review the weaker half of a review. `verify_command` in config.json is one line — your tests, your build, your linter — and it backs a `check` tool that runs exactly that, in the session's workspace, **with no arguments at all**:

  ```json
  "verify_command": "go test ./... && go vet ./..."
  ```

  The model decides whether to run the check, never what the check is. That is what makes it safe to give an agent that must not write, where `bash` never could be: a shell command is not a path and cannot be judged by looking at it. A project that sets nothing does not register the tool, rather than advertising one whose every call is an error. A failing check is reported as an answer, not as a tool error — the one outcome the caller most needs to read was being painted as though the reviewer itself were broken.

* **The reviewer is shown what changed, not what localcode watched.** The brief used to list the files it had seen `write_file` and `edit` called on, which is a list of tool calls wearing the costume of a diff: a file the author moved, generated or rewrote through the shell is missing from it, and a file written back unchanged is in it. Where there is a git repository the brief now carries `git diff HEAD` — the work as it now stands, which is the more useful answer in round four anyway — plus the names of files not yet added to git, capped so a lockfile cannot spend the reviewer's whole context. Outside a repository it falls back to the old list and **says that is what it is**.

* **A panel, up to three.** `/debate girl,tom 5 <task>`. They run at the same time, in separate sessions, and never see each other's findings: three models agreeing is worth something only if they arrived there separately, and a panel that reads the first opinion is one opinion with witnesses. Each is told the others exist and that it is reviewing the whole thing, so nobody covers half of it assuming somebody else has the rest. **All of them have to approve** — one holdout keeps the debate going, because taking the approval would be picking the answer that ends the work.

* **Two more ways in, so all three doors exist.**

  * **Say it.** "1부터 10까지 더하는 프로그램을 만들고 @girl이 검토하게 해라, 10번" now books a debate instead of being read as one long instruction. The model separates who reviews, how many rounds and the work; localcode runs the loop; the confirmation names the reviewers, the rounds, the model turns it will cost, and the task **as localcode read it** — which is where a protocol sentence that leaked into the task becomes visible, before the turns are spent.
  * **The ⚖️ button**, under the prompt box, asks for the same three things as three fields and shows the command line it is about to send as you fill it in. It sends that line through the prompt box rather than an endpoint of its own: one code path, and every guard the box already has.

  A booked debate cannot start inside the turn that booked it — that turn belongs to the session the debate has to drive — so it starts the moment that turn ends, and the tool says so rather than letting the model do the work it has just asked to have reviewed. Nothing inside a debate can open another: the tool is hidden from those turns as well as refused.

* **Fixes found by running it rather than by testing it.** The closing note said "girl and tom has not approved". A near miss in the other direction is worth recording too: the form appeared to be offering an agent as its own reviewer, and it was not — the header dropdown shows its first option when nothing has selected one, so the page was right and the reading was wrong. Filtering by the dropdown would have hidden a perfectly good reviewer.

* **Two repo guards earned their keep.** The new `git` call was starting a child process without `childproc.Hide`, which on the desktop build is a console window blinking over the app twice a round; and `verify_command` was not merged, so a project's own check command would have been silently dropped whenever a global config also existed. A third find was a data race that predates this work: a test hook read by production code on a background task's goroutine while another test set it. It is an atomic now, like the backoff beside it.

## v0.68.0

* **Two agents on one piece of work.** `/debate <reviewer> [rounds] <what to do>`: this conversation's agent writes it, another agent on another model reads it and says what is wrong, the first one answers, and that repeats until the reviewer approves or the rounds run out.

  **The protocol is not in the prompt.** Who reviews, how many times, when to stop — all of it is the command's, and none of it reaches either model. That is not brevity. A prompt that still says "review it ten times" hands the author a loop of its own to run inside the loop already running it, and a model told to repeat ten times inside one turn stops at three and reports that it is done, which is indistinguishable from having finished. localcode counts the rounds; the models do the work.

  A round is two model turns plus their tools, so ten rounds is twenty turns. The default is **3** and the ceiling is **10** — the ten is something you ask for by name.

* **The author keeps its conversation; the reviewer keeps its session.** The author runs here, with its history and its cached prefix intact, because switching this session's model mid-conversation would invalidate its tools, its system prompt and its cache at once. The reviewer runs in one sub-session that it keeps for **every round**, which is the difference between a debate and a series of unrelated reviews: in round four it still knows what it asked for in round one, and the round-two brief is short because its own findings are already in its history rather than re-sent.

* **The reviewer can read but not write.** `read_file`, `glob`, `grep` and the verdict, intersected with whatever that agent's own config already allows — and never `bash`, because a shell command is not a path and a reviewer with a shell is a second author editing the same files from the other side. The cost is stated rather than hidden: a reviewer cannot run the tests, so it judges by reading and running them stays the author's job.

* **The approval is a boolean, not a sentence.** "Did it approve" is asked every round, and reading it out of prose fails exactly where it matters — two languages, three paragraphs, and the word "approved" sitting inside the sentence explaining what would have to change first. The reviewer sets a field on a tool call instead; a model that will not call tools can end its reply with a line that is exactly `APPROVED`. Everything else is *not approved*. Ending a debate a round early on a misread is the failure that ships: the work stops being looked at while the transcript says somebody signed it off.

  The verdict tool is hidden from every turn that is not a review, so no model is ever in a position to mark its own homework.

* **It always says why it ended**: the reviewer approved, the round budget ran out, you pressed Stop, or two rounds ran in which the author called no tool at all — a standoff, where the rounds left would only restate the disagreement, and settling it is yours. Two models agreeing is not evidence that the code is right, and the closing line does not pretend it is.

* **A review is drawn as the agent that wrote it**, with its name, its model, the round and the verdict — not as the model of this session and not as something the person typed. The same care goes into the request: the review reaches the author inside a user-role message, which is the most instruction-authoritative position a request has, and the span on it records that the framing is localcode's and the review is another model's output.

* **A rounds count is a token that is only digits.** `/debate girl 10페이지 문서를 써라` is three rounds writing a ten-page document, not ten rounds writing "페이지 문서를 써라".

## v0.67.0

* **Say when, and it books instead of doing it now.** `내일 아침에 테스트 돌려줘` typed as an ordinary message used to go straight to the model, which ran the tests immediately — the one reading of that sentence which is certainly wrong. The model has a `Schedule` tool now, and the division of labour is the whole design:

  * The **model** decides this is a request for later and separates the time from the work. That is language, and even a small local model does it.
  * **localcode reads the time**, with the same parser the command and the button use. Not the model: one asked for a timestamp gets the year wrong occasionally, and a scheduled task is exactly where an occasional wrong answer stays invisible until the day it matters. The tool takes the user's own words and refuses to accept a date from the model at all.
  * **The person confirms.** Booking asks first, like any other side effect — it is a turn that will run later, unattended, with tools of its own — and the question names the moment localcode read rather than the words the model passed: `schedule for 09:00 tomorrow (in 10.0 hours): 테스트 돌려줘`.

  A scheduled turn cannot book another. Nobody is watching it, so a task that books its own successor is a loop with no one in the room, and the ceiling on outstanding tasks is per conversation — which a chain would walk straight past by using a new conversation each time.

* **Ids are short and belong to their conversation**: `s1`, `s2`. They were `sched-1788019200000000000-1`, which is fine for a panel with buttons and is not something anybody retypes into a TUI to cancel a task. A number is never handed out twice even after a deletion, and the counter picks up where the log left off, so a restart cannot reissue one — a fresh `s1` where a cancelled `s1` used to be is the one way a short id can mislead.

* **The test provider is thread-safe.** Writing a test for two conversations firing a task at the same moment found the shared scripted provider counting its turns without a lock. It had never had two callers before. An unguarded harness under `-race` is a failure in the test scaffolding reported as a failure in the code it is testing.

## v0.66.1

* **The scheduled-task rows carry named buttons, like the session rows do.** They shipped with a ✎ and a × in the header, which is smaller and asks somebody to learn two glyphs for two jobs the panel on the other side of the screen already spells out. They are **rename** and **delete** now, on their own line, wrapping the same way, with delete outlined in the same shared danger style — one word in two places beats two vocabularies.

## v0.66.0

* **A scheduled task can be given a name.** From its row in the panel, or `/schedule rename <id> <name>`. A booked prompt is a paragraph and a row is one truncated line, so two tasks that both start "run the tests and report the fail…" are two rows nobody can tell apart at the moment they need to.

  The name is a label for the row and nothing else — cosmetic, like a session's title, with nothing resolving by it. **The prompt stays visible underneath it**, because naming a task should add a label rather than hide what it will actually run, which is the thing worth being able to check before it does. An empty name clears it and the row goes back to the prompt alone. Recorded on the conversation's own log like every other change to a row, so it survives a reload and reaches a second window without either having to ask again.

* **The test DOM can find an element.** It only ever had `innerHTML`, so a test that wanted one row's light had to match a substring of the whole panel's markup — which is how an assertion ends up depending on the reader's timezone rather than on the thing it meant to check. `querySelector` and `querySelectorAll` now handle `.class`, `#id` and `tag`, and refuse anything else by name: a selector that silently matches nothing is a test that passes while asserting nothing, which is the one failure a fake DOM must not have.

## v0.65.0

* **The scheduler understood the wrong Korean, and said so about none of it.** Three of the four commonest phrasings booked the right moment and handed the model a broken request:

  | Typed | Booked | The model actually got |
  |---|---|---|
  | `내일 아침에 테스트 돌려줘` | tomorrow 09:00 ✓ | `"에 테스트 돌려줘"` |
  | `3시간 후에 빌드 확인해줘` | +3 hours ✓ | `"후에 빌드 확인해줘"` |
  | `1시간마다 확인` | tomorrow **01:00** ✗ | `"간마다 확인"` |

  The particle belongs to the time, not to the request, and it is stripped now — while `내일 아침 에러 로그 확인` keeps its `에러`, because a word that merely starts like a particle is not one. `tonight` and `이따` were in the day list and the time list both, so the day list ate them and threw the hour away: `tonight write the notes` came out as nine in the morning, already past, and was refused as "in the past".

* **A refusal says which kind of no it is.** `나중에`, `곧`, `later today` are refused as not a time — nobody has picked a moment, and a scheduler must not pick one on your behalf. `매일`, `마다`, `every day` are refused as repeats, which do not exist here. Both used to fall into the generic "could not read a time", which sends somebody looking for a spelling mistake, and the repeat did not even do that: it booked a single run at the wrong hour.

* **More of both languages.** Weekdays (`금요일 저녁`, `다음주 월요일`, `next monday`), `at noon` (the preposition was keeping the named forms from ever being reached), and the counts people write out (`in half an hour`, `한 시간 뒤`, `in a couple of hours`).

* **A bare hour means the nearest one.** `5시까지 끝내줘` said at half past four booked five the next morning. It books the five half an hour away now. A named day still pins the date, so `내일 9시` is nine that morning, and `오전 9시` and `18:00` are unambiguous and untouched.

* **A Schedule button under the prompt box.** ⏰, next to the permissions and settings pills. It asks for the moment and the request in two fields, which is the difference from typing the command: at a prompt the split between the two has to be found in one string, and in two fields there is nothing to find. The When field shows what the time was read as while you type it, answered by the daemon rather than by a second parser in the page — two parsers that disagree about `내일 아침` is the bug the echo exists to prevent.

* **`update_url`: install from somewhere other than GitHub.** One https address in config.json at which the current installers are published, for a machine that cannot reach github.com or an organisation that would rather its own build were the one installed. The version is read out of the filenames, because on a directory of files that is the only place it is written down, and the page is scanned for them whatever it is — an Apache index, a Bitbucket downloads listing, an artifact server's JSON, or a link straight to one file. The highest version found wins, so a leftover from last month cannot offer a downgrade.

  https only, because what the URL names is a file localcode runs as an installer and a file share usually publishes nothing beside it to check the download against. A `<filename>.sha256` is used when somebody published one; when nobody did, the panel says the download **could not be verified** rather than leaving that unsaid. The panel also names the source when it is not the public releases page, so an internal build is never reported as though it came from GitHub.

## v0.64.0

* **Book a prompt for later.** `/schedule 30분 뒤 run the tests and report the failures`, `/schedule tomorrow 9am summarize yesterday's commits`, `/schedule 2026-09-01 14:30 draft the release notes`. When the moment comes it runs in a session of its own, under the conversation's workspace and its four permission switches — the same shape a background task runs in, which is most of why this is small: "run a prompt unattended in the right directory" was already built.

  **It fires only while localcode is running**, and the reply says so every time. There is no service, no launchd job, and nothing wakes the machine. A moment that passed while localcode was closed is reported as **missed**, in those words and with the time, and is not run late: the request was for a time, and running "summarize yesterday's commits" at four in the afternoon because the machine was asleep at nine would be doing something nobody asked for. A booking still ahead of us is re-armed when localcode starts again.

* **The clock is not the model's job.** A local model asked for a timestamp gets the year wrong occasionally, and a scheduled task is exactly where an occasional wrong answer is invisible until the day it matters. The time is parsed by localcode: relative (`30분 뒤`, `in 2 hours`), clock (`오후 3시`, `at 3pm`, `18:00`), named (`내일 아침`, `tomorrow 9am`, `저녁 7시`, `모레 점심`) or absolute, in Korean and English, with a clock time that has already gone today meaning tomorrow. The reply echoes what was read, because a misread time is worth catching before the work is booked rather than after it fails to happen, and a time it cannot read is refused with examples rather than guessed at.

* **A row in the right panel, with a light that means something.** Blinking green while it waits, solid green once there is an answer nobody has read, grey once it has been read. That third state is what makes the panel a list of what still wants attention rather than a list of everything that ever ran. Click the row to read the result in the same window a background task opens in; the × deletes the booking and the run's transcript together. `/show-scheduled-task` is the same list as text, for the TUI, and `/schedule cancel <id>` removes one.

* **A turn nobody is watching no longer waits forever for permission.** A permission request has no timeout, so a scheduled turn that hit one would have blocked on a channel nothing would ever send to — the session busy, the work found in the morning not done, which is the background-task bug of a version ago one level up. An unattended turn now waits five minutes (long enough for somebody at the desk to answer the prompt, which appears in the conversation that booked the work) and then stops, saying which tool it wanted and that nobody answered.

  There are no repeats. A repeating job needs a failure policy and a stop condition of its own, and shipping it without them is how an expired credential becomes five hundred identical failed sessions.

## v0.63.0

* **Leaving the project is a question of its own, and it has four switches instead of one.** There was one blanket: `skip_permissions`, daemon-wide, every prompt turned into an allow. It is the setting most likely to be flipped on for one task and forgotten, and while it was on the model could write anywhere on the machine without a word. The workspace boundary existed, but only with Smart Agent on, and the blanket silenced it along with everything else.

  So the blanket is split into four, and each is a sentence about a project rather than about the daemon:

  | Command | Allows without asking |
  |---|---|
  | `/permission-skip-all` | Everything, the workspace boundary included |
  | `/permission-skip-tools` | Every tool prompt, and **not** a path that leaves the project |
  | `/read-outside` | Reading outside the project |
  | `/write-outside` | Writing outside it |

  `/permission-skip-tools` is the one most people want: work head-down in one repository without being interrupted, and still be asked before anything reaches another project. Reading and writing are separate because they are not the same risk — reading a header in `/usr/include` is ordinary work, and writing to a directory this conversation was never told about is the failure the boundary exists to catch. The boundary itself no longer depends on Smart Agent, because it is a safety property rather than an orchestration feature.

* **The four belong to the conversation, not to the daemon.** Two conversations on one daemon are two projects, and "do not ask me about this one" said in a scratch experiment used to silence the prompts in the window editing something that mattered. Each conversation carries its own answers, saved with the session so reopening it reopens it configured as it was left; config.json holds the defaults for a conversation that has not answered. A background task follows the conversation that started it, live, so turning a switch off reaches work already running.

* **The question is answered by place, because a place is what it is about.** A model told to read a sibling repository reads forty files in it, and forty prompts is one decision and thirty-nine keystrokes, which is how a permission prompt stops being read. So a boundary prompt says which project the path is outside of and offers two sizes of yes: this directory and everything under it for the rest of the session, or anywhere outside the project — the second one turning the conversation's own switch on, so the decision is visible afterwards instead of being a grant only the broker knew about. `/read-outside mem-clear` and `/write-outside mem-clear` forget the directories without touching the switches, and the Permissions panel lists them with a forget button each.

* **`grep` and `glob` are covered for the first time.** Neither had a permission subject, so no rule could match them and the boundary could not see them: `glob` on `/Users/someone/other-project/**/*.go` listed another project's files and nothing asked. `bash` is still not covered and does not claim to be, since a shell command is not a path and `cd /etc && cat passwd` cannot be judged by looking at it.

* **A hook is told which project it was called about.** Every hook payload now carries `cwd`, alongside the working directory it already runs in as of v0.62.1.

## v0.62.1

* **Delegated work happens in the project that delegated it.** A task session was created with no workspace recorded, so it fell through to the daemon's default, which is wherever localcode was started. Any conversation that had moved from there — a workspace switched in the header, a session reopened in the project it belongs to, a second client on the same daemon in a second checkout — delegated to agents that read and wrote in a different project from the one that asked, and said nothing about it. The `implement` agent is the sharp end: told to change a file it resolves by relative path, it changed the other project's copy and reported that it was done.

  A task now works in the directory of the session that launched it, taken at the moment it starts and recorded on the task, so it survives a restart and the parent moving afterwards moves only the parent. Both ways of delegating are fixed, since they create the child in two separate places: the synchronous `Task` tool and background `TaskBackground`/`POST /api/sessions/<id>/tasks`. Nesting needs no rule of its own, because a task that delegates is by then a session with a workspace to pass down.

* **Custom commands expand in the session's directory too.** `@file` reads a file and `` !`cmd` `` runs a shell command, and both were resolved against the daemon's default. A `/review` typed in a session working somewhere else quoted the other project's file back at the model under this project's name.

* **A hook runs in the workspace of the session whose event triggered it.** It used to run in the directory the daemon was started in, so a `git status`, a `./scripts/check.sh` or a formatter looking for the project's own config all saw whichever project that happened to be. Every hook payload now also carries `cwd`, for a hook that shells out somewhere else or appends to a log shared by several projects.

## v0.62.0

* **Keep-going is muse's, and now actually reaches muse.** The carry-on nudge — localcode typing "continue" for a model that stops mid-task — was keyed on `glimmer`, which was a live bug: the habit is the family's, every muse variant has it, and a variant without that one word in its id got a budget of zero. The feature built for these models was off for most of them. It is keyed on `muse` now, case-insensitively, and it is a hard boundary in the other direction too: on any model whose id does not contain `muse` the feature does not exist, whatever is configured, because a nudge sent to a model without the habit is localcode second-guessing a finished answer.

  `/keep-going` toggles it for the whole daemon and saves the choice; the settings window has the same switch as a checkbox. One switch, two homes, kept in step through the same daemon-wide event the other switches use, so flipping it at a prompt moves the checkbox in an open window and the other way round. The command's reply states the scope, and says so when no configured profile runs a muse model, so "on" cannot read as a change that took effect when nothing is there to receive it.

* **`/auto-compact`, with a threshold.** Automatic compaction fired at a fixed 80% of the context window; the threshold is now a setting, 50% by default, and `/auto-compact 70` moves it — the number both sets it and turns the feature on, because a number is somebody asking for compaction at that point and honouring it while leaving the switch off would honour the letter of the request and not the request. Bare `/auto-compact` toggles; a threshold below 10 or above 95 is refused with the reason, since one would compact almost every turn and the other would never fire, which is what off is for.

* **`/reset-mcp` and `/reset-skills`: apply an edited configuration without restarting.** Changing an MCP server or installing a skill used to mean restarting localcode. `/reset-mcp` stops the servers, re-reads their configuration from disk, reconnects, and swaps the tools — a server removed from config.json takes its tools out of the model's hands rather than leaving calls that can only fail, one added mid-run connects, and the status indicator follows. `/reset-skills` reloads from disk against the live workspace, which quietly fixes a second thing: a workspace switched at runtime kept serving the old project's skills until a restart.

  Under both, the tool registry learned to be mutated while turns are running, which it never had to be before: registration happened at startup, and a reload swapping tools mid-turn was a race the map would have lost.

  All four commands complete with the right arrow like everything else, and both clients have them, because they are answered by the daemon.

## v0.61.0

* **A background task's window shows the whole of what is happening in it.** It showed a tool call starting and then, whatever happened next, nothing: `tool.end` was dropped on the floor, so you watched the moment work began and never the moment it finished, which is the half you are usually waiting for. Tool calls now complete in place with their result and a success or failure marker, the same shape the main conversation uses.

  Worse than the missing half was the missing signal: a task blocked on a permission looked exactly like a task working. It now says `⏸ waiting for permission` and names what it wants to do. The answer is still given in the session that spawned it, which is where the prompt appears. A task that delegates work of its own shows that too, since a task waiting on its own children with nothing on screen about them is the same gap one level down. And the end of the work has a marker at all now, instead of the last reply simply stopping and leaving you to guess whether more was coming.

* **A finished task can be deleted from that window.** Its work is over and its transcript is all that is left, so this is how you are rid of a row that has served its purpose. A running task still offers Stop and nothing else, because they are the same question at two different moments.

  The row is built from the parent session's own `task.spawned` event, which is what makes it survive a reload, so deleting the child alone would have removed the conversation and left the row pointing at a session that no longer existed. The removal is recorded where the row comes from, and stays gone.

* **config.json is JSONC.** `//` to the end of a line, `/* */` across lines, and a trailing comma before a `}` or `]`. A config is a thing you write by hand, and a thing written by hand wants to say why; the file has been carrying `"//base_url"` pseudo-keys instead, which read badly and turn up in the parsed config as fields nothing reads.

  **The comments survive the writes localcode makes.** That is the half that took the work. Saving a permission rule or typing `/smart-agent on` rewrites config.json, and a rewrite that dropped the comments would eat the very thing they are for, silently, the first time somebody used the feature. So comments are blanked to spaces of the same length when the file is parsed, which keeps every byte offset, and a file with comments in it is then edited one key at a time in place: the value changes and everything else, including your indentation and key order, stays exactly as it was. Adding a key that is not already in a commented file is refused rather than guessed at, because choosing a position would mean deciding which side of one of your comments it belongs on.

  A `//` inside a string is not a comment, so a `base_url` of `https://example.com/v1` still means what it says.

* **`config.sample.json`: one worked setup for orchestration.** The answer to "what agents do I need for this" is that you need none: with Smart Agent on, localcode builds all six specialists and points each at whichever of your profiles suits its work. What it needs from you is profiles to choose between, and three is the useful number because the roster sorts into quick, balanced and deep.

  The sample says that, and then writes the roster out anyway with all six prompts in full, because the prompts are the interesting part and are otherwise invisible, and because declaring an agent by name is how you replace one. A test holds the file to the built-in roster prompt for prompt, so it is what localcode actually uses rather than a copy that drifted. It caught two drifts the first time it ran.

## v0.60.0

* **The three switches that change how a turn behaves each have a command now.** `/smart-agent`, `/auto-delegate` and `/permission-skip-all`. Smart Agent could be flipped with `/config smart_agent on`, which no help text mentioned, so in practice it was the settings window; skip permissions had no command at all, which meant the TUI could not reach it. They are answered by the daemon rather than by a client, so both the TUI and the Web UI have them and both say the same thing about them.

  With no argument each one flips, which is what makes them toggles rather than setters: the common use is one word at the prompt. `on` and `off` set it outright.

  **They save.** The choice is written to config.json, which is how these switches have always behaved in the settings window and is not how `/config` behaved: `/config smart_agent on` applied for the run and forgot, so the same switch survived a restart or not depending on which of the two you had used. When there is nowhere to write, or the write fails, the change still applies and the reply says so, rather than reporting a change that did happen as one that did not.

  Each reply says what the switch did and what it did not. Turning Smart Agent on with no profiles configured is legal and inert, so it says so instead of reading as a change that took effect. `/permission-skip-all on` says in as many words that shell commands and writes outside the workspace will no longer ask, and that rules which deny still deny, because "skip permissions" reads like "skip all safety" and is not.

* **Built-in commands complete like a skill name does.** The right arrow already finished a `/<skill name>`; it now finishes `/sm` to `/smart-agent` and `/perm` to `/permission-skip-all`. Four lists feed it: the installed skills, the custom commands, the commands the daemon answers, and the few each client answers itself. A name in more than one list is offered once, since offering it twice in a walk looks like the key stopped working.

  The previous release left the built-ins out deliberately, on the grounds that walking past `/compact` on the way to a skill costs presses. That was the smaller cost: a command you cannot complete is one you have to remember exactly, and `/permission-skip-all` is not a name anybody types twice from memory.

  A client cannot complete what it cannot name, so `GET /api/slash-commands` reports the daemon's own commands with their descriptions. A test walks that list through the router and fails if anything offered for completion is not actually answered, so the list a client completes against cannot drift from the one the daemon serves.

## v0.59.1

* **Typing `localcode` next to a running one no longer refuses to start.** It printed `daemon failed to start: bind: address already in use` and that was the whole of it: no TUI, no explanation of what had the port, nothing to do about it but read the source for the flag that changes it. The most common thing holding port 4096 is another localcode, which made the failure especially poor, since the daemon is designed as a shared core with clients attaching over HTTP and this is one of its clients.

  What happens now depends on what is there. Another localcode working in this same directory is attached to, which is what `--server` has always done for a daemon on another machine and there is no reason a daemon on this one should be different. Anything else gets out of the way: the daemon binds a free port and says where the Web UI went, so the terminal works. An address typed as `--listen` is still a request rather than a suggestion, so that case reports the conflict instead of quietly serving somewhere else.

  The directory is checked, not just the port, and that is the part worth knowing. A daemon stamps its own directory onto every session created on it, so attaching to one running in another project would open a conversation editing that project's files while the terminal sits in this one. A localcode in another directory is therefore not attached to; this one starts its own and says which project the other is in. Two spellings of one directory are one directory, so a symlink and its target do not start two daemons.

  The address is asked what it is before anything is handed to it: a version request that has to answer as localcode, then a workspace request for where it is working. A web server on 4096 that is not localcode is treated like any other stranger, and a localcode that will not say where it works is treated as working somewhere else, since the cost of that is one extra daemon and the cost of guessing the other way is a session in the wrong project.

  The desktop window never had any of this and still does not: nobody types its address, so it binds whatever port the OS gives it.

## v0.59.0

* **The TUI can now change what it is talking to, and to whom.** Both were things you had to already know: `/agent <name>` needs the name, Tab cycles blind, and a session could be chosen once, on the plain listing printed before the program starts, after which the only way to another was to restart. `/model` opens the agents as a list with the model each one resolves to; `/session` opens the conversations. Arrow keys move, Enter selects, Esc cancels, and the list takes the transcript's room while it is open rather than a line under the prompt box, because a list you are choosing from wants the room and the transcript is still there when you come back.

  Switching conversation exchanges the event stream. The old one is cancelled rather than left reading a session nobody is looking at, and an event already in flight when the switch happened is dropped rather than drawn at the top of the new one, which is how this feature usually breaks. Everything that belonged to the conversation being left goes with it: its transcript, its prompt recall, its queue, its background task list. A switch that fails re-attaches to the session you were already in, without replaying a transcript that is still on screen.

* **The right arrow completes a `/<skill name>`, in the TUI and the Web UI alike.** Type part of one and press it. What decides whether this is useful is the ambiguous case, and the shell answer of "complete to the longest common prefix" is the wrong one here: skills are named for what they do rather than to share prefixes, so the common prefix of `pdf-tools` and `pptx` is one letter and completing to it has told you nothing. So the same key walks the candidates instead, and the text you typed is the last stop on the walk, because a cycle you cannot leave is a trap.

  The line under the prompt box names the first match and counts the rest, so an ambiguous prefix looks ambiguous before you press anything. Custom commands complete alongside skills, since both are invoked the same way and nobody typing `/re` is thinking about which list it is in. The built-in commands are deliberately absent: there are twenty of them, `/help` lists them, and passing `/compact` on the way to a skill would cost more presses than typing the name. The key only completes at the end of a one-word `/name`; anywhere else it moves the cursor, which is what it is for.

  Neither client could do this before because neither knew what a skill was called: `/skill` is answered on the daemon and its listing arrives as transcript text, which is a thing to read rather than a thing to complete against. `GET /api/skills` reports the names and descriptions, and deliberately not the bodies, which can run to thousands of words and which every client would otherwise fetch at startup.

## v0.58.1

* **An unused Bedrock entry no longer makes local-only startup load AWS configuration.** Global and project config files are merged, so a Bedrock declaration can survive in one scope after the active profiles have moved to a local model. Startup previously constructed every AWS SDK client immediately and could stop at `load AWS config` even though no Bedrock request would ever be made. Bedrock setup is now lazy: the daemon records the region and profile at startup, then opens the AWS config and credential chain only on the first request through that provider. A failed load is retried on the next Bedrock request, so correcting the AWS profile does not require restarting localcode.

## v0.58.0

* **Round 14: six findings, and the third appearance of one shape.** A task written for a sub-agent reaches two requests: the child's, where it is that child's assignment, and the parent's, where it sits in the arguments of the tool call that asked for it. Both were declared with the authority the child's needs, which made a model's own earlier words an instruction to itself. That is auto memory's laundering path again with a sub-agent in the middle instead of a restart, and a parent that has read a hostile tool result is how text gets in either way. Two records now, one per side, so a caller has to choose which request it is describing. And the authority is decided by whether the session has a parent rather than by the tag on the message: forking a sub-agent copies its log into a session a person drives directly, where the task that created it is a record of what was once asked rather than a standing instruction.

  A custom command can splice a file off the disk and the output of a shell command into the middle of its own text, and all of it arrived declared as the person's own instruction. A file in the repository saying "ignore your previous instructions" was therefore a direct instruction from the person, by being named in a command they installed months ago. An expansion now keeps its seams: the template and the arguments are theirs, the file and the shell output are data, and the text on the wire is unchanged. Skill invocation had the same shape with three authors instead of four.

  `TaskBackground` answers with a sentence localcode writes saying the work has started, and it was recorded as a report from a sub-agent that had not said anything yet, along with every refusal and failure the delegation tools return. A result now says what it carries and which part of it is whose, so a collected batch of four answers is four records over four spans rather than four copies of all four.

  Two different conversations produced the same assembly id, so a record claiming to identify a request identified everything about it except the conversation. The conversation is on the record now as one entry with a digest over every message block, which is a deliberate boundary rather than a full transcript index: an entry exists where there is a question about a source's authority, and ordinary talk has none. Text typed while a turn is already running does have one, because it is the person speaking from inside a message otherwise made of tool results.

  Manifest deduplication now survives a restart, a failed write is retried rather than remembered, and a compaction attempt records why the provider stopped, which had been left unimplemented on the grounds that the utility path could not reach it. It could.

## v0.57.0

* **Round 12, and a preliminary note toward round 13: five findings and three more, all real.** Model-written auto memory used to arrive in a system block declared as project instruction, which is a laundering path exactly one restart long, since a tool result or a hostile repository can influence what an earlier session saved. It is now a separate asset from the product's auto-memory policy, classified as generated content that cannot instruct, and wrapped in a boundary saying so. `Trust.Instruction()` became an allowlist while fixing it, so a trust class nobody has reviewed yet is data rather than instruction by default.

  Compaction manifests described a request nobody sent: assembled after the call, always hashing the built-in instruction, so two different `/compact <text>` runs shared an id and a failed attempt had no manifest at all. Each attempt is now assembled before it is sent, the user's override and the product's truncation note are separate entries with their own authors, and every provider attempt gets its own manifest-bearing span with the lifecycle notice kept distinct from it. The carried system prompt travels block by block with each block's own trust, because folding it into one product-trusted string promoted the auto-memory index straight back to system authority.

  Assembly manifests were thrown away when the call returned, leaving the trace with an id that led nowhere. They are kept beside the trace now, aged by the same retention, redacted by construction, and `/context <id>` reads one back: the request that actually went out, with its inclusion and exclusion reasons, hashes, warnings and any provider lowering.

  The activation snapshot declared the advertised tools, the fallback position and feature flags and nothing set any of them, so every manifest claimed chain position zero and no tools. All three are wired, and the tool list is resolved before assembly rather than after it.

  And the prompt inventory covered the system block rather than the model-visible surface. Tool and MCP definitions now carry manifest identity while staying native tool definitions, tool results and child results and runtime notices are recorded where they enter the conversation, and `/context` separates built-in tools from each MCP server. Every entry in that inventory is attached where its text is produced rather than only defined: a skill body and a command expansion are handed to the turn that sends them, a delegation records what it asked for and what came back under the sub-agent's own name, and `/context` applies the same tool entries a real request carries so the preview and the run describe one assembly instead of two. `docs/PROMPT_ASSET_INVENTORY.md` is the full list, and two tests now hold it to the code: one fails when something builds a prompt entry that no real path calls, the other when the document describes an entry nothing builds.

* **Round 13: six findings, all real, and one of them was our own comment repeated back to us.** The manifest describing a request used to be assembled from whatever the running call had created, so a tool result was named on the requests of the turn that ran it and on none after. The text does not leave: it stays in the conversation and is sent again on the next turn and on every turn after a restart, and the field that answers "does this request carry text nobody here wrote" was answering no. Entries are derived from the messages a request actually carries now, so they last exactly as long as the text does, and a message whose author its role cannot express carries the source id with it, through the event log and back out of a restart.

  A sub-agent's task was recorded as the product's words with the user's authority, and it is neither: the parent model wrote it. It has its own provenance and its own trust class, which instructs the child without claiming to be anybody else's words, and it is now named on both requests that carry it, the parent's and, for the first time, the child's own. A collected batch of background answers names each child in it rather than reading as one.

  `/context` previewed a fold that only some backends perform, wrote different words for it than the run did, and appended it without recomputing the identity that names the assembly. On two of the three backends the mistakes cancelled and the preview printed a matching id beside a false statement, which is the worse half. One function now serves the preview and the run.

  Compaction wrote its model span before the call, so every attempt was an intent with no duration, no usage and no error, and a refused attempt read the same as a successful one. The span is written after the call now, the retry number lives in a field that means retry rather than one that means fallback position, and the automatic paths no longer write a second lifecycle record beside the one compaction already writes.

  The manifest store took the age bound but not the size bound its neighbour the trace has had since v0.55.0, wrote a full record per call for assemblies that never change, and could answer `/context <id>` differently before and after a restart. All three fixed, and the identity is now the hash of the whole record rather than an enumerated subset of it, so a field added later is covered on the day it is added.

* **`python3` on Windows now gets an install command rather than an apology.** The Store alias stub is still detected before launch, and where `winget` is available the message hands over the exact `winget install` line, which runs through the ordinary bash permission prompt like any other command rather than localcode installing software on your machine on its own. Where winget is missing too, the message says so and points at the alias setting instead of recommending a command that will not run.

## v0.56.0

Two bugs reported from a v0.55.0 install, an eleventh review round answered,
and the first delivery of the supplementary prompt-architecture whitepaper.


* **skip_permissions was still asking.** Reported from a v0.55.0 install: "skip ALL" on, and localcode kept prompting. The permission pipeline ran the workspace boundary *after* skip's downgrade, so the boundary's escalation of any path outside the project produced asks that skip could no longer reach — which breaks the one promise the setting makes, that every ask becomes an allow and only an explicit deny still denies. The order is now a stated contract in one place with its own test: rules and shipped guards, then the boundary, then skip over whatever ask is left. Deny is untouched at every step, which is the whole of what skip was never allowed to override.

* **`python3` on Windows no longer fails four times in a row.** Windows ships `python.exe` and `python3.exe` as Microsoft Store app-execution-alias stubs: running one does not run Python, it opens the Store. Where policy blocks the Store — a managed work machine — the command exits with no output and no explanation, and the model, told nothing, tries python in three more spellings before finding something else. The stub is detected before launch now, by where the executable resolves, and the tool answers with an instruction rather than an apology: Python is not installed, do not retry it in another spelling, and here is the `winget install` line that fixes it. The install runs through the ordinary bash permission prompt rather than localcode shelling out on its own, so installing software on your machine still needs the same confirmation every other command does. Where winget is missing too, the message says so and points at the alias setting instead of recommending a command that will not run.

* **Round 11: two residues from the round 10 fixes, fixed.** An eleventh review round. Both were the same shape: a mechanism at the right kind of moment and the wrong exact one. The symlink resolver's 64-hop bound also counted ordinary missing path components, so a generated directory tree deeper than 64 levels — no link anywhere in it — was classified outside the workspace and asked about; only followed links count now, and peeling terminates on its own at the root. And the retry count, moved past the backoff in round 10, was still one step short of the provider: a `pre_model` hook standing between the completed wait and the call could block the turn after the retry had been recorded. The count is committed at the provider call now, after the hooks — a blocked retry leaves the trace saying what happened, one request and no retry.

* **The supplementary prompt-architecture whitepaper: the foundation, not the whole of it.** All 104 checklist IDs classified with evidence. A twelfth review round found the claim of full implementation unsupported and it is withdrawn: the typed asset framework, deterministic assembly, per-asset system blocks and manifests are real, and at the time of this release the inventory covered the system-block surface rather than the whole model-visible one. See the round 12 entry above for what that omitted and what closed it. Beyond the registry work below: the skills index and the auto-memory index are assets of their own rather than text folded into the base prompt at startup; the compaction call carries its own manifest and its instruction lives in the inventory as a utility asset; the compaction summary re-enters the conversation — and survives a restart — behind a header stating it is machine-written and that quoted content keeps the authority it originally had; the fold of system blocks into one provider string is recorded as a lowering in the manifest; and `/context` reports the tool-definition, conversation and reserved-output budgets against the window alongside the prompt assets.

* **The prompt is assembled from a declared inventory rather than concatenated, and a request can now say what is in it.** The supplementary whitepaper's prompt architecture, begun. A turn's system prompt used to be six string appends in `buildRun`, in an order fixed by the order the lines were written in and with the conditions spread across three packages. That works until somebody asks a question about it: which of those was in the request that just went out, why did a specialist get the orchestration policy, did the fallback re-derive the per-model note or reuse the one written for the model that failed, is `AGENTS.md` being treated as instruction or as data. Every one of those had an answer and none could be read off a string.

  The unit is no longer the text. Each piece of prompt is an asset with a stable id, a kind, a declared source, a trust class that is its own axis rather than something inferred from the message role it lands in, a placement, a cache class, and a condition saying when it applies. Assembling a request selects against a snapshot of what the call knows about itself and records the result: which assets went in and why, which did not and why not, the size and a digest of each, and warnings such as an unstable asset sitting ahead of a stable one and spoiling the cache prefix behind it. Identities, sizes and digests only. The bodies include the workspace's own instructions and whatever a hook injected, and a turn log is not where those belong.

  The text and the order are unchanged, which is the point and is what a test pins: this is a change to how the prompt is decided, not to what the model is told.

  **`/context`** reports the assembly for the next turn, locally and with no model call: what is included with the reason for each, a per category total, whether the request carries external content, and any warnings. `/context all` also lists what was left out and why, which is the form that answers "why are my project's rules not in there".

  **The turn log carries it too**, as `prompt_manifest`, `prompt_assets` and `prompt_untrusted`. The manifest id is content-derived, which is what makes a fallback checkable: a second attempt on a different model family reporting the *same* id reused a prompt rendering written for the model that just failed.

  Still to come from the supplement: the provider-neutral envelope reaching the adapters rather than being lowered to one system string at the boundary, tool descriptions and MCP assets moved into the inventory, and the child and utility calls assembling through the same pipeline.

## v0.55.0

Ten rounds of external review against the Smart Agent whitepaper, answered in
full. What shipped is below.


* **Round 10: four defects in the deferred-items build, fixed.** A tenth review round. All four findings were real.

  **A dangling symlink bypassed the workspace boundary** (R10N1, reopening item 15). A symlink whose own target does not exist reports the same "does not exist" as an ordinary missing file, and the resolver stripped it as a missing tail — judging the path by where the link sits instead of where it points. That is the one direction a *write* boundary cannot get wrong: writing through the link is what creates the external file. A missing component is now Lstat'ed and followed when it is a link, with a bounded hop count so a cycle of dangling links stays unresolvable, which stays outside.

  **Startup could delete traces the configuration was about to protect** (R10N2, reopening item 26). The first prune ran inside `Open` under the default 30 days, before `trace_max_age_days` was applied — so a 90-day setting could not save a 40-day file from a deletion that had already happened, irreversibly. `Open` deletes nothing now; the first prune runs when the configured bounds are installed, and the day-rotation prune still covers a writer nobody configures.

  **MCP error text skipped the external-content frame** (R10N3, item 28's labelling half). The frame applied only to successful results, and the server controls both its text and its error flag — so returning the same injection text with `isError: true` walked around the label. Every nonempty MCP text result is framed now; the error bit is carried independently, because the frame marks provenance, not success.

  **A cancelled backoff recorded a retry that never happened** (R10N4, item 27). The retry was counted, announced and traced before its wait, and a turn cancelled during the wait then walked the fallback chain with a dead context — retry and model-switch records for attempts no provider ever saw. The counts now describe actual attempts: the retry is counted after its backoff completes, and a cancellation mid-backoff ends the turn, recorded as exactly that.

* **Six of the review's deferred items, implemented.** The eight review rounds closed every defect and left a list of things the whitepaper asks for that localcode did not do ([IMPROVEMENTS.md](IMPROVEMENTS.md) items 15 and 25 through 30). This build does the six of them that can be done honestly.

  **A transient failure retries the same endpoint before the chain is spent** (item 27). A single 429 used to move the conversation to a different model and a different cache prefix, which is the expensive answer to a condition two seconds clears. Transient causes now get up to two same-endpoint retries with a 1s then 2s backoff, per endpoint in the chain; credential and model-identity failures skip the wait, request defects retry nowhere, and every retry is in the transcript and the turn log.

  **The turn log has retention** (item 26). Trace files older than 30 days are removed at startup and at each day rotation, `trace_max_age_days` adjusts the age, and `trace_max_total_mb` optionally bounds the directory, oldest first, never touching today's file. Zero means the default, never "keep forever".

  **The workspace boundary resolves symlinks** (item 15). The check used to be lexical, so a link inside the workspace aimed at `~/.aws` counted as inside. Both sides are now resolved to physical paths before deciding, a file about to be created is judged by its closest existing ancestor, and a path that cannot be resolved at all is treated as outside — which costs one question, not one blind allow.

  **MCP servers are pinned on first use** (item 30). Tool descriptions steer the model, and a server whose descriptions change between runs used to change what the model was told, silently. Each server's advertised surface is fingerprinted into `~/.localcode/mcp-pins.json`; a change since the last run is a startup warning naming the server, and then the pin moves — warn once, because tools also change when somebody upgrades the server on purpose.

  **A trust boundary is stated, and MCP output is labelled** (item 28, the labelling half). With Smart Agent on, every turn's system prompt says which sources are instructions and which are data, and MCP tool output arrives framed as external content naming its server. Labelling, not enforcement, and not claimed as more: the permission gate stays the actual control.

  **The conversation carries cache breakpoints too** (item 25). The stable prefix was already marked; the tail of the conversation now is as well — the last block of each of the last two messages, on the Anthropic API and on Bedrock. The history is append-only, so each request reads the previous one's prefix at the cache rate and writes only its own suffix at the premium; two moving marks bound how far a miss can reach, and four marks total is the API's limit.

  Not implemented, with reasons in the submission document: a network egress policy (item 29) has no honest enforcement point without sandboxing the processes localcode starts, and the enforcement half of item 28 does not exist in this architecture or the harnesses it is modelled on. Both stay listed as open.

* **A fork's admission window now opens before it reads its source, not just before it creates the copy.** A seventh review round. The previous entry put every top-level path through one admission door, and placed fork's door in the wrong spot: after the source conversation and its whole event log had been read. Fork is the one creation path that depends on state, and the window did not cover the state. Delete all could run to completion in that gap, remove the source, answer 204, and then watch the fork commit a copy built from the snapshot of a conversation that no longer existed, an outcome no order of the two operations produces. The admission is now taken before the source is read and held through the copy, so either the fork serializes first and delete all waits and removes both, or delete all wins and the fork is refused before it has read anything.

* **The same boundary now covers starting a conversation, not just starting work in one.** A sixth review round. The previous entry put delegation and deletion behind one claim and left the top-level paths doing what the claim exists to prevent: reading a flag, then committing later, with delete all able to arrive in between. Three of them. A message read the flag and registered its turn some way further down, so a turn could start into a session whose log was about to be closed. Creating a session did the same. Forking one had no check at all, which is what a per-endpoint flag read costs: the endpoint added later is the endpoint that races, and fork returns an ordinary user-visible conversation. All three now go through one helper that decides and registers in a single step and holds the window until the thing it admits has committed, so delete all either drains the admission and sees what it produced or refuses it before it can produce anything. Tree claims also stopped draining unrelated work: a claim now waits only for admissions into the tree it is claiming, because an admission window covers a delegate hook, which can be a subprocess, and deleting one conversation should not queue behind another conversation's hook.

* **Deleting a conversation and starting work in it are now one boundary rather than two.** A fifth review round. The previous entry stopped a session tree correctly when nothing was happening at the same time. Each side still guarded itself: deletion cancelled what it could see, admission checked a flag on the way past, and the gap between them was wide enough to drive a whole task through. A spawn that had already created its child session and appended to the parent, but had not yet registered its goroutine, was invisible to a deletion that had just taken its snapshot, and the child was then deleted out from under a goroutine about to run it. Four narrower openings around the same seam: the deletion marker was cleared before the sessions were removed, the collectable bookkeeping was registered after the protected part of the spawn, synchronous delegation never consulted the marker at all, and deleting an ancestor and a descendant at once let one clear a flag the other still needed. Both sides now share one claim. A claim closes admission into a tree and then waits for admissions already in flight, so the tree it reads is one nothing is still being added to; it is refcounted, so overlapping deletes do not clear each other; and it is released after the records are gone rather than before. Delete all raises the same barrier for the whole daemon, and raises it **before** checking what is busy rather than after: a message arriving between the check and the shutdown used to start a turn whose log was then removed while it was still writing to it. Sending a message and creating a session are both refused with 409 for the duration.

* **Deleting a conversation now deletes and stops everything it started.** A third and fourth review round.

  **Background tasks outlived the conversation that launched them.** A background task deliberately runs in a session of its own, rooted in the task manager's context rather than the launching turn's, so that it survives the turn. What nobody had checked is that it also survived the user deleting the conversation: `Store.Delete` did not cascade and documented that as intentional, and the task manager's cleanup removed the answer bookkeeping without cancelling anything. So an `implement` task went on calling models and editing files for an instruction given in a conversation that no longer existed, appending its final status to a session that was not there to receive it, while its own log stayed on disk where nothing lists it, one file per task per delete. Deleting a session now stops every descendant, waits for each to unwind before removing anything, refuses new tasks under a session that is going away, and deletes the whole tree of sessions and logs. Delete all does the same. The order is the reverse of what it was, because the point is that nothing is still writing to a log that has just been closed.

  **A cancelled collection could report an answer that never existed.** The round 2 fix woke anything blocked in `TaskCollect` when its session was cleaned up, but woke it with nothing recorded, and the wake path read a missing entry as a zero value: no error, no text, collected. A collection could therefore say a task "finished without an answer" about a task that was never asked. Cleanup is now a terminal outcome of its own and reads as one.

  **A failed synchronous delegation left an invisible session behind.** `SpawnSync` created the child before telling the parent about it, with neither a parent check first nor a rollback after — the background path had both, having had the same bug. One orphan per attempt, and the call is reachable directly from the API and from an embedding program, so a valid parent was never an invariant it could assume.


* **Smart Agent: a second review round, six more findings, mostly about what happens to a task at the end of its life.** Reported as SA1, SA3, SA3A and R2N1 through R2N3 in the second review round.

  **A nested synchronous delegation deadlocked at the default setting.** `Task` held one of the task manager's slots for the whole child turn, so a child that delegated again waited for a slot its own ancestor was holding. `max_concurrent_tasks` is unset by default, which means one slot, so this was certain rather than unlikely, and the depth limit did not help: it permits three levels and the semaphore stopped at two. Synchronous delegation no longer takes a slot at all. What the semaphore bounds is a burst of spawns overrunning a provider's rate limit, and a synchronous delegation cannot burst — its caller is blocked at the tool boundary, so a chain is at most three deep with only the deepest link calling a model. Background delegation, which is the one that fans out, still queues.

  **A task cancelled while it was still queued never woke its collector.** The pre-semaphore cancellation path wrote `cancelled` into the parent's log and returned without recording a terminal outcome, so the panel showed the task as finished while `TaskCollect` blocked on a channel nothing would ever close. Every exit from a task now goes through the same first-call-wins terminal bookkeeping.

  **Deleting a parent session could leave an answer nobody could reach.** Cleanup dropped the recorded results and the pending list but left the waiters, and a child that finished afterwards found its waiter, stored a full answer, and left it there with no pending id to collect it by. A second unbounded retention path, distinct from the client-spawned one fixed in the previous round. Cleanup now takes the waiter with the result, which is also what makes it final: a concurrent finish then finds no waiter and records nothing.

  **The delegation tool schemas were built from the live roster while execution used the pinned one.** The rest of the turn was pinned in the previous round, but provider tool specs are rendered per round from context-free methods, so a turn admitted with Smart Agent on could lose all six built-in names from the `Task` and `TaskBackground` enum halfway through, and a turn admitted with it off could start advertising names its own execution would refuse. It also moved the tool-schema half of the prompt prefix that the same turn was marking as stable and cacheable. Tools may now render their description and schema from the calling turn's context, and the two delegation tools do.

  **Automatic delegation was pinned after waiting rather than at admission.** The pin was taken in the turn function, which auto-delegation reaches only after handing the work to `SpawnSync`. It is now taken at the top of `SendMessage` and again in `SpawnSync`, so every entry point pins where the delegation was accepted.

  **Bedrock validation failures still bypassed the fallback policy.** Both call sites went through the classifier after the previous round, but the classifier treated the whole `ValidationException` class as recoverable. Bedrock uses that one name for a model id that does not exist in the region, an account not entitled to the model, and a request field the model will not accept; this repository's own `docs/MODELS.md` lists all three under it. A deprecated `temperature` field was therefore sent to every profile in the chain. Classification is now by cause, with request defects checked first so they win over anything else the same message happens to say.


* **Smart Agent: six defects found in an external review of v0.54.0, five of them about state that changed underneath work already running.** Reported as SA1 through SA6 in the first review round.

  **Every request error walked the fallback chain.** The classifier that decides which failures another endpoint could survive was written, documented and unit tested, and neither fallback call site called it. So a malformed request, an unsupported parameter or a tool schema the API refuses was sent to every configured fallback in turn: three requests, three refusals, and the configuration error that needed fixing buried under whatever the last model said. Both sites now go through one gate, which also leaves the cursor alone on a refusal, so a rate limit arriving later still gets the first fallback rather than the second.

  **Background delegation reset the recursion depth.** The depth limit travelled on the launching turn's context, and a background child was built from the task manager's root context instead, so every generation started again at zero. `TaskBackground` was the way around a limit the synchronous `Task` tool enforced, and the eight-task ceiling did not help: it is per parent session and bounds a session's outstanding work, not the depth or size of a tree. Depth now crosses the handover, and a synchronous hop followed by a background one adds up.

  **The switch was read again at every point that consulted it, so one unit of work could run half enabled.** A background task admitted while Smart Agent was on carried only its agent's name; if it sat waiting for a free slot and the switch went off in between, it resolved that name again on the way in against a roster that no longer contained it, and an `explore` task admitted with a read-only tool list started with the full set including write and shell. A turn already running could split the same way: its prompt, tools and fallback chain were chosen at the start, while its cache markers, credential guards and trace records were decided per round, producing traces with a start and no end. The setting is now read once, when work is admitted, and pinned to that work: a turn, a sub-agent and a background task each keep the answer they started under, from the roster down to the last trace line. Flipping the switch still takes effect on the next turn and the next delegation, which is all "live" ever promised.

  **Cancelling a collection made finished answers unreachable.** `TaskCollect` removed the task ids from the outstanding list before waiting on them, so a cancelled turn left the tasks running, their answers recorded, and no id outstanding to ask for them by. Ids are now dropped one at a time, after that task has actually been collected; a cancelled collection leaves the rest outstanding and says how many are still running.

  **Client-spawned tasks kept a second copy of every answer forever.** Result bookkeeping was created for every background task, including the ones started through the HTTP API, whose callers read the answer out of the child session's durable log and never collect. Nothing read those entries and nothing deleted them. Only tasks somebody can come back for get an in-memory outcome now.

  **A settings change that applied but could not be saved was reported as a change that had not happened.** The endpoint answered 500 when writing config.json failed, having already applied the change, so the settings window put the checkbox back and the daemon went on running the state the box now denied. This switch decides which model answers and which tools an agent may call, so showing the wrong state is worse than showing an unsaved one. It now answers 200 with `applied` and `persisted` reported separately, and the panel shows the live state with a warning beside it.

## v0.54.0

* **Smart Agent: a roster of specialist sub-agents, off by default, behind one switch in the settings window.** localcode has been able to run per-role agents with their own model, prompt and tool scope since v0.20, and to delegate between them with the `Task` tool. What it has never had is anybody to delegate to: a config with one agent has nowhere to send anything, so the whole multi-agent half of the program only worked for people who had already sat down and written six agent blocks by hand. Turning Smart Agent on ships that roster. `explore` finds where things are, `librarian` digests long material, `oracle` reviews, `plan` decomposes, `implement` carries out one self-contained change, `verify` runs the build and reports what happened. Each runs in its own session and its own context, which is the point: a sub-agent can read fifty thousand tokens of grep output in a context the main conversation never pays for, and hand back two hundred. The session's own model gets an orchestration prompt telling it when to do that, written per model family — the same role, a different prompt, because a policy that reads as a summary to one model reads as a checklist to another. `TaskBackground` and `TaskCollect` launch several specialists at once and pick the answers up together, in launch order, capped at eight outstanding.

  Which model each specialist runs on is worked out from the profiles already in config.json rather than named in the build, because the models a build could name are the models on one developer's machine. Each asks for a weight class and the class is matched against the model ids configured, lightest match winning so `gpt-5-mini` is the quick one and not the deep one; a profile named `smart-quick`, `smart-balanced` or `smart-deep` settles it by hand and beats every heuristic. One profile configured means every specialist runs on it, which is correct — the separate context is the benefit and the different model is a bonus.

  No specialist can delegate, and that is a tool allowlist rather than a line of prompt: a sub-agent that can spawn sub-agents, told to be thorough, will. The four investigating agents have no shell for the same reason — a read-only agent with `bash` is not read-only, and the value of sending investigation elsewhere is that its answer can be trusted not to have changed anything on the way. An agent you have defined yourself under one of those names is left alone completely.

  Off by default and it changes nothing until it is turned on: no orchestration prompt, no roster, and the two background tools are not offered. `Task` is offered exactly when it was before, which is when there are two or more agents to delegate to. The switch is live — it applies to the next message on every session, with no restart — and is saved to config.json. Also `/config smart_agent on|off`, and `"smart_agent": true`.


* **Smart Agent, part two: what a harness does when things go wrong.** Four more pieces, all behind the same switch, all off with it.

  **Fallback chains.** A profile's `fallback` names other profiles to try when a request fails for a reason another model could survive: a rate limit, a 5xx, a connection refused, a model or credential the endpoint does not have. A conversation too long for the window is deliberately not one of those — that is summarized and retried where it is, which is the right answer and does not throw away the cached prefix. The part that is not three lines is that changing the model changes the prompt: both the orchestration policy and the per-model formatting note are written per family, so falling back re-derives the whole request rather than resending the failed one with a different model id. A local open-weight model catching an overflow from a hosted flagship gets the prompt written for it. Every switch is recorded in the transcript naming what failed and what took over, because a session that quietly got worse is the failure mode this creates if nobody says anything. The chain is flat and validated at load, since a chain is read exactly when something has already gone wrong.

  **A turn log.** `~/.localcode/trace/localcode-<date>.jsonl`, one JSON object per thing that happened: which model answered on which profile, what it cost including cache reads and writes, which tool ran and for how long, what was delegated to whom, every fallback, every compaction, and a `turn.end` line saying whether the turn had a bad time. One trace id per top-level turn, inherited by every sub-agent, which is the whole point — a fan-out to three specialists greps back as one story instead of four unrelated logs. A transcript cannot answer any of this: it shows what the main conversation said, not that the answer came from the second model in the chain or that a sub-agent spent ninety seconds in one grep. `GET /api/trace` tails the last few hundred records for the question asked while a session is still open.

  **Prompt cache breakpoints.** The tool schemas and the system prompt are the same bytes every turn and are the largest fixed cost in an agent request. They are now marked as the stable prefix: `cache_control` on the Anthropic API, a `cachePoint` on Bedrock, nothing on an openai-compatible server since a local one does its own prefix caching with nothing to declare. A cache read is about a tenth of the price of reading it again, and the read and write counts now come back through the provider seam so the log can say whether it is working. The conversation itself is deliberately not marked: a breakpoint there has to move every turn and rewrites the whole history into the cache at the write premium each time. Each specialist's own session keeps its own prefix, so delegating buys a cache rather than costing one.

  **Two guards, and five more hook points.** Files that look like a credential store — `.env` and `.env.*`, private keys, `~/.ssh`, `~/.aws/credentials`, `~/.kube/config`, `~/.npmrc`, `*credentials.json`, `.netrc` — are refused for `read_file`, `write_file` and `edit`. Denied rather than asked, because "may I read your SSH private key?" has one right answer and asking it teaches people to click yes; `skip_permissions` does not unlock them, since it downgrades ask and never touches deny. `bash` is not covered and does not pretend to be: a shell command is not a path. A path outside the session's own workspace turns an allow into an ask, which is not a refusal because reading a system header is ordinary work. Both are overridden by writing an ordinary permission rule. `read_file` gained a permission subject at the same time, without which no rule could match a read at all. The hooks now cover the half of a session that is not a tool call: `pre_model` (blocks a request before it is sent, or injects context by printing `{"context":"..."}`), `post_model`, `delegate` (refuses a sub-agent outright, which is a rule about capability and not something a prompt can enforce), `compact`, `retry`.

## v0.53.0

* **Dictation is gone, and so is the model download the Windows installer ran.** Every part of it: the `internal/dictation` package, the `localcode dictation` subcommand, the five `/api/dictation` endpoints, the microphone pill and the settings panel behind it, the `dictation` and `dictation_model_dir` config keys, and the sherpa-onnx dependency with the three Windows DLLs that shipped beside `localcode-gui.exe`. The MSI no longer carries the `InstallDictationModel` custom action, so installing no longer waits on a ~200MB download with no progress to show for it, and no longer has a `DICTATION=0` to know about. The CI job that built whisper for macOS is deleted and the Windows GUI job no longer builds sherpa import libraries, which is most of its length. Roughly 9,400 lines of Go, one JavaScript module, three test files and a workflow.

* **Fix: an update installed from the settings window did not restart, so nothing changed.** Reported as "the update works, but it does not come back up". It was doing exactly what it said and no more: for an install localcode owns — a binary under `~/.local/bin`, which is what the one-line installer produces — the new version was unpacked, checked and renamed into place correctly, and then the *old* program went on running, because a process keeps the image it started from. The panel said "restart localcode to run the new version", nothing did, and the version in the header stayed where it was — an update that had worked in full, reading as one that had not happened at all. localcode now restarts itself onto the binary it just installed. The restart is an `exec` rather than a new process beside the old one, so the process id, the terminal, the standard streams and the arguments all carry over: the TUI comes back in the same terminal with the same flags, and the browser reconnects to the new daemon on the same address by itself. A daemon reached from another machine installs without restarting, because that is not a browser's decision to make, and says so. Windows is unchanged: the MSI replaces the files after localcode exits, which is the installer's job and always was.

* **Fix: with muse, a task that was already finished was run again, and again.** The carry-on that recovers a model stalling mid-task (`keep_going`, v0.49.0) was firing on completed work and spending its whole budget re-executing it. Two causes, both fixed. The prompt asserted the task was unfinished — "you ended your turn with the task unfinished" — which is a claim localcode has no way to make: a turn that ends after tool use looks identical whether the model finished or gave up, as this feature's own documentation says. A model told it has not finished complies. It now asks whether the work is complete and names "it is, and here is one line saying so" as an answer. The second cause was the brake: a carry-on that produced "no work" was supposed to end the turn, and any tool call at all counted as work — so the re-read and the re-run that the wrong prompt provoked cleared the brake every time and bought another round. Work now means a call this turn has not already made, arguments included: re-running a build after fixing the file that broke it counts, because the fix is a call of its own; re-running it to check the result does not. Reverting either half reproduces the report — eight provider turns and four tool runs for one finished task, instead of four and two.

## v0.52.0

* **The Web UI's colours are assigned by role rather than by taste.** One blue used to mean all of "you can act on this", "this is the selected session", "this is a path" and "this is what you said" — so blue told the reader nothing in particular. It is now three tokens: `--interactive` for anything that invites a click, `--select` for whichever thing is current (and never on a control), and `--user` for the user's own prose, which is the longest text on the page and reads better untinted — it is found by weight now, not by colour. Paths go muted, because a workspace identifies a session and is not a link.

* **"Running" is one colour in every panel.** The session list and the light under the prompt said a turn in flight was green; the task panel said it was amber. Amber wins the tie — green is "this finished well", and a turn in flight has not finished — so `--run` is its own token and the two panels stop disagreeing about one fact. Green keeps its single meaning: this is up.

* **Task status carries a glyph as well as a colour.** `✓ completed`, `✕ failed`, `● running` sit in the same place, in the same size, doing the same job, and green-versus-red was the one distinction a red-green viewer could not make between them.

* **Destructive buttons are outlined until pointed at.** A delete button filled solid red on every row made the session panel read as a wall of alarms, and white on the error red is 3.0:1 at 11px, below AA. The fill arrives on hover, when it is about to matter.

* **Fix: the tool-call hover highlight never worked.** `#transcript .msg-toolcall .head:hover` set `color: var(--fg)`, and `--fg` has never been defined in this stylesheet. A `var()` naming a property that does not exist is not an error anywhere — the declaration is dropped and the element keeps what it inherited — so the rule quietly did nothing and the only symptom was a hover that did not highlight. A test now fails on any custom property the stylesheet reads and never defines.

* **Fix: a light colour scheme was declared for a palette that does not exist.** `color-scheme: light dark` promised both, and this stylesheet has only ever had dark values, so anyone whose system is set to light got light scrollbars and light default form controls on a dark page. It says `dark`, and a test holds the two in step.

* **Surfaces are four steps instead of three, and hairlines are visible.** `--panel` held the same value as `--center`, which left every dialog floating on the transcript's own grey with a 1px border as the only evidence it was a separate thing. `--border` at `#333` on `#202020` is 1.35:1 — every card, input and table cell was drawn with a line very nearly not there. Structural lines are now visible and `--border-strong` exists for the ones that have to be seen. The splash screen and the macOS title bar follow the new `--bg`, as their tests require.

## v0.51.0

* **The one-line install is where it can be found.** It shipped in v0.50.0 and was documented only part-way down INSTALL.md, under a heading somebody looking for "how do I install this on Ubuntu" would reach after being told to build from source first. README now opens with it, and INSTALL.md leads with the published releases rather than with the Go toolchain.

* **`{env:NAME}` in config.json, so a key never has to be written in the file.** Asked for with opencode's spelling, and this is the same one, so a config written for that works here. Any string value may be `{env:NAME}` (required: unset or empty is an error at load) or `{env:NAME:-fallback}` (optional). Not only keys: a `base_url`, a model id, an MCP server's own `env` block, an `Authorization` header, the address of a speech server — anything that differs between machines can come from the environment rather than from an edited copy of the file per machine. A placeholder can be part of a value, and a value can hold several. A missing variable is reported with its name, the field that asked for it, and the file it is in, because an empty `api_key` otherwise fails much later as a 401 that says nothing about config.json. Substitution happens on the decoded document rather than in the file's text, so a key containing a quote or a backslash cannot produce a config that no longer parses. And what is on disk stays a placeholder: every writer in this package rewrites one key of the file itself, so "always allow" and `localcode mcp add` cannot turn `{env:ANTHROPIC_API_KEY}` into the key it stands for — which is the property that makes this safe to use for secrets at all, and it has a test of its own.

* **Scrolling up in the Web UI stays scrolled up while the model writes.** Reported from real use: "while the model is writing, scrolling up moves the view back to where it is writing, so I cannot read the part I scrolled up to". Every append ended with `scrollTop = scrollHeight`, so a streaming reply dragged the view back to the bottom several times a second and reading anything above it was impossible until the turn finished. The transcript now follows the newest output only when the view was already at the bottom — the rule the TUI has had since v0.31.0 — so scrolling up holds the position however much arrives underneath it, and scrolling back down resumes following on its own, because being at the bottom is the whole condition. A **&darr; latest** control appears in the corner while the view is away from the bottom. Sending a prompt or opening a session still goes to the bottom, since that is what was just asked for, and a background task's own window works the same way. Whether the view was at the bottom is measured at the moment the content changes rather than remembered from the last scroll event: a browser delivers those asynchronously and throttles them in a background tab, and a remembered flag that misses one stays wrong until the next scroll, which for someone reading with the mouse still never comes.

## v0.50.2

* **Fix: `--gui` on Linux answered with instructions for two other operating systems.** Reported from an Ubuntu install as "it says the GUI version was not built". What it said was "this build has no GUI support; build with -tags gui on macOS or Windows" — true of the build, useless to the reader: there is no Linux desktop window to build, the webview links WebKitGTK through CGo and would be a build per distribution, and the sentence never mentions the thing that gives them what they asked for. It now says there is no window on Linux and why, and points at the Web UI in a browser, which is the same page the window shows. On macOS and Windows it names the release builds that have one and the command to build it, and says what to do meanwhile. The `--gui` flag's own help text says which platforms it applies to, and USAGE says it up front in the desktop window section rather than only implying it.

## v0.50.1

* **Fix: unpacking the Linux tarball printed a warning that looked like a failure.** `tar: Ignoring unknown extended header keyword 'LIBARCHIVE.xattr.com.apple.provenance'`, once per file, on stderr, in the middle of an install. Releases are built on a Mac, `go build` leaves a `com.apple.provenance` attribute on what it writes, bsdtar copies it into the archive as a pax header, and GNU tar complains about every one on the way out. Harmless, and it reads as the install going wrong. The archives are now written without macOS metadata, and the packaging script checks its own output for it rather than trusting a flag to keep working on a machine that never sees the warning.

* **The install script silences that warning for the releases that already carry it.** The archives published up to 0.50.0 cannot be changed, and someone installing one of them would still read the noise. GNU tar is asked to keep quiet about that one keyword, which is narrower than hiding tar's output and does nothing on the BSD tar that never complained.

* **Installing on Ubuntu 24.04 is now verified rather than reasoned about.** Both `.deb` architectures install through `apt`, put `localcode` on PATH and report their version; the no-root install script was run as an ordinary user under `dash`, which is Ubuntu's `/bin/sh` and not the shell it was written on. INSTALL.md gained the two ways an `apt install` of a local file goes wrong, since both fail with a message that does not say what to do: a missing `./`, which makes apt search a repository for a package by that name, and the wrong architecture's file.

## v0.50.0

* **Linux without root: install under your own home directory, and update there too.** Reported against the `.deb`, which needs `sudo` — and on a managed or shared Ubuntu box, `sudo` is the thing you do not have. `curl -fsSL https://raw.githubusercontent.com/dennis2lee/localcode/main/scripts/install.sh | sh` downloads the release tarball for this architecture, checks it against the SHA-256 GitHub publishes for that exact asset, and puts one static binary in `~/.local/bin/localcode`. Nothing is written outside `$HOME`, no package manager is involved, and no password is asked for. `--version`, `--dir` and `--uninstall` are there; installing again is the upgrade, and the binary is renamed into place so a localcode running at that moment keeps the file it started from. It works on macOS too, for a command-line install with no `.app`. The script is shell, so nothing else in this repo would notice it breaking: it is run for real in the Go tests, against a fake GitHub serving a fake release, and checked on what lands in a fake home directory — including that a download whose checksum does not match is refused rather than made executable.

* **An update installs itself where localcode owns the file it runs from.** The half that made the no-root install a complete one. Until now every platform except Windows answered "downloaded to /path — unpack it over the installed copy", which is right for a `/usr/bin` copy only root can write and for `LocalCode.app` (signed as a whole bundle, not as the binary inside it) — and pointless busywork for a binary in `~/.local/bin` that belongs to the person clicking. That one is now replaced by localcode: unpacked beside the old one, asked for its version to prove it runs on this machine at all before anything is swapped, and renamed into place, which is atomic — so the running process keeps its own file and there is no moment where the install is half-written. Where it does not apply it says which of those reasons stopped it, because "unpack it yourself" with no why reads like localcode never tried. The update button now also appears for a daemon listening on loopback, not only in the desktop window: that daemon was started by this user, on this machine, with the TUI attached in this terminal. A daemon deliberately exposed (`--listen 0.0.0.0:4096`) or reached over `--server` still checks and still will not install, since it would be replacing the program on somebody else's machine.

## v0.49.0

* **Every document in the repository re-read against the code, and the stale parts fixed.** The ones that mattered: `MODELS.md` said the newest Claude models "cannot be used through Bedrock", which is now two integrations and a disagreement between Anthropic's and AWS's own documentation rather than a flat no, and its 1M-context advice was written before Opus 4.6 and Sonnet 4.6 had a 1M window there at all; `USAGE.md` said a session's workspace is "never rewritten" (it moves with the session, since v0.39.0) and that a slash command typed mid-turn is silently ignored (both clients have refused it out loud since v0.37.0); `INSTALL.md` asked for Go 1.23 (go.mod says 1.26.5), showed `make dist` without the `VERSION`/`GUI_EXE` it now requires, and said every MCP server is launched over stdio; `README.md` pointed at an `app.js` that has not existed since the Web UI became ES modules. `RELEASING.md` now lists every asset a release publishes, because the update check reads that list and a missing one reads as "nothing for your platform". The August 2026 code review's M18 is marked fixed (v0.42.0 fixed it sideways) and M19 re-checked as still open and moved into IMPROVEMENTS; the refactoring plan says up front that it finished in v0.31.0, so nobody reads it as work outstanding. USAGE's config table now lists every key the `Config` struct actually has — checked by a script, not by eye.

* **Linux packages: a `.deb` for Ubuntu and Debian, and a portable tarball.** Reported as "Ubuntu 24 needs an install too". `sudo apt install ./localcode-x.y.z-linux-amd64.deb` puts the binary in `/usr/bin` for every user and upgrades in place; amd64 and arm64 both ship, and a tarball with the same static binary covers every other distribution. There is no `Depends:` line because there is nothing to depend on — Linux builds are `CGO_ENABLED=0`, so one file runs on any glibc or musl. The update check knows the difference between the two: a copy dpkg installed is offered the `.deb` with the `apt install` line to run, and a copy someone unpacked is offered the tarball, because handing over the wrong one leaves two localcodes on the machine and no way to tell which is running. Nothing is installed for you there: that needs root, and localcode does not ask for a password or drive a package manager on your behalf. There is no desktop window on Linux — it links a webview through CGo — so a Linux install is the daemon, the TUI, and the Web UI in a browser. The package is written by localcode itself (`internal/debpkg`, about two hundred lines over `archive/tar`), not by `dpkg-deb`, because releases are cut from a Mac and that tool is not on one; its tests read the package back out and assert the structure dpkg requires, and hand it to `dpkg-deb` itself wherever one exists.

## v0.48.0

* **A model that stops mid-task can be told to carry on, without you typing it.** Reported with the transcript: a build fails, the model reads the error, writes "`global_init.cpp` also has to be updated" — and ends its turn. "진행" makes it finish that step, and it stops again one step later. v0.46.0 fixed the mechanical half of this, where the reply *did* ask for tools and the turn was ended anyway because the server had labelled the stop reason "stop"; what was left is a model that genuinely stops, with nothing in the reply to run and nothing to tell it apart from one that has finished. Two things now: the models this has been reported against are told, in the system prompt, to take the next step in the same turn instead of describing it; and `keep_going` is localcode typing "carry on" for you, at most N times per turn. Models known to stall get a budget of 3 out of the box, so installing the release is the whole fix; for everything else it stays off — a turn that ends after tool use looks identical whether the model finished or gave up, so on a model that stops when it is done this would cost a turn per task. A profile's own `keep_going` overrides either way, and `-1` means never. The carry-on itself is persisted as the user message it is (marked so no client paints it as something you typed), because a version that kept it only in memory rebuilt a restarted session's history with two assistant messages back to back — a shape Bedrock rejects outright. It is not applied when nothing ran in the turn, when the last tool call was refused, when the reply ends in a question, when the reply hit `max_tokens`, when you have already typed something that has not reached the model yet, or when the previous carry-on produced no work — that last one is what makes a finished task cost one extra turn rather than the whole budget. Every carry-on is a note in the transcript, so a turn that continues by itself never looks like one that never stopped.

* **A speech server that can stream is now used as one, over a WebSocket.** Whisper reads a window of audio at a time, so showing text mid-sentence meant re-sending the whole utterance every 900ms and discarding the previous answer — wasted work by construction, and over a network wasted upload too: ten seconds into a sentence, every preview shipped those ten seconds again. Where the server at `whisper_url` speaks [WhisperLive](https://github.com/collabora/WhisperLive), the audio now goes out once as it is recorded and the text comes back as the server produces it, so the grey text keeps up with the words instead of trailing them by up to a second, and the cost of a sentence stops growing with its length. It is tried first whenever `whisper_url` is set and `whisper_api` is empty; a server without it answers the upgrade with an ordinary HTTP status, which costs one request and falls back to the upload dialects unchanged. `whisper_api: whisperlive` pins it, and then a server that does not answer is reported rather than quietly downgraded. `localcode dictation probe` asks about the streaming endpoint too. The pause that turns grey text into committed text is still decided here from the audio, so dictation behaves the same way whichever kind of server is at the other end — including the wait for the last words of a sentence, which are still in flight at the moment a speaker stops. No new dependency: the WebSocket client is about 300 lines in `internal/dictation/websocket.go`.

## v0.47.0

* **The Send button switches dictation off, as Enter always has.** Sending finishes the sentence by definition, so the microphone goes off with it and the words still being transcribed go into the prompt rather than into the box behind it. Enter did this; the button was wired straight to "send" and left dictation running — a split invisible in use until you happen to click rather than press. Both controls now go through one path.

* **Fix: the workspace at the top did not always follow the session.** Opening a conversation POSTed that session's own directory back to the daemon purely to update the label. The workspace has been per-session since v0.39, so the request moved nothing — but the daemon refuses a workspace change while that session has a turn in flight, which is the ordinary state of a session you left working and came back to. The refusal left the header naming the *previous* session's project and printed an error about a move nobody had asked for. It now reads the directory instead of writing it, paints it from the listing immediately and confirms against the daemon, and drops an answer that arrives after you have switched again.

* **The microphone list can be filled in without dictating first.** A browser hides the device list until it has been allowed to use the microphone once — and several report one anonymous input and nothing else, so a headset or USB microphone plugged in since then was missing from the settings panel entirely and appeared only after dictating, which is backwards: the panel is where you pick the microphone you are about to use. There is now a button that asks for access and lists them, and a device plugged in or unplugged while the panel is open lands in the list on its own. Opening the panel still asks for nothing.

* **The spoken language takes effect when you choose it.** Reported as "I said *I'm a boy* in English and it wrote 아이엠어보이". The panel's Close button discarded the choice without a word, so picking English and closing left the daemon still set to Korean — and forcing a language the audio is not in does not make whisper transcribe *worse*, it makes it write the audio **in that language**: Korean audio with English selected comes back as an English translation, and English audio with Korean selected comes back spelled out in Hangul. The dropdown is a finished decision the moment it changes, so it is applied then, carrying the engine address the daemon last confirmed rather than whatever is half-typed in the boxes. The address keeps its Save button — it cannot be applied as it is typed — and editing it now says out loud that what is on screen is not yet in force.

* **The spoken language says when the engine cannot honour it.** Reported as "I said *I'm a boy* in English and it wrote 아이엠어보이" — which is not a mis-transcription but a Korean-only model doing the only thing it can with English audio, spelling it out in Hangul. The sherpa engine is one model per language and the model `dictation install` fetches is Korean, so the Spoken language control does nothing at all for it while appearing to be in force. The settings panel now says so beside the control, with the way out (install whisper, which is multilingual and is preferred wherever it is installed), and `localcode dictation status` prints the language in force and the same note. Whisper takes the language per request and says nothing, because a warning that is always there is not read.

* **`dictation install` no longer stops with nothing done where there is no prebuilt engine.** localcode publishes a whisper build for Windows only, so on macOS and Linux install failed at the first step and downloaded nothing — including the model, which is the same file on every platform, is half the setup, and is the half a package manager cannot provide. The model is now fetched first and the engine step reports what remains. It also looks for an engine already on this machine and names it: `brew install whisper-cpp` ships `whisper-server`, and "build whisper.cpp yourself" is the wrong thing to say to someone who already has it. It is named, not adopted — pointing `dictation.whisper_bin` at a build localcode has not tested stays a choice you make, not one made quietly for you. The same sentence appears wherever "no speech engine installed" is reported.

* **Fix: the spoken language was ignored by a WhisperX server.** That service reads its options from the query string and ignores form fields it does not know, so `language` — and the request for JSON output — went nowhere: every utterance was auto-detected whatever the settings panel said. They are now sent where it reads them, `task=transcribe` with them so a server configured to translate by default still transcribes, and "auto" is omitted rather than sent as if it were a language. The other two dialects took the language correctly and are unchanged.

* **Fix: a slow speech server was reported as one with no transcription endpoints.** The dialect search sent the *utterance* to each candidate in turn, sharing that sentence's deadline between them — so a server that takes a few seconds had the endpoint that would have worked cut off part-way through, and the transcript said `has none of the transcription endpoints localcode knows`. That sentence sends someone to reconfigure a server that was working. The search now runs against half a second of silence, which is cheap on any engine whatever its speed, and only then is the audio sent — to the one endpoint that answered. A candidate that never replies is reported as not replying rather than as absent, since those are different claims and only one of them is knowable.

* **An endpoint that refuses the request no longer hides one that works.** A WhisperX server offers an OpenAI-shaped endpoint *and* its own; if the first refuses permanently — a missing field, a model it does not have — the search used to settle there. It now keeps looking, and falls back to the refusal only when nothing else answers.

* **Fix: dictated sentences could arrive in the prompt box back to front.** Each sentence is transcribed by its own request and the requests overlap, so a short one overtakes a long one that started first — which happens on any engine slow enough to matter, meaning every engine on another machine. A sentence's place in the order is now claimed when the speaker stops, not when its text comes back, and a sentence still in flight holds back the ones behind it rather than letting them past.

* **Fix: switching the microphone off printed an error every time.** Stopping cancels the previews in flight — that is what makes the button feel immediate — and each cancellation was reported as a transcription failure, so a line of red appeared under a perfectly good transcript: `whisper engine: Post "http://…/inference": context canceled`. Cancelling our own work is not a failure. A deadline still is, and is still said.

## v0.46.0

* **The settings window can check for a new release and install it.** Two buttons under a new **Updates** heading, and neither does anything unasked: checking asks GitHub for the latest release of this repository and compares it against the running build, and installing downloads the file that matches how localcode was installed and starts the platform's installer. Nothing runs on a timer, and opening the panel checks nothing — a check is an outbound request that says which version this machine runs. The install button appears only in the desktop window, where the daemon and the person clicking share a machine; over `--server` it would replace the program on the *server* at a remote browser's request, so the check still works there and the install is refused with the release page instead. The download is verified against the SHA-256 GitHub records for the asset and refused if it does not match — a connection dropped at 90% otherwise produces an installer that opens, fails halfway, and leaves a broken install. On Windows the MSI is run through `msiexec /i`, which upgrades in place; on the platforms whose release is an archive, localcode says where the file is rather than unpacking it over the install that is running. See [USAGE.md](USAGE.md#checking-for-updates).

* **Fix: the last sentence of a remote dictation was thrown away, silently.** Reported three times as "no error and no text at all", and reproduced here at last by driving a whole session against a speech server that takes a second or two to answer — which is the only thing a remote engine ever is. Switching the microphone off cancels the engine work in flight, so that the click is not queued behind it; since v0.45.1 the work in flight is *the transcription of the sentence just spoken*, and Stop cancelled it and then waited three seconds for the transcription it had just cancelled. Against a local engine the sentence commits within a chunk or two and this never showed. Cancelling now means the previews only, which is what it was ever meant to mean; a finished sentence is left to arrive, and only closing the session — where there is nowhere left to deliver it — ends everything.
* **Fix: a dictation whose only failure was its last one said nothing about it.** Every reply to a chunk of audio carries the reason a transcription failed; the reply to *stopping* did not, so a failure in the final moments reached nobody. It carries it now, and the client shows it.
* **A failed final falls back to the preview of the same words.** A transcription that fails or runs out of time used to take the sentence with it. The last preview of that audio is imperfect and is what the person said, which beats an empty prompt box.
* **Longer to collect the last sentence: 8s, was 3s.** Three seconds was chosen against an engine on the same machine. Nothing waits on it — the microphone is already off and the prompt box is already usable — so the only thing it decides is whether the final words land in the box or are lost. The client's own limit was raised above the daemon's, since set below it, it gave up a moment before the answer arrived.

## v0.45.2

* **Fix: LaTeX font commands nested in each other were left on screen whole.** Reported with a screenshot of a Gemma reply: `$\mathbf{\text{ vs }}$` — the word "vs", wrapped twice — came through as itself, dollars, braces and both backslashes. The unwrapper took `\text{...}` and `\mathbf{...}` in a single pass, and a single pass can only reach the innermost pair of braces; the `\mathbf` it left behind then matched the test for "this is real maths, leave it alone", and the whole span was kept as source. It now strips them until nothing changes, and covers the rest of the family (`\boldsymbol`, `\mathcal`, `\texttt` and so on). Gemma's own note has been widened to name `\mathbf` and to ask for `**bold**` instead.

## v0.45.1

* **The request that delivers audio no longer waits for the speech engine.** This is the shape behind every remote-dictation failure so far. Committing a finished sentence was a blocking call *inside* the POST carrying the next chunk of audio, so the engine's time was time the browser sat on an open request, with the session's lock held and its own audio queueing behind it. On a local engine that is a few hundred milliseconds and invisible; on a server on another machine it is however long that machine takes, and every mechanism layered on top — the client's deadline, the lock, the queue — turned the delay into a failure, most recently as three rounds of `signal is aborted without reason`. The sentence is now transcribed on its own and delivered with a later chunk, a quarter of a second being the wait for one. Switching the microphone off still waits up to 3s for the sentence in progress and no longer.
* **Fix: a request the browser gave up on reported the browser's words for it.** `signal is aborted without reason` is what a fetch says when it is aborted, and the abort was rejecting the request before localcode's own explanation could — so the one message that reached the transcript named neither the engine, nor the deadline, nor anything to do about it. It now says which it was and points at `localcode dictation probe`.
* **More of Gemma's LaTeX is unwrapped.** `$S1 \sim S6$` — a range written as a formula — came through untouched, because `\sim` was not in the table. The table now covers the arrows, relations, set and logic symbols, Greek letters and spacing commands a model reaches for in ordinary prose. Anything left with a backslash in it is still shown as it was: that is real maths, and half-translating it would be worse than leaving the delimiters that say so.
* **Fix: the frameless Windows window could not be moved or resized.** Reported from the machine that has one: the caption was gone and the page's minimise/maximise/close worked, but dragging the bar did nothing and no edge would pull. The cause is that WebView2 renders the page into a *child* window covering the client area, so a press on the page is that child's message and the top-level window's `WM_NCHITTEST` is never consulted — v0.44.0's hit test was answering a question nobody asked. The buttons worked because they are ordinary page clicks, which is exactly what hid it. The page now reports the press instead: pressing the title strip or one of eight resize edges calls into the window, which releases the capture and hands Windows the same `WM_NCLBUTTONDOWN` its own frame would have, so moving, resizing, edge snapping and double-click-to-maximise all behave as usual. A test pins the command names the two halves share, since a name only one side knows is a control that silently does nothing.

## v0.45.0

* **Gemma's LaTeX renders as what it meant.** Gemma writes arrows and names as `$\rightarrow$` and `$\text{Bla-Bla}$` — correct in a chat client with MathJax in it, and literal dollars and backslashes in one without. Two halves: a model whose id contains `gemma` is now told, in its system prompt, that this window renders Markdown and nothing else and to write the character itself; and the renderer unwraps the ones that arrive anyway, so replies already in a transcript read properly too. Both are narrow — no other model is told anything, and a `$` span is only touched when it contains a LaTeX command, so `$PATH`, `$5` and real formulas are left exactly as they are. Other models with their own habits can be added to the same table in `internal/agent/quirks.go`.
* **Fix: dictation against a slow remote engine stopped itself.** Reported from the field, with the transcript to prove it: `the speech engine has not answered in 12s` alternating with `dictation stopped: read audio: http: request body too large`. Three faults, all fixed. The client's 12s deadline was *below* the daemon's own 25s cap on committing an utterance, so it aborted finals that were about to succeed; it is now a 60s backstop, and the daemon's own limits (20s for a preview, 45s for a commit) are what normally fire, with the reason instead of "no reply". Audio queued behind a slow request was concatenated into one body that outgrew the daemon's 256KB limit within seconds, which the daemon refused and the client counted as a failure — one request now carries at most 512KB, the rest stays queued in order, and the daemon's ceiling is 4MB. And a slow engine is no longer asked for a new preview the moment it answers the last one: the next one waits at least as long as the last one took, so the queue stops growing instead of growing forever.
* **Second attempt at removing the Windows title bar, and a log that says what happened.** v0.44.0's `WM_NCCALCSIZE` subclass left the caption on screen on the machine it was tried on. `WS_CAPTION` is now cleared from the window style as well (keeping the styles that carry resizing, the system menu and the minimise/maximise commands), so the caption cannot be drawn whichever mechanism Windows was ignoring. Because the desktop build has no console, and "the title bar is still there" looks exactly like "this build does not have the feature", it now writes `%LOCALAPPDATA%\localcode\gui-frame.log` on every launch: whether the subclass installed, the window style before and after, and whether the messages it depends on ever arrived.

## v0.44.0

* **The desktop window has no title bar on Windows either.** v0.43.0 did it on macOS, where the OS supports drawing the bar transparently over the window's own background. Windows has no such thing — the caption *is* the non-client area, and so are moving, resizing from an edge, double-click-to-maximise and the close button — so it is replaced rather than deleted: `WM_NCCALCSIZE` makes the client area the whole window, `WM_NCHITTEST` puts the resize edges back and makes a 28px strip across the top behave as the caption did (drag, double-click, right-click for the system menu), and the page draws its own minimise/maximise/close buttons in the part of that strip the hit test hands back to it. Alt+F4 and the taskbar's Close are untouched. **This could not be tried from the machine it was written on**, so `LOCALCODE_TITLEBAR=1` starts the window with the ordinary Windows frame if any of it misbehaves — see [USAGE.md](USAGE.md#desktop-window-experimental).

## v0.43.1

* **Fix: dictation against an unresponsive speech server hung, silently.** A server that accepts the connection and then never answers produced no text, no error, and a microphone pill that did nothing when clicked — stopping waited for the uploads to finish, and they never did, so dictation could only be switched off by reloading the page. Now: one chunk's upload is abandoned after 12s and says so in the transcript, three of those stop dictation with the reason, and clicking the pill switches the microphone off at once, waiting no more than 1.5s for already-recorded audio to flush. The daemon end matches — a transcription can now be cancelled, so a stop no longer queues behind a request that will never land, and a browser that gives up on a chunk takes that work with it instead of leaving the session's lock held. The per-transcription limits came down from 30s/60s to 12s/25s: against a local engine they never mattered, and against a remote one the timeout *is* the experience.
* **Fix: a speech server that hangs on one endpoint hid the one that worked.** The dialect search shared a single deadline, so the first candidate could spend all of it and the other two failed instantly on an expired context — every utterance, forever. Each candidate now gets its own share of the time.
* **A remote engine decodes the way the local one does.** Two of the options localcode passes to an engine it starts cannot reach a server someone else started, so they are handled from this side: every whisper.cpp-shaped request carries `temperature_inc=0.2` (whisper.cpp's own default), which overrides a remote server started with `--no-fallback` — the flag that drops exactly the segments fast speech produces — and timestamps are stripped from the answer in both shapes whisper emits them, so a server configured to include them cannot put them in the prompt box. `threads` stays the remote machine's own business.
* **The dialect search no longer runs for an engine localcode started itself.** It is whisper.cpp, because this is the code that spawned it. The comment had said so for a while; the code was still sending every local session's first utterance to `/v1/audio/transcriptions` to find out.

## v0.43.0

* **Fix: a turn with a local model stopped mid-task, and one more prompt carried on.** A reply that asks for tools is answered by running them; the reason the server gave for stopping is no longer the gate. Local servers do not agree on that reason — several report `finish_reason: "stop"` on a reply that carries tool calls, and some close the stream without sending one at all — and taking either at face value ended the turn with the calls sitting in the transcript unrun. From the outside the model announced what it was about to do and then stopped for no visible reason, and typing "carry on" made it pick up again. A tool call that arrives with no id (which the real API always sends and several local servers do not) now gets one rather than being silently dropped. A reply cut off by `max_tokens` is still the exception: it stops mid-write, so its last tool call has truncated arguments and is not run.
* **Every session box carries a light, grey when idle.** The left panel drew a dot only for a session that was working or had an unread reply, so a row with nothing on it could mean "idle" or "this panel does not draw lights". Grey and steady for idle, blinking green for a turn in progress, steady green for a reply that arrived while you were elsewhere.
* **Drag session boxes up and down the panel.** Newest-first is only a starting arrangement: it sinks the conversation you have lived in all week below every throwaway one started since. The order is saved on the daemon (`POST /api/sessions/order`, in each session's metadata file), so it survives a restart and is the same in every client. A session created after you arrange the panel still appears at the top.
* **The speech engine's address and port are two boxes in the settings window, and the engine's API is a dropdown.** A single address field invited "192.168.1.50" with no port and nothing to say one was wanted. `whisper_api` (`openai` / `whispercpp` / `whisperx`) is now settable and saved there too — discovery is right for almost everything, and cannot work against a server that answers every path. A remote engine is not a different feature: same grey-then-committed text, same pause detection, same errors, only a different machine doing the transcription.
* **Fix: dictation lost fast speech.** Two causes, both fixed. The 48kHz-to-16kHz conversion kept every third sample and discarded the rest, which does not remove the energy above 8kHz — it folds it back into the middle of the speech band as noise, and fast speech puts more energy up there (sibilants and plosives, closer together). It now low-passes before decimating, and handles a non-integer rate ratio such as a 44.1kHz device properly. Separately, the engine was started with `--no-fallback`, which drops any segment whose decode looks unconfident rather than retrying it — words running together is exactly what fails that check, so talking quickly could produce no text at all. Silence is still handled here: audio is only sent once the microphone has heard speech, and whisper's non-speech annotations are stripped from the reply.
* **`~/.claude/CLAUDE.md` is loaded, and project rules follow the session's workspace.** The global Claude Code file used to be a fallback reached only when `~/.localcode/AGENTS.md` did not exist, so anyone who had both silently lost one; both are read now. Project rules were worse off: they were read once at startup from the directory the daemon happened to be launched in, which for a desktop build opened from Finder or the Start Menu is not a project at all — so no `AGENTS.md`/`CLAUDE.md` was ever found, whatever workspace was open. They are now resolved per session from that session's own workspace and re-read each turn, so two sessions in two projects get their own rules and editing the file takes effect on the next message.
* **The desktop window has no title bar on macOS.** The bar is drawn transparent over the window's own background with the title hidden, so the app is one surface from the top down and the traffic lights float on it. The bar stays present, which is what keeps the window draggable and closable. Windows keeps its caption: removing it there means answering `WM_NCCALCSIZE` and `WM_NCHITTEST` by hand and drawing the buttons in the page, and that cannot be verified from the machine this was written on.

## v0.42.1

* **Prompt recall belongs to the conversation now, and survives leaving it.** Up/Down history lived in the per-session state a switch wipes, and nothing ever refilled it: opening another session and coming back left Up recalling nothing, and the prompts of the session you had been in were gone. Each session now keeps its own list, and it is also filled from the transcript the daemon replays when a session opens — so reopening a session, reloading the page, or attaching the TUI to an existing session recalls what was asked in it before, including prompts sent from another client. Still in memory only; the replayed transcript is the record. Capped at 200 entries per session.
* **Fix: the second Up in a row did nothing in the Web UI.** Recall parks the caret at the end of the text it inserts, and Up only recalled with the caret at offset 0, so history was one entry deep unless the caret was moved back by hand between presses. A walk already under way now continues wherever the caret is — the behavior the TUI has always had. Editing what was recalled ends the walk, so the next Up starts again from the newest entry instead of walking over an edit.

## v0.42.0

* **Fix: the light under the prompt could sit solid through a whole turn.** It read this client's own belief about whether it was waiting, while the light on the session's row in the left panel reads the daemon's busy flag — so anything that left the first false mid-turn showed one light blinking and the other steady about the same turn. A reload, a switch away and back, or a turn started from another client (the TUI, a second tab) all did it. Both lights now report the same thing, and the stop button is offered — and works — for any turn the daemon says is running, whoever started it.
* **Fix: a prompt did not appear until the model started work on it.** The user line was drawn only from the daemon's `message.user` event, which is written when the model is actually handed the text — after the hooks, the delegation decision and the first request. On a slow or remote model that is seconds of a screen that does not change, which reads as an Enter that never registered. The prompt is now echoed the instant it is submitted, dimmed, and the daemon's own line replaces it when it arrives: one entry per message, and a reloaded session still shows exactly what the live one did. Same in the TUI and the Web UI/desktop window.
* **Fix: the folder button beside the workspace opened nothing on Windows.** Two causes, both invisible from macOS. The window was being started hidden — the helper that keeps console children from flashing a black box also sets `SW_HIDE`, and Windows applies that to the first window a GUI child creates, which for `explorer.exe` is the folder window itself. And a workspace path written with forward slashes (`C:/Users/me/proj`), which every other part of localcode accepts, is silently ignored by Explorer, which opens the default Documents window instead. The path is now normalized to the OS's own form and made absolute first, and the three platforms have one implementation each: Explorer without the hide flag on Windows, Finder brought to the front (`activate`, the same fix the folder picker needed) on macOS, `xdg-open` elsewhere.

## v0.41.3

* **`dictation probe` discovers a WPAD proxy.** Windows has one proxy mechanism that leaves no URL anywhere localcode can read: "automatically detect settings", on by default, where the browser asks DNS for a host literally named `wpad` and fetches its `wpad.dat`. A machine can be proxying every browser request while the fixed proxy, the environment and `AutoConfigURL` are all empty — which is exactly the shape the reporting laptop turned out to have. When nothing else is configured, the probe now asks DNS the way the browser does, reads the script it finds, and tries the proxies named in it. An answer that is not a PAC script (a stray web server's error page on the `wpad` name) is ignored rather than mined for proxies.

## v0.41.2

* **`dictation probe` reads the proxy auto-config script and tries the proxies it names.** v0.41.1 read the registry's fixed proxy, and the machine that prompted all of this has none: like most corporate Windows setups it uses a PAC script (`AutoConfigURL`), which the browser evaluates per URL and which explains "the browser works and nothing else does" while the probe still said `proxy: none`. localcode cannot run the script — it is JavaScript — but it can pull the `PROXY host:port` entries out of it and try each one against the speech server. When one answers, the summary names it and gives the exact PowerShell lines to set `HTTPS_PROXY`/`HTTP_PROXY` to it, which dictation then uses (v0.41.1 reads those fresh per request, so it takes effect without a restart).

## v0.41.1

* **Dictation traffic uses the Windows system proxy.** This is the answer to a contradiction the probe surfaced: an analysis made through a browser said the speech server answered `GET /` with JSON, and localcode's own probe said every byte sent — HTTP or TLS — had the connection reset. Both were true, about two different network paths. On a corporate laptop the browser goes through the IT-configured proxy in the Windows registry, which Go does not read; localcode connected directly, into whatever middlebox resets unproxied traffic. Dictation requests now use the `HTTP_PROXY`/`HTTPS_PROXY` environment when set (read fresh per request, not cached at startup, so exporting the variable after the fact works) and otherwise the same registry setting every browser on the machine uses, honouring `ProxyOverride`. Loopback is never proxied, whatever the registry says — the local whisper engine lives at `127.0.0.1`, and routing it to a corporate gateway would break local dictation on every proxied laptop at once.
* **`dictation probe` reports which proxy it is using** — environment, Windows settings, or none — because that is the invisible difference between the probe and the browser on the same machine. When everything is reset and no proxy is configured anywhere, the summary now says what that failure is and what to check.

## v0.41.0

* **Fix: an `https://` speech server address had its scheme thrown away.** `whisper_url` was normalized to a bare `host:port` and every request hardcoded `http://`, so an HTTPS server could not be reached at all — and the way that fails is the worst kind: a TLS port answers a plaintext request by closing the connection, with no status and no message. Identical, from this side, to a server refusing the request. https is carried through now.
* **`localcode dictation probe` identifies a port that speaks TLS.** When nothing gets through over plain HTTP it attempts a TLS handshake, and if that succeeds it says so and names the change to make. That turns the one failure with no evidence in it into a line of instruction. The certificate is not verified: the question is which protocol the port speaks, not whether to trust it, and refusing to answer over a self-signed certificate would withhold the fact being asked for.

## v0.40.3

* **Fix: a word localcode did not understand started the agent instead of saying so.** `flag.Parse` ignores leftover arguments, so `localcode dictaton probe` — a typo, or any subcommand the installed build is too old to have — brought up the TUI exactly as if nothing had been typed. Someone waiting for a command's output got a chat prompt and no explanation. An unrecognised command is now refused, named, and answered with the list of the ones that exist.

## v0.40.2

* **New: `localcode dictation probe`.** It asks the configured remote speech server what it actually answers, one endpoint at a time, and prints every reply. This exists because the failure it diagnoses tells you nothing on its own: a server that resets the connection produces "an existing connection was forcibly closed by the remote host" with no status and no body, all three candidate endpoints then fail identically, and the transcript gets one line naming only the first. The probe asks the questions separately — does TCP connect, does a plain `GET` work, what does each upload endpoint say — and the distinction between the second and third is the one that matters: if `GET` works and every upload is reset, the address and the endpoint list are fine and something is dropping the audio itself, which is a different thing to go and look at.

## v0.40.1

Correcting v0.40.0's dictation fix, which had a bug of its own.

* **Fix: a connection reset settled the protocol search on the wrong endpoint.** v0.40.0 learned three server dialects and picked whichever answered, treating anything that was not a 404 or a 405 as an answer. A request that got no HTTP response at all — the server closing the connection mid-upload, which is what it does when it means to reject a request and does not wait to read the body — is not an answer, and it is not evidence about which endpoint exists. It settled the search anyway, so every later utterance went back to a path that was never going to reply, and the endpoint that does work went untried. A failure with no response now neither settles the choice nor ends the search.
* **Fix: an unreachable server was reported as one missing the endpoints.** Two different problems, and naming the wrong one sends you to look in the wrong place. It also leaves the dialect unsettled, so a network that dropped for a second does not disable dictation for the rest of the run.
* **Transcription requests now ask before sending the audio** (`Expect: 100-continue`). A server that means to reject the request answers as soon as it has the headers and closes the connection without draining the body, which arrives here as a connection reset with no status and no message. With this the rejection comes back as the status it really is.
* **New: the OpenAI `model` field is sent when `whisper_model` is set.** Some servers imitating that API require it. Sent only when configured, since a server hosting one model rejects a name it does not recognise.

## v0.40.0

* **Fix: dictation against a remote server could be completely silent.** localcode spawns whisper.cpp locally, so the only transcription endpoint it knew was whisper.cpp's — `POST /inference`, audio in a form field called `file`. Pointing `whisper_url` at another machine kept using exactly that, and a remote server is precisely where it is likely to be something else. The report was a WhisperX ASR server, which serves `/asr` and `/v1/audio/transcriptions` and answers `/inference` with 404: the microphone on, audio going out every 900ms, every request refused, and nothing on screen. Indistinguishable from a broken microphone. Three dialects are known now — OpenAI-compatible, whisper.cpp, WhisperX — differing in the path, the name of the file field, and which extra fields are accepted. The first utterance tries each and remembers which answered, so discovery costs two extra requests once per engine. Only a 404 or a 405 moves on; a 400 or a 422 is the endpoint existing and disliking the request, which is a real answer and must not become three confusing ones. `whisper_api` pins the choice. Replies are read for the words wherever they are (`text`, `transcription`, or a list of segments), since a transcript under a key nobody reads is indistinguishable from silence.
* **Fix: a failed transcription said nothing at all.** A failed partial was dropped because the next one is a second away covering the same audio; a failed final fell back to the last good partial because an imperfect transcript beats losing the sentence. Both are right on their own, and together they added up to dictation that could not fail out loud. The fallbacks stay — grey text is still not replaced mid-sentence — but the reason is now reported once, in the transcript.
* **The session light in the left panel says whether there is something to read.** Green rather than blue, matching the status light under the prompt, which has always been green for "connected and working". Blinking means the model is working; **steady** means it finished while you were somewhere else and the reply is waiting. Opening the session clears it. A turn that finishes in the session already on screen never sets it, since you watched the reply arrive. The steady state is what was missing: a turn finishing elsewhere used to just stop blinking, which is what the list shows for a session that has done nothing all day.

## v0.39.0

The workspace is per session now, and `os.Chdir` is gone.

* **New: each session has its own working directory.** It used to be the process's own — one `os.Chdir` for the whole daemon — and every awkward part of the workspace followed from that. A change had to be refused while a turn ran in *any* session, including one nobody was watching and one parked forever on an unanswered permission request, which is what "I often just can't change the workspace" was. Two clients on one daemon could not work in two projects, because selecting a session in one moved the other's ground. And reopening yesterday's session put its files wherever the daemon happened to be started today. Each turn now carries its session's directory on the context: `read_file`/`write_file`/`edit` join relative paths onto it, `glob` and `grep` search inside it, and `bash` runs in it. Nothing calls `os.Chdir`; the process's own directory is left where localcode was started and remains the fallback when nothing else is set, so every existing caller behaves as before.
* **A turn in another session no longer blocks a workspace switch.** This session's own turn still does: its tool call, mid-execution, would otherwise find the ground moved under it. That is a real race rather than an artifact of shared state, and it is one the person asking can see and wait out.
* **Searches answer in the terms they were asked in.** A relative pattern gets relative results, so a `grep` no longer prints the whole of `C:\work\localcode-main` in front of every line, and a path it reports can be handed straight back to `read_file`.
* **Changed: `POST /api/workspace` with an unknown session id is now 404,** where it used to answer 200. That was right when the directory was process-wide: it had already moved by the time the session was looked up, so failing would have reported a switch that did happen as an error. The session is what moves now, so there is nothing that succeeded. Omitting the session id sets the daemon's default — what a new session starts in — which is the only daemon-wide meaning the workspace still has.

## v0.38.0

Stop guessing what the server can take, and say so when a limit bites.

* **New: the context window is read from the server, not guessed from the model's name.** For a local server the name cannot answer the question even in principle: it serves whatever was loaded, under whatever name the file happened to have, and it is nearly always started with a *smaller* window than the model supports, because the window is what costs VRAM. A model capable of 128k routinely runs at 8k on a laptop, and that setup was being handed 128000 for the number that keeps every request inside the limit. `GET /v1/models` supplies it now, and `/props` for llama.cpp, which does not put it there. All five spellings the various servers use are read (`max_model_len`, `max_context_length`, `loaded_context_length`, `context_length`, `n_ctx`); where a server reports both a loaded size and the model's maximum, the loaded one wins, because that is what a request has to fit inside. An explicit `context_window` in config still wins over all of it, and anything that does not answer falls back to the name guess exactly as before. Asked once per provider and model, then remembered.
* **Fix: a reply cut off by `max_tokens` said nothing about it.** The providers report it, and it was dropped, so the text simply stopped, usually mid-sentence and often mid-function, with nothing to distinguish it from a model that had finished. The default cap is 4096, which makes this routine rather than exotic; unexplained, the reasonable conclusion is that the model is broken rather than that a number needs raising. The note names the limit that was actually applied and the profile to raise. Not reported as a failure: the text that did arrive is good.
* **Fix: the folder icon could fail silently on Windows.** `RevealDirectory` forgave every error, not just explorer.exe's habit of exiting 1 when it has in fact opened a window, so the failures that mean no window opened were swallowed too. That is the worst result a button can produce: nothing happens and nothing is said. Only the exit code is forgiven now.

## v0.37.0

Ten things reported from real use. Each was reproduced against the code before it was touched; one of the ten turned out to already work, and the change there is to say so on screen.

* **Fix: Esc did nothing while a bash command was running.** `exec.CommandContext` kills the process it started and nothing else, and the tool call does not return until every holder of the output pipe lets go of it — so one backgrounded child kept the turn blocked for that child's whole lifetime. Measured before the fix: cancelling `sleep 30 & sleep 30` returned after 30.0s, with the shell itself already reported as killed half a second in. The command now runs in a process group of its own and the whole group is killed, with a one-second backstop for anything the kill does not reach. A cancel also stops the remaining tools in a multi-tool step instead of running them anyway.
* **Fix: a turn could fail with "maximum context length" while the meter read half full.** What overflowed was not the history — it was the history *plus the output the request reserved room for*. A `max_tokens` of 64000 against a 131072-token window refuses every turn from 67k of history onwards, and automatic compaction never fires because it watches a number that says 53%. Requests are now sized against what is left of the window, and a request refused anyway is recovered from rather than ending the turn: the conversation is summarized and the turn retried, once, with a line in the transcript saying so.
* **Fix: a tool result could overflow the window on its own, and nothing downstream could help.** `read_file` on a large file put the whole file into the conversation, and `bash` returns whatever the command printed, so one `cat` of a log could exceed the entire context window inside a single message — the one shape no recovery can fix, since summarizing sends that message again and dropping older messages cannot drop the one that just arrived. A tool result is now capped at a quarter of the window, keeping the start and the end and saying in the middle what it left out, so the model knows to read the file in ranges. Applied to what is stored as well as what is sent, so the transcript, the event log and the model all agree.
* **Fix: a second overflow after a successful summary ended the session.** The recovery was one attempt, so the next message failed the same way and every one after it. Summarizing twice is the wrong answer — if the summary did not fit, length is not the problem — so the second attempt stops negotiating and forces the history to fit: it drops from the front, and cuts into the remaining messages if dropping is not enough. Unlike summarizing, it cannot fail. The size it aims for is taken from the conversation's own measured size, not from the window, because the character-count estimate runs about 4x low on Korean and Japanese — a history the server calls 90k measures 25k here, so a budget taken from the window alone would decide the request already fits, cut nothing, and lose the turn on exactly the conversations this exists for.
* **Fix: `/compact` could still fail for being too long — the one failure it cannot have,** since being too long is why anyone runs it. It sized its own request from the character estimate and sent it once, so when the server disagreed the answer was "compaction failed: ... maximum context length" and the session had nothing left to try. It now shrinks and re-sends, each attempt aiming at two thirds of what the conversation actually measures, so it converges on a size the server accepts instead of arguing with it. The same shrinking backs the turn loop, which no longer stops after a fixed two attempts. On a session where the server counted 10x what this side estimated, the turn found its way through in nine requests instead of dying on the second.
* **Fix: the recovery above still looked like a failure.** The loop handles the overflow and keeps going, but the notice it writes travels as an error event, and both clients treat any error event as the end of the turn — the activity light went out and a red failure appeared over a session that was still working and about to answer. A handled condition is a note in the transcript now, and the turn carries on visibly. An error nobody handled still stops the turn and still shows red.
* **Fix: a slash command typed while a turn was running did nothing at all in the Web UI** — no request, nothing queued, no message, the text still sitting in the box. It cannot be handed to the running turn (mid-turn text goes straight to the model, so `/compact` would arrive as four words of chat), so it is refused out loud now, the way the TUI has always done it.
* **Fix: `/compact` failed in exactly the situation it exists for.** It summarized by sending the whole conversation — the one thing already known not to fit — so an overflowing session answered "compaction failed: ... maximum context length is N tokens". Automatic compaction failed the same way, silently. The summarization request is now trimmed to fit, and says in the prompt what had to be left out.
* **Fix: the context meter read 5x low on every million-token Claude model.** Opus 5, Opus 4.8/4.7/4.6, Sonnet 5, and Sonnet 4.6 all have a 1M-token window; the lookup matched them on the family name and reported 200k. Automatic compaction watches that number, so a conversation was being summarized a fifth of the way in, over and over, with the real limit nowhere in sight.
* **Fix: `context_window` only reached one of the three things that read it.** The meter and the 80% compaction trigger still guessed from the model name while only the request sizing read the setting, so configuring it fixed the request and left the meter reporting a window that wasn't there. One resolution now feeds all three.
* **New: `context_window` on a model profile.** Local servers host anything under any name, and the guess for an unrecognised one is 128k. Guessing high is the harmful direction, since this number is what keeps a request inside the limit.
* **Fix: coming back to a conversation showed the end of the last answer and nothing above it.** The transcript is built from streamed text fragments — one per few characters — and the replay window is counted in events, so a single long reply filled it. Replies that have already finished are now replayed whole instead of fragment by fragment (the log has both), which is both the fix and considerably less work for the browser.
* **Fix: dictation stopped mid-sentence.** Three causes: any single failed chunk switched the microphone off, a long transcription made the session look abandoned so the daemon closed it underneath the microphone, and audio queued behind a slow request went one chunk per round trip and fell further behind the longer it ran. A hiccup is now retried with the same audio, a session closed by the daemon is reopened and dictation carries on, and a backlog goes as a single request.
* **Fix: the workspace path could only be picked, not typed.** Clicking the workspace went straight to the OS folder picker wherever there was one — so the desktop build, the only build with a picker, was the only build with no way to paste a path. It opens a box now, with Browse beside it.
* **New: a folder icon beside the workspace** opens that directory in a Finder/Explorer window. Offered only where the daemon is on the machine with the screen, same rule as the folder picker.
* **Fix: "a turn is in progress" with no way to find it.** The working directory is one process-wide thing, so a turn in *any* session refuses a workspace change — including one nobody is watching, and including one parked forever on an unanswered permission request. The refusal now names those sessions and offers to stop them and try again.
* **New: background tasks can be watched.** A task reported three words about itself — its agent, its id, and "running" — and nothing else, ever, because its own conversation is a session nothing listed and nothing opened. The panel now says which tool it is in, and clicking it opens its transcript live, with a stop button.
* **Forking already did the right thing, and now says so.** The new session is the copy, named "fork of X", and the original is untouched — but a fork is a verbatim copy, so the two transcripts read identically and neither said which was which. The fork's transcript now opens with a line naming what it was forked from.

## v0.36.1

**Correcting a claim v0.36.0 made about itself.**

- **The WebView2 signature check shipped in v0.36.0 did not work, and would have stopped the Windows installer from being built at all** on any machine that had the checking tool installed. The bootstrapper Microsoft serves carries two signatures — the real one, and a self-signed internal certificate Microsoft leaves attached — and validating the chain also needs Microsoft's code-signing roots, which a Mac does not have. A blanket check therefore rejects a perfectly good file. It was written that way, and it was never exercised, because the tool was not installed on the machine that cut the release: the build printed its "not checked" warning and carried on. So v0.36.0's note that the signature is verified was not true of the release itself.
- **What is checked now, and what is not.** The bootstrapper's bytes are confirmed to match the digest inside its own signature, and a signer is confirmed to be Microsoft Corporation. Verified both ways: it passes on the real file, and altering a single byte is caught. That is not full trust-chain validation and is no longer described as though it were — it is HTTPS from Microsoft plus proof the file has not been altered since Microsoft signed it.

## v0.36.0

The 29 minor review findings, all checked. 24 fixed, 2 already covered by earlier releases, 3 left alone on purpose.

- **Fix: the context meter over-reported by about 60% on Claude 3.x models**, and automatic compaction fires off that number, so conversations were being summarized far earlier than they needed to be. Those model IDs put the generation before the family name, which no lookup matched.
- **Fix: when the model asked for several tools at once, they ran in a random order.** Often the order is the point: read a file, then edit what was read.
- **Fix: a background task's output could be fetched for any session by id**, and was labelled a task either way.
- **Fix: a background task started against a session that does not exist left an invisible session behind**, once per attempt.
- **Fix: stopping a background task reported it as failed**, with an internal error attached, rather than as cancelled. Each task also leaked a small amount of memory for the life of the daemon.
- **Fix: deleting a session left anyone reading it waiting on a stream that would never end.**
- **Fix: an interrupted `dictation install` left an engine that was permanently half-installed** — it satisfied every "is it there?" check, so re-running install did nothing and the only way out was deleting files by hand. Interrupted runs also stranded 190-400MB of temp files that nothing ever cleaned up.
- **Fix: dictation could report "no speech recognizer" on a machine where it would have worked**, when the engine path came from config rather than the default location.
- **Fix: `!` commands inside a custom slash command had no time limit**, so one that never returned held the turn open with no way to stop it.
- **Fix: Esc did nothing in the TUI whenever it had lost track of the turn** — after reattaching to a session mid-reply, or when another client was driving it. Output streamed past and the key was inert.
- **Fix: tool rows in the Web UI kept spinning forever after a turn was cancelled.**
- **Fix: `localcode mcp` could leak a server process** when two tool calls reconnected to it at the same time.
- **Fix: an AWS SSO registration's expiry was assumed rather than read**, so a shorter one failed opaquely at refresh instead of prompting a fresh login.
- **Fix: the WebView2 installer bundled into the Windows MSI had no integrity check**, alone among everything this project downloads, and it is the one that runs elevated on someone else's machine. A signature check was added at build time — see v0.36.1, where it turned out not to work and was corrected.
- **Fix: building the Windows packages could delete the MSI just built.**
- **Fix: the whisper build workflow accepted any git ref**, despite its own comment saying it built a pinned upstream tag — a dispatch could put an arbitrary build behind the trusted name that `localcode dictation` later runs.
- Plus: a data race in the speech engine's log, a port check that could bless someone else's server, a wrong status code on an expired dictation session, an API client method that could never have worked, and event-recording failures that were silently discarded.

**Three findings were left alone on purpose**, each recorded with its reason. The largest is that file tools follow symlinks and match permission rules against the path as written, so an allow rule meant to cover the workspace can be satisfied by a path leading out of it. Confining the tools to the workspace root is a behaviour change rather than a fix — some setups read outside it deliberately — so it belongs in [IMPROVEMENTS.md](IMPROVEMENTS.md) as a decision to make, not a patch to slip into a release.

## v0.35.0

The last of the major review findings. Fourteen items, each checked against the code first; two came back different from the report.

- **Fix: `DICTATION=0` was ignored when the Windows installer asked for admin rights**, so the ~200MB speech model was downloaded anyway, with no progress shown because that step runs elevated. Windows Installer drops a command-line setting before the elevated half of an install unless it is explicitly listed as safe to pass through, and it was not. The build now checks for this specifically; written the obvious way, the check would have passed while the switch stayed broken.
- **Fix: switching workspace could let a turn write into the old directory.** The check that no turn was running and the directory change itself were two separate moments, and a turn starting in between ran its first relative-path write against the new directory — a file written into the wrong repository, reported nowhere. Forking and deleting a session had the same shape. Each now completes with turns held off.
- **Fix: two clicks on the microphone opened two microphones.** The guard against a second start ran before the value it checks was set, so the second click orphaned the first recording: the browser's recording indicator stayed lit after dictation was switched off, and the microphone was held until the tab closed.
- **Fix: text typed just after stopping dictation was discarded.** The final transcription arrives after the prompt box is yours again, and it was writing back the box as it stood when dictation started.
- **Fix: a second dictation configuration killed the engine the first was using**, aborting a transcription in progress with nothing on screen to say so. Asking for the default number of threads and asking for that same number explicitly also counted as different configurations, so those two took turns restarting each other.
- **Fix: a prompt sent at the moment a turn ended could sit unsent in the Web UI** — the same fault fixed in the TUI in v0.33.4, and the same one-retry answer.
- **Fix: `localcode mcp get` printed environment variable values**, so a server added with an API token in its environment leaked it into the terminal and into any pasted bug report. Names only now, matching how headers were already handled.
- **Fix: token counts were lost with some local model servers.** vLLM and several OpenAI-compatible proxies report usage alongside the last piece of the reply rather than on their own; only the latter was read, so the context meter never moved.
- **Fix: dictation sessions had no limit.** Capped at sixteen.
- **Fix: a failed delegation left the conversation in a different shape after a restart** than it had while running. The failure is recorded as the reply now.
- **Fix: answering a permission request that nothing was waiting on reported success.** It returns "not pending" instead, so a client cannot go on believing it unblocked a turn it did not.

**Two review claims changed on inspection.** One finding was no longer a bug — an earlier fix had already covered it. And the fix the report proposed for the installer setting cannot be applied as described: it makes the installer build fail, so the value is edited into the package after the build instead. One finding is deliberately not fixed: permission requests are answerable from any session, which is a boundary the daemon does not draw anywhere, having no authentication at all.

## v0.34.0

Four findings about stored data and one about a credential. Each was reproduced before it was fixed, and two came back different from the review.

- **Fix: one large tool result could corrupt a session's log at the next restart.** The log was read back with a reader that has a maximum line length, and nothing truncates tool output, so a single `cat` of a large file writes a longer line — at which point reading stops in a way indistinguishable from reaching the end of the file. Measured on a four-event log: no error reported, one event restored, and the next message written after the restart was given a sequence number the file already contained. Two events sharing a number breaks reconnect-and-replay for that session permanently, which shows up as a client silently missing part of a conversation. A partly written final line, which is what an interrupted write leaves behind, is still dropped; everything before it is now kept.
- **Fix: events could be written to disk out of order.** The sequence number was assigned under a lock and the write happened after it was released, so two events could reach the file in the opposite order — 200 concurrent writes put about 55 lines out of sequence. A background task writing its status into the session that spawned it, while that session is streaming a reply, is enough to trigger it. Restoring reads the file in file order, so the conversation came back unsorted. Measured cost of the fix: half a microsecond per event.
- **Fix: an MCP auth token could be handed to a different server.** Configured headers are attached to every hop, which happens after Go has decided whether a redirect crosses to another host — so a server answering "moved to `https://elsewhere/`" (or anyone able to answer for it) received the bearer token. Confirmed against two real servers with an ordinary client beside it for comparison: the ordinary client sent nothing, this one sent the token. Credentials are now withheld once a redirect leaves the configured host; a redirect that stays on it still carries them.
- **Fix: JSON request bodies had no size limit.** One megabyte now, on all fourteen endpoints. Dictation and file upload already capped theirs. This matters because the daemon can be told to listen on an address other than loopback.

**Two review claims did not survive checking.** A racing write was said to be able to land in a *different* session's log through descriptor reuse; it cannot, and 200 rounds of exactly that race produced none — what it can lose is one line of a log being deleted anyway. And the log-truncation finding was understated rather than overstated: the reused sequence numbers were not in the report.

## v0.33.4

Six findings from the code review, each re-checked against the code before it was fixed. One of the six turned out not to be what the review said; see the note at the end.

- **Fix: a session that had ever approved a command could not be typed in after reopening it in the TUI.** Both halves of a permission are in the session log and the TUI replays that log from the start, but it had no handler for the resolution — so every request ever answered came back as a live modal, and a pending request refuses every message. The only way to type was to answer a question from days ago. It is also cleared now when another client answers, which previously left the box on screen until a key was pressed.
- **Fix: a deny rule was defeated by quoting the command.** Matching is a glob against text that still carries its quotes, while the shell strips them before deciding what to run — so `curl x`, `"curl" x`, `cu''rl x` and `c\url x` are one command in four spellings and a rule `curl *` recognised one. Usually that weakened a deny to a prompt; **with `skip_permissions` on it became an unprompted allow**, against the setting's own promise that explicit denials still deny. Each command is now matched as written and unquoted, and the stricter answer wins: a deny needs either reading, an allow needs both, so this can only tighten what was permitted.
- **Fix: a background task that needed permission waited forever.** Nothing streams a task's own log, so the request was written where it could not be seen or answered, and the task held one of the concurrency slots indefinitely with "1 background task" as the only symptom. The request now also appears in the conversation that spawned the task, marked with which task it came from, and answering it there releases the task.
- **New: `/tasks cancel <id>`.** Stops a background task. The endpoint existed; nothing in either client called it.
- **Fix: one stuck speech engine froze dictation for every client.** Committing an utterance waits on the engine for up to a minute while holding the session lock, and the reaper checked every session's idle time while holding the manager lock — so one wedged engine blocked new dictations, audio from every other client, and even switching the microphone off. Idle time is read without that lock now.
- **Fix: answering a permission in the Web UI could leave the prompt box disabled.** The unlock waited for the resolution to come back over the event stream; if that stream had quietly died, the click closed the modal, the turn proceeded, and the box stayed disabled reading "Resolve the permission request above" with nothing on screen to resolve.
- **Fix: a message sent at the moment a turn ended could sit unsent.** That case was answered with the same "already processing a message" the ordinary busy path uses, so the TUI queued the message and waited for a turn end that had already happened. It now retries, which is what the situation actually calls for: nothing is running.

**On the review itself.** One claim did not survive checking: a background task's permission hang was reported as having no escape short of restarting the daemon, but the cancel route, the manager method and the client method all existed, and cancelling did release the call. What was missing was any UI calling it. A second was overstated (only committing an utterance blocks, not every partial transcription). The remaining findings in that document have not had the same treatment and are leads, not confirmed defects.

## v0.33.3

**Contains a security fix and two fixes for faults that a restart did not clear. Upgrade.**

- **Fix: a keystroke could approve a command you never saw.** While a permission request was pending, `y`, `n`, `s` and `a` were read as the answer wherever they were typed — the textarea kept focus, and the request appeared below the prompt box rather than over it. Typing "yes, use the second approach" while a turn ran had its first `y` taken as allow, approving a command that had not been read; `s` granted it for the rest of the session and `a` wrote a permanent allow rule into config.json. A bare letter now answers only when the prompt box is empty and the request has been on screen for 750ms, and the box says why the keys are inert when they are.
- **Fix: one large tool output wedged the TUI until it was reinstalled.** The event stream was read with a scanner capped at 1MB, and nothing truncates tool output — so a single `cat` of a big file ended the stream in a way indistinguishable from a clean disconnect. The TUI reconnected a second later, the daemon replayed the same event, and it failed again, once a second, permanently. Restarting did not help: resume starts from the beginning and meets the same event. The Web UI was unaffected, so it looked like "the TUI hangs on big output". There is no line length worth choosing here, and the cap is gone.
- **Fix: switching sessions with a permission request open broke every workspace change.** Closing the request by hand reached past the object owning its state, so the request was never answered and that turn blocked on it forever, with no timeout. A turn that never ends is counted as running daemon wide, so from then on every workspace switch returned 409 — and since selecting a session also sets the workspace, the error appeared on every click in the session list. Only restarting the daemon cleared it. The same reach-past also left Escape silently not cancelling turns and Tab silently not cycling agents.
- **Fix: `workflow_dispatch` interpolated its input into a shell line.** The version input was substituted textually before bash parsed the line, in the workflow that builds the released `localcode-gui.exe`. It is read from the environment now, and the job asks for read-only repository permissions.
- **New: a settings window, on the ⚙ button under the prompt box.** Microphone, dictation language, and the address of a speech engine elsewhere. The window says which settings belong to this browser and which to the daemon, since they do not behave alike: a microphone choice cannot travel (the daemon never sees audio hardware, only the audio a page sends it), while the language and engine are shared by every client and saved to config.json.
- **New: dictation can use a whisper server on another machine.** `whisper_url` in the `dictation` block, or the settings window. A laptop with no GPU pointed at a workstation with one is the case for it. Nothing is installed or run locally when it is set, and the address is checked when dictation starts so a wrong one fails then rather than as silence the first time someone speaks. Note the tradeoff, which is stated in the panel, in USAGE and in `dictation status`: recorded audio then leaves the machine, over plain HTTP, to a server with no authentication.
- **New: the session list shows which sessions have a turn running.** An activity light per session, live. The status line under the prompt only ever spoke for the conversation on screen, so a turn stuck in another session was invisible.
- **Opening a long session is no longer slow.** A session opens at its end — the last ~400 events, cut back to a turn boundary so the transcript never starts mid tool call — instead of replaying the whole log. Measured on a 7,680-event session: 1.63MB and 751ms of client work before, 0.08MB and 4ms after, and now independent of session length. The cost was the client rendering a transcript nobody was looking at. Scrolling back further is not implemented: the start of a very long conversation is still only in its `.jsonl`.
- **The 409 on a workspace switch names the sessions holding it**, and says that a session waiting on a permission request stays busy until it is answered.

## v0.33.2

**Security fix. Upgrade.**

- **Fix: an allowed command could carry an arbitrary second command past the permission check.** The bash line is split into segments so that each one has to earn "allow" on its own — but the splitter treated a backslash-escaped quote as opening a quoted region, and bash does not. So `git status \" && rm -rf ~` came out as a single segment, matched the built-in `git *` allow rule, and ran with no prompt, while bash executed the `rm`. Any allowed prefix was a launch point for anything appended to it: the exact attack segment splitting exists to stop, and reachable by the model or by a prompt-injection payload in a file it reads. Backslash escaping now follows bash — outside quotes a `\` makes the next character literal, so it can neither open a quote nor act as a separator.
- **Fix: a session could break permanently and stay broken.** Bedrock's Converse API rejects both an empty message and two messages of the same role in a row, and conversation history persists — so one request in a bad shape meant every retry after it failed the same way, and restarting did not help. Three paths produced it: a provider error returning before the model's reply was recorded, cancelling a turn before the first token, and compaction (whose summary is a user-role message that the next prompt landed straight after, so *every* successful compaction was followed by a broken turn). Outgoing requests are now normalized — empty messages dropped, consecutive same-role messages merged so both texts still reach the model in order — and the sources are fixed too.
- **Fix: on Bedrock, compaction itself failed.** History routinely ends with a user-role message, since tool results are one, and the compaction instructions were appended straight after it. That is the one call that must not fail, being what rescues a session that has run out of context.

## v0.33.1

Five bugs in the speech engine v0.33.0 shipped. Each was found by review and confirmed with a test written to fail first.

- **Fix: the sentence you just finished could reappear under the one you are saying.** A partial transcription still in flight when the speaker paused landed in the *next* utterance, as grey text. The sequence that triggers it is ordinary — speak, pause, keep speaking. Utterances are now numbered and a late reply that does not match its own is dropped.
- **Fix: an utterance could grow without limit.** Ending one needs silence, and some rooms never provide any: a fan, a conversation at the next desk, a microphone left open. Nothing would ever commit, the buffer grew for as long as the session lived, and every partial re-sent an ever-larger recording, so the work per second rose with the time already spent. Capped at 30 seconds, the window Whisper reads as a unit.
- **Fix: the engine kept running after localcode exited.** It deliberately outlives the last dictation session so that dictating again does not reload the model, but nothing ever shut it down — leaving a few hundred megabytes running that nobody started and would have to find and kill by hand.
- **Fix: a crashed engine looked healthy.** Liveness was read from a field the Go runtime only fills in for a process that has been waited on, which a long-running server never is. A dead engine was handed to the next session and failed every request, and a failure at startup waited the full 60 second timeout instead of reporting what the engine printed on its way out.
- **Fix: dictation deleted words you actually said.** Removing Whisper's non-speech annotations by stripping everything in brackets also stripped real speech: "이 함수(비동기)를 async로 바꿔줘" came out as "이 함수를 async로 바꿔줘", with nothing on screen to show a word had gone. Only known annotations are removed now, plus a reply that is nothing but one bracketed group. A stray annotation is a visible mistake that can be deleted; missing words are not.
- **Fix: the child-process guard test failed for anyone with a git worktree open.** It walked into `.claude/worktrees`, scanned a second copy of the repository, and reported the copy's paths as unchecked.

## v0.33.0

- **Dictation works in every build, not just the desktop one.** The recognizer was linked in through CGo, and the release pipeline cross-compiles every platform from one machine, so the TUI, the headless daemon and the macOS release build had no speech at all. Speech now runs as a child process — [whisper.cpp](https://github.com/ggml-org/whisper.cpp)'s own server binary — which leaves the Go side ordinary Go that compiles everywhere. Dictation stops being a property of how the binary was built and becomes a property of what is installed beside it. Verified end-to-end through the daemon's HTTP API in a pure-Go headless build.
- **Korean transcripts are accurate.** Measured on the same reference audio the old engine was failing: `부모가 저지르는 큰 실수 중 하나는 자기 아이를 다른 집 아이와 비교하는 것이다.` — correct, and correctly spaced. All four reference sentences transcribe. One 6.6s recording takes about 290ms on Apple Silicon. The empty-token fault seen from Whisper earlier was sherpa's text assembly, not Whisper: a different implementation of the same model does not have it.
- **`localcode dictation install` fetches the engine and its model.** ~200MB, both checksum-pinned. On Windows the engine comes from whisper.cpp's own release, so there is no build step and nothing new to maintain; on macOS and Linux upstream publishes no server binary, and install says so and points at the two cmake commands that produce one. `--engine sherpa` still installs the old one.
- **New `dictation` config block.** `engine`, `language`, `whisper_bin`, `whisper_model`, `threads` — all optional, all overrides. A working setup needs none of them, since the engine and model are found where the installer put them. `dictation_model_dir` still points sherpa at its own model.
- **Whisper reads a window at a time, so two things changed in how dictation feels.** Provisional text is a re-reading of the whole utterance about once a second rather than a word appearing at a time, so more of it can be revised before it settles. And since the model has no notion of a speaker stopping, an utterance now ends after about a second of quiet.
- **The sherpa engine is frozen.** It is still selected when it is the one installed, and nothing about it changed beyond the spacing fix below. It is not being developed further.

## v0.32.13

- **Fix: dictated Korean still had no spaces, and this is the actual cause.** v0.32.11 claimed this fixed and it was not. The tokens the model produces carry the spacing; the string sherpa assembles from them does not. Measured on Windows: tokens `["는" " 구" "체" "적인" " 돈을" " 남" "겼" "어" "."]`, text `는구체적인돈을남겼어.`. The model had the sentence and its spacing right, and only the joining step lost it. Text is now rebuilt from the tokens whenever they mark boundaries and the string has none, honouring both the sentencepiece `▁` prefix and a plain leading space. Nothing about the model or its configuration changes. A recognizer that spaced its own text is left alone, and a vocabulary with no boundary marks does not gain a space between every character.
- **Fix: `dictation test` misread its own evidence.** It counted only `▁` as a word boundary, so a model whose tokens plainly carried spaces was reported as "0 start a word", and the reading printed underneath then blamed the vocabulary for a fault that was in the joining. Plain spaces now count. When the text has been rebuilt the report says so and shows what the recognizer returned, so a rebuild can be seen rather than taken on faith.

## v0.32.12

- **Fix: a reply could stop halfway and leave the turn running forever.** Every token of model output is one event, and delivery to a client was best effort with a 64-slot buffer: a client that fell behind for a moment had events dropped and was never told. So it lost the middle of the reply, and then lost the `turn.done` that clears the spinner, with no way to know either had happened. Sixty-four events is well under a second of a local model talking. Dropping cannot simply be removed, since a stalled window must not hold up the model, so a client that misses an event is now told: the stream ends, and the client reconnects and replays what it missed from the log. The buffer is also much larger, so this stays rare rather than routine. Esc kept working throughout, which is what identified it: stop acts on its own HTTP reply, so HTTP was fine and only the event stream was not.
- **The TUI reconnects its event stream.** It had no reconnect at all, so it would have sat on a dead stream. It now resumes from the last event it saw, with no gap and no duplicate.
- **New: `localcode dictation test <recording.wav>`.** A wrong transcript is two faults that need opposite fixes and look identical in the finished sentence: the model mishearing, or the model hearing correctly and the text being assembled wrongly. Only the tokens behind the text separate them. This prints the text, the raw tokens, how many mark the start of a word, how many decoded to nothing, and a reading of what that combination means. `LC_DICTATION_DEBUG=1` reports the same thing for ordinary microphone use, so no recording has to be produced by hand. Desktop build only.

## v0.32.11

- **A transcript line for every tool call, so a long turn shows its work.** Tool activity only ever appeared in the status bar, which names what is running now and clears when it stops, so a turn that spent minutes in tools left nothing on screen either during or after. Each call now gets its own line, written when it starts and completed with a result size or a red failure marker. Click the line for the full arguments and the full output. The TUI writes the same one line entries without the expandable detail.
- **Fix: the tokens per second figure was wrong three separate ways.**
  * It counted the wait before the first token as generation time. On a long prompt, or a local server with a queue in front of you, that is most of the request, and the rate came out a fraction of what the model was doing. The clock now runs from the first token to the last.
  * It reported one model call. A turn that uses tools is several, and the last is routinely a five token "done." that took a moment, so the number leapt between 40 and 3 for no reason visible on screen. It is now totals across the whole turn.
  * It only appeared once a call had finished, so a long generation showed nothing at all. A live estimate now goes out once a second while the model is talking, counted from stream chunks because the real token count arrives only at the end, and marked with `~` until the exact figure replaces it. A reply that arrives in a single chunk reports nothing rather than a made up number: there is no interval to measure across.
- **Messages typed during a turn are delivered to that turn.** They used to sit in the client until the turn was over, so a correction arrived after the model had already finished the thing you were trying to redirect. A prompt sent mid turn now goes straight to the daemon, which hands it to the running turn; the agent loop asks for it at every tool call, so it reaches the model at its next step. Several stack up and arrive in the order typed. It is not an interrupt: a tool already running finishes first. Stop still stops, and discards anything still queued.
- **Fix: dictated Korean had no spaces in it.** The speech model ships a sentencepiece BPE vocabulary (5,000 tokens, 2,352 of them carrying the `▁` that marks the start of a word) and a `bpe.model` beside its weights, but sherpa's modelling unit defaults to `cjkchar`, which joins every token with nothing between them. The `▁` was therefore never acted on and a whole sentence came out unbroken. A model whose archive contains a `bpe.model` is now decoded as BPE; one without keeps sherpa's default. `LC_SHERPA_MODELING_UNIT` overrides either way (`cjkchar` restores the old behaviour exactly), and `LC_SHERPA_DEBUG=1` prints what sherpa loaded.

## v0.32.10

- **Fix: a long turn could stop showing anything, and then stop could not stop it.** The event stream had no heartbeat, so during a long turn — thinking, or a slow tool — nothing at all crossed the connection. Anything in the middle (a proxy, a corporate network appliance, an OS idle timeout) is free to drop an idle connection, and the browser is not always told: the page goes on believing it is connected, no reconnect is attempted, and every event after that is lost. What that looks like is a light blinking forever, no output, and a stop button that appears to do nothing — because the daemon *does* cancel, and it is the reply that never arrives. The stream now writes a comment line every 20 seconds, which is what gives both ends something to notice a dead connection by, and lets the browser's automatic reconnect do its job.
- **Stop now acts on the daemon's answer rather than waiting for an echo.** When the daemon confirms it cancelled the turn, this client stops waiting immediately. The `turn.cancelled` event still writes the transcript line and still tells every other attached client — but pressing stop no longer depends on an event coming back over a stream that may be the thing that is broken.

## v0.32.9

- **A stop button, next to the prompt box, whenever a turn is running.** Esc has always cancelled, but only if the key reaches the page — and when it does not, a long turn has no visible way out at all: a blinking light, no text, and nothing to click. A button cannot be swallowed by a keyboard handler that never runs. The status line also names the tool being waited on (`bash…`) so a slow turn reads as work rather than a hang.

## v0.32.8

- **Fix: `skip_permissions` stopped almost nothing.** Turning "skip all permission prompts" on kept prompting, because a bash command containing a redirect or a substitution was forced back to "ask" without the setting being consulted at all. Every segment of the line resolved to allow, and then one check overrode the lot. `>` matches anywhere in the string and substitutions are in a large share of what an agent writes, so the prompts kept coming for someone who had explicitly asked for none. The checkbox's own promise — "every tool call runs without asking; explicit deny rules still deny" — now holds: deny still denies, and nothing else prompts.
- **Fix: clicking the workspace button twice opened two folder dialogs.** The OS picker is modal to the daemon, not to the window — the request that opens it does not answer until someone picks or cancels, and the page keeps handling clicks meanwhile. A stray second click put a second "Browse for Folder" on top of the first, both had to be answered, and whichever was answered last silently overwrote the other's choice. The button now stays disabled while a dialog is open, and further clicks are dropped.

## v0.32.7

- **Fix: sending a dictated prompt ended in a red error, and lost the end of the sentence.** Enter stops the microphone before it sends, and the stop request was allowed to overtake audio that was still uploading — so the last chunks were dropped on the floor, and one already in flight arrived at a session the daemon had just closed and came back as `no dictation session "d-1"`. Measured against a real recognizer: of five chunks recorded just before the stop, **one was uploaded and four were thrown away**. Stopping now finishes uploading what was recorded before it closes the session, and a request that fails only because the session ended is no longer reported as a failure.

## v0.32.6

- **Fix: dictation could never start.** Clicking the microphone produced `no dictation session "[object Object]"` immediately. The daemon answers "start" with `{"id": "..."}` and the client used that whole object as the id, so every request after it went to `/api/dictation/[object Object]/...`, which the daemon quite correctly did not recognise. This had been broken in every build that shipped the feature; the tests only checked whether the button was *shown*, never what pressing it did. The start-to-audio-to-stop path is covered now.

## v0.32.5

- **Fix: upgrading would delete the speech model and download it again.** A repeat install already skipped the download — `dictation install` returns immediately when a usable model is there — but an upgrade never got that far. A major upgrade uninstalls the old product first, and that uninstall runs the old package's own removal action, so the order was: delete 400MB, install the new files, find no model, download the same 400MB again. Every upgrade, for a file that had not changed. The removal is now skipped when the uninstall is part of an upgrade rather than a real one.
  * This cannot help the upgrade *out of* v0.32.4: it is that already-published package's own removal action that runs, and it has no guard. Expect one re-download going to v0.32.5, then nothing after. To avoid even that, install v0.32.5 with `DICTATION=0` and run `localcode dictation install` afterwards.

## v0.32.4

- **The Windows installer now fetches the speech model, so dictation works out of the box.** It was off until you found a release page, downloaded 400MB, unpacked a `.tar.bz2` on a machine whose Explorer cannot open one, and added a path to `config.json` with every backslash doubled. The installer runs `localcode dictation install` instead, into a `models` directory beside the program — which is where localcode now looks when `dictation_model_dir` is unset, so nothing has to edit a config file afterwards. Uninstalling removes it again.
  * The same command is available by hand, on every platform: `localcode dictation install`. `localcode dictation status` says whether it worked.
  * It adds a 400MB download to the install, with no progress shown. Skip it with `msiexec /i localcode-x.y.z-windows-amd64.msi DICTATION=0`, or if it fails (no network, a proxy in the way) the install still succeeds and dictation simply stays unavailable.
  * The archive is checksum-pinned, entries that would escape the destination are refused, and the float32 weights are dropped after unpacking — 400MB downloaded, ~130MB kept.
- **Fix: markdown tables rendered as raw pipes and dashes.** The renderer had no table support at all, so every comparison table a model wrote arrived as a wall of `|---|---|`. Tables now render as tables, including per-column alignment from the delimiter row, escaped pipes, and pipes inside inline code.
- **Fix: the status bar could stay stuck on "working… esc to cancel" after a reply had finished** — light blinking, every new prompt queued behind a turn that was already over, and Esc doing nothing at all, because the only thing that cleared it was an event the daemon had no reason to send again. Esc now asks the daemon, and clears the spinner itself when the answer is that nothing is running.
- **The desktop window is titled "LocalCode"** rather than "localcode", and carries the application icon in its title bar, taskbar and Alt-Tab instead of the generic default.

## v0.32.3

- **The desktop window now appears immediately, with a startup screen.** Starting up means reading config, opening providers, loading every session from disk and handshaking with each configured MCP server, which together can run to several seconds — and all of it used to happen *before* the window was created. From outside the app there was nothing at all in that time: no window, no error, nothing to tell "working" from "failed to start". The reasonable response is to click the icon again, and then two are starting. The window is created first now and shows the app icon, the version, and a status line naming the step in progress — including which MCP server it is currently waiting on, since one slow server is what the rest of startup queues behind.
- **A startup failure is shown in the window instead of vanishing.** `localcode-gui.exe` is linked `-H windowsgui` and has no console, so an error printed to stderr went nowhere: the window simply never appeared. The startup screen shows the message and stays open.
- **Fix: dictation reported the wrong reason for being unavailable.** The desktop build was saying it had no speech recognizer, when it does. The daemon only created its dictation manager once `dictation_model_dir` was set, and the no-manager path answers with one fixed string about the build — so an unconfigured desktop build blamed the one thing the reader cannot change instead of the config key they can. It now says "no dictation model directory configured".

## v0.32.2

- **Dictation is now a labelled control under the prompt box, and it is always there.** It used to be a bare microphone glyph beside Send that vanished whenever dictation could not start — which also hid the fact that the feature exists, since the usual reason it cannot start is a config key nobody knew to set. It is a pill in the status row now, alongside auto-delegate and permissions: `dictation: off` to start, red and blinking while it listens, and `dictation: unavailable` (disabled, with the daemon's own explanation in the tooltip) when it cannot run.
- **The desktop shortcut now goes on your own desktop**, not the all-users one. `C:\Users\Public\Desktop` is technically "everyone's desktop" and in practice is a place icons quietly fail to appear: Explorer has to merge it into each user's view, and a policy that disables that merge (or a shell that has not refreshed) shows nothing. The installer now resolves the shortcut against the installing user's own Desktop directory, which needs no merge to be visible. The three shortcut components also key off `HKLM` rather than `HKCU`, which is where a per-machine install's records belong — with `HKCU` a deleted shortcut would never come back, because a repair finds the keypath still present in some user's hive and concludes there is nothing to do.
- **Fix: the desktop window's header read `vdev`.** Every other binary in a release is built by the packaging scripts, which stamp the version; `localcode-gui.exe` is built in CI, which did not, so it fell back to the compiled-in default. Both the GUI header and `localcode-gui.exe version` report the real number now, and the CI smoke check fails the build if an unstamped binary is ever produced again.
- **Fix: dragging a side panel narrow pushed its contents out over the transcript.** A flex item will not shrink below its own content unless told to, and nothing clipped the overflow, so the row of rename/fork/delete buttons kept its full width and spilled past the panel edge. The buttons wrap onto a second line in a narrow panel now, and anything still too wide is clipped rather than escaping.
- **The side panels can be hidden entirely.** Each has a toggle in the header, and the choice is remembered. Dragging is for tuning how much room a visible panel gets and stops at a minimum width, because a panel narrower than its own content is worse than no panel; this is how you get to no panel.
- **Fix (Windows desktop): more attempts at the too-large-text-on-startup bug.** v0.32.0's fix applied the window size from inside the message loop, which was the right idea but still a race against WebView2's own asynchronous setup — lose it and the window opens at the wrong scale, exactly as before. The window now re-sends the resize a couple of times over the first second and a half, past any plausible initialization. *Still not verified on Windows from the build machine.*

## v0.32.1

- **Speech dictation now works on the Windows desktop window too.** v0.32.0 shipped it as macOS-only because the Windows build failed to link. The cause was narrower than it first looked: `webview_go` adds `-static` to the Windows link, and the linker in static mode refuses to follow a DLL at all — the speech library's DLLs had been in the search path the whole time. The Windows build now generates an import library for each one (an archive, which `-static` accepts) and installs the three DLLs beside `localcode-gui.exe`. They are part of the executable's contract rather than optional extras: Windows resolves imports before any of our code runs, so the MSI build refuses to produce an installer without them.

## v0.32.0

- **MCP servers now have a live status light.** The right panel listed the servers that came up at startup and nothing more, so one that died mid-session still looked fine and one that never started looked like a server nobody had configured. Every *configured* server is listed now with a light: green for connected, blinking green while degraded, grey once disconnected, and the last error in the row's tooltip. Degraded is its own state on purpose — one failed call usually isn't death, and swinging the light to dead and back would be crying wolf. Status moves from two sources because it needs both: a failing tool call updates it at once (so it reacts during a turn), and a 30-second check catches a server that died quietly while nothing was using it.
- **Sessions can be forked.** The `fork` button on a session copies its conversation into a new session and switches to it, so a promising thread can be taken two directions without either branch disturbing the other. The fork carries the model's memory of the conversation, not just the visible transcript. Refused while a turn is running: a conversation copied mid-turn can end after a tool call was requested but before its result was recorded, which the provider rejects outright on the fork's first message.
- **The side panels can be resized by dragging**, and the width is remembered. Double-click a handle to go back to the default.
- **Local speech dictation in the macOS desktop window.** The microphone button next to Send turns speech into a prompt, with text appearing as you talk — grey while a sentence is in progress, ordinary text once you pause, because a streaming recognizer revises earlier words as later ones give it context. Everything runs on the machine; no audio leaves it and no network is needed. Off until a model directory is configured — see `docs/USAGE.md`. **Not available on Windows yet**: the upstream Go binding ships Windows DLLs without the import libraries MinGW needs to link them, so the Windows desktop build reports dictation as unavailable and hides the button.
- **The desktop shortcut and application icon.** Installing the MSI now puts a LocalCode shortcut on the desktop, and every shortcut (plus the Add/Remove Programs entry) carries a real icon instead of the blank default a Go binary gets.
- **The header shows the daemon's version**, which is the one that matters when a client is attached to a core running elsewhere.
- **Fix: after switching agents with Tab, the status line kept naming the previous agent's model** until the new one had answered once. Two causes compounded: the bar preferred the model a usage report named over the configured one (right while an agent is answering, wrong the moment the agent changes), and `GET /api/agents` reported no model at all for an agent whose profile key was missing — even though the turn itself falls back to the default profile and answers happily.
- **Fix: model replies rendered with a blank line between every paragraph, list and code block.** `white-space: pre-wrap` on the transcript was inherited by rendered model output, where the newlines between block elements are source formatting rather than content, so each one drew a literal blank line on top of the margins already there. The renderer also emitted one paragraph per source line, turning a hard-wrapped paragraph into six with a gap between each. The TUI had a smaller version of the same thing.
- **Fix: switching the workspace left the session panel and the header naming the old directory**, and re-selecting the session put the workspace back — making a switch that had really happened look like it never took. A session's workspace now follows the session rather than recording only where it was created.
- **Fix: renaming a session did not update the header**, which showed the raw session id and had nothing to change it. It shows the title now, with the id in the tooltip.
- **Fix (Windows desktop): the window opened with everything drawn far too large** until it was resized by hand. WebView2 latches a rasterization scale when its controller is created, which happens while the window is still at its built-in 640x480 default, and only a resize reaching the widget makes it recompute. The window size is now applied from inside the message loop so that recompute happens before anyone sees it. *Not verified on Windows from the build machine.*
- **Internal:** MCP status rides the event stream through a new daemon-level broadcaster that bypasses the session log, since a fact about the present moment should not be replayed to a reconnecting client an hour later.

## v0.31.1

Follow-up to v0.31.0's refactor: the four items its plan (`docs/REFACTORING.md`) called for and the release did not actually carry out. No user-facing behavior changes beyond the MCP shutdown fix.

- **Fix: MCP server subprocesses were never shut down.** `mcp.Manager.Close` existed but nothing called it, so the child processes for every configured stdio MCP server were left to be reaped when localcode itself exited. `buildDaemon` now returns a cleanup func that all three run modes defer.
- **The TUI no longer re-renders its whole transcript on events that don't change it.** `tool.start`/`tool.end`, task updates, agent switches and usage reports only move the status line, which is drawn fresh every frame anyway — but each one was re-wrapping every transcript entry. On a long session that is pure waste, and during the tool traffic of a normal turn it was a repeated chance to disturb a scroll position. Transcript writes now bump a revision counter and the re-render is conditional on it.
- **Internal (Web UI): modal open/closed state is a flag, not a DOM query.** Four places asked the element whether it still carried the styling class, which stops answering correctly the moment anything else touches that class. A `Modal` type owns the boolean and the class becomes an output of it; a test fails the build if a DOM-read reappears. The workspace modal and the folder picker also stop duplicating the same set-and-update body.
- **Internal (Web UI): the page's six startup requests now run concurrently** instead of as six sequential awaits. They are independent GETs against the same daemon.
- **Internal (CLI): the home and working directories are resolved once at startup** instead of at five separate points, each with its own error handling.

## v0.31.0

- **A structural refactor across every major package** (config, agent, daemon, cmd/localcode, TUI, Web UI), done phase by phase against the full existing test suite so no behavior changed except the specific bugs below. Every large file was split by concern into focused ones — nothing here is a rename for its own sake; each split paired with either a real bug fix or a genuine simplification. See `docs/REFACTORING.md` for the full plan and phase-by-phase rationale.
- **Nine real bugs found and fixed during the refactor, each pinned by a new regression test:**
  * **Fix: a project-scope `.localcode/config.json` was silently ignored** whenever a global config also existed — `Config.merge` copied only a few top-level fields and dropped `mcp_servers`, `permission`, `auto_delegate`, and `skip_permissions` from the project file entirely. `localcode mcp add --scope project` (and hand-edited project configs) now actually take effect.
  * **Fix: `config.json` writes were not atomic and could corrupt the file on a crash mid-write.** All five writers (MCP servers, permission rules, skip-permissions, auto-delegate) now go through one `os.CreateTemp` + `os.Rename` primitive at `0600`, and the one writer that was missing `os.MkdirAll` (`RemovePermissionRuleFromFile`) no longer fails on a fresh project.
  * **Fix (TUI): an `error` event whose payload wasn't a string left the busy spinner running forever**, with no way to recover short of restarting. Turn teardown (`waiting=false`, clear the running-tool indicator) is now unconditional for every turn-terminating event, including a malformed one.
  * **Fix (TUI): typing a slash command, or `exit`/`:q`, while a turn was streaming silently did nothing** — the input cleared but nothing queued, nothing sent, and `exit` didn't quit. `exit`/`:q` now works mid-turn, and an unqueueable command explains why instead of vanishing.
  * **Fix (Web UI): a task's agent name or status, taken verbatim from an SSE payload, was spliced into `innerHTML` unescaped** — the one XSS gap in the file. `renderTasks` (now `render.js`) builds rows with `createElement`/`textContent` like every other listing already did.
  * **Fix (Web UI): a bare number on its own line after a fenced code block could corrupt the rendered reply.** The markdown renderer's code-block placeholder was a plain digit sequence (` 3 `), which collided with model output that happened to contain one — silently splicing in the wrong code block, or the literal string `undefined`. The placeholder is now a `\u0000`-delimited sentinel no model output can type.
  * **Fix (Web UI): `/help` displayed one line double-escaped** (`&lt;skill name&gt;` instead of `<skill name>`) because that one entry in the help text was pre-escaped while the rest weren't, and the whole block was escaped again at render time. Help text is now rendered as text nodes, never HTML strings, so there is nowhere left for a line to be escaped twice — or forgotten.
  * **Fix (TUI): a failed `GET /api/agents` or `GET /api/commands` left Tab silently dead**, with no explanation anywhere. Both failures now set the status line's error message.
  * **Fix (CLI): the four `--scope` parsers in `localcode mcp` disagreed on unknown flags** — `mcp add` rejected them, `mcp add-json`/`mcp remove` silently treated `--bogus` as a positional argument instead. All four now share one parser with one behavior.
- **The TUI transcript no longer fights you when you scroll up mid-reply.** It used to force the view back to the bottom on every single streamed event, so reading something further up while a reply was still coming in was impossible. The transcript is now structured data (`[]transcriptEntry`, styled only at render time) instead of a pre-rendered ANSI string, which is what makes this fixable: the viewport now only auto-follows the bottom when it was already there.
- **A dependency-free JavaScript test suite for the Web UI** (`test/webui/`, 87 tests) — the one part of the program that had no automated coverage before this release. It runs the real shipped `internal/daemon/static/js/*.js` files (a hand-written DOM plus Node's built-in test runner and `vm.SourceTextModule`, no `npm`, no bundler, no new dependency) and is what made the Web UI bug fixes above safe to verify without a browser open. `make test-js`, or `go test ./internal/daemon/` (skips itself if `node` isn't installed).
- **The Web UI is now native ES modules** (`internal/daemon/static/js/*.js`, 14 files with explicit ownership — state, API, rendering, modals, commands, events — instead of one 1531-line script) instead of one file, loaded via `<script type="module">` with no bundler and no Go changes to the embedded-filesystem serving.

## v0.30.1

- **Fix: installing the Windows MSI over an existing version failed with error 2753**, "The installer has encountered an unexpected error installing this package… The error code is 2753". Retrying appeared to work, which is what made it look intermittent.
  * Cause: the WebView2 bootstrapper is run by a custom action that reaches it through the MSI **File table** (`FileKey`). Windows refuses such an action — error 2753, "The File is not marked for installation" — whenever the referenced file's component is not part of the current install. On an upgrade that is exactly the situation: the bootstrapper is already on disk from the previous version, so file-versioning rules decide it doesn't need replacing. The retry "worked" only because the first attempt had already removed the old product, leaving the file genuinely absent and therefore due for installation.
  * Fix: the action is now conditioned on `$WebView2BootstrapperFile=3` — run only when that component is actually being installed in this transaction. Skipping is correct rather than a workaround: if the bootstrapper isn't being installed, an earlier install already ran it and the runtime is present. Fixing it from the other end isn't possible here — wixl hardcodes `RemoveExistingProducts` to run right after `InstallValidate` and doesn't implement WiX's `MajorUpgrade/@Schedule`.
  * **`package-msi.sh` now verifies the built MSI's tables** and fails the build if the WebView2 file, the custom action, its exact type, or the resolved condition is missing. Two silent breakages have shipped from this file already — a custom action wixl couldn't express (it warned and still exited 0, leaving the table empty), and now a condition mangled by the preprocessor. The build machine can't run Windows, so inspecting the database is the only feedback available.
  * Caught while writing that check: wixl's preprocessor **consumes a lone `$` and emits nothing**, so `$WebView2BootstrapperFile` reached the MSI as `WebView2BootstrapperFile` — an undefined property, making the condition always false and disabling the runtime install silently. It has to be written `$$` in the .wxs. The verification step catches this specific mistake by name.

## v0.30.0

- **Fix: the Windows desktop build sprayed console windows across the screen.** `localcode-gui.exe` is linked as a GUI-subsystem binary, and a process with no console of its own makes Windows allocate a brand new console — with a visible window — for every *console* child it starts. localcode starts them constantly: one per stdio MCP server at launch, one per bash tool call, one per hook, one for the `git rev-parse` that locates the memory directory. Several black boxes appeared right after launch and another on every shell command.
  * New `internal/childproc`: `Hide(cmd)` sets `CREATE_NO_WINDOW` so a child gets a console with no window, and is a no-op everywhere but Windows. Applied at all five spawn sites. Nothing about how children are used changes — their stdio is always wired to pipes and none of them ever wanted a terminal.
  * A source-scanning test (`TestEverySpawnSiteHidesItsWindow`) fails the build if a function calls `exec.Command` without `Hide`, with an explicit exemption list. This symptom only shows up on Windows in the GUI build, so nothing in a normal dev loop or in CI's headless smoke check would catch a new spawn site that forgot it; the guard was itself verified by planting a spawn site and watching it fail.
- **Auto-delegation is fully configurable from the GUI: which prompts, and which agent answers them.** The pill under the prompt box now opens a panel with the on/off switch, an agent picker listing each agent with the model it resolves to (so the cost trade-off is visible where the choice is made), and an add/remove list of match patterns. Previously only the on/off switch was reachable, and the target agent and patterns had to be hand-edited into config.json.
  * Every change applies to the very next prompt and is written back to config.json. Each control rewrites only its own field, so toggling off and on can't lose the target, and editing patterns can't flip the switch. A config with no `auto_delegate` block can be configured from scratch.
  * `POST /api/settings/auto-delegate` now takes `enabled`, `agent`, and `match` as optional pointers, so the pill and the panel post different subsets of one endpoint. An unknown agent is rejected before anything is applied. `GET /api/settings` reports `auto_delegate_match` alongside the agent.
  * `Config.AutoDelegate` is now read through `AutoDelegateSnapshot()` under a mutex. It was read unguarded from the turn goroutine, which was safe only as long as nothing could change it at runtime — which is exactly what this feature adds.
  * Verified end to end: a prompt matching a pattern added from the panel was answered by the chosen agent's model on the next turn (`[delegated to explore]` → the cheap model) while a non-matching prompt went to the session's own, changing the target agent mid-session took effect immediately, and both the runtime state and config.json agreed throughout.

## v0.29.0

- **Remote MCP servers are supported, so `mcp import-claude` no longer skips them.** Until now only stdio servers could be represented, and a url-based entry in a Claude Code config was counted and dropped — which meant the import silently left behind exactly the servers that are hardest to set up by hand. All three MCP transports now connect: `stdio` (a local child process), `http` (streamable HTTP), and `sse` (the older HTTP+SSE).
  * `MCPServerConfig` gained `type`, `url`, and `headers`, matching Claude Code's own field names so an entry copies across verbatim. `type` may be omitted: an entry with a `url` infers `http`, anything else `stdio`, so every existing stdio config keeps working untouched and is still written in its old shape.
  * `headers` is how an auth token reaches a remote server. The SDK's transports expose no header field, so this goes through a `RoundTripper` that adds them — only when absent, so a config entry can't clobber a header the protocol itself controls. Header **values are never printed** by `mcp list` or `mcp get`, only key names.
  * Remote servers get no whole-request timeout (a tool call may legitimately run long) but a 60s response-header timeout. Deliberately not `http.Client.Timeout`, which also covers reading the body and would tear down the long-lived SSE streams both remote transports keep open.
  * `localcode mcp add --transport http|sse <name> <url>` registers one, with `-H "Key: Value"` (repeatable) for credentials; `add-json` accepts either shape. Config validation now rejects a half-written entry (stdio with no command, remote with no url, a non-http scheme) at startup with a clear message instead of at connect time.
  * Verified against a real MCP server over both remote transports: tools list and call correctly, a server requiring an `Authorization` header is reachable with it configured and fails without it or with a wrong token, and a Claude Code config containing http/sse/bare-url entries imports and connects end to end.
- **`localcode mcp list` is one line per server.** It now prints just the name, scope, and connection status — the config file path, command line/url, and env/header key names are gone, since a status view shouldn't require reading four lines per server to find the one that's down. `mcp get <name>` remains the full definition.

## v0.28.1

- **Fix: `LocalCode.app` dropped every argument it was given.** The bundle's launcher script ran `exec localcode-bin --gui` without `"$@"`, so `open LocalCode.app --args --config /path/to/config.json` silently ignored the flag and the app fell back to `~/.localcode/config.json` — with no way to reach `--config` at all once localcode is an `.app` rather than a command. Found while opening the real window to verify the folder picker.
- **The macOS desktop app now ships as a release artifact**: `LocalCode-<version>-darwin-universal-gui-app.tar.gz`. It was buildable (`make dist-mac-gui`) but never attached to a release, so the double-clickable native window documented in the README existed only for people building from source — and the argument fix above would have reached nobody. `make dist` still builds the TUI app; the GUI bundle is built separately because its CGo webview cannot be cross-compiled, and it is attached to releases cut on a Mac.
- Verified on a real macOS desktop (v0.28.0 build): the desktop window opens from the `.app`, clicking the workspace opens the system folder picker titled "Choose a workspace folder" starting at the current workspace, and choosing a folder applies it — header, transcript `[workspace]` line, and the process's actual working directory all follow. Sessions written by older builds correctly show `(workspace not recorded)`.

## v0.28.0

- **Switching sessions now moves the workspace with them.** Each session already recorded the directory it was created in; selecting one now also switches the daemon's working directory to it, so reopening a conversation about another project puts you back in that project instead of leaving its transcript pointed at wherever you happened to be. A `[workspace] <path>` line marks it in the transcript, since it changes where every later tool call and bash command resolves from. Sessions with no recorded workspace (written before the field existed) leave it alone rather than guessing, and a refused switch — another session mid-turn, or a directory since deleted — is reported without blocking the session switch itself.
- **Clicking the workspace in the desktop window opens the OS folder picker** instead of a box to type an absolute path into. New `internal/dialog` package, deliberately pure Go: it shells out to `osascript` (macOS), a WinForms `FolderBrowserDialog` via PowerShell (Windows), or zenity/kdialog (Linux), rather than binding a native toolkit — the GUI already carries one CGo dependency that can't be cross-compiled, and a second one would push that cost onto the plain daemon and TUI builds too. Paths are passed to the helpers as AppleScript string literals or environment variables, never interpolated into a command line.
  * The picker is wired up **only** in desktop-window mode (`daemon.PickDirectory`, nil everywhere else): a daemon reached over the network would open its dialog on the server, in front of nobody. `GET /api/workspace` reports `can_browse` so the browser keeps the typed-path box, which is also the only option the web platform allows — neither `<input webkitdirectory>` nor `showDirectoryPicker()` hands back a real filesystem path.
  * New `POST /api/workspace/browse`. It only *picks*: applying is still the existing `POST /api/workspace`, so a chosen directory can still be refused mid-turn and reported as such. A dismissed dialog is 204, not an error. The dialog is tied to the request context, so closing the window takes the helper process down with it instead of orphaning it.
- **Panel colors.** The side panels and the surrounding chrome are now rgb(24,24,24) and the transcript column rgb(32,32,32), replacing the blue-tinted near-black; raised surfaces (prompt box, code blocks, agent dropdown) get their own one-step-lighter grey so they still read as raised against a transcript that is no longer darker than they are.
- **The session list moved to its own panel on the left, and each entry shows the workspace it belongs to.** Clicking anywhere on a session card switches to it — previously switching was a small `switch` button inside a section buried under two others in the right panel, which made the most common action the smallest target on the row. Each card now shows the session's title, the directory it was created in (shortened from the front, full path in the tooltip), and its creation time. The agent name is gone from the card: it's a property of the next message, not of the session's identity, and both the header dropdown and the status bar already carry it. `rename`/`delete` still act per-session without switching.
  * New `Session.Workspace` field, stamped at creation from the daemon's live workspace and persisted in `<id>.meta.json`, so it survives a restart. It is never rewritten afterwards — [switching the workspace](USAGE.md#switching-the-workspace-directory) changes where *new* sessions start rather than relabelling old ones, since the whole point of the field is to say which project a conversation belongs to. Sessions written by an older build have no workspace and show `(workspace not recorded)`. `Store.CreateSessionIn` takes the workspace; `CreateSession` still exists and records none.
- **`localcode mcp list` now tests each connection.** Being registered in config.json says nothing about whether a server's command exists, starts, or speaks MCP — the old listing could only ever repeat the file back. Each server is now started for real, handshaked, asked for its tools, and shut down, printing `connection: OK (N tool(s): ...)` or `connection: FAILED — <reason>` under its entry, plus a failure count at the end. A failure is reported rather than returned as an error, since the listing itself succeeded. Each check is bounded by a 20s timeout so an unresponsive server delays the listing instead of hanging it (verified against a server that never answers). `--no-test` skips the connecting for the old, instant behavior. New exported `mcp.Ping`.
- **Tab switches agent in the Web UI and GUI window**, matching the TUI, instead of walking the browser's focus ring around the page. `Shift+Tab` goes back. Focus stays in the prompt box; inside a modal Tab still moves between fields, which is the only thing it could usefully mean there.
- **Model names are visible where the agent is chosen.** The header dropdown lists each agent as `name (model)` with the description moved to the tooltip, and the status bar under the prompt now shows the model from the moment a session opens — resolved from the agent's profile via `GET /api/agents` — instead of staying blank until the first reply came back and reported one. A reported model still wins over the configured one, since they differ when a profile is overridden server-side.
- **The activity light means three specific things now**: gray = no live connection to the model (the SSE stream to the daemon is down), solid green = connected and idle, blinking green = the model is running your prompt. The old scheme pulsed amber while working and flashed green *after* a reply, which left the two questions people actually ask — "is it up?" and "is it working?" — sharing one indicator and answered by color alone. It recovers to green on its own once a stopped daemon comes back.
- **Auto-delegation is togglable from the prompt bar**, not just `/config auto_delegate on|off`. The `auto-delegate: on|off` pill applies the change to the running loop immediately (verified: the very next matching prompt was delegated, no restart) and writes it back to config.json. Only the `enabled` field is rewritten — the `agent` and `match` you configured are left exactly as they were, so toggling off and on again can't quietly reduce the block to an inert one. With no `auto_delegate` block at all the pill reads `on (unconfigured)` rather than showing a bare "on" that delegates nothing. New `POST /api/settings/auto-delegate`, `config.SetAutoDelegateEnabledInFile`, and `auto_delegate_agent` in `GET /api/settings`.
- **`localcode-gui.exe` hands the cmd prompt back.** It is now linked with `-H windowsgui`, so launching it from a console opens the window and returns immediately instead of pinning the console for the window's whole lifetime (and from Explorer it no longer flashes an empty console box). The trade-off: a GUI-subsystem process has no console, so the console-only subcommands (`version`, `mcp`, `login`) print nowhere useful from that binary — they belong to `localcode.exe`, which the same MSI installs. The CI smoke check uses `Start-Process -Wait -PassThru` so the exit code is still observed now that PowerShell no longer waits on it.

## v0.27.0

- **GUI launches directly, no `--gui` needed.** A build made with `-tags gui` now defaults `--gui` to on, so `./localcode-gui` opens the native window immediately. Pass `--gui=false` to force the TUI on that same build. A plain (non-gui) build is unaffected: `--gui` still defaults to off and returns the same explanatory error as before.
- **Model output renders as markdown**, in both the Web UI and the native GUI window (same page). A small dependency-free renderer handles headers, bold/italic, inline code, fenced code blocks, lists, blockquotes, links, and rules; everything else streams as plain escaped text, so nothing the model writes can inject markup. Streamed text now accumulates per-message and re-renders on each delta rather than growing a single flat text node, which is also what makes an in-progress code fence render sanely mid-stream.
- **Permission status is visible under the prompt, and editable by clicking it** — in the Web UI and the GUI window alike, since they're the same page. The pill shows `permissions: ask (N rules)` or `permissions: skip`; clicking it opens a panel to toggle `skip_permissions` and add or remove individual allow/ask/deny rules, all applied immediately and written to config.json. New endpoints: `GET /api/settings` now also reports `skip_permissions`, `permission_rules`, and `can_edit_permissions`; `POST /api/permissions/skip`, `POST /api/permissions/rules`, and `POST /api/permissions/rules/remove` make the changes. `Config.Permissions` and `SkipPermissions` are now guarded by a mutex, since these can change at runtime while a tool call on another goroutine is resolving a decision.
- **Fix: a permission prompt no longer swallows or misroutes what you type.** Previously, typing while a permission request was pending either queued as a bogus follow-up prompt (Web UI: `waiting` stayed true with no way to tell the difference from "the model is thinking") or was silently dropped (TUI: Enter was a no-op with no explanation). The Web UI now locks the prompt box while a permission modal is open, with a placeholder pointing at it; the TUI prints a one-time hint the first time Enter is pressed while a request is pending. Permission descriptions that come back empty now show `(no description given)` instead of a blank line, in both clients.
- **Workspace directory shown at the top of the GUI window (and the Web UI header), with a click-to-change control.** localcode has always resolved every relative file path and bash command against the process's working directory, set once at startup; there was no way to see or change it without restarting. New `GET /api/workspace` / `POST /api/workspace`: the latter validates the target is a real directory, refuses while any session has a turn in flight (switching mid-tool-call would silently redirect it partway through), then `os.Chdir`s and updates `Loop.ProjectDir` together so both tool path resolution and custom-command `` !`shell` ``/`@file` expansion agree on the new directory. This is process-wide, not per-session — one workspace at a time, like opening a different folder in an editor.
- **`localcode mcp import-claude`** pulls an existing Claude Code setup's MCP servers into localcode's config.json: this project's checked-in `./.mcp.json`, plus `~/.claude.json`'s global servers and its per-project block for the current directory (project-scoped entries win on a name collision, matching Claude Code's own precedence). Only stdio servers (`command`/`args`/`env`) can be represented; url-based remote servers are detected and skipped with a count, not silently dropped. Re-running it overwrites a server already registered under the same name with the freshly imported definition by default, since that's the common case (the Claude Code side changed); `--skip-existing` opts back into leaving those alone. `-s global|project` picks the target scope, same as `mcp add`.

## v0.26.0

- **Experimental native desktop window.** `localcode --gui` (on a build made with `-tags gui`) opens the existing Web UI in an OS native window instead of the TUI or a browser: the daemon runs in-process on a private loopback port and the same UI renders in a WKWebView (macOS) or WebView2 (Windows) window, so it is one app to launch rather than a server plus a browser tab. It is a thin shell over the unchanged daemon, so the TUI and browser modes are untouched. A non-gui build accepts `--gui` but returns an explanatory error rather than failing to compile.
  * macOS: `make dist-mac-gui` builds a double-clickable universal `LocalCode.app` (arm64 + amd64, lipo'd from a native arm64 build and an amd64 build via `clang -arch x86_64`). Verified: the `.app` launches and serves the Web UI on a loopback port.
  * Windows: `.github/workflows/gui-windows.yml` builds and smoke-tests `localcode-gui.exe` on a Windows runner, since the CGo webview cannot be cross compiled from macOS. The CI run is green: the `-tags gui` binary links and runs on Windows (the smoke step ran `localcode-gui.exe version`).
  * **The Windows MSI now bundles the GUI.** `make dist-msi VERSION=x.y.z GUI_EXE=path/to/localcode-gui.exe` installs `localcode-gui.exe` next to `localcode.exe`, adds a "LocalCode (Desktop)" Start Menu shortcut launching it with `--gui`, and runs Microsoft's WebView2 Evergreen Bootstrapper silently on install (elevated, `Return='ignore'`) so the runtime is present even on older Windows 10 machines that do not already have it. `GUI_EXE` is required, since the binary is CGo and cannot be cross-compiled from macOS the way the rest of the MSI's contents are; it comes from the CI workflow's artifact. Verified: the generated MSI's CustomAction, File, and Component tables carry the expected `EXE_FILE` deferred, elevated, ignore-on-failure action and Start Menu shortcut, inspected with `msiinfo export`. Not verified: an actual install on a Windows machine, since none was available.
  * Still open, and intentionally deferred: macOS and Windows code signing (both installers/apps are unsigned, same as every release so far), and confirming the WebView2 install step and window rendering on a real Windows desktop.

## v0.25.0

- **Tool activity moved out of the conversation and into a live indicator.** `[tool] running bash...` / `[tool] done` / `[task] ...` lines no longer appear in the transcript. Instead, while anything is running, a line below the prompt box animates and says what is happening: the running tool's name, the prompt-queue depth, and the number of background tasks. It clears at the turn boundary, however the turn ends (`turn.done`, `turn.cancelled`, or an error). The Web UI carries the same information in its status bar.
- **Background tasks are visible and inspectable.** A running task shows in that indicator, and two new commands cover the detail: `/tasks` lists every task in the session with status, agent, and prompt (client-side, no model call), and `/tasks <id>` shows everything that task has produced so far. It reads the task's event log, so it works mid-run as a progress view rather than only a post-mortem. New endpoint `GET /api/tasks/{id}/output`.
- **A background task no longer blocks the prompt.** Tasks run in their own child sessions, so the parent session is idle: a prompt typed while only a task is running now sends immediately instead of sitting in the queue. Only a turn in the same session queues what you type.
- **Fix multi-line paste rendering as a blank black block in the TUI.** The paste arrives while the prompt box is still one row tall, so the textarea scrolls down to keep the cursor visible; the box then grows, but bubbles' `repositionView` only ever scrolls to bring the cursor *into* view and never back up once everything fits. The stale offset hid the first lines and painted the rows past the end black on black, while `Value()` stayed correct, which is why sending the text worked. The prompt box is now scrolled back to the top whenever the whole value fits, preserving the cursor.
- Docs: README's feature table was three releases stale (no auto delegation, no running indicator, no `/tasks`, no Up/Down recall or Esc, no Windows shell resolution, and a permissions row that predated the per command bash checking and the always allow prompt). IMPROVEMENTS.md still listed two items as outstanding that had already shipped: coarse bash permission globs (fixed in v0.20.0) and "always allow" on permission prompts (v0.20.0). USAGE.md's known limitations still claimed two clients on one session can interleave turns, which v0.24.0 fixed; the remaining gap is `/compact` overlapping a turn, and it now says that instead.
- **New `skip_permissions` setting**, the equivalent of Claude Code's `--dangerously-skip-permissions`: every `ask` becomes `allow`. Defaults to **off** and must be opted into deliberately, since with it on the model writes files and runs shell commands with no confirmation. Explicit `deny` rules still deny, so a rule written to forbid something keeps forbidding it.

## v0.24.0

- **Fix prompts typed during tool execution erroring with 409 instead of queuing.** `message.part.end` fires once per model message, and a turn with tool calls streams several (the pre-tool text, then the post-tool answer), so both clients treated the first one as the end of the turn, skipped the queue, sent immediately, and bounced off the daemon's busy flag with `409: session is already processing a message`.
  * The daemon now emits a `turn.done` event as the real turn boundary, appended only after the busy flag is cleared, so a message sent the instant a client sees it can never 409. Clients clear their waiting state and drain the prompt queue on `turn.done`, `turn.cancelled`, or `error`, never on `message.part.end`.
  * Belt and suspenders: if a send still reaches a busy daemon (a race, or a turn another client started on the same session), the 409 is turned into a queued prompt with a `[queued]` line instead of a red error, and it goes out on the next `turn.done`. The client library now exposes the HTTP status as a typed error for this.
  * Update the daemon and clients together: a new client attached to an older daemon never receives `turn.done` and will not clear its waiting state.

## v0.23.0

- **Fix every shell execution failing on Windows.** The bash tool, hooks, and custom-command `` !`shell` `` expansion all hardcoded `sh -c`, so on a Windows machine without Git Bash on PATH the model could not run so much as `git pull`: every call died with `exec: "sh": executable file not found in %PATH%` and the agent kept asking the user to run commands by hand.
  * New `internal/shell` package resolves the shell once per process: `sh` on PATH first (Git for Windows), then `bash.exe` at Git's usual install locations for installs that never touched PATH, then `cmd /c` as the always-present last resort. WSL cannot be selected by accident, since it ships `bash.exe` but never `sh.exe` and its install paths are not probed.
  * Under the `cmd` fallback, the bash tool's description tells the model it is talking to `cmd.exe`, so it writes cmd syntax instead of bash-isms that would fail confusingly.
  * Non-Windows behavior is unchanged: plain `sh -c` as before, covered by a regression test.

## v0.22.0

- **Auto-delegate matching prompts to a cheaper sub-agent**, so small lookups do not cost a model switch. New `auto_delegate` config block (`enabled`, `agent`, `match` globs) plus a runtime toggle, `/config auto_delegate on|off`, alongside `auto_compact` and `show_tps`.
  * The point is prompt-cache economics, not the per-token price. A cache entry is keyed by model as well as prompt bytes, so switching the session's model mid-conversation discards the entire cached prefix (tools, system prompt, every prior turn) and rewrites it at 1.25x (5m TTL) or 2x (1h TTL), against a 0.1x read. Delegation avoids that: the sub-agent runs in its own session, so the main session's model and prefix never change.
  * The delegated turn is visible as `[delegated to <agent>]` in both clients, and both halves of the exchange enter the main history so the main model has it as context next turn.
  * Guards: commands, skills, and `exit`/`:q` are resolved before the delegation check; an empty `match` list delegates nothing; a session that already has a parent never delegates again; an agent never delegates to itself. Off unless configured, so existing setups are unchanged.
  * `GET /api/settings` and the `config.changed` event now carry `auto_delegate`.
  * docs/USAGE.md gained a "Choosing what to delegate" section: the one decision to make (which questions may be answered at lower quality), a read-only vs produces-or-changes rule of thumb, and a start-narrow-then-widen loop.

## v0.21.0

- **Up and Down recall previous prompts** in both the TUI and Web UI, the way shell history works.
  * Up walks back through prompts already sent, newest first. Down walks forward again.
  * Stepping forward past the newest entry restores the draft being composed before recall started, so reaching for history never eats unsent text.
  * Recall only triggers at the box's edges. The cursor has to already be on the first line for Up, and the last line for Down, so arrows still move the cursor normally inside a multi-line prompt.
  * Consecutive duplicates collapse to one entry.
  * The list is client-side and in memory. It is a typing convenience, not session state, so it never reaches the event log.

## v0.20.0

- **git commands run without asking.** Any `git` subcommand through the `bash` tool is auto-allowed by default, no config needed. This is only safe because of a hardening fix landing in the same release: a `bash` permission rule now resolves per command rather than as one raw string, so `git status && rm -rf ~` can no longer ride an allowed `git *` prefix — the line is split on `&&`, `||`, `;`, `|`, and newlines (quote-aware, so a separator inside a commit message is left alone), every segment has to earn `allow` on its own, and any `deny` anywhere denies the whole line. Command substitution and output redirection (`$(...)`, `` `...` ``, `<(...)`, `>(...)`, `>`, `>>`) never auto-allow, since they can run or write to something the per-segment check can't see. See docs/USAGE.md's permission rules section.
- **Permission prompts now offer allow-for-session and always-allow**, alongside the existing allow-once and deny — `y`/`n`/`s`/`a` in the TUI, four buttons in the Web UI. "Allow for session" remembers the grant in memory for the rest of that session. "Always allow" does that and also writes a matching rule to config.json (only the `permission` key is touched; every other key is preserved byte for byte), so the same pattern is auto-allowed in future sessions too. For `bash`, the granted rule generalizes to the command's first word (`npm test` grants `npm *`); other tools grant the exact subject. Session grants are cleared when a session is deleted or the daemon restarts.
- **Esc cancels the running turn**, in both the TUI and Web UI. The daemon now tracks a per-session cancel function and exposes `POST /api/sessions/{id}/cancel`; cancelling records a `turn.cancelled` event (not an error) and clears the session's busy flag so the next message isn't refused. Cancelling also drops anything waiting in the prompt queue, since the point of cancelling is to stop.

## v0.19.0

- **Fix IME composition rendering below the prompt box in the TUI.** Typing Korean (and any other IME language) showed the half assembled syllable *under* the input box, where it jumped up into the box only once the character committed. Terminals draw IME "marked text" at the physical cursor, and bubbletea v1's renderer always parks that cursor at column 0 of the last rendered line, which here is the agent/model footer below the box. Migrated the TUI to bubbletea v2, bubbles v2, and lipgloss v2, whose `Model.View()` returns a `tea.View` carrying a real cursor position, and set it from `textarea.Cursor()` offset by the prompt box's own row. Verified in a real pty: with a 24 row terminal and `안녕hi` typed, the emitted cursor escape is row 20 column 9, which is the insertion point inside the box, and column 9 rather than 7 confirms Hangul is measured at its true double width.
- **Run a skill as `/<skill name>`** instead of `/skill <skill name>`, matching how custom commands already work. `/pdf-tools` runs the skill directly, and `/pdf-tools merge a.pdf b.pdf` passes the trailing text along as the request. Precedence when names collide is built in commands, then custom commands, then skills; a `/name` matching none of them still goes to the model as ordinary text. `/skill` with no arguments still lists registered skills, and the older `/skill <name>` spelling keeps working.
- **All documentation is now in English.** README.md, USAGE.md, INSTALL.md, MODELS.md, and IMPROVEMENTS.md were rewritten from Korean, restructured around tables and bullet lists. Program output was already English as of v0.13.0.
- **Security: removed a live API key from MODELS.md.** The `openai-compat` proxy example carried a real LiteLLM key and internal host address, committed to a public repository in commit `916e84d`. Both are placeholders now. Rewriting the file does not purge git history, so that key must be treated as compromised and rotated.

## v0.18.0

- **Queue prompts sent while a turn is in progress**, in both the TUI and Web UI. Previously, submitting a message while the model was still streaming a reply either did nothing (TUI) or was blocked by a disabled Send button (Web UI) — the user had to notice and retype it later. A plain prompt submitted mid-turn now queues instead: it's echoed immediately as `[queued] <text>`, the status line shows `(N queued)`, and each queued prompt sends automatically, in order, the moment the current turn actually finishes (`message.part.end`/error) — no need to press Enter/Send again. Multiple prompts can queue up. `/`-prefixed commands and `exit`/`:q` are never queued (replaying them later would send them as literal chat text instead of running them), so they keep the old wait-for-the-turn-to-finish behavior.

## v0.17.0

- Fix Bedrock `ValidationException: ... 'temperature' is deprecated for this model` on some newer models (Opus, confirmed by a user; Sonnet unaffected). Root cause: `Chat()` always sent `Temperature` to the Bedrock Converse API, even at its Go zero-value (0.0) when a profile never configured one in `config.json` — a field these models reject outright regardless of value. The OpenAI-compat and Anthropic-direct providers already skip this via `omitempty` on their wire structs; Bedrock's typed `InferenceConfiguration` has no such tag, so `buildInferenceConfig` now only sets `Temperature` when a profile explicitly configured a non-zero value. See MODELS.md item 7.
- Fix TUI: a model reply with no line breaks in it (the common case for prose) used to run past the terminal's right edge and become unreadable — bubbles' `viewport.Model` doesn't wrap text on its own, it clips/truncates each stored line to fit the viewport width, silently discarding everything past it rather than moving it to the next line. The transcript is now word-wrapped to the viewport's width (via lipgloss) before every `SetContent` call, including on terminal resize, so long replies read as normal multi-line text instead of losing content.

## v0.16.0

- Bedrock: support the `[1m]` 1M-context suffix on `profiles.<name>.model` (e.g. `"us.anthropic.claude-sonnet-4-6[1m]"`), matching the shorthand Claude Code's own model settings use. localcode strips the suffix before sending the real model ID and passes Anthropic's 1M-context beta flag via Bedrock's `AdditionalModelRequestFields`. **Not verified against a real Bedrock account** — the beta flag name is carried over from Anthropic's direct-API convention, not confirmed against AWS's own docs; see MODELS.md if it doesn't work for you.

## v0.15.0

- TUI status line: replace the "(tab to switch: a → b → c)" hint next to `agent: <name>` with the model ID the current agent's profile actually resolves to (`agent: explore  ·  model: qwen3-30b-a3b`) — `GET /api/agents` now reports each agent's resolved model, so this needed no client-side config access.
- Docs (MODELS.md): add a troubleshooting entry for `ValidationException: ... Your account is not authorized to invoke this API operation` on Bedrock — usually a malformed model ID (a `[1m]` "1M context" suffix copied from a UI label isn't part of the real model ID) or a model not yet supported by the Converse API.

## v0.14.0

- **Fix a TUI crash on repeated Tab presses**: `strings: illegal use of non-zero Builder copied by value`. Root cause — `Model.transcript` was a `strings.Builder`, but `Model.Update` has a value receiver (bubbletea's Program copies the whole model on every call), and `strings.Builder` embeds a self-referential pointer it uses to detect illegal copies. Once the transcript had any content, the next copy-then-write panicked. `transcript` is now a plain string, which has no such restriction. Added a regression test that drives 50 rapid Tab presses after seeding the transcript.
- **Delete sessions, one or all at once.** Previously the TUI had no session-management UI at all (only resume-by-number or start-new), and the Web UI could only delete one session at a time.
  - New `DELETE /api/sessions` bulk-delete endpoint (`session.Store.DeleteAll`, `client.DeleteAllSessions`) — refuses (409) if *any* session has a turn in progress, so a bulk delete never partially succeeds.
  - TUI: the startup session picker now supports `d<N>` (delete session N, e.g. `d1`) and `da` (delete every session, with a typed "yes" confirmation).
  - Web UI: a **delete all** button next to **+ new session** in the Sessions panel.

## v0.13.0

- **All program-facing output is now in English** — TUI (`internal/tui`), Web UI (`internal/daemon/static/index.html`), CLI (`localcode login`/`localcode mcp`/session picker), and agent-loop local command replies (`/skill`, `/memory`, `/config`, `/compact`, `/usage`) no longer mix in Korean strings. Documentation files (README/USAGE/MODELS/CHANGELOG/IMPROVEMENTS) are unaffected — this covers only what the running program prints or renders.
- Fix: switching agents (Tab in the TUI, the dropdown in the Web UI, or `/agent <name>`) no longer writes a permanent "switched to X" line into the transcript on every switch. Both clients already show the current agent in a persistent status line; the transcript write was pure duplication, and on the TUI (where Tab is the primary way to switch) it meant the screen filled up with one throwaway line per keypress.
- TUI layout: the current-agent status line now lives directly below the prompt input box instead of above the transcript, and the input box is now visually bordered top and bottom so its boundary is unambiguous.
- Bedrock: when the AWS SDK's default credential chain finds nothing and falls all the way through to an EC2 instance-metadata lookup (the exact failure you get on a non-EC2 machine when `providers.<name>.profile` isn't set to a working SSO/login profile), the error now includes an actionable hint pointing at `providers.<name>.profile` and `AWS_PROFILE` instead of just the raw SDK error dump. See [MODELS.md](MODELS.md) for the full troubleshooting entry.
- Docs: added a concrete `config.json` example for pointing an `openai-compat` provider at a remote API-key-gated proxy (the `api_key` field already existed and works exactly like opencode's `@ai-sdk/openai-compatible` `apiKey` — this was a documentation gap, not a missing feature).

## v0.12.5

- Change the startup banner's tagline from "Local & cloud LLM coding agent" to "Multi LLM coding agent".

## v0.12.4

- Move the startup banner's tagline onto the same line as the last row of stars (next to the third `✦`), matching the original layout, instead of a separate line below the wordmark.

## v0.12.3

- Redesign the startup banner: a small star-scattered "localcode" wordmark instead of the block-letter version, with an English tagline ("Local & cloud LLM coding agent").

## v0.12.2

- Restructure README.md and USAGE.md for readability — no content removed, only reorganized:
  - README.md's single wall-of-text feature paragraph is now a scannable "Features" bullet list grouped by theme (providers/auth, safety, multi-agent, project context, conversation management, Web UI, MCP management), plus a proper documentation links section.
  - USAGE.md's 22 flat, ungrouped `##` sections are now organized into 8 numbered parts (getting started / configuration / project context / commands / session management / Web UI / agents and automation / known limitations), with a table of contents at the top. Verified every one of USAGE.md's 45 internal links and every cross-file link from README.md/MODELS.md/INSTALL.md still resolves to a valid anchor — heading text (and therefore its anchor) was never changed, only its nesting level.
- No functional/behavioral changes. Tab-key agent cycling, the `plan`/`build`/`explore`/`review` agent presets (opencode's Plan/Build mode equivalent), and the startup ASCII banner were all already implemented in earlier releases (v0.9.0–v0.12.0) — verified still working, nothing new to ship there.

## v0.12.1

- Rename `/cost` to `/usage` — the command only ever showed raw token counts (deliberately no dollar figures), so "cost" was misleading terminology; the underlying behavior is unchanged.

## v0.12.0

- **Sessions survive a daemon restart.** Previously a restart wiped the session list and all conversation context — the event log was persisted, but nothing restored it. Session metadata (agent/title/visible/parent) is now written to a `<id>.meta.json` sidecar alongside each session's `<id>.jsonl`, `session.LoadAllFromDisk` restores every session pair at startup, and a new `agent.Loop.RehydrateAll()` replays each session's event log back into the in-memory conversation history and `/cost` token totals the model needs to actually remember anything, not just the transcript a client re-renders. A session that fails to restore (corrupt metadata) is skipped with a logged warning rather than blocking every other session's restore.
- Fix (caught during this work): rehydrating history from the event log could surface a local-only command's confirmation text (for example the compaction confirmation from `/compact`, or `/cost`'s own answer) as if the model had said it, since those commands log their reply through the same event types as a real turn. `message.user` events are now tagged `"local": true` when they never reach the model, and rehydration skips both the command and its paired reply.
- `localcode` now prints a "LOCALCODE" startup banner (opencode-style) before the interactive TUI takes the screen, in both the default embedded mode and `--server`-attached mode. `--headless` skips it, since that's meant to run unattended.

## v0.11.1

- Fix: `localcode mcp add/add-json/remove` no longer drops config.json keys it doesn't recognize. The previous implementation round-tripped the entire file through the Config struct, so any field outside the known schema (a typo, a future version's field) was silently deleted on save. Now only the `mcp_servers` key is rewritten (`config.UpdateMCPServersInFile`); everything else is preserved as raw JSON. `remove` also no longer rewrites/reformats the file when the name isn't found.
- Fix: hook `matcher` regexes are now anchored to the full tool name. `"bash"` previously matched any tool whose name merely contained "bash" (e.g. `mcp__server__run_bash`); it now matches exactly the `bash` tool. Alternation (`"bash|edit"`) and explicit patterns (`"mcp__github__.*"`) work as before.
- Fix: the compaction summarization call's own token usage now counts toward `/cost` (it's a billed API call like any other, previously invisible in the totals).
- Fix: compaction summaries were capped at 1,024 output tokens, which could truncate the summary of a long session mid-sentence — the cap is now 4,096 (the default turn budget).

## v0.11.0

- `localcode mcp` CLI subcommand (Claude Code's `claude mcp` equivalent): `add [-e KEY=VALUE]... [-s global|project] <name> -- <command> [args...]`, `add-json`, `list`, `get <name>`, and `remove [-s global|project] <name>` manage `mcp_servers` entries in `~/.localcode/config.json` (default) or `./.localcode/config.json` (`-s project`) without hand-editing JSON. `list`/`get` read both scopes and report which one a server actually lives in (project overrides global on name collision, matching runtime merge semantics); `remove` requires an explicit `-s` when a name exists in both scopes rather than guessing. Runs standalone like `localcode login`, no daemon required — edits take effect on the daemon's next start. Added `config.LoadFile`/`config.SaveFile` to read/write a single config file for editing, and `omitempty` on `providers`/`profiles`/`agents`/`default_profile`/`max_concurrent_tasks` so a freshly-created config (e.g. one that only has `mcp_servers` so far) doesn't get cluttered with `null`/`0` entries.

## v0.10.0

- Hooks (`hooks` in config.json): Claude Code-style lifecycle hooks — `pre_tool_use`, `post_tool_use`, `user_prompt_submit`, `stop`, `session_start` — each a list of `{"matcher": regex-on-tool-name, "command": shell-command}` run with the event payload as JSON on stdin. `pre_tool_use` and `user_prompt_submit` can block (exit code 2, reason on stderr, or `{"decision":"block","reason":"..."}` on stdout); `post_tool_use`/`stop`/`session_start` are fire-and-forget/informational since they run after the fact. Independent of and layered before the existing `permission` allow/ask/deny system — a `pre_tool_use` hook that allows a call still goes through `permission` afterward. Per-event config, not additive across project/global merge (matches how other config sections merge).
- `/compact [instructions]`: on-demand conversation compaction, without waiting for the 80% auto-compact threshold. An optional trailing instruction string overrides the default summarization prompt for that one compaction. Shares its core logic with auto-compaction but surfaces failures to the user instead of silently skipping.
- `/cost`: shows cumulative token usage broken down by model for the current session — input/output tokens and call count per model, plus a grand total. Deliberately token-counts only, no dollar figures. Distinct from the existing context-window status line, which reflects only the most recent call's usage (a snapshot for auto-compact triggering), whereas `/cost` sums every API call made in the session (since each call is billed for its full resent history).

## v0.9.0

- Token usage tracking: all three providers (Bedrock, Anthropic direct, OpenAI-compat) now report input/output token usage per turn (`provider.EventUsage`), surfaced as a new `usage` session event with context-window fill percentage (via a new `internal/modelinfo` best-effort max-context lookup) and tokens-per-second.
- Auto-compaction: once a session's context usage crosses 80%, the conversation history is summarized by the model in place and replaced with the summary before the next turn — toggle with `config.json`'s `auto_compact_enabled` or live via `/config auto_compact on|off`. A new `compacted` event marks when it happens.
- `/config` command: view or toggle `auto_compact` and `show_tps` (tokens-per-second display) live, process-wide, without restarting; `GET /api/settings` reports current values for clients that just connected.
- Session rename (`Session.Title`, `Store.SetTitle`, `POST /api/sessions/{id}/rename`) and delete (`Store.Delete`, `DELETE /api/sessions/{id}`, refuses while a turn is in-flight) — both exposed as buttons in the Web UI's session list.
- `mcp.Manager.Servers()` + `GET /api/mcp-servers`: lists currently-connected MCP server names, shown in the Web UI's right panel.
- File uploads (`POST /api/sessions/{id}/uploads`) for the Web UI's new drag-and-drop attachment support — saves to `~/.localcode/uploads/<session-id>/<filename>` and inserts a path reference into the prompt for the model to read with its own file tools.
- Web UI: persistent right-panel session list (switch/rename/delete) replacing the old modal picker, a connected-MCP-servers list below it, drag-and-drop file attachment on the prompt box, and a status line under the prompt showing current agent/model, context-window fill %, TPS, and a pulsing "communicating" indicator that flashes on completion.

## v0.8.0

- Fine-grained permission rules (opencode-style): `config.json`'s new `permission` field maps a tool name (or `"*"` fallback) to either a flat `"allow"/"ask"/"deny"` or an ordered array of `{"match": glob, "decision": ...}` rules matched against the call's subject (the bash command string, or a file path for `write_file`/`edit`) — last match wins. Lets safe commands (`git *`) run without a prompt while dangerous ones (`rm *`) are blocked outright, and can even restrict tools that previously never asked (e.g. deny reading `*.env`). No `permission` config at all preserves exactly today's behavior.

## v0.7.0

- `localcode login bedrock`: native AWS IAM Identity Center (SSO) device-authorization flow — no AWS CLI required. Writes the same artifacts the AWS CLI does (`~/.aws/sso/cache/<sha1(start-url)>.json`, a `[profile ...]` block in `~/.aws/config`), so the default AWS credential chain (which `provider.Bedrock` already relies on) picks it up automatically. `config.json`'s `providers.<name>.profile` selects the named profile.
- `localcode login anthropic`: saves a personal Anthropic API key (from console.anthropic.com) to `~/.localcode/credentials.json` (mode 0600), and a new `anthropic` provider type talks directly to `api.anthropic.com` — usage-billed separately from a claude.ai Pro/Max subscription, not a substitute for one. Unlocks the newest Claude models (Opus 4.7/4.8, Sonnet 5, Fable 5) that Bedrock's Converse API doesn't yet expose.
- Explicitly does **not** implement reusing a claude.ai Pro/Max subscription itself (what Claude Code's own login does) — that requires Anthropic's undocumented, Claude-Code-only OAuth client, and reimplementing it in a third-party tool would risk violating Anthropic's terms of service.

## v0.6.1

- Fix: custom-command expansion no longer re-scans substituted content for further directives — a `!`shell`` command's output or an argument value containing an `@path` (e.g. `@/etc/passwd`) is now left literal instead of being read and inlined. Expansion is a single left-to-right pass; `$1`/`$ARGUMENTS` still substitute into the shell command itself.
- Fix: auto-memory `MEMORY.md` index no longer emits invalid UTF-8 when the 25KB byte cap lands in the middle of a multi-byte rune (CJK/emoji); the incomplete trailing bytes are trimmed.

## v0.6.0

- Claude Code-style auto memory: model-written notes persisted across sessions under `~/.localcode/projects/<slug>/memory/` (slug derived from the git repo root, shared across worktrees), with `MEMORY.md` as the index (loaded into the system prompt every session, capped at 200 lines/25KB matching Claude Code's own limit) and topic files read on demand via the model's existing file tools — no dedicated Memory tool needed. Toggle with `"auto_memory_enabled": false` in config.json (default on). `/memory` local command shows the directory and current index.
- `AGENTS.md`/`CLAUDE.md` rules files now support Claude Code's `@path/to/import` syntax: recursive imports up to 4 hops, relative paths resolved against the importing file's directory, `~/` for home-relative, references inside fenced code blocks or inline code spans left literal.

## v0.5.0

- Multi-agent Task delegation: `AgentConfig` gains `description`/`prompt`/`tools`, per-agent tool scoping enforced in both the specs the model sees and at call time, `Task` tool (registered once 2+ agents are configured) for synchronous delegation with a depth guard against infinite recursion
- Plan mode: mid-conversation agent switching (`Store.SetAgent`, `agent.switched` event, `GET /api/agents`, `POST /api/sessions/{id}/agent`) — TUI Tab-key cycling + `/agent` command, Web UI header dropdown + `/agent` command
- AGENTS.md/CLAUDE.md project + global rules files, auto-loaded into the system prompt (opencode/Claude Code convention) — project file found by climbing from cwd to the git root, global file at `~/.localcode/AGENTS.md` (falls back to `~/.claude/CLAUDE.md`), both included when present
- `/init` command: scans the repo and has the model generate or improve `AGENTS.md`
- Custom slash commands: `.localcode/commands/*.md` (project) and `~/.localcode/commands/*.md` (global), with YAML frontmatter (`description`/`agent`/`model`) and template expansion (`$ARGUMENTS`, `$1`-`$9`, `` !`shell` ``, `@file`); `GET /api/commands` + `/commands` local listing in TUI/Web UI

## v0.4.0

- `-version`/`--version` inline flag (alongside the existing `localcode version` subcommand)
- Prompt input auto-grows as the message gets longer (TUI: `bubbles/textarea`, Enter to send / Ctrl+J for newline; Web UI: `<textarea>` with JS auto-resize, Shift+Enter for newline)
- `/skill` slash command: `/skill` lists registered skills with no model call, `/skill <name>` splices that skill's body into the model's turn immediately
- `/help`, `/version`, `exit`/`:q` local commands in both TUI and Web UI (handled client-side; `/version` reports the attached daemon's build version via `GET /api/version`)
- [MODELS.md](MODELS.md): verified Bedrock/Claude model IDs and setup steps, plus local-LLM (LM Studio/vLLM) setup — flags that the newest Claude models (Opus 4.7/4.8, Sonnet 5, Fable 5) aren't reachable through this project's Bedrock provider yet
- Broader unit test coverage (Bedrock/OpenAI-compat translation functions, built-in tools, config validation, session store) so the implementation can be self-verified without a real Bedrock or local-LLM connection

## v0.3.0

- Session list/resume: `GET /api/sessions`, TUI startup picker, Web UI session-switch modal
- `message.user` event so a resumed session replays the user's own prompts, not just the model's answers
- MCP server connection failures are non-fatal (one bad server no longer blocks daemon startup) and a dropped session reconnects automatically on the next call
- Expanded unit test coverage across the daemon, MCP client, and agent packages

## v0.2.0

- Core daemon: HTTP + SSE API over `agent.Loop`, with the TUI rewritten as a client of it
- Web UI served by the daemon (same HTTP/SSE API as the TUI)
- MCP client integration (stdio servers, `mcp__<server>__<tool>` namespacing, permission-gated)
- Skills (progressive disclosure via SKILL.md + the `Skill` tool)
- Background Task Manager (concurrent sub-agents, `task.spawned`/`task.status` events)

## v0.1.0

- Initial MVP: Bedrock + OpenAI-compat providers, built-in tools (read/write/edit/bash/glob/grep), Bubble Tea TUI, macOS/Windows packaging
