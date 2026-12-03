'use strict';

// Translate: the right-click menu's item puts the selection into the
// language the settings name, in a balloon beside it.
//
// The desktop window adds the item to its own menu. On Windows it calls
// window.lcTranslateSelection with what was selected. On macOS it calls
// window.lcTranslateMenuChosen, and the page translates what it saw
// selected when the menu opened. The terminal panels add the item to
// their own menus. What to get right here: that the selection goes to
// the daemon as it is, that the translation is drawn as it arrives and
// as the daemon finished it, that Escape puts the balloon away without
// stopping the turn, that a newer translation is never drawn over by an
// older one, and that the settings send the agent and the language.

const test = require('node:test');
const assert = require('node:assert/strict');

const { load, settle, defaultRoutes } = require('./harness');

const lines = (...objs) => objs.map((o) => JSON.stringify(o)).join('\n') + '\n';

function routes(stream, extra = {}) {
  return {
    'GET /api/settings': { ...defaultRoutes()['GET /api/settings'], translate_agent: 'plan', translate_target: 'Korean', ...extra },
    'POST /api/translate': stream,
    'POST /api/settings/translate': (body) => ({ translate_agent: body.agent, translate_target: body.target, applied: true, persisted: true }),
  };
}

async function open(stream, opts = {}) {
  const told = [];
  const globals = { lcGUI: true, lcSetTranslateTarget: (t) => { told.push(t); }, ...(opts.globals || {}) };
  const app = await load({ globals, routes: routes(stream, opts.settings) });
  await settle();
  return { app, told };
}

test('a selection from the window\'s menu is translated in a balloon, as the model writes it', async () => {
  const { app, told } = await open(() => ({
    raw: lines(
      { type: 'start', agent: 'plan', model: 'test-model-2', target: 'Korean' },
      { type: 'delta', text: '안녕' },
      { type: 'delta', text: '하세요' },
      { type: 'done', text: '안녕하세요', agent: 'plan', model: 'test-model-2', target: 'Korean' },
    ),
  }));
  assert.deepEqual(told, ['Korean'], 'the window was not told what its menu item names');
  assert.equal(app.el('translate-pop').hidden, true);
  app.window.lcTranslateSelection('Hello', 120, 80);
  await settle();
  await app.wait(30);
  const call = app.calls.find((c) => c.method === 'POST' && c.path === '/api/translate');
  assert.ok(call, 'nothing was asked of the daemon');
  assert.deepEqual(call.body, { text: 'Hello' });
  assert.equal(app.el('translate-pop').hidden, false);
  assert.equal(app.el('translate-title').textContent, 'Translation into Korean');
  assert.match(app.el('translate-body').innerHTML, /안녕하세요/);
  assert.match(app.el('translate-meta').textContent, /plan · test-model-2/);
  assert.equal(app.el('translate-meta').classList.contains('warn'), false);
});

// The macOS window's item. What a right-click opened on is read as the
// menu opens: in the prompt box, the part of its text that is selected
// (the page's own selection reads empty there); elsewhere, the page's
// selection.
test('the macOS item translates the part of the prompt box selected as the menu opened', async () => {
  const { app } = await open(() => ({ raw: lines({ type: 'done', text: '단어' }) }));
  const input = app.el('input');
  input.value = 'some words here';
  input.selectionStart = 5;
  input.selectionEnd = 10;
  app.doc.fire('contextmenu', { target: input, clientX: 40, clientY: 300 });
  // Chosen after the selection moved: what counts is what was right-clicked.
  input.selectionStart = input.selectionEnd = 15;
  app.window.lcTranslateMenuChosen();
  await settle();
  await app.wait(30);
  const call = app.calls.find((c) => c.method === 'POST' && c.path === '/api/translate');
  assert.ok(call, 'nothing was asked of the daemon');
  assert.deepEqual(call.body, { text: 'words' });
  assert.equal(app.el('translate-pop').hidden, false);
});

