// The remote desktop panel: other Windows computers, through Windows' own
// Remote Desktop client, which the model and the person work in, in a
// column of their own after the PowerShell panel. In the desktop window
// on Windows only: the window binds lcRDPView, and the daemon reports
// rdp_available.
//
// The page does not draw a desktop. Each connection is Windows' Remote
// Desktop control, a native window of the desktop window, and the page
// says where to lay one over the panel (window.lcRDPView): a rectangle in
// the window's pixels, or none. Nothing of the page can be drawn over a
// native window, so the page takes the desktop away whenever something
// of its own would be: a dialog, a menu, the panels being resized, the
// panel hidden or too small. Its note is shown in the desktop's place.
//
// The panel polls the conversation's connections (docs/API.md, "Remote
// desktop (per session)"). The poll is also how the daemon knows the
// window shows the conversation, which is when the model is offered the
// rdp tool; and it carries the connection the model last asked to see,
// which the panel then shows, coming out of hiding for it.

import { app, session } from './state.js';
import { api } from './api.js';
import { expandPanel } from './resize.js';

const el = (id) => document.getElementById(id);

// hasRDPView is whether this window can show a remote desktop.
export function hasRDPView() {
  return typeof window !== 'undefined' && window.lcGUI === true && typeof window.lcRDPView === 'function';
}

// rdpShown is whether the panel is drawn for the conversation on screen.
export function rdpShown() {
  return !!app.rdp && !!app.rdpAvailable && hasRDPView() && !!session.sessionID;
}

// How often the panel asks, shown and hidden. The model's request to see
// a connection waits on the poll, so the shown one is the quicker.
export const POLL_SHOWN_MS = 700;
export const POLL_HIDDEN_MS = 1500;
// The smallest view a desktop is drawn in, in layout pixels.
export const MIN_VIEW = 120;

let pollFor = '';      // the conversation polled
let ticker = null;     // the panel's clock: polls, and places the desktop again
let inFlight = false;  // a poll is out
let lastAsked = 0;     // when the last poll went out
let visit = 0;         // moves on with each conversation shown, and when the panel goes
let firstPoll = true;  // the visit's first answer sets the baseline for the model's requests
let conns = [];
let held = new Set();
let active = '';       // the connection the view shows
let wantSeq = 0;       // the model's last request to show a connection, as seen
let available = true;
let reason = '';
let sentView = '';     // the last place sent to the window
let checkQueued = false;
let watching = false;

function collapsed() {
  const panel = el('rdp-panel');
  return !panel || panel.hidden || panel.classList.contains('collapsed');
}

function base(id) {
  return `/api/sessions/${encodeURIComponent(id)}/rdp`;
}

function current() {
  return conns.find((c) => c.id === active) || null;
}

function showError(msg) {
  const e = el('rdp-error');
  if (!e) return;
  e.textContent = msg || '';
  e.hidden = !msg;
}

// send tells the window where to draw, only when that changed.
function send(spec) {
  const key = JSON.stringify(spec);
  if (key === sentView) return;
  sentView = key;
  try {
    const r = window.lcRDPView(spec);
    if (r && typeof r.catch === 'function') r.catch(() => {});
  } catch (err) {
    // A window without the binding draws nothing; the panel is hidden there.
  }
}

// covered is whether something of the page is over the view: each of a
// grid of points over it must find the view (or the note inside it) on
// top. A point outside the page counts as covered: part of the view
// cannot be seen.
export function covered(view, r, at = (x, y) => document.elementFromPoint(x, y)) {
  const xs = [r.left + 2, r.left + r.width / 3, r.left + (2 * r.width) / 3, r.right - 3];
  const ys = [r.top + 2, r.top + r.height / 3, r.top + (2 * r.height) / 3, r.bottom - 3];
  for (const x of xs) {
    for (const y of ys) {
      const hit = at(x, y);
      if (!hit) return true;
      if (hit !== view && !(view.contains && view.contains(hit))) return true;
    }
  }
  return false;
}

