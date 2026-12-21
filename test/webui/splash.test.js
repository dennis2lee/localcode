'use strict';

// The desktop window's splash script (internal/gui/splash.js), run against
// the elements it reads, with and without the window's bindings.
//
// The splash is a data: page the window shows while the start runs, and
// the page a failed start is shown on. On Windows the window has no system
// frame, so the splash draws the window's buttons, and a failed start's
// page has a Close button: before that, a window that could not start had
// no button to close it at all. The Go side (internal/gui/splash_test.go)
// checks the markup and the style; this checks what the script does with
// them.

const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const root = path.join(__dirname, '..', '..');
const script = fs.readFileSync(path.join(root, 'internal', 'gui', 'splash.js'), 'utf8');
const goSrc = fs.readFileSync(path.join(root, 'internal', 'gui', 'splash.go'), 'utf8');
const mainJS = fs.readFileSync(path.join(root, 'internal', 'daemon', 'static', 'js', 'main.js'), 'utf8');

// The bar's buttons as the page declares them.
const declared = [...goSrc.matchAll(/<button id="(splash-[a-z]+)"[^>]*data-cmd="([^"]+)"/g)]
  .map((m) => ({ id: m[1], cmd: m[2] }));

class El {
  constructor(tag, attrs = {}) {
    this.tagName = tag.toUpperCase();
    this.hidden = !!attrs.hidden;
    this.dataset = attrs.dataset || {};
    this.className = attrs.className || '';
    this.href = attrs.href;
    this.textContent = attrs.text || '';
    this.children = [];
    this.parent = null;
    this.listeners = {};
  }
  append(...kids) {
    for (const k of kids) { k.parent = this; this.children.push(k); }
    return this;
  }
  addEventListener(type, fn) { (this.listeners[type] ||= []).push(fn); }
  all() { return this.children.flatMap((c) => [c, ...c.all()]); }
  querySelector(sel) { return this.querySelectorAll(sel)[0] || null; }
  querySelectorAll(sel) {
    if (sel === 'button') return this.all().filter((e) => e.tagName === 'BUTTON');
    if (sel === '.drag') return this.all().filter((e) => e.className === 'drag');
    throw new Error(`selector not in this fake: ${sel}`);
  }
  closest(sel) {
    if (sel !== 'a[href]') throw new Error(`selector not in this fake: ${sel}`);
    for (let e = this; e; e = e.parent) if (e.tagName === 'A' && e.href) return e;
    return null;
  }
}

function event(type, target, init = {}) {
  return {
    type, target, button: 0, defaultPrevented: false,
    preventDefault() { this.defaultPrevented = true; },
    ...init,
  };
}

function fire(el, type, init) {
  const e = event(type, el, init);
  for (const fn of el.listeners[type] || []) fn(e);
  return e;
}

// page builds the splash's elements, runs the script with the given
// bindings, and returns the elements and what the bindings were sent.
function page({ failed = false, bound = true, external = true, help = false, actions = true } = {}) {
  const drag = new El('div', { className: 'drag' });
  const bar = new El('div', { hidden: true }).append(
    drag,
    ...declared.map((b) => new El('button', { dataset: { cmd: b.cmd } })),
  );
  const close = new El('button', { hidden: true });
  const status = new El('div', { text: failed ? 'no config found' : 'starting' });
  const version = new El('span');
  const link = new El('a', { href: 'https://github.com/dennis2lee/localcode#first-run' });
  const inLink = new El('span');
  link.append(inLink);
  status.append(link);
  const byId = { bar, close, status, version };
  // A failure's help draws Open the folder and Try again, hidden.
  const open = new El('button', { hidden: true });
  const again = new El('button', { hidden: true });
  if (help) Object.assign(byId, { open, again });
  const docListeners = {};
  const document = {
    body: { classList: { contains: (c) => c === 'failed' && failed } },
    getElementById: (id) => byId[id] || null,
    addEventListener: (type, fn) => { (docListeners[type] ||= []).push(fn); },
  };
  const sent = [];
  const opened = [];
  const window = {};
  if (bound) window.lcWindowCommand = (cmd) => { sent.push(cmd); };
  // Bound on every system: the window's frame has nothing to do with them.
  if (actions) {
    window.lcOpenFolder = (...args) => { sent.push(['open folder', ...args]); };
    window.lcStartAgain = (...args) => { sent.push(['start again', ...args]); };
  }
  if (external) window.lcOpenExternal = (href) => { opened.push(href); };
  vm.runInNewContext(script, { window, document });
  const docFire = (type, target, init) => {
    const e = event(type, target, init);
    for (const fn of docListeners[type] || []) fn(e);
    return e;
  };
  return { window, bar, drag, close, status, version, link, inLink, open, again, sent, opened, docFire };
}

