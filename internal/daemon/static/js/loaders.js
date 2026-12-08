import { tellWindowTranslate } from './translate.js';
import { agentSelectEl, appVersionEl } from './dom.js';
import { app, session, settingsCurrent } from './state.js';
import * as apiClient from './api.js';
import { appendError } from './transcript.js';
import { askConfirm } from './prompt.js';
import { renderStatusBar, renderPermissionStatus, renderAutoDelegate, renderWorkspace, renderMCPServers } from './render.js';

export async function loadAgents() {
  try {
    app.agents = await apiClient.getAgents();
  } catch (err) {
    app.agents = [];
  }
  agentSelectEl.innerHTML = '';
  for (const a of app.agents) {
    const opt = document.createElement('option');
    opt.value = a.name;
    // The model is the part that decides cost and capability, so it goes
    // in the option text itself; the description is long and varies
    // wildly in length, so it goes in the tooltip instead of pushing the
    // model off the end of a narrow dropdown.
    opt.textContent = a.model ? `${a.name} (${a.model})` : a.name;
    if (a.description) opt.title = a.description;
    agentSelectEl.appendChild(opt);
  }
  if (session.currentAgent) agentSelectEl.value = session.currentAgent;
}

// cycleAgent switches to the next (or previous) agent in the dropdown, the
// Web UI counterpart of the TUI's Tab key. The switch itself goes through
// the daemon, so currentAgent updates from the agent.switched event like
// every other client's does.
export async function cycleAgent(step) {
  if (!session.sessionID || app.agents.length < 2) return;
  const idx = app.agents.findIndex(a => a.name === session.currentAgent);
  const next = app.agents[((idx < 0 ? 0 : idx) + step + app.agents.length) % app.agents.length];
  if (!next || next.name === session.currentAgent) return;
  try {
    await apiClient.switchAgent(session.sessionID, next.name);
  } catch (err) {
    appendError(`failed to switch agent: ${err}`);
  }
}

// The daemon's version, shown next to the name in the header. Failure is
// silent: a missing version number is not worth an error line in the
// transcript, and every other part of the page works without it.
export async function loadVersion() {
  try {
    const v = await apiClient.getVersion();
    appVersionEl.textContent = v.version ? `v${v.version}` : '';
    appVersionEl.title = `daemon version ${v.version || '(unknown)'}`;
  } catch (err) {
    appVersionEl.textContent = '';
  }
}

export async function loadCommands() {
  try {
    app.customCommands = await apiClient.getCommands();
  } catch (err) {
    app.customCommands = [];
  }
}

// Skills are loaded for the same reason commands are: to complete a
// "/<name>" without having to already know it. A daemon that cannot
// answer simply has none, which is not a failure worth reporting.
export async function loadSkills() {
  try {
    app.skills = await apiClient.getSkills();
  } catch (err) {
    app.skills = [];
  }
}

// The commands the daemon answers itself, so they complete like a skill
// does. A daemon too old to have the endpoint simply offers fewer names.
export async function loadSlashCommands() {
  try {
    app.slashCommands = await apiClient.getSlashCommands();
  } catch (err) {
    app.slashCommands = [];
  }
}

export async function loadSettings() {
  try {
    const s = await apiClient.getSettings();
    // The switches settings.changed carries, only from a read at least as
    // new as what an announcement has already drawn: see settingsCurrent.
    // The page opens the conversation's stream after this read today, so
    // no announcement is drawn before it; the read is numbered so that
    // holds whatever order the page starts in.
    if (settingsCurrent(s)) {
      app.autoCompactEnabled = s.auto_compact_enabled;
      app.showTPS = s.show_tps;
      if (typeof s.show_thinking === 'boolean') app.showThinking = s.show_thinking;
      if (typeof s.show_timestamps === 'boolean') app.showTimestamps = s.show_timestamps;
      app.autoDelegate = !!s.auto_delegate;
      app.autoDelegateAgent = s.auto_delegate_agent || '';
      app.autoDelegateMatch = s.auto_delegate_match || [];
      app.smartAgent = !!s.smart_agent;
      app.browser = !!s.browser;
      app.browserRestore = s.browser_restore !== false;
      app.ssh = !!s.ssh;
      app.sshRestore = s.ssh_restore !== false;
      app.powershell = !!s.powershell;
      app.rdp = !!s.rdp;
      app.apps = !!s.apps;
      app.orchestrate = !!s.orchestrate;
      app.modelInvocable = !!s.model_invocable;
      app.skipPermissions = !!s.skip_permissions;
      app.keepGoing = s.keep_going !== false;
      app.foldThinking = s.fold_thinking !== false;
      if (typeof s.repeat_limit === 'number') app.repeatLimit = s.repeat_limit;
      if (typeof s.auto_compact_percent === 'number') app.autoCompactPercent = s.auto_compact_percent;
    }
    app.browserAvailable = s.browser_available !== false;
    app.browserImport = s.browser_import || null;
    app.sshAvailable = s.ssh_available !== false;
    app.powershellAvailable = s.powershell_available === true;
    app.rdpAvailable = s.rdp_available === true;
    app.appsAvailable = s.apps_available === true;
    app.appsReason = typeof s.apps_reason === 'string' ? s.apps_reason : '';
    app.appsSupported = s.apps_supported === true;
    app.appsRequestable = s.apps_requestable === true;
    if (typeof s.translate_agent === 'string') app.translateAgent = s.translate_agent;
    if (typeof s.translate_target === 'string' && s.translate_target) app.translateTarget = s.translate_target;
    tellWindowTranslate();
    app.modelCommands = Array.isArray(s.model_commands) ? s.model_commands : [];
    app.orchestrateRoster = s.orchestrate_roster || [];
    app.museProfiles = Array.isArray(s.muse_profiles) ? s.muse_profiles : [];
    app.foldProfiles = Array.isArray(s.fold_profiles) ? s.fold_profiles : null;
    app.permissionRules = s.permission_rules || {};
    app.canEditPermissions = !!s.can_edit_permissions;
  } catch (err) {
    // keep defaults
  }
  renderStatusBar();
  renderPermissionStatus();
  renderAutoDelegate();
}

