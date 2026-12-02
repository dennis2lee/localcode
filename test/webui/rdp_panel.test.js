'use strict';

// The remote desktop panel, in its own column after the PowerShell panel.
//
// The desktop is not drawn by the page: Windows' Remote Desktop control
// is a native window the desktop window lays over the panel's view, where
// the page tells it to (window.lcRDPView). What to get right: that the
// panel is drawn only in the desktop window on Windows (the binding, the
// setting, and a daemon with the window's connections), that the
// rectangle sent is the view's in the window's pixels, that the desktop
// is taken away whenever something of the page is over it or the panels
// are being resized, that the panel follows the connection the model
// asks for, and that its buttons reach the remote desktop routes.

const test = require('node:test');
const assert = require('node:assert/strict');

const { load, settle, defaultRoutes } = require('./harness');

const ON = { rdp: true, rdp_available: true };

const conn = (extra) => ({
  id: 'r1', session: 'sess-1', host: 'build-01', port: 3389, user: 'me', by: 'person',
  state: 'connected', width: 960, height: 600, shown: false, ...extra,
});

function routes(poll, extra = {}) {
  return {
    'GET /api/settings': { ...defaultRoutes()['GET /api/settings'], ...ON, ...extra },
    'GET /api/sessions/*/rdp': poll,
    'POST /api/sessions/*/rdp/connect': (body) => conn({ id: 'r2', host: body.host, user: body.user, state: 'connecting' }),
    'POST /api/sessions/*/rdp/*/hold': (body) => ({ conn: 'r1', held: body.held }),
    'DELETE /api/sessions/*/rdp/*': { closed: 'r1' },
  };
}

// open loads the page in the desktop window, with the binding recording
// every place it is told to draw.
async function open({ poll = { available: true, conns: [conn()] }, binding = true, settingsExtra = {}, dpr = 1 } = {}) {
  const views = [];
  // Layout is not simulated: an element says how it is placed through
  // its own fakeStyle, and is laid out as the page leaves it otherwise.
  const getComputedStyle = (el) => el.fakeStyle || { position: 'static', display: 'block', visibility: 'visible' };
  const globals = { lcGUI: true, devicePixelRatio: dpr, getComputedStyle };
  if (binding) {
    globals.lcRDPView = (spec) => {
      views.push(JSON.parse(JSON.stringify(spec)));
      return Promise.resolve(spec.id);
    };
  }
  const app = await load({ globals, routes: routes(poll, settingsExtra) });
  await settle();
  return { app, views };
}

// lay puts the view on the page at a rectangle and makes it the thing at
// every point over it, or makes over the thing there instead.
function lay(app, rect, over = null) {
  const view = app.el('rdp-view');
  view.getBoundingClientRect = () => ({ ...rect, right: rect.left + rect.width, bottom: rect.top + rect.height });
  app.document.elementFromPoint = () => over || view;
  return view;
}

async function replace(app) {
  app.fireWindow('resize');
  await app.wait(40);
  await settle();
}

const rdpCalls = (app) => app.calls.filter((c) => /\/rdp(\/|$)/.test(c.path));

test('the panel is drawn only in the desktop window that can show a remote desktop, with the setting on', async () => {
  for (const [what, opts] of [
    ['no binding (a browser, or a window off Windows)', { binding: false }],
    ['the setting off', { settingsExtra: { rdp: false } }],
    ['a daemon with no window connections', { settingsExtra: { rdp_available: false } }],
  ]) {
    const { app } = await open(opts);
    assert.equal(app.el('rdp-panel').hidden, true, `${what}: the panel is drawn`);
    assert.equal(app.el('toggle-rdp').hidden, true, `${what}: its toggle is drawn`);
    assert.equal(rdpCalls(app).length, 0, `${what}: the panel asked the daemon`);
  }
  const { app } = await open();
  assert.equal(app.el('rdp-panel').hidden, false);
  assert.equal(app.el('toggle-rdp').hidden, false);
  assert.ok(rdpCalls(app).some((c) => c.method === 'GET' && c.path === '/api/sessions/sess-1/rdp'), 'the panel did not poll its conversation');
});

test('the desktop is drawn over the view, in the window\'s pixels', async () => {
  const { app, views } = await open({ dpr: 1.5 });
  assert.equal(app.el('rdp-tab-list').children.length, 1);
  lay(app, { left: 100, top: 40, width: 640, height: 400 });
  await replace(app);
  assert.deepEqual(views[views.length - 1], { id: 'r1', x: 150, y: 60, w: 960, h: 600 });
  assert.equal(app.el('rdp-cover').hidden, true);
  assert.match(app.el('rdp-status').textContent, /build-01 · me/);
});