test('the page declares the three window buttons, each sending a command the Web UI sends too', () => {
  assert.deepEqual(declared.map((b) => b.cmd), ['minimize', 'maximize', 'close']);
  for (const { cmd } of declared) {
    assert.ok(mainJS.includes(`window.lcWindowCommand('${cmd}')`),
      `the Web UI never sends ${cmd}, so nothing says the window knows it`);
  }
});

test('where the window has no frame, the bar is drawn and each button works the window', () => {
  const p = page();
  assert.equal(p.bar.hidden, false, 'the bar stays hidden');
  for (const b of p.bar.querySelectorAll('button')) fire(b, 'click');
  assert.deepEqual(p.sent, ['minimize', 'maximize', 'close']);
});

test('the bar drags the window with the main button only, and maximises on a double click', () => {
  const p = page();
  const press = fire(p.drag, 'pointerdown', { button: 0 });
  assert.equal(press.defaultPrevented, true, 'the press is left to the page');
  fire(p.drag, 'pointerdown', { button: 2 });
  fire(p.drag, 'dblclick');
  assert.deepEqual(p.sent, ['drag', 'maximize']);
});

test('the Close button is shown and closes the window', () => {
  const p = page({ failed: true });
  assert.equal(p.close.hidden, false, 'the Close button stays hidden');
  fire(p.close, 'click');
  assert.deepEqual(p.sent, ['close']);
});

test('a failure with help shows Open the folder and Try again, each calling the window', () => {
  for (const bound of [true, false]) {
    const p = page({ failed: true, help: true, bound });
    assert.equal(p.open.hidden, false, 'Open the folder stays hidden');
    assert.equal(p.again.hidden, false, 'Try again stays hidden');
    fire(p.open, 'click');
    fire(p.again, 'click');
    assert.deepEqual(p.sent.filter(Array.isArray), [['open folder'], ['start again']]);
  }
});

test('the two buttons stay hidden where the window binds nothing for them', () => {
  const p = page({ failed: true, help: true, actions: false });
  assert.equal(p.open.hidden, true);
  assert.equal(p.again.hidden, true);
  assert.deepEqual(p.open.listeners, {});
  assert.deepEqual(p.again.listeners, {});
});

test('a page without help has neither button, and the script runs as before', () => {
  const p = page({ failed: true });
  assert.equal(p.close.hidden, false);
  assert.deepEqual(p.open.listeners, {});
  assert.deepEqual(p.again.listeners, {});
});

test('a window with its own frame gets no bar and no Close button', () => {
  const p = page({ bound: false });
  assert.equal(p.bar.hidden, true);
  assert.equal(p.close.hidden, true);
  for (const b of p.bar.querySelectorAll('button')) fire(b, 'click');
  fire(p.drag, 'pointerdown');
  fire(p.close, 'click');
  assert.deepEqual(p.sent, []);
});

test('the splash shows the step and the version Go sends', () => {
  const p = page();
  p.window.lcStatus('connecting to MCP server outlook');
  p.window.lcVersion('v1.2.3');
  assert.equal(p.status.textContent, 'connecting to MCP server outlook');
  assert.equal(p.version.textContent, 'v1.2.3');
});

test('the failure page keeps its reason and version over a step sent late', () => {
  const p = page({ failed: true });
  p.window.lcStatus('connecting to MCP server outlook');
  p.window.lcVersion('v9.9.9');
  assert.equal(p.status.textContent, 'no config found');
  assert.equal(p.version.textContent, '');
});

test('a link goes to the window to open, from inside it too, with the main or middle button', () => {
  const p = page({ failed: true });
  const click = p.docFire('click', p.inLink, { button: 0 });
  assert.equal(click.defaultPrevented, true, 'the page followed the link itself');
  p.docFire('auxclick', p.link, { button: 1 });
  const right = p.docFire('auxclick', p.link, { button: 2 });
  assert.equal(right.defaultPrevented, false);
  const notALink = p.docFire('click', p.status, { button: 0 });
  assert.equal(notALink.defaultPrevented, false);
  assert.deepEqual(p.opened, [p.link.href, p.link.href]);
});

test('where the window opens links itself, a link click is left to it', () => {
  const p = page({ failed: true, external: false });
  const click = p.docFire('click', p.link, { button: 0 });
  assert.equal(click.defaultPrevented, false);
  assert.deepEqual(p.opened, []);
});