test('the macOS item translates the page selection a right-click opened on, and nothing without one', async () => {
  let selected = 'Hello there';
  const { app } = await open(() => ({ raw: lines({ type: 'done', text: '안녕' }) }), {
    globals: { getSelection: () => ({ rangeCount: 0, toString: () => selected }) },
  });
  app.doc.fire('contextmenu', { target: app.el('transcript'), clientX: 200, clientY: 120 });
  selected = 'something else';
  app.window.lcTranslateMenuChosen();
  await settle();
  await app.wait(30);
  let calls = app.calls.filter((c) => c.method === 'POST' && c.path === '/api/translate');
  assert.deepEqual(calls.map((c) => c.body), [{ text: 'Hello there' }]);

  // A menu opened on nothing selected: the item, if it was there at all,
  // translates nothing.
  app.press('Escape');
  selected = '   ';
  app.doc.fire('contextmenu', { target: app.el('transcript'), clientX: 200, clientY: 120 });
  app.window.lcTranslateMenuChosen();
  await settle();
  await app.wait(30);
  calls = app.calls.filter((c) => c.method === 'POST' && c.path === '/api/translate');
  assert.equal(calls.length, 1, 'a menu opened on no selection asked for a translation');
});

test('a translation the model cut short, and one that failed, say so', async () => {
  let reply = { raw: lines({ type: 'start', agent: 'plan', model: 'm', target: 'Korean' }, { type: 'done', text: '반', cut: true }) };
  const { app } = await open(() => reply);
  app.window.lcTranslateSelection('half', 10, 10);
  await settle();
  await app.wait(30);
  assert.match(app.el('translate-meta').textContent, /stopped before the end/);
  assert.equal(app.el('translate-meta').classList.contains('warn'), true);

  reply = { raw: lines({ type: 'start', agent: 'plan', model: 'm', target: 'Korean' }, { type: 'error', error: 'the provider is down' }) };
  app.window.lcTranslateSelection('again', 10, 10);
  await settle();
  await app.wait(30);
  assert.match(app.el('translate-meta').textContent, /Not translated: the provider is down/);

  reply = { status: 400, body: { error: 'nothing is selected to translate' } };
  app.window.lcTranslateSelection('x', 10, 10);
  await settle();
  await app.wait(30);
  assert.match(app.el('translate-meta').textContent, /Not translated: nothing is selected/);
});

test('Escape puts the balloon away and does not stop the turn', async () => {
  const { app } = await open(() => ({ raw: lines({ type: 'done', text: '번역' }) }));
  app.window.lcTranslateSelection('translation', 10, 10);
  await settle();
  await app.wait(30);
  assert.equal(app.el('translate-pop').hidden, false);
  app.press('Escape');
  await settle();
  assert.equal(app.el('translate-pop').hidden, true);
  assert.ok(!app.calls.some((c) => c.path.endsWith('/cancel')), 'Escape stopped the turn as well');
  // From anywhere else on the page too.
  app.window.lcTranslateSelection('translation', 10, 10);
  await settle();
  await app.wait(30);
  app.doc.fire('keydown', { key: 'Escape', target: app.doc.body });
  await settle();
  assert.equal(app.el('translate-pop').hidden, true);
  assert.ok(!app.calls.some((c) => c.path.endsWith('/cancel')), 'Escape stopped the turn as well');
});

test('a press outside the balloon puts it away, and one inside does not', async () => {
  const { app } = await open(() => ({ raw: lines({ type: 'done', text: '번역' }) }));
  app.window.lcTranslateSelection('translation', 10, 10);
  await settle();
  await app.wait(30);
  // On the balloon itself: the test DOM does not link index.html's
  // elements to their parents, so a child would not be found inside it.
  app.doc.fire('mousedown', { target: app.el('translate-pop') });
  assert.equal(app.el('translate-pop').hidden, false, 'a press on the translation put it away');
  app.doc.fire('mousedown', { target: app.el('transcript') });
  assert.equal(app.el('translate-pop').hidden, true);
});

