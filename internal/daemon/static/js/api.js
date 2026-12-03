// The one HTTP layer. Every request to the daemon goes through api() or
// uploadFile() below, and every URL template lives in exactly one of the
// named wrappers in this file — nothing outside this module builds a
// `/api/...` string.

export class ApiError extends Error {
  // data is the daemon's JSON error body when it sent one, so a caller can
  // act on what the refusal says rather than only print it — the workspace
  // switch reads the list of sessions that are holding it up.
  constructor(status, message, data) {
    super(message);
    this.status = status;
    this.data = data || null;
  }
}

// isHeld is the 409 that must not be queued: a command the daemon
// refuses to hand to a running turn, which the caller has to show.
//
// Told apart by a field rather than by the status, because the ordinary
// 409 means the opposite — "a turn is running, send this again when it
// ends" — and answering both the same way is how /clear typed during a
// long turn vanished and then arrived minutes later.
export const isHeld = (err) => err instanceof ApiError && err.status === 409 &&
  !!(err.data && err.data.held);

// isNotPending identifies the daemon saying the question an answer was for
// is not waiting on one: answered already, or left in the log by a turn
// that ended without resolving it.
export const isNotPending = (err) => err instanceof ApiError && err.status === 404;

// isBusy identifies the one status the caller usually has to treat
// differently: the daemon already has a turn running for this session, so
// the request is queue material, not a failure to report.
export const isBusy = (err) => err instanceof ApiError && err.status === 409 &&
  !(err.data && err.data.held);