// floatingOver is whether something the page floats above its columns is
// over the view: a dialog, a menu, anything fixed or absolute that is a
// child of the body. The grid in covered() finds a dialog over the whole
// page and misses a small menu between its points; this finds the menu by
// its rectangle. The body's children are few, so each is looked at.
export function floatingOver(r, body = document.body, style = (el) => getComputedStyle(el)) {
  if (!body || typeof style !== 'function') return false;
  for (const k of [...(body.children || [])]) {
    if (k.hidden || typeof k.getBoundingClientRect !== 'function') continue;
    let cs;
    try {
      cs = style(k);
    } catch (err) {
      continue;
    }
    if (!cs || cs.display === 'none' || cs.visibility === 'hidden') continue;
    if (cs.position !== 'fixed' && cs.position !== 'absolute') continue;
    const b = k.getBoundingClientRect();
    if (!b || b.width <= 0 || b.height <= 0) continue;
    if (b.left < r.right && b.right > r.left && b.top < r.bottom && b.bottom > r.top) return true;
  }
  return false;
}

// placement is where the window should draw now, and why not when it
// should not: {spec, why}.
export function placement() {
  const none = (why) => ({ spec: { id: '' }, why });
  if (!rdpShown() || !available) return none('');
  const c = current();
  if (!c || c.state === 'ended') return none('');
  if (collapsed()) return none('');
  const view = el('rdp-view');
  if (!view || view.hidden) return none('');
  if (document.body && document.body.classList.contains('resizing')) return none('Hidden while the panels are resized.');
  if (typeof view.getBoundingClientRect !== 'function') return none('');
  const r = view.getBoundingClientRect();
  if (r.width < MIN_VIEW || r.height < MIN_VIEW) return none('The panel is too small to show the desktop. Widen it.');
  const over = (typeof document.elementFromPoint === 'function' && covered(view, r)) ||
    (typeof getComputedStyle === 'function' && floatingOver({ left: r.left, top: r.top, right: r.left + r.width, bottom: r.top + r.height }));
  if (over) return none('Hidden while something of localcode is over this panel.');
  // The window's pixels: the page's own, times the display scale. A zoom
  // of the page (js/zoom.js) is in the rectangle already.
  const dpr = window.devicePixelRatio || 1;
  return {
    spec: { id: c.id, x: Math.round(r.left * dpr), y: Math.round(r.top * dpr), w: Math.round(r.width * dpr), h: Math.round(r.height * dpr) },
    why: '',
  };
}

// place puts the desktop where the panel is, or takes it away, and says
// why in its place when it is away.
function place() {
  checkQueued = false;
  const { spec, why } = placement();
  send(spec);
  const note = el('rdp-cover');
  if (note) {
    note.textContent = why;
    note.hidden = !why;
  }
}

// queueCheck places the desktop again before the next frame is drawn: a
// dialog opened now is drawn with the desktop already gone.
function queueCheck() {
  if (checkQueued || !rdpShown()) return;
  checkQueued = true;
  const raf = typeof requestAnimationFrame === 'function' ? requestAnimationFrame : (f) => setTimeout(f, 16);
  raf(place);
}

// watch starts what moves the desktop with the page: anything in the
// page changing (a dialog, a panel collapsing, the zoom), the window
// resizing, and a slow check besides.
function watch() {
  if (watching) return;
  watching = true;
  window.addEventListener('resize', queueCheck);
  if (typeof MutationObserver === 'undefined') return;
  const mo = new MutationObserver(queueCheck);
  if (document.body) mo.observe(document.body, { subtree: true, childList: true, attributes: true, attributeFilter: ['class', 'hidden', 'style', 'open'] });
  if (document.documentElement) mo.observe(document.documentElement, { attributes: true, attributeFilter: ['class', 'style'] });
}

// TICK_MS is the panel's clock: each tick places the desktop again, as a
// check besides the page's own changes, and polls when it is time.
export const TICK_MS = 350;

function startTicker() {
  if (!ticker) ticker = setInterval(tick, TICK_MS);
}

