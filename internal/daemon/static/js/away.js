// The strip above the transcript: what the model does in conversations
// this window does not show.
//
// * A conversation whose turn works in apps on this computer while no
//   client shows it: its name, the app, Hold (every app of that
//   conversation, at once) and Show.
// * A conversation whose remote desktop call waits for it to be shown
//   again: Windows draws nothing for a connection that is not on screen,
//   so that work cannot go on out of sight. Show.
//
// The strip polls GET /api/away every POLL_MS while apps are on here, or
// this is a desktop window that can show remote desktops. The poll is also
// how the daemon knows a window on this computer is on screen to show
// this, with visible=1 (and rdp=1 from a window that can show remote
// desktops): a turn that started with apps keeps them after the window
// switches to another conversation only while a window draws this strip,
// and a remote desktop call waits only while one does. A page in the
// background says visible=0, so a window nobody can see lets nothing go
// on.
//
// Titles and program names are drawn with textContent, never as markup.

import { app, session } from './state.js';
import { api, holdApp } from './api.js';
import { hasRDPView } from './rdp.js';
import { selectSession } from './sessions.js';

const el = (id) => document.getElementById(id);

// As often as the apps section polls: the daemon keeps a lease while a
// poll came within the last 6 seconds.
export const POLL_MS = 2000;

let ticker = null;
let inFlight = false;
let rows = [];
let failure = '';

// awayWanted is whether this window polls at all.
export function awayWanted() {
  return (!!app.apps && !!app.appsAvailable) || (!!app.rdp && !!app.rdpAvailable && hasRDPView());
}

function visible() {
  return typeof document === 'undefined' || document.visibilityState !== 'hidden';
}

function clear(node) {
  while (node.firstChild) node.removeChild(node.firstChild);
}

function nameOf(r) {
  return r.title || 'Another conversation';
}

function show(id) {
  const s = (app.sessions || []).find((x) => x.id === id);
  selectSession(id, s?.agent, s?.workspace);
  draw();
}

async function hold(r, btn) {
  if (btn) btn.disabled = true;
  failure = '';
  const want = (r.apps || []).filter((a) => !a.held && a.state !== 'ended');
  const failed = [];
  for (const a of want) {
    try {
      await holdApp(r.session, a.id, true);
      a.held = true;
    } catch (err) {
      failed.push(`${a.id}: ${(err && err.message) || err}`);
    }
  }
  if (failed.length) failure = `Not held: ${failed.join('; ')}`;
  draw();
  poll();
}

function rowFor(r) {
  const row = document.createElement('div');
  row.className = `away-row away-${r.kind}`;
  row.dataset.session = r.session;
  const text = document.createElement('span');
  text.className = 'what';
  const name = document.createElement('strong');
  name.textContent = nameOf(r);
  text.appendChild(name);
  if (r.kind === 'apps') {
    const apps = r.apps || [];
    const cur = apps.find((a) => a.id === r.app) || apps[0];
    const allHeld = apps.length > 0 && apps.every((a) => a.held || a.state === 'ended');
    let what = allHeld ? ' is held out of its apps' : ` is working in ${cur ? cur.exe : 'an app'}`;
    if (!allHeld && cur && cur.title) what += ` (${cur.title})`;
    if (r.asking) what += ', waiting for your answer';
    text.appendChild(document.createTextNode(what));
    row.appendChild(text);
    const h = document.createElement('button');
    h.className = 'away-hold';
    h.textContent = allHeld ? 'Held' : 'Hold';
    h.title = 'keep the model out of every app of that conversation until you let go there';
    h.disabled = allHeld;
    h.addEventListener('click', () => hold(r, h));
    row.appendChild(h);
  } else {
    text.appendChild(document.createTextNode(' waits for you to show it, to go on in a remote desktop'));
    row.appendChild(text);
  }
  const s = document.createElement('button');
  s.className = 'away-show';
  s.textContent = 'Show';
  s.title = 'open that conversation';
  s.addEventListener('click', () => show(r.session));
  row.appendChild(s);
  return row;
}

function draw() {
  const bar = el('away-bar');
  if (!bar) return;
  const mine = rows.filter((r) => r.session !== session.sessionID);
  clear(bar);
  for (const r of mine) bar.appendChild(rowFor(r));
  if (failure) {
    const f = document.createElement('div');
    f.className = 'away-error';
    f.textContent = failure;
    bar.appendChild(f);
  }
  bar.hidden = mine.length === 0 && !failure;
}

export async function poll() {
  if (inFlight) return;
  if (!awayWanted()) {
    rows = [];
    draw();
    return;
  }
  inFlight = true;
  const rdp = app.rdp && app.rdpAvailable && hasRDPView() ? 1 : 0;
  try {
    const res = await api('GET', `/api/away?visible=${visible() ? 1 : 0}&rdp=${rdp}`);
    rows = Array.isArray(res && res.rows) ? res.rows : [];
  } catch {
    rows = [];
  } finally {
    inFlight = false;
  }
  draw();
}

// renderAway draws the strip again for the conversation on screen, and
// polls at once: called when a conversation opens and when a setting
// changes.
export function renderAway() {
  draw();
  poll();
}

// initAway starts the strip's clock. Once, at startup.
export function initAway() {
  if (ticker) return;
  ticker = setInterval(poll, POLL_MS);
  if (typeof document !== 'undefined' && document.addEventListener) {
    document.addEventListener('visibilitychange', () => poll());
  }
  poll();
}