// refuseResolvablePath stops a request whose path a URL would read
// differently from the way it was written.
//
// A browser resolves a "." or ".." segment away before the request is
// sent, so an id that is one sends the request to another route: DELETE
// /api/sessions/{id}/tasks/.. is DELETE /api/sessions/{id}, which deletes
// the conversation. It reads "%2e" as a dot and a backslash as a slash.
// It drops a tab, newline or carriage return wherever one is, so ".\t."
// is "..", and spaces and control characters at either end. An empty
// segment is a missing id. Checked here, for every request whatever built
// its path, so a wrapper that put an id in unencoded cannot do it. (Found
// by review, in three rounds.)
function refuseResolvablePath(path) {
  const p = String(path);
  const refuse = () => {
    throw new ApiError(400, `refusing to send ${JSON.stringify(p)}: a browser would read its path differently`);
  };
  if (/[\u0000-\u001f\u007f]/.test(p) || p !== p.trim()) refuse();
  if (p === '/') return;
  const segments = p.split(/[?#]/, 1)[0].split(/[/\\]/);
  for (let i = 1; i < segments.length; i++) {
    const seg = segments[i].toLowerCase().replace(/%2e/g, '.');
    if (seg === '' || seg === '.' || seg === '..') refuse();
  }
}

export async function api(method, path, body) {
  refuseResolvablePath(path);
  const resp = await fetch(path, {
    method,
    headers: body ? { 'Content-Type': 'application/json' } : undefined,
    body: body ? JSON.stringify(body) : undefined,
  });
  if (!resp.ok) {
    const text = await resp.text().catch(() => '');
    let data = null;
    try { data = JSON.parse(text); } catch { /* plain-text error; the message is all there is */ }
    const detail = (data && typeof data.error === 'string') ? data.error : text;
    throw new ApiError(resp.status, `${method} ${path}: ${resp.status} ${detail}`, data);
  }
  if (resp.status === 204) return null;
  const ct = resp.headers.get('content-type') || '';
  return ct.includes('application/json') ? resp.json() : null;
}

// uploadFile posts one dropped file to the daemon and returns its absolute
// server-side path — the model reads it with its own file tools; there's no
// separate "attachment" wire concept. Kept out of api() proper: multipart
// bodies skip the JSON content-type/encoding that every other call needs.
export async function uploadFile(sessionID, file) {
  const path = `/api/sessions/${sessionID}/uploads`;
  refuseResolvablePath(path);
  const form = new FormData();
  form.append('file', file, file.name);
  const resp = await fetch(path, { method: 'POST', body: form });
  if (!resp.ok) {
    const text = await resp.text().catch(() => '');
    throw new ApiError(resp.status, `${resp.status} ${text}`);
  }
  const data = await resp.json();
  return data.path;
}

export const getAgents = () => api('GET', '/api/agents');
export const getCommands = () => api('GET', '/api/commands');
export const getSkills = () => api('GET', '/api/skills');
export const getSlashCommands = () => api('GET', '/api/slash-commands');
export const setKeepGoing = (enabled) => api('POST', '/api/settings/keep-going', { enabled });
export const setFoldThinking = (enabled) => api('POST', '/api/settings/fold-thinking', { enabled });
export const setRepeatLimit = (limit) => api('POST', '/api/settings/repeat-limit', { limit });
export const getSettings = () => api('GET', '/api/settings');
export const getVersion = () => api('GET', '/api/version');
// Updating. The check is a request to GitHub made through the daemon, so
// it takes as long as that does; the install downloads tens of megabytes
// and then starts an installer, which is why it is its own call and not a
// flag on the first one.
export const checkUpdate = () => api('GET', '/api/update');
export const installUpdate = () => api('POST', '/api/update/install');
// The workspace is per-session, so which session is asking is part of the
// question. Without it the daemon can only answer with the default a new
// session would start in, which is not what the header should be showing.
export const getWorkspace = (sessionID) =>
  api('GET', '/api/workspace' + (sessionID ? `?session=${encodeURIComponent(sessionID)}` : ''));
// sessionID is what lets the daemon record the move on the session, so the
// session list keeps naming where the conversation is and re-selecting it
// later doesn't put the workspace back where the session was created.
export const setWorkspace = (path, sessionID) => api('POST', '/api/workspace', { path, session_id: sessionID });
export const browseWorkspace = (start) => api('POST', '/api/workspace/browse', { start });
export const getMCPServers = () => api('GET', '/api/mcp-servers');


export const getSessions = () => api('GET', '/api/sessions');
export const getUsage = (window) => api('GET', `/api/usage?window=${encodeURIComponent(window)}`);
export const createSession = (agent) => api('POST', '/api/sessions', { agent });
export const renameSession = (id, title) => api('POST', `/api/sessions/${id}/rename`, { title });
export const forkSession = (id) => api('POST', `/api/sessions/${id}/fork`);
export const deleteSession = (id) => api('DELETE', `/api/sessions/${id}`);
export const deleteAllSessions = () => api('DELETE', '/api/sessions');
export const reorderSessions = (ids) => api('POST', '/api/sessions/order', { ids });
export const getGroups = () => api('GET', '/api/sessions/groups');
export const setGroups = (names, rename) => api('POST', '/api/sessions/groups', rename ? { names, rename } : { names });
export const setSessionGroup = (id, group) => api('POST', `/api/sessions/${id}/group`, { group });

export const switchAgent = (sessionID, agent) => api('POST', `/api/sessions/${sessionID}/agent`, { agent });
export const sendChatMessage = (sessionID, text, images) =>
  api('POST', `/api/sessions/${sessionID}/messages`, (images && images.length) ? { text, images } : { text });
export const cancelTask = (taskID) => api('POST', `/api/tasks/${taskID}/cancel`, {});
// pathSegment is an id as one segment of a URL path. Encoding keeps a
// slash or a question mark in an id from becoming part of the route; a
// dot segment, which encoding leaves alone, is refused by
// refuseResolvablePath like any other.
function pathSegment(id) {
  return encodeURIComponent(String(id ?? ''));
}

// Removing a row from a conversation's task panel: the task is stopped if
// it is still running, and its conversation is deleted with everything
// under it. The second removes every row the panel has.
export const deleteTask = async (sessionID, taskID) =>
  api('DELETE', `/api/sessions/${pathSegment(sessionID)}/tasks/${pathSegment(taskID)}`);
export const deleteAllTasks = async (sessionID) => api('DELETE', `/api/sessions/${pathSegment(sessionID)}/tasks`);
export const revealWorkspace = (sessionID) =>
  api('POST', '/api/workspace/reveal' + (sessionID ? `?session=${encodeURIComponent(sessionID)}` : ''), {});
export const cancelSessionTurn = (sessionID) => api('POST', `/api/sessions/${sessionID}/cancel`, {});
// Lets go of the synchronous sub-agent blocking a turn: it keeps working
// as a background task, and the turn carries on without it.
export const detachSessionChild = (sessionID) => api('POST', `/api/sessions/${sessionID}/detach`, {});
export const resolvePermissionRequest = (sessionID, id, allow, scope) =>
  api('POST', `/api/sessions/${sessionID}/permissions/${id}`, { allow, scope });
export const answerQuestion = (sessionID, id, answer) =>
  api('POST', `/api/sessions/${sessionID}/input/${id}`, { answer });

export const setAutoDelegate = (patch) => api('POST', '/api/settings/auto-delegate', patch);
export const setSmartAgent = (enabled) => api('POST', '/api/settings/smart-agent', { enabled });
export const setBrowser = (enabled) => api('POST', '/api/settings/browser', { enabled });
export const setSSH = (enabled) => api('POST', '/api/settings/ssh', { enabled });
export const setSSHRestore = (enabled) => api('POST', '/api/settings/ssh-restore', { enabled });
export const setBrowserRestore = (enabled) => api('POST', '/api/settings/browser-restore', { enabled });
export const listSSH = () => api('GET', '/api/ssh');
export const closeSSH = (session, terminal) => api('DELETE', `/api/sessions/${encodeURIComponent(session)}/ssh/${encodeURIComponent(terminal)}`, {});
export const setPowerShell = (enabled) => api('POST', '/api/settings/powershell', { enabled });
export const setRDP = (enabled) => api('POST', '/api/settings/rdp', { enabled });
export const setTranslate = (agent, target) => api('POST', '/api/settings/translate', { agent, target });

// translateStream posts a selection to translate and hands each line of
// the answer to onLine as it arrives (docs/API.md, "Translate"). An engine
// that cannot read a body as it arrives reads it whole; the lines are the
// same, only later.
export async function translateStream(text, onLine, signal) {
  const path = '/api/translate';
  refuseResolvablePath(path);
  const resp = await fetch(path, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ text }),
    signal,
  });
  if (!resp.ok) {
    const body = await resp.text().catch(() => '');
    let data = null;
    try { data = JSON.parse(body); } catch { /* plain text */ }
    throw new ApiError(resp.status, (data && typeof data.error === 'string') ? data.error : body || `${resp.status}`, data);
  }
  const each = (raw) => {
    const line = raw.trim();
    if (!line) return;
    let v = null;
    try { v = JSON.parse(line); } catch { return; }
    onLine(v);
  };
  const reader = resp.body && typeof resp.body.getReader === 'function' ? resp.body.getReader() : null;
  if (!reader) {
    for (const raw of String(await resp.text()).split('\n')) each(raw);
    return;
  }
  const dec = new TextDecoder();
  let buf = '';
  for (;;) {
    const { value, done } = await reader.read();
    if (done) break;
    buf += dec.decode(value, { stream: true });
    let i;
    while ((i = buf.indexOf('\n')) >= 0) {
      each(buf.slice(0, i));
      buf = buf.slice(i + 1);
    }
  }
  each(buf);
}
// Apps on this computer: application windows on the machine the daemon
// runs on, connected to a conversation by the person (docs/API.md, "Apps
// on this computer"). Only the person connects and only the person lets
// go of a hold; the daemon checks that the request comes from someone at
// the computer, so these are called from a click or a key and nothing
// else.
export const setApps = (enabled) => api('POST', '/api/settings/apps', { enabled });
export const listApps = () => api('GET', '/api/apps');
export const listAppWindows = () => api('GET', '/api/apps/windows');
export const getSessionApps = (sessionID) => api('GET', `/api/sessions/${pathSegment(sessionID)}/apps`);
export const connectApp = (sessionID, token) =>
  api('POST', `/api/sessions/${pathSegment(sessionID)}/apps/connect`, { token });
