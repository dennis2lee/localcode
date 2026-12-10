// A terminal panel: the terminals the model and the person work in, in a
// column of their own after the browser panel, in the desktop window and
// in the Web UI. Two are made from it: the SSH panel (js/ssh.js) and the
// PowerShell panel (js/powershell.js). Each panel made here has its own
// stream, terminals, typed text and sizes; what they share is how a
// screen is drawn, how a key is read, and the page's viewer name.
//
// The daemon holds each terminal's screen (internal/sshterm). The panel
// draws the one its tab strip selects from a stream of screens, and sends
// what the person types: keys from keydown, text from the input event (so
// an input method composing Korean sends what it composed, once), pastes
// from the paste event. One stream per panel, for the conversation on
// screen and the terminal shown; its frames are {kind, data}:
//
//   state   the conversation's terminals, and how many times one of them
//           wanted the person (a question, a password prompt);
//   screen  the shown terminal's screen;
//   scroll  lines that scrolled off its top, numbered within its epoch.
//
// What only the person may answer (a host key, a password, a passphrase,
// a server's prompts) is asked in a box drawn by the page, not by the
// remote, and answered here; nothing in the conversation can answer it.

import { session, VIEWER } from './state.js';
import { api } from './api.js';
import { zoomKey } from './zoom.js';
import { expandPanel } from './resize.js';
import { clipboardRead, clipboardWrite, copiedText, nativeClipboard } from './clipboard.js';
import { translate } from './translate.js';

// clear removes a node's children, keeping keep.
function clear(node, keep = null) {
  if (!node) return;
  for (const child of [...node.children]) {
    if (child !== keep) child.remove();
  }
}

// VIEWER (state.js) names this page to the daemon, for the terminal's
// size. One for the page: the two panels show terminals of their own,
// never each other's.
export { VIEWER };

// Flags of a run, as internal/sshterm/screen.go numbers them.
export const FLAGS = { bold: 1, faint: 2, italic: 4, under: 8, reverse: 16, strike: 32, conceal: 64, blink: 128 };

// How many scrollback lines the panel keeps.
export const SCROLL_KEEP = 5000;

// isMac is whether the window's shortcuts are the Command ones.
export function isMac() {
  return typeof navigator !== 'undefined' && /Mac|iPhone|iPad/.test(navigator.platform || '');
}

const HEX = /^#[0-9a-fA-F]{6}$/;
const INDEX = /^(1[0-5]|[0-9])$/;

// runStyle is how a run of cells is drawn: its classes, and a colour of
// its own for a 256 or true colour. Reverse video swaps the two, using
// the terminal's own colours where the run has none.
export function runStyle(run) {
  const classes = [];
  let fg = run.f || '';
  let bg = run.b || '';
  const flags = run.a || 0;
  if (flags & FLAGS.reverse) {
    [fg, bg] = [bg, fg];
    if (!fg) classes.push('ssh-rev-fg');
    if (!bg) classes.push('ssh-rev-bg');
  }
  const style = {};
  if (INDEX.test(fg)) classes.push('f' + fg);
  else if (HEX.test(fg)) style.color = fg;
  if (INDEX.test(bg)) classes.push('b' + bg);
  else if (HEX.test(bg)) style.background = bg;
  if (flags & FLAGS.bold) classes.push('ssh-bold');
  if (flags & FLAGS.faint) classes.push('ssh-faint');
  if (flags & FLAGS.italic) classes.push('ssh-italic');
  if (flags & FLAGS.under) classes.push('ssh-under');
  if (flags & FLAGS.strike) classes.push('ssh-strike');
  if (flags & FLAGS.conceal) classes.push('ssh-conceal');
  if (run.w) classes.push('ssh-w');
  return { classes, style };
}

function rowEl(line) {
  const row = document.createElement('div');
  row.className = 'ssh-row';
  for (const run of line || []) {
    const span = document.createElement('span');
    span.textContent = run.t;
    const { classes, style } = runStyle(run);
    if (classes.length) span.className = classes.join(' ');
    if (style.color) span.style.color = style.color;
    if (style.background) span.style.background = style.background;
    row.appendChild(span);
  }
  return row;
}

