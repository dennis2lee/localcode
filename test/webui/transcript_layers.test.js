'use strict';

// In WKWebView, which draws the macOS app, an element with opacity below 1
// forms a stacking context, and on a page that also has code blocks
// scrolling sideways, every frame and every scroll walks all of them. An
// element drawn once per tool call or once per turn is drawn thousands of
// times in a conversation left open for days: two per tool call made the
// frame after a keystroke 13 ms with 1,482 tool calls in the transcript,
// against 3 ms with the two drawn faint by their colour.
//
// So no rule in the stylesheet may give opacity other than 1, in any form,
// except the ones listed below, each with what it stands for. A new one
// is drawn faint by its colour, color-mix(in srgb, currentColor N%,
// transparent), or listed here with its reason. The same holds for the
// other properties that form a stacking context in WebKit: transform and
// its parts (translate, scale, rotate), transform-style preserve-3d,
// filter, backdrop-filter, will-change, mix-blend-mode, isolation,
// perspective, clip-path, mask, -webkit-box-reflect, view-transition-name
// and contain with layout or paint. Measured: transform, filter,
// will-change and mix-blend-mode on every tool call's state at 1,482 tool
// calls made the frame 6.3 to 9.3 ms against 3.4. The rest form a stacking
// context in WKWebView, cost not measured. A rule may run an animation
// that changes one of them only if its selector is listed, and no
// animation may hold its last frame (fill mode forwards or both), which
// would keep the layer after it ends. Position other than static, and
// z-index on a positioned, flex or grid item, form stacking contexts as
// well, and are too common in the stylesheet to list:
// docs/IMPROVEMENTS.md item 71.

const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');

