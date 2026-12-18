'use strict';

// In WKWebView, which draws the macOS app, an element with opacity below 1
// gets a render layer of its own, and the frame after every keystroke walks
// every layer on the page. An element drawn once per tool call or once per
// turn is drawn thousands of times in a conversation left open for days:
// two per tool call made that frame 13 ms with 80,000 elements in the
// transcript, against 3 ms with the two drawn faint by their colour.
//
// So no rule in the stylesheet may give opacity other than 1, in any form,
// except the ones listed below, each with what it stands for. A new one
// is drawn faint by its colour, color-mix(in srgb, currentColor N%,
// transparent), or listed here with its reason. The same holds for the
// other properties that give an element a layer of its own: transform,
// filter, backdrop-filter, will-change, mix-blend-mode and isolation.
// Added to a part of every tool call at 80,000 elements, each made that
// frame 6.3 to 10.9 ms against 3.4. (A position other than static does
// too, and is too common in the stylesheet to list: docs/IMPROVEMENTS.md
// item 71.)

const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');

const SHEET = fs.readFileSync(path.join(__dirname, '..', '..', 'internal', 'daemon', 'static', 'style.css'), 'utf8').replace(/\r\n/g, '\n');

const ALLOWED = new Map([
  ['#transcript .msg-user.pending', 'a prompt not yet confirmed: one, or the few in the queue'],
  ['#transcript .turn-sep.pending', 'the same prompt\'s separator'],
  ['#jump-bottom', 'one button'],
  ['#browser-view.stale', 'one picture, hidden'],
  ['.ssh-cursor', 'one cursor a terminal'],
  ['.ssh-input', 'one hidden text box a terminal'],
  ['.apps-window.refused', 'a window list row while it is refused, a handful'],
  ['.session-item.dragging', 'the row being dragged'],
  ['.session-group-header.dragging', 'the group being dragged'],
  ['button:disabled', 'a control while it is disabled'],
  ['.pill:disabled', 'a control while it is disabled'],
  ['#workspace-btn:disabled', 'one button while it is disabled'],
  ['#settings-modal .setting-number:disabled', 'a setting while it is disabled'],
  ['#settings-modal .setting-switch:disabled', 'a setting while it is disabled'],
  // Open: docs/IMPROVEMENTS.md item 71.
  ['.ssh-faint', 'item 71: faint terminal text takes a palette or inline colour'],
  ['.session-led.idle', 'item 71: one light a conversation in the sidebar'],
  ['.session-item.archived', 'item 71: one row an archived conversation'],
]);

const LAYERED = new Map([
  ['math.tex .tex-reflect', 'a \\reflectbox in a formula, rare'],
  ['math.tex .tex-llap', 'a \\llap in a formula, rare'],
  ['math.tex .tex-clap', 'a \\clap in a formula, rare'],
  ['.ico-flip', 'the browser panel\'s back button'],
  ['#send:hover', 'one button while the pointer is on it'],
  ['#settings-modal .setting-switch:checked::before', 'a switch in the settings window'],
]);

// The rules with a declaration block, @-rule wrappers and nesting peeled
// off, comments dropped. Keyframe steps (0%, from, to) are not selectors
// and are skipped: an animation runs on one element at a time.
function rules(css) {
  const out = [];
  const text = css.replace(/\/\*[\s\S]*?\*\//g, '');
  const re = /([^{}]+)\{([^{}]*)\}/g;
  let m;
  while ((m = re.exec(text)) !== null) {
    const selectors = m[1].split(',').map((s) => s.trim().replace(/\s+/g, ' ')).filter(Boolean);
    if (selectors.every((s) => /^(\d+(\.\d+)?%|from|to)$/.test(s))) continue;
    out.push({ selectors, body: m[2] });
  }
  return out;
}

// Every opacity a block declares that is not 1: a number, a percentage,
// var() or calc() alike.
function faint(body) {
  return [...body.matchAll(/(?:^|;)\s*opacity\s*:\s*([^;]+)/gi)]
    .map((m) => m[1].replace(/!important/i, '').trim())
    .filter((v) => !/^(1(\.0+)?|100(\.0+)?%)$/.test(v));
}

// Every transform, filter, backdrop-filter, will-change, mix-blend-mode
// or isolation a block declares, other than the values that leave no
// layer.
function layered(body) {
  return [...body.matchAll(/(?:^|;)\s*(transform|filter|backdrop-filter|will-change|mix-blend-mode|isolation)\s*:\s*([^;]+)/gi)]
    .map((m) => [m[1].toLowerCase(), m[2].replace(/!important/i, '').trim().toLowerCase()])
    .filter(([prop, v]) => !(v === 'none' || v === 'initial' || v === 'unset' || (prop === 'will-change' && v === 'auto') || (prop === 'mix-blend-mode' && v === 'normal') || (prop === 'isolation' && v === 'auto')));
}

test('the stylesheet parses into rules', () => {
  const all = rules(SHEET);
  assert.ok(all.length > 500, `only ${all.length} rules read`);
  assert.ok(all.some((r) => r.selectors.includes('#transcript .msg-user.pending')), 'the pending prompt\'s rule is not where it was');
});

test('nothing is faint by opacity but what is listed', () => {
  const found = [];
  for (const r of rules(SHEET)) {
    if (faint(r.body).length === 0) continue;
    for (const s of r.selectors) if (!ALLOWED.has(s)) found.push(s);
  }
  assert.deepEqual(found, [], 'draw these faint by colour, or list them with a reason');
});

test('nothing else has a layer of its own but what is listed', () => {
  const found = [];
  for (const r of rules(SHEET)) {
    if (layered(r.body).length === 0) continue;
    for (const s of r.selectors) if (!LAYERED.has(s)) found.push(s);
  }
  assert.deepEqual(found, [], 'these give an element a layer of its own: do without, or list them with a reason');
  const stale = [...LAYERED.keys()].filter((s) => !rules(SHEET).some((r) => r.selectors.includes(s) && layered(r.body).length > 0));
  assert.deepEqual(stale, [], 'no longer layered: take these off the list');
});

test('every listed rule is still faint by opacity', () => {
  const faintSelectors = new Set();
  for (const r of rules(SHEET)) if (faint(r.body).length > 0) for (const s of r.selectors) faintSelectors.add(s);
  const stale = [...ALLOWED.keys()].filter((s) => !faintSelectors.has(s));
  assert.deepEqual(stale, [], 'no longer faint by opacity: take these off the list');
});

test('the tool call parts and the turn time are faint by colour, in the transcript and the task window', () => {
  const body = (sel) => rules(SHEET).filter((r) => r.selectors.includes(sel)).map((r) => r.body).join(';');
  for (const where of ['#transcript', '#task-modal-body']) {
    assert.match(body(`${where} .msg-toolcall .arg`), /color:\s*color-mix\(in srgb, currentColor 85%, transparent\)/, where);
    assert.match(body(`${where} .msg-toolcall .state`), /color:\s*color-mix\(in srgb, currentColor 70%, transparent\)/, where);
    assert.match(body(`${where} .msg-toolcall.failed .state`), /color:\s*color-mix\(in srgb, var\(--err\) 70%, transparent\)/, where);
  }
  assert.match(body('.turn-time'), /color:\s*color-mix\(in srgb, currentColor 55%, transparent\)/);
});
