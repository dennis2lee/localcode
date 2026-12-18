'use strict';

// The prompt box's height, and the one moment it can be got wrong for
// good.
//
// autoResizeInput writes the measured height inline and nothing measures
// again, so a page laid out in a window with no size — a hidden pane, a
// desktop window not on screen yet — wrote whatever scrollHeight
// returned in that layout and kept it. Measured in a real browser: 996px
// inline, drawn as a 240px box (the max-height) over a third of a small
// window, empty.

const test = require('node:test');
const assert = require('node:assert/strict');

const { load } = require('./harness');

test('a box with no width is not measured', async () => {
  const app = await load();
  const input = app.el('input');
  input.style.width = '';        // offsetWidth 0: the zero-size layout
  input.style.height = '34px';   // what a real layout had measured
  input.scrollHeight = 996;      // what a zero-size one reports
  app.autoResizeInput();
  assert.equal(input.style.height, '34px', 'a height measured with no width was written to the box');
});

test('a window that gains a size corrects a stale height', async () => {
  const app = await load();
  const input = app.el('input');
  input.style.height = '996px';  // the stale value, from before there was a window
  input.style.width = '600px';
  input.scrollHeight = 34;
  app.fireWindow('resize');
  assert.equal(input.style.height, '34px', 'the composer kept a height measured before the window had a size');
});

test('a box with a width is measured as before', async () => {
  const app = await load();
  const input = app.el('input');
  input.style.width = '600px';
  input.scrollHeight = 72;
  app.autoResizeInput();
  assert.equal(input.style.height, '72px');
});

// Collapsing the box to measure it moved everything above it: the row
// shrank, the transcript grew, and reading scrollHeight laid the whole
// transcript out again, once a keystroke. The row holds its height while
// the box is measured, and lets go after.
//
// At the exact height the row was laid out at: at a display scale of 1.5
// that is a fraction of a pixel, and a row held at the rounded height
// moved all the same.
test('the row around the box keeps its height while the box is measured', async () => {
  let row = null;
  const app = await load({
    globals: { getComputedStyle: (el) => ({ height: el === row ? '82.6667px' : 'auto' }) },
  });
  const input = app.el('input');
  row = app.document.createElement('footer');
  row.appendChild(input);
  row.style.height = '';         // what a browser reads for no inline height
  input.style.width = '600px';
  // A box 40 high holding 34: read as it stands, its scrollHeight is its
  // own height, and only the collapse says how much it holds.
  input.clientHeight = 40;
  let rowWhileMeasured = null;
  Object.defineProperty(input, 'scrollHeight', {
    configurable: true,
    get: () => {
      if (input.style.height !== 'auto') return 40;
      rowWhileMeasured = row.style.height;
      return 34;
    },
  });
  app.autoResizeInput();
  assert.equal(rowWhileMeasured, '82.6667px', 'the row moved while the box was collapsed to be measured');
  assert.equal(row.style.height, '', 'the row kept a height after the measurement');
  assert.equal(input.style.height, '34px');
});

// A box measured by collapsing it lays out the page twice more, and WebKit
// lays out all of it each time. While what is in the box reaches past it,
// its scrollHeight read as it stands is the height it needs: a key that
// keeps the box's height, or adds a line, does not collapse it.
//
// box is the box as a browser reports it: holding contents high, drawn
// height high, of which the border takes 2. Read as it stands, its
// scrollHeight is the larger of what it holds and what it shows.
function box(app, { contents, height }) {
  const input = app.el('input');
  input.style.width = '600px';
  input.style.height = height + 'px';
  input.clientHeight = height - 2;
  const seen = { collapsed: false, writes: 0 };
  const style = input.style;
  let h = style.height;
  Object.defineProperty(style, 'height', {
    configurable: true,
    get: () => h,
    set: (v) => { seen.writes++; h = v; },
  });
  Object.defineProperty(input, 'scrollHeight', {
    configurable: true,
    get: () => {
      if (input.style.height === 'auto') {
        seen.collapsed = true;
        return contents;
      }
      return Math.max(contents, input.clientHeight);
    },
  });
  return { input, seen };
}