test('the desktop is taken away while something of the page is over it, and comes back', async () => {
  const { app, views } = await open();
  lay(app, { left: 10, top: 10, width: 500, height: 300 });
  await replace(app);
  assert.equal(views[views.length - 1].id, 'r1');
  const dialog = app.document.createElement('div');
  lay(app, { left: 10, top: 10, width: 500, height: 300 }, dialog);
  await replace(app);
  assert.deepEqual(views[views.length - 1], { id: '' });
  assert.equal(app.el('rdp-cover').hidden, false);
  assert.match(app.el('rdp-cover').textContent, /something of localcode is over this panel/);
  lay(app, { left: 10, top: 10, width: 500, height: 300 });
  await replace(app);
  assert.equal(views[views.length - 1].id, 'r1');
  // The panels being resized: the pointer would cross into the desktop.
  app.document.body.classList.add('resizing');
  await replace(app);
  assert.deepEqual(views[views.length - 1], { id: '' });
  assert.match(app.el('rdp-cover').textContent, /resized/);
  app.document.body.classList.remove('resizing');
  // Too small to work in.
  lay(app, { left: 10, top: 10, width: 100, height: 300 });
  await replace(app);
  assert.deepEqual(views[views.length - 1], { id: '' });
  assert.match(app.el('rdp-cover').textContent, /too small/);
});

test('a small menu over a corner of the view takes the desktop away too', async () => {
  // Between the points a grid would look at: found by review.
  const { app, views } = await open();
  lay(app, { left: 500, top: 0, width: 900, height: 600 });
  await replace(app);
  assert.equal(views[views.length - 1].id, 'r1');
  const menu = app.doc.createElement('div');
  menu.fakeStyle = { position: 'fixed', display: 'block', visibility: 'visible' };
  menu.getBoundingClientRect = () => ({ left: 490, top: 80, width: 130, height: 65, right: 620, bottom: 145 });
  app.doc.body.appendChild(menu);
  await replace(app);
  assert.deepEqual(views[views.length - 1], { id: '' });
  menu.remove();
  await replace(app);
  assert.equal(views[views.length - 1].id, 'r1');
});

test('an ended connection is not drawn, and its tab offers to connect again', async () => {
  const { app, views } = await open({ poll: { available: true, conns: [conn({ state: 'ended', ended: 'The remote session was ended.' })] } });
  lay(app, { left: 0, top: 0, width: 500, height: 300 });
  await replace(app);
  assert.ok(views.every((v) => v.id === ''), `drew an ended connection: ${JSON.stringify(views)}`);
  assert.equal(app.el('rdp-view').hidden, true);
  assert.equal(app.el('rdp-reconnect').hidden, false);
  assert.equal(app.el('rdp-hold').hidden, true);
  assert.match(app.el('rdp-status').textContent, /ended: The remote session was ended\./);
});

test('the panel follows the connection the model asks for, out of hiding', async () => {
  let poll = { available: true, conns: [conn(), conn({ id: 'r2', host: 'db-01' })], want: { id: 'r1', seq: 4 } };
  const { app, views } = await open({ poll: () => poll });
  lay(app, { left: 0, top: 0, width: 500, height: 300 });
  // Opened, the conversation shows the connection the model last asked
  // for, not the newest.
  await replace(app);
  assert.equal(views[views.length - 1].id, 'r1');
  // Hidden, the panel comes back for a request made since.
  app.el('rdp-panel').classList.add('collapsed');
  poll = { ...poll, want: { id: 'r2', seq: 5 } };
  await app.wait(2300);
  await settle();
  assert.equal(app.el('rdp-panel').classList.contains('collapsed'), false, 'the panel stayed hidden');
  lay(app, { left: 0, top: 0, width: 500, height: 300 });
  await replace(app);
  assert.equal(views[views.length - 1].id, 'r2');
});

test('+ connects, Hold holds, and x closes, through the remote desktop routes', async () => {
  const { app } = await open();
  app.el('rdp-tab-new').click();
  assert.equal(app.el('rdp-connect').hidden, false);
  app.el('rdp-target').value = 'db-01:3390';
  app.el('rdp-user').value = 'CORP\\me';
  app.el('rdp-connect').fire('submit');
  await settle();
  const connect = app.calls.find((c) => c.method === 'POST' && c.path === '/api/sessions/sess-1/rdp/connect');
  assert.ok(connect, 'no connect');
  assert.deepEqual(connect.body, { host: 'db-01:3390', user: 'CORP\\me' });
  assert.equal(app.el('rdp-connect').hidden, true);
  assert.equal(app.el('rdp-target').value, '');

  // Back to the first connection, and hold it.
  app.el('rdp-tab-list').children[0].children[0].click();
  app.el('rdp-hold').click();
  await settle();
  const hold = app.calls.find((c) => c.method === 'POST' && c.path === '/api/sessions/sess-1/rdp/r1/hold');
  assert.ok(hold, 'no hold');
  assert.deepEqual(hold.body, { held: true });
  assert.equal(app.el('rdp-hold').textContent, 'Let go');

  app.el('rdp-tab-list').children[0].children[1].click();
  await settle();
  assert.ok(app.calls.some((c) => c.method === 'DELETE' && c.path === '/api/sessions/sess-1/rdp/r1'), 'no close');
});

test('a connection that is not available says why', async () => {
  const { app, views } = await open({ poll: { available: false, reason: 'the desktop window is closing', conns: [] } });
  assert.equal(app.el('rdp-error').hidden, false);
  assert.match(app.el('rdp-error').textContent, /the desktop window is closing/);
  assert.ok(views.every((v) => v.id === ''));
});
