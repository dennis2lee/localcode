// Apps on this computer: application windows on the machine the daemon
// runs on, which the person connects to a conversation and the model then
// reads and works in. Two things here:
//
// * the right panel's Apps section: one row per connected window, with
//   Hold (or Release) and Disconnect, and "+ connect app" under them;
// * the picker: every window on this computer, filtered as the person
//   types, with the ones the daemon refuses greyed and their reasons.
//
// Connecting a window and letting go of a hold are the person's acts. The
// daemon refuses either unless a key or a click at the computer came just
// before it, so both are only ever sent from a click or a key here, never
// from anything the page does on its own.
//
// The section polls the conversation's apps (GET /api/sessions/{id}/apps)
// every POLL_MS while it is shown. The poll is also how the daemon knows
// a person has the conversation on screen, which is when the model is
// offered the apps tool at all, so it goes on while the right panel is
// collapsed: the model's first action in an app brings the panel back
// (noteAppsToolCall), which it could not do if hiding the panel had
// taken the tool away.
//
// Window titles and program names come from other programs, and a title
// can be anything its window likes. Every one is drawn with textContent,
// never as markup.

import { app, session } from './state.js';
import * as apiClient from './api.js';
import { inputEl } from './dom.js';
import { expandPanel } from './resize.js';
import { Modal } from './modal.js';

const el = (id) => document.getElementById(id);

// How often the section asks. The daemon offers the model the apps tool
// while a poll came within the last 6 seconds, so this stays well inside
// that.
export const POLL_MS = 2000;

let pollFor = '';      // the conversation polled; '' while the section is hidden
let ticker = null;
let inFlight = false;
let visit = 0;         // moves on with each conversation shown, and when the section goes
let rows = [];         // the conversation's apps, as the last poll had them
let held = new Set();  // the ids the person holds
let available = true;  // what the last poll said
let reason = '';       // why not, when it said not
let failure = '';      // the last Hold, Release or Disconnect that did not go through

// appsShown is whether the Apps section is drawn for the conversation on
// screen: the setting on, and the daemon able to reach this computer's
// windows.
export function appsShown() {
  return !!app.apps && !!app.appsAvailable && !!session.sessionID;
}

// reasonOf is what a refusal says, without the method and path api()
// puts in front of it: the dialog and the section speak to a person, and
// "POST /api/sessions/s-1/apps/connect: 409" is not for them.
export function reasonOf(err) {
  if (err && err.data && typeof err.data.error === 'string' && err.data.error) return err.data.error;
  const msg = String((err && err.message) || err || '');
  const m = /^[A-Z]+ \S+: \d+ ([\s\S]*)$/.exec(msg);
  return (m && m[1].trim()) || msg;
}

function clear(node) {
  if (node) node.textContent = '';
}

// ---- The section ----

function drawError() {
  const e = el('apps-error');
  if (!e) return;
  const lines = [];
  if (!available) lines.push(reason ? `Apps are not available now: ${reason}` : 'Apps are not available now.');
  if (failure) lines.push(failure);
  e.textContent = lines.join('\n');
  e.hidden = lines.length === 0;
}

// stateOf is the row's light: connected, held, ended, or a ring for a
// state the daemon names that is none of those (locked, not responding).
function stateOf(a) {
  if (a.state === 'ended') return 'ended';
  if (held.has(a.id)) return 'held';
  if (!a.state || a.state === 'connected') return 'connected';
  return 'other';
}

function whyOf(a, state) {
  if (state === 'ended') {
    const why = String(a.ended || '').replace(/^ended:\s*/i, '');
    return why ? `ended: ${why}` : 'ended';
  }
  if (state === 'held') return 'held: the model can neither read nor act here until you release it';
  if (state === 'other') return a.reason ? `${a.state}: ${a.reason}` : String(a.state);
  return '';
}