// keyAction is what a key pressed in the terminal does:
//   ime    an input method is composing; its text comes as input.
//   pass   the window's own (zoom, Cmd shortcuts); left alone.
//   copy   the terminal's selected text to the clipboard.
//   paste  the clipboard's text to the shell.
//   text   a character; the input event brings it.
//   ignore a modifier on its own.
//   key    a key for the shell, sent as {key, ctrl, alt, shift}.
//
// Copy is Cmd+C on macOS, and Ctrl+C, Ctrl+Shift+C or Ctrl+Insert
// elsewhere, while text in the terminal is selected; without a selection
// Ctrl+C is the interrupt. Paste is Cmd+V, Ctrl+Shift+V or Shift+Insert.
// Ctrl+V on its own goes to the shell. Both are the panel's own, through
// the system clipboard (clipboard.js), rather than the engine's editing
// commands, which in the macOS window did not reach the terminal.
export function keyAction(e, mac = isMac(), selected = false) {
  // The copy and paste keys are read by where they are on the keyboard
  // (e.code) as well as by what they type, and before an input method's
  // claim: with the Korean input source on, Cmd+V types "ㅍ" and can come
  // as an input method's key (keyCode 229), and was then neither a copy
  // nor a paste.
  const k = typeof e.key === 'string' ? e.key : '';
  const lower = k.toLowerCase();
  const code = typeof e.code === 'string' ? e.code : '';
  // By place only where the key types no Latin letter (Korean, or an
  // input method's key): on another Latin layout the place is another
  // letter's (Dvorak's Cmd+K is where QWERTY's V is).
  const latin = /^[a-z]$/i.test(k);
  const isC = lower === 'c' || (!latin && code === 'KeyC');
  const isV = lower === 'v' || (!latin && code === 'KeyV');
  const isIns = k === 'Insert' || code === 'Insert';
  if (mac && e.metaKey && !e.ctrlKey && !e.altKey && !e.shiftKey) {
    if (isC && selected) return { kind: 'copy' };
    if (isV) return { kind: 'paste' };
  }
  if (!mac && e.ctrlKey && e.shiftKey && !e.altKey && !e.metaKey && isC) return { kind: 'copy' };
  if (!mac && e.ctrlKey && e.shiftKey && !e.altKey && !e.metaKey && isV) return { kind: 'paste' };
  if (!mac && e.ctrlKey && !e.shiftKey && !e.altKey && !e.metaKey && (isC || isIns) && selected) return { kind: 'copy' };
  if (e.shiftKey && !e.ctrlKey && !e.altKey && !e.metaKey && isIns) return { kind: 'paste' };
  if (e.isComposing || e.keyCode === 229) return { kind: 'ime' };
  if (zoomKey(e) !== null) return { kind: 'pass' };
  if (e.metaKey) return { kind: 'pass' };
  if (['Shift', 'Control', 'Alt', 'Meta', 'CapsLock', 'Dead', 'Unidentified', 'Process', 'Compose', ''].includes(k)) {
    return { kind: 'ignore' };
  }
  const printable = [...k].length === 1;
  // A character the layout composed is text: Option on macOS, AltGr
  // (Ctrl+Alt) elsewhere.
  const composes = mac ? !e.ctrlKey : (!e.ctrlKey && !e.altKey) || (e.ctrlKey && e.altKey);
  if (printable && composes) return { kind: 'text', text: k };
  return { kind: 'key', key: { key: k, ctrl: !!e.ctrlKey, alt: !!e.altKey, shift: !!e.shiftKey } };
}

// fitSize is the terminal size a view fits: whole cells, inside the
// view's padding.
export function fitSize(width, height, cellWidth, rowHeight) {
  if (!(cellWidth > 0) || !(rowHeight > 0) || !(width > 0) || !(height > 0)) return null;
  return { cols: Math.floor((width - 12) / cellWidth), rows: Math.floor((height - 8) / rowHeight) };
}

// How far the typing box stays from the right and bottom edges it is
// kept inside, in layout pixels: the two kinds of pixel are converted
// with widths the engine rounds, and a caret can be a fraction of a
// pixel taller than its box.
const INPUT_EDGE = 2;

// inputPlace is where the typing box goes, as left and top in the page's
// layout pixels: at the cursor, and inside what the window shows of the
// terminal's box.
//
// c and t are the cursor's and the terminal's rectangles, in the window's
// pixels. m is the terminal's layout: its border box (offsetWidth,
// offsetHeight), its border (clientLeft, clientTop), its inside
// (clientWidth, clientHeight), the typing box's size (boxWidth,
// boxHeight), and the window's size (winWidth, winHeight).
//
// The window's pixels and the layout's differ by the zoom the page
// applies to itself (js/zoom.js, a CSS zoom on the root) in an engine
// that reports rectangles as drawn (Chrome and Edge from 128). Set from
// the rectangles alone, the box was the zoom factor further from the
// terminal's corner than the cursor is: at 125%, 128 pixels under the
// terminal's box for a cursor on its last row. The factor is read from
// the terminal's own two widths, so it is 1 in an engine that reports
// rectangles in layout pixels.
//
// A typing box that sticks out of a box that clips it is brought into
// view by the engine on every character typed, by scrolling that box,
// whatever its overflow says, and the document after it. The screen
// jumped by as much, and jumped back when the next screen moved the
// typing box. So the place is also kept inside the terminal's box and
// inside the window: for a cursor in the last column, a terminal wider
// than its panel, lines scrolled back, a panel partly outside a narrow
// window.
export function inputPlace(c, t, m) {
  const kx = m.offsetWidth > 0 && t.width > 0 ? t.width / m.offsetWidth : 1;
  const ky = m.offsetHeight > 0 && t.height > 0 ? t.height / m.offsetHeight : kx;
  const x = (px) => (px - t.left) / kx - (m.clientLeft || 0);
  const y = (px) => (px - t.top) / ky - (m.clientTop || 0);
  let x0 = 0;
  let y0 = 0;
  let x1 = m.clientWidth;
  let y1 = m.clientHeight;
  if (m.winWidth > 0 && m.winHeight > 0) {
    x0 = Math.max(x0, x(0));
    y0 = Math.max(y0, y(0));
    x1 = Math.min(x1, x(m.winWidth));
    y1 = Math.min(y1, y(m.winHeight));
  }
  // Inside what the window shows, where that has room for the box; inside
  // the terminal's box whatever the window shows. A terminal with less of
  // it in the window than the box is wide has no place that is both, and
  // the terminal's box is the one a key would otherwise move.
  const fit = (want, lo, hi, max) => {
    const shown = Math.max(lo, Math.min(want, hi));
    return Math.round(Math.max(0, Math.min(shown, max)) * 100) / 100;
  };
  return {
    left: fit(x(c.left), x0, x1 - m.boxWidth - INPUT_EDGE, m.clientWidth - m.boxWidth - INPUT_EDGE),
    top: fit(y(c.top), y0, y1 - m.boxHeight - INPUT_EDGE, m.clientHeight - m.boxHeight - INPUT_EDGE),
  };
}