function tick() {
  if (!rdpShown()) {
    clearInterval(ticker);
    ticker = null;
    return;
  }
  queueCheck();
  const period = collapsed() ? POLL_HIDDEN_MS : POLL_SHOWN_MS;
  if (!inFlight && Date.now() - lastAsked >= period) poll();
}

function stateWords(c) {
  const where = c.host + (c.port && c.port !== 3389 ? `:${c.port}` : '');
  if (c.state === 'ended') return `ended: ${c.ended || 'closed'}`;
  if (c.prompt) return `${where}: Windows is asking you something`;
  if (c.state === 'connecting') return `connecting to ${where}; Windows asks for the password`;
  const parts = [where];
  if (c.user) parts.push(c.user);
  if (held.has(c.id)) parts.push('held: the model can neither see nor act here');
  return parts.join(' · ');
}

function drawTabs() {
  const list = el('rdp-tab-list');
  if (!list) return;
  for (const child of [...list.children]) child.remove();
  for (const c of conns) {
    const tab = document.createElement('div');
    tab.className = 'ssh-tab' + (c.id === active ? ' active' : '');
    const open = document.createElement('button');
    open.className = 'ssh-tab-open';
    open.setAttribute('role', 'tab');
    open.setAttribute('aria-selected', String(c.id === active));
    const dot = document.createElement('span');
    dot.className = 'ssh-dot ' + (c.state === 'ended' ? 'ended' : c.state === 'connected' ? 'connected' : 'connecting');
    const label = document.createElement('span');
    label.textContent = c.host;
    open.title = `${c.id}: ${stateWords(c)}`;
    open.append(dot, label);
    open.addEventListener('click', () => {
      active = c.id;
      draw();
    });
    const close = document.createElement('button');
    close.className = 'ssh-tab-close';
    close.title = c.state === 'ended' ? 'remove this connection' : 'end this connection';
    close.textContent = '×';
    close.addEventListener('click', () => closeConn(c.id));
    tab.append(open, close);
    list.appendChild(tab);
  }
  const empty = el('rdp-empty');
  if (empty) empty.hidden = conns.length > 0 || !available;
}

function drawBar() {
  const c = current();
  const bar = el('rdp-bar');
  if (bar) bar.hidden = !c;
  const view = el('rdp-view');
  if (view) view.hidden = !c || c.state === 'ended';
  if (!c) return;
  const status = el('rdp-status');
  if (status) {
    status.textContent = stateWords(c);
    status.title = status.textContent;
  }
  const hold = el('rdp-hold');
  if (hold) {
    const on = held.has(c.id);
    hold.setAttribute('aria-pressed', String(on));
    hold.textContent = on ? 'Let go' : 'Hold';
    hold.hidden = c.state === 'ended';
  }
  const again = el('rdp-reconnect');
  if (again) again.hidden = c.state !== 'ended';
}

function draw() {
  const shown = rdpShown();
  for (const id of ['rdp-panel', 'resize-rdp', 'toggle-rdp']) {
    const node = el(id);
    if (node) node.hidden = !shown;
  }
  if (!shown) {
    send({ id: '' });
    return;
  }
  if (!available) showError(reason ? `Remote desktops are not available: ${reason}` : 'Remote desktops are not available.');
  drawTabs();
  drawBar();
  place();
}

// apply takes in a poll's answer.
export function apply(res) {
  available = res.available !== false;
  reason = res.reason || '';
  if (available && (el('rdp-error')?.textContent || '').startsWith('Remote desktops are not available')) showError('');
  conns = Array.isArray(res.conns) ? res.conns : [];
  held = new Set(Array.isArray(res.held) ? res.held : []);
  const want = res.want && typeof res.want.seq === 'number' ? res.want : null;
  if (firstPoll) {
    // The visit's first answer: the connection the model last worked in
    // is the one shown, but a request made before the conversation was
    // opened does not bring a hidden panel back.
    firstPoll = false;
    wantSeq = want ? want.seq : 0;
    if (want && conns.some((c) => c.id === want.id)) active = want.id;
  } else if (want && want.seq > wantSeq) {
    wantSeq = want.seq;
    if (conns.some((c) => c.id === want.id)) {
      active = want.id;
      expandPanel('rdp');
    }
  }
  if (!conns.some((c) => c.id === active)) {
    const onScreen = conns.find((c) => c.shown);
    const live = [...conns].reverse().find((c) => c.state !== 'ended');
    active = (onScreen || live || conns[conns.length - 1] || { id: '' }).id;
  }
  draw();
}

