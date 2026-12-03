// Translate: what is selected, put into the language the settings name,
// shown in a balloon beside the selection.
//
// Reached from the right-click menu. In the desktop window the item is in
// the window's own menu, wherever text is selected (the conversation, the
// prompt box, a dialog): the window adds it. On Windows it calls
// window.lcTranslateSelection with the selection when it is chosen. On
// macOS the window knows only that the menu has a selection, and calls
// window.lcTranslateMenuChosen, which translates what this page saw
// selected when the menu was opened. The terminal panels draw a menu of
// their own, and add the item to it (js/termpanel.js).
//
// The balloon is not a dialog: nothing behind it is covered or disabled,
// and the text it translates stays readable beside it. It sits under the
// selection, or over it when there is no room below, and closes with
// Escape, its x, or a press anywhere else. A drag on its title row moves
// it, inside the window. The translation arrives as the model writes it
// (docs/API.md, "Translate").

import { app } from './state.js';
import { translateStream } from './api.js';
import { renderMarkdown } from './markdown.js';
import { clipboardWrite } from './clipboard.js';

const el = (id) => document.getElementById(id);

// The gap between the selection and the balloon, and the balloon and the
// window's edge, in the page's pixels.
const GAP = 8;

let run = 0;          // translations started, so only the newest one's answer is drawn
let controller = null;
let text = '';        // the translation so far
let drawQueued = false;
let wired = false;
let menuOpenedOn = null; // { text, x, y }: the last right-click menu's selection and point
let movedIn = 0;      // the translation (its run) the balloon was last dragged in

function draw() {
  drawQueued = false;
  const body = el('translate-body');
  if (body) body.innerHTML = renderMarkdown(text);
}

function queueDraw() {
  if (drawQueued) return;
  drawQueued = true;
  const raf = typeof requestAnimationFrame === 'function' ? requestAnimationFrame : (f) => setTimeout(f, 16);
  raf(draw);
}

function setMeta(s, warn = false) {
  const meta = el('translate-meta');
  if (!meta) return;
  meta.textContent = s;
  meta.classList.toggle('warn', warn);
}

// translateOpen is whether the balloon is on screen.
export function translateOpen() {
  const pop = el('translate-pop');
  return !!pop && !pop.hidden;
}

// closeTranslate takes the balloon away and stops a translation under way.
export function closeTranslate() {
  run++;
  if (controller) {
    try {
      controller.abort();
    } catch (err) {
      // An engine without abort leaves the request to finish unread.
    }
  }
  controller = null;
  const pop = el('translate-pop');
  if (pop) pop.hidden = true;
}

// place puts the balloon beside anchor, a rectangle in the viewport's
// pixels (getBoundingClientRect's), under it or over it, inside the
// window. The balloon's own style is in the page's pixels, which a zoomed
// page (js/zoom.js) does not count alike: the factor between them is the
// balloon's own rectangle against its own layout width.
export function place(pop, anchor, view = { width: window.innerWidth || 0, height: window.innerHeight || 0 }) {
  pop.style.left = '0px';
  pop.style.top = '0px';
  const r = typeof pop.getBoundingClientRect === 'function' ? pop.getBoundingClientRect() : null;
  const w = (r && r.width) || 0;
  const h = (r && r.height) || 0;
  const f = pop.offsetWidth && w ? w / pop.offsetWidth : 1;
  let left = anchor.left;
  if (left + w > view.width - GAP) left = view.width - GAP - w;
  if (left < GAP) left = GAP;
  let top = anchor.bottom + GAP;
  if (top + h > view.height - GAP && anchor.top - GAP - h >= GAP) top = anchor.top - GAP - h;
  if (top + h > view.height - GAP) top = Math.max(GAP, view.height - GAP - h);
  pop.style.left = `${Math.round(left / f)}px`;
  pop.style.top = `${Math.round(top / f)}px`;
  return { left, top };
}