test('an older translation is never drawn over a newer one', async () => {
  let release;
  const slow = new Promise((resolve) => { release = resolve; });
  let n = 0;
  const { app } = await open(async () => {
    n++;
    if (n === 1) {
      await slow;
      return { raw: lines({ type: 'done', text: 'OLD' }) };
    }
    return { raw: lines({ type: 'done', text: 'NEW' }) };
  });
  app.window.lcTranslateSelection('first', 10, 10);
  await settle();
  app.window.lcTranslateSelection('second', 10, 10);
  await settle();
  await app.wait(30);
  assert.match(app.el('translate-body').innerHTML, /NEW/);
  release();
  await settle();
  await app.wait(30);
  assert.match(app.el('translate-body').innerHTML, /NEW/);
  assert.doesNotMatch(app.el('translate-body').innerHTML, /OLD/);
});

test('the balloon stays inside the window, under the selection or over it', async () => {
  const { app } = await open(() => ({ raw: lines({ type: 'done', text: 'x' }) }));
  const pop = app.el('translate-pop');
  pop.getBoundingClientRect = () => ({ left: 0, top: 0, width: 300, height: 200, right: 300, bottom: 200 });
  // The window's menu point, near the bottom right: the balloon goes
  // above it, and inside the window.
  app.window.innerWidth = 1000;
  app.window.innerHeight = 700;
  app.window.lcTranslateSelection('text', 900, 650);
  await settle();
  await app.wait(30);
  const left = parseInt(pop.style.left, 10);
  const top = parseInt(pop.style.top, 10);
  assert.ok(left + 300 <= 1000 - 8, `the balloon runs off the right: left ${left}`);
  assert.ok(top + 200 <= 650, `the balloon is not above the point: top ${top}`);
  assert.ok(top >= 8);
});

test('the window\'s menu point is in its own pixels, which the page reads at the display scale', async () => {
  const { app } = await open(() => ({ raw: lines({ type: 'done', text: 'x' }) }));
  const pop = app.el('translate-pop');
  pop.getBoundingClientRect = () => ({ left: 0, top: 0, width: 300, height: 200, right: 300, bottom: 200 });
  app.window.innerWidth = 1000;
  app.window.innerHeight = 700;
  app.window.devicePixelRatio = 2;
  // (900, 650) in the window's pixels is (450, 325) in the page's: room
  // below it, so the balloon goes under the point, not over it.
  app.window.lcTranslateSelection('text', 900, 650, true);
  await settle();
  await app.wait(30);
  const left = parseInt(pop.style.left, 10);
  const top = parseInt(pop.style.top, 10);
  assert.ok(top >= 325 && top + 200 <= 700 - 8, `the balloon is not under (450, 325): top ${top}`);
  assert.ok(left <= 450, `the balloon is right of (450, 325): left ${left}`);
});

test('the settings send the agent and the language, and a language not listed is named', async () => {
  const { app, told } = await open(() => ({ raw: '' }));
  app.el('settings-btn').click();
  await settle();
  assert.equal(app.el('translate-agent-select').value, 'plan');
  assert.equal(app.el('translate-target-select').value, 'Korean');
  assert.equal(app.el('translate-target-custom').hidden, true);

  app.el('translate-agent-select').value = 'general-purpose';
  app.el('translate-agent-select').fire('change');
  await settle();
  let post = app.calls.filter((c) => c.path === '/api/settings/translate').pop();
  assert.deepEqual(post.body, { agent: 'general-purpose', target: 'Korean' });

  app.el('translate-target-select').value = '(other)';
  app.el('translate-target-select').fire('change');
  await settle();
  assert.equal(app.el('translate-target-custom').hidden, false);
  assert.equal(app.calls.filter((c) => c.path === '/api/settings/translate').length, 1, 'choosing to name one sent a language');
  app.el('translate-target-custom').value = 'Esperanto';
  app.el('translate-target-custom').fire('change');
  await settle();
  post = app.calls.filter((c) => c.path === '/api/settings/translate').pop();
  assert.deepEqual(post.body, { agent: 'general-purpose', target: 'Esperanto' });
  assert.equal(told[told.length - 1], 'Esperanto', 'the window\'s menu item still names the old language');
});

