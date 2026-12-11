'use strict';

// The strip above the transcript: what the model does in conversations
// this window does not show (js/away.js).
//
// What to get right: the strip polls GET /api/away only while apps are on
// and in reach here, or this is a desktop window that can show remote
// desktops, and says whether the page is on screen; it draws only the
// conversations this window does not show; Hold holds every app of that
// conversation; Show opens it; and it never polls a conversation's own
// apps route, which would tell the daemon the conversation is shown.

const test = require('node:test');
const assert = require('node:assert/strict');

const { load, defaultRoutes } = require('./harness');

const SESSIONS = [
  { id: 'sess-1', title: 'first session', agent: 'general-purpose', workspace: '/tmp/workspace', created_at: '2026-01-02T03:04:05Z' },
  { id: 'sess-2', title: 'the report', agent: 'general-purpose', workspace: '/tmp/other', created_at: '2026-01-02T03:04:06Z' },
];

const appsRow = (extra) => ({
  session: 'sess-2', title: 'the report', kind: 'apps', app: 'a1', busy: true, asking: false,
  apps: [
    { id: 'a1', exe: 'EXCEL.EXE', title: 'report.xlsx - Excel', held: false, state: 'connected' },
    { id: 'a2', exe: 'notepad.exe', title: 'notes.txt - Notepad', held: false, state: 'connected' },
  ],
  ...extra,
});

async function open({ settings = { apps: true, apps_available: true }, rows = () => [], globals, routes = {} } = {}) {
  const app = await load({
    globals,
    routes: {
      'GET /api/settings': { ...defaultRoutes()['GET /api/settings'], ...settings },
      'GET /api/sessions': SESSIONS,
      'GET /api/away': () => ({ rows: rows() }),
      'GET /api/sessions/*/apps': () => ({ available: true, apps: [] }),
      'POST /api/sessions/*/apps/*/hold': (body, req) => ({ app: req.path.split('/')[5], held: body.held }),
      ...routes,
    },
  });
  await app.settle();
  return app;
}

const awayCalls = (app) => app.calls.filter((c) => c.path === '/api/away');
const strip = (app) => app.el('away-bar');
const stripRows = (app) => [...strip(app).querySelectorAll('.away-row')];

test('the strip polls only with apps in reach or a remote desktop panel, and says whether the page is seen', async () => {
  for (const [what, settings] of [
    ['apps off', { apps: false }],
    ['apps out of reach', { apps: true, apps_available: false }],
    ['remote desktops on, not the desktop window', { rdp: true, rdp_available: true }],
  ]) {
    const app = await open({ settings });
    assert.equal(awayCalls(app).length, 0, `${what}: the strip polled`);
    assert.equal(strip(app).hidden, true, `${what}: the strip is drawn`);
  }
  let app = await open();
  const first = awayCalls(app)[0];
  assert.ok(first, 'no poll with apps in reach');
  assert.equal(first.query.get('visible'), '1');
  assert.equal(first.query.get('rdp'), '0');
  assert.equal(app.internals.AWAY_POLL_MS, 2000);

  // The desktop window with a remote desktop panel says so.
  app = await open({
    settings: { rdp: true, rdp_available: true },
    globals: { lcGUI: true, lcRDPView: () => Promise.resolve('') },
  });
  const rdpPoll = awayCalls(app)[0];
  assert.ok(rdpPoll, 'no poll from the desktop window with remote desktops on');
  assert.equal(rdpPoll.query.get('rdp'), '1');

  // A page in the background says so.
  app = await open();
  app.doc.visibilityState = 'hidden';
  app.doc.fire('visibilitychange');
  await app.settle();
  assert.equal(awayCalls(app).at(-1).query.get('visible'), '0');
});

test('the strip draws the conversations this window does not show, and never their apps route', async () => {
  let rows = [appsRow(), appsRow({ session: 'sess-1', title: 'first session' })];
  const app = await open({ rows: () => rows });
  assert.equal(strip(app).hidden, false);
  const drawn = stripRows(app);
  assert.equal(drawn.length, 1, 'the conversation on screen has a row of its own');
  assert.equal(drawn[0].dataset.session, 'sess-2');
  const text = drawn[0].querySelector('.what').textContent;
  assert.match(text, /the report/);
  // A call refused for the person's quiet has a row too: "using", not
  // "working in".
  assert.match(text, /is using EXCEL\.EXE/);
  assert.match(text, /report\.xlsx - Excel/);
  // Nothing but the shown conversation's own section asked for apps.
  const appsPolls = app.calls.filter((c) => /^\/api\/sessions\/[^/]+\/apps$/.test(c.path));
  assert.ok(appsPolls.every((c) => c.path === '/api/sessions/sess-1/apps'), `polled ${appsPolls.map((c) => c.path)}`);

  // A remote desktop call that waits.
  rows = [{ session: 'sess-2', title: 'the report', kind: 'rdp', busy: true, since: 1 }];
  await app.wait(2100);
  await app.settle();
  const rdp = stripRows(app);
  assert.equal(rdp.length, 1);
  assert.match(rdp[0].querySelector('.what').textContent, /waits for you to show it/);
  assert.equal(rdp[0].querySelector('.away-hold'), null, 'a waiting remote desktop call has a Hold');

  // A remote desktop used out of sight: the connection, and Hold.
  rows = [{ session: 'sess-2', title: 'the report', kind: 'rdp', busy: true, conn: 'r2', conns: [
    { id: 'r1', host: 'pc:3389', held: false, state: 'connected' },
    { id: 'r2', host: '<b>srv</b>:4000', held: false, state: 'connected' },
  ] }];
  await app.wait(2100);
  await app.settle();
  const using = stripRows(app);
  assert.equal(using.length, 1);
  assert.match(using[0].querySelector('.what').textContent, /the report is using the remote desktop <b>srv<\/b>:4000$/);
  assert.ok(!strip(app).innerHTML.includes('<b>srv'), strip(app).innerHTML);
  assert.equal(using[0].querySelector('.away-hold').textContent, 'Hold');

  // Nothing away: no strip.
  rows = [];
  await app.wait(2100);
  await app.settle();
  assert.equal(strip(app).hidden, true);
});

