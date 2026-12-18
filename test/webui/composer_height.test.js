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
  let rowWhileMeasured = null;
  Object.defineProperty(input, 'scrollHeight', {
    configurable: true,
    get: () => {
      rowWhileMeasured = row.style.height;
      return 34;
    },
  });
  app.autoResizeInput();
  assert.equal(rowWhileMeasured, '82.6667px', 'the row moved while the box was collapsed to be measured');
  assert.equal(row.style.height, '', 'the row kept a height after the measurement');
  assert.equal(input.style.height, '34px');
});