function rowFor(a) {
  const state = stateOf(a);
  const row = document.createElement('div');
  row.className = 'app-row' + (state === 'ended' ? ' ended' : '');

  const head = document.createElement('div');
  head.className = 'head';
  const dot = document.createElement('span');
  dot.className = 'ssh-dot' + (state === 'other' ? '' : ` ${state}`);
  const title = document.createElement('span');
  title.className = 'title';
  title.textContent = a.title || a.exe || a.id;
  head.append(dot, title);
  row.appendChild(head);

  // The program, which is what the permission rules name, and the id,
  // which is what the model and /apps hold <id> name.
  const exe = document.createElement('div');
  exe.className = 'exe';
  exe.textContent = [a.exe, a.id].filter(Boolean).join(' · ');
  row.appendChild(exe);
  row.title = [a.title, a.path || a.exe].filter(Boolean).join('\n');

  const why = whyOf(a, state);
  if (why) {
    const w = document.createElement('div');
    w.className = 'why';
    w.textContent = why;
    row.appendChild(w);
  }

  const actions = document.createElement('div');
  actions.className = 'actions';
  if (state !== 'ended') {
    const on = held.has(a.id);
    const hold = document.createElement('button');
    hold.className = 'icon-btn apps-hold';
    hold.textContent = on ? 'Release' : 'Hold';
    hold.setAttribute('aria-pressed', String(on));
    hold.title = on
      ? 'let the model read and work in this window again'
      : 'keep the model out of this window, reading included, until you release it';
    hold.addEventListener('click', () => setHold(a.id, !on, hold));
    actions.appendChild(hold);
  }
  const off = document.createElement('button');
  off.className = 'icon-btn apps-disconnect';
  off.textContent = state === 'ended' ? 'Remove' : 'Disconnect';
  off.title = state === 'ended' ? 'remove this row' : 'disconnect this window from the conversation; the window stays open';
  off.addEventListener('click', () => disconnect(a.id, off));
  actions.appendChild(off);
  row.appendChild(actions);
  return row;
}

function draw() {
  const list = el('apps-list');
  if (!list) return;
  clear(list);
  if (!pollFor) {
    drawError();
    return;
  }
  if (rows.length === 0) {
    const none = document.createElement('div');
    none.className = 'none';
    none.textContent = 'No app connected. Press + connect app, or type /connect-app.';
    list.appendChild(none);
  }
  for (const a of rows) list.appendChild(rowFor(a));
  drawError();
}

// applyAppsState takes in a poll's answer: {available, reason?, apps,
// held?}. A row may also say it is held itself.
export function applyAppsState(res) {
  available = res.available !== false;
  reason = typeof res.reason === 'string' ? res.reason : '';
  const list = Array.isArray(res.apps) ? res.apps : [];
  rows = list.filter((a) => a && typeof a.id === 'string' && a.id !== '');
  held = new Set([
    ...(Array.isArray(res.held) ? res.held.filter((id) => typeof id === 'string') : []),
    ...rows.filter((a) => a.held === true).map((a) => a.id),
  ]);
  draw();
}

async function poll() {
  if (!pollFor || inFlight) return;
  const id = pollFor;
  const asked = visit;
  inFlight = true;
  try {
    const res = await apiClient.getSessionApps(id);
    if (asked !== visit) return;
    applyAppsState(res || {});
  } catch (err) {
    if (asked !== visit) return;
    available = false;
    reason = reasonOf(err);
    draw();
  } finally {
    // An answer for a conversation left behind does not clear the flag
    // of the poll that came after it.
    if (asked === visit) inFlight = false;
  }
}

function tick() {
  if (!appsShown() || session.sessionID !== pollFor) {
    renderAppsPanel();
    return;
  }
  poll();
}

function stopTicker() {
  if (ticker) clearInterval(ticker);
  ticker = null;
}