// anchorFor is the rectangle a translation of selected is shown beside:
// the page's own selection when it is that text, the field with the focus
// when the selection is in a text box, and otherwise the point the menu
// was opened at, which the window gives in the page's pixels.
export function anchorFor(selected, x, y) {
  const point = { left: x || 0, top: y || 0, right: x || 0, bottom: y || 0 };
  try {
    const sel = typeof window.getSelection === 'function' ? window.getSelection() : null;
    if (sel && sel.rangeCount > 0 && String(sel).trim() && String(sel).trim() === String(selected).trim()) {
      const r = sel.getRangeAt(0).getBoundingClientRect();
      if (r && (r.width || r.height)) return r;
    }
    const active = document.activeElement;
    if (active && (active.tagName === 'TEXTAREA' || active.tagName === 'INPUT') && typeof active.getBoundingClientRect === 'function') {
      const r = active.getBoundingClientRect();
      if (r && (r.width || r.height)) {
        // Under the point, inside the field: a tall prompt box would put
        // the balloon far from what was selected.
        if (x || y) return { left: point.left, top: point.top, right: point.left, bottom: Math.min(point.bottom + 18, r.bottom) };
        return r;
      }
    }
  } catch (err) {
    // A selection that cannot be measured is shown at the point.
  }
  return point;
}

// menuSelection is the text a right-click on target was opened on: the
// selected part of a text box when the click was in one, and otherwise
// the page's selection. A text box's selection is not the page's:
// getSelection() reads empty while text is selected inside one.
export function menuSelection(target) {
  try {
    const tag = target && target.tagName;
    if ((tag === 'TEXTAREA' || tag === 'INPUT') && typeof target.selectionStart === 'number' &&
        typeof target.selectionEnd === 'number' && target.selectionEnd > target.selectionStart) {
      return String(target.value || '').slice(target.selectionStart, target.selectionEnd);
    }
    const sel = typeof window.getSelection === 'function' ? window.getSelection() : null;
    return sel ? String(sel) : '';
  } catch (err) {
    // A field whose selection cannot be read (an input of a type with
    // none) gives nothing to translate.
    return '';
  }
}

// translate shows the balloon beside anchor and fills it with selected,
// translated.
export async function translate(selected, anchor) {
  const pop = el('translate-pop');
  if (!pop) return;
  closeTranslate();
  const mine = ++run;
  text = '';
  const target = app.translateTarget || 'English';
  const title = el('translate-title');
  if (title) title.textContent = `Translation into ${target}`;
  const body = el('translate-body');
  if (body) body.innerHTML = '';
  setMeta('Translating…');
  pop.hidden = false;
  place(pop, anchor);
  controller = typeof AbortController === 'function' ? new AbortController() : null;
  let started = Date.now();
  let model = '';
  try {
    await translateStream(selected, (line) => {
      if (mine !== run || !line) return;
      switch (line.type) {
        case 'start':
          started = Date.now();
          model = [line.agent, line.model].filter(Boolean).join(' · ');
          if (title && line.target) title.textContent = `Translation into ${line.target}`;
          setMeta(model ? `Translating with ${model}…` : 'Translating…');
          break;
        case 'delta':
          text += line.text || '';
          queueDraw();
          break;
        case 'done': {
          text = line.text || text;
          draw();
          const secs = ((Date.now() - started) / 1000).toFixed(1);
          const by = [line.agent, line.model].filter(Boolean).join(' · ') || model;
          setMeta(line.cut ? `${by}, ${secs}s. The model stopped before the end: select less to see the rest.` : `${by}, ${secs}s`, !!line.cut);
          // Placed again for its finished height, unless the person has
          // moved it: a balloon put somewhere on purpose stays there.
          if (movedIn !== mine) place(pop, anchor);
          break;
        }
        case 'error':
          setMeta(`Not translated: ${line.error}`, true);
          break;
      }
    }, controller ? controller.signal : undefined);
  } catch (err) {
    if (mine !== run) return;
    setMeta(`Not translated: ${(err && err.message) || err}`, true);
  }
  if (mine === run) controller = null;
}