// The balloon moves with a drag on its title row, stays inside the
// window, and stays where it was put: the placing again that the finished
// translation does would otherwise take it back beside the selection.
test('a drag on the title row moves the balloon, inside the window, and the finished translation leaves it there', async () => {
  let release;
  const slow = new Promise((resolve) => { release = resolve; });
  const { app } = await open(async () => {
    await slow;
    return { raw: lines({ type: 'done', text: '번역' }) };
  });
  const pop = app.el('translate-pop');
  pop.getBoundingClientRect = () => {
    const left = parseInt(pop.style.left, 10) || 0;
    const top = parseInt(pop.style.top, 10) || 0;
    return { left, top, width: 300, height: 200, right: left + 300, bottom: top + 200 };
  };
  app.window.innerWidth = 1000;
  app.window.innerHeight = 700;
  app.window.lcTranslateSelection('text', 100, 100);
  await settle();
  const at = () => [parseInt(pop.style.left, 10), parseInt(pop.style.top, 10)];
  const [left0, top0] = at();

  // On a button: Copy and the x are pressed, not dragged.
  app.el('translate-head').fire('pointerdown', { button: 0, clientX: 150, clientY: 110, target: app.el('translate-copy') });
  app.doc.fire('pointermove', { clientX: 400, clientY: 400 });
  app.doc.fire('pointerup', {});
  assert.deepEqual(at(), [left0, top0], 'a press on a button moved the balloon');

  // A right-button press is not a drag either.
  app.el('translate-head').fire('pointerdown', { button: 2, clientX: 150, clientY: 110 });
  app.doc.fire('pointermove', { clientX: 400, clientY: 400 });
  app.doc.fire('pointerup', {});
  assert.deepEqual(at(), [left0, top0], 'a right-button press moved the balloon');

  const down = app.el('translate-head').fire('pointerdown', { button: 0, clientX: left0 + 50, clientY: top0 + 10 });
  assert.equal(down.defaultPrevented, true, 'the press would start a text selection');
  app.doc.fire('pointermove', { clientX: left0 + 50 + 200, clientY: top0 + 10 + 150 });
  assert.deepEqual(at(), [left0 + 200, top0 + 150]);
  // Far past the bottom right: held inside the window.
  app.doc.fire('pointermove', { clientX: 5000, clientY: 5000 });
  assert.deepEqual(at(), [1000 - 300, 700 - 200]);
  // And past the top left.
  app.doc.fire('pointermove', { clientX: -5000, clientY: -5000 });
  assert.deepEqual(at(), [0, 0]);
  app.doc.fire('pointermove', { clientX: left0 + 50 + 200, clientY: top0 + 10 + 150 });
  app.doc.fire('pointerup', {});
  // After the drag ends, the pointer moves nothing.
  app.doc.fire('pointermove', { clientX: 10, clientY: 10 });
  assert.deepEqual(at(), [left0 + 200, top0 + 150], 'the balloon followed the pointer after the button came up');

  release();
  await settle();
  await app.wait(30);
  assert.match(app.el('translate-body').innerHTML, /번역/);
  assert.deepEqual(at(), [left0 + 200, top0 + 150], 'the finished translation took the balloon back beside the selection');
});

test('a new translation is placed beside its own selection, wherever the last one was dragged', async () => {
  const { app } = await open(() => ({ raw: lines({ type: 'done', text: 'x' }) }));
  const pop = app.el('translate-pop');
  pop.getBoundingClientRect = () => {
    const left = parseInt(pop.style.left, 10) || 0;
    const top = parseInt(pop.style.top, 10) || 0;
    return { left, top, width: 300, height: 200, right: left + 300, bottom: top + 200 };
  };
  app.window.innerWidth = 1000;
  app.window.innerHeight = 700;
  app.window.lcTranslateSelection('first', 100, 100);
  await settle();
  await app.wait(30);
  app.el('translate-head').fire('pointerdown', { button: 0, clientX: 120, clientY: 110 });
  app.doc.fire('pointermove', { clientX: 620, clientY: 410 });
  app.doc.fire('pointerup', {});
  app.window.lcTranslateSelection('second', 300, 50);
  await settle();
  await app.wait(30);
  assert.equal(parseInt(pop.style.left, 10), 300);
  assert.equal(parseInt(pop.style.top, 10), 50 + 8);
});