async function setHold(appID, want, btn) {
  const id = pollFor;
  const asked = visit;
  if (btn) btn.disabled = true;
  try {
    await apiClient.holdApp(id, appID, want);
    if (asked !== visit) return;
    if (want) held.add(appID);
    else held.delete(appID);
    failure = '';
  } catch (err) {
    if (asked !== visit) return;
    // A release needs the person at the computer, as connecting does,
    // and the daemon says so when it refuses: that is the line shown.
    failure = `${want ? 'Not held' : 'Not released'}: ${reasonOf(err)}`;
  }
  draw();
  poll();
}

async function disconnect(appID, btn) {
  const id = pollFor;
  const asked = visit;
  if (btn) btn.disabled = true;
  try {
    await apiClient.disconnectApp(id, appID);
    if (asked !== visit) return;
    rows = rows.filter((a) => a.id !== appID);
    held.delete(appID);
    failure = '';
  } catch (err) {
    if (asked !== visit) return;
    failure = `Not disconnected: ${reasonOf(err)}`;
  }
  draw();
  poll();
}

// renderAppsPanel shows or hides the section and follows the conversation
// on screen. Called when the setting changes, when a conversation opens,
// and once the page has the settings.
export function renderAppsPanel() {
  const shown = appsShown();
  const section = el('apps-section');
  if (section) section.hidden = !shown;
  const id = shown ? session.sessionID : '';
  if (id !== pollFor) {
    // A picker opened over the conversation left behind connects to
    // nothing: a window is connected to the conversation it was picked
    // for, or to none.
    if (appsPicker.isOpen) closeAppsPicker();
    pollFor = id;
    visit++;
    rows = [];
    held = new Set();
    available = true;
    reason = '';
    failure = '';
    inFlight = false;
    stopTicker();
    if (id) {
      ticker = setInterval(tick, POLL_MS);
      poll();
    }
  }
  // A picker open for a setting that has just gone off connects nothing.
  if (!shown && appsPicker.isOpen) closeAppsPicker();
  draw();
}

// ---- The model's first action ----

// The actions that click, type or otherwise change a window. Reading
// (list, read, find, text, screenshot, wait) is left out: the panel comes
// into view when the model starts to act, which is when Hold matters.
const ACTING = new Set([
  'invoke', 'toggle', 'expand', 'collapse', 'select', 'focus', 'set_value',
  'click', 'drag', 'scroll', 'type', 'key',
]);

// LIVE_MS is how old a tool call may be and still be the model working
// now rather than the replay of a conversation opened again. The daemon
// is on this computer (apps are loopback only), so the two clocks agree.
const LIVE_MS = 30000;

// The windows the panel has been brought into view for, by conversation
// and app: once each, so a person who hides the panel again is not
// overruled on every click that follows.
const revealed = new Set();

// noteAppsToolCall is told of every tool call the transcript draws, with
// the time the daemon logged it, and shows the right panel the first time
// the model acts in an app, if the panel was hidden.
export function noteAppsToolCall(name, inputJSON, timestamp) {
  if (name !== 'apps' || !appsShown()) return;
  let input;
  try {
    input = typeof inputJSON === 'string' ? JSON.parse(inputJSON || '{}') : inputJSON;
  } catch (err) {
    return;
  }
  if (!input || typeof input !== 'object' || !ACTING.has(String(input.action || ''))) return;
  const at = Date.parse(timestamp || '');
  if (!Number.isFinite(at) || Math.abs(Date.now() - at) > LIVE_MS) return;
  const appID = typeof input.app === 'string' && input.app ? input.app : (rows.length === 1 ? rows[0].id : '');
  const key = `${session.sessionID}/${appID}`;
  if (revealed.has(key)) return;
  revealed.add(key);
  expandPanel('right');
}

// ---- The picker ----

export const appsPicker = new Modal(el('apps-modal'));

let windows = [];      // what the daemon listed, refused ones included
let shownWindows = []; // the ones the filter leaves, in order
let selected = '';     // the token of the selected window
let listAsked = 0;     // numbers each listing, so a slow one does not draw over a later one
let listed = false;    // a listing has come back since the picker opened
let connecting = false;

