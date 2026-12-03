'use strict';

// Translate: the right-click menu's item puts the selection into the
// language the settings name, in a balloon beside it.
//
// The desktop window on Windows adds the item to its own menu and calls
// window.lcTranslateSelection with what was selected; the terminal panels
// add it to theirs. What to get right here: that the selection goes to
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