async function poll() {
  if (!rdpShown() || inFlight) return;
  const id = session.sessionID;
  const asked = visit;
  inFlight = true;
  lastAsked = Date.now();
  try {
    const res = await api('GET', base(id));
    if (asked !== visit || id !== session.sessionID) return;
    apply(res || {});
  } catch (err) {
    if (asked !== visit) return;
    available = false;
    reason = (err && err.message) || String(err);
    draw();
  } finally {
    inFlight = false;
  }
}

async function closeConn(id) {
  try {
    await api('DELETE', `${base(session.sessionID)}/${encodeURIComponent(id)}`, {});
    showError('');
  } catch (err) {
    showError(`Not closed: ${(err && err.message) || err}`);
  }
  poll();
}

async function connect(host, user, port = 0) {
  const id = session.sessionID;
  const asked = visit;
  const body = { host, user };
  if (port) body.port = port;
  const res = await api('POST', `${base(id)}/connect`, body);
  if (asked === visit && res && res.id) {
    active = res.id;
    conns = [...conns.filter((c) => c.id !== res.id), res];
    showError('');
    draw();
  }
  return res;
}

function openForm(open) {
  const form = el('rdp-connect');
  if (!form) return;
  form.hidden = !open;
  if (open) el('rdp-target')?.focus();
  queueCheck();
}

// renderRDPPanel shows or hides the panel and follows the conversation on
// screen. Called when the setting changes and when a conversation opens.
export function renderRDPPanel() {
  const id = rdpShown() ? session.sessionID : '';
  if (id !== pollFor) {
    pollFor = id;
    visit++;
    firstPoll = true;
    conns = [];
    held = new Set();
    active = '';
    available = true;
    reason = '';
    showError('');
    openForm(false);
    inFlight = false;
    // Nothing of the conversation before stays on screen.
    send({ id: '' });
    if (id) {
      startTicker();
      poll();
    }
  }
  draw();
}

// initRDPPanel wires the panel's controls. Once, at startup.
export function initRDPPanel() {
  watch();
  el('rdp-tab-new')?.addEventListener('click', () => openForm(el('rdp-connect')?.hidden !== false));
  el('rdp-connect-cancel')?.addEventListener('click', () => openForm(false));
  el('rdp-connect')?.addEventListener('submit', async (e) => {
    e.preventDefault();
    const target = (el('rdp-target')?.value || '').trim();
    const user = (el('rdp-user')?.value || '').trim();
    if (!target) return;
    try {
      await connect(target, user);
      if (el('rdp-target')) el('rdp-target').value = '';
      if (el('rdp-user')) el('rdp-user').value = '';
      openForm(false);
    } catch (err) {
      showError(`Not connected: ${(err && err.message) || err}`);
    }
  });
  el('rdp-hold')?.addEventListener('click', async () => {
    const c = current();
    if (!c) return;
    const want = !held.has(c.id);
    try {
      await api('POST', `${base(session.sessionID)}/${encodeURIComponent(c.id)}/hold`, { held: want });
      if (want) held.add(c.id);
      else held.delete(c.id);
      showError('');
      drawBar();
    } catch (err) {
      showError(`Not changed: ${(err && err.message) || err}`);
    }
  });
  el('rdp-reconnect')?.addEventListener('click', async () => {
    const c = current();
    if (!c) return;
    try {
      await connect(c.host, c.user || '', c.port || 0);
      await api('DELETE', `${base(session.sessionID)}/${encodeURIComponent(c.id)}`, {});
    } catch (err) {
      showError(`Not connected: ${(err && err.message) || err}`);
    }
  });
}