test('a title is drawn as text', async () => {
  const app = await open({ rows: () => [appsRow({ title: '<img src=x onerror=alert(1)>', apps: [{ id: 'a1', exe: '<b>x</b>', title: '<i>t</i>', held: false, state: 'connected' }] })] });
  const html = strip(app).innerHTML;
  assert.ok(!html.includes('<img') && !html.includes('<b>') && !html.includes('<i>'), html);
  assert.ok(html.includes('&lt;img src=x onerror=alert(1)&gt;'), html);
  assert.match(stripRows(app)[0].querySelector('.what').textContent, /<img src=x onerror=alert\(1\)>/);
});

test('Hold holds every app of that conversation, and Show opens it', async () => {
  const app = await open({ rows: () => [appsRow()] });
  const row = stripRows(app)[0];
  row.querySelector('.away-hold').click();
  await app.settle();
  const holds = app.calls.filter((c) => c.method === 'POST' && /\/hold$/.test(c.path));
  assert.deepEqual(holds.map((c) => c.path).sort(), ['/api/sessions/sess-2/apps/a1/hold', '/api/sessions/sess-2/apps/a2/hold']);
  assert.ok(holds.every((c) => c.body && c.body.held === true));

  stripRows(app)[0].querySelector('.away-show').click();
  await app.settle();
  assert.equal(app.internals.session.sessionID, 'sess-2');
  // Now on screen, it has no row.
  assert.equal(stripRows(app).length, 0);
});

test('a held conversation says so, and a refused hold says why', async () => {
  let app = await open({ rows: () => [appsRow({ apps: [{ id: 'a1', exe: 'EXCEL.EXE', title: 'x', held: true, state: 'connected' }] })] });
  const btn = stripRows(app)[0].querySelector('.away-hold');
  assert.equal(btn.textContent, 'Held');
  assert.equal(btn.disabled, true);
  assert.match(stripRows(app)[0].querySelector('.what').textContent, /held out of its apps/);

  app = await open({
    rows: () => [appsRow()],
    routes: { 'POST /api/sessions/*/apps/*/hold': { status: 409, body: { error: 'no such app' } } },
  });
  stripRows(app)[0].querySelector('.away-hold').click();
  await app.settle();
  assert.match(strip(app).querySelector('.away-error').textContent, /Not held/);
});

test('Hold on a remote desktop row holds every connection of that conversation', async () => {
  const rdpRow = (held) => ({ session: 'sess-2', title: 'the report', kind: 'rdp', busy: true, conn: 'r1', conns: [
    { id: 'r1', host: 'pc:3389', held, state: 'connected' },
    { id: 'r2', host: 'srv:3389', held: false, state: 'ended' },
    { id: 'r3', host: 'db:3389', held, state: 'connected' },
  ] });
  let app = await open({
    settings: { rdp: true, rdp_available: true },
    globals: { lcGUI: true, lcRDPView: () => '' },
    rows: () => [rdpRow(false)],
    routes: { 'POST /api/sessions/*/rdp/*/hold': (body, req) => ({ conn: req.path.split('/')[5], held: body.held }) },
  });
  stripRows(app)[0].querySelector('.away-hold').click();
  await app.settle();
  const holds = app.calls.filter((c) => c.method === 'POST' && /\/hold$/.test(c.path));
  assert.deepEqual(holds.map((c) => c.path).sort(), ['/api/sessions/sess-2/rdp/r1/hold', '/api/sessions/sess-2/rdp/r3/hold']);
  assert.ok(holds.every((c) => c.body && c.body.held === true));

  app = await open({
    settings: { rdp: true, rdp_available: true },
    globals: { lcGUI: true, lcRDPView: () => '' },
    rows: () => [rdpRow(true)],
  });
  const btn = stripRows(app)[0].querySelector('.away-hold');
  assert.equal(btn.textContent, 'Held');
  assert.equal(btn.disabled, true);
  assert.match(stripRows(app)[0].querySelector('.what').textContent, /held out of its remote desktops/);
});