// appsPickerFilter reads the two forms that open the picker,
// "/connect-app [filter]" and "/apps connect [filter]", and returns the
// filter ('' for none), or null for anything else: the rest of /apps is
// the daemon's.
export function appsPickerFilter(text) {
  const m = /^\/(?:connect-app|apps[ \t]+connect)(?=\s|$)([\s\S]*)$/i.exec(String(text || '').trim());
  return m ? m[1].trim() : null;
}

// appsPickerRefusal is why the picker cannot open now, or ''.
export function appsPickerRefusal() {
  if (!session.sessionID) return 'No conversation is open.';
  if (!app.apps) return 'Apps on this computer is off. Turn it on in Settings, Tools, or with /apps on.';
  if (!app.appsAvailable) {
    return app.appsReason
      ? `Apps on this computer is not available here: ${app.appsReason}`
      : 'Apps on this computer is not available here.';
  }
  return '';
}

function setNote(text, kind) {
  const note = el('apps-modal-note');
  if (!note) return;
  note.textContent = text || '';
  note.classList.toggle('err', kind === 'err');
}

function matches(w, words) {
  if (words.length === 0) return true;
  const hay = `${w.title || ''} ${w.exe || ''} ${w.path || ''}`.toLowerCase();
  return words.every((word) => hay.includes(word));
}

const selectable = (w) => !!w && !w.refused && typeof w.token === 'string' && w.token !== '';

function windowRow(w) {
  const on = selectable(w) && w.token === selected;
  const row = document.createElement('div');
  row.className = 'apps-window' + (w.refused ? ' refused' : '') + (on ? ' selected' : '');
  row.setAttribute('role', 'option');
  row.setAttribute('aria-selected', String(on));
  if (w.refused) row.setAttribute('aria-disabled', 'true');
  // The full path where the program is, as the tooltip: two programs can
  // share an image name, and the path is what tells them apart.
  row.title = w.path || w.exe || '';

  const line = document.createElement('div');
  line.className = 'line';
  const title = document.createElement('span');
  title.className = 'title';
  title.textContent = w.title || '(no title)';
  const exe = document.createElement('span');
  exe.className = 'exe';
  exe.textContent = [w.exe, w.minimized ? 'minimized' : ''].filter(Boolean).join(' · ');
  line.append(title, exe);
  row.appendChild(line);

  if (w.refused) {
    const why = document.createElement('div');
    why.className = 'reason';
    why.textContent = `Cannot be connected: ${w.refused}`;
    row.appendChild(why);
  } else if (w.warn) {
    const warn = document.createElement('div');
    warn.className = 'warn';
    warn.textContent = w.warn;
    row.appendChild(warn);
  }

  if (selectable(w)) {
    row.addEventListener('click', () => {
      selected = w.token;
      drawWindows();
    });
    row.addEventListener('dblclick', () => {
      selected = w.token;
      connectSelected();
    });
  }
  return row;
}

function filterWords() {
  const f = el('apps-filter');
  return String((f && f.value) || '').trim().toLowerCase().split(/\s+/).filter(Boolean);
}

function drawWindows() {
  const box = el('apps-windows');
  if (!box) return;
  clear(box);
  shownWindows = windows.filter((w) => matches(w, filterWords()));
  if (!shownWindows.some((w) => selectable(w) && w.token === selected)) {
    const first = shownWindows.find(selectable);
    selected = first ? first.token : '';
  }
  for (const w of shownWindows) box.appendChild(windowRow(w));
  if (listed && shownWindows.length === 0) {
    const none = document.createElement('div');
    none.className = 'none';
    const f = el('apps-filter');
    none.textContent = windows.length
      ? `No window matches "${(f && f.value.trim()) || ''}".`
      : 'No window on this computer can be listed.';
    box.appendChild(none);
  }
  const btn = el('apps-connect');
  if (btn) btn.disabled = connecting || !selected;
}

