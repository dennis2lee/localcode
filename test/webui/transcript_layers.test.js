'use strict';

// In WKWebView, which draws the macOS app, an element with opacity below 1
// gets a render layer of its own, and the frame after every keystroke walks
// every layer on the page. An element drawn once per tool call or once per
// turn is drawn thousands of times in a conversation left open for days:
// two per tool call made that frame 13 ms with 80,000 elements in the
// transcript, against 3 ms with the two drawn faint by their colour. So no
// rule may give opacity below 1 to an element of the transcript, except
// the few listed below, which stand for one element or a handful at a time.

const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');

const SHEET = fs.readFileSync(path.join(__dirname, '..', '..', 'internal', 'daemon', 'static', 'style.css'), 'utf8').replace(/\r\n/g, '\n');

// A prompt not yet confirmed: one at a time, or the few in this page's queue.
const ALLOWED = new Set(['#transcript .msg-user.pending', '#transcript .turn-sep.pending']);

// The rules with a declaration block, @-rule wrappers peeled off, comments
// dropped. Keyframe steps (0%, from, to) are not selectors and are skipped.
function rules(css) {
  const out = [];
  const text = css.replace(/\/\*[\s\S]*?\*\//g, '');
  const re = /([^{}]+)\{([^{}]*)\}/g;
  let m;
  while ((m = re.exec(text)) !== null) {
    const selectors = m[1].split(',').map((s) => s.trim().replace(/\s+/g, ' ')).filter(Boolean);
    if (selectors.every((s) => /^(\d+%|from|to)$/.test(s))) continue;
    out.push({ selectors, body: m[2] });
  }
  return out;
}

// What a selector draws in the transcript: one that names the transcript,
// or the classes the transcript draws once per tool call or per turn.
function inTranscript(selector) {
  return /#transcript\b|\.msg-toolcall\b|\.turn-sep\b|\.turn-time\b|\.msg-user\b|\.msg-tool\b|\.msg-thinking\b/.test(selector);
}

function opacityBelowOne(body) {
  const m = /(?:^|;)\s*opacity\s*:\s*([0-9.]+)\s*(%?)/.exec(body);
  if (!m) return false;
  const v = Number(m[1]) / (m[2] === '%' ? 100 : 1);
  return v < 1;
}

test('the stylesheet parses into rules', () => {
  const all = rules(SHEET);
  assert.ok(all.length > 500, `only ${all.length} rules read`);
  assert.ok(all.some((r) => r.selectors.includes('#transcript .msg-user.pending')), 'the allowed rule is not where it was');
});

test('no element of the transcript is made faint by opacity', () => {
  const found = [];
  for (const r of rules(SHEET)) {
    if (!opacityBelowOne(r.body)) continue;
    for (const s of r.selectors) {
      if (inTranscript(s) && !ALLOWED.has(s)) found.push(s);
    }
  }
  assert.deepEqual(found, [], 'draw these faint by colour: color-mix(in srgb, currentColor N%, transparent)');
});

test('the tool call parts and the turn time are faint by colour', () => {
  const body = (sel) => rules(SHEET).filter((r) => r.selectors.includes(sel)).map((r) => r.body).join(';');
  assert.match(body('#transcript .msg-toolcall .arg'), /color:\s*color-mix\(in srgb, currentColor 85%, transparent\)/);
  assert.match(body('#transcript .msg-toolcall .state'), /color:\s*color-mix\(in srgb, currentColor 70%, transparent\)/);
  assert.match(body('#transcript .msg-toolcall.failed .state'), /color:\s*color-mix\(in srgb, var\(--err\) 70%, transparent\)/);
  assert.match(body('.turn-time'), /color:\s*color-mix\(in srgb, currentColor 55%, transparent\)/);
});