// loadWorkspace reads the directory the current session works in and puts
// it in the header.
//
// A read, not a write. The workspace has been per-session since v0.39, so
// opening a conversation does not move anything — the daemon already knows
// which directory that session belongs to, and this asks it. Switching
// used to POST the session's own path back to the daemon purely to update
// this label, which was a no-op that could still fail: the daemon refuses
// a workspace change while that session has a turn in flight, so opening a
// conversation that was working left the header naming the *previous*
// session's project. That is "the workspace at the top sometimes doesn't
// switch".
//
// The reply is dropped if the session moved on while it was in flight.
// Switching quickly through three sessions starts three of these, and
// which one paints last is otherwise decided by the network.
export async function loadWorkspace() {
  const asked = session.sessionID;
  let w = null;
  try {
    w = await apiClient.getWorkspace(asked);
  } catch (err) {
    // Nothing to add: the header keeps whatever it had, which for a
    // session switch is the path the listing already carried.
  }
  if (asked !== session.sessionID) return;
  if (w) {
    app.workspacePath = w.path || '';
    app.canBrowseWorkspace = !!w.can_browse;
    app.canRevealWorkspace = !!w.can_reveal;
  } else if (!app.workspacePath) {
    app.canBrowseWorkspace = false;
    app.canRevealWorkspace = false;
  }
  renderWorkspace();
}

export async function loadMCPServers() {
  try {
    app.mcpServers = await apiClient.getMCPServers();
  } catch (err) {
    app.mcpServers = [];
  }
  renderMCPServers();
}

// The confirmation for the reconnect control in the MCP panel. A const,
// not an inline string, so the exact words the person answers are the
// thing a test can read: the requirement here is wording ("machine-wide,
// not per row"), and wording tested anywhere else would be tested through
// a stub that never sees it.
export const mcpResetConfirmText =
  'Reconnect ALL MCP servers?\n\n/reset-mcp closes every server and deregisters every mcp__ tool ' +
  'for every conversation on this machine, then reconnects from the current configuration. ' +
  'This is not a per-server retry: a server that is down has a retry button of its own.';

// retryMCPServer sends "/reset-mcp <server>" from the current session: that
// server alone is closed and connected again, with the configuration it
// is running, and the others stay connected. No confirmation, because the
// button is only on a server that is not working, and nothing else is
// touched. The reply, and the light moving, are the answer.
export async function retryMCPServer(name) {
  if (!session.sessionID) {
    appendError('no session is open to send /reset-mcp from');
    return;
  }
  try {
    await apiClient.sendChatMessage(session.sessionID, `/reset-mcp ${name}`);
  } catch (err) {
    appendError(`could not retry MCP server ${name}: ${err}`);
  }
}

// resetMCPServers sends /reset-mcp from the current session. The command
// itself is daemon-side (see routeResetMCP: stop the servers, re-read
// their configuration, reconnect), so the client needs no new endpoint —
// a chat message carrying the slash command, which is also why this works
// unchanged in the desktop window serving the same assets.
export async function resetMCPServers() {
  if (!session.sessionID) {
    appendError('no session is open to send /reset-mcp from');
    return;
  }
  if (!await askConfirm('Reconnect MCP servers?', mcpResetConfirmText)) return;
  try {
    await apiClient.sendChatMessage(session.sessionID, '/reset-mcp');
  } catch (err) {
    appendError(`could not reset MCP servers: ${err}`);
  }
}