function atBottom(lines) {
  return lines.scrollTop + lines.clientHeight >= lines.scrollHeight - 4;
}

function button(text, onClick) {
  const b = document.createElement('button');
  b.type = 'button';
  b.className = 'icon-btn';
  b.textContent = text;
  b.addEventListener('click', onClick);
  return b;
}

function stateOf(t) {
  if (t.question) return 'asking';
  if (t.held) return 'held';
  return t.state;
}

// createTerminalPanel makes one panel. cfg says which:
//
//   prefix  its element ids: `${prefix}-panel`, `resize-${prefix}`,
//           `toggle-${prefix}`, and `${prefix}-term` and so on inside it;
//   route   its routes, /api/sessions/{id}/{route}/...;
//   layout  the name js/resize.js knows it by;
//   name    what it is called in what it says;
//   shown   whether it is drawn for the conversation on screen;
//   opens   what + does: 'form' shows the connect form (`${prefix}-connect`,
//           `${prefix}-target`, `${prefix}-connect-cancel`), 'start' posts
//           {route}/open at once and shows the terminal it started;
//   words   what it says that differs between panels: close (a tab's ×
//           on a live terminal), connecting(where) (the status of one
//           starting), again (an "again" that failed), opened (a + that
//           failed).
//
// It answers {render, init}: render shows or hides it and points its
// stream at the conversation on screen, init wires its controls once.
export function createTerminalPanel(cfg) {
  const el = (name) => document.getElementById(`${cfg.prefix}-${name}`);
  const sessionPath = (id) => `/api/sessions/${encodeURIComponent(id)}/${cfg.route}`;
  const base = (id, term) => `${sessionPath(id)}/${encodeURIComponent(term)}`;

  let es = null;
  let streamFor = null;     // the conversation the stream is for
  let streamTerm = '';      // the terminal it shows
  const chosen = new Map(); // conversation -> the terminal its panel shows
  const wantsSeen = new Map(); // conversation -> the last "wants" count acted on
  let terms = [];           // the conversation's terminals, from the last state
  let epoch = '';           // the shown terminal's scrollback numbering
  let scrollNext = 0;       // the number of the next scrollback line expected
  let rowKeys = [];         // the screen's rows as last drawn
  let questionShown = 0;    // the id of the question whose form is drawn
  const questionsSeen = new Set(); // questions that have shown the panel once
  let composing = false;     // an input method is composing in the typing box
  const queue = [];
  let sending = false;
  let sizeTimer = null;
  let lastSize = '';

  function showError(msg) {
    const e = el('error');
    if (!e) return;
    e.textContent = msg || '';
    e.hidden = !msg;
  }

  // flash says something beside the status for a moment: that text was
  // copied.
  let flashTimer = null;
  function flash(msg) {
    const f = el('flash');
    if (!f) return;
    f.textContent = msg;
    f.hidden = false;
    clearTimeout(flashTimer);
    flashTimer = setTimeout(() => { f.hidden = true; }, 1500);
  }

  // openMenu shows the terminal's right-click menu at a point: Copy (only
  // with text selected, which is read as the menu opens, before a click on
  // it can move the selection) and Paste. Escape, a click anywhere else,
  // or the window losing the focus closes it.
  //
  // Every way it closes goes through closeMenu, which also takes away the
  // listeners it opened with: left behind after its own Copy or Paste, the
  // Escape one swallowed the next Escape meant for the shell (vim's).
  let menuEl = null;
  let menuDone = null;
  function closeMenu() {
    if (menuDone) menuDone();
    menuDone = null;
    if (menuEl) menuEl.remove();
    menuEl = null;
  }
  function openMenu(x, y, text, copy, paste) {
    closeMenu();
    const menu = document.createElement('div');
    menu.className = 'term-menu';
    menu.setAttribute('role', 'menu');
    const item = (label, name, enabled, act) => {
      const b = document.createElement('button');
      b.type = 'button';
      b.className = 'term-menu-item';
      b.setAttribute('role', 'menuitem');
      b.setAttribute('aria-label', name);
      b.textContent = label;
      b.disabled = !enabled;
      // Pressing it neither moves the focus nor the selection.
      b.addEventListener('mousedown', (e) => e.preventDefault());
      b.addEventListener('click', () => {
        closeMenu();
        act();
      });
      menu.appendChild(b);
      return b;
    };
    item('Copy', 'Copy the selected text', !!text, copy);
    item('Paste', 'Paste what is on the clipboard', true, paste);
    // The window's own menu has Translate wherever text is selected; this
    // menu stands in for the window's over a terminal, so it has it too.
    item('Translate', 'Translate the selected text', !!text, () =>
      translate(text, { left: x, top: y, right: x, bottom: y }));
    menu.style.left = `${Math.max(0, x)}px`;
    menu.style.top = `${Math.max(0, y)}px`;
    document.body.appendChild(menu);
    menuEl = menu;
    // Kept inside the window.
    const r = typeof menu.getBoundingClientRect === 'function' ? menu.getBoundingClientRect() : null;
    if (r && typeof window !== 'undefined') {
      if (r.right > window.innerWidth) menu.style.left = `${Math.max(0, window.innerWidth - r.width - 4)}px`;
      if (r.bottom > window.innerHeight) menu.style.top = `${Math.max(0, window.innerHeight - r.height - 4)}px`;
    }
    const first = [...menu.children].find((b) => !b.disabled);
    if (first) first.focus({ preventScroll: true });
    const away = (e) => {
      if (e.type === 'mousedown' && menu.contains(e.target)) return;
      closeMenu();
    };
    const esc = (e) => {
      if (e.key !== 'Escape') return;
      e.stopPropagation();
      e.preventDefault();
      closeMenu();
    };
    document.addEventListener('mousedown', away, true);
    document.addEventListener('keydown', esc, true);
    window.addEventListener('blur', away);
    menuDone = () => {
      document.removeEventListener('mousedown', away, true);
      document.removeEventListener('keydown', esc, true);
      window.removeEventListener('blur', away);
    };
  }

  // send queues what the person typed. One request at a time, in order: two
  // keys sent side by side can arrive the other way round. Text typed in a
  // row is sent as one.
  function send(item) {
    const id = streamFor;
    const term = streamTerm;
    if (!id || !term) return;
    const last = queue[queue.length - 1];
    if (last && last.id === id && last.term === term && item.text && last.body.text && !last.inFlight) {
      last.body.text += item.text;
    } else {
      queue.push({ id, term, body: item });
    }
    drain();
  }

  async function drain() {
    if (sending) return;
    sending = true;
    try {
      while (queue.length) {
        const next = queue[0];
        next.inFlight = true;
        try {
          await api('POST', `${base(next.id, next.term)}/input`, next.body);
          showError('');
        } catch (err) {
          showError(`Not sent: ${err.message || err}`);
        }
        queue.shift();
      }
    } finally {
      sending = false;
    }
  }

  function closeStream() {
    if (es) {
      es.close();
      es = null;
    }
  }

  function resetView() {
    rowKeys = [];
    epoch = '';
    scrollNext = 0;
    questionShown = 0;
    clear(el('scroll'));
    clear(el('screen'), el('cursor'));
    lastSize = '';
  }

  function openStream() {
    closeStream();
    const id = streamFor;
    if (!id) return;
    let url = `${sessionPath(id)}/stream?viewer=${VIEWER}`;
    if (streamTerm) {
      url += `&terminal=${encodeURIComponent(streamTerm)}`;
      if (epoch) url += `&epoch=${encodeURIComponent(epoch)}&from=${scrollNext}`;
    }
    const source = new EventSource(url);
    es = source;
    // The daemon forgets a viewer's size when its stream ends; a stream
    // that opens again says it again.
    source.onopen = () => {
      if (es !== source) return;
      lastSize = '';
      sendSize();
    };
    // A stream the daemon refused says nothing of why: ask the state route,
    // whose answer does.
    source.onerror = () => {
      if (es !== source || source.readyState !== 2) return;
      api('GET', sessionPath(id)).catch((err) => {
        if (es === source) showError(`The ${cfg.name} panel cannot reach its terminals: ${err.message || err}`);
      });
    };
    source.onmessage = (e) => {
      if (es !== source) return;
      let m;
      try {
        m = JSON.parse(e.data);
      } catch (err) {
        return;
      }
      if (!m || typeof m !== 'object') return;
      if (m.kind === 'state') onState(m.data || {});
      else if (m.kind === 'screen') drawScreen(m.data || {});
      else if (m.kind === 'scroll') addScroll(m.data || {});
    };
  }

  // show points the panel at terminal term of the conversation on screen.
  function show(term) {
    if (term === streamTerm) return;
    chosen.set(streamFor, term);
    streamTerm = term;
    resetView();
    openStream();
    sendSize();
  }

  function current() {
    return terms.find((t) => t.id === streamTerm) || null;
  }

  function onState(st) {
    terms = Array.isArray(st.terminals) ? st.terminals : [];
    const id = streamFor;
    // A terminal waiting for an answer, or a command waiting for a
    // password, wants the person: the panel comes into view, and shows the
    // terminal that asks.
    const wants = Number(st.wants) || 0;
    const seen = wantsSeen.has(id) ? wantsSeen.get(id) : null;
    wantsSeen.set(id, wants);
    // Once per question, and once per time a command wanted the person: a
    // panel the person hid while a question stays open stays hidden.
    const asking = terms.find((t) => t.question);
    const newQuestion = asking && !questionsSeen.has(`${id}/${asking.id}/${asking.epoch}/${asking.question.id}`);
    if (newQuestion) questionsSeen.add(`${id}/${asking.id}/${asking.epoch}/${asking.question.id}`);
    if ((seen !== null && wants > seen) || newQuestion) {
      if (asking && asking.id !== streamTerm) show(asking.id);
      reveal();
    }
    if (!current()) {
      const pick = chosen.get(id);
      const next = terms.find((t) => t.id === pick) || terms[terms.length - 1];
      if (next && next.id !== streamTerm) {
        show(next.id);
      } else if (!next && streamTerm) {
        streamTerm = '';
        resetView();
      }
    }
    drawTabs();
    drawBar();
    drawQuestion();
  }

  // reveal shows a collapsed panel, and marks the toggle until it is seen.
  function reveal() {
    const panel = el('panel');
    if (!panel || panel.hidden) return;
    if (panel.classList.contains('collapsed')) {
      expandPanel(cfg.layout);
    }
  }

  function drawTabs() {
    const list = el('tab-list');
    if (!list) return;
    clear(list);
    for (const t of terms) {
      const tab = document.createElement('div');
      tab.className = 'ssh-tab' + (t.id === streamTerm ? ' active' : '');
      const open = document.createElement('button');
      open.className = 'ssh-tab-open';
      open.setAttribute('role', 'tab');
      open.setAttribute('aria-selected', String(t.id === streamTerm));
      const dot = document.createElement('span');
      dot.className = 'ssh-dot ' + stateOf(t);
      // What was asked for: an alias reads better than the address it
      // resolved to, which the status line and the tooltip give.
      const label = document.createElement('span');
      // A task's terminal says so on its tab: the task types in it.
      label.textContent = (t.spec || t.target) + (t.owner ? ' (task)' : '');
      open.title = `${t.id}: ${t.target || t.spec}, ${t.question ? 'waiting for you' : t.state}${t.held ? ', held' : ''}${t.owner ? `, opened by task ${t.owner}` : ''}`;
      open.append(dot, label);
      open.addEventListener('click', () => show(t.id));
      const close = document.createElement('button');
      close.className = 'ssh-tab-close';
      close.title = t.state === 'ended' ? 'remove this terminal' : cfg.words.close;
      close.textContent = '×';
      close.addEventListener('click', async () => {
        try {
          await api('DELETE', base(streamFor, t.id), {});
        } catch (err) {
          showError(`Not closed: ${err.message || err}`);
        }
      });
      tab.append(open, close);
      list.appendChild(tab);
    }
    const empty = el('empty');
    if (empty) empty.hidden = terms.length > 0;
  }

  function drawBar() {
    const bar = el('bar');
    const t = current();
    if (bar) bar.hidden = !t;
    const term = el('term');
    if (term) term.hidden = !t;
    if (!t) return;
    const where = t.target || t.spec;
    let status;
    if (t.question) status = `${where}: waiting for you`;
    else if (t.state === 'connecting') status = cfg.words.connecting(where);
    else if (t.state === 'ended') status = `ended: ${t.reason || 'closed'}`;
    else {
      const parts = [where];
      if (t.owner) parts.push(`opened by task ${t.owner}`);
      if (t.shell) parts.push(t.shell);
      if (t.held) parts.push('held: the model can neither see nor type here');
      else if (t.running) parts.push('a command is running');
      if (t.input_lost) parts.push('some input was dropped: the shell was not reading');
      if (t.restored) parts.push(restoredNote(t));
      status = parts.join(' · ');
    }
    const s = el('status');
    if (s) {
      s.textContent = status;
      s.title = status;
    }
    const hold = el('hold');
    if (hold) {
      hold.setAttribute('aria-pressed', String(!!t.held));
      hold.textContent = t.held ? 'Let go' : 'Hold';
      hold.hidden = t.state === 'ended';
    }
    const again = el('reconnect');
    if (again) again.hidden = t.state !== 'ended';
  }

  async function answer(t, q, body, fields = []) {
    // A secret does not stay in the page, whatever the answer was.
    for (const f of fields) f.value = '';
    try {
      await api('POST', `${base(streamFor, t.id)}/answer`, { question: q.id, ...body });
      showError('');
    } catch (err) {
      showError(`Not answered: ${err.message || err}`);
    }
  }

  function drawQuestion() {
    const box = el('question');
    if (!box) return;
    const t = current();
    const q = t && t.question;
    if (!q) {
      box.hidden = true;
      clear(box);
      questionShown = 0;
      return;
    }
    if (questionShown === q.id && !box.hidden) return;
    questionShown = q.id;
    clear(box);
    const who = document.createElement('div');
    who.className = 'ssh-q-who';
    who.textContent = `localcode asks, for ${q.for}:`;
    box.appendChild(who);
    const actions = document.createElement('div');
    actions.className = 'ssh-q-actions';
    if (q.kind === 'host_key' && q.host_key) {
      const p = document.createElement('div');
      p.textContent = `${q.host_key.host} is not a host this computer knows. Its ${q.host_key.key_type} key has the fingerprint:`;
      const fp = document.createElement('div');
      fp.className = 'ssh-q-fp';
      fp.textContent = q.host_key.fingerprint;
      const ask = document.createElement('div');
      ask.textContent = 'Accept it only if it is the fingerprint the host\'s administrator gave you. Accepted, it is kept in ~/.localcode/ssh/known_hosts.';
      box.append(p, fp, ask);
      actions.append(
        button('Reject', () => answer(t, q, { accept: false })),
        button('Accept', () => answer(t, q, { accept: true, fingerprint: q.host_key.fingerprint })),
      );
      box.appendChild(actions);
      box.hidden = false;
      return;
    }
    const fields = [];
    const form = document.createElement('form');
    form.className = 'ssh-q-form';
    const field = (labelText, echo) => {
      const label = document.createElement('label');
      const span = document.createElement('span');
      span.textContent = labelText;
      const input = document.createElement('input');
      input.type = echo ? 'text' : 'password';
      input.autocomplete = 'off';
      input.spellcheck = false;
      label.append(span, input);
      form.appendChild(label);
      fields.push(input);
    };
    if (q.kind === 'password') field('Password', false);
    else if (q.kind === 'passphrase') field(`Passphrase for ${q.key}`, false);
    else {
      if (q.instruction) {
        const p = document.createElement('div');
        p.textContent = q.instruction;
        form.appendChild(p);
      }
      for (const pr of q.prompts || []) field(pr.text, !!pr.echo);
    }
    const submit = () => {
      const values = fields.map((f) => f.value);
      answer(t, q, { accept: true, values }, fields);
    };
    form.addEventListener('submit', (e) => {
      e.preventDefault();
      submit();
    });
    actions.append(button('Cancel', () => answer(t, q, { accept: false }, fields)), button('OK', submit));
    form.appendChild(actions);
    box.appendChild(form);
    box.hidden = false;
    if (fields[0] && typeof fields[0].focus === 'function') fields[0].focus();
  }

  function drawScreen(d) {
    if (d.terminal !== streamTerm || !d.screen) return;
    const lines = el('lines');
    const screen = el('screen');
    if (!lines || !screen) return;
    const stick = atBottom(lines);
    const s = d.screen;
    const rows = Array.isArray(s.lines) ? s.lines : [];
    const cursor = el('cursor');
    // Only rows that changed are drawn again, so a selection on the others
    // survives the next screen.
    const existing = [...screen.children].filter((c) => c !== cursor);
    for (let y = 0; y < rows.length; y++) {
      const key = JSON.stringify(rows[y]);
      if (rowKeys[y] === key && existing[y]) continue;
      const row = rowEl(rows[y]);
      if (existing[y]) {
        screen.insertBefore(row, existing[y]);
        existing[y].remove();
      } else {
        screen.appendChild(row);
      }
      existing[y] = row;
      rowKeys[y] = key;
    }
    for (let y = rows.length; y < existing.length; y++) {
      if (existing[y]) existing[y].remove();
    }
    rowKeys.length = rows.length;
    if (cursor) {
      cursor.hidden = !s.cursor;
      cursor.style.left = `${Number(s.cx) || 0}ch`;
      cursor.style.top = `calc(${Number(s.cy) || 0} * 1.3em)`;
    }
    if (stick) lines.scrollTop = lines.scrollHeight;
    placeInput();
  }

  // placeInput puts the typing box at the cursor, so an input method opens
  // its candidates beside the text it composes.
  function placeInput() {
    const input = el('input');
    const cursor = el('cursor');
    const term = el('term');
    if (!input || !cursor || !term || typeof cursor.getBoundingClientRect !== 'function') return;
    const c = cursor.getBoundingClientRect();
    const t = term.getBoundingClientRect();
    if (!c || !t) return;
    // The window's size as a rectangle gives it, so it is in the pixels the
    // other two rectangles are in, whichever pixels an engine reports for a
    // zoomed page.
    const root = typeof document !== 'undefined' ? document.documentElement : null;
    const win = root && typeof root.getBoundingClientRect === 'function' ? root.getBoundingClientRect() : null;
    const at = inputPlace(c, t, {
      offsetWidth: term.offsetWidth || 0,
      offsetHeight: term.offsetHeight || 0,
      clientLeft: term.clientLeft || 0,
      clientTop: term.clientTop || 0,
      clientWidth: term.clientWidth || 0,
      clientHeight: term.clientHeight || 0,
      boxWidth: input.offsetWidth || 0,
      boxHeight: input.offsetHeight || 0,
      winWidth: (win && win.width) || 0,
      winHeight: (win && win.height) || 0,
    });
    input.style.left = `${at.left}px`;
    input.style.top = `${at.top}px`;
  }

  function addScroll(d) {
    if (d.terminal !== streamTerm) return;
    const scroll = el('scroll');
    const lines = el('lines');
    if (!scroll) return;
    const stick = lines ? atBottom(lines) : false;
    const from = Number(d.from) || 0;
    let add = Array.isArray(d.lines) ? d.lines : [];
    if (d.epoch !== epoch || from > scrollNext) {
      // Another terminal under this id (a reconnect, made here or in
      // another window), or lines the daemon no longer has: start again
      // from what came, numbered from it.
      clear(scroll);
      epoch = d.epoch;
      scrollNext = from;
    } else if (from < scrollNext) {
      add = add.slice(scrollNext - from);
    }
    for (const line of add) scroll.appendChild(rowEl(line));
    while (scroll.children.length > SCROLL_KEEP) scroll.firstChild.remove();
    scrollNext = Math.max(scrollNext, from + (Array.isArray(d.lines) ? d.lines.length : 0));
    if (stick && lines) lines.scrollTop = lines.scrollHeight;
  }

  // measure is a monospace cell's width and a row's height, in pixels.
  function measure() {
    const lines = el('lines');
    if (!lines) return null;
    // A row as the screen draws one: its height is the line height, which
    // a span's is not.
    const probe = document.createElement('div');
    probe.className = 'ssh-row';
    probe.style.visibility = 'hidden';
    probe.style.position = 'absolute';
    const cells = document.createElement('span');
    cells.textContent = 'MMMMMMMMMM';
    probe.appendChild(cells);
    lines.appendChild(probe);
    const w = cells.offsetWidth / 10;
    const h = probe.offsetHeight;
    probe.remove();
    return w > 0 && h > 0 ? { w, h } : null;
  }

  // sendSize tells the daemon the size this panel fits, or that it fits
  // none (hidden, collapsed): a hidden panel must not shrink the screen
  // another one shows.
  function sendSize() {
    if (sizeTimer) clearTimeout(sizeTimer);
    sizeTimer = setTimeout(() => {
      sizeTimer = null;
      const id = streamFor;
      const term = streamTerm;
      if (!id || !term) return;
      const panel = el('panel');
      const lines = el('lines');
      let size = { cols: 0, rows: 0 };
      if (panel && !panel.hidden && !panel.classList.contains('collapsed') && lines) {
        const m = measure();
        const fit = m && fitSize(lines.clientWidth, lines.clientHeight, m.w, m.h);
        if (fit) size = fit;
      }
      const key = `${id}/${term}/${size.cols}x${size.rows}`;
      if (key === lastSize) return;
      lastSize = key;
      api('POST', `${base(id, term)}/size`, { viewer: VIEWER, cols: size.cols, rows: size.rows }).catch(() => {});
    }, 150);
  }

  // render shows or hides the panel and points its stream at the
  // conversation on screen. Called when the setting changes and when a
  // conversation is opened.
  function render() {
    const panel = el('panel');
    if (!panel) return;
    const shown = cfg.shown();
    panel.hidden = !shown;
    const handle = document.getElementById(`resize-${cfg.prefix}`);
    if (handle) handle.hidden = !shown;
    const toggle = document.getElementById(`toggle-${cfg.prefix}`);
    if (toggle) {
      toggle.hidden = !shown;
      toggle.setAttribute('aria-expanded', String(!panel.classList.contains('collapsed')));
    }
    if (!shown) {
      closeMenu();
      closeStream();
      streamFor = null;
      streamTerm = '';
      terms = [];
      resetView();
      return;
    }
    if (streamFor !== session.sessionID) {
      streamFor = session.sessionID;
      streamTerm = chosen.get(streamFor) || '';
      terms = [];
      resetView();
      drawTabs();
      drawBar();
      drawQuestion();
      showError('');
      openStream();
    }
    sendSize();
  }

  async function connect(target) {
    const id = streamFor;
    if (!id || !target) return;
    try {
      const res = await api('POST', `${sessionPath(id)}/connect`, { target });
      if (id !== streamFor) return;
      el('connect').hidden = true;
      el('target').value = '';
      showError('');
      if (res && res.terminal) show(res.terminal);
    } catch (err) {
      showError(`${cfg.words.opened}: ${err.message || err}`);
    }
  }

  // start opens a terminal at once, where there is nothing to ask first:
  // a PowerShell on this computer. The button is held while the request
  // is out, so a double click starts one, not two.
  async function start(btn) {
    const id = streamFor;
    if (!id || (btn && btn.disabled)) return;
    if (btn) btn.disabled = true;
    try {
      const res = await api('POST', `${sessionPath(id)}/open`, {});
      if (id !== streamFor) return;
      showError('');
      if (res && res.terminal) show(res.terminal);
    } catch (err) {
      if (id === streamFor) showError(`${cfg.words.opened}: ${err.message || err}`);
    } finally {
      if (btn) btn.disabled = false;
    }
  }

  // init wires the panel's controls. Once, at startup.
  function init() {
    const term = el('term');
    const input = el('input');
    const lines = el('lines');
    if (!term || !input || !lines) return;

    if (cfg.opens === 'form') {
      el('tab-new')?.addEventListener('click', () => {
        const form = el('connect');
        form.hidden = !form.hidden;
        if (!form.hidden) el('target').focus();
      });
      el('connect-cancel')?.addEventListener('click', () => {
        el('connect').hidden = true;
      });
      el('connect')?.addEventListener('submit', (e) => {
        e.preventDefault();
        connect(el('target').value.trim());
      });
    } else {
      const btn = el('tab-new');
      btn?.addEventListener('click', () => start(btn));
    }
    el('hold')?.addEventListener('click', async () => {
      const t = current();
      if (!t) return;
      try {
        await api('POST', `${base(streamFor, t.id)}/hold`, { on: !t.held });
      } catch (err) {
        showError(`Not changed: ${err.message || err}`);
      }
    });
    el('reconnect')?.addEventListener('click', async () => {
      const t = current();
      if (!t) return;
      try {
        await api('POST', `${base(streamFor, t.id)}/reconnect`, {});
        // The same id, a new epoch: the stream starts the screen again.
        resetView();
        openStream();
        sendSize();
      } catch (err) {
        showError(`${cfg.words.again}: ${err.message || err}`);
      }
    });

    // The terminal's selected text, as it is copied; '' when nothing in it
    // is selected.
    const selection = () => {
      const sel = typeof window !== 'undefined' && window.getSelection ? window.getSelection() : null;
      if (!sel || sel.isCollapsed || !String(sel)) return '';
      const inside = (n) => !!n && (n === lines || (typeof lines.contains === 'function' && lines.contains(n)));
      if (!inside(sel.anchorNode) || !inside(sel.focusNode)) return '';
      return copiedText(String(sel));
    };
    const selected = () => selection() !== '';
    // copySelection puts the selected text on the clipboard, and says so
    // for a moment beside the status. Given text, that text: the
    // right-click menu copies what was selected as it opened, since the
    // right click itself can take the selection away (it did in the macOS
    // window).
    const copySelection = async (given) => {
      const text = typeof given === 'string' ? given : selection();
      if (!text) return;
      try {
        await clipboardWrite(text);
        flash('Copied');
      } catch (err) {
        // A browser that will not write from here: the engine's own copy,
        // which the copy listener below fills.
        try {
          if (document.execCommand && document.execCommand('copy')) {
            flash('Copied');
            return;
          }
        } catch (e2) {
          // Said below.
        }
        showError(`Not copied: ${err.message || err}`);
      }
    };
    // paste sends the clipboard's text to the shell, as a paste.
    const paste = async () => {
      input.focus({ preventScroll: true });
      try {
        const text = await clipboardRead();
        if (text) send({ paste: text });
      } catch (err) {
        showError(`Could not read the clipboard: ${err.message || err}`);
      }
    };
    const onKey = (e) => {
      const a = keyAction(e, isMac(), selected());
      if (a.kind === 'copy') {
        e.preventDefault();
        e.stopPropagation();
        copySelection();
        return;
      }
      if (a.kind === 'paste') {
        e.stopPropagation();
        if (nativeClipboard()) {
          e.preventDefault();
          paste();
          return;
        }
        // A browser's own paste, from the typing box: the paste listener
        // below sends it, and the browser asks nobody.
        if (e.target !== input) input.focus({ preventScroll: true });
        return;
      }
      if (a.kind === 'pass') return;
      // A key an input method is composing with is the input method's: not
      // sent, not prevented, and not the page's either (Escape there would
      // stop the turn).
      if (a.kind === 'ime') {
        e.stopPropagation();
        return;
      }
      // Everything else is the terminal's: Escape is not "stop the turn",
      // Tab not "next agent", Ctrl+F not "find" while the terminal has the
      // keys.
      e.stopPropagation();
      if (a.kind === 'ignore') return;
      if (a.kind === 'text') {
        if (e.target === input) return; // the input event brings it
        e.preventDefault();
        send({ text: a.text });
        input.focus({ preventScroll: true });
        return;
      }
      e.preventDefault();
      send({ key: a.key });
    };
    input.addEventListener('keydown', onKey);
    term.addEventListener('keydown', (e) => {
      if (e.target !== input) onKey(e);
    });
    // Text reaches the shell from the typing box by position: everything
    // before sentUpTo has been sent. An input method composes at the end of
    // the box (from compStart), and what it composes is sent once it
    // commits, after the browser has finished with the event. The box is
    // emptied only when nothing is being composed and nothing waits to be
    // sent: emptied in the middle, it lost or resent the start of the next
    // syllable.
    let sentUpTo = 0;
    let compStart = 0;
    let pending = null;
    const sendUpTo = (end) => {
      const text = input.value.substring(sentUpTo, end);
      sentUpTo = Math.max(sentUpTo, end);
      if (text) send({ text });
    };
    const tidy = () => {
      if (composing || pending) return;
      input.value = '';
      sentUpTo = 0;
      compStart = 0;
    };
    input.addEventListener('compositionstart', () => {
      // Plain text typed before the composition goes first.
      sendUpTo(input.value.length);
      composing = true;
      compStart = input.value.length;
    });
    input.addEventListener('compositionend', () => {
      composing = false;
      if (pending) clearTimeout(pending);
      pending = setTimeout(() => {
        pending = null;
        // A composition started since (the next syllable) is not sent.
        sendUpTo(composing ? compStart : input.value.length);
        tidy();
      }, 0);
    });
    input.addEventListener('input', (e) => {
      if (composing || e.isComposing || pending) return;
      sendUpTo(input.value.length);
      tidy();
    });
    term.addEventListener('paste', (e) => {
      const text = e.clipboardData && e.clipboardData.getData('text');
      e.preventDefault();
      if (text) send({ paste: text });
    });
    // A copy the engine makes (its Edit menu, its own right-click menu)
    // takes the terminal's text as it is copied, not the cells as drawn.
    term.addEventListener('copy', (e) => {
      const text = selection();
      if (!text || !e.clipboardData) return;
      e.clipboardData.setData('text/plain', text);
      e.preventDefault();
    });
    // A click puts the keys in the terminal. A drag (or a double or triple
    // click) selects text, and what is selected is copied at once, as a
    // terminal copies it. A middle click pastes.
    lines.addEventListener('mouseup', (e) => {
      if (e.button !== 0) return;
      if (selected()) copySelection();
      else input.focus({ preventScroll: true });
    });
    lines.addEventListener('mousedown', (e) => {
      // No autoscroll, and no paste of the system's own selection into the
      // field under the pointer: the middle button's paste is the panel's.
      if (e.button === 1) e.preventDefault();
    });
    lines.addEventListener('auxclick', (e) => {
      if (e.button !== 1) return;
      e.preventDefault();
      paste();
    });
    // The right-click menu: Copy, while text is selected, and Paste.
    term.addEventListener('contextmenu', (e) => {
      e.preventDefault();
      const text = selection();
      openMenu(e.clientX, e.clientY, text, () => copySelection(text), paste);
    });
    el('paste')?.addEventListener('click', () => paste());
    // Nothing in the terminal's box is larger than it: its lines scroll in a
    // box of their own. A scroll of the terminal's box is the engine
    // bringing something into view, and it moves the whole screen: put back
    // before it is drawn.
    term.addEventListener('scroll', () => {
      if (term.scrollTop) term.scrollTop = 0;
      if (term.scrollLeft) term.scrollLeft = 0;
    });
    // A view that changed size moved the cursor without a new screen.
    const resized = () => {
      sendSize();
      placeInput();
    };
    if (typeof ResizeObserver !== 'undefined') {
      new ResizeObserver(resized).observe(term);
    }
    if (typeof window !== 'undefined' && window.addEventListener) {
      window.addEventListener('resize', resized);
    }
    document.getElementById(`toggle-${cfg.prefix}`)?.addEventListener('click', () => sendSize());
  }

  return { render, init };
}

// restoredNote is the status line's word on a terminal a restart opened
// again: a new shell, and the directory it did not get back to when it
// did not (a gone directory, a shell localcode does not type into).
export function restoredNote(t) {
  const head = 'reconnected after a restart';
  if (!t.restore_dir) return head;
  if (t.restore_result === 'failed') return `${head}; could not go back to ${t.restore_dir}`;
  if (t.restore_result === 'not tried') return `${head}; not back in ${t.restore_dir}`;
  return head;
}