export const holdApp = (sessionID, appID, held) =>
  api('POST', `/api/sessions/${pathSegment(sessionID)}/apps/${pathSegment(appID)}/hold`, { held });
export const disconnectApp = (sessionID, appID) =>
  api('DELETE', `/api/sessions/${pathSegment(sessionID)}/apps/${pathSegment(appID)}`, {});
export const listPowerShell = () => api('GET', '/api/powershell');
export const closePowerShell = (session, terminal) => api('DELETE', `/api/sessions/${encodeURIComponent(session)}/powershell/${encodeURIComponent(terminal)}`, {});
export const importBrowserProfile = () => api('POST', '/api/browser/import');
export const setOrchestrate = (enabled) => api('POST', '/api/settings/orchestrate', { enabled });
export const setModelInvocable = (enabled) => api('POST', '/api/settings/model-invocable', { enabled });
export const archiveSession = (id) => api('POST', `/api/sessions/${id}/archive`);
export const retrieveSession = (id) => api('POST', `/api/sessions/${id}/retrieve`);
export const getEffort = (id) => api('GET', `/api/sessions/${id}/effort`);
export const setEffort = (id, level) => api('POST', `/api/sessions/${id}/effort`, { level });
export const getArchivedSessions = () => api('GET', '/api/sessions?archived=1');
// The daemon-wide default, still written to config.json. What a
// conversation that has not answered for itself follows.
export const setSkipPermissions = (enabled) => api('POST', '/api/permissions/skip', { enabled });