async function loadWindows() {
  const asked = ++listAsked;
  let list = [];
  let failed = '';
  try {
    const res = await apiClient.listAppWindows();
    list = Array.isArray(res) ? res : (res && Array.isArray(res.windows) ? res.windows : []);
  } catch (err) {
    failed = reasonOf(err);
  }
  if (asked !== listAsked || !appsPicker.isOpen) return;
  listed = true;
  windows = list.filter((w) => w && typeof w === 'object' && (selectable(w) || w.refused));
  setNote(failed ? `The windows could not be listed: ${failed}` : '', failed ? 'err' : '');
  drawWindows();
}

// openAppsPicker opens the picker over this conversation, the filter box
// holding filter. The caller has checked appsPickerRefusal.
export function openAppsPicker(filter = '') {
  const f = el('apps-filter');
  if (f) {
    f.value = filter || '';
  }
  windows = [];
  shownWindows = [];
  selected = '';
  listed = false;
  connecting = false;
  setNote('Looking for windows on this computer…');
  appsPicker.open();
  drawWindows();
  if (f) {
    f.focus();
    // At the end, so what the command filled in is added to rather than
    // replaced by the next key.
    const end = f.value.length;
    if (typeof f.setSelectionRange === 'function') f.setSelectionRange(end, end);
  }
  loadWindows();
}

export function closeAppsPicker() {
  listAsked++;
  appsPicker.close();
  if (inputEl && typeof inputEl.focus === 'function') inputEl.focus();
}

// moveSelection steps through the rows that can be picked, stopping at
// the ends as the TUI's picker does.
function moveSelection(delta) {
  const options = shownWindows.filter(selectable);
  if (options.length === 0) return;
  let i = options.findIndex((w) => w.token === selected);
  i = i < 0 ? 0 : Math.max(0, Math.min(options.length - 1, i + delta));
  selected = options[i].token;
  drawWindows();
}

async function connectSelected() {
  if (connecting) return;
  const w = shownWindows.find((x) => selectable(x) && x.token === selected);
  if (!w) return;
  const id = session.sessionID;
  connecting = true;
  setNote(`Connecting ${w.exe || w.title || 'the window'}…`);
  drawWindows();
  try {
    const res = await apiClient.connectApp(id, w.token);
    connecting = false;
    if (!appsPicker.isOpen) return;
    closeAppsPicker();
    if (res && typeof res.id === 'string' && res.id && id === pollFor) {
      rows = [...rows.filter((a) => a.id !== res.id), res];
      failure = '';
      draw();
    }
    poll();
  } catch (err) {
    connecting = false;
    if (!appsPicker.isOpen) return;
    // In the dialog, where the person is looking: the window is someone
    // else's conversation's, the daemon did not see them at the computer,
    // the window has changed since it was listed.
    setNote(`Not connected: ${reasonOf(err)}`, 'err');
    drawWindows();
  }
}

// initAppsPanel wires the section and the picker. Once, at startup.
export function initAppsPanel() {
  el('apps-connect-btn')?.addEventListener('click', () => {
    const refusal = appsPickerRefusal();
    if (refusal) {
      failure = refusal;
      drawError();
      return;
    }
    openAppsPicker('');
  });
  el('apps-cancel')?.addEventListener('click', closeAppsPicker);
  el('apps-connect')?.addEventListener('click', connectSelected);
  const f = el('apps-filter');
  f?.addEventListener('input', drawWindows);
  f?.addEventListener('keydown', (e) => {
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault();
      moveSelection(e.key === 'ArrowDown' ? 1 : -1);
    } else if (e.key === 'Enter') {
      e.preventDefault();
      connectSelected();
    }
  });
  // Escape cancels from anywhere in the dialog. main.js's own Escape,
  // which stops the turn, stands down while the picker is open: putting
  // away a list you opened is not asking to stop the work behind it.
  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape' && appsPicker.isOpen) {
      if (e.preventDefault) e.preventDefault();
      closeAppsPicker();
    }
  });
}