const SHEET = fs.readFileSync(path.join(__dirname, '..', '..', 'internal', 'daemon', 'static', 'style.css'), 'utf8').replace(/\r\n/g, '\n');
const TEXT = SHEET.replace(/\/\*[\s\S]*?\*\//g, '');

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

// The selectors that may run an animation changing a layer property.
const ANIMATED = new Map([
  ['#transcript .msg-thinking.fold.live .marker', 'the marker of the one thought in flight'],
  ['#transcript .msg-toolcall.running .marker', 'the marker of a tool call in flight'],
  ['#task-modal-body .msg-toolcall.running .marker', 'the same in the task window'],
  ['.comm-dot.connected.active', 'the one connection dot, while a turn runs'],
  ['.led-degraded', 'a light: an MCP server degraded, or a scheduled run pending or running, one a booking'],
  ['.session-led.running', 'a running conversation\'s light'],
]);

const LAYER_PROPS = 'transform|transform-style|translate|scale|rotate|filter|backdrop-filter|will-change|mix-blend-mode|isolation|perspective|clip-path|mask|mask-image|box-reflect|view-transition-name|contain';

// The rules with a declaration block, @-rule wrappers peeled off.
// Keyframe steps (0%, from, to) are not selectors: keyframes() reads them.
function rules(text) {
  const out = [];
  const re = /([^{}]+)\{([^{}]*)\}/g;
  let m;
  while ((m = re.exec(text)) !== null) {
    const selectors = m[1].split(',').map((s) => s.trim().replace(/\s+/g, ' ')).filter(Boolean);
    if (selectors.every((s) => /^(\d+(\.\d+)?%|from|to)$/.test(s))) continue;
    out.push({ selectors, body: m[2] });
  }
  return out;
}

// Each @keyframes by name, with the bodies of its steps.
function keyframes(text) {
  const out = [];
  const re = /@(?:-webkit-)?keyframes\s+([\w-]+)\s*\{/g;
  let m;
  while ((m = re.exec(text)) !== null) {
    let depth = 1;
    let i = re.lastIndex;
    for (; i < text.length && depth > 0; i++) {
      if (text[i] === '{') depth++;
      else if (text[i] === '}') depth--;
    }
    const inner = text.slice(re.lastIndex, i - 1);
    out.push({ name: m[1], bodies: [...inner.matchAll(/\{([^{}]*)\}/g)].map((x) => x[1]) });
  }
  return out;
}

// Every opacity a block declares that is not 1: a number, a percentage,
// var() or calc() alike.
function faint(body) {
  return [...body.matchAll(/(?:^|[;{}])\s*opacity\s*:\s*([^;{}]+)/gi)]
    .map((m) => m[1].replace(/!\s*important/i, '').trim())
    .filter((v) => !/^(1(\.0+)?|100(\.0+)?%)$/.test(v));
}

// Every animation a block declares, by its shorthand or its longhands.
function animations(body) {
  return [...body.matchAll(/(?:^|[;{}])\s*(?:-webkit-)?animation(?:-[\w-]+)?\s*:\s*([^;{}]+)/gi)].map((m) => m[0].trim());
}

// Every layer-making property a block declares, other than the values
// that leave no layer. A -webkit- prefix counts as the property.
function layered(body) {
  const re = new RegExp(`(?:^|[;{}])\\s*(?:-webkit-)?(${LAYER_PROPS})\\s*:\\s*([^;{}]+)`, 'gi');
  return [...body.matchAll(re)]
    .map((m) => [m[1].toLowerCase(), m[2].replace(/!\s*important/i, '').trim().toLowerCase()])
    .filter(([prop, v]) => {
      if (['none', 'initial', 'unset', 'revert'].includes(v)) return false;
      if (prop === 'will-change' || prop === 'isolation') return v !== 'auto';
      if (prop === 'mix-blend-mode') return v !== 'normal';
      if (prop === 'transform-style') return v !== 'flat';
      if (prop === 'contain') return /\b(layout|paint|strict|content)\b/.test(v);
      return true;
    });
}

test('the stylesheet parses into rules', () => {
  const all = rules(TEXT);
  assert.ok(all.length > 500, `only ${all.length} rules read`);
  assert.ok(all.some((r) => r.selectors.includes('#transcript .msg-user.pending')), 'the pending prompt\'s rule is not where it was');
});

// A declaration beside a nested rule is in no block rules() reads. Every
// declaration in the sheet must be in one it reads, or in a keyframe step.
test('every opacity and layer the sheet declares is in a rule this test reads', () => {
  const inBlocks = (fn) => rules(TEXT).reduce((n, r) => n + fn(r.body).length, 0)
    + keyframes(TEXT).reduce((n, k) => n + k.bodies.reduce((a, b) => a + fn(b).length, 0), 0);
  assert.equal(faint(TEXT).length, inBlocks(faint), 'an opacity outside any rule read: is a rule nested?');
  assert.equal(layered(TEXT).length, inBlocks(layered), 'a layer outside any rule read: is a rule nested?');
  assert.equal(animations(TEXT).length, rules(TEXT).reduce((n, r) => n + animations(r.body).length, 0), 'an animation outside any rule read: is a rule nested?');
});

test('nothing is faint by opacity but what is listed', () => {
  const found = [];
  for (const r of rules(TEXT)) {
    if (faint(r.body).length === 0) continue;
    for (const s of r.selectors) if (!ALLOWED.has(s)) found.push(s);
  }
  assert.deepEqual(found, [], 'draw these faint by colour, or list them with a reason');
});

test('nothing else has a layer of its own but what is listed', () => {
  const found = [];
  for (const r of rules(TEXT)) {
    if (layered(r.body).length === 0) continue;
    for (const s of r.selectors) if (!LAYERED.has(s)) found.push(s);
  }
  assert.deepEqual(found, [], 'these give an element a layer of its own: do without, or list them with a reason');
  const stale = [...LAYERED.keys()].filter((s) => !rules(TEXT).some((r) => r.selectors.includes(s) && layered(r.body).length > 0));
  assert.deepEqual(stale, [], 'no longer layered: take these off the list');
});

test('only the listed selectors run an animation that changes a layer, and none holds its last frame', () => {
  const changing = keyframes(TEXT).filter((k) => k.bodies.some((b) => faint(b).length > 0 || layered(b).length > 0)).map((k) => k.name);
  const runs = (r) => animations(r.body).some((a) => changing.some((n) => new RegExp(`(^|[\\s:,])${n}($|[\\s,;])`).test(a)));
  const running = rules(TEXT).filter(runs).flatMap((r) => r.selectors);
  assert.deepEqual(running.filter((s) => !ANIMATED.has(s)), [], 'these run an animation that changes a layer: list them with a reason');
  assert.deepEqual([...ANIMATED.keys()].filter((s) => !running.includes(s)), [], 'no longer runs one: take these off the list');
  const held = rules(TEXT).filter((r) => animations(r.body).some((a) => /\b(forwards|both)\b/i.test(a))).flatMap((r) => r.selectors);
  assert.deepEqual(held, [], 'an animation that holds its last frame keeps its layer');
});

test('every listed rule is still faint by opacity', () => {
  const faintSelectors = new Set();
  for (const r of rules(TEXT)) if (faint(r.body).length > 0) for (const s of r.selectors) faintSelectors.add(s);
  const stale = [...ALLOWED.keys()].filter((s) => !faintSelectors.has(s));
  assert.deepEqual(stale, [], 'no longer faint by opacity: take these off the list');
});

test('the tool call parts and the turn time are faint by colour, in the transcript and the task window', () => {
  const body = (sel) => rules(TEXT).filter((r) => r.selectors.includes(sel)).map((r) => r.body).join(';');
  for (const where of ['#transcript', '#task-modal-body']) {
    assert.match(body(`${where} .msg-toolcall .arg`), /color:\s*color-mix\(in srgb, currentColor 85%, transparent\)/, where);
    assert.match(body(`${where} .msg-toolcall .state`), /color:\s*color-mix\(in srgb, currentColor 70%, transparent\)/, where);
    assert.match(body(`${where} .msg-toolcall.failed .state`), /color:\s*color-mix\(in srgb, var\(--err\) 70%, transparent\)/, where);
  }
  assert.match(body('.turn-time'), /color:\s*color-mix\(in srgb, currentColor 55%, transparent\)/);
});