// wireDrag lets a drag on head move pop: the left button pressed on the
// title row, not on its buttons. The balloon stays inside the window.
// Pointer coordinates and getBoundingClientRect are the viewport's pixels
// and the balloon's style is the page's, which a zoomed page (js/zoom.js)
// does not count alike: the factor is the balloon's rectangle against its
// layout width, as in place.
export function wireDrag(pop, head) {
  if (!pop || !head) return;
  let start = null; // { x, y, left, top, w, h, f } as the press found them

  function onMove(e) {
    if (!start) return;
    if (pop.hidden) {
      end();
      return;
    }
    const view = { width: window.innerWidth || 0, height: window.innerHeight || 0 };
    let left = start.left + ((e.clientX || 0) - start.x);
    let top = start.top + ((e.clientY || 0) - start.y);
    if (left + start.w > view.width) left = view.width - start.w;
    if (left < 0) left = 0;
    if (top + start.h > view.height) top = view.height - start.h;
    if (top < 0) top = 0;
    pop.style.left = `${Math.round(left / start.f)}px`;
    pop.style.top = `${Math.round(top / start.f)}px`;
    movedIn = run;
  }

  function end() {
    start = null;
    pop.classList.remove('moving');
    document.body.classList.remove('moving-translate');
    document.removeEventListener('pointermove', onMove);
    document.removeEventListener('pointerup', end);
    document.removeEventListener('pointercancel', end);
  }

  head.addEventListener('pointerdown', (e) => {
    // Left button only, and not on Copy or the x, which are pressed.
    if (e.button !== undefined && e.button !== 0) return;
    if (e.target && e.target.tagName === 'BUTTON') return;
    const r = typeof pop.getBoundingClientRect === 'function' ? pop.getBoundingClientRect() : null;
    if (!r) return;
    start = {
      x: e.clientX || 0,
      y: e.clientY || 0,
      left: r.left,
      top: r.top,
      w: r.width || 0,
      h: r.height || 0,
      f: pop.offsetWidth && r.width ? r.width / pop.offsetWidth : 1,
    };
    pop.classList.add('moving');
    document.body.classList.add('moving-translate');
    // On the document, not the row: the pointer outruns layout. And
    // preventDefault, so the press starts no text selection.
    document.addEventListener('pointermove', onMove);
    document.addEventListener('pointerup', end);
    document.addEventListener('pointercancel', end);
    if (e.preventDefault) e.preventDefault();
  });
}

// copyTranslation puts the translation on the clipboard.
async function copyTranslation() {
  if (!text) return;
  const btn = el('translate-copy');
  try {
    await clipboardWrite(text);
    if (btn) {
      btn.textContent = 'Copied';
      setTimeout(() => {
        btn.textContent = 'Copy';
      }, 1200);
    }
  } catch (err) {
    setMeta(`Not copied: ${(err && err.message) || err}`, true);
  }
}

// tellWindowTranslate tells the desktop window's menu which language its
// item names ("Translate to Korean"). Nothing where the window has no
// such menu.
export function tellWindowTranslate() {
  if (typeof window === 'undefined' || typeof window.lcSetTranslateTarget !== 'function') return;
  try {
    const r = window.lcSetTranslateTarget(app.translateTarget || 'English');
    if (r && typeof r.catch === 'function') r.catch(() => {});
  } catch (err) {
    // A window whose menu could not be set keeps the item as it was.
  }
}

// initTranslate wires the balloon, and the entry the desktop window's
// menu calls. Once, at startup.
export function initTranslate() {
  if (wired) return;
  wired = true;
  if (typeof window !== 'undefined') {
    // devicePixels: the window gives the point the menu was opened at
    // in its own pixels, which the page's are the display scale apart
    // from.
    window.lcTranslateSelection = (selected, x, y, devicePixels) => {
      if (!selected || !String(selected).trim()) return;
      const scale = devicePixels ? (window.devicePixelRatio || 1) : 1;
      translate(String(selected), anchorFor(selected, (x || 0) / scale, (y || 0) / scale));
    };
    // The macOS window's item: what was selected as the menu opened, and
    // where it opened, in the page's pixels. Read then, and not when the
    // item is chosen, so it is what the person right-clicked.
    window.lcTranslateMenuChosen = () => {
      const m = menuOpenedOn;
      if (!m || !m.text.trim()) return;
      translate(m.text, anchorFor(m.text, m.x, m.y));
    };
    document.addEventListener('contextmenu', (e) => {
      menuOpenedOn = { text: menuSelection(e.target), x: e.clientX || 0, y: e.clientY || 0 };
    }, true);
  }
  el('translate-close')?.addEventListener('click', closeTranslate);
  el('translate-copy')?.addEventListener('click', copyTranslation);
  wireDrag(el('translate-pop'), el('translate-head'));
  // Escape is main.js's: it puts the balloon away before it means
  // anything else, so it never also stops the turn.
  // A press anywhere but on the balloon puts it away, as a menu goes.
  document.addEventListener('mousedown', (e) => {
    const pop = el('translate-pop');
    if (!translateOpen() || !pop) return;
    if (e.target && typeof pop.contains === 'function' && pop.contains(e.target)) return;
    closeTranslate();
  });
}