// The four switches for one conversation. enabled null clears this
// session's own answer, so the daemon default applies again.
// Work booked for later. The list on open; after that the schedule.*
// events on the conversation's own stream.
export const listSchedules = (sessionID) => api('GET', `/api/sessions/${sessionID}/schedules`);
export const bookSchedule = (sessionID, when, prompt, repeat = {}) =>
  api('POST', `/api/sessions/${sessionID}/schedules`, { when, prompt, ...repeat });
// What the daemon would read that time as, without booking anything. The
// page does not parse times itself: two parsers that disagree about
// "내일 아침" is the bug the echo exists to prevent.
export const previewSchedule = (when) => api('POST', '/api/schedules/preview', { when });
export const markScheduleSeen = (sessionID, id) =>
  api('POST', `/api/sessions/${sessionID}/schedules/${id}/seen`);
export const renameSchedule = (sessionID, id, name) =>
  api('POST', `/api/sessions/${sessionID}/schedules/${id}/rename`, { name });
export const deleteSchedule = (sessionID, id) =>
  api('DELETE', `/api/sessions/${sessionID}/schedules/${id}`);

export const getSessionPermissions = (sessionID) =>
  api('GET', `/api/sessions/${sessionID}/permissions`);
export const setSessionPermission = (sessionID, name, enabled) =>
  api('POST', `/api/sessions/${sessionID}/permissions`, { switch: name, enabled });
export const forgetOutside = (sessionID, cls) =>
  api('POST', `/api/sessions/${sessionID}/permissions/forget`, { class: cls });
export const addPermissionRule = (tool, match, decision) =>
  api('POST', '/api/permissions/rules', { tool, match, decision });
export const removePermissionRule = (tool, match, decision) =>
  api('POST', '/api/permissions/rules/remove', { tool, match, decision });