test('a key that keeps the box at its height does not collapse it', async () => {
  const app = await load();
  const { input, seen } = box(app, { contents: 37, height: 37 });
  app.autoResizeInput();
  assert.equal(seen.collapsed, false, 'the box was collapsed to measure what it already showed');
  assert.equal(seen.writes, 0, 'the box\'s height was set to what it already was');
  assert.equal(input.style.height, '37px');
});

test('a key that adds a line grows the box without collapsing it', async () => {
  const app = await load();
  const { input, seen } = box(app, { contents: 58, height: 37 });
  app.autoResizeInput();
  assert.equal(seen.collapsed, false, 'the box was collapsed to measure a line added');
  assert.equal(input.style.height, '58px');
});

test('a line taken out shrinks the box', async () => {
  const app = await load();
  const { input, seen } = box(app, { contents: 37, height: 58 });
  app.autoResizeInput();
  assert.equal(seen.collapsed, true);
  assert.equal(input.style.height, '37px', 'the box kept the height of a line taken out');
});

// The numbers WebKit reported at a page zoom of 1.1, for a box 59 high
// with one line in it: clientHeight 57, and scrollHeight 58 read as it
// stands, which is more than clientHeight. Taken as contents past the
// box, they kept it at two lines' height with one line in it.
test('a line taken out shrinks the box at a page zoom WebKit rounds', async () => {
  const app = await load();
  const input = app.el('input');
  input.style.width = '600px';
  input.style.height = '59px';
  input.clientHeight = 57;
  Object.defineProperty(input, 'scrollHeight', {
    configurable: true,
    get: () => (input.style.height === 'auto' ? 38 : 58),
  });
  app.autoResizeInput();
  assert.equal(input.style.height, '38px', 'the box kept the height of a line taken out');
});

// The shrink is seen only because the box's own border makes the room
// inside it less than the height set: see autoResizeInput. So the box
// keeps a border at its top and bottom, and stays border-box. The check
// reads the rules that name the box (#input), and bare textarea or * not
// scoped under another id; a rule that reaches the box another way is
// not seen.
test('the box is border-box with a border, which is what shows a line taken out', () => {
  const css = require('node:fs').readFileSync(require('node:path').join(__dirname, '..', '..', 'internal', 'daemon', 'static', 'style.css'), 'utf8').replace(/\/\*[\s\S]*?\*\//g, '');
  const reaching = [];
  for (const m of css.matchAll(/([^{}]+)\{([^{}]*)\}/g)) {
    const selectors = m[1].split(',').map((x) => x.trim());
    // A selector reaches the box if its last part names #input, or is a
    // bare textarea or * not scoped under another element's id.
    const hit = selectors.some((sel) => {
      const last = sel.split(/[\s>+~]+/).pop();
      if (/#input(?![\w-])/.test(last)) return true;
      return /^(textarea|\*)(?![\w-])/.test(last) && !/#(?!input(?![\w-]))[\w-]+/.test(sel);
    });
    if (hit) reaching.push({ selectors: m[1].trim(), body: m[2] });
  }
  const decl = (re) => reaching.flatMap((r) => [...r.body.matchAll(re)].map((x) => `${r.selectors}: ${x[0].trim()}`));
  const main = reaching.find((r) => r.selectors === '#input');
  assert.ok(main, 'no #input rule');
  assert.match(main.body, /(?:^|;)\s*border:\s*[1-9]\d*(\.\d+)?px solid\b/);
  assert.deepEqual(decl(/(?:^|;)\s*border(?:-top|-bottom)?(?:-width)?\s*:\s*(0|0px|none|hidden)\s*(?:;|$)/gi), [], 'a rule takes the box\'s border away');
  assert.deepEqual(decl(/(?:^|;)\s*border(?:-top|-bottom)?(?:-style)?\s*:\s*[^;]*\b(none|hidden)\b/gi), [], 'a rule takes the box\'s border away');
  assert.deepEqual(decl(/(?:^|;)\s*box-sizing\s*:\s*content-box/gi), [], 'a rule makes the box content-box');
  assert.match(css, /(^|\n)\* \{ box-sizing: border-box; \}/);
});
